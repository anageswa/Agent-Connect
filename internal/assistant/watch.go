package assistant

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"agentlayer/internal/books"
	"agentlayer/internal/i18n"
	"agentlayer/internal/llm"
)

// Alerts ("watches"): "remind me when I receive payment from Sharma Traders",
// "alert me if stock of PVC Pipe drops below 50". These are a separate intent
// from payment reminders to customers ("send reminders", "chase"). Rules fill
// the alert first; the small model is only a fallback. Names must resolve to
// real masters, and the alert is read back for the user to confirm before it
// is saved (the caller saves it).

var (
	reWatchEn = regexp.MustCompile(`(?i)\b(remind me|alert me|notify me|let me know|tell me|warn me|ping me|inform me|message me)\b[^.?!]*\b(when|if|once|whenever|as soon as|in case)\b|\bset (an? )?(alert|watch)\b`)
	reWatchHi = regexp.MustCompile(`(?i)(जब|अगर|जैसे ही)[^।?]*(बताना|बताइए|बताओ|बता देना|याद दिलाना|अलर्ट|सूचित)|(बताना|बताओ|बता देना|अलर्ट)[^।?]*(जब|अगर|जैसे ही)|\b(jab|agar|jaise hi)\b.*\b(batana|bata dena|batao|bataiye|alert|yaad dilana)\b`)
	reWatchTa = regexp.MustCompile(`(?i)(வந்தா|வந்தால்|வந்ததும்|போது|ஆனால்|ஆனா|போனா|போனால்|குறைஞ்சா|குறைந்தால்|தாண்டினா|தாண்டினால்)[^?]*(சொல்லு|சொல்லுங்க|சொல்லவும்|தெரிவி|நினைவூட்டு|அலர்ட்|அறிவி)|\b(vandha|vandhaa|vandhadhum|aana|ponaa|kuranja|thaandina)\b.*\b(sollu|sollunga|alert|theriyapadutu|ninaivootu)\b`)

	reWBills   = regexp.MustCompile(`(?i)\bbills?\b[^.?!]*\bdue\b|\bdue (in|within)\b|देय|பில்[^?]*(கட்ட|செலுத்த|due)|bill[^?]*(kattanum|due)`)
	reWStock   = regexp.MustCompile(`(?i)\b(stock|inventory|quantity|qty|units?|pieces?|pcs|nos)\b|स्टॉक|माल|சரக்கு|ஸ்டாக்`)
	reWOverdue = regexp.MustCompile(`(?i)\b(overdue|outstanding|dues?|receivables?|baki|baaki|nilluvai|paakki)\b|बकाया|बाकी|நிலுவை|பாக்கி`)
	reWBalance = regexp.MustCompile(`(?i)\b(bank|cash|balance|funds?)\b|बैंक|कैश|बैलेंस|வங்கி|ரொக்க|பேலன்ஸ்`)
	reWPayment = regexp.MustCompile(`(?i)\b(payment|pays?|paid|receive[sd]?|money|amount|panam|paisa|paise|kaasu)\b|पेमेंट|भुगतान|पैसा|पैसे|பணம்|பேமெண்ட்`)
	reWCash    = regexp.MustCompile(`(?i)\bcash\b|कैश|नकद|ரொக்க`)
	reWDays    = regexp.MustCompile(`(?i)(\d{1,3})\s*(days?|din|दिन|நாள்|நாட்கள்|naal|naatkal)`)
	reWRearm   = regexp.MustCompile(`(?i)\b(every time|whenever|each time|always)\b|हर बार|ஒவ்வொரு முறையும்|\beppovum\b`)
	reWNumber  = regexp.MustCompile(`\d[\d,]*(?:\.\d+)?`)
)

// IsWatchRequest reports whether q asks to be alerted about something later.
func IsWatchRequest(q string) bool {
	return reWatchEn.MatchString(q) || reWatchHi.MatchString(q) || reWatchTa.MatchString(q)
}

// ParsedWatch is a resolved alert ready to read back, or what is missing.
type ParsedWatch struct {
	Rule    books.WatchRule
	Missing string // "" when complete
	ViaAI   bool
}

func (a *Assistant) watchMasters(ctx context.Context, co string) (ledgers []books.Ledger, items []books.StockRow) {
	_ = a.DB(ctx, func(tx pgx.Tx) error {
		ledgers, _ = books.Ledgers(ctx, tx, co)
		st, _ := books.StockSummary(ctx, tx, co, time.Now())
		items = st.Items
		return nil
	})
	return
}

