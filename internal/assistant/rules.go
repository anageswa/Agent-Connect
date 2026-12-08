package assistant

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"agentlayer/internal/books"
	"agentlayer/internal/i18n"
)

// intent is what both the rule router and the Haiku classifier produce.
type intent struct {
	Intent   string  `json:"intent"`
	From     *string `json:"from"`
	To       *string `json:"to"`
	Party    *string `json:"party"`
	Language string  `json:"language"` // en | hi (Hindi/Hinglish) | ta (Tamil/Tanglish) | ml (Malayalam) | ar (Arabic)
}

var Intents = []string{"position", "receivables", "payables", "sales", "purchases", "top_customers", "top_suppliers",
	"expenses", "pnl", "daybook", "ledger", "search", "reminders", "draft", "other"}

var (
	reDraft      = regexp.MustCompile(`(?i)^\s*(please\s+)?(paid|pay|record|book|enter|post|received|receive|got|collected|diya|diye|mila|mile|aaya|aaye|bheja|koduthen|kuduthen|koduthom|kuduthom|kattinen|kattinom|anuppinen|anuppinom|vanginen|vaanginen|vanginom|vaanginom|vandhuchu|vanthuchu|kidaichuchu)\b.*\d`)
	reReminder   = regexp.MustCompile(`(?i)\b(remind|reminder|follow[\s-]?up|whatsapp|chase|yaad dila|ninaivootal|nyabagam|gnabagam|nyabaga)`)
	reRecv       = regexp.MustCompile(`(?i)\b(receivables?|outstanding|owes?|owe us|who owes|debtors|dues|overdue|ageing|aging|baki|baaki|lena hai|udhaar|udhar|kaun dega|collect|collections?|varanum|varavendiyadhu|vaanganum|namakku kodukkanum|namakku tharanum|nilluvai|kadan baaki|yaar kodukkanum|yaaru kodukkanum)\b`)
	rePay        = regexp.MustCompile(`(?i)\b(payables?|we owe|creditors|to pay|dena hai|kisko dena|suppliers? (dues|outstanding)|yaarukku kodukkanum|naama kodukkanum|naan kodukkanum|supplier(s)?-?ku)\b`)
	rePosition   = regexp.MustCompile(`(?i)\b(bank|cash|balance|kitna paisa|paisa kitna|liquidity|funds?|panam|kaasu|kaiyil|bank-?la)\b`)
	rePnL        = regexp.MustCompile(`(?i)(\bprofit\b|\bp\s*&\s*l\b|\bpnl\b|\bloss\b|\bmunafa\b|\bmargin\b|\bkamai\b|\bnet income\b|\blaabam\b|\blabam\b|\bnashtam\b|\blaapam\b)`)
	reExpense    = regexp.MustCompile(`(?i)\b(expenses?|kharcha|kharche|spend|spent|costs?|selavu|selavugal|selavu?kal)\b`)
	reTopCust    = regexp.MustCompile(`(?i)\b(top|best|biggest|largest|major)\b.*\b(customers?|clients?|buyers?|parties)\b`)
	reTopSupp    = regexp.MustCompile(`(?i)\b(top|biggest|largest|major)\b.*\b(suppliers?|vendors?)\b`)
	reSales      = regexp.MustCompile(`(?i)\b(sales?|revenue|turnover|bikri|sold|billing|virpanai|vikkal|vithathu|vithadhu|vithom)\b`)
	rePurchase   = regexp.MustCompile(`(?i)\b(purchases?|bought|kharid|vaangiyadhu|vangiyadhu|vaangunadhu|kolmudhal)\b`)
	reDaybook    = regexp.MustCompile(`(?i)\b(day\s?book|entries|transactions|vouchers|pathivugal|pathivu)\b`)
	reStatement  = regexp.MustCompile(`(?i)\b(statement|ledger|account of|khata|hisaab|hisab|kanakku)\b`)
	reSearch     = regexp.MustCompile(`(?i)\b(show|find|search|list)\b.*\b(for|about|related to|matching)\s+(.+)$`)
	hinglishWord = regexp.MustCompile(`(?i)\b(kitna|kitne|kya|hai|hain|paisa|mahine|kharcha|munafa|bikri|kaun|kisko|dena|lena|batao|dikhao|aaj|kal|hisaab|abhi|mein|ka|ki|ko)\b`)
	tanglishWord = regexp.MustCompile(`(?i)\b(evlo|evvalavu|evalavu|enna|irukku|iruku|irukka|panam|kaasu|selavu|laabam|labam|nashtam|virpanai|vikkal|maasam|masam|varusham|inniki|innaikku|indru|nethu|naethu|yaaru|yaar|yaarukku|kanakku|sollu|sollunga|kaattu|kaatunga|kodukkanum|kudukkanum|vaanganum|varanum|namakku|naama|enakku|ungal|mothama|eppadi|yen|indha|intha|pona|koduthen|vandhuchu|vanginen|nyabagam|ninaivootal)\b`)
	tamilScript  = regexp.MustCompile(`[\x{0B80}-\x{0BFF}]`)
	malayalam    = regexp.MustCompile(`[\x{0D00}-\x{0D7F}]`)
	arabicScript = regexp.MustCompile(`[\x{0600}-\x{06FF}\x{0750}-\x{077F}]`)
	devanagari   = regexp.MustCompile(`[\x{0900}-\x{097F}]`)
)

// detectLang picks the reply language from the question: Malayalam script ->
// "ml", Arabic script -> "ar", Tamil script or Tanglish words -> "ta",
// Hindi/Hinglish words -> "hi", otherwise "en".
// Words shared by both (e.g. "baaki") are deliberately in neither list.
// DetectLang is the exported form, used by channels such as WhatsApp.
func DetectLang(q string) string { return detectLang(q) }

func detectLang(q string) string {
	if malayalam.MatchString(q) {
		return "ml"
	}
	if arabicScript.MatchString(q) {
		return "ar"
	}
	if tamilScript.MatchString(q) {
		return "ta"
	}
	if devanagari.MatchString(q) {
		return "hi"
	}
	ta, hi := len(tanglishWord.FindAllString(q, -1)), len(hinglishWord.FindAllString(q, -1))
	switch {
	case ta > 0 && ta >= hi:
		return "ta"
	case hi > 0:
		return "hi"
	}
	return "en"
}

// reAnalysis marks questions that need reasoning across reports. When Claude
// is available these skip the rule tier, which would otherwise answer a
// narrower question than the one asked.
var reAnalysis = regexp.MustCompile(`(?i)\b(why|which|compare|compared|comparison|versus|vs|best|worst|highest|lowest|trend|trends|healthy|health|should|advice|advise|suggest|recommend|explain|analy[sz]e|analysis|insight|risk|risks|watch|improve|forecast|predict|kyun|kaise|kaisa|behtar|yen|eppadi|kavanikkanum|paarthukkanum|nalla irukka|edhu best)\b`)

