package assistant

// The morning briefing and the "find the problem" questions: duplicates,
// bounced cheques, slower payers, price rises, cash over ₹10,000, MSME dues,
// dead stock, who to call, can I pay. All rules over the books, no AI cost.

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"agentlayer/internal/books"
)

// Card is one item in the briefing at the top of Ask.
type Card struct {
	ID     string   `json:"id"`
	Status string   `json:"status"` // bad | warn | good | info
	Title  string   `json:"title"`
	Body   string   `json:"body"`
	Action *Action  `json:"action,omitempty"`
	Rank   float64  `json:"-"`
	Facts  []string `json:"-"` // short line for an Ask answer
}

var (
	reAttention = regexp.MustCompile(`(?i)(needs? (my )?attention|what should i (know|look at|worry about)|anything (important|urgent|wrong)|today'?s (briefing|summary)|morning (brief|briefing)|kavanikkanum|கவனிக்க|ध्यान (देना|दूँ|दें)|आज क्या (देख|ज़रूरी)|ശ്രദ്ധിക്കണം|ശ്രദ്ധിക്കേണ്ട|يحتاج انتباهي|تحتاج انتباهي)`)
	reCallList  = regexp.MustCompile(`(?i)(who (should|do) i (call|chase|follow up)|whom (to|should i) (call|chase)|call list|collection list|யாருக்கு (போன்|கால்)|யாரிடம் பணம் கேட்க|किसे (फ़ोन|फोन|कॉल)|किससे पैसे (मांग|माँग)|kisko phone|yaarukku phone|ആരെയൊക്കെ വിളിക്ക|ആരെ വിളിക്ക|بمن (يجب أن )?أتصل)`)
	reDuplicate = regexp.MustCompile(`(?i)(paid .*twice|pay(ing)? .*twice|double pa(id|yment)|duplicate (payment|bill)|same (bill|payment) twice|ரெண்டு (தடவை|முறை)|இரண்டு முறை|दो बार|do baar|rendu thadavai|രണ്ടു തവണ|രണ്ട് തവണ|مرتين)`)
	rePriceRise = regexp.MustCompile(`(?i)(charg(ing|es?) (me |us )?more|price (increase|hike|rise|change)|rates? (went up|increase|hike)|raised (the |their )?(price|rate)|costlier|விலை (ஏற்ற|உயர்|கூட|ஏறி)|दाम बढ़|रेट बढ़|कीमत बढ़|daam badh|vilai yeri|വില കൂട്ടി|വില വർധി|رفع.*أسعار|زيادة.*أسعار)`)
	reSlowPay   = regexp.MustCompile(`(?i)(paying (slower|late|later)|slow(er)? pay(ers|ing)?|late payers|taking longer to pay|delay(ing)? payments?|தாமதமா(க)? (பணம்|கொடுக்க|தர)|देर से (पैसे|भुगतान|पेमेंट)|വൈകി പണം|يتأخرون في الدفع|يدفع ببطء)`)
	reMSME      = regexp.MustCompile(`(?i)(msme|43\s*b|45[ -]?days?|micro (and|&) small)`)
	reCash10k   = regexp.MustCompile(`(?i)(cash (payments?|paid|spent|expenses?)\b.*(over|above|more than|>|10[,.]?000|10k)|40\s*a|ரொக்கமா(க)? (கொடுத்த|செலுத்திய)|नकद भुगतान|പണമായുള്ള|المدفوعات النقدية|مدفوعات نقدية)`)
	reDeadStock = regexp.MustCompile(`(?i)(not (moving|selling)|isn'?t (moving|selling)|dead stock|slow[- ]moving|unsold|stuck (in )?stock|விற்காத|நகராத|नहीं बिक|पड़ा (हुआ )?स्टॉक|വിറ്റുപോകുന്നില്ല|വിൽക്കാത്ത|لا يُباع|لا يباع|راكد)`)
	reAfford    = regexp.MustCompile(`(?i)(can (i|we) (pay|afford|manage)|enough (cash|money)|run(ning)? out of (cash|money)|cash (shortfall|crunch)|salar(y|ies) and gst|சம்பளம்.*(கொடுக்க|முடியுமா)|தாங்குமா|(वेतन|सैलरी).*(दे पाएँगे|दे सकते)|पैसा कम पड़|ശമ്പളവും|ശമ്പളം.*കഴിയുമോ|الرواتب)`)
)

// insightIntent recognises the questions answered from these finders.
func insightIntent(q string) string {
	switch {
	case reAttention.MatchString(q):
		return "attention"
	case reCallList.MatchString(q):
		return "call_list"
	case reDuplicate.MatchString(q):
		return "duplicates"
	case rePriceRise.MatchString(q):
		return "price_rise"
	case reSlowPay.MatchString(q):
		return "slow_payers"
	case reMSME.MatchString(q):
		return "msme"
	case reCash10k.MatchString(q):
		return "cash_10k"
	case reDeadStock.MatchString(q):
		return "dead_stock"
	case reAfford.MatchString(q):
		return "afford"
	}
	return ""
}

func lakhOr(v float64) string { return books.INR(v) }

// Briefing lists what needs attention today, most serious first.
func (a *Assistant) Briefing(ctx context.Context, r Request) ([]Card, error) {
	var cards []Card
	l := r.Lang
	err := a.DB(ctx, func(tx pgx.Tx) error {
		var err error
		cards, err = briefingCards(ctx, tx, r.CompanyGUID, r.Today, l)
		return err
	})
	return cards, err
}

