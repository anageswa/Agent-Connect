// Package assistant answers questions about a company's books.
//
// Cost strategy (cheapest path that is correct wins):
//
//	tier 0  cache       same question + same data version -> stored answer      ($0)
//	tier 1  rules       keyword/Hinglish intent router -> SQL report + template ($0)
//	tier 2  classifier  a small model maps an unusual phrasing to a known intent  (~$0.0001)
//	tier 3  agent       a strong model, low effort, read-only tools, cached prompt  (~cents)
//
// plus: compact tool results, capped tool iterations, per-tenant monthly
// budget (agent tier pauses, rules keep working), and usage recorded per call.
//
// Correctness: numbers only ever come from package books. The agent's answer
// is checked so every figure in it matches a tool result ("verified").
package assistant

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"agentlayer/internal/books"
	"agentlayer/internal/i18n"
	"agentlayer/internal/llm"
	"agentlayer/internal/telemetry"
)

// Scoped runs fn in a short transaction scoped to one tenant (RLS). The
// assistant never holds a DB transaction open across an AI call.
type Scoped func(ctx context.Context, fn func(pgx.Tx) error) error

type Request struct {
	TenantID, UserID string
	CompanyGUID      string
	CompanyName      string
	Question         string
	History          []Turn
	Today            time.Time
	BudgetUSD        float64
	Lang             string // optional: reply language (en|hi|ta) when the question text can't tell, e.g. a WhatsApp menu tap
}

type Turn struct {
	Role string `json:"role"` // user | assistant
	Text string `json:"text"`
}

type Table struct {
	Columns []string   `json:"columns"`
	Numeric []bool     `json:"numeric"`
	Rows    [][]string `json:"rows"`
	Links   []string   `json:"links,omitempty"` // ledger behind each row: tap to see its entries
}

type Action struct {
	Label string `json:"label"`
	Kind  string `json:"kind"`  // navigate | draft | ask
	Value string `json:"value"` // page name or draft text
}

type Verification struct {
	Checked    int      `json:"checked"`
	Unverified []string `json:"unverified,omitempty"`
}

type Answer struct {
	Text      string         `json:"text"` // the whole answer as plain text (WhatsApp, history, MCP)
	Headline  string         `json:"headline,omitempty"`
	Status    string         `json:"status,omitempty"` // good | watch | bad
	Points    []string       `json:"points,omitempty"`
	Details   string         `json:"details,omitempty"` // behind "Explain more"
	Chart     *Chart         `json:"chart,omitempty"`
	FollowUps []string       `json:"follow_ups,omitempty"`
	Tier      string         `json:"tier"` // cache | rules | classifier | agent | none
	Via       string         `json:"via,omitempty"`
	Sources   []books.Source `json:"sources"`
	Table     *Table         `json:"table,omitempty"`
	Actions   []Action       `json:"actions,omitempty"`
	Verified  *Verification  `json:"verified,omitempty"`
	Cost      *Cost          `json:"cost,omitempty"`
	LatencyMS int64          `json:"latency_ms"`
	Notice    string         `json:"notice,omitempty"`
}

type Assistant struct {
	DB Scoped
	AI *llm.Set // nil = rules-only mode
}

