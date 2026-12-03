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

// A note that names a party Tally doesn't have must not be posted to another
// ledger that merely shares a word with it (the item bought, a surname).
func TestParseDraftNeverSubstitutesParty(t *testing.T) {
	today := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	ledgers := append([]books.Ledger{{Name: "Bharat Steel Supplies", Group: "Sundry Creditors"}, {Name: "Gupta Electricals", Group: "Sundry Debtors"}}, testLedgers...)
	for _, text := range []string{
		"Paid Khan Enterprises 12000 for Steel from HDFC", // "Steel" is what was bought; Khan Enterprises isn't a ledger
		"Paid 5000 to Bharat Logistics from HDFC",         // shares "Bharat" only
		"Received 20000 from Gupta Traders in HDFC",       // shares "Gupta" only
	} {
		if v, ok := parseDraft(text, ledgers, today); ok {
			t.Errorf("%q: rules guessed %v; must fall through (AI / clear error)", text, v.Entries)
		}
	}
	// Full names (and one-letter typos) still read instantly.
	for text, want := range map[string]string{
		"Paid 12000 to Bharat Steel Supplies for steel from HDFC": "Bharat Steel Supplies",
		"Received 20000 from Gupta Electrcals in HDFC":            "Gupta Electricals",
		"Paid 5000 to Sharma from HDFC":                           "Sharma Traders", // "Traders" is a generic word
	} {
		v, ok := parseDraft(text, ledgers, today)
		if !ok || v.Party != want {
			t.Errorf("%q: got %v %v, want %s", text, ok, v.Party, want)
		}
	}
}

func TestUnknownPartyMessage(t *testing.T) {
	m := unknownPartyMessage("Khan Enterprises", testLedgers)
	if !strings.Contains(m, `"Khan Enterprises" isn't a ledger`) || !strings.Contains(m, "Did you mean Khan Hardware") || !strings.Contains(m, "create the ledger in Tally") {
		t.Errorf("message: %s", m)
	}
}

func TestLineMismatchSaysHowMuch(t *testing.T) {
	got := lineMismatch("Industrial Adhesive 5L", 40, 980, 41200, 0.18)
	want := `Overcharged on "Industrial Adhesive 5L": 40 × ₹980 is ₹39,200, but the bill says ₹41,200. That's ₹2,000 more (₹2,360 with GST). Ask the supplier for a credit note before paying.`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if got := lineMismatch("Box", 10, 50, 450, 0.18); got != `Check "Box": 10 × ₹50 is ₹500, but the bill says ₹450.` {
		t.Error(got)
	}
}