// parseWatchRules fills an alert from the text with rules only.
func parseWatchRules(q string, ledgers []books.Ledger, items []books.StockRow) ParsedWatch {
	var p ParsedWatch
	w := &p.Rule
	switch {
	case reWBills.MatchString(q):
		w.Kind = books.WatchBillsDue
	case reWStock.MatchString(q):
		w.Kind = books.WatchStock
	case reWOverdue.MatchString(q):
		w.Kind = books.WatchOverdue
	case reWBalance.MatchString(q):
		w.Kind = books.WatchBalance
	case reWPayment.MatchString(q):
		w.Kind = books.WatchPayment
	default:
		p.Missing = "kind"
		return p
	}
	if reWRearm.MatchString(q) {
		w.Repeat = "rearm"
	}
	rest := q // text with names removed, for reading numbers
	if m := reWDays.FindStringSubmatch(q); m != nil {
		w.Days, _ = strconv.Atoi(m[1])
		rest = strings.Replace(rest, m[0], " ", 1)
	}
	switch w.Kind {
	case books.WatchPayment, books.WatchOverdue:
		if l, ok := books.MatchLedger(ledgers, q, "Sundry Debtors"); ok {
			w.Party = l.Name
			rest = removeFold(rest, l.Name)
		} else if w.Kind == books.WatchPayment {
			p.Missing = "party"
		}
		if v, ok := parseAmount(rest); ok {
			w.Amount = v
		}
	case books.WatchStock:
		if it, ok := books.MatchItem(items, q); ok {
			w.Item = it
			rest = removeFold(rest, it)
		} else {
			p.Missing = "item"
		}
		if ns := reWNumber.FindAllString(rest, -1); len(ns) > 0 {
			w.Qty, _ = strconv.ParseFloat(strings.ReplaceAll(ns[len(ns)-1], ",", ""), 64)
		}
		if w.Qty <= 0 && p.Missing == "" {
			p.Missing = "qty"
		}
	case books.WatchBalance:
		if l, ok := books.MatchLedger(ledgers, q, "Bank Accounts", "Cash-in-Hand"); ok {
			w.Ledger = l.Name
			rest = removeFold(rest, l.Name)
		} else if reWCash.MatchString(q) {
			for _, l := range ledgers {
				if l.Group == "Cash-in-Hand" {
					w.Ledger = l.Name
					break
				}
			}
		}
		if v, ok := parseAmount(rest); ok {
			w.Amount = v
		} else {
			p.Missing = "amount"
		}
	}
	if p.Missing == "" {
		if err := w.Check(); err != nil {
			p.Missing = "detail"
		}
	}
	return p
}

func removeFold(s, sub string) string {
	if i := strings.Index(strings.ToLower(s), strings.ToLower(sub)); i >= 0 {
		return s[:i] + " " + s[i+len(sub):]
	}
	return s
}

const watchSystem = `You turn a request for a future alert about a business's Tally books into JSON.
Kinds: payment_received (a customer's payment arrives; party required; amount = minimum, optional),
stock_below (item and qty required), overdue_above (overdue dues of a customer, or all if no party, reach amount; days = how old, default 30),
balance_below (bank or cash ledger, or total if none, falls below amount), bill_due_in (supplier bills due within days).
repeat: "rearm" if they want it every time, else "once". Amounts in rupees as plain numbers (2 lakh = 200000).
Copy party, item and ledger names as the user wrote them. Use kind "none" if it is not an alert request.`

var watchSchema = map[string]any{
	"type": "object", "additionalProperties": false,
	"required": []string{"kind", "party", "item", "ledger", "amount", "qty", "days", "repeat"},
	"properties": map[string]any{
		"kind":   map[string]any{"type": "string", "enum": []string{"payment_received", "stock_below", "overdue_above", "balance_below", "bill_due_in", "none"}},
		"party":  map[string]any{"type": "string"},
		"item":   map[string]any{"type": "string"},
		"ledger": map[string]any{"type": "string"},
		"amount": map[string]any{"type": "number"},
		"qty":    map[string]any{"type": "number"},
		"days":   map[string]any{"type": "integer"},
		"repeat": map[string]any{"type": "string", "enum": []string{"once", "rearm"}},
	},
}

