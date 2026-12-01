package books

import (
	"context"
	"math"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
)

// ---------- Trial balance ----------

type TBRow struct {
	Ledger string  `json:"ledger"`
	Group  string  `json:"group"`
	Debit  float64 `json:"debit"`
	Credit float64 `json:"credit"`
}

type TrialBalance struct {
	AsOf        string  `json:"as_of"`
	Rows        []TBRow `json:"rows"`
	TotalDebit  float64 `json:"total_debit"`
	TotalCredit float64 `json:"total_credit"`
	Difference  float64 `json:"opening_difference"` // Tally shows this as "Difference in opening balances"
	Source      Source  `json:"-"`
}

type ledgerBal struct {
	name, root string
	bal        float64 // Tally sign: negative = debit
}

func ledgerBalances(ctx context.Context, tx pgx.Tx, company string, asOf time.Time) ([]ledgerBal, error) {
	rows, err := tx.Query(ctx, base+`
		SELECT lr.name, COALESCE(lr.root,''), lr.opening + COALESCE((SELECT sum(amt) FROM ent WHERE ent.ledger = lr.name AND ent.d <= $2),0)
		FROM lr ORDER BY lr.root, lr.name`, company, asOf)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ledgerBal, error) {
		var b ledgerBal
		return b, r.Scan(&b.name, &b.root, &b.bal)
	})
}

func TrialBalanceReport(ctx context.Context, tx pgx.Tx, company string, asOf time.Time) (TrialBalance, error) {
	tb := TrialBalance{AsOf: asOf.Format("2 Jan 2006")}
	bals, err := ledgerBalances(ctx, tx, company, asOf)
	if err != nil {
		return tb, err
	}
	for _, b := range bals {
		if math.Abs(b.bal) < 0.005 {
			continue
		}
		r := TBRow{Ledger: b.name, Group: b.root}
		if b.bal < 0 {
			r.Debit = round(-b.bal)
		} else {
			r.Credit = round(b.bal)
		}
		tb.TotalDebit += r.Debit
		tb.TotalCredit += r.Credit
		tb.Rows = append(tb.Rows, r)
	}
	if st, err := StockSummary(ctx, tx, company, asOf); err == nil && st.OpeningValue > 0 { // as Tally's trial balance does
		tb.Rows = append([]TBRow{{Ledger: "Opening stock", Group: "Stock-in-Hand", Debit: st.OpeningValue}}, tb.Rows...)
		tb.TotalDebit += st.OpeningValue
	}
	tb.TotalDebit, tb.TotalCredit = round(tb.TotalDebit), round(tb.TotalCredit)
	tb.Difference = round(tb.TotalDebit - tb.TotalCredit)
	tb.Source = Source{"Trial balance", "closing balance of every ledger as of " + tb.AsOf, 0}
	return tb, nil
}

// ---------- Balance sheet ----------

type BSLine struct {
	Group  string  `json:"group"`
	Amount float64 `json:"amount"`
}

type BalanceSheet struct {
	AsOf             string   `json:"as_of"`
	Liabilities      []BSLine `json:"liabilities"`
	Assets           []BSLine `json:"assets"`
	TotalLiabilities float64  `json:"total_liabilities"`
	TotalAssets      float64  `json:"total_assets"`
	Note             string   `json:"note"`
	Source           Source   `json:"-"`
}

var assetRoots = map[string]bool{"Current Assets": true, "Bank Accounts": true, "Cash-in-Hand": true, "Sundry Debtors": true,
	"Stock-in-Hand": true, "Fixed Assets": true, "Investments": true, "Loans & Advances (Asset)": true, "Deposits (Asset)": true, "Misc. Expenses (ASSET)": true}
var plRoots = map[string]bool{"Sales Accounts": true, "Purchase Accounts": true, "Direct Expenses": true, "Indirect Expenses": true,
	"Direct Incomes": true, "Indirect Incomes": true}

