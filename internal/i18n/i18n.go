// Package i18n holds server-generated sentences in English, Hindi, Tamil, Malayalam and Arabic.
// Templates use fmt verbs; arguments (amounts, names, days) are filled in as-is.
package i18n

import "fmt"

var cat = map[string][3]string{ // en, hi, ta
	// --- CFO desk: health checks ---
	"chk.runway":      {"Cash runway", "कैश रनवे", "பண இருப்பு காலம்"},
	"chk.runway.val":  {"%.1f months", "%.1f महीने", "%.1f மாதங்கள்"},
	"chk.runway.det":  {"%s in bank and cash against about %s going out per month.", "बैंक और कैश में %s, जबकि हर महीने लगभग %s बाहर जाता है।", "வங்கி மற்றும் ரொக்கத்தில் %s உள்ளது; மாதம் சுமார் %s வெளியே செல்கிறது."},
	"chk.oldrecv":     {"Old receivables", "पुराना बकाया", "பழைய நிலுவை"},
	"chk.oldrecv.val": {"%.0f%% over 60 days", "%.0f%% 60 दिन से ज़्यादा", "%.0f%% 60 நாட்களுக்கு மேல்"},
	"chk.oldrecv.det": {"%s of %s owed by customers is more than 60 days old.", "ग्राहकों के %s बकाये में से %s 60 दिन से पुराना है।", "வாடிக்கையாளர்களின் %s நிலுவையில் %s 60 நாட்களுக்கு மேல் பழையது."},
	"chk.dso":         {"Collection speed (DSO)", "वसूली की रफ़्तार (DSO)", "வசூல் வேகம் (DSO)"},
	"chk.dso.val":     {"%.0f days", "%.0f दिन", "%.0f நாட்கள்"},
	"chk.dso.det":     {"Customers take about %.0f days to pay; suppliers are paid in about %.0f days.", "ग्राहक लगभग %.0f दिन में भुगतान करते हैं; सप्लायर्स को लगभग %.0f दिन में भुगतान होता है।", "வாடிக்கையாளர்கள் சுமார் %.0f நாட்களில் செலுத்துகிறார்கள்; சப்ளையர்களுக்கு சுமார் %.0f நாட்களில் செலுத்தப்படுகிறது."},
	"chk.conc":        {"Customer concentration", "ग्राहक निर्भरता", "வாடிக்கையாளர் சார்பு"},
	"chk.conc.val":    {"%.0f%% from %s", "%.0f%% %s से", "%.0f%% %s இடமிருந்து"},
	"chk.conc.det":    {"Share of this year's billing from your largest customer.", "इस साल की बिलिंग में सबसे बड़े ग्राहक का हिस्सा।", "இந்த ஆண்டு பில்லிங்கில் மிகப் பெரிய வாடிக்கையாளரின் பங்கு."},
	"chk.margin":      {"Net margin", "शुद्ध मार्जिन", "நிகர லாப விகிதம்"},
	"chk.margin.det":  {"This financial year, before stock adjustment and depreciation.", "इस वित्त वर्ष में, स्टॉक समायोजन और मूल्यह्रास से पहले।", "இந்த நிதியாண்டில், இருப்பு சரிசெய்தல் மற்றும் தேய்மானத்திற்கு முன்."},
	"chk.low":         {"13-week cash low point", "13 हफ़्तों का न्यूनतम कैश", "13 வார குறைந்தபட்ச பண இருப்பு"},
	"chk.low.det":     {"Lowest projected balance, in the week of %s.", "अनुमानित सबसे कम बैलेंस, %s वाले हफ़्ते में।", "கணிக்கப்பட்ட குறைந்தபட்ச இருப்பு, %s வாரத்தில்."},
	"chk.dead":        {"Dead stock", "डेड स्टॉक", "விற்காத சரக்கு"},
	"chk.dead.val":    {"%.0f%% of stock", "स्टॉक का %.0f%%", "சரக்கின் %.0f%%"},
	"chk.dead.det":    {"%s of stock hasn't sold in 60+ days.", "%s का स्टॉक 60+ दिन से नहीं बिका।", "%s மதிப்புள்ள சரக்கு 60+ நாட்களாக விற்கவில்லை."},
	// --- CFO desk: actions ---
	"act.chase":     {"Chase %s", "%s से वसूली करें", "%s இடம் வசூல் செய்யுங்கள்"},
	"act.chase.det": {"%s is more than 30 days old (oldest bill %d days).", "%s 30 दिन से पुराना है (सबसे पुराना बिल %d दिन)।", "%s 30 நாட்களுக்கு மேல் பழையது (பழைய பில் %d நாட்கள்)."},
	"act.pay":       {"Pay %s", "%s को भुगतान करें", "%s க்கு செலுத்துங்கள்"},
	"act.pay.det":   {"Oldest bill is %d days old; %s due. Paying protects the relationship and credit terms.", "सबसे पुराना बिल %d दिन का है; %s बकाया। भुगतान से रिश्ता और क्रेडिट शर्तें बनी रहती हैं।", "பழைய பில் %d நாட்கள்; %s செலுத்த வேண்டியது. செலுத்தினால் உறவும் கடன் நிபந்தனைகளும் பாதுகாக்கப்படும்."},
	"act.prep":      {"Prepare for this week's fixed payments", "इस हफ़्ते के तय भुगतानों की तैयारी करें", "இந்த வார நிலையான செலவுகளுக்குத் தயாராகுங்கள்"},
	"act.prep.det":  {"%s of salaries, rent and GST fall due this week.", "इस हफ़्ते वेतन, किराया और GST के %s देने हैं।", "இந்த வாரம் சம்பளம், வாடகை, GST என %s செலுத்த வேண்டும்."},
	"act.stock":     {"Clear dead stock: %s", "डेड स्टॉक निकालें: %s", "விற்காத சரக்கை விற்றுத் தீர்க்கவும்: %s"},
	"act.stock.det": {"%.0f units (%s) unsold for 60+ days.", "%.0f यूनिट (%s) 60+ दिन से नहीं बिके।", "%.0f அலகுகள் (%s) 60+ நாட்களாக விற்கவில்லை."},
	// --- forecast assumptions ---
	"asm.dso":     {"Customers pay %.0f days after the bill (current DSO); overdue bills are collected over the next 2 weeks.", "ग्राहक बिल के %.0f दिन बाद भुगतान करते हैं (मौजूदा DSO); ओवरड्यू बिल अगले 2 हफ़्तों में वसूल होते हैं।", "வாடிக்கையாளர்கள் பில்லுக்குப் பிறகு %.0f நாட்களில் செலுத்துகிறார்கள் (தற்போதைய DSO); தாமதமான பில்கள் அடுத்த 2 வாரங்களில் வசூலாகும்."},
	"asm.dpo":     {"Suppliers are paid %.0f days after the bill (current DPO).", "सप्लायर्स को बिल के %.0f दिन बाद भुगतान होता है (मौजूदा DPO)।", "சப்ளையர்களுக்கு பில்லுக்குப் பிறகு %.0f நாட்களில் செலுத்தப்படுகிறது (தற்போதைய DPO)."},
	"asm.run":     {"New sales continue at %s/week and new purchases at %s/week (last 12 weeks, incl. GST).", "नई बिक्री %s/हफ़्ता और नई खरीद %s/हफ़्ता की दर से जारी (पिछले 12 हफ़्ते, GST सहित)।", "புதிய விற்பனை வாரம் %s, புதிய கொள்முதல் வாரம் %s என தொடரும் (கடந்த 12 வாரங்கள், GST உட்பட)."},
	"asm.exp":     {"Recurring expenses repeat at the last 3 months' average on their usual day; GST of about %s is paid on the 20th.", "नियमित ख़र्च पिछले 3 महीनों के औसत से अपनी सामान्य तारीख़ पर; लगभग %s GST 20 तारीख़ को।", "வழக்கமான செலவுகள் கடந்த 3 மாத சராசரியில் வழக்கமான தேதியில்; சுமார் %s GST 20ஆம் தேதி செலுத்தப்படும்."},
	"asm.exp.vat": {"Recurring expenses repeat at the last 3 months' average on their usual day; VAT of about %s a quarter is paid by the 28th after each quarter ends.", "नियमित ख़र्च पिछले 3 महीनों के औसत से अपनी सामान्य तारीख़ पर; हर तिमाही लगभग %s VAT, तिमाही ख़त्म होने के बाद 28 तारीख़ तक।", "வழக்கமான செலவுகள் கடந்த 3 மாத சராசரியில் வழக்கமான தேதியில்; ஒவ்வொரு காலாண்டும் சுமார் %s VAT, காலாண்டு முடிந்ததும் 28ஆம் தேதிக்குள்."},
	// --- month-end close ---
	"cl.sync":     {"Books synced from Tally", "Tally से खाते सिंक", "Tally-இலிருந்து கணக்குகள் ஒத்திசைவு"},
	"cl.sync.ok":  {"Last sync %s", "आख़िरी सिंक %s", "கடைசி ஒத்திசைவு %s"},
	"cl.sync.bad": {"Last sync %s: start the connector before closing.", "आख़िरी सिंक %s: क्लोज़ से पहले कनेक्टर चालू करें।", "கடைசி ஒத்திசைவு %s: முடிப்பதற்கு முன் இணைப்பியைத் தொடங்கவும்."},
	"cl.tb":       {"Trial balance tallies", "ट्रायल बैलेंस मिलता है", "இருப்பாய்வு சமநிலை"},
	"cl.tb.ok":    {"Debits equal credits (%s).", "डेबिट = क्रेडिट (%s)।", "பற்று = வரவு (%s)."},
	"cl.tb.bad":   {"Difference in opening balances: %s.", "शुरुआती बैलेंस में अंतर: %s।", "தொடக்க இருப்புகளில் வேறுபாடு: %s."},
	"cl.wait":     {"No entries waiting", "कोई एंट्री लंबित नहीं", "நிலுவையில் பதிவுகள் இல்லை"},
	"cl.wait.ok":  {"All drafted entries are approved and posted.", "सभी ड्राफ़्ट एंट्रियाँ मंज़ूर और पोस्ट हो चुकी हैं।", "அனைத்து வரைவுப் பதிவுகளும் ஒப்புதல் பெற்று பதிவாகிவிட்டன."},
	"cl.wait.bad": {"%d awaiting approval, %d approved but not yet posted.", "%d मंज़ूरी के इंतज़ार में, %d मंज़ूर पर अभी पोस्ट नहीं।", "%d ஒப்புதலுக்காகக் காத்திருக்கின்றன, %d ஒப்புதல் பெற்றும் இன்னும் பதிவாகவில்லை."},
	"cl.cadv":     {"Customer advances reviewed", "ग्राहक अग्रिम जाँचे गए", "வாடிக்கையாளர் முன்பணம் சரிபார்ப்பு"},
	"cl.cadv.ok":  {"No customer has a credit balance.", "किसी ग्राहक का क्रेडिट बैलेंस नहीं है।", "எந்த வாடிக்கையாளருக்கும் வரவு இருப்பு இல்லை."},
	"cl.cadv.bad": {"%d customers have credit balances (advances or unbilled receipts): %v", "%d ग्राहकों का क्रेडिट बैलेंस है (अग्रिम या बिना बिल की प्राप्ति): %v", "%d வாடிக்கையாளர்களுக்கு வரவு இருப்பு உள்ளது (முன்பணம் அல்லது பில் இல்லாத வரவு): %v"},
	"cl.sadv":     {"Supplier advances reviewed", "सप्लायर अग्रिम जाँचे गए", "சப்ளையர் முன்பணம் சரிபார்ப்பு"},
	"cl.sadv.ok":  {"No supplier has a debit balance.", "किसी सप्लायर का डेबिट बैलेंस नहीं है।", "எந்த சப்ளையருக்கும் பற்று இருப்பு இல்லை."},
	"cl.sadv.bad": {"%d suppliers have debit balances (advances or missing bills): %v", "%d सप्लायर्स का डेबिट बैलेंस है (अग्रिम या छूटे बिल): %v", "%d சப்ளையர்களுக்கு பற்று இருப்பு உள்ளது (முன்பணம் அல்லது விடுபட்ட பில்கள்): %v"},
	"cl.neg":      {"No negative bank or cash", "बैंक/कैश नेगेटिव नहीं", "வங்கி/ரொக்கம் எதிர்மறை இல்லை"},
	"cl.neg.ok":   {"All bank and cash ledgers are positive.", "सभी बैंक और कैश खाते पॉज़िटिव हैं।", "அனைத்து வங்கி, ரொக்கக் கணக்குகளும் நேர்மறை."},
	"cl.neg.bad":  {"Negative balance in %v: check for missing receipts.", "%v में नेगेटिव बैलेंस: छूटी प्राप्तियाँ जाँचें।", "%v இல் எதிர்மறை இருப்பு: விடுபட்ட வரவுகளைச் சரிபார்க்கவும்."},
	"cl.gst":      {"Previous month's GST paid", "पिछले महीने का GST जमा", "முந்தைய மாத GST செலுத்தப்பட்டது"},
	"cl.gst.ok":   {"GST liability equals this month's tax only.", "GST देनदारी सिर्फ़ इस महीने के टैक्स जितनी है।", "GST பொறுப்பு இந்த மாத வரிக்கு மட்டுமே சமம்."},
	"cl.gst.bad":  {"GST liability %s is more than this month's %s: an earlier month may be unpaid.", "GST देनदारी %s इस महीने के %s से ज़्यादा है: पिछला महीना बकाया हो सकता है।", "GST பொறுப்பு %s, இந்த மாத %s ஐ விட அதிகம்: முந்தைய மாதம் செலுத்தப்படாமல் இருக்கலாம்."},
	"cl.vat":      {"Previous quarter's VAT paid", "पिछली तिमाही का VAT जमा", "முந்தைய காலாண்டு VAT செலுத்தப்பட்டது"},
	"cl.vat.ok":   {"VAT liability equals this quarter's VAT only.", "VAT देनदारी सिर्फ़ इस तिमाही के VAT जितनी है।", "VAT பொறுப்பு இந்தக் காலாண்டு VAT-க்கு மட்டுமே சமம்."},
	"cl.vat.bad":  {"VAT liability %s is more than this quarter's %s: an earlier return may be unpaid.", "VAT देनदारी %s इस तिमाही के %s से ज़्यादा है: पिछला रिटर्न बकाया हो सकता है।", "VAT பொறுப்பு %s, இந்தக் காலாண்டின் %s ஐ விட அதிகம்: முந்தைய ரிட்டர்ன் செலுத்தப்படாமல் இருக்கலாம்."},
	"cl.old":      {"Receivables over 90 days followed up", "90+ दिन का बकाया फ़ॉलो-अप", "90+ நாள் நிலுவை தொடர் நடவடிக்கை"},
	"cl.old.ok":   {"Nothing is over 90 days.", "90 दिन से पुराना कुछ नहीं।", "90 நாட்களுக்கு மேல் எதுவும் இல்லை."},
	"cl.old.bad":  {"%s is over 90 days old: send reminders or provide for doubtful debts.", "%s 90 दिन से पुराना है: रिमाइंडर भेजें या संदिग्ध कर्ज़ का प्रावधान करें।", "%s 90 நாட்களுக்கு மேல் பழையது: நினைவூட்டல் அனுப்புங்கள் அல்லது ஐயக்கடன் ஒதுக்கீடு செய்யுங்கள்."},
	"cl.dead":     {"Dead stock reviewed", "डेड स्टॉक जाँचा गया", "விற்காத சரக்கு சரிபார்ப்பு"},
	"cl.dead.ok":  {"No dead stock.", "कोई डेड स्टॉक नहीं।", "விற்காத சரக்கு இல்லை."},
	"cl.dead.bad": {"%s of stock unsold for 60+ days: consider clearance or write-down.", "%s का स्टॉक 60+ दिन से नहीं बिका: क्लियरेंस या राइट-डाउन पर विचार करें।", "%s மதிப்புள்ள சரக்கு 60+ நாட்களாக விற்கவில்லை: தள்ளுபடி விற்பனை அல்லது மதிப்புக் குறைப்பைப் பரிசீலிக்கவும்."},
	"cl.bank":     {"Bank reconciliation", "बैंक मिलान", "வங்கி ஒத்திசைவு"},
	"cl.bank.det": {"Upload this month's bank statement on the Bank reco page and clear unmatched lines.", "बैंक मिलान पेज पर इस महीने का स्टेटमेंट अपलोड करें और बेमेल लाइनें निपटाएँ।", "வங்கி ஒத்திசைவுப் பக்கத்தில் இந்த மாத வங்கி அறிக்கையைப் பதிவேற்றி, பொருந்தாத வரிகளைச் சரிசெய்யுங்கள்."},
	"cl.dep":      {"Depreciation and provisions", "मूल्यह्रास और प्रावधान", "தேய்மானம் மற்றும் ஒதுக்கீடுகள்"},
	"cl.dep.det":  {"Post monthly depreciation, salary and expense provisions in Tally.", "Tally में मासिक मूल्यह्रास, वेतन और ख़र्च के प्रावधान पोस्ट करें।", "மாதாந்திர தேய்மானம், சம்பளம், செலவு ஒதுக்கீடுகளை Tally-இல் பதிவு செய்யுங்கள்."},
	// --- report notes ---
	"note.pnl": {"Before stock adjustment and depreciation (closing stock not yet synced).", "स्टॉक समायोजन और मूल्यह्रास से पहले।", "இருப்பு சரிசெய்தல் மற்றும் தேய்மானத்திற்கு முன்."},
	"note.gst": {"Indicative 3B-style view from ledger balances; filing needs GSTR-2B reconciliation.", "लेजर बैलेंस से अनुमानित 3B जैसा व्यू; फ़ाइलिंग के लिए GSTR-2B मिलान ज़रूरी।", "கணக்கு இருப்புகளிலிருந்து தோராயமான 3B பார்வை; தாக்கல் செய்ய GSTR-2B ஒத்திசைவு தேவை."},
	"note.bs":  {"Opening balances in Tally are not fully matched (e.g. capital not entered); shown as a difference line, as Tally does.", "Tally में शुरुआती बैलेंस पूरी तरह मेल नहीं खाते; Tally की तरह अंतर की लाइन दिखाई गई है।", "Tally-இல் தொடக்க இருப்புகள் முழுமையாகப் பொருந்தவில்லை; Tally போலவே வேறுபாட்டு வரியாகக் காட்டப்பட்டுள்ளது."},
	// --- share page & reminders ---
	"share.title":    {"Account statement", "खाता विवरण", "கணக்கு அறிக்கை"},
	"share.for":      {"Account statement for", "खाता विवरण:", "கணக்கு அறிக்கை:"},
	"share.asof":     {"as of", "तारीख़", "தேதி"},
	"share.total":    {"Total outstanding", "कुल बकाया", "மொத்த நிலுவை"},
	"share.billdate": {"Bill date", "बिल तारीख़", "பில் தேதி"},
	"share.days":     {"Days", "दिन", "நாட்கள்"},
	"share.due":      {"Amount due", "देय राशि", "செலுத்த வேண்டியது"},
	"share.expires":  {"This link expires on %s. Shared by %s; please contact them with any questions.", "यह लिंक %s को समाप्त होगा। %s द्वारा साझा; सवालों के लिए उनसे संपर्क करें।", "இந்த இணைப்பு %s அன்று காலாவதியாகும். %s பகிர்ந்தது; கேள்விகளுக்கு அவர்களைத் தொடர்பு கொள்ளவும்."},
	"share.invalid":  {"This link is invalid or has expired.", "यह लिंक अमान्य है या समाप्त हो चुका है।", "இந்த இணைப்பு தவறானது அல்லது காலாவதியானது."},
	"dun.msg":        {"Dear %s, %s is outstanding on your account (oldest bill %d days). Kindly arrange payment. — %s", "प्रिय %s, आपके खाते में %s बकाया है (सबसे पुराना बिल %d दिन)। कृपया भुगतान करें। — %s", "அன்புள்ள %s, உங்கள் கணக்கில் %s நிலுவையில் உள்ளது (பழைய பில் %d நாட்கள்). தயவுசெய்து செலுத்துங்கள். — %s"},
	// --- WhatsApp system replies ---
	"wa.unlinked": {"This number isn't linked to an AgentLayer account. Open the app → Settings → WhatsApp to link it.", "यह नंबर किसी AgentLayer खाते से जुड़ा नहीं है। ऐप → Settings → WhatsApp में जोड़ें।", "இந்த எண் எந்த AgentLayer கணக்குடனும் இணைக்கப்படவில்லை. செயலியில் Settings → WhatsApp இல் இணைக்கவும்."},
	"wa.linked":   {"✅ Linked. Ask about your books here in English, हिन्दी or தமிழ், e.g. \"Who owes us money?\"", "✅ जुड़ गया। यहाँ अपने खातों के बारे में पूछें, जैसे \"कितना बकाया है?\"", "✅ இணைக்கப்பட்டது. உங்கள் கணக்குகள் பற்றி இங்கே கேளுங்கள், எ.கா. \"எவ்வளவு பாக்கி இருக்கு?\""},
	"wa.badcode":  {"That code didn't match or has expired. Create a new one in Settings → WhatsApp.", "कोड मेल नहीं खाया या समाप्त हो गया। Settings → WhatsApp में नया बनाएँ।", "குறியீடு பொருந்தவில்லை அல்லது காலாவதியானது. Settings → WhatsApp இல் புதியது உருவாக்கவும்."},
	"wa.fast":     {"You're asking very fast; please wait a moment.", "आप बहुत तेज़ी से पूछ रहे हैं; कृपया थोड़ा रुकें।", "மிக வேகமாகக் கேட்கிறீர்கள்; சிறிது நேரம் காத்திருக்கவும்."},
	"wa.error":    {"Sorry, I couldn't answer that right now.", "माफ़ कीजिए, अभी जवाब नहीं दे पाया।", "மன்னிக்கவும், இப்போது பதில் அளிக்க முடியவில்லை."},
	"wa.nodraft":  {"Drafting entries isn't available on WhatsApp; use the app so an owner can approve it.", "WhatsApp पर एंट्री ड्राफ़्ट नहीं होती; ऐप इस्तेमाल करें ताकि मालिक मंज़ूरी दे सके।", "WhatsApp-இல் பதிவுகளை வரைவு செய்ய முடியாது; உரிமையாளர் ஒப்புதல் அளிக்க செயலியைப் பயன்படுத்துங்கள்."},
	"wa.more":     {"…and %d more in the app", "…और %d ऐप में", "…மேலும் %d செயலியில்"},
}

