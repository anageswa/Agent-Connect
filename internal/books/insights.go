package books

// Insights: things in the books worth an owner's attention, computed with plain
// queries (no AI) so the morning briefing is instant and free. Each finder
// returns data; the assistant turns it into words in the user's language.

import (
	"context"
	"math"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
)

// PartyPayment is one payment to (or money returned to) a party.
type PartyPayment struct {
	GUID      string    `json:"guid"`
	Date      time.Time `json:"-"`
	Party     string    `json:"party"`
	Number    string    `json:"number"`
	Narration string    `json:"narration"`
	Amount    float64   `json:"amount"`
}

func partyPayments(ctx context.Context, tx pgx.Tx, company string, from, to time.Time, narration string) ([]PartyPayment, error) {
	rows, err := tx.Query(ctx, base+`
		SELECT guid, d, party, COALESCE(vno,''), narration, sum(-amt)
		FROM ent WHERE d BETWEEN $2 AND $3 AND vtype ILIKE 'payment%' AND party <> '' AND ledger = party AND amt < 0
		  AND ($4 = '' OR narration ~* $4)
		GROUP BY guid, d, party, vno, narration ORDER BY d, vno`, company, from, to, narration)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (PartyPayment, error) {
		var p PartyPayment
		err := r.Scan(&p.GUID, &p.Date, &p.Party, &p.Number, &p.Narration, &p.Amount)
		p.Amount = round(p.Amount)
		return p, err
	})
}

// Duplicate is the same amount paid to the same party twice within a week.
type Duplicate struct {
	Party         string       `json:"party"`
	Amount        float64      `json:"amount"`
	First, Second PartyPayment `json:"-"`
	Dates         [2]string    `json:"dates"`
}

func DuplicatePayments(ctx context.Context, tx pgx.Tx, company string, from, to time.Time) ([]Duplicate, error) {
	ps, err := partyPayments(ctx, tx, company, from.AddDate(0, 0, -7), to, "")
	if err != nil {
		return nil, err
	}
	var out []Duplicate
	used := map[string]bool{}
	for i, a := range ps {
		for _, b := range ps[i+1:] {
			if b.Date.Sub(a.Date) > 7*24*time.Hour {
				break
			}
			if b.Party == a.Party && math.Abs(a.Amount-b.Amount) < 0.01 && !used[a.GUID] && !used[b.GUID] && !b.Date.Before(from) &&
				!reBounce.MatchString(a.Narration) && !reBounce.MatchString(b.Narration) {
				used[a.GUID], used[b.GUID] = true, true
				out = append(out, Duplicate{a.Party, a.Amount, a, b, [2]string{a.Date.Format("2 Jan"), b.Date.Format("2 Jan")}})
			}
		}
	}
	return out, nil
}

// BouncedCheques are customer cheques recorded as returned unpaid.
func BouncedCheques(ctx context.Context, tx pgx.Tx, company string, from, to time.Time) ([]PartyPayment, error) {
	return partyPayments(ctx, tx, company, from, to, `(return|bounce|dishono|unpaid|insufficient)`)
}

// CashPayment is money paid out of a cash ledger.
type CashPayment struct {
	Date      string  `json:"date"`
	Number    string  `json:"number"`
	Ledger    string  `json:"ledger"` // what it was paid for
	Narration string  `json:"narration"`
	Amount    float64 `json:"amount"`
}

// CashPaymentsOver lists cash payments of at least min (Income-tax Act s.40A(3):
// over ₹10,000 in cash to one person in a day isn't deductible).
func CashPaymentsOver(ctx context.Context, tx pgx.Tx, company string, p Period, min float64) ([]CashPayment, error) {
	rows, err := tx.Query(ctx, base+`,
		cash AS (SELECT name FROM lr WHERE root = 'Cash-in-Hand' OR name = 'Cash'),
		bank AS (SELECT name FROM lr WHERE root = 'Bank Accounts')
		SELECT e.d, COALESCE(e.vno,''), COALESCE((SELECT o.ledger FROM ent o WHERE o.guid = e.guid AND o.amt < 0 ORDER BY o.amt LIMIT 1), ''), e.narration, e.amt
		FROM ent e WHERE e.d BETWEEN $2 AND $3 AND e.ledger IN (SELECT name FROM cash) AND e.amt >= $4
		  AND NOT EXISTS (SELECT 1 FROM ent o WHERE o.guid = e.guid AND o.ledger IN (SELECT name FROM bank))
		ORDER BY e.d DESC`, company, p.From, p.To, min)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (CashPayment, error) {
		var c CashPayment
		var d time.Time
		err := r.Scan(&d, &c.Number, &c.Ledger, &c.Narration, &c.Amount)
		c.Date, c.Amount = d.Format("2 Jan 2006"), round(c.Amount)
		return c, err
	})
}