func BalanceSheetReport(ctx context.Context, tx pgx.Tx, company string, asOf time.Time) (BalanceSheet, error) {
	bs := BalanceSheet{AsOf: asOf.Format("2 Jan 2006")}
	bals, err := ledgerBalances(ctx, tx, company, asOf)
	if err != nil {
		return bs, err
	}
	stock, err := StockSummary(ctx, tx, company, asOf)
	if err != nil {
		return bs, err
	}
	assets, liabs := map[string]float64{}, map[string]float64{}
	var pl float64
	for _, b := range bals {
		switch {
		case plRoots[b.root]:
			pl += b.bal // credit-positive: income adds to profit
		case assetRoots[b.root]:
			assets[b.root] -= b.bal
		default:
			liabs[b.root] += b.bal
		}
	}
	if stock.ClosingValue > 0 {
		assets["Closing stock (at cost)"] += stock.ClosingValue
		pl += stock.ClosingValue - stock.OpeningValue // stock adjustment, as Tally's P&L does
	}
	liabs["Profit & Loss A/c"] += pl
	var ta, tl float64
	for g, v := range assets {
		if math.Abs(v) >= 0.5 {
			bs.Assets = append(bs.Assets, BSLine{g, round(v)})
			ta += v
		}
	}
	for g, v := range liabs {
		if math.Abs(v) >= 0.5 {
			bs.Liabilities = append(bs.Liabilities, BSLine{g, round(v)})
			tl += v
		}
	}
	if d := ta - tl; math.Abs(d) >= 0.5 {
		bs.Liabilities = append(bs.Liabilities, BSLine{"Difference in opening balances", round(d)})
		tl += d
		bs.Note = "Opening balances in Tally are not fully matched (e.g. capital not entered); shown as a difference line, as Tally does."
	}
	sort.Slice(bs.Assets, func(i, j int) bool { return bs.Assets[i].Amount > bs.Assets[j].Amount })
	sort.Slice(bs.Liabilities, func(i, j int) bool { return bs.Liabilities[i].Amount > bs.Liabilities[j].Amount })
	bs.TotalAssets, bs.TotalLiabilities = round(ta), round(tl)
	bs.Source = Source{"Balance sheet", "ledger closing balances grouped by Tally primary group, closing stock at weighted cost, as of " + bs.AsOf, 0}
	return bs, nil
}

// ---------- Cash flow (bank + cash movement) ----------

type CashFlowMonth struct {
	Month   string             `json:"month"`
	Opening float64            `json:"opening"`
	In      map[string]float64 `json:"inflows"`
	Out     map[string]float64 `json:"outflows"`
	TotalIn float64            `json:"total_in"`
	TotOut  float64            `json:"total_out"`
	Closing float64            `json:"closing"`
}

type CashFlow struct {
	Period string          `json:"period"`
	Months []CashFlowMonth `json:"months"`
	Source Source          `json:"-"`
}

var bankRoots = `('Bank Accounts','Cash-in-Hand','Bank OD A/c')`

func category(root string, in bool) string {
	switch root {
	case "Sundry Debtors":
		return "Customers"
	case "Sundry Creditors":
		return "Suppliers"
	case "Indirect Expenses", "Direct Expenses":
		return "Expenses"
	case "Duties & Taxes":
		return "Taxes"
	case "Sales Accounts":
		return "Cash sales"
	case "Capital Account", "Loans (Liability)", "Secured Loans", "Unsecured Loans":
		return "Capital & loans"
	}
	return "Other"
}

