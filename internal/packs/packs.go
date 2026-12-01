// Package packs builds Excel workpacks (MIS, dunning, month-end close) from
// the same SQL reports the app shows, so the numbers always agree.
package packs

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/xuri/excelize/v2"

	"agentlayer/internal/books"
	"agentlayer/internal/i18n"
)

var Names = map[string]string{"mis": "Monthly MIS pack", "dunning": "Receivables & dunning pack", "close": "Month-end close checklist"}

type book struct {
	f             *excelize.File
	hdr, money, b int
	sheetCreated  bool
}

func newBook() *book {
	f := excelize.NewFile()
	hdr, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "FFFFFF"}, Fill: excelize.Fill{Type: "pattern", Color: []string{"4F46E5"}, Pattern: 1}})
	money, _ := f.NewStyle(&excelize.Style{CustomNumFmt: strPtr(`[$₹-4009]#,##,##0;-[$₹-4009]#,##,##0`)})
	bold, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 13}})
	return &book{f: f, hdr: hdr, money: money, b: bold}
}

func strPtr(s string) *string { return &s }

// sheet writes a titled table. Numeric cells get rupee formatting.
func (k *book) sheet(name, title string, cols []string, rows [][]any) {
	if !k.sheetCreated {
		_ = k.f.SetSheetName("Sheet1", name)
		k.sheetCreated = true
	} else {
		_, _ = k.f.NewSheet(name)
	}
	_ = k.f.SetCellValue(name, "A1", title)
	_ = k.f.SetCellStyle(name, "A1", "A1", k.b)
	for i, c := range cols {
		cell, _ := excelize.CoordinatesToCellName(i+1, 3)
		_ = k.f.SetCellValue(name, cell, c)
		_ = k.f.SetCellStyle(name, cell, cell, k.hdr)
		_ = k.f.SetColWidth(name, colName(i+1), colName(i+1), 18)
	}
	_ = k.f.SetColWidth(name, "A", "A", 34)
	for r, row := range rows {
		for c, v := range row {
			cell, _ := excelize.CoordinatesToCellName(c+1, r+4)
			_ = k.f.SetCellValue(name, cell, v)
			if _, ok := v.(float64); ok {
				_ = k.f.SetCellStyle(name, cell, cell, k.money)
			}
		}
	}
}

// Table builds a one-sheet workbook from any table (used to attach reports on
// WhatsApp). Strings are written as text, never as formulas.
func Table(sheet, title string, cols []string, rows [][]any) ([]byte, error) {
	k := newBook()
	k.sheet(clipSheet(sheet), title, cols, rows)
	return k.bytes()
}

// clipSheet keeps sheet names inside Excel's 31-character limit and character set.
func clipSheet(s string) string {
	s = strings.NewReplacer(":", " ", "/", "-", "\\", "-", "?", "", "*", "", "[", "(", "]", ")").Replace(s)
	if r := []rune(s); len(r) > 31 {
		s = string(r[:31])
	}
	return s
}

func colName(i int) string { n, _ := excelize.ColumnNumberToName(i); return n }

