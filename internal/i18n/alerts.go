package i18n

// Alerts ("watches"): notifications that fire, and managing alerts on WhatsApp.
var alCat = map[string][3]string{
	"al.fired.payment": {"🔔 Payment received from %s: %s.", "🔔 %s से भुगतान आया: %s।", "🔔 %s இடமிருந்து பணம் வந்தது: %s."},
	"al.fired.stock":   {"🔔 Stock of %s is down to %s (your alert: below %s).", "🔔 %s का स्टॉक घटकर %s रह गया (आपका अलर्ट: %s से कम)।", "🔔 %s சரக்கு %s ஆகக் குறைந்தது (உங்கள் அலர்ட்: %s-க்குக் கீழ்)."},
	"al.fired.overdue": {"🔔 %s: dues older than %d days are now %s.", "🔔 %s: %d दिन से पुराना बकाया अब %s है।", "🔔 %s: %d நாட்களுக்கு மேல் பழைய நிலுவை இப்போது %s."},
	"al.fired.balance": {"🔔 %s is down to %s (your alert: below %s).", "🔔 %s घटकर %s रह गया (आपका अलर्ट: %s से कम)।", "🔔 %s %s ஆகக் குறைந்தது (உங்கள் அலர்ட்: %s-க்குக் கீழ்)."},
	"al.fired.bills":   {"🔔 Supplier bills worth %s fall due within %d days:", "🔔 %s के सप्लायर बिल %d दिन में देय हैं:", "🔔 %s மதிப்புள்ள சப்ளையர் பில்கள் %d நாட்களுக்குள் செலுத்த வேண்டும்:"},
	"pu.alert":         {"🔔 Alert", "🔔 अलर्ट", "🔔 அலர்ட்"},
	"pu.test":          {"Notifications are on for this device. Alerts and entry updates will appear here.", "इस डिवाइस पर सूचनाएँ चालू हैं। अलर्ट और एंट्री अपडेट यहाँ दिखेंगे।", "இந்தச் சாதனத்தில் அறிவிப்புகள் இயக்கப்பட்டன. அலர்ட்களும் பதிவு மாற்றங்களும் இங்கே வரும்."},
	"al.allcustomers":  {"All customers", "सभी ग्राहक", "அனைத்து வாடிக்கையாளர்கள்"},
	"al.bankcash":      {"Total bank & cash", "कुल बैंक और कैश", "மொத்த வங்கி & ரொக்கம்"},
	"al.fresh":         {"as of the last Tally sync", "आख़िरी Tally सिंक के अनुसार", "கடைசி Tally ஒத்திசைவின்படி"},
	"al.created":       {"✅ Alert saved. Type *alerts* to see or stop your alerts.", "✅ अलर्ट सेव हो गया। अपने अलर्ट देखने या बंद करने के लिए *अलर्ट* लिखें।", "✅ அலர்ட் சேமிக்கப்பட்டது. உங்கள் அலர்ட்களைப் பார்க்க அல்லது நிறுத்த *அலர்ட்* என்று தட்டச்சு செய்யுங்கள்."},
	"al.already":       {"Note: this is already true right now (%s). I'll tell you the next time it happens.", "ध्यान दें: यह अभी से सच है (%s)। अगली बार ऐसा होने पर मैं बताऊँगा।", "குறிப்பு: இது இப்போதே உண்மை (%s). அடுத்த முறை நடக்கும்போது சொல்கிறேன்."},
	"al.cap":           {"You already have 20 alerts. Stop one first (type *alerts*).", "आपके पहले से 20 अलर्ट हैं। पहले एक बंद करें (*अलर्ट* लिखें)।", "உங்களிடம் ஏற்கனவே 20 அலர்ட்கள் உள்ளன. முதலில் ஒன்றை நிறுத்துங்கள் (*அலர்ட்* என்று தட்டச்சு செய்யுங்கள்)."},
	"al.list.title":    {"*Your alerts* (%d) — checked after every Tally sync:", "*आपके अलर्ट* (%d) — हर Tally सिंक के बाद जाँचे जाते हैं:", "*உங்கள் அலர்ட்கள்* (%d) — ஒவ்வொரு Tally ஒத்திசைவுக்குப் பிறகும் சரிபார்க்கப்படும்:"},
	"al.list.none":     {"You have no alerts yet. Try: _remind me when I receive payment from Sharma Traders_", "अभी कोई अलर्ट नहीं है। आज़माएँ: _जब Sharma Traders से पेमेंट आए तो बताना_", "இன்னும் அலர்ட் இல்லை. முயற்சிக்கவும்: _Sharma Traders-இடமிருந்து பணம் வந்தா சொல்லு_"},
	"al.list.stophint": {"To stop one, pick it here or type _stop alert 2_.", "किसी को बंद करने के लिए यहाँ चुनें या _stop alert 2_ लिखें।", "ஒன்றை நிறுத்த இங்கே தேர்ந்தெடுக்கவும் அல்லது _stop alert 2_ என்று தட்டச்சு செய்யுங்கள்."},
	"al.stopped":       {"Alert stopped.", "अलर्ट बंद कर दिया।", "அலர்ட் நிறுத்தப்பட்டது."},
	"al.stopfail":      {"I couldn't find that alert. Type *alerts* to see your list.", "यह अलर्ट नहीं मिला। सूची देखने के लिए *अलर्ट* लिखें।", "அந்த அலர்ட் கிடைக்கவில்லை. பட்டியலைப் பார்க்க *அலர்ட்* என்று தட்டச்சு செய்யுங்கள்."},
	"al.invalid":       {"I couldn't save that alert: %s", "यह अलर्ट सेव नहीं हो सका: %s", "அந்த அலர்ட்டைச் சேமிக்க முடியவில்லை: %s"},
	"wa.b.createalert": {"Create alert", "अलर्ट बनाएँ", "அலர்ட் உருவாக்கு"},
	"wa.b.stopalert":   {"Stop an alert", "अलर्ट बंद करें", "அலர்ட் நிறுத்து"},
	"wa.m.alerts":      {"My alerts", "मेरे अलर्ट", "என் அலர்ட்கள்"},
	"wa.m.alerts.d":    {"Payments, stock, dues, cash, bills", "भुगतान, स्टॉक, बकाया, कैश, बिल", "பணம், சரக்கு, நிலுவை, ரொக்கம், பில்கள்"},
}

func init() {
	for k, v := range alCat {
		if _, dup := cat[k]; dup {
			panic("i18n: duplicate key " + k)
		}
		cat[k] = v
	}
}