func CashFlowReport(ctx context.Context, tx pgx.Tx, company string, p Period) (CashFlow, error) {
	cf := CashFlow{Period: p.String()}
	var opening float64
	if err := tx.QueryRow(ctx, base+`SELECT COALESCE(-sum(lr.opening),0) - COALESCE((SELECT sum(amt) FROM el WHERE root IN `+bankRoots+` AND d < $2),0)
		FROM lr WHERE lr.root IN `+bankRoots, company, p.From).Scan(&opening); err != nil {
		return cf, err
	}
	rows, err := tx.Query(ctx, base+`,
		bankv AS (SELECT guid, min(d) d, sum(amt) bamt FROM el WHERE root IN `+bankRoots+` GROUP BY guid),
		other AS (SELECT DISTINCT ON (guid) guid, COALESCE(root,'') root FROM el WHERE COALESCE(root,'') NOT IN `+bankRoots+` ORDER BY guid, abs(amt) DESC)
		SELECT date_trunc('month', b.d)::date, COALESCE(o.root,''), sum(-b.bamt)
		FROM bankv b LEFT JOIN other o USING (guid) WHERE b.d BETWEEN $2 AND $3 GROUP BY 1, 2 ORDER BY 1`, company, p.From, p.To)
	if err != nil {
		return cf, err
	}
	defer rows.Close()
	idx := map[time.Time]int{}
	for rows.Next() {
		var m time.Time
		var root string
		var v float64
		if err := rows.Scan(&m, &root, &v); err != nil {
			return cf, err
		}
		i, ok := idx[m]
		if !ok {
			i = len(cf.Months)
			idx[m] = i
			cf.Months = append(cf.Months, CashFlowMonth{Month: m.Format("Jan 06"), In: map[string]float64{}, Out: map[string]float64{}})
		}
		mm := &cf.Months[i]
		if v >= 0 {
			mm.In[category(root, true)] += round(v)
			mm.TotalIn += v
		} else {
			mm.Out[category(root, false)] += round(-v)
			mm.TotOut += -v
		}
	}
	bal := opening
	for i := range cf.Months {
		m := &cf.Months[i]
		m.Opening = round(bal)
		bal += m.TotalIn - m.TotOut
		m.TotalIn, m.TotOut, m.Closing = round(m.TotalIn), round(m.TotOut), round(bal)
	}
	cf.Source = Source{"Cash flow", "bank and cash ledger movements grouped by the other side of each entry, " + p.String(), 0}
	return cf, rows.Err()
}

// ---------- GST summary ----------

type GSTMonth struct {
	Month      string  `json:"month"`
	Taxable    float64 `json:"taxable_sales"`
	OutputCGST float64 `json:"output_cgst"`
	OutputSGST float64 `json:"output_sgst"`
	OutputIGST float64 `json:"output_igst"`
	InputCGST  float64 `json:"input_cgst"`
	InputSGST  float64 `json:"input_sgst"`
	InputIGST  float64 `json:"input_igst"`
	NetPayable float64 `json:"net_payable"`
	DueDate    string  `json:"due_date"`
}

type GSTSummary struct {
	Period string     `json:"period"`
	Months []GSTMonth `json:"months"`
	Note   string     `json:"note"`
	Source Source     `json:"-"`
}

// GSTSummaryReport reads GST ledgers under Duties & Taxes: credits on sales
// vouchers are output tax, debits on purchases are input tax credit.
func GSTSummaryReport(ctx context.Context, tx pgx.Tx, company string, p Period) (GSTSummary, error) {
	g := GSTSummary{Period: p.String(), Note: "Indicative 3B-style view from ledger balances; filing needs GSTR-2B reconciliation."}
	rows, err := tx.Query(ctx, base+`
		SELECT date_trunc('month', d)::date m,
		  COALESCE(sum(amt) FILTER (WHERE root='Sales Accounts'),0),
		  COALESCE(sum(amt) FILTER (WHERE root='Duties & Taxes' AND ledger ILIKE '%cgst%' AND amt > 0),0),
		  COALESCE(sum(amt) FILTER (WHERE root='Duties & Taxes' AND ledger ILIKE '%sgst%' AND amt > 0),0),
		  COALESCE(sum(amt) FILTER (WHERE root='Duties & Taxes' AND ledger ILIKE '%igst%' AND amt > 0),0),
		  COALESCE(-sum(amt) FILTER (WHERE root='Duties & Taxes' AND ledger ILIKE '%cgst%' AND amt < 0),0),
		  COALESCE(-sum(amt) FILTER (WHERE root='Duties & Taxes' AND ledger ILIKE '%sgst%' AND amt < 0),0),
		  COALESCE(-sum(amt) FILTER (WHERE root='Duties & Taxes' AND ledger ILIKE '%igst%' AND amt < 0),0)
		FROM el WHERE d BETWEEN $2 AND $3 AND (vtype ILIKE 'sales%' OR vtype ILIKE 'purchase%' OR vtype ILIKE '%note%')
		GROUP BY 1 ORDER BY 1`, company, p.From, p.To)
	if err != nil {
		return g, err
	}
	defer rows.Close()
	for rows.Next() {
		var m time.Time
		var x GSTMonth
		if err := rows.Scan(&m, &x.Taxable, &x.OutputCGST, &x.OutputSGST, &x.OutputIGST, &x.InputCGST, &x.InputSGST, &x.InputIGST); err != nil {
			return g, err
		}
		x.Month = m.Format("Jan 2006")
		x.NetPayable = round(x.OutputCGST + x.OutputSGST + x.OutputIGST - x.InputCGST - x.InputSGST - x.InputIGST)
		x.DueDate = m.AddDate(0, 1, 19).Format("2 Jan 2006") // GSTR-3B: 20th of the following month
		for _, f := range []*float64{&x.Taxable, &x.OutputCGST, &x.OutputSGST, &x.OutputIGST, &x.InputCGST, &x.InputSGST, &x.InputIGST} {
			*f = round(*f)
		}
		g.Months = append(g.Months, x)
	}
	g.Source = Source{"GST summary", "GST ledgers under Duties & Taxes on sales and purchase vouchers, " + p.String(), 0}
	return g, rows.Err()
}