// Spike is an expense ledger running well above its usual level.
type Spike struct {
	Ledger string  `json:"ledger"`
	Month  string  `json:"month"`
	Recent float64 `json:"recent"`
	Usual  float64 `json:"usual"` // average of the three months before
	Ratio  float64 `json:"ratio"`
}

// ExpenseSpikes compares the last complete month with the three before it.
func ExpenseSpikes(ctx context.Context, tx pgx.Tx, company string, asOf time.Time) ([]Spike, error) {
	last := time.Date(asOf.Year(), asOf.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
	rows, err := tx.Query(ctx, base+`
		SELECT e.ledger, sum(-e.amt) FILTER (WHERE e.d >= $3), sum(-e.amt) FILTER (WHERE e.d < $3) / 3
		FROM ent e JOIN lr ON lr.name = e.ledger
		WHERE lr.root IN ('Indirect Expenses','Direct Expenses') AND e.d >= $2 AND e.d < $4
		GROUP BY e.ledger`, company, last.AddDate(0, -3, 0), last, last.AddDate(0, 1, 0))
	if err != nil {
		return nil, err
	}
	var out []Spike
	for rows.Next() {
		var s Spike
		var recent, usual *float64
		if err := rows.Scan(&s.Ledger, &recent, &usual); err != nil {
			return nil, err
		}
		if recent == nil || usual == nil || *usual <= 0 {
			continue
		}
		s.Recent, s.Usual, s.Month = round(*recent), round(*usual), last.Format("January")
		s.Ratio = math.Round(s.Recent/s.Usual*10) / 10
		if s.Ratio >= 1.4 && s.Recent-s.Usual >= 10000 {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Recent-out[i].Usual > out[j].Recent-out[j].Usual })
	return out, rows.Err()
}

// PriceChange is a supplier charging a different rate for the same item.
type PriceChange struct {
	Party string  `json:"party"`
	Item  string  `json:"item"`
	Old   float64 `json:"old"`
	New   float64 `json:"new"`
	Pct   float64 `json:"pct"`
	Since string  `json:"since"`
}

// PriceChanges compares each supplier's rate per item in the last 60 days with
// the rate before that (financial year to date).
func PriceChanges(ctx context.Context, tx pgx.Tx, company string, asOf time.Time) ([]PriceChange, error) {
	num := func(col string) string {
		return `abs(COALESCE(NULLIF(regexp_replace(COALESCE(` + col + `,''),'[^0-9.\-]','','g'),'')::numeric, 0))`
	}
	cut := asOf.AddDate(0, 0, -60)
	rows, err := tx.Query(ctx, `
		WITH lines AS (
		  SELECT COALESCE(r.data->>'partyledgername','') AS party, e->>'stockitemname' AS item, to_date(r.data->>'date','YYYYMMDD') AS d,
		         `+num("e->>'actualqty'")+` AS qty, `+num("e->>'amount'")+` AS val
		  FROM app.records r, jsonb_array_elements(COALESCE(r.data->'allinventoryentries.list','[]'::jsonb)) e
		  WHERE r.company_guid = $1 AND r.kind = 'voucher' AND r.deleted_at IS NULL AND (r.data->>'vouchertypename') ILIKE 'purchase%'
		    AND to_date(r.data->>'date','YYYYMMDD') BETWEEN $2 AND $4)
		SELECT party, item, sum(val) FILTER (WHERE d < $3) / NULLIF(sum(qty) FILTER (WHERE d < $3), 0),
		       sum(val) FILTER (WHERE d >= $3) / NULLIF(sum(qty) FILTER (WHERE d >= $3), 0), min(d) FILTER (WHERE d >= $3)
		FROM lines WHERE qty > 0 GROUP BY party, item`, company, FYStart(asOf).AddDate(0, -6, 0), cut, asOf)
	if err != nil {
		return nil, err
	}
	var out []PriceChange
	for rows.Next() {
		var c PriceChange
		var old, nw *float64
		var since *time.Time
		if err := rows.Scan(&c.Party, &c.Item, &old, &nw, &since); err != nil {
			return nil, err
		}
		if old == nil || nw == nil || *old <= 0 {
			continue
		}
		c.Old, c.New = round(*old), round(*nw)
		c.Pct = math.Round((c.New/c.Old-1)*1000) / 10
		if since != nil {
			c.Since = since.Format("2 Jan")
		}
		if math.Abs(c.Pct) >= 3 {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Pct > out[j].Pct })
	return out, rows.Err()
}

// Payer summarises one customer's unpaid bills: how much, how late, and how
// that compares with three months ago.
type Payer struct {
	Party       string  `json:"party"`
	Outstanding float64 `json:"outstanding"`
	Overdue     float64 `json:"overdue"`
	MaxLate     int     `json:"max_days_late"` // oldest overdue bill, days past due
	AvgAge      int     `json:"avg_age"`       // amount-weighted age of unpaid bills, days
	AvgAgeThen  int     `json:"avg_age_then"`  // the same, 90 days ago
	LastPaid    string  `json:"last_paid,omitempty"`
	DaysSince   int     `json:"days_since_paid"`
	Score       float64 `json:"-"`
}

// Payers ranks customers by who to chase first: overdue amount weighted by how
// late it is.
func Payers(ctx context.Context, tx pgx.Tx, company string, asOf time.Time) ([]Payer, error) {
	now, err := OpenBills(ctx, tx, company, asOf, false)
	if err != nil {
		return nil, err
	}
	then, err := OpenBills(ctx, tx, company, asOf.AddDate(0, 0, -90), false)
	if err != nil {
		return nil, err
	}
	age := func(bills []OpenBill, at time.Time) map[string][2]float64 { // party -> amount, amount*age
		m := map[string][2]float64{}
		for _, b := range bills {
			x := m[b.Party]
			x[0] += b.Amount
			x[1] += b.Amount * at.Sub(b.Date).Hours() / 24
			m[b.Party] = x
		}
		return m
	}
	ageThen := age(then, asOf.AddDate(0, 0, -90))
	by := map[string]*Payer{}
	for _, b := range now {
		p := by[b.Party]
		if p == nil {
			p = &Payer{Party: b.Party}
			by[b.Party] = p
		}
		p.Outstanding += b.Amount
		if b.Due.Before(asOf) {
			p.Overdue += b.Amount
			if late := int(asOf.Sub(b.Due).Hours() / 24); late > p.MaxLate {
				p.MaxLate = late
			}
		}
	}
	for party, x := range age(now, asOf) {
		if x[0] > 0 {
			by[party].AvgAge = int(x[1] / x[0])
		}
		if t := ageThen[party]; t[0] > 0 {
			by[party].AvgAgeThen = int(t[1] / t[0])
		}
	}
	rows, err := tx.Query(ctx, base+`
		SELECT e.party, max(e.d) FROM ent e WHERE e.vtype ILIKE 'receipt%' AND e.party <> '' AND e.ledger = e.party AND e.d <= $2
		  AND NOT EXISTS (SELECT 1 FROM ent b WHERE b.party = e.party AND b.ledger = b.party AND b.vtype ILIKE 'payment%' -- a cheque that bounced isn't a payment
		      AND b.narration ~* '(return|bounce|dishono|unpaid)' AND b.d BETWEEN e.d AND e.d + 10 AND abs(b.amt) = abs(e.amt))
		GROUP BY e.party`, company, asOf)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var party string
		var d time.Time
		if err := rows.Scan(&party, &d); err != nil {
			return nil, err
		}
		if p := by[party]; p != nil {
			p.LastPaid, p.DaysSince = d.Format("2 Jan"), int(asOf.Sub(d).Hours()/24)
		}
	}
	var out []Payer
	for _, p := range by {
		p.Outstanding, p.Overdue = round(p.Outstanding), round(p.Overdue)
		p.Score = p.Overdue * (1 + float64(p.MaxLate)/30)
		if p.Outstanding > 0 {
			out = append(out, *p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out, rows.Err()
}

// OldPayable is a supplier with bills unpaid for more than days.
type OldPayable struct {
	Party  string  `json:"party"`
	Amount float64 `json:"amount"`
	Oldest int     `json:"oldest_days"`
	Bills  int     `json:"bills"`
}

// PayablesOlderThan lists suppliers with bills unpaid for more than days (45 for
// the MSME rule, Income-tax Act s.43B(h)).
func PayablesOlderThan(ctx context.Context, tx pgx.Tx, company string, asOf time.Time, days int) ([]OldPayable, error) {
	bills, err := OpenBills(ctx, tx, company, asOf, true)
	if err != nil {
		return nil, err
	}
	by := map[string]*OldPayable{}
	for _, b := range bills {
		age := int(asOf.Sub(b.Date).Hours() / 24)
		if age <= days {
			continue
		}
		p := by[b.Party]
		if p == nil {
			p = &OldPayable{Party: b.Party}
			by[b.Party] = p
		}
		p.Amount += b.Amount
		p.Bills++
		if age > p.Oldest {
			p.Oldest = age
		}
	}
	var out []OldPayable
	for _, p := range by {
		p.Amount = round(p.Amount)
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Amount > out[j].Amount })
	return out, nil
}
