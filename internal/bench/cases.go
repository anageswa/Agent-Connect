package bench

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"agentlayer/internal/books"
	"agentlayer/internal/llm"
)

// The cases are the work each role really gets, in English, Hindi/Hinglish
// and Tamil/Tanglish, on the demo company's books. Answers that depend on the
// books are worked out from the books at run time, so the cases stay right as
// the demo's dates move.

type ClassifyCase struct {
	Q, Intent, Lang, Party string // Party "" = not checked
}

type Check struct {
	Number float64 // the answer must contain this figure (within 1%), when Name is ""
	Name   string  // or this name
	Label  string
}

type AnalyzeCase struct {
	Q, Lang string // Lang: the reply must be in this script (en, hi = Devanagari, ta = Tamil)
	Truth   func(ctx context.Context, tx pgx.Tx, co string, today time.Time) ([]Check, error)
}

type WatchCase struct {
	Q                         string
	Kind, Party, Item, Ledger string
	Amount, Qty               float64
	Days                      int
	Repeat                    string // "" = not checked
}

type DraftCase struct {
	Q                  string
	Type, Counterparty string
	Amount             float64
	Bank               string // "" = not checked
	Unknown            bool   // the named party isn't in Tally: the model must say so
}

type BillCase struct {
	File, Supplier, Invoice string
	Total                   float64
	Warning                 string // a warning that must appear (regexp), "" = none required
	New                     bool   // supplier isn't in Tally: must come back as NEW
}

var Classify = []ClassifyCase{
	{"kitne paise log humko dene wale hain abhi", "receivables", "hi", ""},
	{"how much cash is lying in the bank today", "position", "en", ""},
	{"show me what came in and went out yesterday", "daybook", "en", ""},
	{"what did we actually make last month after all costs", "pnl", "en", ""},
	{"which vendors am I buying from the most this year", "top_suppliers", "en", ""},
	{"நம்ம கஸ்டமர்ஸ்ல யாரு அதிகமா வாங்குறாங்க", "top_customers", "ta", ""},
	{"पिछले महीने बिजली और किराये पर कितना खर्च हुआ", "expenses", "hi", ""},
	{"Sharma Traders ka pura hisaab dikhao", "ledger", "hi", "Sharma Traders"},
	{"how much do we still have to pay our suppliers", "payables", "en", ""},
	{"what were total sales in October", "sales", "en", ""},
	{"send a payment reminder to Patel Textiles", "reminders", "en", ""},
	{"write me a poem about the monsoon", "other", "en", ""},
	{"எங்க சப்ளையர்களுக்கு எவ்வளவு கொடுக்கணும்", "payables", "ta", ""},
	{"is quarter mein purchase kitna hua", "purchases", "hi", ""},
	{"Gupta Electricals account statement anuppunga", "ledger", "ta", "Gupta Electricals"},
}

func month(t time.Time, back int) books.Period {
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location()).AddDate(0, -back, 0)
	last := first.AddDate(0, 1, -1)
	if back == 0 {
		last = t
	}
	return books.Period{From: first, To: last, Label: first.Format("January 2006")}
}

func pnl(ctx context.Context, tx pgx.Tx, co string, p books.Period) (books.PnL, error) {
	return books.ProfitAndLoss(ctx, tx, co, p)
}