// parseWatchAI asks the small model for the structure, then resolves every
// name against the masters exactly as the rules do (the model never invents a party).
func (a *Assistant) parseWatchAI(ctx context.Context, r Request, q string, ledgers []books.Ledger, items []books.StockRow, cost *Cost) ParsedWatch {
	p := ParsedWatch{Missing: "kind", ViaAI: true}
	msg, err := a.call(ctx, llm.Classifier, llm.Request{
		System: watchSystem, Cache: true, Light: true, MaxTokens: 300,
		Schema: watchSchema, SchemaName: "alert",
		Messages: []llm.Message{llm.UserText(q)},
	}, cost)
	if err != nil || msg.Refused {
		return p
	}
	var w books.WatchRule
	if json.Unmarshal([]byte(llm.JSONText(msg.Text)), &w) != nil || !books.WatchKinds[w.Kind] {
		return p
	}
	p.Missing = ""
	if w.Party != "" {
		if l, ok := books.MatchLedger(ledgers, w.Party, "Sundry Debtors"); ok {
			w.Party = l.Name
		} else {
			w.Party, p.Missing = "", "party"
		}
	}
	if w.Item != "" {
		if it, ok := books.MatchItem(items, w.Item); ok {
			w.Item = it
		} else {
			w.Item, p.Missing = "", "item"
		}
	}
	if w.Ledger != "" {
		if l, ok := books.MatchLedger(ledgers, w.Ledger, "Bank Accounts", "Cash-in-Hand"); ok {
			w.Ledger = l.Name
		} else {
			w.Ledger = "" // total bank and cash
		}
	}
	if p.Missing == "" {
		if err := w.Check(); err != nil {
			p.Missing = "detail"
		}
	}
	p.Rule = w
	return p
}

// WatchReadback describes an alert in the user's language.
func WatchReadback(lang string, w books.WatchRule) string {
	var s string
	switch w.Kind {
	case books.WatchPayment:
		min := ""
		if w.Amount > 0 {
			min = say(lang, " (only "+books.INR(w.Amount)+" or more)", " (सिर्फ़ "+books.INR(w.Amount)+" या ज़्यादा)", " ("+books.INR(w.Amount)+" அல்லது அதற்கு மேல் மட்டும்)", " ("+books.INR(w.Amount)+" അല്ലെങ്കിൽ അതിൽ കൂടുതൽ മാത്രം)", " (فقط "+books.INR(w.Amount)+" أو أكثر)")
		}
		s = say(lang, "I'll tell you when a payment from "+w.Party+" arrives"+min+".",
			w.Party+" से भुगतान आते ही मैं आपको बताऊँगा"+min+"।",
			w.Party+" இடமிருந்து பணம் வந்ததும் சொல்கிறேன்"+min+".",
			w.Party+"-ൽ നിന്ന് പണം വന്നാലുടൻ അറിയിക്കാം"+min+".",
			"سأخبرك عندما تصل دفعة من "+w.Party+min+".")
	case books.WatchStock:
		q := strconv.FormatFloat(w.Qty, 'f', -1, 64)
		s = say(lang, "I'll tell you when stock of "+w.Item+" drops below "+q+".",
			w.Item+" का स्टॉक "+q+" से कम होते ही मैं आपको बताऊँगा।",
			w.Item+" சரக்கு "+q+"-க்குக் கீழே குறைந்ததும் சொல்கிறேன்.",
			w.Item+" സ്റ്റോക്ക് "+q+"-ൽ താഴെ പോയാലുടൻ അറിയിക്കാം.",
			"سأخبرك عندما ينخفض مخزون "+w.Item+" عن "+q+".")
	case books.WatchOverdue:
		who := say(lang, "all customers", "सभी ग्राहकों", "அனைத்து வாடிக்கையாளர்களின்", "എല്ലാ ഉപഭോക്താക്കളുടെയും", "كل العملاء")
		if w.Party != "" {
			who = w.Party
		}
		amt := say(lang, "goes above zero", "शून्य से ज़्यादा हो", "பூஜ்ஜியத்தைத் தாண்டியதும்", "പൂജ്യത്തിന് മുകളിൽ പോയാൽ", "تتجاوز الصفر")
		if w.Amount > 0 {
			amt = say(lang, "reaches "+books.INR(w.Amount), books.INR(w.Amount)+" तक पहुँचे", books.INR(w.Amount)+" ஐ எட்டியதும்", books.INR(w.Amount)+" എത്തിയാൽ", "تبلغ "+books.INR(w.Amount))
		}
		d := strconv.Itoa(w.Days)
		s = say(lang, "I'll tell you when "+who+"'s dues older than "+d+" days "+amt+".",
			"जब "+who+" का "+d+" दिन से पुराना बकाया "+amt+", मैं आपको बताऊँगा।",
			who+" "+d+" நாட்களுக்கு மேல் பழைய நிலுவை "+amt+" சொல்கிறேன்.",
			who+" "+d+" ദിവസത്തിലധികം പഴയ കുടിശ്ശിക "+amt+" അറിയിക്കാം.",
			"سأخبرك عندما مستحقات "+who+" الأقدم من "+d+" يومًا "+amt+".")
	case books.WatchBalance:
		acct := say(lang, "total bank and cash", "कुल बैंक और कैश", "மொத்த வங்கி மற்றும் ரொக்கம்", "ആകെ ബാങ്കും പണവും", "إجمالي البنك والنقد")
		if w.Ledger != "" {
			acct = w.Ledger
		}
		s = say(lang, "I'll tell you when "+acct+" falls below "+books.INR(w.Amount)+".",
			acct+" "+books.INR(w.Amount)+" से कम होते ही मैं आपको बताऊँगा।",
			acct+" "+books.INR(w.Amount)+"-க்குக் கீழே குறைந்ததும் சொல்கிறேன்.",
			acct+" "+books.INR(w.Amount)+"-ൽ താഴെ പോയാലുടൻ അറിയിക്കാം.",
			"سأخبرك عندما ينخفض "+acct+" عن "+books.INR(w.Amount)+".")
	case books.WatchBillsDue:
		d := strconv.Itoa(w.Days)
		s = say(lang, "I'll tell you when supplier bills fall due within "+d+" days.",
			"जब सप्लायर बिल "+d+" दिन में देय हों, मैं आपको बताऊँगा।",
			"சப்ளையர் பில்கள் "+d+" நாட்களுக்குள் செலுத்த வேண்டியதாகும்போது சொல்கிறேன்.",
			"സപ്ലയർ ബില്ലുകൾ "+d+" ദിവസത്തിനുള്ളിൽ അടയ്ക്കേണ്ടതാകുമ്പോൾ അറിയിക്കാം.",
			"سأخبرك عندما تستحق فواتير موردين خلال "+d+" أيام.")
	}
	rep := say(lang, " Once only.", " सिर्फ़ एक बार।", " ஒரு முறை மட்டும்.", " ഒരു തവണ മാത്രം.", " مرة واحدة فقط.")
	if w.Repeat == "rearm" {
		rep = say(lang, " Every time it happens.", " हर बार।", " ஒவ்வொரு முறையும்.", " ഓരോ തവണയും.", " في كل مرة يحدث ذلك.")
	}
	return s + rep
}

