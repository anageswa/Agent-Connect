package books

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"agentlayer/internal/i18n"
)

// WhatIf adjusts the forecast. All fields are optional.
type WhatIf struct {
	DelayParty    string  `json:"delay_party"` // this customer pays N weeks later
	DelayWeeks    int     `json:"delay_weeks"`
	ExtraMonthly  float64 `json:"extra_monthly"` // new hire / new recurring expense from next month
	OrderAmount   float64 `json:"order_amount"`  // one-off order (incl. GST)
	OrderWeek     int     `json:"order_collect_week"`
	EarlyPayParty string  `json:"early_pay_party"` // offer this customer an early-payment discount
	EarlyDiscount float64 `json:"early_discount_pct"`
	SkipNewSales  bool    `json:"skip_new_sales"` // stress test: no new sales collections
}

type Week struct {
	Start        string  `json:"start"`
	Opening      float64 `json:"opening"`
	Collections  float64 `json:"collections"`   // from today's open customer bills
	NewSales     float64 `json:"new_sales"`     // run-rate sales, collected after DSO
	SupplierPay  float64 `json:"supplier_pay"`  // today's open supplier bills
	NewPurchases float64 `json:"new_purchases"` // run-rate purchases, paid after DPO
	Expenses     float64 `json:"expenses"`
	GST          float64 `json:"gst"`
	Other        float64 `json:"other"`
	Net          float64 `json:"net"`
	Closing      float64 `json:"closing"`
}

type Forecast struct {
	AsOf        string   `json:"as_of"`
	Opening     float64  `json:"opening"`
	Weeks       []Week   `json:"weeks"`
	MinClosing  float64  `json:"min_closing"`
	MinWeek     string   `json:"min_week"`
	Assumptions []string `json:"assumptions"`
	Source      Source   `json:"-"`
}

