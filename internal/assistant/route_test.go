package assistant

import "testing"

func TestNeedsAnalysis(t *testing.T) {
	for q, want := range map[string]bool{
		"Who owes us money?": false, "Bank balance": false, "Sales this month": false, "kitna paisa baki hai?": false,
		"Which month had the best sales, and how did purchases move that month?":        true,
		"Is our cash position healthy compared to what we owe and are owed?":            true,
		"Why did profit change between September and October, and what should I watch?": true,
		"sales kyun gir rahi hai": true,
	} {
		if got := NeedsAnalysis(q); got != want {
			t.Errorf("NeedsAnalysis(%q) = %v, want %v", q, got, want)
		}
	}
}

func TestIsFollowUp(t *testing.T) {
	for q, want := range map[string]bool{
		"Which customers should I chase first this week, and why?": false,
		"Is our cash position healthy?":                            false,
		"what about last month?":                                   true,
		"and for suppliers?":                                       true,
		"why is that so high?":                                     true,
		"adhu yen?":                                                true,
	} {
		if got := IsFollowUp(q); got != want {
			t.Errorf("IsFollowUp(%q) = %v, want %v", q, got, want)
		}
	}
}

func TestDetectLang(t *testing.T) {
	for q, want := range map[string]string{
		"Who owes us money?": "en", "kitna paisa baki hai?": "hi", "is mahine ka kharcha": "hi",
		"evlo panam baaki irukku?": "ta", "indha maasam selavu evlo?": "ta", "Patel Textiles kanakku kaattu": "ta",
		"எவ்வளவு பணம் இருக்கு?": "ta", "बैंक में कितना पैसा है?": "hi",
	} {
		if got := detectLang(q); got != want {
			t.Errorf("detectLang(%q) = %q, want %q", q, got, want)
		}
	}
}

func TestTamilRouting(t *testing.T) {
	for q, want := range map[string]string{
		"இந்த மாதம் செலவு எவ்வளவு?": "expenses", "எவ்வளவு பாக்கி இருக்கு?": "receivables", "வங்கியில் எவ்வளவு பணம் உள்ளது?": "position",
		"இந்த ஆண்டு லாபம் என்ன?": "pnl", "சப்ளையர்களுக்கு எவ்வளவு கொடுக்க வேண்டும்?": "payables",
	} {
		got := ""
		for _, ti := range tamilIntents {
			if ti.re.MatchString(q) {
				got = ti.intent
				break
			}
		}
		if got != want {
			t.Errorf("%q -> %q, want %q", q, got, want)
		}
	}
	if taLabel("October 2026") != "அக்டோபர் 2026" || taLabel("FY 2026-27 to date") != "நிதியாண்டு 2026-27 இதுவரை" {
		t.Error("taLabel")
	}
}

func TestVerifyUnits(t *testing.T) {
	tool := []float64{2506800, 370000}
	if v := verify("மொத்தம் ₹25,06,800, செலவு சுமார் ₹3.7 லட்சம்", tool); v.Checked != 2 || len(v.Unverified) != 0 {
		t.Errorf("tamil lakh: %+v", v)
	}
	if v := verify("about ₹3.9 lakh", tool); len(v.Unverified) != 1 {
		t.Errorf("approximation not in tools should be flagged: %+v", v)
	}
}

func TestHindiRouting(t *testing.T) {
	for q, want := range map[string]string{
		"इस महीने का खर्च कितना है?": "expenses", "कितना बकाया है?": "receivables", "बैंक में कितना पैसा है?": "position",
		"इस साल मुनाफ़ा कितना हुआ?": "pnl", "सप्लायर्स को कितना देना है?": "payables",
	} {
		got := ""
		for _, hi := range hindiIntents {
			if hi.re.MatchString(q) {
				got = hi.intent
				break
			}
		}
		if got != want {
			t.Errorf("%q -> %q, want %q", q, got, want)
		}
	}
	if hiLabel("October 2026") != "अक्टूबर 2026" || hiLabel("FY 2026-27 to date") != "वित्त वर्ष 2026-27 अब तक" {
		t.Error("hiLabel")
	}
}