func briefingCards(ctx context.Context, tx pgx.Tx, co string, today time.Time, l string) ([]Card, error) {
	var cards []Card
	month := today.AddDate(0, 0, -30)
	payers, err := books.Payers(ctx, tx, co, today)
	if err != nil {
		return nil, err
	}
	payer := map[string]books.Payer{}
	for _, p := range payers {
		payer[p.Party] = p
	}

	if bounced, err := books.BouncedCheques(ctx, tx, co, month, today); err == nil {
		for _, b := range bounced {
			p := payer[b.Party]
			c := Card{ID: "bounce-" + b.GUID, Status: "bad", Rank: 100 + b.Amount/1e5,
				Title: say(l, possessive(b.Party)+" cheque bounced", b.Party+" का चेक बाउंस हुआ", b.Party+" காசோலை திரும்பியது", b.Party+"-ന്റെ ചെക്ക് മടങ്ങി", "ارتدّ شيك "+b.Party),
				Body: say(l,
					fmt.Sprintf("%s returned unpaid on %s. They owe %s in all%s.", books.INR(b.Amount), b.Date.Format("2 Jan"), books.INR(p.Outstanding), lastPaid(l, p)),
					fmt.Sprintf("%s का चेक %s को बिना भुगतान लौटा। उन पर कुल %s बकाया है%s।", books.INR(b.Amount), b.Date.Format("2 Jan"), books.INR(p.Outstanding), lastPaid(l, p)),
					fmt.Sprintf("%s காசோலை %s அன்று பணமின்றித் திரும்பியது. அவர்கள் மொத்தம் %s தர வேண்டும்%s.", books.INR(b.Amount), b.Date.Format("2 Jan"), books.INR(p.Outstanding), lastPaid(l, p)),
					fmt.Sprintf("%s-ന്റെ ചെക്ക് %s-ന് പണമില്ലാതെ മടങ്ങി. അവർ ആകെ %s തരാനുണ്ട്%s.", books.INR(b.Amount), b.Date.Format("2 Jan"), books.INR(p.Outstanding), lastPaid(l, p)),
					fmt.Sprintf("ارتدّ شيك بقيمة %s دون صرف في %s. إجمالي المستحق عليهم %s%s.", books.INR(b.Amount), b.Date.Format("2 Jan"), books.INR(p.Outstanding), lastPaid(l, p))),
				Action: &Action{Label: say(l, "Send a reminder", "रिमाइंडर भेजें", "நினைவூட்டல் அனுப்பு", "ഓർമ്മപ്പെടുത്തൽ അയയ്ക്കുക", "أرسل تذكيرًا"), Kind: "navigate", Value: "reminders"}}
			c.Facts = []string{c.Title + ": " + c.Body}
			cards = append(cards, c)
		}
	}
	if dups, err := books.DuplicatePayments(ctx, tx, co, month, today); err == nil {
		for _, d := range dups {
			c := Card{ID: "dup-" + d.Second.GUID, Status: "bad", Rank: 90 + d.Amount/1e5,
				Title: say(l, d.Party+" may have been paid twice", d.Party+" को शायद दो बार भुगतान हुआ", d.Party+"-க்கு இரண்டு முறை பணம் போயிருக்கலாம்", d.Party+"-ന് രണ്ടു തവണ പണം പോയിരിക്കാം", "ربما دُفع لـ "+d.Party+" مرتين"),
				Body: say(l,
					fmt.Sprintf("%s on %s and again on %s. Ask for a refund or adjust it against the next bill.", books.INR(d.Amount), d.Dates[0], d.Dates[1]),
					fmt.Sprintf("%s, %s को और फिर %s को। वापसी माँगें या अगले बिल में समायोजित कराएँ।", books.INR(d.Amount), d.Dates[0], d.Dates[1]),
					fmt.Sprintf("%s, %s அன்றும் மீண்டும் %s அன்றும். திருப்பித் தரவோ அடுத்த பில்லில் கழிக்கவோ கேளுங்கள்.", books.INR(d.Amount), d.Dates[0], d.Dates[1]),
					fmt.Sprintf("%s, %s-നും വീണ്ടും %s-നും. തിരികെ ചോദിക്കുക അല്ലെങ്കിൽ അടുത്ത ബില്ലിൽ കുറയ്ക്കാൻ പറയുക.", books.INR(d.Amount), d.Dates[0], d.Dates[1]),
					fmt.Sprintf("%s في %s ومرة أخرى في %s. اطلب استرداده أو خصمه من الفاتورة القادمة.", books.INR(d.Amount), d.Dates[0], d.Dates[1])),
				Action: &Action{Label: say(l, "See the payments", "भुगतान देखें", "பணப்பதிவுகளைப் பார்", "പേയ്മെന്റുകൾ കാണുക", "اعرض الدفعات"), Kind: "ask", Value: say(l, "Statement of "+d.Party, d.Party+" का खाता दिखाओ", d.Party+" கணக்கைக் காட்டு", d.Party+" സ്റ്റേറ്റ്മെന്റ് കാണിക്കുക", "كشف حساب "+d.Party)}}
			c.Facts = []string{c.Title + ": " + c.Body}
			cards = append(cards, c)
		}
	}
	if fc, err := books.CashForecast(ctx, tx, co, today, books.WhatIf{}, l); err == nil && len(fc.Weeks) > 0 {
		st, rank := "good", 20.0
		if fc.MinClosing < 0 {
			st, rank = "bad", 95
		} else if fc.MinClosing < fc.Opening*0.25 {
			st, rank = "warn", 60
		}
		c := Card{ID: "cash", Status: st, Rank: rank,
			Title: say(l, "Cash for the next 13 weeks", "अगले 13 हफ़्तों का कैश", "அடுத்த 13 வாரப் பணநிலை", "അടുത്ത 13 ആഴ്ചത്തെ പണനില", "النقد خلال الأسابيع الـ13 القادمة"),
			Body: say(l,
				fmt.Sprintf("%s in bank today. Lowest point %s in the week of %s, after salaries, GST and supplier bills.", books.INR(fc.Opening), books.INR(fc.MinClosing), fc.MinWeek),
				fmt.Sprintf("आज बैंक में %s। सबसे कम %s, %s वाले हफ़्ते में (वेतन, GST और सप्लायर बिलों के बाद)।", books.INR(fc.Opening), books.INR(fc.MinClosing), fc.MinWeek),
				fmt.Sprintf("இன்று வங்கியில் %s. குறைந்தபட்சம் %s, %s வாரத்தில் (சம்பளம், GST, சப்ளையர் பில்களுக்குப் பிறகு).", books.INR(fc.Opening), books.INR(fc.MinClosing), fc.MinWeek),
				fmt.Sprintf("ഇന്ന് ബാങ്കിൽ %s. ഏറ്റവും കുറവ് %s, %s ആഴ്ചയിൽ (ശമ്പളം, GST, സപ്ലയർ ബില്ലുകൾക്ക് ശേഷം).", books.INR(fc.Opening), books.INR(fc.MinClosing), fc.MinWeek),
				fmt.Sprintf("في البنك اليوم %s. أدنى نقطة %s في أسبوع %s، بعد الرواتب وGST وفواتير الموردين.", books.INR(fc.Opening), books.INR(fc.MinClosing), fc.MinWeek)),
			Action: &Action{Label: say(l, "Open the forecast", "फ़ोरकास्ट देखें", "முன்னறிவிப்பைத் திற", "പ്രവചനം തുറക്കുക", "افتح التوقعات"), Kind: "navigate", Value: "cfo"}}
		c.Facts = []string{c.Body}
		cards = append(cards, c)
	}
	for i, p := range payers {
		if i == 1 || p.Overdue <= 0 {
			break
		}
		c := Card{ID: "call-" + p.Party, Status: "warn", Rank: 70 + p.Overdue/1e6,
			Title: say(l, "Call "+p.Party+" first", "पहले "+p.Party+" को फ़ोन करें", "முதலில் "+p.Party+"-க்கு அழையுங்கள்", "ആദ്യം "+p.Party+"-നെ വിളിക്കുക", "اتصل بـ "+p.Party+" أولًا"),
			Body: say(l,
				fmt.Sprintf("%s overdue, the oldest bill %d days late%s.", books.INR(p.Overdue), p.MaxLate, lastPaid(l, p)),
				fmt.Sprintf("%s बकाया समय से ऊपर, सबसे पुराना बिल %d दिन लेट%s।", books.INR(p.Overdue), p.MaxLate, lastPaid(l, p)),
				fmt.Sprintf("%s தவணை கடந்தது, பழைய பில் %d நாள் தாமதம்%s.", books.INR(p.Overdue), p.MaxLate, lastPaid(l, p)),
				fmt.Sprintf("%s കാലാവധി കഴിഞ്ഞു, ഏറ്റവും പഴയ ബിൽ %d ദിവസം വൈകി%s.", books.INR(p.Overdue), p.MaxLate, lastPaid(l, p)),
				fmt.Sprintf("%s متأخرة، وأقدم فاتورة متأخرة %d يومًا%s.", books.INR(p.Overdue), p.MaxLate, lastPaid(l, p))),
			Action: &Action{Label: say(l, "Who else to call", "और किसे फ़ोन करें", "வேறு யாரை அழைக்க", "മറ്റാരെ വിളിക്കണം", "بمن أتصل أيضًا"), Kind: "ask", Value: say(l, "Who should I call today?", "आज किसे फ़ोन करूँ?", "இன்னிக்கு யாருக்கு போன் பண்ணனும்?", "ഇന്ന് ആരെയൊക്കെ വിളിക്കണം?", "بمن يجب أن أتصل اليوم؟")}}
		c.Facts = []string{c.Title + ": " + c.Body}
		cards = append(cards, c)
	}
	if spikes, err := books.ExpenseSpikes(ctx, tx, co, today); err == nil && len(spikes) > 0 {
		s := spikes[0]
		c := Card{ID: "spike-" + s.Ledger, Status: "warn", Rank: 55,
			Title: say(l, fmt.Sprintf("%s is %.1f× the usual", s.Ledger, s.Ratio), fmt.Sprintf("%s सामान्य से %.1f गुना", s.Ledger, s.Ratio), fmt.Sprintf("%s வழக்கத்தைவிட %.1f மடங்கு", s.Ledger, s.Ratio), fmt.Sprintf("%s സാധാരണയുടെ %.1f മടങ്ങ്", s.Ledger, s.Ratio), fmt.Sprintf("%s أعلى من المعتاد %.1f مرة", s.Ledger, s.Ratio)),
			Body: say(l,
				fmt.Sprintf("%s in %s, against about %s a month before.", books.INR(s.Recent), s.Month, books.INR(s.Usual)),
				fmt.Sprintf("%s में %s, पहले लगभग %s महीना।", s.Month, books.INR(s.Recent), books.INR(s.Usual)),
				fmt.Sprintf("%s-ல் %s; முன்பு மாதம் சுமார் %s.", s.Month, books.INR(s.Recent), books.INR(s.Usual)),
				fmt.Sprintf("%s-ൽ %s; മുൻപ് മാസം ഏകദേശം %s.", s.Month, books.INR(s.Recent), books.INR(s.Usual)),
				fmt.Sprintf("%s في %s، مقابل نحو %s شهريًا من قبل.", books.INR(s.Recent), s.Month, books.INR(s.Usual))),
			Action: &Action{Label: say(l, "See expenses", "खर्च देखें", "செலவுகளைப் பார்", "ചെലവുകൾ കാണുക", "اعرض المصاريف"), Kind: "ask", Value: say(l, "Expenses last month", "पिछले महीने का खर्च कितना था?", "கடந்த மாதம் செலவு எவ்வளவு?", "കഴിഞ്ഞ മാസത്തെ ചെലവ് എത്ര?", "كم كانت المصاريف الشهر الماضي؟")}}
		c.Facts = []string{c.Title + ": " + c.Body}
		cards = append(cards, c)
	}
	if pcs, err := books.PriceChanges(ctx, tx, co, today); err == nil && len(pcs) > 0 && pcs[0].Pct > 0 {
		p := pcs[0]
		c := Card{ID: "price-" + p.Party + p.Item, Status: "warn", Rank: 50 + p.Pct,
			Title: say(l, fmt.Sprintf("%s raised prices %.0f%%", p.Party, p.Pct), fmt.Sprintf("%s ने दाम %.0f%% बढ़ाए", p.Party, p.Pct), fmt.Sprintf("%s விலையை %.0f%% உயர்த்தியது", p.Party, p.Pct), fmt.Sprintf("%s വില %.0f%% കൂട്ടി", p.Party, p.Pct), fmt.Sprintf("رفع %s الأسعار %.0f%%", p.Party, p.Pct)),
			Body: say(l,
				fmt.Sprintf("%s: %s → %s since %s.", p.Item, books.INR(p.Old), books.INR(p.New), p.Since),
				fmt.Sprintf("%s: %s → %s (%s से)।", p.Item, books.INR(p.Old), books.INR(p.New), p.Since),
				fmt.Sprintf("%s: %s → %s (%s முதல்).", p.Item, books.INR(p.Old), books.INR(p.New), p.Since),
				fmt.Sprintf("%s: %s → %s (%s മുതൽ).", p.Item, books.INR(p.Old), books.INR(p.New), p.Since),
				fmt.Sprintf("%s: %s → %s منذ %s.", p.Item, books.INR(p.Old), books.INR(p.New), p.Since)),
			Action: &Action{Label: say(l, "All price changes", "सभी दाम बदलाव", "எல்லா விலை மாற்றங்கள்", "എല്ലാ വില മാറ്റങ്ങളും", "كل تغييرات الأسعار"), Kind: "ask", Value: say(l, "Is any supplier charging me more?", "कौन सा सप्लायर ज़्यादा दाम ले रहा है?", "எந்த சப்ளையர் விலை ஏற்றினார்?", "ഏതെങ്കിലും സപ്ലയർ വില കൂട്ടിയോ?", "هل رفع أي مورد أسعاره علي؟")}}
		c.Facts = []string{c.Title + ": " + c.Body}
		cards = append(cards, c)
	}
	india := books.RegionOf(ctx, tx, co).India() // the MSME 45-day and ₹10,000 cash rules are Indian tax law
	if old, err := books.PayablesOlderThan(ctx, tx, co, today, 45); india && err == nil && len(old) > 0 {
		var total float64
		for _, o := range old {
			total += o.Amount
		}
		c := Card{ID: "msme", Status: "warn", Rank: 45,
			Title: say(l, fmt.Sprintf("%s of supplier bills are over 45 days old", books.INR(total)), fmt.Sprintf("%s के सप्लायर बिल 45 दिन से पुराने", books.INR(total)), fmt.Sprintf("%s சப்ளையர் பில்கள் 45 நாளுக்கு மேல்", books.INR(total)), fmt.Sprintf("%s സപ്ലയർ ബില്ലുകൾ 45 ദിവസത്തിലധികം പഴയത്", books.INR(total)), fmt.Sprintf("فواتير موردين بقيمة %s أقدم من 45 يومًا", books.INR(total))),
			Body: say(l,
				fmt.Sprintf("%d suppliers, oldest %s (%d days). If any is a micro or small enterprise, paying after 45 days loses the tax deduction (s.43B(h)).", len(old), old[0].Party, old[0].Oldest),
				fmt.Sprintf("%d सप्लायर, सबसे बड़ा %s (%d दिन)। सूक्ष्म या लघु उद्यम को 45 दिन बाद भुगतान पर टैक्स कटौती नहीं मिलती (धारा 43B(h))।", len(old), old[0].Party, old[0].Oldest),
				fmt.Sprintf("%d சப்ளையர்கள், அதிகம் %s (%d நாள்). குறு அல்லது சிறு நிறுவனத்துக்கு 45 நாளுக்குப் பின் செலுத்தினால் வரிக் கழிவு கிடைக்காது (பிரிவு 43B(h)).", len(old), old[0].Party, old[0].Oldest),
				fmt.Sprintf("%d സപ്ലയർമാർ, ഏറ്റവും പഴയത് %s (%d ദിവസം). സൂക്ഷ്മ/ചെറുകിട സ്ഥാപനമാണെങ്കിൽ 45 ദിവസത്തിനു ശേഷം കൊടുത്താൽ നികുതിയിളവ് നഷ്ടമാകും (വകുപ്പ് 43B(h)).", len(old), old[0].Party, old[0].Oldest),
				fmt.Sprintf("%d موردين، أقدمهم %s (%d يومًا). إذا كان أيّهم منشأة صغيرة أو متناهية الصغر، فالدفع بعد 45 يومًا يُفقد الخصم الضريبي (المادة 43B(h)).", len(old), old[0].Party, old[0].Oldest)),
			Action: &Action{Label: say(l, "See the bills", "बिल देखें", "பில்களைப் பார்", "ബില്ലുകൾ കാണുക", "اعرض الفواتير"), Kind: "ask", Value: say(l, "Which supplier bills are over 45 days (MSME)?", "कौन से सप्लायर बिल 45 दिन से पुराने हैं (MSME)?", "45 நாளுக்கு மேல் உள்ள சப்ளையர் பில்கள் (MSME)?", "45 ദിവസത്തിലധികം പഴക്കമുള്ള സപ്ലയർ ബില്ലുകൾ ഏതൊക്കെ (MSME)?", "ما فواتير الموردين التي تجاوزت 45 يومًا (MSME)؟")}}
		c.Facts = []string{c.Title + ": " + c.Body}
		cards = append(cards, c)
	}
	fy := books.Period{From: books.FYStart(today), To: today}
	if cash, err := books.CashPaymentsOver(ctx, tx, co, fy, 10000); india && err == nil && len(cash) > 0 {
		var parts []string
		for i, x := range cash {
			if i == 2 {
				break
			}
			parts = append(parts, books.INR(x.Amount)+" "+strings.ToLower(x.Ledger))
		}
		c := Card{ID: "cash10k", Status: "warn", Rank: 40,
			Title: say(l, fmt.Sprintf("%d cash payments over ₹10,000", len(cash)), fmt.Sprintf("₹10,000 से ऊपर के %d नकद भुगतान", len(cash)), fmt.Sprintf("₹10,000-க்கு மேல் %d ரொக்கப் பணம்", len(cash)), fmt.Sprintf("₹10,000-ൽ കൂടുതലുള്ള %d പണമിടപാടുകൾ", len(cash)), fmt.Sprintf("%d مدفوعات نقدية فوق ₹10,000", len(cash))),
			Body: say(l,
				strings.Join(parts, "; ")+". Cash payments over ₹10,000 to one person in a day aren't tax-deductible (s.40A(3)); pay by bank.",
				strings.Join(parts, "; ")+"। एक दिन में एक व्यक्ति को ₹10,000 से ज़्यादा नकद पर टैक्स कटौती नहीं मिलती (धारा 40A(3)); बैंक से भुगतान करें।",
				strings.Join(parts, "; ")+". ஒருவருக்கு ஒரு நாளில் ₹10,000-க்கு மேல் ரொக்கம் வரிக் கழிவுக்கு ஏற்காது (பிரிவு 40A(3)); வங்கி மூலம் செலுத்துங்கள்.",
				strings.Join(parts, "; ")+". ഒരാൾക്ക് ഒരു ദിവസം ₹10,000-ൽ കൂടുതൽ പണമായി കൊടുത്താൽ നികുതിയിളവ് കിട്ടില്ല (വകുപ്പ് 40A(3)); ബാങ്ക് വഴി കൊടുക്കുക.",
				strings.Join(parts, "; ")+". المدفوعات النقدية فوق ₹10,000 لشخص واحد في اليوم غير قابلة للخصم الضريبي (المادة 40A(3))؛ ادفع عبر البنك."),
			Action: &Action{Label: say(l, "See them", "देखें", "பார்", "കാണുക", "اعرضها"), Kind: "ask", Value: say(l, "Cash payments above 10,000", "₹10,000 से ऊपर के नकद भुगतान", "₹10,000-க்கு மேல் ரொக்கமாக கொடுத்தவை", "₹10,000-ൽ കൂടുതലുള്ള പണമായുള്ള പേയ്മെന്റുകൾ", "المدفوعات النقدية فوق 10,000 روبية")}}
		c.Facts = []string{c.Title + ": " + c.Body}
		cards = append(cards, c)
	}
	if st, err := books.StockSummary(ctx, tx, co, today); err == nil {
		var dead float64
		var item string
		var idle int
		for _, s := range st.Items {
			if s.Status == "dead" && s.ClosingValue > 0 {
				dead += s.ClosingValue
				if item == "" {
					item, idle = s.Item, s.DaysIdle
				}
			}
		}
		if dead > 0 {
			c := Card{ID: "dead", Status: "info", Rank: 30,
				Title:  say(l, books.INR(dead)+" is stuck in stock that isn't selling", books.INR(dead)+" ऐसे स्टॉक में फँसा है जो बिक नहीं रहा", books.INR(dead)+" விற்காத சரக்கில் முடங்கியுள்ளது", books.INR(dead)+" വിറ്റുപോകാത്ത സ്റ്റോക്കിൽ കുടുങ്ങിക്കിടക്കുന്നു", books.INR(dead)+" محتجزة في مخزون لا يُباع"),
				Body:   say(l, "Including "+item+".", "जैसे "+item+"।", item+" உட்பட.", item+" ഉൾപ്പെടെ.", "منها "+item+"."),
				Action: &Action{Label: say(l, "What isn't moving", "क्या नहीं बिक रहा", "எது விற்கவில்லை", "വിറ്റുപോകാത്തവ", "ما الذي لا يُباع"), Kind: "ask", Value: say(l, "What stock isn't moving?", "कौन सा स्टॉक नहीं बिक रहा?", "எந்த சரக்கு விற்காமல் இருக்கு?", "ഏതൊക്കെ സ്റ്റോക്ക് വിറ്റുപോകുന്നില്ല?", "ما المخزون الذي لا يُباع؟")}}
			_ = idle
			c.Facts = []string{c.Title + ". " + c.Body}
			cards = append(cards, c)
		}
	}
	sortCards(cards)
	return cards, nil
}