func watchHelp(lang, missing string) string {
	ask := map[string][5]string{
		"party":  {"I couldn't find that customer in Tally. Use the name as it appears in your ledgers.", "यह ग्राहक Tally में नहीं मिला। लेजर वाला नाम लिखें।", "அந்த வாடிக்கையாளர் Tally-இல் இல்லை. கணக்கில் உள்ள பெயரைப் பயன்படுத்துங்கள்.", "ആ ഉപഭോക്താവിനെ Tally-യിൽ കണ്ടെത്താനായില്ല. ലെഡ്ജറിലുള്ള പേര് ഉപയോഗിക്കുക.", "لم أجد هذا العميل في Tally. استخدم الاسم كما يظهر في دفاترك."},
		"item":   {"I couldn't find that stock item. Use the item name as in Tally.", "यह स्टॉक आइटम नहीं मिला। Tally वाला नाम लिखें।", "அந்தச் சரக்குப் பொருள் கிடைக்கவில்லை. Tally-இல் உள்ள பெயரைப் பயன்படுத்துங்கள்.", "ആ സ്റ്റോക്ക് ഇനം കണ്ടെത്താനായില്ല. Tally-യിലുള്ള പേര് ഉപയോഗിക്കുക.", "لم أجد هذا الصنف. استخدم اسم الصنف كما في Tally."},
		"qty":    {"Below what quantity?", "किस मात्रा से कम?", "எந்த அளவுக்குக் கீழே?", "എത്ര അളവിൽ താഴെ?", "أقل من أي كمية؟"},
		"amount": {"Below what amount?", "किस रकम से कम?", "எந்தத் தொகைக்குக் கீழே?", "എത്ര തുകയിൽ താഴെ?", "أقل من أي مبلغ؟"},
	}[missing]
	ex := say(lang,
		"I can alert you when:\n• a payment arrives: _remind me when I receive payment from Sharma Traders_\n• stock runs low: _alert me if stock of PVC Pipe drops below 50_\n• dues pile up: _alert me if Gupta Electricals overdue crosses 5 lakh_\n• cash runs low: _alert me if bank balance falls below 2 lakh_\n• bills fall due: _remind me when supplier bills are due in 7 days_",
		"मैं इन पर अलर्ट दे सकता हूँ:\n• भुगतान आए: _जब Sharma Traders से पेमेंट आए तो बताना_\n• स्टॉक कम हो: _अगर PVC Pipe का स्टॉक 50 से कम हो तो बताना_\n• बकाया बढ़े: _अगर Gupta Electricals का बकाया 5 लाख से ज़्यादा हो तो बताना_\n• बैंक बैलेंस घटे: _अगर बैंक बैलेंस 2 लाख से कम हो तो बताना_",
		"இவற்றுக்கு அலர்ட் தர முடியும்:\n• பணம் வந்தால்: _Sharma Traders-இடமிருந்து பணம் வந்தா சொல்லு_\n• சரக்கு குறைந்தால்: _PVC Pipe சரக்கு 50-க்குக் கீழே போனா சொல்லு_\n• நிலுவை அதிகரித்தால்: _Gupta Electricals நிலுவை 5 லட்சம் தாண்டினா சொல்லு_\n• வங்கி இருப்பு குறைந்தால்: _வங்கி பேலன்ஸ் 2 லட்சத்துக்குக் கீழே போனா சொல்லு_",
		"ഇവയ്ക്ക് അലേർട്ട് തരാം:\n• പണം വന്നാൽ: _Sharma Traders പണം തരുമ്പോൾ അറിയിക്കുക_\n• സ്റ്റോക്ക് കുറഞ്ഞാൽ: _PVC Pipe സ്റ്റോക്ക് 50-ൽ താഴെ പോയാൽ അറിയിക്കുക_\n• കുടിശ്ശിക കൂടിയാൽ: _Gupta Electricals കുടിശ്ശിക 5 ലക്ഷം കടന്നാൽ അറിയിക്കുക_\n• ബാങ്ക് ബാലൻസ് കുറഞ്ഞാൽ: _ബാങ്ക് ബാലൻസ് 2 ലക്ഷത്തിൽ താഴെ പോയാൽ അറിയിക്കുക_",
		"يمكنني تنبيهك عندما:\n• تصل دفعة: _أخبرني عندما يدفع Sharma Traders_\n• ينخفض المخزون: _نبّهني إذا انخفض مخزون PVC Pipe عن 50_\n• تتراكم المستحقات: _نبّهني إذا تجاوزت مستحقات Gupta Electricals 5 لاخ_\n• ينخفض النقد: _نبّهني إذا انخفض رصيد البنك عن 2 لاخ_")
	if ask[0] != "" {
		return say(lang, ask[:]...) + "\n\n" + ex
	}
	return ex
}