// NeedsAnalysis is true for open-ended questions, or ones that touch several reports.
func NeedsAnalysis(q string) bool {
	if reAnalysis.MatchString(q) || reTamilAnalysis.MatchString(q) || reHindiAnalysis.MatchString(q) || reMalayalamAnalysis.MatchString(q) || reArabicAnalysis.MatchString(q) {
		return true
	}
	n := 0
	for _, re := range []*regexp.Regexp{reRecv, rePay, rePosition, rePnL, reExpense, reSales, rePurchase} {
		if re.MatchString(q) {
			n++
		}
	}
	return n >= 3
}

func (a *Assistant) rules(ctx context.Context, r Request, q string) (Answer, bool, error) {
	in := intent{Language: detectLang(q)}
	if i18n.Supported(r.Lang) {
		in.Language = r.Lang
	}
	if native := nativeIntents(q); native != nil {
		for _, t := range native {
			if t.re.MatchString(q) {
				in.Intent = t.intent
				break
			}
		}
		// "Sharma Traders का खाता" / "Sharma Traders கணக்கு": a ledger name plus a statement word, or a name alone.
		if in.Intent == "" || reStatementNative.MatchString(q) {
			var ledgers []books.Ledger
			if err := a.DB(ctx, func(tx pgx.Tx) error {
				var err error
				ledgers, err = books.Ledgers(ctx, tx, r.CompanyGUID)
				return err
			}); err != nil {
				return Answer{}, false, err
			}
			if l, ok := books.MatchLedger(ledgers, q); ok {
				in.Intent, in.Party = "ledger", &l.Name
			} else if l, ok := books.MatchLedgerSpoken(ledgers, q); ok { // "சர்மா டிரேடர்ஸ்" as speech-to-text writes it
				in.Intent, in.Party = "ledger", &l.Name
			}
		}
		if in.Intent == "receivables" || in.Intent == "payables" { // "Sharma Traders எவ்வளவு பாக்கி?"
			if l, ok := a.partyIn(ctx, r, q, in.Intent == "payables"); ok {
				in.Intent, in.Party = "party_due", &l
			}
		}
		if in.Intent == "" {
			return Answer{}, false, nil // let the classifier read it
		}
		return a.runIntent(ctx, r, in)
	}
	switch {
	case reDraft.MatchString(q):
		in.Intent = "draft"
	case reReminder.MatchString(q):
		in.Intent = "reminders"
	case rePay.MatchString(q):
		in.Intent = "payables"
	case reRecv.MatchString(q) && !reStatement.MatchString(q):
		in.Intent = "receivables"
	case rePnL.MatchString(q):
		in.Intent = "pnl"
	case reTopSupp.MatchString(q):
		in.Intent = "top_suppliers"
	case reTopCust.MatchString(q):
		in.Intent = "top_customers"
	case reExpense.MatchString(q):
		in.Intent = "expenses"
	case rePurchase.MatchString(q):
		in.Intent = "purchases"
	case reSales.MatchString(q):
		in.Intent = "sales"
	case rePosition.MatchString(q):
		in.Intent = "position"
	case reSearch.MatchString(q):
		m := reSearch.FindStringSubmatch(q)
		t := strings.Trim(m[3], " ?.")
		in.Intent, in.Party = "search", &t
	case reDaybook.MatchString(q):
		in.Intent = "daybook"
	}
	// A ledger name in the question (with "statement", or alone) -> statement.
	if in.Intent == "" || in.Intent == "receivables" || in.Intent == "payables" {
		var ledgers []books.Ledger
		if err := a.DB(ctx, func(tx pgx.Tx) error {
			var err error
			ledgers, err = books.Ledgers(ctx, tx, r.CompanyGUID)
			return err
		}); err != nil {
			return Answer{}, false, err
		}
		if l, ok := books.MatchLedger(ledgers, q); ok && (in.Intent == "" || reStatement.MatchString(q)) {
			in.Intent, in.Party = "ledger", &l.Name
		} else if ok && (l.Group == "Sundry Debtors" || l.Group == "Sundry Creditors") { // "How much does Sharma Traders owe?"
			in.Intent, in.Party = "party_due", &l.Name
		}
	}
	if in.Intent == "" {
		return Answer{}, false, nil
	}
	return a.runIntent(ctx, r, in)
}

