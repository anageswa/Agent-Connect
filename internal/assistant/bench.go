package assistant

// Entry points for the model benchmark (internal/bench, `agentctl bench`).
// Each runs one AI role directly and skips the free rules, so a model is
// measured on exactly the work it would get in production.

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"agentlayer/internal/books"
	"agentlayer/internal/posting"
)

// BenchClassify sorts one question into an intent, as tier 2 does.
func (a *Assistant) BenchClassify(ctx context.Context, r Request) (intentName, lang, party string, cost *Cost, err error) {
	cost = &Cost{}
	in, err := a.classify(ctx, r, r.Question, cost)
	if in.Party != nil {
		party = *in.Party
	}
	return in.Intent, in.Language, party, cost, err
}

// BenchAnalyze answers one question with the analysis model and its tools.
func (a *Assistant) BenchAnalyze(ctx context.Context, r Request) (Answer, error) {
	start, cost := time.Now(), &Cost{}
	ans, err := a.agent(ctx, r, r.Question, cost)
	ans.Tier, ans.Cost, ans.LatencyMS = "agent", cost, time.Since(start).Milliseconds()
	return ans, err
}

// BenchWatch parses one alert request with the small model.
func (a *Assistant) BenchWatch(ctx context.Context, r Request) (books.WatchRule, string, *Cost) {
	cost := &Cost{}
	ledgers, items := a.watchMasters(ctx, r.CompanyGUID)
	p := a.parseWatchAI(ctx, r, r.Question, ledgers, items, cost)
	return p.Rule, p.Missing, cost
}

// BenchDraft turns one typed note into an entry with the small model.
// unknownParty is set when the model says the named party isn't in Tally.
func (a *Assistant) BenchDraft(ctx context.Context, r Request) (v posting.Voucher, confident bool, unknownParty string, cost *Cost, err error) {
	cost = &Cost{}
	var ledgers []books.Ledger
	if err = a.DB(ctx, func(tx pgx.Tx) error {
		var lerr error
		ledgers, lerr = books.Ledgers(ctx, tx, r.CompanyGUID)
		return lerr
	}); err != nil {
		return
	}
	v, confident, err = a.extractDraft(ctx, r, r.Question, ledgers, cost)
	var unknown *unknownPartyError
	if errors.As(err, &unknown) {
		unknownParty, err = strings.TrimSpace(unknown.Name), nil
		if unknownParty == "" {
			unknownParty = "?"
		}
	}
	return
}
