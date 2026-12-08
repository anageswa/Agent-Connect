// Package books computes reports from synced Tally data. It is the single
// source of every number the product shows: the web UI, the rule-based
// answers and the AI's tools all call these functions, so "the AI writes,
// SQL computes" holds by construction.
//
// All functions take a pgx.Tx that already has app.tenant_id set, so
// Postgres row-level security scopes every query to one customer.
package books

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Tally sign convention: negative amount = debit, positive = credit.
const base = `
WITH RECURSIVE
led AS (
  SELECT COALESCE(NULLIF(data->>'name',''), data->'name.list'->0->>'name', data->>'@name') AS name,
         trim(COALESCE(data->>'parent','')) AS parent,
         COALESCE(NULLIF(regexp_replace(COALESCE(data->>'openingbalance',''),'[^0-9.\-]','','g'),'')::numeric, 0) AS opening
  FROM app.records WHERE company_guid = $1 AND kind = 'ledger' AND deleted_at IS NULL),
grp AS (
  SELECT COALESCE(NULLIF(data->>'name',''), data->'name.list'->0->>'name', data->>'@name') AS name,
         trim(COALESCE(data->>'parent','')) AS parent
  FROM app.records WHERE company_guid = $1 AND kind = 'group' AND deleted_at IS NULL),
g (name, root) AS (
  SELECT name, name FROM grp WHERE parent IN ('', 'Primary') AND name <> 'Primary'
  UNION ALL
  SELECT grp.name, g.root FROM grp JOIN g ON grp.parent = g.name AND grp.name <> g.name),
lr AS (SELECT led.name, led.opening, COALESCE((SELECT g.root FROM g WHERE g.name = led.parent LIMIT 1), led.parent) AS root FROM led),
ent AS (
  SELECT r.guid, to_date(r.data->>'date','YYYYMMDD') AS d, r.data->>'vouchertypename' AS vtype,
         r.data->>'vouchernumber' AS vno, COALESCE(r.data->>'partyledgername','') AS party,
         COALESCE(r.data->>'narration','') AS narration, e->>'ledgername' AS ledger,
         COALESCE(NULLIF(regexp_replace(COALESCE(e->>'amount',''),'[^0-9.\-]','','g'),'')::numeric, 0) AS amt
  FROM app.records r,
       jsonb_array_elements(COALESCE(r.data->'allledgerentries.list', r.data->'ledgerentries.list', '[]'::jsonb)) e
  WHERE r.company_guid = $1 AND r.kind = 'voucher' AND r.deleted_at IS NULL
    AND COALESCE(r.data->>'iscancelled','No') <> 'Yes' AND COALESCE(r.data->>'isoptional','No') <> 'Yes'
    AND COALESCE(r.data->>'vouchertypename','') NOT ILIKE '%order%' AND COALESCE(r.data->>'vouchertypename','') NOT ILIKE '%quotation%'),
el AS (SELECT ent.*, lr.root FROM ent LEFT JOIN lr ON lr.name = ent.ledger)
`

// Source says where a figure came from, so every answer is traceable.
type Source struct {
	Report   string `json:"report"`
	Detail   string `json:"detail"`
	Vouchers int    `json:"vouchers"`
}

type Period struct {
	From, To time.Time
	Label    string
}

func (p Period) String() string {
	return p.From.Format("2 Jan 2006") + " – " + p.To.Format("2 Jan 2006")
}

type Company struct {
	GUID, Name string
	LastSync   time.Time
	Region     string // IN | AE
}