func sortCards(c []Card) {
	for i := 1; i < len(c); i++ {
		for j := i; j > 0 && c[j].Rank > c[j-1].Rank; j-- {
			c[j], c[j-1] = c[j-1], c[j]
		}
	}
}

func lastPaid(l string, p books.Payer) string {
	if p.LastPaid == "" {
		return ""
	}
	return "; " + say(l, "last paid ", "आख़िरी भुगतान ", "கடைசியாகச் செலுத்தியது ", "അവസാനം പണം തന്നത് ", "آخر دفعة ") + paidWhen(l, p)
}

func paidWhen(l string, p books.Payer) string {
	switch p.DaysSince {
	case 0:
		return say(l, "today", "आज", "இன்று", "ഇന്ന്", "اليوم")
	case 1:
		return say(l, "yesterday", "कल", "நேற்று", "ഇന്നലെ", "أمس")
	}
	return p.LastPaid + say(l, fmt.Sprintf(" (%d days ago)", p.DaysSince), fmt.Sprintf(" (%d दिन पहले)", p.DaysSince), fmt.Sprintf(" (%d நாள் முன்)", p.DaysSince), fmt.Sprintf(" (%d ദിവസം മുൻപ്)", p.DaysSince), fmt.Sprintf(" (قبل %d يومًا)", p.DaysSince))
}