func (k *book) bytes() ([]byte, error) {
	var buf bytes.Buffer
	if err := k.f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Build generates a pack for the month containing `month` (as of its last day, or today if earlier).
func Build(ctx context.Context, tx pgx.Tx, company, companyName, pack string, month, today time.Time, lang string) ([]byte, string, error) {
	first := time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := first.AddDate(0, 1, -1)
	if end.After(today) {
		end = today
	}
	k := newBook()
	stamp := fmt.Sprintf("%s — %s (generated %s)", companyName, first.Format("January 2006"), today.Format("2 Jan 2006"))
	switch pack {
	case "mis":
		cur := books.Period{From: first, To: end}
		prev := books.Period{From: first.AddDate(0, -1, 0), To: first.AddDate(0, 0, -1)}
		fy := books.Period{From: books.FYStart(end), To: end}
		pc, err := books.ProfitAndLoss(ctx, tx, company, cur)
		if err != nil {
			return nil, "", err
		}
		pp, _ := books.ProfitAndLoss(ctx, tx, company, prev)
		pf, _ := books.ProfitAndLoss(ctx, tx, company, fy)
		pos, _ := books.CashPosition(ctx, tx, company, end)
		wc, _ := books.WorkingCapitalReport(ctx, tx, company, end)
		g, _ := books.GSTSummaryReport(ctx, tx, company, cur)
		gst := 0.0
		if len(g.Months) > 0 {
			gst = g.Months[0].NetPayable
		}
		k.sheet("Summary", "MIS summary · "+stamp, []string{"Metric", "Value"}, [][]any{
			{"Sales (this month)", pc.Sales}, {"Net profit (this month)", pc.NetProfit}, {"Net margin % (this month)", pc.NetMarginPct},
			{"Sales (FY to date)", pf.Sales}, {"Net profit (FY to date)", pf.NetProfit},
			{"Bank & cash", pos.BankAndCash}, {"Receivables", pos.Receivables}, {"Payables", pos.Payables},
			{"DSO (days)", wc.DSO}, {"DPO (days)", wc.DPO}, {"GST payable for the month", gst}})
		row := func(label string, f func(books.PnL) float64) []any { return []any{label, f(pc), f(pp), f(pf)} }
		k.sheet("P&L", "Profit & loss · "+stamp, []string{"", first.Format("Jan 2006"), prev.From.Format("Jan 2006"), "FY to date"}, [][]any{
			row("Sales", func(p books.PnL) float64 { return p.Sales }), row("Purchases", func(p books.PnL) float64 { return p.Purchases }),
			row("Direct expenses", func(p books.PnL) float64 { return p.DirectExpenses }), row("Gross profit", func(p books.PnL) float64 { return p.GrossProfit }),
			row("Other income", func(p books.PnL) float64 { return p.OtherIncome }), row("Indirect expenses", func(p books.PnL) float64 { return p.IndirectExpense }),
			row("Net profit", func(p books.PnL) float64 { return p.NetProfit })})
		bs, _ := books.BalanceSheetReport(ctx, tx, company, end)
		var bsr [][]any
		for _, x := range bs.Liabilities {
			bsr = append(bsr, []any{"Liability: " + x.Group, x.Amount})
		}
		for _, x := range bs.Assets {
			bsr = append(bsr, []any{"Asset: " + x.Group, x.Amount})
		}
		k.sheet("Balance sheet", "Balance sheet as of "+end.Format("2 Jan 2006"), []string{"", "Amount"}, bsr)
		addAgeing(ctx, tx, k, company, end, false)
		addAgeing(ctx, tx, k, company, end, true)
		tops, _, _ := books.TopParties(ctx, tx, company, cur, false, 10)
		var tr [][]any
		for _, t := range tops {
			tr = append(tr, []any{t.Name, t.Amount, t.Count})
		}
		k.sheet("Top customers", "Top customers · "+stamp, []string{"Customer", "Billed", "Vouchers"}, tr)
		if fc, err := books.CashForecast(ctx, tx, company, today, books.WhatIf{}, lang); err == nil {
			var fr [][]any
			for _, w := range fc.Weeks {
				fr = append(fr, []any{w.Start, w.Collections + w.NewSales + w.Other, w.SupplierPay + w.NewPurchases + w.Expenses + w.GST, w.Closing})
			}
			k.sheet("Cash forecast", "13-week cash forecast from "+fc.AsOf, []string{"Week of", "Inflows", "Outflows", "Closing"}, fr)
		}
	case "dunning":
		addAgeing(ctx, tx, k, company, end, false)
		ag, err := books.AgeingReport(ctx, tx, company, end, false)
		if err != nil {
			return nil, "", err
		}
		var rr [][]any
		for _, p := range ag.Parties {
			if o := p.D31 + p.D61 + p.D90; o > 0 {
				rr = append(rr, []any{p.Party, p.Outstanding, o, p.OldestDays, p.LastPayment,
					i18n.T(lang, "dun.msg", p.Party, books.INR(p.Outstanding), p.OldestDays, companyName)})
			}
		}
		k.sheet("Dunning list", "Customers to chase · "+stamp, []string{"Customer", "Outstanding", "Over 30 days", "Oldest (days)", "Last payment", "Reminder text"}, rr)
	case "close":
		items, err := books.MonthEndClose(ctx, tx, company, end, lang)
		if err != nil {
			return nil, "", err
		}
		var rr [][]any
		for _, it := range items {
			rr = append(rr, []any{it.Item, it.Status, it.Detail})
		}
		k.sheet("Close checklist", "Month-end close · "+stamp, []string{"Check", "Status", "Detail"}, rr)
	default:
		return nil, "", fmt.Errorf("unknown pack %q", pack)
	}
	b, err := k.bytes()
	name := fmt.Sprintf("%s-%s.xlsx", pack, first.Format("2006-01"))
	return b, name, err
}

func addAgeing(ctx context.Context, tx pgx.Tx, k *book, company string, asOf time.Time, payables bool) {
	ag, err := books.AgeingReport(ctx, tx, company, asOf, payables)
	if err != nil {
		return
	}
	var rr [][]any
	for _, p := range ag.Parties {
		rr = append(rr, []any{p.Party, p.Outstanding, p.Current, p.D31, p.D61, p.D90, p.OldestDays})
	}
	name, title := "Receivables", "Receivables ageing as of "
	if payables {
		name, title = "Payables", "Payables ageing as of "
	}
	k.sheet(name, title+asOf.Format("2 Jan 2006"), []string{"Party", "Outstanding", "0-30", "31-60", "61-90", "90+", "Oldest (days)"}, rr)
}
