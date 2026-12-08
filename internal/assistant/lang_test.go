package assistant

import "testing"

// Malayalam and Arabic questions are detected, and the suggested questions
// reach the free tiers (insight finders or rules) rather than the AI.
func TestMalayalamArabic(t *testing.T) {
	for q, want := range map[string]string{"ആരൊക്കെ നമുക്ക് പണം തരാനുണ്ട്?": "ml", "من يدين لنا بالمال؟": "ar", "Who owes us money?": "en", "எவ்வளவு பாக்கி இருக்கு?": "ta"} {
		if got := detectLang(q); got != want {
			t.Errorf("detectLang(%q) = %s, want %s", q, got, want)
		}
	}
	for en, v := range starters {
		for i, q := range v {
			if insightIntent(q) != "" {
				continue
			}
			found := false
			for _, n := range nativeIntents(q) {
				if n.re.MatchString(q) {
					found = true
					break
				}
			}
			if !found && !NeedsAnalysis(q) {
				t.Errorf("%s (%q, %s) reaches neither the free tiers nor analysis", en, q, []string{"ml", "ar"}[i])
			}
		}
	}
	if got := followUps("pnl", "ar"); len(got) != 2 || got[1] != "كم كانت المصاريف الشهر الماضي؟" {
		t.Errorf("Arabic follow-ups: %q", got)
	}
}
