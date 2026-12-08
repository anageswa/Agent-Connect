package assistant

// Every answer is shown as a card: a headline with the key figure, up to three
// short points, optionally a chart and a table, then actions and follow-up
// questions. Longer explanation, if any, goes in Details behind "Explain more".

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"agentlayer/internal/i18n"
)

type Chart struct {
	Kind   string   `json:"kind"` // bar | line
	Labels []string `json:"labels"`
	Series []Series `json:"series"`
}

type Series struct {
	Name   string    `json:"name"`
	Values []float64 `json:"values"`
}

const (
	maxHeadline = 110 // characters; about 12–15 words
	maxPoint    = 170
	maxPoints   = 3
)

var reSentence = regexp.MustCompile(`([^.;।!?]+(?:\.\d[^.;।!?]*)*[.;।!?]?)`)

// cardify fills the card fields of a rule answer from its text when they're
// empty: the first sentence becomes the headline, the rest the points.
func cardify(a *Answer) {
	if a.Headline != "" || a.Text == "" {
		return
	}
	var parts []string
	for _, s := range reSentence.FindAllString(a.Text, -1) {
		if s = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(s), ";")); s != "" && s != "." {
			parts = append(parts, s)
		}
	}
	if len(parts) == 0 {
		return
	}
	a.Headline = strings.TrimRight(parts[0], ".।")
	for _, p := range parts[1:] {
		if len(a.Points) == maxPoints {
			a.Details = strings.TrimSpace(a.Details + " " + p)
			continue
		}
		a.Points = append(a.Points, upperFirst(p))
	}
}

func upperFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return strings.ToUpper(string(r)) + s[n:]
}

// parseAgentAnswer reads the AI's reply, written in the card format the
// system prompt asks for:
//
//	headline line
//	• point
//	• point
//	---
//	details (optional)
//	Next: question | question
//
// Anything that doesn't fit is kept, but a long headline or extra points move
// to Details so the card stays short.
func parseAgentAnswer(a *Answer, text string) {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r", ""))
	body, details, _ := strings.Cut(text, "\n---")
	var next string
	if i := strings.LastIndex(details, "\nNext:"); i >= 0 {
		details, next = details[:i], details[i+len("\nNext:"):]
	} else if i := strings.LastIndex(body, "\nNext:"); i >= 0 {
		body, next = body[:i], body[i+len("\nNext:"):]
	}
	details = strings.TrimSpace(strings.TrimLeft(details, "-"))
	for _, q := range strings.Split(next, "|") {
		if q = strings.TrimSpace(strings.Trim(strings.TrimSpace(q), "\"")); q != "" && len(a.FollowUps) < 3 {
			a.FollowUps = append(a.FollowUps, q)
		}
	}
	var extra []string
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		bullet := strings.HasPrefix(line, "•") || strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ")
		line = strings.TrimSpace(strings.TrimLeft(line, "•-* "))
		line = strings.Trim(line, "*") // stray markdown bold around a whole line
		switch {
		case a.Headline == "" && !bullet:
			a.Headline = line
		case len(a.Points) < maxPoints && utf8.RuneCountInString(line) <= maxPoint:
			a.Points = append(a.Points, line)
		default:
			extra = append(extra, line)
		}
	}
	if a.Headline == "" && len(a.Points) > 0 {
		a.Headline, a.Points = a.Points[0], a.Points[1:]
	}
	if utf8.RuneCountInString(a.Headline) > maxHeadline { // too long for a headline: keep its first sentence
		if s := reSentence.FindString(a.Headline); s != "" && utf8.RuneCountInString(s) < utf8.RuneCountInString(a.Headline) {
			extra = append([]string{strings.TrimSpace(a.Headline[len(s):])}, extra...)
			a.Headline = strings.TrimSpace(s)
		}
	}
	if utf8.RuneCountInString(a.Headline) > maxHeadline { // one long sentence: cut at a comma
		if i := strings.Index(a.Headline, ", "); i > 20 {
			extra = append([]string{upperFirst(strings.TrimSpace(a.Headline[i+2:]))}, extra...)
			a.Headline = a.Headline[:i]
		}
	}
	if len(extra) > 0 {
		details = strings.TrimSpace(strings.Join(extra, "\n") + "\n" + details)
	}
	a.Details = details
	a.Text = joinCard(*a)
	if a.Details != "" {
		a.Text += "\n\n" + a.Details
	}
}

