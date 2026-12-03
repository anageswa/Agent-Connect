package books

import "testing"

func TestMatchLedgerSpoken(t *testing.T) {
	ls := []Ledger{{"Sharma Traders", "Sundry Debtors"}, {"Gupta Electricals", "Sundry Debtors"}, {"Iyer & Sons", "Sundry Debtors"},
		{"Khan Hardware", "Sundry Debtors"}, {"Om Logistics", "Sundry Creditors"}, {"Bharat Steel Supplies", "Sundry Creditors"},
		{"Patel Textiles", "Sundry Debtors"}, {"HDFC Bank Current A/c", "Bank Accounts"}, {"Lakshmi Chemicals", "Sundry Creditors"}}
	for text, want := range map[string]string{
		"சர்மா Traders எவ்வளவு பாக்கித் தரண்ணும்.":             "Sharma Traders",
		"சர்மா திரெடர்ஸ் எவ்வளவு பாக்கி":                       "Sharma Traders",
		"குப்தா எலக்ட்ரிகல்ஸ் கிட்ட இருந்து எவ்வளவு வந்துச்சு": "Gupta Electricals",
		"ஓம் லாஜிஸ்டிக்ஸுக்கு பன்னிரண்டாயிரம்":                 "Om Logistics",
		"ஐயர் அண்ட் சன்ஸ் பாக்கி":                              "Iyer & Sons",
		"शर्मा ट्रेडर्स से कितना लेना है":                      "Sharma Traders",
		"खान हार्डवेयर का खाता":                                "Khan Hardware",
		"लक्ष्मी केमिकल्स को कितना देना है":                    "Lakshmi Chemicals",
		"பாரத் ஸ்டீல் பில்":                                    "Bharat Steel Supplies",
	} {
		l, ok := MatchLedgerSpoken(ls, text)
		if !ok || l.Name != want {
			t.Errorf("%s (%q): got %q %v, want %q", text, Transliterate(text), l.Name, ok, want)
		}
	}
	for _, text := range []string{"இந்த மாசம் விற்பனை எவ்வளவு?", "बैंक में कितना पैसा है", "ஸ்டீல் வாங்கினோம்"} {
		if l, ok := MatchLedgerSpoken(ls, text); ok {
			t.Errorf("%s: matched %q, want none", text, l.Name)
		}
	}
}
