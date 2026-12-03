package assistant

import (
	"strings"
	"testing"
)

func TestParseAgentAnswer(t *testing.T) {
	var a Answer
	parseAgentAnswer(&a, `**Profit fell ₹4,21,300 (−31%) in October**
• Electricity rose to ₹62,000 from ₹14,600: the new furnace.
• Industrial Adhesive now costs ₹1,060, up from ₹980.
• Sales to Sharma Traders fell by ₹2,04,000.
• A fourth point that should move to details.
---
October also had two extra salary days.
Next: Expenses last month | Is any supplier charging me more?`)
	if a.Headline != "Profit fell ₹4,21,300 (−31%) in October" {
		t.Errorf("headline %q", a.Headline)
	}
	if len(a.Points) != 3 || !strings.HasPrefix(a.Points[0], "Electricity") {
		t.Errorf("points %q", a.Points)
	}
	if !strings.Contains(a.Details, "fourth point") || !strings.Contains(a.Details, "salary days") {
		t.Errorf("details %q", a.Details)
	}
	if len(a.FollowUps) != 2 || a.FollowUps[1] != "Is any supplier charging me more?" {
		t.Errorf("follow-ups %q", a.FollowUps)
	}
	if !strings.HasPrefix(a.Text, a.Headline+"\n• Electricity") {
		t.Errorf("text %q", a.Text)
	}

	var b Answer // a model that ignored the format: one long paragraph
	parseAgentAnswer(&b, "Your net profit for this year is ₹1,20,00,000, which is healthy compared with last year when it was lower because sales were weaker in the monsoon months and costs rose. Keep an eye on receivables.")
	if len([]rune(b.Headline)) > maxHeadline || !strings.Contains(b.Details, "Keep an eye") && !strings.Contains(strings.Join(b.Points, " "), "Keep an eye") {
		t.Errorf("long reply not split: headline %q points %q details %q", b.Headline, b.Points, b.Details)
	}
}

func TestCardifyRuleText(t *testing.T) {
	a := Answer{Text: "Customers owe you ₹51,45,525; ₹9,62,787 is over 90 days and ₹15,15,144 is 61–90 days. Largest: Gupta Electricals ₹28,55,025, Iyer & Sons ₹11,13,281."}
	cardify(&a)
	if a.Headline != "Customers owe you ₹51,45,525" || len(a.Points) != 2 || !strings.HasPrefix(a.Points[1], "Largest: Gupta") {
		t.Errorf("headline %q points %q", a.Headline, a.Points)
	}
	h := Answer{Text: "ग्राहकों से कुल ₹51,45,525 लेना बाकी है; ₹9,62,787 90 दिन से ज़्यादा पुराना है। सबसे बड़े: Gupta Electricals ₹28,55,025।"}
	cardify(&h)
	if h.Headline != "ग्राहकों से कुल ₹51,45,525 लेना बाकी है" || len(h.Points) != 2 {
		t.Errorf("hindi headline %q points %q", h.Headline, h.Points)
	}
}

func TestInsightIntents(t *testing.T) {
	for q, want := range map[string]string{
		"What needs my attention today?":                       "attention",
		"இன்னிக்கு என்ன கவனிக்கணும்?":                          "attention",
		"Who should I call today?":                             "call_list",
		"இன்னிக்கு யாருக்கு போன் பண்ணனும்?":                    "call_list",
		"आज किसे फ़ोन करूँ?":                                   "call_list",
		"Did I pay anyone twice?":                              "duplicates",
		"யாருக்காவது ரெண்டு தடவை பணம் போச்சா?":                 "duplicates",
		"Is any supplier charging me more?":                    "price_rise",
		"Which customers are paying slower?":                   "slow_payers",
		"Which supplier bills are over 45 days (MSME)?":        "msme",
		"Cash payments above 10,000":                           "cash_10k",
		"What stock isn't moving?":                             "dead_stock",
		"Can I pay salaries and GST this month?":               "afford",
		"இந்த மாசம் சம்பளம், GST கொடுக்க முடியுமா?":            "afford",
		"Why did profit change between September and October?": "",
		"Who owes us money?":                                   "",
	} {
		if got := insightIntent(q); got != want {
			t.Errorf("%q: %q, want %q", q, got, want)
		}
	}
}
