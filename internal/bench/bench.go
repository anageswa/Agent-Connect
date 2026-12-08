// Package bench runs the same real tasks through any list of models and
// scores them: does the model sort questions right, answer with the right
// figures in the user's language, parse alerts and typed entries, and read
// bills? It reports pass rate, cost, speed and tokens per model and role.
//
// It works on a running demo's database, inside transactions that are always
// rolled back, so a run changes nothing (no cache entries, no usage rows).
// Run it with `agentctl bench`.
package bench

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"agentlayer/internal/assistant"
	"agentlayer/internal/llm"
	"agentlayer/internal/posting"
)

// ModelSpec is one model to test, and which roles to test it in.
type ModelSpec struct {
	Name     string     `json:"name"`
	Provider string     `json:"provider"`
	Model    string     `json:"model"`
	Price    *llm.Price `json:"price,omitempty"`
	Roles    []llm.Role `json:"roles"`
}

// File is the -models file: providers as in AI_CONFIG, then the models.
type File struct {
	Providers map[string]llm.ProviderConfig `json:"providers"`
	Models    []ModelSpec                   `json:"models"`
}

func LoadFile(path string) (File, error) {
	var f File
	b, err := os.ReadFile(path)
	if err != nil {
		return f, err
	}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	return f, dec.Decode(&f)
}

type Result struct {
	Model     string  `json:"model"`
	Role      string  `json:"role"`
	Case      string  `json:"case"`
	Run       int     `json:"run"`
	Pass      bool    `json:"pass"`
	Why       string  `json:"why,omitempty"`
	USD       float64 `json:"usd"`
	LatencyMS int64   `json:"latency_ms"`
	In        int64   `json:"input_tokens"` // including cache reads and writes
	Out       int64   `json:"output_tokens"`
	Verified  *bool   `json:"verified,omitempty"` // analysis: every figure matched a tool result
}

type Options struct {
	Pool        *pgxpool.Pool
	Tenant      string
	Company     string
	CompanyName string
	Today       time.Time
	Runs        int
	Samples     string // directory with the sample bills
	Roles       map[llm.Role]bool
	Concurrency int
	Log         io.Writer
}

// Run tests every model in f and returns all results.
func Run(ctx context.Context, f File, o Options) ([]Result, error) {
	if o.Runs < 1 {
		o.Runs = 1
	}
	if o.Concurrency < 1 {
		o.Concurrency = 4
	}
	scoped := func(ctx context.Context, fn func(pgx.Tx) error) error {
		tx, err := o.Pool.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx) // always: a benchmark run leaves nothing behind
		if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, o.Tenant); err != nil {
			return err
		}
		return fn(tx)
	}
	var all []Result
	for _, m := range f.Models {
		rc := llm.RoleConfig{Provider: m.Provider, Model: m.Model, Price: m.Price}
		set, off, err := llm.Resolve(llm.Config{Providers: f.Providers, Classifier: &rc, Analysis: &rc, Vision: &rc}, llm.Defaults, os.Getenv)
		if err != nil {
			return all, fmt.Errorf("%s: %w", m.Name, err)
		}
		if set == nil {
			fmt.Fprintf(o.Log, "skip %s: %s\n", m.Name, off)
			continue
		}
		a := &assistant.Assistant{AI: set, DB: scoped}
		for _, role := range m.Roles {
			if len(o.Roles) > 0 && !o.Roles[role] {
				continue
			}
			jobs := jobsFor(role, o)
			fmt.Fprintf(o.Log, "%s · %s: %d cases × %d runs\n", m.Name, role, len(jobs), o.Runs)
			var mu sync.Mutex
			sem := make(chan struct{}, o.Concurrency)
			var wg sync.WaitGroup
			for run := 1; run <= o.Runs; run++ {
				for _, j := range jobs {
					wg.Add(1)
					sem <- struct{}{}
					go func(run int, j job) {
						defer wg.Done()
						defer func() { <-sem }()
						cctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
						defer cancel()
						res := j.run(cctx, a)
						res.Model, res.Role, res.Case, res.Run = m.Name, string(role), j.name, run
						mu.Lock()
						all = append(all, res)
						mu.Unlock()
						mark := "pass"
						if !res.Pass {
							mark = "FAIL " + res.Why
						}
						fmt.Fprintf(o.Log, "  %-48.48s %s\n", j.name, mark)
					}(run, j)
				}
			}
			wg.Wait()
		}
	}
	return all, nil
}

