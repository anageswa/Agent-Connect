package i18n

// WhatsApp bot wording: English, Hindi, Tamil.
//
// WhatsApp limits: reply-button titles <= 20 characters (wa.b.*, wa.menu.button,
// and the menu items reused as buttons), list-row titles <= 24 (wa.m.*, wa.r.*,
// wa.p.*), list-row descriptions <= 72 (*.d). whatsapp_test.go checks these,
// and that every language keeps the same placeholders in the same order.
var waCat = map[string][3]string{
	// ---- general ----
	"wa.nocompany":   {"No company has synced from Tally yet. Open Tally on the office PC and keep the connector running.", "अभी तक Tally से कोई कंपनी सिंक नहीं हुई। ऑफ़िस PC पर Tally खोलें और कनेक्टर चालू रखें।", "Tally-யிலிருந்து இன்னும் எந்த நிறுவனமும் ஒத்திசைக்கப்படவில்லை. அலுவலக கணினியில் Tally-ஐத் திறந்து கனெக்டரை இயக்கத்தில் வைக்கவும்."},
	"wa.unsupported": {"I can read text, photos of bills, PDFs and bank statements (CSV or Excel). Type *menu* to see everything I can do.", "मैं टेक्स्ट, बिल की फ़ोटो, PDF और बैंक स्टेटमेंट (CSV या Excel) पढ़ सकता हूँ। सब कुछ देखने के लिए *मेनू* लिखें।", "உரை, பில் புகைப்படங்கள், PDF மற்றும் வங்கி அறிக்கைகளை (CSV அல்லது Excel) என்னால் படிக்க முடியும். அனைத்தையும் பார்க்க *மெனு* என்று தட்டச்சு செய்யுங்கள்."},
	"wa.cancelled":   {"Cancelled. Nothing was saved.", "रद्द किया। कुछ भी सेव नहीं हुआ।", "ரத்து செய்யப்பட்டது. எதுவும் சேமிக்கப்படவில்லை."},
	"wa.expired":     {"That option has expired (they last 30 minutes). Please start again.", "यह विकल्प समाप्त हो गया (30 मिनट तक ही चलता है)। कृपया फिर से शुरू करें।", "அந்த விருப்பம் காலாவதியானது (30 நிமிடங்கள் மட்டுமே). மீண்டும் தொடங்குங்கள்."},
	"wa.role":        {"Your role doesn't allow this. Ask the owner if you need access.", "आपकी भूमिका में यह अनुमति नहीं है। ज़रूरत हो तो मालिक से पूछें।", "உங்கள் பொறுப்பில் இதற்கு அனுமதி இல்லை. தேவைப்பட்டால் உரிமையாளரிடம் கேளுங்கள்."},
	"wa.excel":       {"📎 Full report in Excel", "📎 पूरी रिपोर्ट Excel में", "📎 முழு அறிக்கை Excel-இல்"},
	"wa.days":        {"days", "दिन", "நாட்கள்"},
	"wa.lang.set":    {"Done. I'll reply in English.", "ठीक है। अब मैं हिन्दी में जवाब दूँगा।", "சரி. இனி தமிழில் பதில் அளிப்பேன்."},
	"wa.company.set": {"Switched to %s.", "%s पर बदल दिया।", "%s-க்கு மாற்றப்பட்டது."},

	// ---- menu ----
	"wa.menu.title":    {"*%s*\nWhat would you like to do?", "*%s*\nआप क्या करना चाहेंगे?", "*%s*\nநீங்கள் என்ன செய்ய விரும்புகிறீர்கள்?"},
	"wa.menu.button":   {"Menu", "मेनू", "மெனு"},
	"wa.help":          {"You can also just type:\n• a question: _Who owes us money?_\n• an entry: _Paid 12,500 to Om Logistics from HDFC_\n• a quote: _quote Sharma Traders 10 Steel Rod @ 450_\n• an alert: _remind me when Sharma Traders pays_\nor send a bill photo, a PDF bill, or a bank statement file.", "आप सीधे लिख भी सकते हैं:\n• सवाल: _कितना बकाया है?_\n• एंट्री: _Om Logistics को HDFC से 12,500 दिए_\n• कोटेशन: _कोटेशन Sharma Traders 10 Steel Rod @ 450_\n• अलर्ट: _जब Sharma Traders पेमेंट करे तो बताना_\nया बिल की फ़ोटो, PDF बिल, या बैंक स्टेटमेंट फ़ाइल भेजें।", "நேரடியாகவும் தட்டச்சு செய்யலாம்:\n• கேள்வி: _எவ்வளவு பாக்கி இருக்கு?_\n• பதிவு: _Om Logistics-ku HDFC-la 12,500 koduthen_\n• விலைப்புள்ளி: _விலைப்புள்ளி Sharma Traders 10 Steel Rod @ 450_\n• அலர்ட்: _Sharma Traders-இடமிருந்து பணம் வந்தா சொல்லு_\nஅல்லது பில் புகைப்படம், PDF பில், வங்கி அறிக்கை கோப்பு அனுப்புங்கள்."},
	"wa.help.view":     {"You can also just type a question, e.g. _Who owes us money?_", "आप सीधे सवाल भी लिख सकते हैं, जैसे _कितना बकाया है?_", "நேரடியாகக் கேள்வியும் கேட்கலாம், எ.கா. _எவ்வளவு பாக்கி இருக்கு?_"},
	"wa.m.summary":     {"Today's summary", "आज का सारांश", "இன்றைய சுருக்கம்"},
	"wa.m.summary.d":   {"Cash, dues, sales and profit at a glance", "कैश, बकाया, बिक्री और मुनाफ़ा एक नज़र में", "ரொக்கம், நிலுவை, விற்பனை, லாபம் ஒரே பார்வையில்"},
	"wa.m.reports":     {"Reports", "रिपोर्ट", "அறிக்கைகள்"},
	"wa.m.reports.d":   {"P&L, balance sheet, GST, stock… with Excel", "P&L, बैलेंस शीट, GST, स्टॉक… Excel के साथ", "லாப நட்டம், இருப்புநிலை, GST, சரக்கு… Excel உடன்"},
	"wa.m.approvals":   {"Approvals", "मंज़ूरी", "ஒப்புதல்கள்"},
	"wa.m.approvals.d": {"Entries waiting for you to approve", "आपकी मंज़ूरी का इंतज़ार कर रही एंट्रियाँ", "உங்கள் ஒப்புதலுக்குக் காத்திருக்கும் பதிவுகள்"},
	"wa.m.entries":     {"My entries", "मेरी एंट्रियाँ", "என் பதிவுகள்"},
	"wa.m.entries.d":   {"Status of entries you drafted", "आपकी बनाई एंट्रियों की स्थिति", "நீங்கள் வரைந்த பதிவுகளின் நிலை"},
	"wa.m.cfo":         {"CFO desk", "CFO डेस्क", "நிதி மேசை"},
	"wa.m.cfo.d":       {"Health checks, actions, 13-week cash forecast", "हेल्थ चेक, सुझाव, 13 हफ़्तों का कैश अनुमान", "நிதி நலம், செய்ய வேண்டியவை, 13 வார பண முன்கணிப்பு"},
	"wa.m.reminders":   {"Payment reminders", "भुगतान रिमाइंडर", "பண நினைவூட்டல்கள்"},
	"wa.m.reminders.d": {"Ready-to-forward reminders with statement links", "स्टेटमेंट लिंक के साथ फ़ॉरवर्ड करने लायक रिमाइंडर", "அறிக்கை இணைப்புடன் அனுப்பத் தயாரான நினைவூட்டல்கள்"},
	"wa.m.quotes":      {"Quotations", "कोटेशन", "விலைப்புள்ளிகள்"},
	"wa.m.quotes.d":    {"Open quotes; turn one into a sales order", "खुले कोटेशन; किसी को सेल्स ऑर्डर बनाएँ", "திறந்த விலைப்புள்ளிகள்; விற்பனை ஆர்டராக மாற்றுங்கள்"},
	"wa.m.packs":       {"Excel packs", "Excel पैक", "Excel தொகுப்புகள்"},
	"wa.m.packs.d":     {"MIS, dunning and month-end close files", "MIS, वसूली और महीने के अंत की फ़ाइलें", "MIS, வசூல், மாத இறுதி கோப்புகள்"},
	"wa.m.close":       {"Month-end close", "महीने का अंत", "மாத இறுதி"},
	"wa.m.close.d":     {"Checklist for closing this month's books", "इस महीने के खाते बंद करने की चेकलिस्ट", "இந்த மாதக் கணக்குகளை முடிக்கும் சரிபார்ப்பு பட்டியல்"},
	"wa.m.audit":       {"Audit trail", "ऑडिट ट्रेल", "தணிக்கைப் பதிவு"},
	"wa.m.audit.d":     {"Who did what, most recent first", "किसने क्या किया, सबसे नया पहले", "யார் என்ன செய்தார்கள், சமீபத்தியது முதலில்"},
	"wa.m.settings":    {"Settings", "सेटिंग्स", "அமைப்புகள்"},
	"wa.m.settings.d":  {"Language and company", "भाषा और कंपनी", "மொழி மற்றும் நிறுவனம்"},
	"wa.set.title":     {"Current company: *%s*\nChoose a language or switch company.", "मौजूदा कंपनी: *%s*\nभाषा चुनें या कंपनी बदलें।", "தற்போதைய நிறுவனம்: *%s*\nமொழியைத் தேர்ந்தெடுக்கவும் அல்லது நிறுவனத்தை மாற்றவும்."},
	"wa.set.company":   {"Switch to this company", "इस कंपनी पर जाएँ", "இந்த நிறுவனத்திற்கு மாறு"},

	// ---- buttons (<= 20 characters) ----
	"wa.b.submit":      {"Send for approval", "मंज़ूरी को भेजें", "ஒப்புதலுக்கு அனுப்பு"},
	"wa.b.cancel":      {"Cancel", "रद्द करें", "ரத்து"},
	"wa.b.reject":      {"Reject", "अस्वीकार करें", "நிராகரி"},
	"wa.b.keep":        {"Keep it", "रहने दें", "வைத்திரு"},
	"wa.b.review":      {"Review & approve", "देखें व मंज़ूर करें", "பார்த்து ஒப்புதல்"},
	"wa.b.excel":       {"Get Excel", "Excel भेजें", "Excel அனுப்பு"},
	"wa.b.monthly":     {"Send every month", "हर महीने भेजें", "மாதந்தோறும் அனுப்பு"},
	"wa.b.order":       {"Make sales order", "सेल्स ऑर्डर बनाएँ", "விற்பனை ஆர்டர்"},
	"wa.b.createquote": {"Create quote", "कोटेशन बनाएँ", "விலைப்புள்ளி தயாரி"},

	// ---- drafts ----
	"wa.draft.preview": {"Here's the entry I'll prepare. Check it, then send it for approval:", "यह एंट्री तैयार होगी। जाँच लें, फिर मंज़ूरी के लिए भेजें:", "தயாரிக்கும் பதிவு இதோ. சரிபார்த்து, ஒப்புதலுக்கு அனுப்புங்கள்:"},
	"wa.draft.cant":    {"I couldn't prepare this entry:", "यह एंट्री तैयार नहीं हो सकी:", "இந்தப் பதிவைத் தயாரிக்க முடியவில்லை:"},
	"wa.draft.sent":    {"✅ Sent for approval. The owner gets a secure link to approve it; nothing reaches Tally until then.", "✅ मंज़ूरी के लिए भेजा गया। मालिक को मंज़ूरी का सुरक्षित लिंक मिलेगा; तब तक Tally में कुछ नहीं जाएगा।", "✅ ஒப்புதலுக்கு அனுப்பப்பட்டது. உரிமையாளருக்குப் பாதுகாப்பான இணைப்பு அனுப்பப்படும்; அதுவரை Tally-க்கு எதுவும் செல்லாது."},

	// ---- approvals ----
	"wa.appr.none":       {"Nothing is waiting for approval. 👍", "मंज़ूरी के लिए कुछ भी बाकी नहीं है। 👍", "ஒப்புதலுக்கு எதுவும் காத்திருக்கவில்லை. 👍"},
	"wa.appr.title":      {"%d entries are waiting for your approval.", "%d एंट्रियाँ आपकी मंज़ूरी का इंतज़ार कर रही हैं।", "%d பதிவுகள் உங்கள் ஒப்புதலுக்குக் காத்திருக்கின்றன."},
	"wa.appr.by":         {"Drafted by %s", "%s ने बनाई", "வரைந்தவர்: %s"},
	"wa.appr.own":        {"You drafted this, so another owner must approve it.", "यह आपने बनाई है, इसलिए किसी दूसरे मालिक को मंज़ूर करनी होगी।", "இதை நீங்கள் வரைந்தீர்கள்; எனவே வேறொரு உரிமையாளர் ஒப்புதல் அளிக்க வேண்டும்."},
	"wa.appr.how":        {"Approving opens the app on your phone, where the entry is signed with your device key.", "मंज़ूरी के लिए आपके फ़ोन पर ऐप खुलेगा, जहाँ एंट्री आपकी डिवाइस की कुंजी से साइन होगी।", "ஒப்புதல் அளிக்க உங்கள் தொலைபேசியில் செயலி திறக்கும்; அங்கு உங்கள் சாதனச் சாவியால் பதிவு கையொப்பமிடப்படும்."},
	"wa.appr.app":        {"Open the AgentLayer app to approve it; approvals are signed on your own device.", "मंज़ूर करने के लिए AgentLayer ऐप खोलें; मंज़ूरी आपकी अपनी डिवाइस पर साइन होती है।", "ஒப்புதல் அளிக்க AgentLayer செயலியைத் திறக்கவும்; ஒப்புதல்கள் உங்கள் சாதனத்திலேயே கையொப்பமிடப்படும்."},
	"wa.appr.rejecthint": {"To reject one, pick it here:", "किसी को अस्वीकार करने के लिए यहाँ चुनें:", "ஏதேனும் ஒன்றை நிராகரிக்க இங்கே தேர்ந்தெடுக்கவும்:"},
	"wa.reject.sure":     {"Reject this entry? It won't be posted to Tally.", "यह एंट्री अस्वीकार करें? यह Tally में नहीं जाएगी।", "இந்தப் பதிவை நிராகரிக்கவா? இது Tally-க்குச் செல்லாது."},
	"wa.rejected":        {"Rejected. The person who drafted it will be told.", "अस्वीकार किया। बनाने वाले को बताया जाएगा।", "நிராகரிக்கப்பட்டது. வரைந்தவருக்குத் தெரிவிக்கப்படும்."},
	"wa.rejectfail":      {"That entry can't be rejected: it may already be approved, or you drafted it yourself.", "यह एंट्री अस्वीकार नहीं हो सकती: शायद पहले ही मंज़ूर हो चुकी है, या आपने ही बनाई है।", "அந்தப் பதிவை நிராகரிக்க முடியாது: ஏற்கனவே ஒப்புதல் பெற்றிருக்கலாம், அல்லது நீங்களே வரைந்திருக்கலாம்."},
	"wa.entries.none":    {"You haven't drafted any entries yet.", "आपने अभी तक कोई एंट्री नहीं बनाई।", "நீங்கள் இன்னும் எந்தப் பதிவும் வரையவில்லை."},
	"wa.entries.title":   {"*Your recent entries*", "*आपकी हाल की एंट्रियाँ*", "*உங்கள் சமீபத்திய பதிவுகள்*"},
	"st.pending":         {"waiting for approval", "मंज़ूरी बाकी", "ஒப்புதலுக்குக் காத்திருக்கிறது"},
	"st.approved":        {"approved, posting to Tally", "मंज़ूर, Tally में जा रही है", "ஒப்புதல் பெற்றது, Tally-க்குச் செல்கிறது"},
	"st.posted":          {"posted in Tally", "Tally में दर्ज", "Tally-இல் பதிவானது"},
	"st.failed":          {"Tally refused it", "Tally ने अस्वीकार किया", "Tally ஏற்கவில்லை"},
	"st.rejected":        {"rejected", "अस्वीकार", "நிராகரிக்கப்பட்டது"},

	// ---- notifications ----
	"wa.n.pending":  {"📝 New entry from %s needs your approval:", "📝 %s की नई एंट्री को आपकी मंज़ूरी चाहिए:", "📝 %s வரைந்த புதிய பதிவுக்கு உங்கள் ஒப்புதல் தேவை:"},
	"wa.n.posted":   {"✅ Posted in Tally:", "✅ Tally में दर्ज हो गई:", "✅ Tally-இல் பதிவானது:"},
	"wa.n.failed":   {"⚠️ Tally didn't accept this entry. Please check it in the app:", "⚠️ Tally ने यह एंट्री स्वीकार नहीं की। कृपया ऐप में देखें:", "⚠️ Tally இந்தப் பதிவை ஏற்கவில்லை. செயலியில் சரிபார்க்கவும்:"},
	"wa.n.rejected": {"✖️ The owner rejected this entry:", "✖️ मालिक ने यह एंट्री अस्वीकार की:", "✖️ உரிமையாளர் இந்தப் பதிவை நிராகரித்தார்:"},

	// ---- files ----
	"wa.file.big":     {"That file is too large or couldn't be downloaded (bills up to 10 MB, statements up to 5 MB).", "फ़ाइल बहुत बड़ी है या डाउनलोड नहीं हुई (बिल 10 MB तक, स्टेटमेंट 5 MB तक)।", "கோப்பு மிகப் பெரியது அல்லது பதிவிறக்க முடியவில்லை (பில் 10 MB வரை, அறிக்கை 5 MB வரை)."},
	"wa.file.type":    {"I can read bills as JPG, PNG, WebP or PDF, and bank statements as CSV or Excel.", "मैं बिल JPG, PNG, WebP या PDF में, और बैंक स्टेटमेंट CSV या Excel में पढ़ सकता हूँ।", "பில்களை JPG, PNG, WebP அல்லது PDF ஆகவும், வங்கி அறிக்கைகளை CSV அல்லது Excel ஆகவும் படிக்க முடியும்."},
	"wa.bill.fail":    {"I couldn't read that bill right now. Try a clearer photo, or upload it in the app.", "अभी यह बिल नहीं पढ़ पाया। साफ़ फ़ोटो भेजें, या ऐप में अपलोड करें।", "இப்போது அந்த பில்லைப் படிக்க முடியவில்லை. தெளிவான புகைப்படம் அனுப்புங்கள், அல்லது செயலியில் பதிவேற்றுங்கள்."},
	"wa.stmt.bad":     {"I couldn't read that statement: %s", "स्टेटमेंट नहीं पढ़ पाया: %s", "அந்த அறிக்கையைப் படிக்க முடியவில்லை: %s"},
	"wa.stmt.nobank":  {"This company has no bank ledger in Tally to match against.", "इस कंपनी में मिलान के लिए Tally में कोई बैंक लेजर नहीं है।", "இந்த நிறுவனத்தில் ஒப்பிட Tally-இல் வங்கிக் கணக்கு இல்லை."},
	"wa.stmt.which":   {"Read %d statement lines. Which bank account is this?", "स्टेटमेंट की %d लाइनें पढ़ीं। यह कौन-सा बैंक खाता है?", "அறிக்கையின் %d வரிகள் படிக்கப்பட்டன. இது எந்த வங்கிக் கணக்கு?"},
	"wa.stmt.pick":    {"Choose bank", "बैंक चुनें", "வங்கியைத் தேர்வு"},
	"wa.stmt.result":  {"*Bank reconciliation: %s*\n✅ Matched: %d\n🔍 In statement, not in Tally: %d\n🕒 In Tally, not in statement: %d", "*बैंक मिलान: %s*\n✅ मिलान हुआ: %d\n🔍 स्टेटमेंट में है, Tally में नहीं: %d\n🕒 Tally में है, स्टेटमेंट में नहीं: %d", "*வங்கி ஒத்திசைவு: %s*\n✅ பொருந்தியவை: %d\n🔍 அறிக்கையில் உள்ளது, Tally-இல் இல்லை: %d\n🕒 Tally-இல் உள்ளது, அறிக்கையில் இல்லை: %d"},
	"wa.stmt.allgood": {"Everything in the statement is already in Tally. 👍", "स्टेटमेंट की हर लाइन Tally में पहले से है। 👍", "அறிக்கையில் உள்ள அனைத்தும் ஏற்கனவே Tally-இல் உள்ளன. 👍"},
	"wa.stmt.tap":     {"Tap a missing line to draft its entry.", "छूटी हुई लाइन चुनें, उसकी एंट्री तैयार हो जाएगी।", "விடுபட்ட வரியைத் தட்டினால் அதன் பதிவு தயாராகும்."},
	"wa.stmt.missing": {"Missing in Tally", "Tally में नहीं", "Tally-இல் இல்லை"},

	// ---- summary & reports ----
	"wa.sum":         {"*%s*\n🏦 Bank & cash: %s\n📥 Customers owe: %s (over 90 days: %s)\n📤 You owe suppliers: %s\n📈 Sales this year: %s\n💰 Net profit: %s (%.1f%%)", "*%s*\n🏦 बैंक और कैश: %s\n📥 ग्राहकों से लेना: %s (90 दिन से पुराना: %s)\n📤 सप्लायर्स को देना: %s\n📈 इस साल की बिक्री: %s\n💰 शुद्ध मुनाफ़ा: %s (%.1f%%)", "*%s*\n🏦 வங்கி & ரொக்கம்: %s\n📥 வாடிக்கையாளர் பாக்கி: %s (90 நாளுக்கு மேல்: %s)\n📤 சப்ளையர்களுக்குத் தர வேண்டியது: %s\n📈 இந்த ஆண்டு விற்பனை: %s\n💰 நிகர லாபம்: %s (%.1f%%)"},
	"wa.sum.pending": {"📝 %d entries are waiting for your approval.", "📝 %d एंट्रियाँ आपकी मंज़ूरी का इंतज़ार कर रही हैं।", "📝 %d பதிவுகள் உங்கள் ஒப்புதலுக்குக் காத்திருக்கின்றன."},
	"wa.r.title":     {"*Reports* (this financial year)", "*रिपोर्ट* (इस वित्त वर्ष)", "*அறிக்கைகள்* (இந்த நிதியாண்டு)"},
	"wa.r.tip":       {"Tip: type a report with a period, e.g. _GST last quarter_.", "सुझाव: अवधि के साथ लिखें, जैसे _GST last quarter_।", "குறிப்பு: காலத்துடன் தட்டச்சு செய்யுங்கள், எ.கா. _GST last quarter_."},
	"wa.r.pnl":       {"Profit & loss", "लाभ-हानि", "லாப நட்டம்"},
	"wa.r.pnl.d":     {"Sales, costs and net profit", "बिक्री, ख़र्च और शुद्ध मुनाफ़ा", "விற்பனை, செலவு, நிகர லாபம்"},
	"wa.r.bs":        {"Balance sheet", "बैलेंस शीट", "இருப்புநிலைக் குறிப்பு"},
	"wa.r.bs.d":      {"Assets and liabilities today", "आज की संपत्ति और देनदारियाँ", "இன்றைய சொத்துகள், பொறுப்புகள்"},
	"wa.r.tb":        {"Trial balance", "ट्रायल बैलेंस", "இருப்பாய்வு"},
	"wa.r.tb.d":      {"Every ledger's debit and credit", "हर लेजर का डेबिट और क्रेडिट", "ஒவ்வொரு கணக்கின் பற்று, வரவு"},
	"wa.r.cf":        {"Cash flow", "कैश फ्लो", "பணப் புழக்கம்"},
	"wa.r.cf.d":      {"Money in and out by month", "महीनेवार पैसा आया और गया", "மாதவாரி வரவு, செலவு"},
	"wa.r.gst":       {"GST summary", "GST सारांश", "GST சுருக்கம்"},
	"wa.r.gst.d":     {"Output, input credit and net payable", "आउटपुट, इनपुट क्रेडिट और देय GST", "வெளியீடு, உள்ளீட்டு வரவு, செலுத்த வேண்டியது"},
	"wa.r.stock":     {"Stock summary", "स्टॉक सारांश", "சரக்கு சுருக்கம்"},
	"wa.r.stock.d":   {"Stock value, slow and dead items", "स्टॉक की कीमत, धीमे और डेड आइटम", "சரக்கு மதிப்பு, மெதுவான, விற்காதவை"},
	"wa.r.recv":      {"Receivables", "बकाया (लेना)", "வரவேண்டியவை"},
	"wa.r.recv.d":    {"Who owes you, by age", "कौन कितना देगा, उम्र के हिसाब से", "யார் தர வேண்டும், காலவாரியாக"},
	"wa.r.pay":       {"Payables", "देनदारी (देना)", "செலுத்தவேண்டியவை"},
	"wa.r.pay.d":     {"Whom you owe, by age", "किसे कितना देना है, उम्र के हिसाब से", "யாருக்குத் தர வேண்டும், காலவாரியாக"},
	"wa.r.exp":       {"Expenses", "ख़र्च", "செலவுகள்"},
	"wa.r.exp.d":     {"Top expense heads this year", "इस साल के मुख्य ख़र्च", "இந்த ஆண்டின் முக்கியச் செலவுகள்"},
	"wa.r.day":       {"Day book", "डे बुक", "நாள் பதிவேடு"},
	"wa.r.day.d":     {"Today's entries", "आज की एंट्रियाँ", "இன்றைய பதிவுகள்"},
	"wa.bs":          {"*Balance sheet* as of %s\nAssets: %s · Liabilities: %s", "*बैलेंस शीट* %s तक\nसंपत्ति: %s · देनदारियाँ: %s", "*இருப்புநிலைக் குறிப்பு* %s நிலவரப்படி\nசொத்துகள்: %s · பொறுப்புகள்: %s"},
	"wa.bs.assets":   {"Assets", "संपत्ति", "சொத்துகள்"},
	"wa.bs.liab":     {"Liabilities", "देनदारियाँ", "பொறுப்புகள்"},
	"wa.tb":          {"*Trial balance* as of %s\nDebit: %s · Credit: %s · %d ledgers", "*ट्रायल बैलेंस* %s तक\nडेबिट: %s · क्रेडिट: %s · %d लेजर", "*இருப்பாய்வு* %s நிலவரப்படி\nபற்று: %s · வரவு: %s · %d கணக்குகள்"},
	"wa.tb.diff":     {"Difference in opening balances: %s (check opening balances in Tally)", "शुरुआती बैलेंस में अंतर: %s (Tally में शुरुआती बैलेंस जाँचें)", "தொடக்க இருப்பில் வேறுபாடு: %s (Tally-இல் தொடக்க இருப்பைச் சரிபார்க்கவும்)"},
	"wa.cf":          {"*Cash flow* · %s (last 4 months; all in Excel)", "*कैश फ्लो* · %s (पिछले 4 महीने; सब Excel में)", "*பணப் புழக்கம்* · %s (கடைசி 4 மாதங்கள்; அனைத்தும் Excel-இல்)"},
	"wa.gst":         {"*GST payable* · %s (last 4 months; all in Excel)", "*देय GST* · %s (पिछले 4 महीने; सब Excel में)", "*செலுத்த வேண்டிய GST* · %s (கடைசி 4 மாதங்கள்; அனைத்தும் Excel-இல்)"},
	"wa.stock":       {"*Stock* as of %s\nClosing value: %s · Dead stock: %s\nSlow or dead items:", "*स्टॉक* %s तक\nअंतिम मूल्य: %s · डेड स्टॉक: %s\nधीमे या डेड आइटम:", "*சரக்கு* %s நிலவரப்படி\nஇறுதி மதிப்பு: %s · விற்காத சரக்கு: %s\nமெதுவான அல்லது விற்காதவை:"},

	// ---- Excel column headers ----
	"wa.c.side":        {"Side", "पक्ष", "பக்கம்"},
	"wa.c.group":       {"Group", "समूह", "குழு"},
	"wa.c.amount":      {"Amount", "राशि", "தொகை"},
	"wa.c.ledger":      {"Ledger", "लेजर", "கணக்கு"},
	"wa.c.debit":       {"Debit", "डेबिट", "பற்று"},
	"wa.c.credit":      {"Credit", "क्रेडिट", "வரவு"},
	"wa.c.month":       {"Month", "महीना", "மாதம்"},
	"wa.c.opening":     {"Opening", "शुरुआती", "தொடக்கம்"},
	"wa.c.in":          {"Money in", "आया", "வரவு"},
	"wa.c.out":         {"Money out", "गया", "செலவு"},
	"wa.c.closing":     {"Closing", "अंतिम", "இறுதி"},
	"wa.c.taxable":     {"Taxable sales", "कर योग्य बिक्री", "வரிக்குட்பட்ட விற்பனை"},
	"wa.c.net":         {"Net", "शुद्ध", "நிகரம்"},
	"wa.c.due":         {"Due date", "देय तारीख़", "செலுத்த வேண்டிய தேதி"},
	"wa.c.item":        {"Item", "आइटम", "பொருள்"},
	"wa.c.qty":         {"Quantity", "मात्रा", "அளவு"},
	"wa.c.value":       {"Value", "मूल्य", "மதிப்பு"},
	"wa.c.idle":        {"Days since last sale", "आख़िरी बिक्री से दिन", "கடைசி விற்பனையிலிருந்து நாட்கள்"},
	"wa.c.status":      {"Status", "स्थिति", "நிலை"},
	"wa.c.week":        {"Week of", "हफ़्ता", "வாரம்"},
	"wa.c.collections": {"Collections", "वसूली", "வசூல்"},
	"wa.c.supplierpay": {"Supplier payments", "सप्लायर भुगतान", "சப்ளையர் கொடுப்பனவு"},
	"wa.c.expenses":    {"Expenses", "ख़र्च", "செலவுகள்"},
	"wa.c.forecast":    {"13-week cash forecast", "13 हफ़्तों का कैश अनुमान", "13 வார பண முன்கணிப்பு"},

	// ---- CFO desk & close ----
	"wa.cfo.title":   {"*CFO desk · %s*", "*CFO डेस्क · %s*", "*நிதி மேசை · %s*"},
	"wa.cfo.actions": {"*Do this week:*", "*इस हफ़्ते करें:*", "*இந்த வாரம் செய்ய வேண்டியவை:*"},
	"wa.cfo.low":     {"💧 Cash today %s; lowest in the next 13 weeks %s (week of %s).", "💧 आज कैश %s; अगले 13 हफ़्तों में सबसे कम %s (%s वाला हफ़्ता)।", "💧 இன்றைய ரொக்கம் %s; அடுத்த 13 வாரங்களில் குறைந்தபட்சம் %s (%s வாரம்)."},
	"wa.cfo.whatif":  {"Ask what-ifs in plain words, e.g. _What if Gupta Electricals pays 4 weeks late?_", "सीधे पूछें, जैसे _अगर Gupta Electricals 4 हफ़्ते देर से दे तो?_", "நேரடியாகக் கேளுங்கள், எ.கா. _Gupta Electricals 4 வாரம் தாமதமாகக் கொடுத்தால் என்ன?_"},
	"wa.close.title": {"*Month-end close · %s*", "*महीने का अंत · %s*", "*மாத இறுதி · %s*"},

	// ---- packs ----
	"wa.p.title":      {"Which Excel pack do you want?", "कौन-सा Excel पैक चाहिए?", "எந்த Excel தொகுப்பு வேண்டும்?"},
	"wa.p.mis":        {"MIS pack", "MIS पैक", "MIS தொகுப்பு"},
	"wa.p.dunning":    {"Dunning pack", "वसूली पैक", "வசூல் தொகுப்பு"},
	"wa.p.close":      {"Close checklist", "क्लोज़ चेकलिस्ट", "மாத இறுதி பட்டியல்"},
	"wa.p.last":       {"Last month", "पिछला महीना", "கடந்த மாதம்"},
	"wa.p.cur":        {"This month so far", "इस महीने अब तक", "இந்த மாதம் இதுவரை"},
	"wa.p.today":      {"As of today", "आज तक", "இன்று வரை"},
	"wa.p.ready":      {"📎 %s · %s", "📎 %s · %s", "📎 %s · %s"},
	"wa.p.schedq":     {"Want this pack on WhatsApp automatically on the 1st of every month?", "क्या यह पैक हर महीने की 1 तारीख़ को अपने-आप WhatsApp पर चाहिए?", "இந்தத் தொகுப்பு ஒவ்வொரு மாதமும் 1ஆம் தேதி தானாக WhatsApp-இல் வர வேண்டுமா?"},
	"wa.sched.done":   {"Done. %s will arrive here on the 1st of every month.", "हो गया। %s हर महीने की 1 तारीख़ को यहाँ आएगा।", "சரி. %s ஒவ்வொரு மாதமும் 1ஆம் தேதி இங்கே வரும்."},
	"wa.sched.exists": {"This pack is already scheduled every month.", "यह पैक पहले से हर महीने के लिए तय है।", "இந்தத் தொகுப்பு ஏற்கனவே மாதந்தோறும் திட்டமிடப்பட்டுள்ளது."},

	// ---- reminders ----
	"wa.rem.none":  {"No customer is overdue (all bills are under 30 days). 👍", "कोई ग्राहक देर से नहीं है (सभी बिल 30 दिन से कम)। 👍", "எந்த வாடிக்கையாளரும் தாமதம் இல்லை (அனைத்து பில்களும் 30 நாட்களுக்குள்). 👍"},
	"wa.rem.title": {"%d customers are overdue. Forward each message below to that customer:", "%d ग्राहकों का भुगतान बाकी है। नीचे का हर संदेश उस ग्राहक को फ़ॉरवर्ड करें:", "%d வாடிக்கையாளர்கள் தாமதம். கீழே உள்ள ஒவ்வொரு செய்தியையும் அந்த வாடிக்கையாளருக்கு அனுப்புங்கள்:"},
	"wa.rem.head":  {"*%s* — %s overdue, oldest bill %d days", "*%s* — %s बाकी, सबसे पुराना बिल %d दिन", "*%s* — %s தாமதம், பழைய பில் %d நாட்கள்"},
	"wa.rem.link":  {"Your statement (valid till %s):", "आपका स्टेटमेंट (%s तक मान्य):", "உங்கள் கணக்கு அறிக்கை (%s வரை செல்லும்):"},

	// ---- quotations ----
	"wa.q.none":     {"No open quotations.", "कोई खुला कोटेशन नहीं।", "திறந்த விலைப்புள்ளிகள் இல்லை."},
	"wa.q.title":    {"%d open quotations. Pick one to turn it into a sales order:", "%d खुले कोटेशन। सेल्स ऑर्डर बनाने के लिए एक चुनें:", "%d திறந்த விலைப்புள்ளிகள். விற்பனை ஆர்டராக மாற்ற ஒன்றைத் தேர்ந்தெடுக்கவும்:"},
	"wa.q.how":      {"To make a quote, type e.g.\n_quote Sharma Traders 10 Steel Rod @ 450, 5 PVC Pipe @ 120 gst 18_", "कोटेशन बनाने के लिए लिखें, जैसे\n_कोटेशन Sharma Traders 10 Steel Rod @ 450, 5 PVC Pipe @ 120 gst 18_", "விலைப்புள்ளி உருவாக்க இப்படித் தட்டச்சு செய்யுங்கள்\n_விலைப்புள்ளி Sharma Traders 10 Steel Rod @ 450, 5 PVC Pipe @ 120 gst 18_"},
	"wa.q.order":    {"Make order", "ऑर्डर बनाएँ", "ஆர்டர் செய்"},
	"wa.q.nocust":   {"I couldn't find that customer among your Sundry Debtors in Tally.", "यह ग्राहक Tally के Sundry Debtors में नहीं मिला।", "அந்த வாடிக்கையாளர் Tally-இன் Sundry Debtors-இல் இல்லை."},
	"wa.q.noitem":   {"I couldn't find one stock item matching \"%s\". Use the item name as in Tally.", "\"%s\" से मेल खाता एक स्टॉक आइटम नहीं मिला। Tally वाला नाम लिखें।", "\"%s\"-க்குப் பொருந்தும் ஒரு சரக்குப் பொருள் கிடைக்கவில்லை. Tally-இல் உள்ள பெயரைப் பயன்படுத்துங்கள்."},
	"wa.q.preview":  {"*Quotation for %s*", "*%s के लिए कोटेशन*", "*%s-க்கான விலைப்புள்ளி*"},
	"wa.q.totals":   {"Taxable %s + GST %.0f%% = *%s*", "कर योग्य %s + GST %.0f%% = *%s*", "வரிக்குட்பட்டது %s + GST %.0f%% = *%s*"},
	"wa.q.created":  {"✅ Quotation %s created for %s: %s.", "✅ %s कोटेशन %s के लिए बना: %s।", "✅ விலைப்புள்ளி %s, %s-க்கு உருவாக்கப்பட்டது: %s."},
	"wa.order.done": {"✅ Sales order drafted and sent for approval.", "✅ सेल्स ऑर्डर तैयार हुआ और मंज़ूरी के लिए भेजा गया।", "✅ விற்பனை ஆர்டர் வரையப்பட்டு ஒப்புதலுக்கு அனுப்பப்பட்டது."},

	// ---- approval devices (security alerts) ----
	"wa.dev.requested": {"🔐 A new device \"%s\" asked to approve entries for you. If this was you, add it from your primary device (Settings → Approval devices). If not, ignore it and tell your administrator.", "🔐 एक नई डिवाइस \"%s\" ने आपकी ओर से एंट्री मंज़ूर करने की अनुमति माँगी है। अगर यह आप हैं, तो अपनी मुख्य डिवाइस से जोड़ें (सेटिंग्स → मंज़ूरी डिवाइस)। अगर नहीं, तो इसे अनदेखा करें और अपने एडमिन को बताएँ।", "🔐 புதிய சாதனம் \"%s\" உங்கள் சார்பில் பதிவுகளுக்கு ஒப்புதல் அளிக்க அனுமதி கேட்டது. இது நீங்கள் என்றால், உங்கள் முதன்மைச் சாதனத்திலிருந்து சேர்க்கவும் (அமைப்புகள் → ஒப்புதல் சாதனங்கள்). இல்லையென்றால், புறக்கணித்து நிர்வாகியிடம் தெரிவிக்கவும்."},
	"wa.dev.added":     {"🔐 \"%s\" can now approve entries for you. If you didn't do this, remove it in Settings → Approval devices right away.", "🔐 \"%s\" अब आपकी ओर से एंट्री मंज़ूर कर सकती है। अगर यह आपने नहीं किया, तो तुरंत सेटिंग्स → मंज़ूरी डिवाइस में हटाएँ।", "🔐 \"%s\" இனி உங்கள் சார்பில் பதிவுகளுக்கு ஒப்புதல் அளிக்கலாம். இதை நீங்கள் செய்யவில்லை என்றால், உடனே அமைப்புகள் → ஒப்புதல் சாதனங்கள் பகுதியில் நீக்கவும்."},
	"wa.dev.revoked":   {"🔐 \"%s\" was removed and can no longer approve entries.", "🔐 \"%s\" हटा दी गई; अब यह एंट्री मंज़ूर नहीं कर सकती।", "🔐 \"%s\" நீக்கப்பட்டது; இனி இது பதிவுகளுக்கு ஒப்புதல் அளிக்க முடியாது."},

	// ---- audit ----
	"wa.audit.title": {"*Audit trail* (latest first)", "*ऑडिट ट्रेल* (सबसे नया पहले)", "*தணிக்கைப் பதிவு* (சமீபத்தியது முதலில்)"},
}

func init() {
	for k, v := range waCat {
		if _, dup := cat[k]; dup {
			panic("i18n: duplicate key " + k)
		}
		cat[k] = v
	}
}