// followUps suggests what to ask next, per kind of answer.
func followUps(kind, l string) []string {
	f := map[string][3][]string{
		"position":    {{"Can I pay salaries and GST this month?", "Who owes us money?"}, {"क्या इस महीने वेतन और GST दे पाएँगे?", "कितना बकाया है?"}, {"இந்த மாசம் சம்பளம், GST கொடுக்க முடியுமா?", "எவ்வளவு பாக்கி இருக்கு?"}},
		"receivables": {{"Who should I call today?", "Which customers are paying slower?"}, {"आज किसे फ़ोन करूँ?", "कौन से ग्राहक देर से भुगतान कर रहे हैं?"}, {"இன்னிக்கு யாருக்கு போன் பண்ணனும்?", "யார் தாமதமாகப் பணம் தருகிறார்கள்?"}},
		"payables":    {{"Which supplier bills are over 45 days (MSME)?", "Did I pay anyone twice?"}, {"कौन से सप्लायर बिल 45 दिन से पुराने हैं (MSME)?", "क्या किसी को दो बार भुगतान हुआ?"}, {"45 நாளுக்கு மேல் உள்ள சப்ளையர் பில்கள் (MSME)?", "யாருக்காவது ரெண்டு தடவை பணம் போச்சா?"}},
		"pnl":         {{"Why did profit change between September and October?", "Expenses last month"}, {"सितंबर और अक्टूबर के बीच मुनाफ़ा क्यों बदला?", "पिछले महीने का खर्च कितना था?"}, {"செப்டம்பர், அக்டோபர் இடையே லாபம் ஏன் மாறியது?", "கடந்த மாதம் செலவு எவ்வளவு?"}},
		"expenses":    {{"Is any supplier charging me more?", "Cash payments above 10,000"}, {"कौन सा सप्लायर ज़्यादा दाम ले रहा है?", "₹10,000 से ऊपर के नकद भुगतान"}, {"எந்த சப்ளையர் விலை ஏற்றினார்?", "₹10,000-க்கு மேல் ரொக்கமாக கொடுத்தவை"}},
		"sales":       {{"Top customers", "Who owes us money?"}, {"टॉप ग्राहक कौन हैं?", "कितना बकाया है?"}, {"முன்னணி வாடிக்கையாளர்கள் யார்?", "எவ்வளவு பாக்கி இருக்கு?"}},
		"call_list":   {{"Which customers are paying slower?", "Who owes us money?"}, {"कौन से ग्राहक देर से भुगतान कर रहे हैं?", "कितना बकाया है?"}, {"யார் தாமதமாகப் பணம் தருகிறார்கள்?", "எவ்வளவு பாக்கி இருக்கு?"}},
		"attention":   {{"Who should I call today?", "Can I pay salaries and GST this month?"}, {"आज किसे फ़ोन करूँ?", "क्या इस महीने वेतन और GST दे पाएँगे?"}, {"இன்னிக்கு யாருக்கு போன் பண்ணனும்?", "இந்த மாசம் சம்பளம், GST கொடுக்க முடியுமா?"}},
		"duplicates":  {{"Is any supplier charging me more?", "Who do we owe?"}, {"कौन सा सप्लायर ज़्यादा दाम ले रहा है?", "हमें किसे कितना देना है?"}, {"எந்த சப்ளையர் விலை ஏற்றினார்?", "நாம யாருக்கு எவ்வளவு கொடுக்கணும்?"}},
		"price_rise":  {{"Did I pay anyone twice?", "Expenses last month"}, {"क्या किसी को दो बार भुगतान हुआ?", "पिछले महीने का खर्च कितना था?"}, {"யாருக்காவது ரெண்டு தடவை பணம் போச்சா?", "கடந்த மாதம் செலவு எவ்வளவு?"}},
		"slow_payers": {{"Who should I call today?", "Who owes us money?"}, {"आज किसे फ़ोन करूँ?", "कितना बकाया है?"}, {"இன்னிக்கு யாருக்கு போன் பண்ணனும்?", "எவ்வளவு பாக்கி இருக்கு?"}},
		"msme":        {{"Who do we owe?", "Can I pay salaries and GST this month?"}, {"हमें किसे कितना देना है?", "क्या इस महीने वेतन और GST दे पाएँगे?"}, {"நாம யாருக்கு எவ்வளவு கொடுக்கணும்?", "இந்த மாசம் சம்பளம், GST கொடுக்க முடியுமா?"}},
		"cash_10k":    {{"Expenses last month", "What needs my attention today?"}, {"पिछले महीने का खर्च कितना था?", "आज किन बातों पर ध्यान देना है?"}, {"கடந்த மாதம் செலவு எவ்வளவு?", "இன்னிக்கு என்ன கவனிக்கணும்?"}},
		"dead_stock":  {{"Top customers", "What needs my attention today?"}, {"टॉप ग्राहक कौन हैं?", "आज किन बातों पर ध्यान देना है?"}, {"முன்னணி வாடிக்கையாளர்கள் யார்?", "இன்னிக்கு என்ன கவனிக்கணும்?"}},
		"afford":      {{"Who should I call today?", "Which supplier bills are over 45 days (MSME)?"}, {"आज किसे फ़ोन करूँ?", "कौन से सप्लायर बिल 45 दिन से पुराने हैं (MSME)?"}, {"இன்னிக்கு யாருக்கு போன் பண்ணனும்?", "45 நாளுக்கு மேல் உள்ள சப்ளையர் பில்கள் (MSME)?"}},
		"party_due":   {{"Who should I call today?", "Which customers are paying slower?"}, {"आज किसे फ़ोन करूँ?", "कौन से ग्राहक देर से भुगतान कर रहे हैं?"}, {"இன்னிக்கு யாருக்கு போன் பண்ணனும்?", "யார் தாமதமாகப் பணம் தருகிறார்கள்?"}},
	}
	x, ok := f[kind]
	if !ok {
		return nil
	}
	switch l {
	case "hi":
		return x[1]
	case "ta":
		return x[2]
	}
	if i := i18n.Index(l); i >= 3 {
		out := make([]string, len(x[0]))
		for j, q := range x[0] {
			out[j] = i18n.Pick(l, StarterQuestion(q)...)
		}
		return out
	}
	return x[0]
}