type job struct {
	name string
	run  func(ctx context.Context, a *assistant.Assistant) Result
}

func (o Options) req(q string) assistant.Request {
	return assistant.Request{TenantID: o.Tenant, CompanyGUID: o.Company, CompanyName: o.CompanyName, Question: q, Today: o.Today}
}

func costOf(c *assistant.Cost, start time.Time) Result {
	r := Result{LatencyMS: time.Since(start).Milliseconds()}
	if c != nil {
		r.USD, r.In, r.Out = c.USD, c.InputTokens+c.CacheRead+c.CacheWrite, c.OutputTokens
	}
	return r
}

func fail(r Result, format string, args ...any) Result {
	r.Pass, r.Why = false, fmt.Sprintf(format, args...)
	return r
}

func jobsFor(role llm.Role, o Options) []job {
	var jobs []job
	switch role {
	case llm.Classifier:
		for _, c := range Classify {
			c := c
			jobs = append(jobs, job{"sort: " + c.Q, func(ctx context.Context, a *assistant.Assistant) Result {
				start := time.Now()
				intent, lang, party, cost, err := a.BenchClassify(ctx, o.req(c.Q))
				r := costOf(cost, start)
				switch {
				case err != nil:
					return fail(r, "error: %v", err)
				case intent != c.Intent:
					return fail(r, "intent %q, want %q", intent, c.Intent)
				case lang != c.Lang:
					return fail(r, "language %q, want %q", lang, c.Lang)
				case c.Party != "" && !strings.EqualFold(party, c.Party):
					return fail(r, "party %q, want %q", party, c.Party)
				}
				r.Pass = true
				return r
			}})
		}
		for _, c := range Watch {
			c := c
			jobs = append(jobs, job{"alert: " + c.Q, func(ctx context.Context, a *assistant.Assistant) Result {
				start := time.Now()
				w, missing, cost := a.BenchWatch(ctx, o.req(c.Q))
				r := costOf(cost, start)
				switch {
				case missing != "":
					got, _ := json.Marshal(w)
					return fail(r, "couldn't fill %q (parsed %s)", missing, got)
				case w.Kind != c.Kind:
					return fail(r, "kind %q, want %q", w.Kind, c.Kind)
				case c.Party != "" && w.Party != c.Party:
					return fail(r, "party %q, want %q", w.Party, c.Party)
				case c.Item != "" && w.Item != c.Item:
					return fail(r, "item %q, want %q", w.Item, c.Item)
				case c.Ledger != "" && w.Ledger != c.Ledger:
					return fail(r, "ledger %q, want %q", w.Ledger, c.Ledger)
				case c.Amount > 0 && math.Abs(w.Amount-c.Amount) > c.Amount*0.005:
					return fail(r, "amount %.0f, want %.0f", w.Amount, c.Amount)
				case c.Qty > 0 && w.Qty != c.Qty:
					return fail(r, "qty %v, want %v", w.Qty, c.Qty)
				case c.Days > 0 && w.Days != c.Days:
					return fail(r, "days %d, want %d", w.Days, c.Days)
				case c.Repeat != "" && w.Repeat != c.Repeat:
					return fail(r, "repeat %q, want %q", w.Repeat, c.Repeat)
				}
				r.Pass = true
				return r
			}})
		}
		for _, c := range Draft {
			c := c
			jobs = append(jobs, job{"entry: " + c.Q, func(ctx context.Context, a *assistant.Assistant) Result {
				start := time.Now()
				v, _, unknown, cost, err := a.BenchDraft(ctx, o.req(c.Q))
				r := costOf(cost, start)
				if err != nil {
					return fail(r, "error: %v", err)
				}
				if c.Unknown {
					if unknown == "" {
						return fail(r, "guessed a party (%s) for someone not in Tally", counterparty(v))
					}
					r.Pass = true
					return r
				}
				if unknown != "" {
					return fail(r, "said %q isn't in Tally", unknown)
				}
				cp, bank, amt := counterparty(v), bankOf(v), v.Total()
				switch {
				case v.Type != c.Type:
					return fail(r, "type %q, want %q", v.Type, c.Type)
				case cp != c.Counterparty:
					return fail(r, "party %q, want %q", cp, c.Counterparty)
				case math.Abs(amt-c.Amount) > 0.5:
					return fail(r, "amount %.2f, want %.2f", amt, c.Amount)
				case c.Bank != "" && bank != c.Bank:
					return fail(r, "bank %q, want %q", bank, c.Bank)
				}
				r.Pass = true
				return r
			}})
		}
	case llm.Analysis:
		for _, c := range Analyze {
			c := c
			jobs = append(jobs, job{"ask: " + c.Q, func(ctx context.Context, a *assistant.Assistant) Result {
				var checks []Check
				req := o.req(c.Q)
				if err := truth(ctx, a, req, c, &checks); err != nil {
					return fail(Result{}, "truth: %v", err)
				}
				start := time.Now()
				ans, err := a.BenchAnalyze(ctx, req)
				r := costOf(ans.Cost, start)
				if err != nil {
					return fail(r, "error: %v", err)
				}
				if ans.Verified != nil {
					ok := len(ans.Verified.Unverified) == 0
					r.Verified = &ok
				}
				text := ans.Text
				nums := Numbers(text)
				for _, ch := range checks {
					if ch.Name != "" {
						if !strings.Contains(strings.ToLower(text), strings.ToLower(ch.Name)) {
							return fail(r, "no %s (%s)", ch.Label, ch.Name)
						}
					} else if !hasNear(nums, ch.Number) {
						return fail(r, "no %s ₹%.0f in %q", ch.Label, ch.Number, clip(ans.Headline, 90))
					}
				}
				if !inScript(text, c.Lang) {
					return fail(r, "reply not in %s", c.Lang)
				}
				r.Pass = true
				return r
			}})
		}
	case llm.Vision:
		for _, c := range Bills {
			c := c
			jobs = append(jobs, job{"bill: " + c.File, func(ctx context.Context, a *assistant.Assistant) Result {
				data, err := os.ReadFile(filepath.Join(o.Samples, c.File))
				if err != nil {
					return fail(Result{}, "sample: %v", err)
				}
				start := time.Now()
				pv, err := a.ExtractBill(ctx, o.req(""), c.File, mimeOf(c.File), data)
				r := costOf(pv.Cost, start)
				switch {
				case err != nil:
					return fail(r, "error: %v", err)
				case pv.Extract == nil:
					return fail(r, "not read: %s", strings.Join(pv.Errors, "; "))
				}
				x := pv.Extract
				if c.New {
					if x.SupplierLedger != "NEW" {
						return fail(r, "matched an unknown shop to %q", x.SupplierLedger)
					}
					r.Pass = true
					return r
				}
				switch {
				case x.SupplierLedger != c.Supplier:
					return fail(r, "supplier %q, want %q", x.SupplierLedger, c.Supplier)
				case math.Abs(x.Total-c.Total) > 1:
					return fail(r, "total %.2f, want %.2f", x.Total, c.Total)
				case norm(x.InvoiceNumber) != norm(c.Invoice):
					return fail(r, "invoice %q, want %q", x.InvoiceNumber, c.Invoice)
				case c.Warning != "" && !anyMatch(pv.Warnings, c.Warning):
					return fail(r, "missed the overcharge (warnings: %s)", strings.Join(pv.Warnings, "; "))
				}
				r.Pass = true
				return r
			}})
		}
	}
	return jobs
}