// ---------- Voucher registers ----------

func Register(ctx context.Context, tx pgx.Tx, company string, p Period, vtype string, limit int) ([]VoucherRow, Source, error) {
	rows, err := tx.Query(ctx, base+`
		SELECT guid, d, vtype, COALESCE(vno,''), party, narration, sum(amt) FILTER (WHERE amt > 0)
		FROM ent WHERE d BETWEEN $2 AND $3 AND vtype ILIKE $4 || '%'
		GROUP BY guid, d, vtype, vno, party, narration ORDER BY d DESC, vno DESC LIMIT $5`, company, p.From, p.To, vtype, limit)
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
	return out, Source{vtype + " register", p.String(), len(out)}, err
}

// ---------- Stock ----------

type StockRow struct {
	Item         string  `json:"item"`
	Group        string  `json:"group"`
	OpeningQty   float64 `json:"opening_qty"`
	InwardQty    float64 `json:"inward_qty"`
	OutwardQty   float64 `json:"outward_qty"`
	ClosingQty   float64 `json:"closing_qty"`
	AvgCost      float64 `json:"avg_cost"`
	ClosingValue float64 `json:"closing_value"`
	LastSale     string  `json:"last_sale,omitempty"`
	DaysIdle     int     `json:"days_since_sale"`
	Status       string  `json:"status"` // moving | slow | dead
}

type Stock struct {
	AsOf         string     `json:"as_of"`
	Items        []StockRow `json:"items"`
	OpeningValue float64    `json:"opening_value"`
	ClosingValue float64    `json:"closing_value"`
	DeadValue    float64    `json:"dead_value"`
	Source       Source     `json:"-"`
}

