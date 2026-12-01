package books

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// OpenBill is one unpaid bill of a party.
type OpenBill struct {
	Party  string
	Name   string // Tally bill reference, or "" when derived oldest-first
	Date   time.Time
	Due    time.Time
	Amount float64
}

// openBillsByParty returns each party's unpaid bills as of asOf.
//
// Bill-wise when Tally has bill references (BILLALLOCATIONS: New Ref creates a
// bill, Agst Ref settles it, On Account/Advance stays unallocated), otherwise
// payments are matched to the oldest bills first. Either way the result is
// reconciled to the ledger balance, so ageing always ties to the books.
// Field names follow Tally's Voucher.AllLedgerEntries.BillAllocations
// collection as used by tally-database-loader (MIT).
func openBillsByParty(ctx context.Context, tx pgx.Tx, company string, asOf time.Time, payables bool) (map[string][]OpenBill, map[string]time.Time, int, error) {
	group, sign := "Sundry Debtors", -1.0 // debtor: a debit (negative) means they owe us
	if payables {
		group, sign = "Sundry Creditors", 1.0
	}
	type acc struct {
		debits  []OpenBill // oldest-first candidates
		credits float64
		balance float64
		bills   map[string]*OpenBill
		order   []string
		hasRefs bool
	}
	parties := map[string]*acc{}
	get := func(n string) *acc {
		a := parties[n]
		if a == nil {
			a = &acc{bills: map[string]*OpenBill{}}
			parties[n] = a
		}
		return a
	}
	lastPay := map[string]time.Time{}
	rows, err := tx.Query(ctx, base+`SELECT lr.name, lr.opening, e.d, e.amt FROM lr LEFT JOIN ent e ON e.ledger = lr.name AND e.d <= $2
		WHERE lr.root = $3 ORDER BY lr.name, e.d NULLS FIRST`, company, asOf, group)
	if err != nil {
		return nil, nil, 0, err
	}
	n := 0
	seenOpening := map[string]bool{}
	for rows.Next() {
		var name string
		var opening float64
		var d *time.Time
		var amt *float64
		if err := rows.Scan(&name, &opening, &d, &amt); err != nil {
			rows.Close()
			return nil, nil, 0, err
		}
		a := get(name)
		if !seenOpening[name] {
			seenOpening[name] = true
			a.balance += sign * opening
			if o := sign * opening; o > 0 {
				a.debits = append(a.debits, OpenBill{Party: name, Name: "Opening", Date: FYStart(asOf), Amount: o})
			} else {
				a.credits -= o
			}
		}
		if d == nil || amt == nil {
			continue
		}
		n++
		v := sign * *amt
		a.balance += v
		if v > 0 {
			a.debits = append(a.debits, OpenBill{Party: name, Date: *d, Amount: v})
		} else {
			a.credits -= v
			if d.After(lastPay[name]) {
				lastPay[name] = *d
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, 0, err
	}

	// Bill references from Tally, where present.
	brows, err := tx.Query(ctx, base+`,
		alloc AS (
		  SELECT to_date(r.data->>'date','YYYYMMDD') AS d, e->>'ledgername' AS ledger, COALESCE(b->>'name','') AS bname,
		         lower(COALESCE(b->>'billtype','')) AS btype,
		         COALESCE(NULLIF(regexp_replace(COALESCE(b->>'amount',''),'[^0-9.\-]','','g'),'')::numeric, 0) AS amt,
		         COALESCE(NULLIF(regexp_replace(COALESCE(b->>'billcreditperiod',''),'[^0-9]','','g'),'')::int, 0) AS credit
		  FROM app.records r,
		       jsonb_array_elements(COALESCE(r.data->'allledgerentries.list','[]'::jsonb)) e,
		       jsonb_array_elements(COALESCE(e->'billallocations.list','[]'::jsonb)) b
		  WHERE r.company_guid = $1 AND r.kind = 'voucher' AND r.deleted_at IS NULL
		    AND COALESCE(r.data->>'iscancelled','No') <> 'Yes' AND COALESCE(r.data->>'isoptional','No') <> 'Yes'
		    AND COALESCE(r.data->>'vouchertypename','') NOT ILIKE '%order%'
		    AND to_date(r.data->>'date','YYYYMMDD') <= $2)
		SELECT a.ledger, a.d, a.bname, a.btype, a.amt, a.credit FROM alloc a JOIN lr ON lr.name = a.ledger AND lr.root = $3
		ORDER BY a.ledger, a.d`, company, asOf, group)
	if err != nil {
		return nil, nil, 0, err
	}
	for brows.Next() {
		var ledger, bname, btype string
		var d time.Time
		var amt float64
		var credit int
		if err := brows.Scan(&ledger, &d, &bname, &btype, &amt, &credit); err != nil {
			brows.Close()
			return nil, nil, 0, err
		}
		a := get(ledger)
		a.hasRefs = true
		v := sign * amt
		switch {
		case strings.Contains(btype, "new"), strings.Contains(btype, "agst"):
			b := a.bills[bname]
			if b == nil {
				b = &OpenBill{Party: ledger, Name: bname, Date: d, Due: d.AddDate(0, 0, credit)}
				a.bills[bname] = b
				a.order = append(a.order, bname)
			}
			if strings.Contains(btype, "new") && credit > 0 {
				b.Due = b.Date.AddDate(0, 0, credit)
			}
			b.Amount += v
		}
		// "on account" / "advance": unallocated; handled by the reconciliation below
	}
	brows.Close()
	if err := brows.Err(); err != nil {
		return nil, nil, 0, err
	}

	out := map[string][]OpenBill{}
	for name, a := range parties {
		var bills []OpenBill
		if a.hasRefs {
			if o, ok := a.bills["Opening"]; !ok || o == nil { // opening balance has no reference: keep it as a bill
				for _, d := range a.debits {
					if d.Name == "Opening" {
						bills = append(bills, d)
					}
				}
			}
			for _, k := range a.order {
				if b := a.bills[k]; b.Amount > 0.005 {
					bills = append(bills, *b)
				}
			}
			sort.SliceStable(bills, func(i, j int) bool { return bills[i].Date.Before(bills[j].Date) })
		} else {
			c := a.credits
			for _, b := range a.debits {
				if c >= b.Amount {
					c -= b.Amount
					continue
				}
				b.Amount -= c
				c = 0
				bills = append(bills, b)
			}
		}
		// Tie to the ledger: unallocated receipts (On Account) reduce the oldest bills;
		// unreferenced debits are added as an undated balance line.
		var sum float64
		for _, b := range bills {
			sum += b.Amount
		}
		diff := sum - math.Max(a.balance, 0)
		for i := 0; diff > 0.005 && i < len(bills); i++ {
			cut := math.Min(diff, bills[i].Amount)
			bills[i].Amount -= cut
			diff -= cut
		}
		if diff < -0.005 {
			bills = append(bills, OpenBill{Party: name, Name: "Unreferenced", Date: asOf, Amount: -diff})
		}
		var kept []OpenBill
		for _, b := range bills {
			if b.Amount > 0.005 {
				if b.Due.IsZero() {
					b.Due = b.Date
				}
				b.Amount = round(b.Amount)
				kept = append(kept, b)
			}
		}
		if len(kept) > 0 {
			out[name] = kept
		}
	}
	return out, lastPay, n, nil
}

func OpenBills(ctx context.Context, tx pgx.Tx, company string, asOf time.Time, payables bool) ([]OpenBill, error) {
	m, _, _, err := openBillsByParty(ctx, tx, company, asOf, payables)
	if err != nil {
		return nil, err
	}
	var names []string
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	var out []OpenBill
	for _, k := range names {
		out = append(out, m[k]...)
	}
	return out, nil
}

// AgeingReport buckets open bills by age (bill date to asOf).
func AgeingReport(ctx context.Context, tx pgx.Tx, company string, asOf time.Time, payables bool) (Ageing, error) {
	bills, lastPay, n, err := openBillsByParty(ctx, tx, company, asOf, payables)
	if err != nil {
		return Ageing{}, err
	}
	out := Ageing{AsOf: asOf.Format("2 Jan 2006")}
	for party, bs := range bills {
		pd := PartyDue{Party: party}
		for _, b := range bs {
			days := int(asOf.Sub(b.Date).Hours() / 24)
			switch {
			case days <= 30:
				pd.Current += b.Amount
			case days <= 60:
				pd.D31 += b.Amount
			case days <= 90:
				pd.D61 += b.Amount
			default:
				pd.D90 += b.Amount
			}
			pd.OldestDays = max(pd.OldestDays, days)
			pd.Outstanding += b.Amount
		}
		if lp, ok := lastPay[party]; ok {
			pd.LastPayment = lp.Format("2 Jan 2006")
		}
		pd.Outstanding, pd.Current, pd.D31, pd.D61, pd.D90 = round(pd.Outstanding), round(pd.Current), round(pd.D31), round(pd.D61), round(pd.D90)
		out.Parties = append(out.Parties, pd)
		out.Total += pd.Outstanding
		out.Buckets[0] += pd.Current
		out.Buckets[1] += pd.D31
		out.Buckets[2] += pd.D61
		out.Buckets[3] += pd.D90
	}
	sort.Slice(out.Parties, func(i, j int) bool { return out.Parties[i].Outstanding > out.Parties[j].Outstanding })
	out.Total = round(out.Total)
	for i := range out.Buckets {
		out.Buckets[i] = round(out.Buckets[i])
	}
	label, group := "Receivables ageing", "Sundry Debtors"
	if payables {
		label, group = "Payables ageing", "Sundry Creditors"
	}
	out.Source = Source{label, group + " ledgers, bill-wise where Tally has bill references, oldest-first otherwise, as of " + out.AsOf, n}
	return out, nil
}