// watchAnswer turns an alert request into a read-back with a "Create alert"
// action carrying the resolved rule as JSON. Nothing is saved here.
func (a *Assistant) watchAnswer(ctx context.Context, r Request, q string, cost *Cost) Answer {
	lang := detectLang(q)
	if i18n.Supported(r.Lang) {
		lang = r.Lang
	}
	ledgers, items := a.watchMasters(ctx, r.CompanyGUID)
	p := parseWatchRules(q, ledgers, items)
	tier := "rules"
	if p.Missing != "" && a.AI != nil {
		if ai := a.parseWatchAI(ctx, r, q, ledgers, items, cost); ai.Missing == "" || p.Missing == "kind" {
			p, tier = ai, "classifier"
		}
	}
	if p.Missing != "" {
		return Answer{Text: watchHelp(lang, p.Missing), Tier: tier}
	}
	raw, _ := json.Marshal(p.Rule)
	note := say(lang, "Alerts are only as fresh as the last sync from Tally.", "अलर्ट उतने ही ताज़ा हैं जितना आख़िरी Tally सिंक।", "அலர்ட்கள் கடைசி Tally ஒத்திசைவு அளவுக்கே புதியவை.", "അലേർട്ടുകൾ അവസാന Tally സിങ്കിന്റെ അത്രയേ പുതുമയുള്ളൂ.", "التنبيهات حديثة بقدر آخر مزامنة مع Tally.")
	return Answer{Text: WatchReadback(lang, p.Rule) + "\n" + note, Tier: tier,
		Actions: []Action{{Label: say(lang, "Create alert", "अलर्ट बनाएँ", "அலர்ட் உருவாக்கு", "അലേർട്ട് ഉണ്ടാക്കുക", "إنشاء تنبيه"), Kind: "watch", Value: string(raw)}}}
}