// starters holds the suggested questions in Malayalam and Arabic, keyed by
// English. The same wording is on the Ask page, and the rules tier recognises it.
var starters = map[string][2]string{ // ml, ar
	"What needs my attention today?":                       {"ഇന്ന് എന്തൊക്കെ ശ്രദ്ധിക്കണം?", "ما الذي يحتاج انتباهي اليوم؟"},
	"Who should I call today?":                             {"ഇന്ന് ആരെയൊക്കെ വിളിക്കണം?", "بمن يجب أن أتصل اليوم؟"},
	"Who owes us money?":                                   {"ആരൊക്കെ നമുക്ക് പണം തരാനുണ്ട്?", "من يدين لنا بالمال؟"},
	"Which customers are paying slower?":                   {"ഏതൊക്കെ ഉപഭോക്താക്കളാണ് വൈകി പണം തരുന്നത്?", "أي العملاء يتأخرون في الدفع؟"},
	"Did I pay anyone twice?":                              {"ആർക്കെങ്കിലും രണ്ടു തവണ പണം കൊടുത്തോ?", "هل دفعت لأحد مرتين؟"},
	"Is any supplier charging me more?":                    {"ഏതെങ്കിലും സപ്ലയർ വില കൂട്ടിയോ?", "هل رفع أي مورد أسعاره علي؟"},
	"Can I pay salaries and GST this month?":               {"ഈ മാസം ശമ്പളവും GST-യും കൊടുക്കാൻ കഴിയുമോ?", "هل أستطيع دفع الرواتب وGST هذا الشهر؟"},
	"Bank balance":                                         {"ബാങ്കിൽ എത്ര പണമുണ്ട്?", "كم الرصيد في البنك؟"},
	"Why did profit change between September and October?": {"സെപ്റ്റംബറിനും ഒക്ടോബറിനും ഇടയിൽ ലാഭം എന്തുകൊണ്ട് മാറി?", "لماذا تغيّر الربح بين سبتمبر وأكتوبر؟"},
	"Profit this year":                                     {"ഈ വർഷത്തെ ലാഭം എത്ര?", "كم الربح هذا العام؟"},
	"What stock isn't moving?":                             {"ഏതൊക്കെ സ്റ്റോക്ക് വിറ്റുപോകുന്നില്ല?", "ما المخزون الذي لا يُباع؟"},
	"Which supplier bills are over 45 days (MSME)?":        {"45 ദിവസത്തിലധികം പഴക്കമുള്ള സപ്ലയർ ബില്ലുകൾ ഏതൊക്കെ (MSME)?", "ما فواتير الموردين التي تجاوزت 45 يومًا (MSME)؟"},
	"Cash payments above 10,000":                           {"₹10,000-ൽ കൂടുതലുള്ള പണമായുള്ള പേയ്മെന്റുകൾ", "المدفوعات النقدية فوق 10,000 روبية"},
	"Top customers":                                        {"പ്രധാന ഉപഭോക്താക്കൾ ആരൊക്കെ?", "من هم أكبر العملاء؟"},
	"Who do we owe?":                                       {"നമ്മൾ ആർക്കൊക്കെ കൊടുക്കാനുണ്ട്?", "لمن ندين بالمال؟"},
	"Expenses last month":                                  {"കഴിഞ്ഞ മാസത്തെ ചെലവ് എത്ര?", "كم كانت المصاريف الشهر الماضي؟"},
}

// StarterQuestion returns q in i18n.Langs order, with Malayalam and Arabic
// filled in when q is a known suggested question (Hindi and Tamil are left to callers).
func StarterQuestion(q string) []string {
	t, ok := starters[q]
	if !ok {
		return []string{q}
	}
	return []string{q, q, q, t[0], t[1]}
}