func (a *Assistant) Ask(ctx context.Context, r Request) (Answer, error) {
	start := time.Now()
	q := strings.TrimSpace(r.Question)
	if q == "" {
		return Answer{}, errors.New("empty question")
	}
	ctx, tr := telemetry.Start(ctx, "ask", r.TenantID, r.UserID, "", q)
	defer tr.End("none", 0, nil) // no-op when record() already closed it
	// Alerts ("remind me when …") are their own intent, never cached: the
	// answer is a read-back with a "Create alert" action, saved only on confirm.
	if IsWatchRequest(q) {
		cost := &Cost{}
		ans := a.watchAnswer(ctx, r, q, cost)
		ans.Cost, ans.LatencyMS = cost, time.Since(start).Milliseconds()
		a.record(ctx, r, ans.Tier, cost)
		return ans, nil
	}
	var version string
	if err := a.DB(ctx, func(tx pgx.Tx) error {
		var err error
		version, err = books.DataVersion(ctx, tx, r.CompanyGUID)
		return err
	}); err != nil {
		return Answer{}, err
	}
	key := cacheKey(r.CompanyGUID, r.Lang+"|"+q, r.Today, len(r.History) > 0) // the reply language is part of the answer

	// Tier 0: cache. Only genuine follow-ups ("what about last month?") depend
	// on the conversation; a question that stands on its own is served from
	// cache even mid-chat.
	followUp := len(r.History) > 0 && IsFollowUp(q)
	if ans, ok := a.cached(ctx, key, version); ok && (ans.Tier != "agent" || !followUp) {
		{
			ans.Via, ans.Tier = ans.Tier, "cache"
			ans.Cost = &Cost{}
			ans.LatencyMS = time.Since(start).Milliseconds()
			a.record(ctx, r, "cache", ans.Cost)
			return ans, nil
		}
	}

	// Tier 1a: insight questions ("who should I call?", "did I pay anyone twice?").
	if kind := insightIntent(q); kind != "" {
		l := detectLang(q)
		if i18n.Supported(r.Lang) {
			l = r.Lang
		}
		ans, err := a.runInsight(ctx, r, kind, l)
		if err != nil {
			return Answer{}, err
		}
		ans.Tier, ans.Via, ans.Cost = "rules", kind, &Cost{}
		a.finish(ctx, r, key, version, &ans, start)
		return ans, nil
	}

	// Tier 1: rules. Open-ended questions go straight to the AI when it's available.
	analysis := a.AI != nil && NeedsAnalysis(q)
	var ans Answer
	var ok bool
	var err error
	if !analysis {
		ans, ok, err = a.rules(ctx, r, q)
	}
	if err != nil {
		return Answer{}, err
	}
	if ok {
		ans.Tier, ans.Cost = "rules", &Cost{}
		a.finish(ctx, r, key, version, &ans, start)
		return ans, nil
	}

	if a.AI == nil {
		ans = Answer{Tier: "none", Text: "AI analysis isn't enabled on this server, so I can only answer the standard questions. Try: " +
			"\"Who owes us money?\", \"Bank balance\", \"Sales this month\", \"Profit this year\", \"Expenses last month\", " +
			"\"Statement of Sharma Traders\", or ask in Hinglish: \"kitna paisa baki hai?\"", Cost: &Cost{}}
		ans.LatencyMS = time.Since(start).Milliseconds()
		return ans, nil
	}

	// Tier 2: cheap classifier -> known intent (skipped for analysis questions).
	cost := &Cost{}
	if analysis {
		// fall through to the agent
	} else if in, err := a.classify(ctx, r, q, cost); err == nil && in.Intent != "" && in.Intent != "other" {
		if ans, ok, err := a.runIntent(ctx, r, in); err == nil && ok {
			ans.Tier, ans.Via, ans.Cost = "classifier", in.Intent, cost
			a.finish(ctx, r, key, version, &ans, start)
			return ans, nil
		}
	}

	// Tier 3: agent, if the month's budget allows.
	spent, _ := a.monthSpend(ctx)
	if r.BudgetUSD > 0 && spent >= r.BudgetUSD {
		ans = Answer{Tier: "none", Cost: cost, Notice: "budget",
			Text: "Detailed AI analysis is paused for this month (usage limit reached). Standard reports and questions still work."}
		a.record(ctx, r, "classifier", cost)
		ans.LatencyMS = time.Since(start).Milliseconds()
		return ans, nil
	}
	ans, err = a.agent(ctx, r, q, cost)
	if err != nil {
		// Degrade, don't fail: AI unavailable (outage, no credits) -> standard answer if one exists.
		a.record(ctx, r, "agent", cost)
		if fb, ok, ferr := a.rules(ctx, r, q); ferr == nil && ok {
			fb.Tier, fb.Cost, fb.Notice = "rules", cost, "ai_unavailable"
			fb.LatencyMS = time.Since(start).Milliseconds()
			return fb, err
		}
		return Answer{Tier: "none", Cost: cost, Notice: "ai_unavailable", LatencyMS: time.Since(start).Milliseconds(),
			Text: "AI analysis is unavailable right now. Standard questions still work, e.g. \"Who owes us money?\" or \"Profit this year\"."}, err
	}
	ans.Tier, ans.Cost = "agent", cost
	a.finish(ctx, r, key, version, &ans, start)
	return ans, nil
}

