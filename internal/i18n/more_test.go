package i18n

import (
	"strings"
	"testing"
)

// Malayalam and Arabic must use keys that exist and keep English's placeholders in order.
func TestMorePlaceholders(t *testing.T) {
	for k, v := range more {
		en, ok := cat[k]
		if !ok {
			t.Errorf("%s: not in the English catalog", k)
			continue
		}
		want := strings.Join(reVerb.FindAllString(en[0], -1), " ")
		for i, s := range v {
			if s == "" {
				t.Errorf("%s: language %s is empty", k, Langs[i+3])
			}
			if got := strings.Join(reVerb.FindAllString(s, -1), " "); got != want {
				t.Errorf("%s: %s has placeholders %q, English has %q", k, Langs[i+3], got, want)
			}
		}
	}
}

// Every non-WhatsApp key is translated (the WhatsApp menu falls back to English for now).
func TestMoreCoverage(t *testing.T) {
	for k := range cat {
		if _, ok := more[k]; !ok && !strings.HasPrefix(k, "wa.") && !strings.HasPrefix(k, "st.") {
			t.Errorf("%s: no Malayalam/Arabic", k)
		}
	}
}

func TestPickAndNorm(t *testing.T) {
	if Pick("ar", "a", "b", "c", "d", "e") != "e" || Pick("ml", "a", "b", "c") != "a" || Pick("xx", "a") != "a" {
		t.Fatal("Pick")
	}
	if Norm("ml") != "ml" || Norm("ar") != "ar" || Norm("fr") != "en" || !RTL("ar") || RTL("ml") {
		t.Fatal("Norm/RTL")
	}
	if T("ar", "chk.dso.val", 12.0) != "12 يومًا" || T("ml", "chk.runway") == T("en", "chk.runway") {
		t.Fatal("T")
	}
}