// possessive: "Sharma Traders'" , "Khan Hardware's".
func possessive(name string) string {
	if strings.HasSuffix(name, "s") {
		return name + "'"
	}
	return name + "'s"
}

// runInsight answers one of the insight questions.
func (a *Assistant) runInsight(ctx context.Context, r Request, kind, l string) (Answer, error) {
	var ans Answer
	today := r.Today
	err := a.DB(ctx, func(tx pgx.Tx) error {
		co := r.CompanyGUID
		if !books.RegionOf(ctx, tx, co).India() && (kind == "cash_10k" || kind == "msme") {
			kind = "not_india"
		}
		switch kind {
		case "not_india":
			ans.Headline, ans.Status = say(l, "That rule is Indian tax law; it doesn't apply to this UAE company.",
				"यह नियम भारतीय कर कानून का है; यह UAE कंपनी पर लागू नहीं होता।",
				"இது இந்திய வரிச் சட்ட விதி; இந்த UAE நிறுவனத்துக்குப் பொருந்தாது.",
				"ഇത് ഇന്ത്യൻ നികുതി നിയമമാണ്; ഈ UAE സ്ഥാപനത്തിന് ബാധകമല്ല.",
				"هذه القاعدة من قانون الضرائب الهندي ولا تنطبق على هذه الشركة الإماراتية."), "good"
			ans.Points = []string{say(l, "For UAE VAT, ask \"How much VAT is due this quarter?\"", "UAE VAT के लिए पूछें: \"How much VAT is due this quarter?\"",
				"UAE VAT-க்கு கேளுங்கள்: \"How much VAT is due this quarter?\"", "UAE VAT-ന് ചോദിക്കൂ: \"How much VAT is due this quarter?\"", "لضريبة القيمة المضافة اسأل: \"كم ضريبة القيمة المضافة المستحقة هذا الربع؟\"")}
		case "attention":
			cards, err := briefingCards(ctx, tx, co, today, l)
			if err != nil {
				return err
			}
			bad := 0
			for _, c := range cards {
				if c.Status == "bad" {
					bad++
				}
			}
			ans.Headline = say(l, fmt.Sprintf("%d things need your attention today", min(len(cards), 5)), fmt.Sprintf("आज %d बातों पर ध्यान दें", min(len(cards), 5)), fmt.Sprintf("இன்று கவனிக்க வேண்டியவை %d", min(len(cards), 5)), fmt.Sprintf("ഇന്ന് ശ്രദ്ധിക്കേണ്ട %d കാര്യങ്ങൾ", min(len(cards), 5)), fmt.Sprintf("%d أمور تحتاج انتباهك اليوم", min(len(cards), 5)))
			ans.Status = map[bool]string{true: "bad", false: "watch"}[bad > 0]
			for i, c := range cards {
				if i == 5 {
					break
				}
				ans.Points = append(ans.Points, c.Facts...)
				if c.Action != nil && len(ans.Actions) < 3 {
					ans.Actions = append(ans.Actions, *c.Action)
				}
			}
			ans.Sources = []books.Source{{Report: "Briefing", Detail: "bounced cheques, duplicate payments, cash forecast, overdue customers, expenses, supplier prices, MSME dues, cash payments, stock", Vouchers: 0}}
		case "call_list":
			ps, err := books.Payers(ctx, tx, co, today)
			if err != nil {
				return err
			}
			t := &Table{Columns: []string{"Customer", "Overdue", "Days late", "Last paid", "Total due"}, Numeric: []bool{false, true, true, false, true}}
			var total float64
			for _, p := range ps {
				if p.Overdue <= 0 || len(t.Rows) == 8 {
					continue
				}
				total += p.Overdue
				t.Rows = append(t.Rows, []string{p.Party, books.INR(p.Overdue), fmt.Sprint(p.MaxLate), p.LastPaid, books.INR(p.Outstanding)})
				t.Links = append(t.Links, p.Party)
			}
			if len(t.Rows) == 0 {
				ans.Headline = say(l, "Nobody is overdue. No calls needed today.", "किसी का भुगतान लेट नहीं है। आज कॉल की ज़रूरत नहीं।", "யாரும் தாமதிக்கவில்லை. இன்று அழைக்கத் தேவையில்லை.", "ആരുടെയും കാലാവധി കഴിഞ്ഞിട്ടില്ല. ഇന്ന് വിളിക്കേണ്ടതില്ല.", "لا أحد متأخر. لا حاجة لاتصالات اليوم.")
				ans.Status = "good"
				break
			}
			first := ps[0]
			ans.Headline = say(l, fmt.Sprintf("Call %s first: %s overdue", first.Party, books.INR(first.Overdue)),
				fmt.Sprintf("पहले %s को फ़ोन करें: %s बकाया", first.Party, books.INR(first.Overdue)),
				fmt.Sprintf("முதலில் %s-க்கு அழையுங்கள்: %s நிலுவை", first.Party, books.INR(first.Overdue)),
				fmt.Sprintf("ആദ്യം %s-നെ വിളിക്കുക: %s കുടിശ്ശിക", first.Party, books.INR(first.Overdue)),
				fmt.Sprintf("اتصل بـ %s أولًا: %s متأخرة", first.Party, books.INR(first.Overdue)))
			ans.Status = "watch"
			ans.Points = []string{
				say(l, fmt.Sprintf("%d customers owe %s past the due date.", len(t.Rows), books.INR(total)), fmt.Sprintf("%d ग्राहकों पर %s समय से ऊपर बकाया।", len(t.Rows), books.INR(total)), fmt.Sprintf("%d வாடிக்கையாளர்கள் %s தவணை கடந்து தர வேண்டும்.", len(t.Rows), books.INR(total)), fmt.Sprintf("%d ഉപഭോക്താക്കൾ കാലാവധി കഴിഞ്ഞ %s തരാനുണ്ട്.", len(t.Rows), books.INR(total)), fmt.Sprintf("%d عملاء عليهم %s تجاوزت موعد استحقاقها.", len(t.Rows), books.INR(total))),
				say(l, "Ranked by amount overdue and how late it is.", "बकाया रकम और देरी के हिसाब से क्रम।", "நிலுவைத் தொகை, தாமதம் அடிப்படையில் வரிசை.", "കുടിശ്ശിക തുകയും വൈകിയ ദിവസങ്ങളും അനുസരിച്ച് ക്രമം.", "مرتبة حسب المبلغ المتأخر ومدة التأخير."),
			}
			ans.Table = t
			ans.Actions = []Action{{Label: say(l, "Send WhatsApp reminders", "WhatsApp रिमाइंडर भेजें", "WhatsApp நினைவூட்டல் அனுப்பு", "WhatsApp ഓർമ്മപ്പെടുത്തൽ അയയ്ക്കുക", "أرسل تذكيرات WhatsApp"), Kind: "navigate", Value: "reminders"}}
		case "duplicates":
			dups, err := books.DuplicatePayments(ctx, tx, co, books.FYStart(today), today)
			if err != nil {
				return err
			}
			if len(dups) == 0 {
				ans.Headline, ans.Status = say(l, "No duplicate payments found this year.", "इस साल कोई दोहरा भुगतान नहीं मिला।", "இந்த ஆண்டு இரட்டைப் பணம் எதுவும் இல்லை.", "ഈ വർഷം ഇരട്ട പേയ്മെന്റുകൾ ഒന്നുമില്ല.", "لم نجد دفعات مكررة هذا العام."), "good"
				break
			}
			var sum float64
			t := &Table{Columns: []string{"Party", "Amount", "First", "Again"}, Numeric: []bool{false, true, false, false}}
			for _, d := range dups {
				sum += d.Amount
				t.Rows = append(t.Rows, []string{d.Party, books.INR(d.Amount), d.Dates[0], d.Dates[1]})
				t.Links = append(t.Links, d.Party)
			}
			ans.Headline = say(l, fmt.Sprintf("%s may have been paid twice", books.INR(sum)), fmt.Sprintf("%s शायद दो बार चुकाए गए", books.INR(sum)), fmt.Sprintf("%s இரண்டு முறை செலுத்தப்பட்டிருக்கலாம்", books.INR(sum)), fmt.Sprintf("%s രണ്ടു തവണ കൊടുത്തിരിക്കാം", books.INR(sum)), fmt.Sprintf("ربما دُفع %s مرتين", books.INR(sum)))
			ans.Status = "bad"
			ans.Points = []string{say(l, "Same supplier, same amount, within a week.", "वही सप्लायर, वही रकम, एक हफ़्ते के अंदर।", "அதே சப்ளையர், அதே தொகை, ஒரு வாரத்துக்குள்.", "ഒരേ സപ്ലയർ, ഒരേ തുക, ഒരാഴ്ചയ്ക്കുള്ളിൽ.", "المورد نفسه والمبلغ نفسه خلال أسبوع."),
				say(l, "Ask for a refund or adjust it against the next bill.", "वापसी माँगें या अगले बिल में समायोजित कराएँ।", "திருப்பித் தரவோ அடுத்த பில்லில் கழிக்கவோ கேளுங்கள்.", "തിരികെ ചോദിക്കുക അല്ലെങ്കിൽ അടുത്ത ബില്ലിൽ കുറയ്ക്കാൻ പറയുക.", "اطلب الاسترداد أو خصمه من الفاتورة القادمة.")}
			ans.Table = t
		case "price_rise":
			pcs, err := books.PriceChanges(ctx, tx, co, today)
			if err != nil {
				return err
			}
			if len(pcs) == 0 || pcs[0].Pct <= 0 {
				ans.Headline, ans.Status = say(l, "No supplier has raised prices in the last 60 days.", "पिछले 60 दिनों में किसी सप्लायर ने दाम नहीं बढ़ाए।", "கடந்த 60 நாளில் எந்த சப்ளையரும் விலை ஏற்றவில்லை.", "കഴിഞ്ഞ 60 ദിവസത്തിൽ ഒരു സപ്ലയറും വില കൂട്ടിയിട്ടില്ല.", "لم يرفع أي مورد أسعاره في آخر 60 يومًا."), "good"
				break
			}
			t := &Table{Columns: []string{"Supplier", "Item", "Before", "Now", "Change"}, Numeric: []bool{false, false, true, true, true}}
			for _, p := range pcs {
				t.Rows = append(t.Rows, []string{p.Party, p.Item, books.INR(p.Old), books.INR(p.New), fmt.Sprintf("%+.1f%%", p.Pct)})
				t.Links = append(t.Links, p.Party)
			}
			p := pcs[0]
			ans.Headline = say(l, fmt.Sprintf("%s raised %s by %.0f%%", p.Party, p.Item, p.Pct), fmt.Sprintf("%s ने %s के दाम %.0f%% बढ़ाए", p.Party, p.Item, p.Pct), fmt.Sprintf("%s, %s விலையை %.0f%% உயர்த்தியது", p.Party, p.Item, p.Pct), fmt.Sprintf("%s, %s-ന്റെ വില %.0f%% കൂട്ടി", p.Party, p.Item, p.Pct), fmt.Sprintf("رفع %s سعر %s بنسبة %.0f%%", p.Party, p.Item, p.Pct))
			ans.Status = "watch"
			ans.Points = []string{say(l, fmt.Sprintf("%s → %s per unit since %s.", books.INR(p.Old), books.INR(p.New), p.Since), fmt.Sprintf("%s से प्रति यूनिट %s → %s।", p.Since, books.INR(p.Old), books.INR(p.New)), fmt.Sprintf("%s முதல் ஒரு யூனிட் %s → %s.", p.Since, books.INR(p.Old), books.INR(p.New)), fmt.Sprintf("%s മുതൽ യൂണിറ്റിന് %s → %s.", p.Since, books.INR(p.Old), books.INR(p.New)), fmt.Sprintf("للوحدة %s ← %s منذ %s.", books.INR(p.New), books.INR(p.Old), p.Since)),
				say(l, "Rates compared: last 60 days against earlier this year.", "पिछले 60 दिन बनाम इस साल पहले के दाम।", "கடந்த 60 நாள் விலை, இந்த ஆண்டின் முந்தைய விலையுடன் ஒப்பீடு.", "കഴിഞ്ഞ 60 ദിവസത്തെ വില ഈ വർഷം മുൻപുള്ളതുമായി താരതമ്യം.", "مقارنة الأسعار: آخر 60 يومًا مقابل ما قبلها هذا العام.")}
			ans.Table = t
		case "slow_payers":
			ps, err := books.Payers(ctx, tx, co, today)
			if err != nil {
				return err
			}
			t := &Table{Columns: []string{"Customer", "Unpaid bills' age now", "90 days ago", "Last paid", "Outstanding"}, Numeric: []bool{false, true, true, false, true}}
			var worst *books.Payer
			for i, p := range ps {
				if p.AvgAgeThen == 0 || p.AvgAge-p.AvgAgeThen < 10 {
					continue
				}
				if worst == nil || p.AvgAge-p.AvgAgeThen > worst.AvgAge-worst.AvgAgeThen {
					worst = &ps[i]
				}
				t.Rows = append(t.Rows, []string{p.Party, fmt.Sprintf("%d days", p.AvgAge), fmt.Sprintf("%d days", p.AvgAgeThen), p.LastPaid, books.INR(p.Outstanding)})
				t.Links = append(t.Links, p.Party)
			}
			if worst == nil {
				ans.Headline, ans.Status = say(l, "Nobody is paying noticeably slower than three months ago.", "तीन महीने पहले के मुकाबले कोई काफ़ी धीमा भुगतान नहीं कर रहा।", "மூன்று மாதம் முன்பை விட யாரும் கணிசமாகத் தாமதிக்கவில்லை.", "മൂന്നു മാസം മുൻപത്തേക്കാൾ ആരും കാര്യമായി വൈകി പണം തരുന്നില്ല.", "لا أحد يدفع أبطأ بشكل ملحوظ مما كان قبل ثلاثة أشهر."), "good"
				break
			}
			ans.Headline = say(l, fmt.Sprintf("%s is paying much slower", worst.Party), fmt.Sprintf("%s बहुत धीरे भुगतान कर रहे हैं", worst.Party), fmt.Sprintf("%s மிகவும் தாமதமாகச் செலுத்துகிறார்கள்", worst.Party), fmt.Sprintf("%s വളരെ വൈകിയാണ് പണം തരുന്നത്", worst.Party), fmt.Sprintf("%s يدفع أبطأ بكثير", worst.Party))
			ans.Status = "bad"
			ans.Points = []string{say(l, fmt.Sprintf("Their unpaid bills average %d days old, up from %d days three months ago%s.", worst.AvgAge, worst.AvgAgeThen, lastPaid(l, *worst)),
				fmt.Sprintf("उनके बकाया बिल औसतन %d दिन पुराने, तीन महीने पहले %d दिन थे%s।", worst.AvgAge, worst.AvgAgeThen, lastPaid(l, *worst)),
				fmt.Sprintf("அவர்களின் நிலுவை பில்கள் சராசரி %d நாள் பழையவை; மூன்று மாதம் முன் %d நாள்%s.", worst.AvgAge, worst.AvgAgeThen, lastPaid(l, *worst)),
				fmt.Sprintf("അവരുടെ കുടിശ്ശിക ബില്ലുകൾക്ക് ശരാശരി %d ദിവസം പഴക്കം; മൂന്നു മാസം മുൻപ് %d ദിവസം%s.", worst.AvgAge, worst.AvgAgeThen, lastPaid(l, *worst)),
				fmt.Sprintf("متوسط عمر فواتيرهم غير المدفوعة %d يومًا، بعد أن كان %d يومًا قبل ثلاثة أشهر%s.", worst.AvgAge, worst.AvgAgeThen, lastPaid(l, *worst)))}
			ans.Table = t
			ans.Actions = []Action{{Label: say(l, "Send reminders", "रिमाइंडर भेजें", "நினைவூட்டல் அனுப்பு", "ഓർമ്മപ്പെടുത്തലുകൾ അയയ്ക്കുക", "أرسل التذكيرات"), Kind: "navigate", Value: "reminders"}}
		case "msme":
			old, err := books.PayablesOlderThan(ctx, tx, co, today, 45)
			if err != nil {
				return err
			}
			if len(old) == 0 {
				ans.Headline, ans.Status = say(l, "No supplier bill is older than 45 days.", "कोई सप्लायर बिल 45 दिन से पुराना नहीं।", "45 நாளுக்கு மேல் பழைய சப்ளையர் பில் எதுவும் இல்லை.", "45 ദിവസത്തിലധികം പഴയ സപ്ലയർ ബില്ലുകൾ ഇല്ല.", "لا توجد فاتورة مورد أقدم من 45 يومًا."), "good"
				break
			}
			var total float64
			t := &Table{Columns: []string{"Supplier", "Over 45 days", "Bills", "Oldest (days)"}, Numeric: []bool{false, true, true, true}}
			for _, o := range old {
				total += o.Amount
				t.Rows = append(t.Rows, []string{o.Party, books.INR(o.Amount), fmt.Sprint(o.Bills), fmt.Sprint(o.Oldest)})
				t.Links = append(t.Links, o.Party)
			}
			ans.Headline = say(l, fmt.Sprintf("%s of supplier bills are over 45 days old", books.INR(total)), fmt.Sprintf("%s के सप्लायर बिल 45 दिन से पुराने", books.INR(total)), fmt.Sprintf("%s சப்ளையர் பில்கள் 45 நாளுக்கு மேல் பழையவை", books.INR(total)), fmt.Sprintf("%s സപ്ലയർ ബില്ലുകൾ 45 ദിവസത്തിലധികം പഴയത്", books.INR(total)), fmt.Sprintf("فواتير موردين بقيمة %s أقدم من 45 يومًا", books.INR(total)))
			ans.Status = "watch"
			ans.Points = []string{
				say(l, "For micro and small enterprises (MSME), pay within 45 days or the expense isn't deductible until the year you pay (s.43B(h)).", "सूक्ष्म और लघु उद्यमों (MSME) को 45 दिन में भुगतान करें, वरना खर्च की कटौती भुगतान वाले साल में ही मिलेगी (धारा 43B(h))।", "குறு, சிறு நிறுவனங்களுக்கு (MSME) 45 நாளுக்குள் செலுத்துங்கள்; இல்லையெனில் செலுத்தும் ஆண்டில்தான் வரிக் கழிவு (பிரிவு 43B(h)).", "സൂക്ഷ്മ, ചെറുകിട സ്ഥാപനങ്ങൾക്ക് (MSME) 45 ദിവസത്തിനകം കൊടുക്കുക; അല്ലെങ്കിൽ കൊടുക്കുന്ന വർഷം മാത്രമേ ചെലവിന് ഇളവ് കിട്ടൂ (വകുപ്പ് 43B(h)).", "ادفع للمنشآت الصغيرة ومتناهية الصغر (MSME) خلال 45 يومًا، وإلا لا يُخصم المصروف إلا في سنة الدفع (المادة 43B(h))."),
				say(l, "Check which of these suppliers are MSME-registered.", "देखें इनमें से कौन MSME पंजीकृत हैं।", "இவர்களில் யார் MSME பதிவு பெற்றவர்கள் என்று பாருங்கள்.", "ഇവരിൽ ആരൊക്കെ MSME രജിസ്ട്രേഷൻ ഉള്ളവരാണെന്ന് പരിശോധിക്കുക.", "تحقّق مِن أيّ هؤلاء الموردين مسجّل كمنشأة MSME."),
			}
			ans.Table = t
		case "cash_10k":
			cash, err := books.CashPaymentsOver(ctx, tx, co, books.Period{From: books.FYStart(today), To: today}, 10000)
			if err != nil {
				return err
			}
			if len(cash) == 0 {
				ans.Headline, ans.Status = say(l, "No cash payment over ₹10,000 this year.", "इस साल ₹10,000 से ऊपर कोई नकद भुगतान नहीं।", "இந்த ஆண்டு ₹10,000-க்கு மேல் ரொக்கப் பணம் இல்லை.", "ഈ വർഷം ₹10,000-ൽ കൂടുതൽ പണമായി കൊടുത്തിട്ടില്ല.", "لا مدفوعات نقدية فوق ₹10,000 هذا العام."), "good"
				break
			}
			var total float64
			t := &Table{Columns: []string{"Date", "For", "Narration", "Amount"}, Numeric: []bool{false, false, false, true}}
			for _, c := range cash {
				total += c.Amount
				t.Rows = append(t.Rows, []string{c.Date, c.Ledger, c.Narration, books.INR(c.Amount)})
				t.Links = append(t.Links, c.Ledger)
			}
			ans.Headline = say(l, fmt.Sprintf("%d cash payments over ₹10,000 (%s)", len(cash), books.INR(total)), fmt.Sprintf("₹10,000 से ऊपर %d नकद भुगतान (%s)", len(cash), books.INR(total)), fmt.Sprintf("₹10,000-க்கு மேல் %d ரொக்கப் பணம் (%s)", len(cash), books.INR(total)), fmt.Sprintf("₹10,000-ൽ കൂടുതലുള്ള %d പണമിടപാടുകൾ (%s)", len(cash), books.INR(total)), fmt.Sprintf("%d مدفوعات نقدية فوق ₹10,000 (%s)", len(cash), books.INR(total)))
			ans.Status = "watch"
			ans.Points = []string{say(l, "Over ₹10,000 in cash to one person in a day isn't tax-deductible (s.40A(3)). Pay by bank or UPI.", "एक दिन में एक व्यक्ति को ₹10,000 से ज़्यादा नकद पर टैक्स कटौती नहीं (धारा 40A(3))। बैंक या UPI से भुगतान करें।", "ஒருவருக்கு ஒரு நாளில் ₹10,000-க்கு மேல் ரொக்கம் வரிக் கழிவுக்கு ஏற்காது (பிரிவு 40A(3)). வங்கி அல்லது UPI மூலம் செலுத்துங்கள்.", "ഒരാൾക്ക് ഒരു ദിവസം ₹10,000-ൽ കൂടുതൽ പണമായി കൊടുത്താൽ നികുതിയിളവ് കിട്ടില്ല (വകുപ്പ് 40A(3)). ബാങ്ക് അല്ലെങ്കിൽ UPI വഴി കൊടുക്കുക.", "الدفع النقدي فوق ₹10,000 لشخص واحد في اليوم غير قابل للخصم الضريبي (المادة 40A(3)). ادفع عبر البنك أو UPI.")}
			ans.Table = t
		case "dead_stock":
			st, err := books.StockSummary(ctx, tx, co, today)
			if err != nil {
				return err
			}
			t := &Table{Columns: []string{"Item", "In stock", "Value", "Last sold", "Days idle"}, Numeric: []bool{false, true, true, false, true}}
			var tied float64
			for _, s := range st.Items {
				if s.Status == "moving" || s.ClosingValue <= 0 {
					continue
				}
				tied += s.ClosingValue
				last := s.LastSale
				if last == "" {
					last = say(l, "never", "कभी नहीं", "இல்லை", "ഒരിക്കലുമില്ല", "أبدًا")
				}
				t.Rows = append(t.Rows, []string{s.Item, fmt.Sprint(s.ClosingQty), books.INR(s.ClosingValue), last, fmt.Sprint(s.DaysIdle)})
			}
			if len(t.Rows) == 0 {
				ans.Headline, ans.Status = say(l, "All stock is moving.", "सारा स्टॉक बिक रहा है।", "எல்லா சரக்கும் விற்பனையாகிறது.", "എല്ലാ സ്റ്റോക്കും വിറ്റുപോകുന്നുണ്ട്.", "كل المخزون يُباع."), "good"
				break
			}
			ans.Headline = say(l, books.INR(tied)+" is tied up in stock that isn't selling", books.INR(tied)+" ऐसे स्टॉक में फँसा है जो बिक नहीं रहा", books.INR(tied)+" விற்காத சரக்கில் முடங்கியுள்ளது", books.INR(tied)+" വിറ്റുപോകാത്ത സ്റ്റോക്കിൽ കുടുങ്ങിക്കിടക്കുന്നു", books.INR(tied)+" محتجزة في مخزون لا يُباع")
			ans.Status = "watch"
			ans.Points = []string{say(l, "Consider a discount, returning it to the supplier, or stopping reorders.", "छूट देकर बेचें, सप्लायर को लौटाएँ, या दोबारा ऑर्डर बंद करें।", "தள்ளுபடியில் விற்கலாம், சப்ளையரிடம் திருப்பலாம், அல்லது மீண்டும் ஆர்டர் செய்வதை நிறுத்தலாம்.", "ഡിസ്കൗണ്ടിൽ വിൽക്കുക, സപ്ലയർക്ക് തിരികെ നൽകുക, അല്ലെങ്കിൽ വീണ്ടും ഓർഡർ ചെയ്യുന്നത് നിർത്തുക.", "فكّر في خصم، أو إرجاعه للمورد، أو إيقاف إعادة الطلب.")}
			ans.Table = t
		case "afford":
			fc, err := books.CashForecast(ctx, tx, co, today, books.WhatIf{}, l)
			if err != nil {
				return err
			}
			var out4 float64
			for i, w := range fc.Weeks {
				if i == 4 {
					break
				}
				out4 += w.Expenses + w.GST + w.SupplierPay + w.NewPurchases
			}
			if fc.MinClosing > fc.Opening { // never dips below today's balance
				fc.MinClosing, fc.MinWeek = fc.Opening, say(l, "today", "आज", "இன்று", "ഇന്ന്", "اليوم")
			}
			ok := fc.MinClosing >= 0
			ans.Status = map[bool]string{true: "good", false: "bad"}[ok]
			if ok {
				ans.Headline = say(l, "Yes. Cash covers salaries, GST and bills for the next 13 weeks", "हाँ। अगले 13 हफ़्ते वेतन, GST और बिलों के लिए कैश काफ़ी है", "ஆம். அடுத்த 13 வாரம் சம்பளம், GST, பில்களுக்குப் பணம் போதும்", "അതെ. അടുത്ത 13 ആഴ്ച ശമ്പളം, GST, ബില്ലുകൾ എന്നിവയ്ക്ക് പണം തികയും", "نعم. النقد يغطي الرواتب وGST والفواتير خلال الأسابيع الـ13 القادمة")
			} else {
				ans.Headline = say(l, "Not without collections: cash goes negative in the week of "+fc.MinWeek, "वसूली के बिना नहीं: "+fc.MinWeek+" वाले हफ़्ते में कैश माइनस में", "வசூல் இல்லாமல் முடியாது: "+fc.MinWeek+" வாரத்தில் பணம் குறைவு", "പിരിവില്ലാതെ കഴിയില്ല: "+fc.MinWeek+" ആഴ്ചയിൽ പണം നെഗറ്റീവ് ആകും", "ليس دون تحصيل: يصبح النقد سالبًا في أسبوع "+fc.MinWeek)
			}
			ans.Points = []string{
				say(l, fmt.Sprintf("Bank today %s; about %s goes out in the next 4 weeks.", books.INR(fc.Opening), books.INR(out4)), fmt.Sprintf("आज बैंक में %s; अगले 4 हफ़्तों में लगभग %s जाएगा।", books.INR(fc.Opening), books.INR(out4)), fmt.Sprintf("இன்று வங்கியில் %s; அடுத்த 4 வாரத்தில் சுமார் %s வெளியே போகும்.", books.INR(fc.Opening), books.INR(out4)), fmt.Sprintf("ഇന്ന് ബാങ്കിൽ %s; അടുത്ത 4 ആഴ്ചയിൽ ഏകദേശം %s പുറത്തേക്ക് പോകും.", books.INR(fc.Opening), books.INR(out4)), fmt.Sprintf("في البنك اليوم %s؛ يخرج نحو %s خلال الأسابيع الأربعة القادمة.", books.INR(fc.Opening), books.INR(out4))),
				say(l, fmt.Sprintf("Lowest balance in the next 13 weeks: %s (%s).", books.INR(fc.MinClosing), fc.MinWeek), fmt.Sprintf("अगले 13 हफ़्तों में सबसे कम बैलेंस: %s (%s)।", books.INR(fc.MinClosing), fc.MinWeek), fmt.Sprintf("அடுத்த 13 வாரங்களில் குறைந்தபட்ச இருப்பு: %s (%s).", books.INR(fc.MinClosing), fc.MinWeek), fmt.Sprintf("അടുത്ത 13 ആഴ്ചയിലെ ഏറ്റവും കുറഞ്ഞ ബാലൻസ്: %s (%s).", books.INR(fc.MinClosing), fc.MinWeek), fmt.Sprintf("أدنى رصيد خلال الأسابيع الـ13 القادمة: %s (%s).", books.INR(fc.MinClosing), fc.MinWeek)),
			}
			ch := &Chart{Kind: "line", Series: []Series{{Name: say(l, "Bank balance", "बैंक बैलेंस", "வங்கி இருப்பு", "ബാങ്ക് ബാലൻസ്", "رصيد البنك")}}}
			for _, w := range fc.Weeks {
				ch.Labels = append(ch.Labels, w.Start)
				ch.Series[0].Values = append(ch.Series[0].Values, math.Round(w.Closing))
			}
			ans.Chart = ch
			ans.Actions = []Action{{Label: say(l, "Try a what-if", "What-if आज़माएँ", "What-if முயற்சி", "What-if പരീക്ഷിക്കുക", "جرّب سيناريو ماذا لو"), Kind: "navigate", Value: "cfo"}}
			ans.Sources = []books.Source{fc.Source}
		}
		return nil
	})
	if err != nil {
		return ans, err
	}
	if len(ans.Sources) == 0 {
		ans.Sources = []books.Source{{Report: "Books", Detail: "synced Tally vouchers", Vouchers: 0}}
	}
	ans.Text = joinCard(ans)
	ans.FollowUps = followUps(kind, l)
	return ans, nil
}

// joinCard writes a card answer as plain text, for WhatsApp, history and MCP.
func joinCard(a Answer) string {
	t := a.Headline
	for _, p := range a.Points {
		t += "\n• " + p
	}
	return t
}