// truth works out the expected figures from the books, in its own rolled-back transaction.
func truth(ctx context.Context, a *assistant.Assistant, r assistant.Request, c AnalyzeCase, out *[]Check) error {
	return a.DB(ctx, func(tx pgx.Tx) error {
		v, err := c.Truth(ctx, tx, r.CompanyGUID, r.Today)
		*out = v
		return err
	})
}

// counterparty and bankOf read a drafted Payment or Receipt: a Payment
// debits the party and credits the bank, a Receipt the other way round.
func counterparty(v posting.Voucher) string {
	if len(v.Entries) != 2 {
		return ""
	}
	if v.Type == "Receipt" {
		return v.Entries[1].Ledger
	}
	return v.Entries[0].Ledger
}

func bankOf(v posting.Voucher) string {
	if len(v.Entries) != 2 {
		return ""
	}
	if v.Type == "Receipt" {
		return v.Entries[0].Ledger
	}
	return v.Entries[1].Ledger
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func norm(s string) string {
	return strings.ToUpper(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s))
}

func anyMatch(xs []string, pattern string) bool {
	re := regexp.MustCompile(pattern)
	for _, x := range xs {
		if re.MatchString(x) {
			return true
		}
	}
	return false
}

func mimeOf(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".pdf":
		return "application/pdf"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	}
	return "image/jpeg"
}

