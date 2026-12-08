package books

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"agentlayer/internal/i18n"
)

type CloseItem struct {
	Item   string `json:"item"`
	Status string `json:"status"` // done | attention | manual
	Detail string `json:"detail"`
}

// MonthEndClose runs the deterministic month-end checklist as of monthEnd.
func MonthEndClose(ctx context.Context, tx pgx.Tx, company string, monthEnd time.Time, lang string) ([]CloseItem, error) {
	var out []CloseItem
	T := func(k string, a ...any) string { return i18n.T(lang, k, a...) }
	add := func(item string, ok bool, okText, badText string) {
		st, d := "done", okText
		if !ok {
			st, d = "attention", badText
		}
		out = append(out, CloseItem{item, st, d})
	}
	var last time.Time
	_ = tx.QueryRow(ctx, `SELECT last_sync_at FROM app.companies WHERE guid = $1`, company).Scan(&last)
	add(T("cl.sync"), time.Since(last) < 24*time.Hour, T("cl.sync.ok", last.Format("2 Jan 15:04")), T("cl.sync.bad", last.Format("2 Jan 15:04")))

	tb, err := TrialBalanceReport(ctx, tx, company, monthEnd)
	if err != nil {
		return nil, err
	}
	add(T("cl.tb"), tb.Difference == 0, T("cl.tb.ok", INR(tb.TotalDebit)), T("cl.tb.bad", INR(tb.Difference)))

	var pending, approved int
	_ = tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE status='pending'), count(*) FILTER (WHERE status='approved') FROM app.drafts WHERE company_guid = $1`, company).Scan(&pending, &approved)
	add(T("cl.wait"), pending+approved == 0, T("cl.wait.ok"), T("cl.wait.bad", pending, approved))

	bals, err := ledgerBalances(ctx, tx, company, monthEnd)
	if err != nil {
		return nil, err
	}
	var custAdv, suppAdv, negBank []string
	for _, b := range bals {
		switch {
		case b.root == "Sundry Debtors" && b.bal > 0.5:
			custAdv = append(custAdv, b.name+" "+INR(b.bal))
		case b.root == "Sundry Creditors" && b.bal < -0.5:
			suppAdv = append(suppAdv, b.name+" "+INR(-b.bal))
		case (b.root == "Bank Accounts" || b.root == "Cash-in-Hand") && b.bal > 0.5:
			negBank = append(negBank, b.name)
		}
	}
	add(T("cl.cadv"), len(custAdv) == 0, T("cl.cadv.ok"), T("cl.cadv.bad", len(custAdv), custAdv))
	add(T("cl.sadv"), len(suppAdv) == 0, T("cl.sadv.ok"), T("cl.sadv.bad", len(suppAdv), suppAdv))
	add(T("cl.neg"), len(negBank) == 0, T("cl.neg.ok"), T("cl.neg.bad", negBank))

	first := time.Date(monthEnd.Year(), monthEnd.Month(), 1, 0, 0, 0, 0, time.UTC)
	g, err := GSTSummaryReport(ctx, tx, company, Period{From: first, To: monthEnd})
	if err != nil {
		return nil, err
	}
	var gstBal float64
	for _, b := range bals {
		if b.root == "Duties & Taxes" {
			gstBal += b.bal
		}
	}
	thisMonth := 0.0
	if len(g.Months) > 0 {
		thisMonth = g.Months[0].NetPayable
	}
	if RegionOf(ctx, tx, company).India() {
		add(T("cl.gst"), gstBal <= thisMonth+1, T("cl.gst.ok"), T("cl.gst.bad", INR(gstBal), INR(thisMonth)))
	} else { // UAE: only this quarter's VAT should be outstanding
		q, err := QuarterVAT(ctx, tx, company, monthEnd)
		if err != nil {
			return nil, err
		}
		add(T("cl.vat"), gstBal <= q+1, T("cl.vat.ok"), T("cl.vat.bad", INR(gstBal), INR(q)))
	}

	ag, err := AgeingReport(ctx, tx, company, monthEnd, false)
	if err != nil {
		return nil, err
	}
	add(T("cl.old"), ag.Buckets[3] < 1, T("cl.old.ok"), T("cl.old.bad", INR(ag.Buckets[3])))
	st, err := StockSummary(ctx, tx, company, monthEnd)
	if err != nil {
		return nil, err
	}
	add(T("cl.dead"), st.DeadValue < 1, T("cl.dead.ok"), T("cl.dead.bad", INR(st.DeadValue)))
	out = append(out, CloseItem{T("cl.bank"), "manual", T("cl.bank.det")}, CloseItem{T("cl.dep"), "manual", T("cl.dep.det")})
	return out, nil
}