func parseDate(s *string) (time.Time, bool) {
	if s == nil || *s == "" {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", *s)
	return t, err == nil
}

func (a *Assistant) period(r Request, in intent) books.Period {
	f, okF := parseDate(in.From)
	t, okT := parseDate(in.To)
	if okF && okT && !t.Before(f) {
		return books.Period{From: f, To: t, Label: f.Format("2 Jan") + " – " + t.Format("2 Jan 2006")}
	}
	p, _ := books.ParsePeriod(r.Question, r.Today)
	return p
}

// runIntent executes a known intent with SQL and renders a templated answer.
func (a *Assistant) runIntent(ctx context.Context, r Request, in intent) (Answer, bool, error) {
	p := a.period(r, in)
	l := in.Language
	var ans Answer
	err := a.DB(ctx, func(tx pgx.Tx) error {
		switch in.Intent {
		case "position":
			pos, err := books.CashPosition(ctx, tx, r.CompanyGUID, r.Today)
			if err != nil {
				return err
			}
			var parts []string
			for _, b := range pos.Accounts {
				parts = append(parts, b.Name+" "+books.INR(b.Balance))
			}
			ans.Text = say(l,
				fmt.Sprintf("You have %s in bank and cash (%s). Customers owe you %s and you owe suppliers %s.",
					books.INR(pos.BankAndCash), strings.Join(parts, ", "), books.INR(pos.Receivables), books.INR(pos.Payables)),
				fmt.Sprintf("बैंक और कैश में कुल %s है (%s)। ग्राहकों से %s लेना है और सप्लायर्स को %s देना है।",
					books.INR(pos.BankAndCash), strings.Join(parts, ", "), books.INR(pos.Receivables), books.INR(pos.Payables)),
				fmt.Sprintf("வங்கி மற்றும் ரொக்கத்தில் மொத்தம் %s உள்ளது (%s). வாடிக்கையாளர்கள் உங்களுக்கு %s தர வேண்டும்; நீங்கள் சப்ளையர்களுக்கு %s செலுத்த வேண்டும்.",
					books.INR(pos.BankAndCash), strings.Join(parts, ", "), books.INR(pos.Receivables), books.INR(pos.Payables)),
				fmt.Sprintf("ബാങ്കിലും കൈയിലുമായി ആകെ %s ഉണ്ട് (%s). ഉപഭോക്താക്കൾ നിങ്ങൾക്ക് %s തരാനുണ്ട്; നിങ്ങൾ സപ്ലയർമാർക്ക് %s കൊടുക്കാനുണ്ട്.",
					books.INR(pos.BankAndCash), strings.Join(parts, ", "), books.INR(pos.Receivables), books.INR(pos.Payables)),
				fmt.Sprintf("لديك %s في البنك والصندوق (%s). يدين لك العملاء بـ %s وتدين للموردين بـ %s.",
					books.INR(pos.BankAndCash), strings.Join(parts, ", "), books.INR(pos.Receivables), books.INR(pos.Payables)))
			t := &Table{Columns: []string{"Account", "Balance"}, Numeric: []bool{false, true}}
			for _, b := range pos.Accounts {
				t.Rows = append(t.Rows, []string{b.Name, books.INR(b.Balance)})
			}
			ans.Table, ans.Sources = t, []books.Source{pos.Source}
		case "party_due":
			return a.partyDue(ctx, tx, r, *in.Party, l, &ans)
		case "receivables", "payables":
			pay := in.Intent == "payables"
			ag, err := books.AgeingReport(ctx, tx, r.CompanyGUID, r.Today, pay)
			if err != nil {
				return err
			}
			top := ag.Parties
			if len(top) > 3 {
				top = top[:3]
			}
			var names []string
			for _, x := range top {
				names = append(names, fmt.Sprintf("%s %s", x.Party, books.INR(x.Outstanding)))
			}
			if pay {
				old, oldH, oldT, oldM, oldA := "nothing is over 90 days old", "90 दिन से पुराना कुछ बकाया नहीं", "90 நாட்களுக்கு மேல் பழைய நிலுவை எதுவும் இல்லை", "90 ദിവസത്തിലധികം പഴയതൊന്നുമില്ല", "لا شيء أقدم من 90 يومًا"
				if ag.Buckets[3] > 0 {
					old, oldH, oldT, oldM, oldA = books.INR(ag.Buckets[3])+" is over 90 days old", books.INR(ag.Buckets[3])+" 90 दिन से ज़्यादा पुराना है", books.INR(ag.Buckets[3])+" 90 நாட்களுக்கு மேல் பழையது", books.INR(ag.Buckets[3])+" 90 ദിവസത്തിലധികം പഴയതാണ്", books.INR(ag.Buckets[3])+" أقدم من 90 يومًا"
				}
				ans.Text = say(l,
					fmt.Sprintf("You owe suppliers %s in total; %s. Largest: %s.", books.INR(ag.Total), old, strings.Join(names, ", ")),
					fmt.Sprintf("सप्लायर्स को कुल %s देना है; %s। सबसे बड़े: %s।", books.INR(ag.Total), oldH, strings.Join(names, ", ")),
					fmt.Sprintf("சப்ளையர்களுக்கு மொத்தம் %s செலுத்த வேண்டும்; %s. அதிக நிலுவை: %s.", books.INR(ag.Total), oldT, strings.Join(names, ", ")),
					fmt.Sprintf("സപ്ലയർമാർക്ക് ആകെ %s കൊടുക്കാനുണ്ട്; %s. ഏറ്റവും കൂടുതൽ: %s.", books.INR(ag.Total), oldM, strings.Join(names, ", ")),
					fmt.Sprintf("تدين للموردين بإجمالي %s؛ %s. الأكبر: %s.", books.INR(ag.Total), oldA, strings.Join(names, ", ")))
			} else {
				old, oldH, oldT, oldM, oldA := "nothing is over 90 days", "90 दिन से पुराना कुछ बकाया नहीं", "90 நாட்களுக்கு மேல் பழைய நிலுவை எதுவும் இல்லை", "90 ദിവസത്തിലധികം പഴയതൊന്നുമില്ല", "لا شيء أقدم من 90 يومًا"
				if ag.Buckets[3] > 0 {
					old, oldH, oldT, oldM, oldA = books.INR(ag.Buckets[3])+" is over 90 days", books.INR(ag.Buckets[3])+" 90 दिन से ज़्यादा पुराना है", books.INR(ag.Buckets[3])+" 90 நாட்களுக்கு மேல் பழையது", books.INR(ag.Buckets[3])+" 90 ദിവസത്തിലധികം പഴയതാണ്", books.INR(ag.Buckets[3])+" أقدم من 90 يومًا"
				}
				ans.Text = say(l,
					fmt.Sprintf("Customers owe you %s; %s and %s is 61–90 days. Largest: %s.", books.INR(ag.Total), old, books.INR(ag.Buckets[2]), strings.Join(names, ", ")),
					fmt.Sprintf("ग्राहकों से कुल %s लेना बाकी है; %s, और %s 61–90 दिन पुराना है। सबसे बड़े: %s।", books.INR(ag.Total), oldH, books.INR(ag.Buckets[2]), strings.Join(names, ", ")),
					fmt.Sprintf("வாடிக்கையாளர்களிடமிருந்து மொத்தம் %s வர வேண்டும்; %s, %s 61–90 நாட்கள் பழையது. அதிக நிலுவை: %s.", books.INR(ag.Total), oldT, books.INR(ag.Buckets[2]), strings.Join(names, ", ")),
					fmt.Sprintf("ഉപഭോക്താക്കൾ ആകെ %s തരാനുണ്ട്; %s, %s 61–90 ദിവസം പഴയതാണ്. ഏറ്റവും കൂടുതൽ: %s.", books.INR(ag.Total), oldM, books.INR(ag.Buckets[2]), strings.Join(names, ", ")),
					fmt.Sprintf("يدين لك العملاء بـ %s؛ %s، و%s عمرها 61–90 يومًا. الأكبر: %s.", books.INR(ag.Total), oldA, books.INR(ag.Buckets[2]), strings.Join(names, ", ")))
				ans.Actions = []Action{{Label: "Send payment reminders", Kind: "navigate", Value: "reminders"}}
			}
			t := &Table{Columns: []string{"Party", "Outstanding", "0–30", "31–60", "61–90", "90+"}, Numeric: []bool{false, true, true, true, true, true}}
			for i, x := range ag.Parties {
				if i == 10 {
					break
				}
				t.Rows = append(t.Rows, []string{x.Party, books.INR(x.Outstanding), books.INR(x.Current), books.INR(x.D31), books.INR(x.D61), books.INR(x.D90)})
			}
			ans.Table, ans.Sources = t, []books.Source{ag.Source}
		case "sales", "top_customers", "purchases", "top_suppliers":
			supp := in.Intent == "purchases" || in.Intent == "top_suppliers"
			pnl, err := books.ProfitAndLoss(ctx, tx, r.CompanyGUID, p)
			if err != nil {
				return err
			}
			tops, src, err := books.TopParties(ctx, tx, r.CompanyGUID, p, supp, 10)
			if err != nil {
				return err
			}
			total, what, whatH, whatT, whatM, whatA := pnl.Sales, "Sales", "बिक्री", "விற்பனை", "വിൽപ്പന", "المبيعات"
			if supp {
				total, what, whatH, whatT, whatM, whatA = pnl.Purchases, "Purchases", "खरीद", "கொள்முதல்", "വാങ്ങൽ", "المشتريات"
			}
			lead, leadH, leadT, leadM, leadA := "", "", "", "", ""
			if len(tops) > 0 {
				lead = fmt.Sprintf(" Largest: %s (%s).", tops[0].Name, books.INR(tops[0].Amount))
				leadH = fmt.Sprintf(" सबसे ज़्यादा: %s (%s)।", tops[0].Name, books.INR(tops[0].Amount))
				leadT = fmt.Sprintf(" அதிகம்: %s (%s).", tops[0].Name, books.INR(tops[0].Amount))
				leadM = fmt.Sprintf(" ഏറ്റവും കൂടുതൽ: %s (%s).", tops[0].Name, books.INR(tops[0].Amount))
				leadA = fmt.Sprintf(" الأكبر: %s (%s).", tops[0].Name, books.INR(tops[0].Amount))
			}
			ans.Text = say(l, fmt.Sprintf("%s for %s: %s.%s", what, p.Label, books.INR(total), lead),
				fmt.Sprintf("%s (%s): %s।%s", whatH, hiLabel(p.Label), books.INR(total), leadH),
				fmt.Sprintf("%s (%s): %s.%s", whatT, taLabel(p.Label), books.INR(total), leadT),
				fmt.Sprintf("%s (%s): %s.%s", whatM, mlLabel(p.Label), books.INR(total), leadM),
				fmt.Sprintf("%s (%s): %s.%s", whatA, arLabel(p.Label), books.INR(total), leadA))
			if in.Intent == "top_customers" || in.Intent == "top_suppliers" {
				var ranked []string
				for i, x := range tops {
					if i == 3 {
						break
					}
					ranked = append(ranked, fmt.Sprintf("%d. %s %s", i+1, x.Name, books.INR(x.Amount)))
				}
				who := "customers by sales"
				if supp {
					who = "suppliers by purchases"
				}
				whoH, whoT, whoM, whoA := "ग्राहक (बिक्री के हिसाब से)", "வாடிக்கையாளர்கள் (விற்பனை அடிப்படையில்)", "ഉപഭോക്താക്കൾ (വിൽപ്പന അനുസരിച്ച്)", "العملاء (حسب المبيعات)"
				if supp {
					whoH, whoT, whoM, whoA = "सप्लायर (खरीद के हिसाब से)", "சப்ளையர்கள் (கொள்முதல் அடிப்படையில்)", "സപ്ലയർമാർ (വാങ്ങൽ അനുസരിച്ച്)", "الموردون (حسب المشتريات)"
				}
				ans.Text = say(l, fmt.Sprintf("Top %s for %s: %s (total %s).", who, p.Label, strings.Join(ranked, ", "), books.INR(total)),
					fmt.Sprintf("टॉप %s (%s): %s (कुल %s)।", whoH, hiLabel(p.Label), strings.Join(ranked, ", "), books.INR(total)),
					fmt.Sprintf("முன்னணி %s (%s): %s (மொத்தம் %s).", whoT, taLabel(p.Label), strings.Join(ranked, ", "), books.INR(total)),
					fmt.Sprintf("പ്രധാന %s (%s): %s (ആകെ %s).", whoM, mlLabel(p.Label), strings.Join(ranked, ", "), books.INR(total)),
					fmt.Sprintf("أكبر %s (%s): %s (الإجمالي %s).", whoA, arLabel(p.Label), strings.Join(ranked, ", "), books.INR(total)))
			}
			col := "Customer"
			if supp {
				col = "Supplier"
			}
			t := &Table{Columns: []string{col, "Amount", "Vouchers"}, Numeric: []bool{false, true, true}}
			for _, x := range tops {
				t.Rows = append(t.Rows, []string{x.Name, books.INR(x.Amount), fmt.Sprint(x.Count)})
			}
			ans.Table, ans.Sources = t, []books.Source{pnl.Source, src}
		case "expenses":
			ex, src, err := books.Expenses(ctx, tx, r.CompanyGUID, p, 10)
			if err != nil {
				return err
			}
			var total float64
			t := &Table{Columns: []string{"Expense head", "Amount", "Vouchers"}, Numeric: []bool{false, true, true}}
			for _, x := range ex {
				total += x.Amount
				t.Rows = append(t.Rows, []string{x.Name, books.INR(x.Amount), fmt.Sprint(x.Count)})
			}
			lead, leadH, leadT, leadM, leadA := "", "", "", "", ""
			if len(ex) > 0 {
				lead = fmt.Sprintf(" Biggest: %s %s.", ex[0].Name, books.INR(ex[0].Amount))
				leadH = fmt.Sprintf(" सबसे बड़ा: %s %s।", ex[0].Name, books.INR(ex[0].Amount))
				leadT = fmt.Sprintf(" அதிகபட்சம்: %s %s.", ex[0].Name, books.INR(ex[0].Amount))
				leadM = fmt.Sprintf(" ഏറ്റവും വലുത്: %s %s.", ex[0].Name, books.INR(ex[0].Amount))
				leadA = fmt.Sprintf(" الأكبر: %s %s.", ex[0].Name, books.INR(ex[0].Amount))
			}
			ans.Text = say(l, fmt.Sprintf("Expenses for %s: %s.%s", p.Label, books.INR(total), lead),
				fmt.Sprintf("खर्च (%s): %s।%s", hiLabel(p.Label), books.INR(total), leadH),
				fmt.Sprintf("செலவுகள் (%s): %s.%s", taLabel(p.Label), books.INR(total), leadT),
				fmt.Sprintf("ചെലവുകൾ (%s): %s.%s", mlLabel(p.Label), books.INR(total), leadM),
				fmt.Sprintf("المصاريف (%s): %s.%s", arLabel(p.Label), books.INR(total), leadA))
			ans.Table, ans.Sources = t, []books.Source{src}
		case "pnl":
			pnl, err := books.ProfitAndLoss(ctx, tx, r.CompanyGUID, p)
			if err != nil {
				return err
			}
			ans.Text = say(l,
				fmt.Sprintf("For %s: sales %s, gross profit %s, net profit %s (%.1f%% margin). %s", p.Label, books.INR(pnl.Sales), books.INR(pnl.GrossProfit), books.INR(pnl.NetProfit), pnl.NetMarginPct, pnl.Note),
				fmt.Sprintf("%s: बिक्री %s, सकल लाभ %s, शुद्ध मुनाफ़ा %s (%.1f%% मार्जिन)। स्टॉक समायोजन और मूल्यह्रास इसमें शामिल नहीं हैं।", hiLabel(p.Label), books.INR(pnl.Sales), books.INR(pnl.GrossProfit), books.INR(pnl.NetProfit), pnl.NetMarginPct),
				fmt.Sprintf("%s: விற்பனை %s, மொத்த லாபம் %s, நிகர லாபம் %s (%.1f%% லாப விகிதம்). இருப்பு சரிசெய்தல் மற்றும் தேய்மானம் இதில் சேர்க்கப்படவில்லை.", taLabel(p.Label), books.INR(pnl.Sales), books.INR(pnl.GrossProfit), books.INR(pnl.NetProfit), pnl.NetMarginPct),
				fmt.Sprintf("%s: വിൽപ്പന %s, മൊത്ത ലാഭം %s, അറ്റ ലാഭം %s (%.1f%% മാർജിൻ). സ്റ്റോക്ക് ക്രമീകരണവും തേയ്മാനവും ഇതിൽ ഉൾപ്പെടുത്തിയിട്ടില്ല.", mlLabel(p.Label), books.INR(pnl.Sales), books.INR(pnl.GrossProfit), books.INR(pnl.NetProfit), pnl.NetMarginPct),
				fmt.Sprintf("%s: المبيعات %s، مجمل الربح %s، صافي الربح %s (هامش %.1f%%). لا يشمل ذلك تسوية المخزون والاستهلاك.", arLabel(p.Label), books.INR(pnl.Sales), books.INR(pnl.GrossProfit), books.INR(pnl.NetProfit), pnl.NetMarginPct))
			ans.Table = &Table{Columns: []string{"Line", "Amount"}, Numeric: []bool{false, true}, Rows: [][]string{
				{"Sales", books.INR(pnl.Sales)}, {"Purchases", books.INR(pnl.Purchases)}, {"Direct expenses", books.INR(pnl.DirectExpenses)},
				{"Gross profit", books.INR(pnl.GrossProfit)}, {"Other income", books.INR(pnl.OtherIncome)},
				{"Indirect expenses", books.INR(pnl.IndirectExpense)}, {"Net profit", books.INR(pnl.NetProfit)}}}
			ans.Sources = []books.Source{pnl.Source}
		case "daybook", "search":
			text := ""
			if in.Party != nil {
				text = *in.Party
			}
			dp := p
			if _, explicit := books.ParsePeriod(r.Question, r.Today); !explicit && in.From == nil {
				dp = books.Period{From: books.FYStart(r.Today), To: r.Today, Label: "this year"}
			}
			rows, src, err := books.DayBook(ctx, tx, r.CompanyGUID, dp, text, 15)
			if err != nil {
				return err
			}
			ans.Text = say(l, fmt.Sprintf("%d entries (%s), latest first.", len(rows), src.Detail),
				fmt.Sprintf("%d एंट्रियाँ (%s), नई पहले।", len(rows), src.Detail),
				fmt.Sprintf("%d பதிவுகள் (%s), புதியவை முதலில்.", len(rows), src.Detail),
				fmt.Sprintf("%d എൻട്രികൾ (%s), പുതിയവ ആദ്യം.", len(rows), src.Detail),
				fmt.Sprintf("%d قيود (%s)، الأحدث أولًا.", len(rows), src.Detail))
			if len(rows) == 15 {
				ans.Text = say(l, fmt.Sprintf("Latest 15 entries (%s).", src.Detail), fmt.Sprintf("आख़िरी 15 एंट्रियाँ (%s)।", src.Detail),
					fmt.Sprintf("கடைசி 15 பதிவுகள் (%s).", src.Detail), fmt.Sprintf("അവസാന 15 എൻട്രികൾ (%s).", src.Detail),
					fmt.Sprintf("آخر 15 قيدًا (%s).", src.Detail))
			}
			ans.Table = voucherTable(rows)
			ans.Sources = []books.Source{src}
		case "ledger":
			if in.Party == nil {
				return errNoMatch
			}
			lp := p
			if _, explicit := books.ParsePeriod(r.Question, r.Today); !explicit && in.From == nil {
				lp = books.Period{From: books.FYStart(r.Today), To: r.Today, Label: "this year"}
			}
			st, err := books.LedgerStatement(ctx, tx, r.CompanyGUID, *in.Party, lp, 25)
			if err != nil {
				return errNoMatch
			}
			dr := func(v float64) string {
				if v < 0 {
					return books.INR(-v) + " Cr"
				}
				return books.INR(v) + " Dr"
			}
			ans.Text = say(l, fmt.Sprintf("%s (%s): opening %s, closing %s, %d entries in %s.", st.Ledger, st.Group, dr(st.Opening), dr(st.Closing), len(st.Rows), lp.Label),
				fmt.Sprintf("%s खाता (%s): शुरुआती बैलेंस %s, अंतिम बैलेंस %s, %s में %d एंट्रियाँ।", st.Ledger, st.Group, dr(st.Opening), dr(st.Closing), hiLabel(lp.Label), len(st.Rows)),
				fmt.Sprintf("%s கணக்கு (%s): தொடக்க இருப்பு %s, இறுதி இருப்பு %s, %s %d பதிவுகள்.", st.Ledger, st.Group, dr(st.Opening), dr(st.Closing), taLabel(lp.Label), len(st.Rows)),
				fmt.Sprintf("%s അക്കൗണ്ട് (%s): ഓപ്പണിംഗ് %s, ക്ലോസിംഗ് %s, %s %d എൻട്രികൾ.", st.Ledger, st.Group, dr(st.Opening), dr(st.Closing), mlLabel(lp.Label), len(st.Rows)),
				fmt.Sprintf("حساب %s (%s): الرصيد الافتتاحي %s، الختامي %s، %d قيود في %s.", st.Ledger, st.Group, dr(st.Opening), dr(st.Closing), len(st.Rows), arLabel(lp.Label)))
			t := &Table{Columns: []string{"Date", "Type", "No.", "Debit", "Credit", "Balance"}, Numeric: []bool{false, false, false, true, true, true}}
			for _, x := range st.Rows {
				t.Rows = append(t.Rows, []string{x.Date, x.Type, x.Number, blank(x.Debit), blank(x.Credit), dr(x.Balance)})
			}
			ans.Table, ans.Sources = t, []books.Source{st.Source}
		case "reminders":
			ans.Text = say(l, "Open Reminders to send WhatsApp payment reminders to customers with overdue balances.",
				"बकाया वाले ग्राहकों को WhatsApp रिमाइंडर भेजने के लिए Reminders पेज खोलें।",
				"நிலுவை உள்ள வாடிக்கையாளர்களுக்கு WhatsApp நினைவூட்டல் அனுப்ப Reminders பக்கத்தைத் திறக்கவும்.",
				"കുടിശ്ശികയുള്ള ഉപഭോക്താക്കൾക്ക് WhatsApp ഓർമ്മപ്പെടുത്തൽ അയയ്ക്കാൻ Reminders പേജ് തുറക്കുക.",
				"افتح صفحة Reminders لإرسال تذكيرات الدفع عبر WhatsApp للعملاء المتأخرين.")
			ans.Actions = []Action{{Label: "Open reminders", Kind: "navigate", Value: "reminders"}}
		case "draft":
			ans.Text = say(l, "I can draft that entry for approval. Nothing is posted to Tally until an owner approves it.",
				"मैं यह एंट्री मंज़ूरी के लिए ड्राफ़्ट कर सकता हूँ। मालिक की मंज़ूरी के बाद ही यह Tally में जाएगी।",
				"இந்தப் பதிவை ஒப்புதலுக்காக வரைவு செய்யலாம். உரிமையாளர் ஒப்புதல் அளித்த பிறகுதான் Tally-இல் பதிவாகும்.",
				"ഈ എൻട്രി അംഗീകാരത്തിനായി ഡ്രാഫ്റ്റ് ചെയ്യാം. ഉടമ അംഗീകരിക്കുന്നതുവരെ Tally-യിൽ ഒന്നും പോസ്റ്റ് ചെയ്യില്ല.",
				"يمكنني إعداد هذا القيد للاعتماد. لا يُرحَّل شيء إلى Tally حتى يعتمده المالك.")
			ans.Actions = []Action{{Label: "Draft this entry", Kind: "draft", Value: r.Question}}
		default:
			return errNoMatch
		}
		return nil
	})
	if err == errNoMatch {
		return Answer{}, false, nil
	}
	if err != nil {
		return Answer{}, false, err
	}
	if ans.Sources == nil {
		ans.Sources = []books.Source{}
	}
	if ans.FollowUps == nil {
		k := in.Intent
		switch k {
		case "top_customers":
			k = "sales"
		case "top_suppliers", "purchases":
			k = "payables"
		}
		ans.FollowUps = followUps(k, l)
	}
	switch in.Intent {
	case "receivables", "payables", "sales", "purchases", "top_customers", "top_suppliers", "expenses":
		if ans.Table != nil && len(ans.Table.Links) == 0 { // first column is a ledger: tap a row for its entries
			for _, row := range ans.Table.Rows {
				ans.Table.Links = append(ans.Table.Links, row[0])
			}
		}
	}
	return ans, true, nil
}

var errNoMatch = fmt.Errorf("no match")

// Tamil-script keywords for the free rules tier (Go's \b is ASCII-only, so
// these match substrings). Order matters: most specific first.
var tamilIntents = []nativeIntent{
	{"reminders", regexp.MustCompile(`நினைவூட்ட`)},
	{"top_customers", regexp.MustCompile(`முன்னணி வாடிக்கையாளர்|பெரிய வாடிக்கையாளர்|டாப்.*வாடிக்கையாளர்`)},
	{"payables", regexp.MustCompile(`சப்ளையர்.*(கொடுக்க|செலுத்த|தர)|நாம்.*(கொடுக்க|செலுத்த)`)},
	{"receivables", regexp.MustCompile(`பாக்கி|நிலுவை|வர வேண்டிய|வசூல்`)},
	{"pnl", regexp.MustCompile(`லாபம்|இலாபம்|நஷ்டம்|நட்டம்`)},
	{"expenses", regexp.MustCompile(`செலவ`)},
	{"purchases", regexp.MustCompile(`கொள்முதல்|வாங்கிய`)},
	{"sales", regexp.MustCompile(`விற்பனை`)},
	{"position", regexp.MustCompile(`வங்கி|ரொக்க|பணம்|கையிருப்பு`)},
}

type nativeIntent struct {
	intent string
	re     *regexp.Regexp
}

var reStatementNative = regexp.MustCompile(`खाता|खाते|लेजर|स्टेटमेंट|हिसाब|கணக்கு|அறிக்கை|സ്റ്റേറ്റ്മെന്റ്|കണക്ക്|ലെഡ്ജർ|كشف حساب|كشف`)

// nativeIntents returns the keyword table for a Devanagari, Tamil, Malayalam or Arabic-script question.
func nativeIntents(q string) []nativeIntent {
	switch {
	case devanagari.MatchString(q):
		return hindiIntents
	case tamilScript.MatchString(q):
		return tamilIntents
	case malayalam.MatchString(q):
		return malayalamIntents
	case arabicScript.MatchString(q):
		return arabicIntents
	}
	return nil
}

// Malayalam-script keywords for the free rules tier.
var malayalamIntents = []nativeIntent{
	{"reminders", regexp.MustCompile(`ഓർമ്മപ്പെടുത്ത|ഓർമപ്പെടുത്ത`)},
	{"top_customers", regexp.MustCompile(`പ്രധാന ഉപഭോക്താ|വലിയ ഉപഭോക്താ`)},
	{"payables", regexp.MustCompile(`കൊടുക്കാനുണ്ട്|സപ്ലയർ.*(കൊടുക്ക|നൽക)`)},
	{"receivables", regexp.MustCompile(`തരാനുണ്ട്|കുടിശ്ശിക|കിട്ടാനുള്ള|പിരിക്ക`)},
	{"pnl", regexp.MustCompile(`ലാഭ|നഷ്ട`)},
	{"expenses", regexp.MustCompile(`ചെലവ`)},
	{"purchases", regexp.MustCompile(`വാങ്ങൽ|വാങ്ങിയ|പർച്ചേസ്`)},
	{"sales", regexp.MustCompile(`വിൽപ്പന|വിൽപന|വിറ്റ`)},
	{"position", regexp.MustCompile(`ബാങ്ക|പണം|പണമ|ക്യാഷ|കൈയിൽ`)}, // stems: ബാങ്കിൽ = "in the bank"
}

// Arabic-script keywords for the free rules tier.
var arabicIntents = []nativeIntent{
	{"reminders", regexp.MustCompile(`تذكير`)},
	{"top_customers", regexp.MustCompile(`أكبر العملاء|أهم العملاء`)},
	{"payables", regexp.MustCompile(`ندين|للموردين|المستحق للموردين|الذمم الدائنة`)},
	{"receivables", regexp.MustCompile(`يدين لنا|يدينون|مستحقات|الذمم المدينة|المتأخر`)},
	{"pnl", regexp.MustCompile(`الربح|ربح|أرباح|خسارة`)},
	{"expenses", regexp.MustCompile(`مصاريف|المصاريف|مصروفات`)},
	{"purchases", regexp.MustCompile(`مشتريات|المشتريات`)},
	{"sales", regexp.MustCompile(`مبيعات|المبيعات`)},
	{"position", regexp.MustCompile(`البنك|بنك|نقد|الرصيد|السيولة`)},
}

var reMalayalamAnalysis = regexp.MustCompile(`എന്തുകൊണ്ട്|എങ്ങനെ|താരതമ്യ|ഉപദേശ|നിർദ്ദേശ|അപകട`)
var reArabicAnalysis = regexp.MustCompile(`لماذا|كيف|قارن|مقارنة|نصيحة|اقترح|مخاطر`)

var mlMonths = strings.NewReplacer("January", "ജനുവരി", "February", "ഫെബ്രുവരി", "March", "മാർച്ച്", "April", "ഏപ്രിൽ", "May", "മേയ്",
	"June", "ജൂൺ", "July", "ജൂലൈ", "August", "ഓഗസ്റ്റ്", "September", "സെപ്റ്റംബർ", "October", "ഒക്ടോബർ", "November", "നവംബർ", "December", "ഡിസംബർ")

// mlLabel renders a period label in Malayalam.
func mlLabel(l string) string {
	switch l {
	case "today":
		return "ഇന്ന്"
	case "yesterday":
		return "ഇന്നലെ"
	case "this week":
		return "ഈ ആഴ്ച"
	case "this month":
		return "ഈ മാസം"
	case "this quarter":
		return "ഈ പാദം"
	case "last quarter":
		return "കഴിഞ്ഞ പാദം"
	case "last 3 months":
		return "കഴിഞ്ഞ 3 മാസം"
	case "last 6 months":
		return "കഴിഞ്ഞ 6 മാസം"
	case "this year":
		return "ഈ വർഷം"
	}
	if strings.HasPrefix(l, "FY ") {
		return "സാമ്പത്തിക വർഷം " + strings.NewReplacer(" to date", " ഇതുവരെ").Replace(strings.TrimPrefix(l, "FY "))
	}
	return mlMonths.Replace(l)
}

var arMonths = strings.NewReplacer("January", "يناير", "February", "فبراير", "March", "مارس", "April", "أبريل", "May", "مايو",
	"June", "يونيو", "July", "يوليو", "August", "أغسطس", "September", "سبتمبر", "October", "أكتوبر", "November", "نوفمبر", "December", "ديسمبر")

// arLabel renders a period label in Arabic.
func arLabel(l string) string {
	switch l {
	case "today":
		return "اليوم"
	case "yesterday":
		return "أمس"
	case "this week":
		return "هذا الأسبوع"
	case "this month":
		return "هذا الشهر"
	case "this quarter":
		return "هذا الربع"
	case "last quarter":
		return "الربع الماضي"
	case "last 3 months":
		return "آخر 3 أشهر"
	case "last 6 months":
		return "آخر 6 أشهر"
	case "this year":
		return "هذا العام"
	}
	if strings.HasPrefix(l, "FY ") {
		return "السنة المالية " + strings.NewReplacer(" to date", " حتى الآن").Replace(strings.TrimPrefix(l, "FY "))
	}
	return arMonths.Replace(l)
}

// Devanagari keywords for the free rules tier.
var hindiIntents = []nativeIntent{
	{"reminders", regexp.MustCompile(`रिमाइंडर|याद दिला`)},
	{"top_customers", regexp.MustCompile(`टॉप.*ग्राहक|बड़े ग्राहक|सबसे बड़े ग्राहक`)},
	{"payables", regexp.MustCompile(`सप्लायर.*(देना|भुगतान)|हमें.*देना|किसको देना`)},
	{"receivables", regexp.MustCompile(`बकाया|बाकी|बाक़ी|लेना है|उधार|वसूली|कौन देगा`)},
	{"pnl", regexp.MustCompile(`मुनाफ़ा|मुनाफा|लाभ|नुकसान|घाटा`)},
	{"expenses", regexp.MustCompile(`ख़र्च|खर्च`)},
	{"purchases", regexp.MustCompile(`ख़रीद|खरीद`)},
	{"sales", regexp.MustCompile(`बिक्री|सेल्स`)},
	{"position", regexp.MustCompile(`बैंक|कैश|नकद|पैसा|पैसे`)},
}

var reHindiAnalysis = regexp.MustCompile(`क्यों|कैसे|तुलना|सुझाव|सलाह|ध्यान|जोखिम`)

var hiMonths = strings.NewReplacer("January", "जनवरी", "February", "फ़रवरी", "March", "मार्च", "April", "अप्रैल", "May", "मई",
	"June", "जून", "July", "जुलाई", "August", "अगस्त", "September", "सितंबर", "October", "अक्टूबर", "November", "नवंबर", "December", "दिसंबर")

// hiLabel renders a period label in Hindi.
func hiLabel(l string) string {
	switch l {
	case "today":
		return "आज"
	case "yesterday":
		return "कल"
	case "this week":
		return "इस हफ़्ते"
	case "this month":
		return "इस महीने"
	case "this quarter":
		return "इस तिमाही"
	case "last quarter":
		return "पिछली तिमाही"
	case "last 3 months":
		return "पिछले 3 महीने"
	case "last 6 months":
		return "पिछले 6 महीने"
	case "this year":
		return "इस साल"
	}
	if strings.HasPrefix(l, "FY ") {
		return "वित्त वर्ष " + strings.NewReplacer(" to date", " अब तक").Replace(strings.TrimPrefix(l, "FY "))
	}
	return hiMonths.Replace(l)
}

var reTamilAnalysis = regexp.MustCompile(`ஏன்|எப்படி|ஒப்பிட|கவனிக்க|பரிந்துரை|ஆலோசனை|ஆபத்து`)

var taMonths = strings.NewReplacer("January", "ஜனவரி", "February", "பிப்ரவரி", "March", "மார்ச்", "April", "ஏப்ரல்", "May", "மே",
	"June", "ஜூன்", "July", "ஜூலை", "August", "ஆகஸ்ட்", "September", "செப்டம்பர்", "October", "அக்டோபர்", "November", "நவம்பர்", "December", "டிசம்பர்")

// taLabel renders a period label in Tamil.
func taLabel(l string) string {
	switch l {
	case "today":
		return "இன்று"
	case "yesterday":
		return "நேற்று"
	case "this week":
		return "இந்த வாரம்"
	case "this month":
		return "இந்த மாதம்"
	case "this quarter":
		return "இந்த காலாண்டு"
	case "last quarter":
		return "கடந்த காலாண்டு"
	case "last 3 months":
		return "கடந்த 3 மாதங்கள்"
	case "last 6 months":
		return "கடந்த 6 மாதங்கள்"
	case "this year":
		return "இந்த ஆண்டு"
	}
	if strings.HasPrefix(l, "FY ") {
		return "நிதியாண்டு " + strings.NewReplacer(" to date", " இதுவரை").Replace(strings.TrimPrefix(l, "FY "))
	}
	return taMonths.Replace(l)
}

// say returns the template for the question's language, given in i18n.Langs
// order (en, hi, ta, ml, ar); a missing language falls back to English.
func say(lang string, v ...string) string { return i18n.Pick(lang, v...) }

func blank(v float64) string {
	if v == 0 {
		return ""
	}
	return books.INR(v)
}

func voucherTable(rows []books.VoucherRow) *Table {
	t := &Table{Columns: []string{"Date", "Type", "No.", "Party / narration", "Amount"}, Numeric: []bool{false, false, false, false, true}}
	for _, v := range rows {
		who := v.Party
		if who == "" {
			who = v.Narration
		}
		t.Rows = append(t.Rows, []string{v.Date, v.Type, v.Number, who, books.INR(v.Amount)})
	}
	return t
}

// partyIn finds a customer (or supplier) named in the question, in English or
// in Tamil/Devanagari script.
func (a *Assistant) partyIn(ctx context.Context, r Request, q string, suppliers bool) (string, bool) {
	var ledgers []books.Ledger
	if err := a.DB(ctx, func(tx pgx.Tx) error {
		var err error
		ledgers, err = books.Ledgers(ctx, tx, r.CompanyGUID)
		return err
	}); err != nil {
		return "", false
	}
	g := "Sundry Debtors"
	if suppliers {
		g = "Sundry Creditors"
	}
	if l, ok := books.MatchLedger(ledgers, q, g); ok {
		return l.Name, true
	}
	if l, ok := books.MatchLedgerSpoken(ledgers, q, g); ok {
		return l.Name, true
	}
	return "", false
}

// partyDue answers "how much does X owe?" (or "how much do we owe X?") with
// the party's open bills.
func (a *Assistant) partyDue(ctx context.Context, tx pgx.Tx, r Request, party, l string, ans *Answer) error {
	var ledgers []books.Ledger
	ledgers, err := books.Ledgers(ctx, tx, r.CompanyGUID)
	if err != nil {
		return err
	}
	supplier := false
	for _, x := range ledgers {
		if x.Name == party {
			supplier = x.Group == "Sundry Creditors"
		}
	}
	bills, err := books.OpenBills(ctx, tx, r.CompanyGUID, r.Today, supplier)
	if err != nil {
		return err
	}
	t := &Table{Columns: []string{"Bill", "Date", "Due", "Amount", "Days late"}, Numeric: []bool{false, false, false, true, true}}
	var total, overdue float64
	maxLate := 0
	for _, b := range bills {
		if b.Party != party {
			continue
		}
		total += b.Amount
		late := int(r.Today.Sub(b.Due).Hours() / 24)
		if late > 0 {
			overdue += b.Amount
			maxLate = max(maxLate, late)
		} else {
			late = 0
		}
		name := b.Name
		if name == "" {
			name = "—"
		}
		t.Rows = append(t.Rows, []string{name, b.Date.Format("2 Jan"), b.Due.Format("2 Jan"), books.INR(b.Amount), fmt.Sprint(late)})
		t.Links = append(t.Links, party)
	}
	ans.Sources = []books.Source{{Report: "Bill-wise outstanding", Detail: party + ", as of " + r.Today.Format("2 Jan 2006"), Vouchers: len(t.Rows)}}
	if total <= 0.5 {
		ans.Headline = say(l, party+" has nothing outstanding", party+" का कोई बकाया नहीं", party+" நிலுவை எதுவும் இல்லை", party+" കുടിശ്ശിക ഒന്നുമില്ല", "لا مستحقات على "+party)
		ans.Status = "good"
		ans.Text = ans.Headline
		ans.FollowUps = followUps("party_due", l)
		return nil
	}
	if supplier {
		ans.Headline = say(l, fmt.Sprintf("You owe %s %s", party, books.INR(total)), fmt.Sprintf("%s को %s देना है", party, books.INR(total)), fmt.Sprintf("%s-க்கு %s தர வேண்டும்", party, books.INR(total)),
			fmt.Sprintf("%s-ന് %s കൊടുക്കാനുണ്ട്", party, books.INR(total)), fmt.Sprintf("تدين لـ %s بمبلغ %s", party, books.INR(total)))
	} else {
		ans.Headline = say(l, fmt.Sprintf("%s owes you %s", party, books.INR(total)), fmt.Sprintf("%s से %s लेना है", party, books.INR(total)), fmt.Sprintf("%s உங்களுக்கு %s தர வேண்டும்", party, books.INR(total)),
			fmt.Sprintf("%s നിങ്ങൾക്ക് %s തരാനുണ്ട്", party, books.INR(total)), fmt.Sprintf("%s يدين لك بمبلغ %s", party, books.INR(total)))
	}
	ans.Status = "good"
	if overdue > 0 {
		ans.Status = "watch"
		if maxLate > 60 {
			ans.Status = "bad"
		}
		ans.Points = append(ans.Points, say(l, fmt.Sprintf("%s is past the due date; the oldest bill is %d days late.", books.INR(overdue), maxLate),
			fmt.Sprintf("%s समय से ऊपर है; सबसे पुराना बिल %d दिन लेट।", books.INR(overdue), maxLate),
			fmt.Sprintf("%s தவணை கடந்தது; பழைய பில் %d நாள் தாமதம்.", books.INR(overdue), maxLate),
			fmt.Sprintf("%s കാലാവധി കഴിഞ്ഞു; ഏറ്റവും പഴയ ബിൽ %d ദിവസം വൈകി.", books.INR(overdue), maxLate),
			fmt.Sprintf("%s تجاوزت موعد الاستحقاق؛ أقدم فاتورة متأخرة %d يومًا.", books.INR(overdue), maxLate)))
	}
	if !supplier {
		if ps, err := books.Payers(ctx, tx, r.CompanyGUID, r.Today); err == nil {
			for _, p := range ps {
				if p.Party == party && p.LastPaid != "" {
					ans.Points = append(ans.Points, say(l, "Last paid ", "आख़िरी भुगतान ", "கடைசியாகச் செலுத்தியது ", "അവസാനം പണം തന്നത് ", "آخر دفعة ")+paidWhen(l, p)+say(l, ".", "।", ".", ".", "."))
				}
			}
		}
		ans.Actions = []Action{{Label: say(l, "Send a reminder", "रिमाइंडर भेजें", "நினைவூட்டல் அனுப்பு", "ഓർമ്മപ്പെടുത്തൽ അയയ്ക്കുക", "أرسل تذكيرًا"), Kind: "navigate", Value: "reminders"}}
	}
	ans.Table = t
	ans.Text = joinCard(*ans)
	ans.FollowUps = followUps("party_due", l)
	return nil
}
