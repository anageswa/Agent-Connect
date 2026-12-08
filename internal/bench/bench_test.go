package bench

import "testing"

func TestNumbers(t *testing.T) {
	for text, want := range map[string]float64{
		"Net profit was ₹2,00,901 last month": 200901,
		"You have ₹65.2 lakh in the bank":     6520000,
		"Sales: 1.2 crore so far":             12000000,
		"बिक्री ₹22.4 लाख रही":                2240000,
		"விற்பனை ₹5.6 லட்சம்":                 560000,
		"paid 20k":                             20000,
		"Gupta Electricals owes ₹16,40,150.50": 1640150.5,
	} {
		if !hasNear(Numbers(text), want) {
			t.Errorf("%q: got %v, want %v", text, Numbers(text), want)
		}
	}
	if hasNear(Numbers("about ₹21 lakh"), 2240036) {
		t.Error("21 lakh is not within 1% of 22.4 lakh")
	}
}

func TestInScript(t *testing.T) {
	if !inScript("இந்த மாதம் விற்பனை ₹5.6 லட்சம்", "ta") || inScript("Sales were ₹5.6 lakh", "ta") {
		t.Error("tamil")
	}
	if !inScript("पिछले महीने बिक्री ₹22.4 लाख रही", "hi") || !inScript("Sales were ₹5.6 lakh", "en") {
		t.Error("hindi/english")
	}
}