// StockSummary values stock at weighted average cost from item opening
// balances and the item lines on purchase and sales vouchers. Items with no
// sale in 60+ days are "dead", 30-59 days "slow".
func StockSummary(ctx context.Context, tx pgx.Tx, company string, asOf time.Time) (Stock, error) {
	st := Stock{AsOf: asOf.Format("2 Jan 2006")}
	num := func(col string) string {
		return `COALESCE(NULLIF(regexp_replace(COALESCE(` + col + `,''),'[^0-9.]','','g'),'')::numeric, 0)`
	}
	rows, err := tx.Query(ctx, `
		WITH items AS (
		  SELECT COALESCE(NULLIF(data->>'name',''), data->'name.list'->0->>'name', data->>'@name') AS name,
		         COALESCE(data->>'parent','') AS grp, `+num("data->>'openingbalance'")+` AS oq, `+num("data->>'openingvalue'")+` AS ov
		  FROM app.records WHERE company_guid = $1 AND kind = 'stockitem' AND deleted_at IS NULL),
		mv AS (
		  SELECT e->>'stockitemname' AS item, to_date(r.data->>'date','YYYYMMDD') AS d,
		         (r.data->>'vouchertypename') ILIKE 'sales%' AS outward,
		         `+num("e->>'actualqty'")+` AS qty, `+num("e->>'amount'")+` AS val
		  FROM app.records r, jsonb_array_elements(COALESCE(r.data->'allinventoryentries.list','[]'::jsonb)) e
		  WHERE r.company_guid = $1 AND r.kind = 'voucher' AND r.deleted_at IS NULL AND to_date(r.data->>'date','YYYYMMDD') <= $2)
		SELECT i.name, i.grp, i.oq, i.ov,
		  COALESCE(sum(m.qty) FILTER (WHERE NOT m.outward),0), COALESCE(sum(m.val) FILTER (WHERE NOT m.outward),0),
		  COALESCE(sum(m.qty) FILTER (WHERE m.outward),0), max(m.d) FILTER (WHERE m.outward)
		FROM items i LEFT JOIN mv m ON m.item = i.name GROUP BY i.name, i.grp, i.oq, i.ov ORDER BY i.name`, company, asOf)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	for rows.Next() {
		var r StockRow
		var ov, inVal float64
		var last *time.Time
		if err := rows.Scan(&r.Item, &r.Group, &r.OpeningQty, &ov, &r.InwardQty, &inVal, &r.OutwardQty, &last); err != nil {
			return st, err
		}
		ov = math.Abs(ov)
		r.ClosingQty = r.OpeningQty + r.InwardQty - r.OutwardQty
		if q := r.OpeningQty + r.InwardQty; q > 0 {
			r.AvgCost = round((ov + inVal) / q)
		}
		r.ClosingValue = round(math.Max(r.ClosingQty, 0) * r.AvgCost)
		r.DaysIdle = -1
		if last != nil {
			r.LastSale = last.Format("2 Jan 2006")
			r.DaysIdle = int(asOf.Sub(*last).Hours() / 24)
		}
		switch {
		case r.ClosingQty > 0 && (r.DaysIdle < 0 || r.DaysIdle >= 60):
			r.Status = "dead"
			st.DeadValue += r.ClosingValue
		case r.ClosingQty > 0 && r.DaysIdle >= 30:
			r.Status = "slow"
		default:
			r.Status = "moving"
		}
		st.OpeningValue += ov
		st.ClosingValue += r.ClosingValue
		st.Items = append(st.Items, r)
	}
	sort.Slice(st.Items, func(i, j int) bool { return st.Items[i].ClosingValue > st.Items[j].ClosingValue })
	st.OpeningValue, st.ClosingValue, st.DeadValue = round(st.OpeningValue), round(st.ClosingValue), round(st.DeadValue)
	st.Source = Source{"Stock summary", "item opening balances plus purchase/sales item lines, weighted average cost, as of " + st.AsOf, 0}
	return st, rows.Err()
}

// ---------- Working capital ----------

type WorkingCapital struct {
	DSO            float64 `json:"dso_days"`        // receivables / daily credit sales (incl. GST)
	DPO            float64 `json:"dpo_days"`        // payables / daily purchases (incl. GST)
	DIO            float64 `json:"dio_days"`        // stock / daily purchases at cost
	CashConversion float64 `json:"cash_cycle_days"` // DSO + DIO - DPO
	Receivables    float64 `json:"receivables"`
	Payables       float64 `json:"payables"`
	Stock          float64 `json:"stock"`
	Source         Source  `json:"-"`
}

func WorkingCapitalReport(ctx context.Context, tx pgx.Tx, company string, asOf time.Time) (WorkingCapital, error) {
	var w WorkingCapital
	pos, err := CashPosition(ctx, tx, company, asOf)
	if err != nil {
		return w, err
	}
	st, err := StockSummary(ctx, tx, company, asOf)
	if err != nil {
		return w, err
	}
	var grossSales, grossPurch, purch float64
	err = tx.QueryRow(ctx, base+`SELECT
		COALESCE(-sum(amt) FILTER (WHERE root='Sundry Debtors' AND vtype ILIKE 'sales%'),0),
		COALESCE(sum(amt) FILTER (WHERE root='Sundry Creditors' AND vtype ILIKE 'purchase%'),0),
		COALESCE(-sum(amt) FILTER (WHERE root='Purchase Accounts'),0)
		FROM el WHERE d > $2::date - 90 AND d <= $2`, company, asOf).Scan(&grossSales, &grossPurch, &purch)
	if err != nil {
		return w, err
	}
	days := func(bal, flow float64) float64 {
		if flow <= 0 {
			return 0
		}
		return math.Round(bal/(flow/90)*10) / 10
	}
	w.Receivables, w.Payables, w.Stock = pos.Receivables, pos.Payables, st.ClosingValue
	w.DSO, w.DPO, w.DIO = days(pos.Receivables, grossSales), days(pos.Payables, grossPurch), days(st.ClosingValue, purch)
	w.CashConversion = math.Round((w.DSO+w.DIO-w.DPO)*10) / 10
	w.Source = Source{"Working capital", "last 90 days of sales and purchases, balances as of " + asOf.Format("2 Jan 2006"), 0}
	return w, nil
}