// inScript checks the reply is written in the language asked for.
func inScript(s, lang string) bool {
	var ta, hi int
	for _, r := range s {
		switch {
		case r >= 0x0B80 && r <= 0x0BFF:
			ta++
		case r >= 0x0900 && r <= 0x097F:
			hi++
		}
	}
	switch lang {
	case "ta":
		return ta >= 10
	case "hi":
		return hi >= 10
	}
	return ta < 10 && hi < 10
}

var reAmount = regexp.MustCompile(`(?i)(-?\d[\d,]*(?:\.\d+)?)\s*(crores?|cr\b|lakhs?|lacs?|लाख|करोड़|லட்சம்|கோடி|k\b|thousand)?`)

// Numbers reads every amount in a reply, turning "₹22.4 lakh" or "1.2 crore" into rupees.
func Numbers(s string) []float64 {
	var out []float64
	for _, m := range reAmount.FindAllStringSubmatch(s, -1) {
		v, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", ""), 64)
		if err != nil {
			continue
		}
		switch u := strings.ToLower(m[2]); {
		case strings.HasPrefix(u, "cr") || u == "करोड़" || u == "கோடி":
			v *= 1e7
		case strings.HasPrefix(u, "lak") || strings.HasPrefix(u, "lac") || u == "लाख" || u == "லட்சம்":
			v *= 1e5
		case u == "k" || u == "thousand":
			v *= 1e3
		}
		out = append(out, v)
	}
	return out
}

func hasNear(nums []float64, want float64) bool {
	for _, n := range nums {
		if math.Abs(math.Abs(n)-math.Abs(want)) <= math.Max(1, math.Abs(want)*0.01) {
			return true
		}
	}
	return false
}

// Summary is one model's score in one role.
type Summary struct {
	Model, Role       string
	Cases, Passed     int // a case passes only if it passed in every run (pass^k)
	RunPassRate       float64
	USDPerTask        float64
	LatencyP50MS      int64
	InTokens, OutToks float64
	VerifiedRate      float64 // analysis only; -1 when not applicable
}

func Summarize(rs []Result) []Summary {
	type key struct{ m, r string }
	group := map[key][]Result{}
	var order []key
	for _, r := range rs {
		k := key{r.Model, r.Role}
		if _, ok := group[k]; !ok {
			order = append(order, k)
		}
		group[k] = append(group[k], r)
	}
	var out []Summary
	for _, k := range order {
		g := group[k]
		s := Summary{Model: k.m, Role: k.r, VerifiedRate: -1}
		byCase := map[string]bool{}
		var lat []int64
		var passes, ver, verN int
		for _, r := range g {
			if prev, ok := byCase[r.Case]; ok {
				byCase[r.Case] = prev && r.Pass
			} else {
				byCase[r.Case] = r.Pass
			}
			if r.Pass {
				passes++
			}
			s.USDPerTask += r.USD
			s.InTokens += float64(r.In)
			s.OutToks += float64(r.Out)
			lat = append(lat, r.LatencyMS)
			if r.Verified != nil {
				verN++
				if *r.Verified {
					ver++
				}
			}
		}
		n := float64(len(g))
		s.Cases = len(byCase)
		for _, ok := range byCase {
			if ok {
				s.Passed++
			}
		}
		s.RunPassRate = float64(passes) / n
		s.USDPerTask /= n
		s.InTokens /= n
		s.OutToks /= n
		sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
		s.LatencyP50MS = lat[len(lat)/2]
		if verN > 0 {
			s.VerifiedRate = float64(ver) / float64(verN)
		}
		out = append(out, s)
	}
	return out
}

// Markdown renders the summaries as a table.
func Markdown(ss []Summary) string {
	var b strings.Builder
	b.WriteString("| Model | Role | Passed | Cost per task | Per 1,000 tasks | Median time | Tokens in / out | Figures verified |\n|---|---|---|---|---|---|---|---|\n")
	for _, s := range ss {
		ver := ""
		if s.VerifiedRate >= 0 {
			ver = fmt.Sprintf("%.0f%%", s.VerifiedRate*100)
		}
		fmt.Fprintf(&b, "| %s | %s | %d/%d | $%.5f | $%.2f | %.1fs | %.0f / %.0f | %s |\n", s.Model, s.Role, s.Passed, s.Cases,
			s.USDPerTask, s.USDPerTask*1000, float64(s.LatencyP50MS)/1000, s.InTokens, s.OutToks, ver)
	}
	return b.String()
}