func Companies(ctx context.Context, tx pgx.Tx) ([]Company, error) {
	rows, err := tx.Query(ctx, `SELECT guid, name, last_sync_at, region FROM app.companies ORDER BY name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Company, error) {
		var c Company
		return c, r.Scan(&c.GUID, &c.Name, &c.LastSync, &c.Region)
	})
}

// DataVersion changes whenever any synced record changes; cached answers are
// keyed by it, so a cache hit can never be stale.
func DataVersion(ctx context.Context, tx pgx.Tx, company string) (string, error) {
	var maxAlter, n int64
	var last time.Time
	err := tx.QueryRow(ctx, `SELECT COALESCE(max(alter_id),0), count(*), COALESCE(max(synced_at), 'epoch') FROM app.records WHERE company_guid = $1`, company).
		Scan(&maxAlter, &n, &last)
	return fmt.Sprintf("%d.%d.%d", maxAlter, n, last.UnixMilli()), err
}

func BooksFrom(ctx context.Context, tx pgx.Tx, company string) (time.Time, error) {
	var d *time.Time
	err := tx.QueryRow(ctx, base+`SELECT min(d) FROM ent`, company).Scan(&d)
	if d == nil {
		return time.Date(time.Now().Year(), 4, 1, 0, 0, 0, 0, time.UTC), err
	}
	return *d, err
}

type Ledger struct {
	Name  string `json:"name"`
	Group string `json:"group"`
}

func Ledgers(ctx context.Context, tx pgx.Tx, company string) ([]Ledger, error) {
	rows, err := tx.Query(ctx, base+`SELECT name, COALESCE(root,'') FROM lr ORDER BY name`, company)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Ledger, error) {
		var l Ledger
		return l, r.Scan(&l.Name, &l.Group)
	})
}

// ---------- Profit & loss ----------

type PnL struct {
	Period          string  `json:"period"`
	Sales           float64 `json:"sales"`
	Purchases       float64 `json:"purchases"`
	DirectExpenses  float64 `json:"direct_expenses"`
	GrossProfit     float64 `json:"gross_profit"`
	OtherIncome     float64 `json:"other_income"`
	IndirectExpense float64 `json:"indirect_expenses"`
	NetProfit       float64 `json:"net_profit"`
	NetMarginPct    float64 `json:"net_margin_pct"`
	Note            string  `json:"note"`
	Source          Source  `json:"-"`
}

func ProfitAndLoss(ctx context.Context, tx pgx.Tx, company string, p Period) (PnL, error) {
	var r PnL
	var n int
	err := tx.QueryRow(ctx, base+`
		SELECT COALESCE(sum(amt) FILTER (WHERE root = 'Sales Accounts'),0),
		       COALESCE(-sum(amt) FILTER (WHERE root = 'Purchase Accounts'),0),
		       COALESCE(-sum(amt) FILTER (WHERE root = 'Direct Expenses'),0),
		       COALESCE(sum(amt) FILTER (WHERE root IN ('Direct Incomes','Indirect Incomes')),0),
		       COALESCE(-sum(amt) FILTER (WHERE root = 'Indirect Expenses'),0),
		       count(DISTINCT guid)
		FROM el WHERE d BETWEEN $2 AND $3`, company, p.From, p.To).
		Scan(&r.Sales, &r.Purchases, &r.DirectExpenses, &r.OtherIncome, &r.IndirectExpense, &n)
	r.Period = p.String()
	r.GrossProfit = r.Sales - r.Purchases - r.DirectExpenses
	r.NetProfit = r.GrossProfit + r.OtherIncome - r.IndirectExpense
	if r.Sales != 0 {
		r.NetMarginPct = math.Round(r.NetProfit/r.Sales*1000) / 10
	}
	r.Note = "Before stock adjustment and depreciation (closing stock not yet synced)."
	r.Source = Source{"Profit & Loss", "ledger groups Sales/Purchase/Expenses/Income, " + p.String(), n}
	return r, err
}

// ---------- Balances ----------

type Position struct {
	AsOf        string  `json:"as_of"`
	BankAndCash float64 `json:"bank_and_cash"`
	Receivables float64 `json:"receivables"`
	Payables    float64 `json:"payables"`
	Accounts    []Bal   `json:"bank_accounts"`
	Source      Source  `json:"-"`
}

type Bal struct {
	Name    string  `json:"name"`
	Balance float64 `json:"balance"`
}

func CashPosition(ctx context.Context, tx pgx.Tx, company string, asOf time.Time) (Position, error) {
	p := Position{AsOf: asOf.Format("2 Jan 2006")}
	rows, err := tx.Query(ctx, base+`
		SELECT lr.name, lr.root, -(lr.opening + COALESCE((SELECT sum(amt) FROM ent WHERE ent.ledger = lr.name AND ent.d <= $2),0))
		FROM lr WHERE lr.root IN ('Bank Accounts','Cash-in-Hand','Sundry Debtors','Sundry Creditors','Bank OD A/c')`, company, asOf)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var name, root string
		var bal float64
		if err := rows.Scan(&name, &root, &bal); err != nil {
			return p, err
		}
		switch root {
		case "Bank Accounts", "Cash-in-Hand", "Bank OD A/c":
			p.BankAndCash += bal
			p.Accounts = append(p.Accounts, Bal{name, round(bal)})
		// Only what parties actually owe / are owed; advances are not netted,
		// so these totals equal the ageing reports.
		case "Sundry Debtors":
			p.Receivables += max(bal, 0)
		case "Sundry Creditors":
			p.Payables += max(-bal, 0)
		}
	}
	p.BankAndCash, p.Receivables, p.Payables = round(p.BankAndCash), round(p.Receivables), round(p.Payables)
	sort.Slice(p.Accounts, func(i, j int) bool { return p.Accounts[i].Balance > p.Accounts[j].Balance })
	p.Source = Source{"Balances", "closing balances of bank, cash, debtor and creditor ledgers as of " + p.AsOf, 0}
	return p, rows.Err()
}

// ---------- Monthly trend ----------

type Month struct {
	Month     string  `json:"month"`
	Sales     float64 `json:"sales"`
	Purchases float64 `json:"purchases"`
	Expenses  float64 `json:"expenses"`
}

func Monthly(ctx context.Context, tx pgx.Tx, company string, p Period) ([]Month, Source, error) {
	rows, err := tx.Query(ctx, base+`
		SELECT to_char(m, 'Mon YY'),
		       COALESCE((SELECT sum(amt) FROM el WHERE root='Sales Accounts' AND date_trunc('month', d) = m),0),
		       COALESCE((SELECT -sum(amt) FROM el WHERE root='Purchase Accounts' AND date_trunc('month', d) = m),0),
		       COALESCE((SELECT -sum(amt) FROM el WHERE root IN ('Direct Expenses','Indirect Expenses') AND date_trunc('month', d) = m),0)
		FROM generate_series(date_trunc('month', $2::date), date_trunc('month', $3::date), interval '1 month') m
		ORDER BY m`, company, p.From, p.To)
	if err != nil {
		return nil, Source{}, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Month, error) {
		var m Month
		err := r.Scan(&m.Month, &m.Sales, &m.Purchases, &m.Expenses)
		m.Sales, m.Purchases, m.Expenses = round(m.Sales), round(m.Purchases), round(m.Expenses)
		return m, err
	})
	return out, Source{"Monthly trend", "sales, purchases and expenses by month, " + p.String(), 0}, err
}

// ---------- Receivables / payables ageing (FIFO) ----------

type PartyDue struct {
	Party       string  `json:"party"`
	Outstanding float64 `json:"outstanding"`
	Current     float64 `json:"d0_30"`
	D31         float64 `json:"d31_60"`
	D61         float64 `json:"d61_90"`
	D90         float64 `json:"d90_plus"`
	OldestDays  int     `json:"oldest_days"`
	LastPayment string  `json:"last_payment,omitempty"`
}

type Ageing struct {
	AsOf    string     `json:"as_of"`
	Total   float64    `json:"total"`
	Buckets [4]float64 `json:"buckets"` // 0-30, 31-60, 61-90, 90+
	Parties []PartyDue `json:"parties"`
	Source  Source     `json:"-"`
}

// ---------- Top parties / expenses ----------

type Amount struct {
	Name   string  `json:"name"`
	Amount float64 `json:"amount"`
	Count  int     `json:"vouchers"`
}

// TopParties: customers by sales or suppliers by purchases in the period.
func TopParties(ctx context.Context, tx pgx.Tx, company string, p Period, suppliers bool, limit int) ([]Amount, Source, error) {
	q := base + `SELECT ledger, -sum(amt), count(DISTINCT guid) FROM el WHERE root='Sundry Debtors' AND vtype ILIKE 'sales%' AND d BETWEEN $2 AND $3 GROUP BY 1 ORDER BY 2 DESC LIMIT $4`
	label := "Top customers by sales"
	if suppliers {
		q = base + `SELECT ledger, sum(amt), count(DISTINCT guid) FROM el WHERE root='Sundry Creditors' AND vtype ILIKE 'purchase%' AND d BETWEEN $2 AND $3 GROUP BY 1 ORDER BY 2 DESC LIMIT $4`
		label = "Top suppliers by purchases"
	}
	out, err := amounts(ctx, tx, q, company, p.From, p.To, limit)
	return out, Source{label, p.String(), sumCount(out)}, err
}

func Expenses(ctx context.Context, tx pgx.Tx, company string, p Period, limit int) ([]Amount, Source, error) {
	out, err := amounts(ctx, tx, base+`SELECT ledger, -sum(amt), count(DISTINCT guid) FROM el WHERE root IN ('Indirect Expenses','Direct Expenses') AND d BETWEEN $2 AND $3 GROUP BY 1 ORDER BY 2 DESC LIMIT $4`,
		company, p.From, p.To, limit)
	return out, Source{"Expenses by head", "Direct + Indirect Expenses ledgers, " + p.String(), sumCount(out)}, err
}

func amounts(ctx context.Context, tx pgx.Tx, q string, args ...any) ([]Amount, error) {
	rows, err := tx.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Amount, error) {
		var a Amount
		err := r.Scan(&a.Name, &a.Amount, &a.Count)
		a.Amount = round(a.Amount)
		return a, err
	})
}

func sumCount(a []Amount) int {
	n := 0
	for _, x := range a {
		n += x.Count
	}
	return n
}

// ---------- Day book / ledger statement / search ----------

type VoucherRow struct {
	GUID      string  `json:"guid"`
	Date      string  `json:"date"`
	Type      string  `json:"type"`
	Number    string  `json:"number"`
	Party     string  `json:"party"`
	Narration string  `json:"narration"`
	Amount    float64 `json:"amount"`
	Debit     float64 `json:"debit,omitempty"`
	Credit    float64 `json:"credit,omitempty"`
	Balance   float64 `json:"balance,omitempty"`
}

func DayBook(ctx context.Context, tx pgx.Tx, company string, p Period, text string, limit int) ([]VoucherRow, Source, error) {
	rows, err := tx.Query(ctx, base+`
		SELECT guid, d, vtype, COALESCE(vno,''), party, narration, sum(amt) FILTER (WHERE amt > 0)
		FROM ent WHERE d BETWEEN $2 AND $3 AND ($4 = '' OR narration ILIKE '%'||$4||'%' OR party ILIKE '%'||$4||'%' OR ledger ILIKE '%'||$4||'%')
		GROUP BY guid, d, vtype, vno, party, narration ORDER BY d DESC, vno DESC LIMIT $5`, company, p.From, p.To, text, limit)
	if err != nil {
		return nil, Source{}, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (VoucherRow, error) {
		var v VoucherRow
		var d time.Time
		var amt *float64
		err := r.Scan(&v.GUID, &d, &v.Type, &v.Number, &v.Party, &v.Narration, &amt)
		v.Date = d.Format("2 Jan 2006")
		if amt != nil {
			v.Amount = round(*amt)
		}
		return v, err
	})
	detail := p.String()
	if text != "" {
		detail += `, matching "` + text + `"`
	}
	return out, Source{"Day book", detail, len(out)}, err
}

type Statement struct {
	Ledger  string       `json:"ledger"`
	Group   string       `json:"group"`
	Opening float64      `json:"opening"` // positive = debit
	Closing float64      `json:"closing"`
	Rows    []VoucherRow `json:"rows"`
	Source  Source       `json:"-"`
}

func LedgerStatement(ctx context.Context, tx pgx.Tx, company, ledger string, p Period, limit int) (Statement, error) {
	st := Statement{Ledger: ledger}
	var opening float64
	err := tx.QueryRow(ctx, base+`
		SELECT COALESCE(lr.root,''), -(lr.opening + COALESCE((SELECT sum(amt) FROM ent WHERE ent.ledger = lr.name AND ent.d < $3),0))
		FROM lr WHERE lr.name = $2`, company, ledger, p.From).Scan(&st.Group, &opening)
	if err == pgx.ErrNoRows {
		return st, fmt.Errorf("no ledger named %q", ledger)
	}
	if err != nil {
		return st, err
	}
	st.Opening = round(opening)
	rows, err := tx.Query(ctx, base+`
		SELECT guid, d, vtype, COALESCE(vno,''), party, narration, amt FROM ent
		WHERE ledger = $2 AND d BETWEEN $3 AND $4 ORDER BY d, vno LIMIT $5`, company, ledger, p.From, p.To, limit)
	if err != nil {
		return st, err
	}
	bal := opening
	st.Rows, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (VoucherRow, error) {
		var v VoucherRow
		var d time.Time
		var amt float64
		err := r.Scan(&v.GUID, &d, &v.Type, &v.Number, &v.Party, &v.Narration, &amt)
		v.Date = d.Format("2 Jan 2006")
		if amt < 0 {
			v.Debit = round(-amt)
		} else {
			v.Credit = round(amt)
		}
		bal -= amt
		v.Balance = round(bal)
		return v, err
	})
	st.Closing = round(bal)
	st.Source = Source{"Ledger statement", ledger + ", " + p.String(), len(st.Rows)}
	return st, err
}

// ---------- helpers ----------

func round(v float64) float64 { return math.Round(v*100) / 100 }

// MatchLedger finds the ledger a free-text mention most likely refers to.
func MatchLedger(ledgers []Ledger, text string, groups ...string) (Ledger, bool) {
	return matchLedger(ledgers, text, false, groups)
}

// MatchLedgerAll is MatchLedger for entries that will be posted: a ledger
// counts only if every distinctive word of its name is in the text (a
// one-letter typo allowed). One shared word is not enough: "for Steel" must
// not pick "Bharat Steel Supplies", and "Khan Enterprises" must not pick
// "Khan Hardware".
func MatchLedgerAll(ledgers []Ledger, text string, groups ...string) (Ledger, bool) {
	return matchLedger(ledgers, text, true, groups)
}

func matchLedger(ledgers []Ledger, text string, all bool, groups []string) (Ledger, bool) {
	t := " " + normalize(text) + " "
	best, bestScore := Ledger{}, 0
	for _, l := range ledgers {
		if len(groups) > 0 && !contains(groups, l.Group) {
			continue
		}
		n := normalize(l.Name)
		score := 0
		if strings.Contains(t, " "+n+" ") {
			score = 100 + len(n)
		} else {
			missed := false
			for _, w := range strings.Fields(n) {
				switch {
				case stop[w] || shortGeneric[w] || len(w) < 2:
				case len(w) < 4: // "Om" in "Om Logistics": not scored, but a strict match needs it
					if all && !strings.Contains(t, " "+w+" ") {
						missed = true
					}
				case strings.Contains(t, " "+w+" "):
					score += len(w)
				case typoIn(t, w):
					score += len(w) - 1 // "Kham" for "Khan": counts, a little less than an exact word
				default:
					missed = true
				}
			}
			if all && missed {
				score = 0
			}
		}
		if score > bestScore {
			best, bestScore = l, score
		}
	}
	return best, bestScore >= 4
}

// typoIn reports whether text has a word one edit away from w (same first
// letter, so short names don't drift to unrelated ones).
func typoIn(text, w string) bool {
	for _, x := range strings.Fields(text) {
		if x[0] == w[0] && len(x) >= 4 && oneEdit(x, w) {
			return true
		}
	}
	return false
}

// oneEdit: a and b differ by exactly one substitution, insertion or deletion.
func oneEdit(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(b)-len(a) > 1 || a == b {
		return false
	}
	i := 0
	for i < len(a) && a[i] == b[i] {
		i++
	}
	if len(a) == len(b) {
		return a[i+1:] == b[i+1:]
	}
	return a[i:] == b[i+1:]
}

// shortGeneric are short words a name can carry that people leave out.
var shortGeneric = map[string]bool{"co": true, "and": true, "the": true, "of": true, "ltd": true, "pvt": true, "llp": true, "inc": true, "ac": true, "a": true, "c": true, "m": true, "s": true, "ms": true}

var stop = map[string]bool{"traders": true, "sons": true, "charges": true, "account": true, "current": true,
	"bank": true, "sales": true, "purchases": true, "domestic": true, "material": true, "supplies": true, "parts": true}

func normalize(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteRune(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
