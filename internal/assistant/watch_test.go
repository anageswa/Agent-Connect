package assistant

import (
	"testing"

	"agentlayer/internal/books"
)

var wLedgers = []books.Ledger{{Name: "Sharma Traders", Group: "Sundry Debtors"}, {Name: "Gupta Electricals", Group: "Sundry Debtors"},
	{Name: "HDFC Bank Current A/c", Group: "Bank Accounts"}, {Name: "Cash", Group: "Cash-in-Hand"}, {Name: "Om Logistics", Group: "Sundry Creditors"}}
var wItems = []books.StockRow{{Item: "PVC Pipe"}, {Item: "Steel Rod 12mm"}}

func TestIsWatchRequest(t *testing.T) {
	yes := []string{"remind me when I receive payment from Sharma Traders", "Alert me if stock of PVC Pipe drops below 50",
		"let me know when Gupta Electricals pays", "notify me if bank balance falls below 2 lakh", "set an alert for supplier bills due in 7 days",
		"जब Sharma Traders से पेमेंट आए तो बताना", "अगर PVC Pipe का स्टॉक 50 से कम हो तो बताना", "jab Sharma Traders ka payment aaye to batana",
		"Sharma Traders-இடமிருந்து பணம் வந்தா சொல்லு", "PVC Pipe சரக்கு 50-க்குக் கீழே போனா சொல்லு", "Sharma Traders panam vandha sollu"}
	no := []string{"send payment reminders", "chase Gupta Electricals", "who owes us money?", "remind Sharma Traders to pay",
		"Paid 12,500 to Om Logistics from HDFC", "நினைவூட்டல் அனுப்பு", "रिमाइंडर भेजें", "how much stock of PVC Pipe?"}
	for _, q := range yes {
		if !IsWatchRequest(q) {
			t.Errorf("should be an alert: %q", q)
		}
	}
	for _, q := range no {
		if IsWatchRequest(q) {
			t.Errorf("should NOT be an alert: %q", q)
		}
	}
}

func TestParseWatchRules(t *testing.T) {
	cases := []struct {
		q    string
		want books.WatchRule
	}{
		{"remind me when I receive payment from Sharma Traders", books.WatchRule{Kind: books.WatchPayment, Party: "Sharma Traders", Repeat: "once"}},
		{"tell me every time Gupta Electricals pays 50,000 or more", books.WatchRule{Kind: books.WatchPayment, Party: "Gupta Electricals", Amount: 50000, Repeat: "rearm"}},
		{"Alert me if stock of PVC Pipe drops below 50", books.WatchRule{Kind: books.WatchStock, Item: "PVC Pipe", Qty: 50, Repeat: "once"}},
		{"alert me if Steel Rod 12mm stock is under 120 pcs", books.WatchRule{Kind: books.WatchStock, Item: "Steel Rod 12mm", Qty: 120, Repeat: "once"}},
		{"alert me if Gupta Electricals overdue crosses 5 lakh", books.WatchRule{Kind: books.WatchOverdue, Party: "Gupta Electricals", Amount: 500000, Days: 30, Repeat: "once"}},
		{"notify me if any dues older than 90 days go above 1 lakh", books.WatchRule{Kind: books.WatchOverdue, Amount: 100000, Days: 90, Repeat: "once"}},
		{"notify me if bank balance falls below 2 lakh", books.WatchRule{Kind: books.WatchBalance, Amount: 200000, Repeat: "once"}},
		{"alert me if HDFC Bank Current A/c goes below 1,50,000", books.WatchRule{Kind: books.WatchBalance, Ledger: "HDFC Bank Current A/c", Amount: 150000, Repeat: "once"}},
		{"alert me when cash is below 20000", books.WatchRule{Kind: books.WatchBalance, Ledger: "Cash", Amount: 20000, Repeat: "once"}},
		{"remind me when supplier bills are due in 5 days", books.WatchRule{Kind: books.WatchBillsDue, Days: 5, Repeat: "once"}},
		{"जब Sharma Traders से पेमेंट आए तो बताना", books.WatchRule{Kind: books.WatchPayment, Party: "Sharma Traders", Repeat: "once"}},
		{"अगर PVC Pipe का स्टॉक 50 से कम हो तो बताना", books.WatchRule{Kind: books.WatchStock, Item: "PVC Pipe", Qty: 50, Repeat: "once"}},
		{"Sharma Traders-இடமிருந்து பணம் வந்தா சொல்லு", books.WatchRule{Kind: books.WatchPayment, Party: "Sharma Traders", Repeat: "once"}},
		{"PVC Pipe சரக்கு 50-க்குக் கீழே போனா சொல்லு", books.WatchRule{Kind: books.WatchStock, Item: "PVC Pipe", Qty: 50, Repeat: "once"}},
	}
	for _, c := range cases {
		p := parseWatchRules(c.q, wLedgers, wItems)
		if p.Missing != "" || p.Rule != c.want {
			t.Errorf("%q:\n got  %+v (missing %q)\n want %+v", c.q, p.Rule, p.Missing, c.want)
		}
	}
	for q, missing := range map[string]string{"remind me when I receive payment from Nobody Pvt Ltd": "party",
		"alert me if stock of Copper Wire drops below 5": "item", "alert me if stock of PVC Pipe drops": "qty", "notify me if bank balance falls low": "amount"} {
		if p := parseWatchRules(q, wLedgers, wItems); p.Missing != missing {
			t.Errorf("%q: missing %q, want %q", q, p.Missing, missing)
		}
	}
}

func TestWatchReadbackLanguages(t *testing.T) {
	w := books.WatchRule{Kind: books.WatchStock, Item: "PVC Pipe", Qty: 50, Repeat: "once"}
	if s := WatchReadback("ta", w); !containsTamil(s) {
		t.Errorf("tamil: %s", s)
	}
	if s := WatchReadback("hi", w); !containsDevanagari(s) {
		t.Errorf("hindi: %s", s)
	}
}

func containsTamil(s string) bool {
	for _, r := range s {
		if r >= 0x0B80 && r <= 0x0BFF {
			return true
		}
	}
	return false
}

func containsDevanagari(s string) bool {
	for _, r := range s {
		if r >= 0x0900 && r <= 0x097F {
			return true
		}
	}
	return false
}
