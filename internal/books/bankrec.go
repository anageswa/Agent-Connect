package books

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// StatementLine is one bank statement row, parsed on the user's device.
// Amount is positive for money in (credit), negative for money out.
type StatementLine struct {
	Date   string  `json:"date"` // YYYY-MM-DD
	Desc   string  `json:"desc"`
	Amount float64 `json:"amount"`
}

type RecMatch struct {
	Line     StatementLine `json:"line"`
	Book     VoucherRow    `json:"book"`
	DaysDiff int           `json:"days_diff"`
}

type RecUnmatched struct {
	Line       StatementLine `json:"line"`
	Suggestion string        `json:"suggestion"` // ready-to-preview draft text
	Party      string        `json:"party,omitempty"`
}

type Reconciliation struct {
	BankLedger      string         `json:"bank_ledger"`
	Matched         []RecMatch     `json:"matched"`
	OnlyInStatement []RecUnmatched `json:"only_in_statement"` // not yet in books: draft entries
	OnlyInBooks     []VoucherRow   `json:"only_in_books"`     // e.g. cheques not yet cleared
	StatementNet    float64        `json:"statement_net"`
	Source          Source         `json:"-"`
}

// Reconcile matches statement lines to the bank ledger's entries: same amount
// and direction, dated within 4 days, nearest date first, one-to-one.
func Reconcile(ctx context.Context, tx pgx.Tx, company, bank string, lines []StatementLine) (Reconciliation, error) {
	rec := Reconciliation{BankLedger: bank, Matched: []RecMatch{}, OnlyInStatement: []RecUnmatched{}, OnlyInBooks: []VoucherRow{}}
	if len(lines) == 0 {
		return rec, nil
	}
	lo, hi := time.Time{}, time.Time{}
	parsed := make([]time.Time, len(lines))
	for i, l := range lines {
		d, err := time.Parse("2006-01-02", l.Date)
		if err != nil {
			continue
		}
		parsed[i] = d
		if lo.IsZero() || d.Before(lo) {
			lo = d
		}
		if d.After(hi) {
			hi = d
		}
		rec.StatementNet += l.Amount
	}
	st, err := LedgerStatement(ctx, tx, company, bank, Period{From: lo.AddDate(0, 0, -5), To: hi.AddDate(0, 0, 5)}, 20000)
	if err != nil {
		return rec, err
	}
	ledgers, err := Ledgers(ctx, tx, company)
	if err != nil {
		return rec, err
	}
	used := make([]bool, len(st.Rows))
	bookDates := make([]time.Time, len(st.Rows))
	for j, b := range st.Rows {
		bookDates[j], _ = time.Parse("2 Jan 2006", b.Date)
	}
	type cand struct{ i, j, diff int }
	var cands []cand
	for i, l := range lines {
		if parsed[i].IsZero() {
			continue
		}
		for j, b := range st.Rows {
			bookIn := b.Debit // a debit to the bank ledger is money in
			bookOut := b.Credit
			amt := math.Round(math.Abs(l.Amount)*100) / 100
			if (l.Amount > 0 && math.Abs(bookIn-amt) < 0.01) || (l.Amount < 0 && math.Abs(bookOut-amt) < 0.01) {
				diff := int(math.Abs(parsed[i].Sub(bookDates[j]).Hours() / 24))
				if diff <= 4 {
					cands = append(cands, cand{i, j, diff})
				}
			}
		}
	}
	sort.Slice(cands, func(a, b int) bool { return cands[a].diff < cands[b].diff })
	lineDone := make([]bool, len(lines))
	for _, c := range cands {
		if lineDone[c.i] || used[c.j] {
			continue
		}
		lineDone[c.i], used[c.j] = true, true
		rec.Matched = append(rec.Matched, RecMatch{lines[c.i], st.Rows[c.j], c.diff})
	}
	var parties []Ledger
	for _, l := range ledgers {
		if l.Group != "Bank Accounts" && l.Group != "Cash-in-Hand" {
			parties = append(parties, l)
		}
	}
	for i, l := range lines {
		if lineDone[i] {
			continue
		}
		u := RecUnmatched{Line: l}
		if p, ok := MatchLedger(parties, l.Desc); ok {
			u.Party = p.Name
		}
		when := ""
		if !parsed[i].IsZero() {
			when = " on " + parsed[i].Format("2 Jan")
		}
		who := u.Party
		if who == "" {
			who = "?"
		}
		if l.Amount > 0 {
			u.Suggestion = "Received " + INR(l.Amount) + " from " + who + " into " + bank + when + " — " + strings.TrimSpace(l.Desc)
		} else {
			u.Suggestion = "Paid " + INR(-l.Amount) + " to " + who + " from " + bank + when + " — " + strings.TrimSpace(l.Desc)
		}
		rec.OnlyInStatement = append(rec.OnlyInStatement, u)
	}
	for j, b := range st.Rows {
		if !used[j] && !bookDates[j].Before(lo) && !bookDates[j].After(hi) {
			rec.OnlyInBooks = append(rec.OnlyInBooks, b)
		}
	}
	rec.StatementNet = round(rec.StatementNet)
	rec.Source = Source{"Bank reconciliation", bank + ", " + lo.Format("2 Jan") + " – " + hi.Format("2 Jan 2006"), len(st.Rows)}
	return rec, nil
}