// CashForecast projects bank + cash for 13 weeks from open bills, run-rates,
// recurring expenses and GST, then applies the what-if.
func CashForecast(ctx context.Context, tx pgx.Tx, company string, today time.Time, w WhatIf, lang string) (Forecast, error) {
	f := Forecast{AsOf: today.Format("2 Jan 2006")}
	pos, err := CashPosition(ctx, tx, company, today)
	if err != nil {
		return f, err
	}
	wc, err := WorkingCapitalReport(ctx, tx, company, today)
	if err != nil {
		return f, err
	}
	recv, err := OpenBills(ctx, tx, company, today, false)
	if err != nil {
		return f, err
	}
	pay, err := OpenBills(ctx, tx, company, today, true)
	if err != nil {
		return f, err
	}
	exps, err := RecurringExpenses(ctx, tx, company, today)
	if err != nil {
		return f, err
	}
	sales, purch, err := WeeklyRunRate(ctx, tx, company, today)
	if err != nil {
		return f, err
	}
	gst, err := LastMonthGST(ctx, tx, company, today)
	if err != nil {
		return f, err
	}
	reg := RegionOf(ctx, tx, company)
	// UAE: VAT for a quarter is paid by the 28th after it. The quarter that has ended is
	// known; later ones are estimated at three times last month's net VAT.
	vatFor := func(due time.Time) float64 {
		q := due.AddDate(0, -1, -27) // a day in the quarter this payment covers
		if qEnd := time.Date(q.Year(), time.Month((int(q.Month())-1)/3*3+3), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, -1); !qEnd.After(today) {
			v, _ := QuarterVAT(ctx, tx, company, q)
			return v
		}
		return 3 * gst
	}
	dso := math.Min(math.Max(wc.DSO, 7), 120)
	dpo := math.Min(math.Max(wc.DPO, 7), 120)
	weeks := make([]Week, 13)
	weekOf := func(d time.Time) int { // -1 = beyond horizon
		i := int(d.Sub(today).Hours() / 24 / 7)
		if i < 0 {
			i = 0
		}
		if i > 12 {
			return -1
		}
		return i
	}
	spreadOverdue := func(amt float64, set func(i int, v float64)) { set(0, amt/2); set(1, amt/2) } // overdue: over the next 2 weeks

	for _, b := range recv {
		due := b.Date.AddDate(0, 0, int(dso))
		if w.DelayParty != "" && b.Party == w.DelayParty {
			due = maxTime(due, today).AddDate(0, 0, 7*w.DelayWeeks)
		}
		amt := b.Amount
		if w.EarlyPayParty != "" && b.Party == w.EarlyPayParty && w.EarlyDiscount > 0 {
			amt *= 1 - w.EarlyDiscount/100
			due = today
		}
		if !due.After(today) && !(w.DelayParty != "" && b.Party == w.DelayParty) && w.EarlyPayParty != b.Party {
			spreadOverdue(amt, func(i int, v float64) { weeks[i].Collections += v })
		} else if i := weekOf(due); i >= 0 {
			weeks[i].Collections += amt
		}
	}
	for _, b := range pay {
		due := b.Date.AddDate(0, 0, int(dpo))
		if !due.After(today) {
			spreadOverdue(b.Amount, func(i int, v float64) { weeks[i].SupplierPay += v })
		} else if i := weekOf(due); i >= 0 {
			weeks[i].SupplierPay += b.Amount
		}
	}
	lagS, lagP := int(math.Ceil(dso/7)), int(math.Ceil(dpo/7))
	for i := range weeks {
		if i >= lagS && !w.SkipNewSales {
			weeks[i].NewSales = sales
		}
		if i >= lagP {
			weeks[i].NewPurchases = purch
		}
	}
	horizon := today.AddDate(0, 0, 13*7)
	for m := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC); m.Before(horizon); m = m.AddDate(0, 1, 0) {
		for _, e := range exps {
			d := m.AddDate(0, 0, min(max(e.Day, 1), 28)-1)
			if d.After(today) || d.Equal(today) {
				if i := weekOf(d); i >= 0 {
					weeks[i].Expenses += e.Monthly
				}
			}
		}
		if w.ExtraMonthly > 0 && m.After(today) {
			if i := weekOf(m); i >= 0 {
				weeks[i].Expenses += w.ExtraMonthly
			}
		}
		if !reg.India() {
			if d := m.AddDate(0, 0, 27); (m.Month()-1)%3 == 0 && d.After(today) { // Jan, Apr, Jul, Oct 28th
				if i := weekOf(d); i >= 0 {
					weeks[i].GST += vatFor(d)
				}
			}
		} else if d := m.AddDate(0, 0, 19); d.After(today) && gst > 0 { // GSTR-3B due on the 20th
			if i := weekOf(d); i >= 0 {
				weeks[i].GST += gst
			}
		}
	}
	if w.OrderAmount > 0 {
		weeks[min(max(w.OrderWeek, 0), 12)].Other += w.OrderAmount
	}
	bal := pos.BankAndCash
	f.Opening = round(bal)
	f.MinClosing = math.Inf(1)
	for i := range weeks {
		x := &weeks[i]
		x.Start = today.AddDate(0, 0, 7*i).Format("2 Jan")
		x.Opening = round(bal)
		x.Net = x.Collections + x.NewSales + x.Other - x.SupplierPay - x.NewPurchases - x.Expenses - x.GST
		bal += x.Net
		x.Closing = round(bal)
		for _, p := range []*float64{&x.Collections, &x.NewSales, &x.SupplierPay, &x.NewPurchases, &x.Expenses, &x.GST, &x.Other, &x.Net} {
			*p = round(*p)
		}
		if x.Closing < f.MinClosing {
			f.MinClosing, f.MinWeek = x.Closing, x.Start
		}
	}
	f.Weeks = weeks
	f.Assumptions = []string{i18n.T(lang, "asm.dso", dso), i18n.T(lang, "asm.dpo", dpo), i18n.T(lang, "asm.run", INR(sales), INR(purch)), i18n.T(lang, "asm.exp", INR(gst))}
	if !reg.India() {
		f.Assumptions[3] = i18n.T(lang, "asm.exp.vat", INR(3*gst))
	}
	f.Source = Source{"13-week cash forecast", "open bills, last-12-week run-rates, recurring expenses and GST, from " + f.AsOf, 0}
	return f, nil
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// ---------- Health check & actions ----------

type Check struct {
	Name   string `json:"name"`
	Status string `json:"status"` // good | warn | bad
	Value  string `json:"value"`
	Detail string `json:"detail"`
}

type ActionItem struct {
	Title  string  `json:"title"`
	Detail string  `json:"detail"`
	Amount float64 `json:"amount"`
	Kind   string  `json:"kind"` // collect | pay | prepare | stock
	Party  string  `json:"party,omitempty"`
}

type CFODesk struct {
	Checks   []Check        `json:"checks"`
	Actions  []ActionItem   `json:"actions"`
	WC       WorkingCapital `json:"working_capital"`
	Forecast Forecast       `json:"forecast"`
}

