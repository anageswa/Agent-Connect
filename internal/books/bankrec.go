package books

import (
	"context"
	"math"
	"regexp"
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
	Suggestion string        `json:"suggestion,omitempty"` // ready-to-preview draft text; empty when nothing should be posted
	Party      string        `json:"party,omitempty"`
	// Kind says what the line most likely is, so it isn't drafted blindly:
	//   missing      an ordinary entry not yet in Tally (draft it)
	//   bounce       a cheque deposit and its return; they cancel out, nothing to post
	//   bounce_reverse  a returned cheque whose receipt is already in Tally (reverse it)
	//   duplicate    same party, same amount paid again within a week (ask for a refund)
	//   charges      bank charges
	//   unknown_in   money in from someone who isn't a ledger in Tally (find out who)
	Kind    string `json:"kind"`
	Related string `json:"related,omitempty"` // date of the paired or earlier line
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
	matchedParty := map[int]string{} // statement line -> party of the voucher it matched
	for _, m := range rec.Matched {
		for i := range lines {
			if lines[i] == m.Line {
				matchedParty[i] = m.Book.Party
			}
		}
	}
	partyOf := func(i int) string {
		if p, ok := matchedParty[i]; ok && p != "" {
			return p
		}
		if p, ok := MatchLedger(parties, lines[i].Desc); ok {
			return p.Name
		}
		return ""
	}
	kind, related := classifyUnmatched(lines, parsed, lineDone, partyOf)
	for i, l := range lines {
		if lineDone[i] {
			continue
		}
		u := RecUnmatched{Line: l, Kind: kind[i], Related: related[i]}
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
		switch u.Kind {
		case "bounce", "duplicate":
			rec.OnlyInStatement = append(rec.OnlyInStatement, u) // nothing to post as it stands
			continue
		case "bounce_reverse":
			u.Suggestion = "Paid " + INR(-l.Amount) + " to " + who + " from " + bank + when + " — cheque returned unpaid, reversing the receipt: " + strings.TrimSpace(l.Desc)
			rec.OnlyInStatement = append(rec.OnlyInStatement, u)
			continue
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

var (
	reBounce  = regexp.MustCompile(`(?i)\b(RETURN|RTN|RETD|BOUNCE|DISHONOU?R|UNPAID|INSUFF)`)
	reCharges = regexp.MustCompile(`(?i)\b(CHARGES?|CHGS|FEES?|COMMISSION|SMS ALERT|CHRG)\b`)
)

// classifyUnmatched says what each unmatched statement line most likely is.
// lineDone marks lines already matched to Tally.
func classifyUnmatched(lines []StatementLine, dates []time.Time, lineDone []bool, partyOf func(int) string) (kind, related []string) {
	kind, related = make([]string, len(lines)), make([]string, len(lines))
	near := func(a, b int, days float64) bool {
		return !dates[a].IsZero() && !dates[b].IsZero() && math.Abs(dates[a].Sub(dates[b]).Hours()/24) <= days
	}
	same := func(a, b int) bool { return math.Abs(math.Abs(lines[a].Amount)-math.Abs(lines[b].Amount)) < 0.01 }
	for i, l := range lines {
		if lineDone[i] || kind[i] != "" {
			continue
		}
		switch {
		case l.Amount < 0 && reBounce.MatchString(l.Desc) && !reCharges.MatchString(l.Desc):
			kind[i] = "missing"
			for j, d := range lines { // the deposit this return undoes
				if j != i && d.Amount > 0 && same(i, j) && near(i, j, 10) && !dates[j].After(dates[i]) {
					related[i], related[j] = d.Date, l.Date
					if lineDone[j] {
						kind[i] = "bounce_reverse" // the receipt is already in Tally
					} else {
						kind[i], kind[j] = "bounce", "bounce"
					}
					break
				}
			}
		case l.Amount < 0 && reCharges.MatchString(l.Desc):
			kind[i] = "charges"
		case l.Amount < 0:
			kind[i] = "missing"
			if p := partyOf(i); p != "" {
				for j := range lines {
					if j != i && lines[j].Amount < 0 && same(i, j) && near(i, j, 7) && partyOf(j) == p &&
						(lineDone[j] || dates[j].Before(dates[i]) || (dates[j].Equal(dates[i]) && j < i)) {
						kind[i], related[i] = "duplicate", lines[j].Date
						break
					}
				}
			}
		default:
			kind[i] = "missing"
			if partyOf(i) == "" {
				kind[i] = "unknown_in"
			}
		}
	}
	return kind, related
}