// ---------- Open bills (FIFO), used by the forecast ----------

type OpenBill struct {
	Party  string
	Date   time.Time
	Amount float64
}

func OpenBills(ctx context.Context, tx pgx.Tx, company string, asOf time.Time, payables bool) ([]OpenBill, error) {
	group, sign := "Sundry Debtors", -1.0
	if payables {
		group, sign = "Sundry Creditors", 1.0
	}
	rows, err := tx.Query(ctx, base+`SELECT lr.name, lr.opening, e.d, e.amt FROM lr LEFT JOIN ent e ON e.ledger = lr.name AND e.d <= $2
		WHERE lr.root = $3 ORDER BY lr.name, e.d NULLS FIRST`, company, asOf, group)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type acc struct {
		bills   []OpenBill
		credits float64
	}
	by := map[string]*acc{}
	var order []string
	for rows.Next() {
		var name string
		var opening float64
		var d *time.Time
		var amt *float64
		if err := rows.Scan(&name, &opening, &d, &amt); err != nil {
			return nil, err
		}
		a := by[name]
		if a == nil {
			a = &acc{}
			by[name] = a
			order = append(order, name)
			if o := sign * opening; o > 0 {
				a.bills = append(a.bills, OpenBill{name, FYStart(asOf), o})
			} else {
				a.credits -= o
			}
		}
		if d == nil || amt == nil {
			continue
		}
		if v := sign * *amt; v > 0 {
			a.bills = append(a.bills, OpenBill{name, *d, v})
		} else {
			a.credits -= v
		}
	}
	var out []OpenBill
	for _, n := range order {
		a := by[n]
		c := a.credits
		for _, b := range a.bills {
			if c >= b.Amount {
				c -= b.Amount
				continue
			}
			b.Amount -= c
			c = 0
			out = append(out, b)
		}
	}
	return out, rows.Err()
}

// ExpensePattern is a recurring expense: average monthly amount and the usual payment day.
type ExpensePattern struct {
	Ledger  string
	Monthly float64
	Day     int
}

func RecurringExpenses(ctx context.Context, tx pgx.Tx, company string, asOf time.Time) ([]ExpensePattern, error) {
	start := time.Date(asOf.Year(), asOf.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -3, 0)
	end := time.Date(asOf.Year(), asOf.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -1)
	rows, err := tx.Query(ctx, base+`SELECT ledger, -sum(amt)/3, mode() WITHIN GROUP (ORDER BY extract(day FROM d)::int)
		FROM el WHERE root IN ('Indirect Expenses','Direct Expenses') AND d BETWEEN $2 AND $3 GROUP BY ledger HAVING -sum(amt) > 0`, company, start, end)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ExpensePattern, error) {
		var e ExpensePattern
		err := r.Scan(&e.Ledger, &e.Monthly, &e.Day)
		e.Monthly = round(e.Monthly)
		return e, err
	})
}

// WeeklyRunRate returns average weekly gross credit sales and purchases (incl. GST) over the last 12 weeks.
func WeeklyRunRate(ctx context.Context, tx pgx.Tx, company string, asOf time.Time) (sales, purchases float64, err error) {
	err = tx.QueryRow(ctx, base+`SELECT
		COALESCE(-sum(amt) FILTER (WHERE root='Sundry Debtors' AND vtype ILIKE 'sales%'),0)/12,
		COALESCE(sum(amt) FILTER (WHERE root='Sundry Creditors' AND vtype ILIKE 'purchase%'),0)/12
		FROM el WHERE d > $2::date - 84 AND d <= $2`, company, asOf).Scan(&sales, &purchases)
	return round(sales), round(purchases), err
}

// LastMonthGST is last full month's net GST payable, used to estimate upcoming payments.
func LastMonthGST(ctx context.Context, tx pgx.Tx, company string, asOf time.Time) (float64, error) {
	first := time.Date(asOf.Year(), asOf.Month(), 1, 0, 0, 0, 0, time.UTC)
	g, err := GSTSummaryReport(ctx, tx, company, Period{From: first.AddDate(0, -1, 0), To: first.AddDate(0, 0, -1)})
	if err != nil || len(g.Months) == 0 {
		return 0, err
	}
	return math.Max(g.Months[0].NetPayable, 0), nil
}