func (a *Assistant) finish(ctx context.Context, r Request, key, version string, ans *Answer, start time.Time) {
	ans.LatencyMS = time.Since(start).Milliseconds()
	cardify(ans)
	a.record(ctx, r, ans.Tier, ans.Cost)
	if ans.Tier != "none" && (ans.Tier != "agent" || !(len(r.History) > 0 && IsFollowUp(r.Question))) {
		a.store(ctx, key, version, *ans)
	}
}

// reFollowUp spots questions that only make sense with the previous turns.
var reFollowUp = regexp.MustCompile(`(?i)(^\s*(and|also|but|what about|how about|same for|then|aur|matlab|adhuvum|appo|apram)\b)|\b(it|that|those|these|them|this one|the same|above|previous|earlier|you said|adhu|idhu|andha|indha number|woh|ye wala|wahi|uska|iska)\b`)

// IsFollowUp reports whether q refers back to the conversation.
func IsFollowUp(q string) bool { return reFollowUp.MatchString(q) }

func cacheKey(company, q string, today time.Time, followUp bool) string {
	h := sha256.New()
	// today is part of the key: "this month" means something different tomorrow.
	h.Write([]byte(company + "|" + today.Format("20060102") + "|" + strings.Join(strings.Fields(strings.ToLower(q)), " ")))
	return hex.EncodeToString(h.Sum(nil))
}

func (a *Assistant) cached(ctx context.Context, key, version string) (Answer, bool) {
	var raw []byte
	err := a.DB(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT answer FROM app.answer_cache WHERE cache_key = $1 AND data_version = $2`, key, version).Scan(&raw)
	})
	if err != nil {
		return Answer{}, false
	}
	var ans Answer
	return ans, json.Unmarshal(raw, &ans) == nil
}

func (a *Assistant) store(ctx context.Context, key, version string, ans Answer) {
	ans.Cost = nil
	raw, _ := json.Marshal(ans)
	_ = a.DB(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO app.answer_cache (tenant_id, cache_key, data_version, answer)
			VALUES (current_setting('app.tenant_id')::uuid, $1, $2, $3) ON CONFLICT DO NOTHING`, key, version, raw)
		return err
	})
}

func (a *Assistant) record(ctx context.Context, r Request, tier string, c *Cost) {
	if c == nil {
		c = &Cost{}
	}
	telemetry.FromContext(ctx).End(tier, c.USD, nil)
	_ = a.DB(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO app.ai_usage (tenant_id, user_id, tier, model, input_tokens, cache_read_tokens, cache_write_tokens, output_tokens, usd)
			VALUES (current_setting('app.tenant_id')::uuid, NULLIF($1,'')::uuid, $2, NULLIF($3,''), $4, $5, $6, $7, $8)`,
			r.UserID, tier, c.Model, c.InputTokens, c.CacheRead, c.CacheWrite, c.OutputTokens, c.USD)
		return err
	})
}

func (a *Assistant) monthSpend(ctx context.Context) (float64, error) {
	var v float64
	err := a.DB(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COALESCE(sum(usd),0) FROM app.ai_usage WHERE at >= date_trunc('month', now())`).Scan(&v)
	})
	return v, err
}