func Desk(ctx context.Context, tx pgx.Tx, company string, today time.Time, w WhatIf, lang string) (CFODesk, error) {
	var d CFODesk
	var err error
	T := func(k string, a ...any) string { return i18n.T(lang, k, a...) }
	if d.Forecast, err = CashForecast(ctx, tx, company, today, w, lang); err != nil {
		return d, err
	}
	if d.WC, err = WorkingCapitalReport(ctx, tx, company, today); err != nil {
		return d, err
	}
	pos, err := CashPosition(ctx, tx, company, today)
	if err != nil {
		return d, err
	}
	ag, err := AgeingReport(ctx, tx, company, today, false)
	if err != nil {
		return d, err
	}
	pg, err := AgeingReport(ctx, tx, company, today, true)
	if err != nil {
		return d, err
	}
	fy := Period{From: FYStart(today), To: today}
	pnl, err := ProfitAndLoss(ctx, tx, company, fy)
	if err != nil {
		return d, err
	}
	tops, _, err := TopParties(ctx, tx, company, fy, false, 1)
	if err != nil {
		return d, err
	}
	st, err := StockSummary(ctx, tx, company, today)
	if err != nil {
		return d, err
	}
	var monthlyOut float64
	_ = tx.QueryRow(ctx, base+`SELECT COALESCE(sum(amt),0)/3 FROM el WHERE root IN `+bankRoots+` AND amt > 0 AND d > $2::date - 91 AND d <= $2`, company, today).Scan(&monthlyOut)

	status := func(good, warn bool) string {
		if good {
			return "good"
		}
		if warn {
			return "warn"
		}
		return "bad"
	}
	runway := 99.0
	if monthlyOut > 0 {
		runway = pos.BankAndCash / monthlyOut
	}
	d.Checks = append(d.Checks, Check{T("chk.runway"), status(runway >= 6, runway >= 3), T("chk.runway.val", runway), T("chk.runway.det", INR(pos.BankAndCash), INR(monthlyOut))})
	old := ag.Buckets[2] + ag.Buckets[3]
	share := 0.0
	if ag.Total > 0 {
		share = old / ag.Total * 100
	}
	oldDet := T("chk.oldrecv.det", INR(old), INR(ag.Total))
	if lang != "en" { // the Hindi/Tamil sentences name the total first
		oldDet = T("chk.oldrecv.det", INR(ag.Total), INR(old))
	}
	d.Checks = append(d.Checks, Check{T("chk.oldrecv"), status(share < 15, share < 30), T("chk.oldrecv.val", share), oldDet})
	d.Checks = append(d.Checks, Check{T("chk.dso"), status(d.WC.DSO < 45, d.WC.DSO < 75), T("chk.dso.val", d.WC.DSO), T("chk.dso.det", d.WC.DSO, d.WC.DPO)})
	if len(tops) > 0 && pnl.Sales > 0 {
		c := tops[0].Amount / (pnl.Sales * 1.18) * 100
		d.Checks = append(d.Checks, Check{T("chk.conc"), status(c < 25, c < 40), T("chk.conc.val", c, tops[0].Name), T("chk.conc.det")})
	}
	d.Checks = append(d.Checks, Check{T("chk.margin"), status(pnl.NetMarginPct >= 10, pnl.NetMarginPct > 0), fmt.Sprintf("%.1f%%", pnl.NetMarginPct), T("chk.margin.det")})
	d.Checks = append(d.Checks, Check{T("chk.low"), status(d.Forecast.MinClosing > monthlyOut, d.Forecast.MinClosing > 0), INR(d.Forecast.MinClosing), T("chk.low.det", d.Forecast.MinWeek)})
	if st.ClosingValue > 0 {
		ds := st.DeadValue / st.ClosingValue * 100
		d.Checks = append(d.Checks, Check{T("chk.dead"), status(ds < 10, ds < 25), T("chk.dead.val", ds), T("chk.dead.det", INR(st.DeadValue))})
	}

	// Three things to do this week, ranked by rupee impact.
	var cands []ActionItem
	for _, p := range ag.Parties {
		if o := p.D31 + p.D61 + p.D90; o > 0 {
			cands = append(cands, ActionItem{T("act.chase", p.Party), T("act.chase.det", INR(o), p.OldestDays), o, "collect", p.Party})
		}
	}
	for _, p := range pg.Parties {
		if p.OldestDays >= 75 {
			cands = append(cands, ActionItem{T("act.pay", p.Party), T("act.pay.det", p.OldestDays, INR(p.D61+p.D90)), (p.D61 + p.D90) * 0.6, "pay", p.Party})
		}
	}
	if len(d.Forecast.Weeks) > 0 {
		w0 := d.Forecast.Weeks[0]
		if big := w0.Expenses + w0.GST; big > 0 {
			cands = append(cands, ActionItem{T("act.prep"), T("act.prep.det", INR(big)), big * 0.5, "prepare", ""})
		}
	}
	if st.DeadValue > 0 {
		for _, it := range st.Items {
			if it.Status == "dead" && it.ClosingValue > 0 {
				cands = append(cands, ActionItem{T("act.stock", it.Item), T("act.stock.det", it.ClosingQty, INR(it.ClosingValue)), it.ClosingValue * 0.5, "stock", ""})
			}
		}
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].Amount > cands[j].Amount })
	seen := map[string]bool{}
	for _, c := range cands {
		if len(d.Actions) == 3 {
			break
		}
		if seen[c.Kind+c.Party] {
			continue
		}
		seen[c.Kind+c.Party] = true
		d.Actions = append(d.Actions, c)
	}
	return d, nil
}