// Langs are the supported languages, in the order every [en, hi, ta, ml, ar]
// list uses: English, Hindi, Tamil, Malayalam, Arabic.
var Langs = []string{"en", "hi", "ta", "ml", "ar"}

// Index is lang's position in Langs (0 = English for anything unknown).
func Index(lang string) int {
	for i, l := range Langs {
		if l == lang {
			return i
		}
	}
	return 0
}

// Supported reports whether lang is one of Langs.
func Supported(lang string) bool { return lang != "" && Langs[Index(lang)] == lang }

// RTL reports whether lang is written right to left.
func RTL(lang string) bool { return lang == "ar" }

// T returns the sentence for key in lang, formatted with args.
func T(lang, key string, args ...any) string {
	v, ok := cat[key]
	if !ok {
		return key
	}
	s := ""
	switch i := Index(lang); {
	case i < 3:
		s = v[i]
	default:
		s = more[key][i-3]
	}
	if s == "" {
		s = v[0]
	}
	if len(args) == 0 {
		return s
	}
	return fmt.Sprintf(s, args...)
}

// Pick returns the entry for lang from a list in Langs order, falling back to
// English when the list is shorter or the entry is empty.
func Pick(lang string, v ...string) string {
	if i := Index(lang); i < len(v) && v[i] != "" {
		return v[i]
	}
	if len(v) == 0 {
		return ""
	}
	return v[0]
}

// Norm maps any input to a supported language code.
func Norm(l string) string {
	if Supported(l) {
		return l
	}
	return "en"
}
