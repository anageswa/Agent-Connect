package assistant

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"agentlayer/internal/books"
)

var testLedgers = []books.Ledger{
	{Name: "HDFC Bank Current A/c", Group: "Bank Accounts"}, {Name: "Cash", Group: "Cash-in-Hand"},
	{Name: "Khan Hardware", Group: "Sundry Debtors"}, {Name: "Om Logistics", Group: "Sundry Creditors"},
	{Name: "Sharma Traders", Group: "Sundry Debtors"}, {Name: "Rent", Group: "Indirect Expenses"},
}

func TestParseDraftBankPhrasingAndTypos(t *testing.T) {
	today := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	for text, want := range map[string]string{
		"12500 for steel from Kham hardware HDFC account debited":       "Payment Khan Hardware -12500",
		"8500 for steel pipes from Khan Hardware, HDFC account debited": "Payment Khan Hardware -8500",
		"40000 credited in HDFC from Sharma Tradres":                    "Receipt Sharma Traders 40000",
		"Paid 12,500 to Om Logistcs from HDFC":                          "Payment Om Logistics -12500",
	} {
		v, ok := parseDraft(text, testLedgers, today)
		if !ok {
			t.Errorf("%q: not read", text)
			continue
		}
		var party string
		var amt float64
		for _, e := range v.Entries {
			if e.Ledger != "HDFC Bank Current A/c" {
				party, amt = e.Ledger, e.Amount
			}
		}
		if got := v.Type + " " + party + " " + strconv.FormatFloat(amt, 'f', -1, 64); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

func TestDraftProblemSaysWhatIsMissing(t *testing.T) {
	for text, want := range map[string]string{
		"steel from Khan Hardware":              "amount",
		"12500 steel Khan Hardware":             "paid out or received",
		"Paid 12500 to Zebra Imports from HDFC": "party",
	} {
		if got := draftProblem(text, testLedgers); !strings.Contains(got, want) {
			t.Errorf("%q: %q should mention %q", text, got, want)
		}
	}
}