var Analyze = []AnalyzeCase{
	{"What was my net profit last month, and was it better or worse than the month before?", "en",
		func(ctx context.Context, tx pgx.Tx, co string, t time.Time) ([]Check, error) {
			v, err := pnl(ctx, tx, co, month(t, 1))
			return []Check{{Number: v.NetProfit, Label: "net profit last month"}}, err
		}},
	{"Which customer owes me the most right now, and how much?", "en",
		func(ctx context.Context, tx pgx.Tx, co string, t time.Time) ([]Check, error) {
			v, err := books.AgeingReport(ctx, tx, co, t, false)
			if err != nil || len(v.Parties) == 0 {
				return nil, err
			}
			return []Check{{Name: v.Parties[0].Party, Label: "top debtor"}, {Number: v.Parties[0].Outstanding, Label: "amount owed"}}, nil
		}},
	{"Who was my biggest supplier by purchases this financial year?", "en",
		func(ctx context.Context, tx pgx.Tx, co string, t time.Time) ([]Check, error) {
			v, _, err := books.TopParties(ctx, tx, co, books.Period{From: books.FYStart(t), To: t}, true, 1)
			if err != nil || len(v) == 0 {
				return nil, err
			}
			return []Check{{Name: v[0].Name, Label: "top supplier"}}, nil
		}},
	{"How much money do I have in bank and cash today?", "en",
		func(ctx context.Context, tx pgx.Tx, co string, t time.Time) ([]Check, error) {
			v, err := books.CashPosition(ctx, tx, co, t)
			return []Check{{Number: v.BankAndCash, Label: "bank and cash"}}, err
		}},
	{"இந்த மாசம் இதுவரை விற்பனை எவ்வளவு?", "ta",
		func(ctx context.Context, tx pgx.Tx, co string, t time.Time) ([]Check, error) {
			v, err := pnl(ctx, tx, co, month(t, 0))
			return []Check{{Number: v.Sales, Label: "sales this month"}}, err
		}},
	{"पिछले महीने कुल बिक्री कितनी हुई?", "hi",
		func(ctx context.Context, tx pgx.Tx, co string, t time.Time) ([]Check, error) {
			v, err := pnl(ctx, tx, co, month(t, 1))
			return []Check{{Number: v.Sales, Label: "sales last month"}}, err
		}},
	{"How much do I owe my suppliers in total?", "en",
		func(ctx context.Context, tx pgx.Tx, co string, t time.Time) ([]Check, error) {
			v, err := books.CashPosition(ctx, tx, co, t)
			return []Check{{Number: v.Payables, Label: "payables"}}, err
		}},
}

const hdfc = "HDFC Bank Current A/c"

var Watch = []WatchCase{
	{Q: "ping me whenever the HDFC account dips under 5 lakh", Kind: "balance_below", Ledger: hdfc, Amount: 500000, Repeat: "rearm"},
	{Q: "tell me when Sharma Traders pays", Kind: "payment_received", Party: "Sharma Traders"},
	{Q: "alert me if Copper Wire stock goes below 20 coils", Kind: "stock_below", Item: "Copper Wire 2.5sqmm (90m)", Qty: 20},
	{Q: "let me know every time Gupta's overdue crosses 10 lakh", Kind: "overdue_above", Party: "Gupta Electricals", Amount: 1000000, Repeat: "rearm"},
	{Q: "remind me about supplier bills due in the next 7 days", Kind: "bill_due_in", Days: 7},
	{Q: "Patel Textiles paisa bheje toh batana", Kind: "payment_received", Party: "Patel Textiles"},
}

var Draft = []DraftCase{
	{Q: "paid Sharma 20k by HDFC", Type: "Payment", Counterparty: "Sharma Traders", Amount: 20000, Bank: hdfc},
	{Q: "received 1.5 lakh from Gupta Electricals in bank", Type: "Receipt", Counterparty: "Gupta Electricals", Amount: 150000, Bank: hdfc},
	{Q: "Lakshmi Chemicals ko 45000 diye cheque se", Type: "Payment", Counterparty: "Lakshmi Chemicals", Amount: 45000, Bank: hdfc},
	{Q: "Om Logistics-ku 12,500 koduthom", Type: "Payment", Counterparty: "Om Logistics", Amount: 12500},
	{Q: "got 75k from Iyer today", Type: "Receipt", Counterparty: "Iyer & Sons", Amount: 75000},
	{Q: "paid Ramesh Plumbers 8000 for the pipe repair", Unknown: true},
}

var Bills = []BillCase{
	{File: "01-bharat-steel-invoice.pdf", Supplier: "Bharat Steel Supplies", Invoice: "BSS/26-27/1184", Total: 100890},
	{File: "02-lakshmi-chemicals-overcharged.png", Supplier: "Lakshmi Chemicals", Invoice: "LC/2456", Total: 49383, Warning: `(?i)overcharg|more than|doesn't match|mismatch`},
	{File: "03-ganesh-packaging-photo.jpg", Supplier: "Ganesh Packaging", Invoice: "GP-0932", Total: 38940},
	{File: "05-om-logistics-freight.png", Supplier: "Om Logistics", Invoice: "OL/TN/7781", Total: 20475},
	{File: "06-murugan-cash-memo.jpg", New: true},
	{File: "07-sai-raw-materials-tamil.png", Supplier: "Sai Raw Materials", Invoice: "SRM/1520", Total: 69620},
}

// CaseCount is how many cases a role has.
func CaseCount(r llm.Role) int {
	switch r {
	case llm.Analysis:
		return len(Analyze)
	case llm.Vision:
		return len(Bills)
	}
	return len(Classify) + len(Watch) + len(Draft)
}
