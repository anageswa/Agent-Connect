package books

import "testing"

func TestLocalize(t *testing.T) {
	for in, want := range map[string]string{
		"You have ₹12,34,567 in bank; GST of about ₹4,500 is due.": "You have AED 1,234,567 in bank; VAT of about AED 4,500 is due.",
		"Overcharged: ₹2,360 with GST (GSTIN 33AA…)":               "Overcharged: AED 2,360 with VAT (TRN 33AA…)",
		"-₹590 and ₹1.2 lakh and ₹3 crore":                         "-AED 590 and AED 120,000 and AED 30,000,000",
		"Amount (₹)":                                               "Amount (AED)",
		"₹49,383.50 total, GSTR-3B filed":                          "AED 49,383.50 total, VAT return filed",
		"المدفوعات النقدية فوق 10,000 روبية":                       "المدفوعات النقدية فوق 10,000 درهم",
		"₹999": "AED 999",
	} {
		if got := RegionAE.Localize(in); got != want {
			t.Errorf("Localize(%q) = %q, want %q", in, got, want)
		}
	}
	if s := "₹12,34,567 GST"; RegionIN.Localize(s) != s {
		t.Error("India must be unchanged")
	}
	if RegionAE.Money(1234567) != "AED 1,234,567" || RegionAE.Money(-50) != "-AED 50" {
		t.Error(RegionAE.Money(1234567), RegionAE.Money(-50))
	}
	if RegionCode("United Arab Emirates") != "AE" || RegionCode("India") != "IN" || RegionCode("") != "IN" {
		t.Error("RegionCode")
	}
}
