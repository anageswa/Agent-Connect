"use strict";
// Interface translations. Keys are the English UI strings in app.js; values are
// [Hindi, Tamil]. Only exact matches of the app's own labels are translated,
// never data (party names, narrations, amounts).
const DICT = {
  // navigation & shell
  "Dashboard": ["डैशबोर्ड", "முகப்பு"], "Ask": ["पूछें", "கேளுங்கள்"], "CFO desk": ["CFO डेस्क", "நிதி மேசை"], "Reports": ["रिपोर्ट", "அறிக்கைகள்"],
  "Entries": ["एंट्रियाँ", "பதிவுகள்"], "Bank reco": ["बैंक मिलान", "வங்கி ஒத்திசைவு"], "Quotes": ["कोटेशन", "விலைப்புள்ளிகள்"], "Packs": ["पैक्स", "தொகுப்புகள்"],
  "Reminders": ["रिमाइंडर", "நினைவூட்டல்கள்"], "Audit trail": ["ऑडिट ट्रेल", "தணிக்கைப் பதிவு"], "AI usage": ["AI उपयोग", "AI பயன்பாடு"], "Settings": ["सेटिंग्स", "அமைப்புகள்"],
  "Theme": ["थीम", "தோற்றம்"], "Sign out": ["साइन आउट", "வெளியேறு"], "Loading…": ["लोड हो रहा है…", "ஏற்றுகிறது…"], "just now": ["अभी", "இப்போது"],
  "Company": ["कंपनी", "நிறுவனம்"], "Language": ["भाषा", "மொழி"], "Toggle dark mode": ["डार्क मोड", "இருண்ட தோற்றம்"],
  // login
  "Sign in": ["साइन इन", "உள்நுழை"], "Password": ["पासवर्ड", "கடவுச்சொல்"], "Your Tally books, answered.": ["आपके Tally खाते, आपके सवालों के जवाब।", "உங்கள் Tally கணக்குகள், உங்கள் கேள்விகளுக்குப் பதில்கள்."],
  "Demo accounts:": ["डेमो खाते:", "டெமோ கணக்குகள்:"], "Rahul is the owner (approves entries); Priya is the accountant (drafts them).": ["राहुल मालिक हैं (एंट्री मंज़ूर करते हैं); प्रिया अकाउंटेंट हैं (ड्राफ़्ट करती हैं)।", "ராகுல் உரிமையாளர் (பதிவுகளை ஒப்புதல் அளிப்பவர்); பிரியா கணக்காளர் (வரைவு செய்பவர்)."],
  "Demo data — resets nightly.": ["डेमो डेटा — हर रात रीसेट होता है।", "டெமோ தரவு — ஒவ்வொரு இரவும் மீட்டமைக்கப்படும்."],
  "Get AgentLayer on your home screen.": ["AgentLayer को अपनी होम स्क्रीन पर लाएँ।", "AgentLayer-ஐ உங்கள் முகப்புத் திரையில் சேர்க்கவும்."],
  "To install: tap Share, then Add to Home Screen.": ["इंस्टॉल करने के लिए: Share दबाएँ, फिर Add to Home Screen चुनें।", "நிறுவ: Share-ஐத் தட்டி, Add to Home Screen என்பதைத் தேர்ந்தெடுக்கவும்."],
  "Dismiss": ["बंद करें", "மூடு"],
  "Enter the code from your authenticator app.": ["ऑथेंटिकेटर ऐप का कोड डालें।", "அங்கீகார செயலியில் உள்ள குறியீட்டை உள்ளிடவும்."], "Verify": ["सत्यापित करें", "சரிபார்"], "6-digit code": ["6 अंकों का कोड", "6 இலக்க குறியீடு"],
  "Welcome back": ["फिर से स्वागत है", "மீண்டும் வருக"], "Sign in to your company's books.": ["अपनी कंपनी के खातों में साइन इन करें।", "உங்கள் நிறுவனக் கணக்குகளில் உள்நுழையுங்கள்."],
  "Ask in Tamil, Hindi or English. Every figure comes from your Tally data.": ["तमिल, हिन्दी या अंग्रेज़ी में पूछें। हर आँकड़ा आपके Tally डेटा से आता है।", "தமிழ், இந்தி அல்லது ஆங்கிலத்தில் கேளுங்கள். ஒவ்வொரு எண்ணும் உங்கள் Tally தரவிலிருந்து வருகிறது."],
  "Nothing reaches Tally until an owner approves and signs it.": ["मालिक की मंज़ूरी और हस्ताक्षर के बिना Tally में कुछ नहीं जाता।", "உரிமையாளர் ஒப்புதல் அளித்து கையொப்பமிடும் வரை எதுவும் Tally-க்குச் செல்லாது."],
  "Each company's data is kept separate and encrypted in transit.": ["हर कंपनी का डेटा अलग रखा जाता है और भेजते समय एन्क्रिप्ट होता है।", "ஒவ்வொரு நிறுவனத்தின் தரவும் தனியாக வைக்கப்பட்டு, அனுப்பும்போது குறியாக்கம் செய்யப்படுகிறது."],
  "Works with TallyPrime": ["TallyPrime के साथ काम करता है", "TallyPrime உடன் இயங்குகிறது"],
  "owner": ["मालिक", "உரிமையாளர்"], "accountant": ["अकाउंटेंट", "கணக்காளர்"], "viewer": ["दर्शक", "பார்வையாளர்"],
  "Ask about your books": ["अपने खातों के बारे में पूछें", "உங்கள் கணக்குகள் பற்றிக் கேளுங்கள்"],
  "Try one of these, or type your own question.": ["इनमें से कोई चुनें, या अपना सवाल लिखें।", "இவற்றில் ஒன்றை முயற்சிக்கவும், அல்லது உங்கள் கேள்வியைத் தட்டச்சு செய்யவும்."],
  "Sign & add device": ["साइन करें और डिवाइस जोड़ें", "கையொப்பமிட்டுச் சாதனத்தைச் சேர்"],
  "Approval devices": ["मंज़ूरी डिवाइस", "ஒப்புதல் சாதனங்கள்"], "primary": ["मुख्य", "முதன்மை"], "waiting": ["इंतज़ार में", "காத்திருக்கிறது"], "active": ["सक्रिय", "செயலில்"],
  "Add this device": ["यह डिवाइस जोड़ें", "இந்தச் சாதனத்தைச் சேர்"], "Remove": ["हटाएँ", "நீக்கு"], "This device": ["यह डिवाइस", "இந்தச் சாதனம்"],
  "Devices that can approve entries for you. Your primary device is the one pinned on the Tally PC; other devices must be added from it.": ["वे डिवाइस जो आपकी ओर से एंट्री मंज़ूर कर सकती हैं। मुख्य डिवाइस वही है जो Tally PC पर दर्ज है; बाकी डिवाइस उसी से जोड़ी जाती हैं।", "உங்கள் சார்பில் பதிவுகளுக்கு ஒப்புதல் அளிக்கக்கூடிய சாதனங்கள். Tally கணினியில் பதிவு செய்யப்பட்டது உங்கள் முதன்மைச் சாதனம்; மற்ற சாதனங்களை அதிலிருந்துதான் சேர்க்க வேண்டும்."],
  "No approval devices yet. The first time you approve an entry, this browser becomes your primary device.": ["अभी कोई मंज़ूरी डिवाइस नहीं है। पहली बार एंट्री मंज़ूर करते ही यह ब्राउज़र आपकी मुख्य डिवाइस बन जाएगा।", "இன்னும் ஒப்புதல் சாதனம் இல்லை. முதல் முறை ஒப்புதல் அளிக்கும்போது இந்த உலாவி உங்கள் முதன்மைச் சாதனமாகும்."],
  "Add this device as an approval device?": ["इस डिवाइस को मंज़ूरी डिवाइस के रूप में जोड़ें?", "இந்தச் சாதனத்தை ஒப்புதல் சாதனமாகச் சேர்க்கவா?"],
  "Only add a device you are holding yourself. The Tally PC will check this approval from your primary device before trusting it.": ["सिर्फ़ वही डिवाइस जोड़ें जो आपके हाथ में है। Tally PC भरोसा करने से पहले आपकी मुख्य डिवाइस की यह मंज़ूरी जाँचेगा।", "நீங்களே கையில் வைத்திருக்கும் சாதனத்தை மட்டும் சேர்க்கவும். நம்புவதற்கு முன் Tally கணினி உங்கள் முதன்மைச் சாதனத்தின் இந்த ஒப்புதலைச் சரிபார்க்கும்."],
  "Remove this device?": ["यह डिवाइस हटाएँ?", "இந்தச் சாதனத்தை நீக்கவா?"],
  "It can't approve anything after this. Entries it already approved still go to Tally.": ["इसके बाद यह कुछ भी मंज़ूर नहीं कर पाएगी। जो एंट्रियाँ यह पहले मंज़ूर कर चुकी है, वे Tally में जाएँगी।", "இதன் பிறகு இது எதற்கும் ஒப்புதல் அளிக்க முடியாது. ஏற்கனவே ஒப்புதல் அளித்த பதிவுகள் Tally-க்குச் செல்லும்."],
  "This device can't approve yet. On your primary device, open Settings → Approval devices and tap “Add this device”. You'll also get a WhatsApp alert.": ["यह डिवाइस अभी मंज़ूरी नहीं दे सकती। अपनी मुख्य डिवाइस पर सेटिंग्स → मंज़ूरी डिवाइस खोलें और “यह डिवाइस जोड़ें” दबाएँ। आपको WhatsApp पर भी सूचना मिलेगी।", "இந்தச் சாதனம் இன்னும் ஒப்புதல் அளிக்க முடியாது. உங்கள் முதன்மைச் சாதனத்தில் அமைப்புகள் → ஒப்புதல் சாதனங்கள் திறந்து “இந்தச் சாதனத்தைச் சேர்” தட்டவும். WhatsApp-இலும் அறிவிப்பு வரும்."],
  "Open this page in Chrome or Safari to approve: tap the menu and choose “Open in browser”. Approval keys aren't kept in WhatsApp's built-in browser.": ["मंज़ूर करने के लिए यह पेज Chrome या Safari में खोलें: मेनू दबाएँ और “ब्राउज़र में खोलें” चुनें। WhatsApp के अंदर वाले ब्राउज़र में मंज़ूरी की कुंजी नहीं रखी जाती।", "ஒப்புதல் அளிக்க இந்தப் பக்கத்தை Chrome அல்லது Safari-இல் திறக்கவும்: மெனுவைத் தட்டி “உலாவியில் திற” தேர்ந்தெடுக்கவும். WhatsApp-இன் உள் உலாவியில் ஒப்புதல் சாவிகள் வைக்கப்படுவதில்லை."],
  "Use the whole app on WhatsApp: questions, reports, entries, bills, bank statements, quotes and reminders. Approving an entry opens this app on your phone, where it is signed on your device.": ["पूरा ऐप WhatsApp पर: सवाल, रिपोर्ट, एंट्री, बिल, बैंक स्टेटमेंट, कोटेशन और रिमाइंडर। एंट्री मंज़ूर करने पर आपके फ़ोन पर यह ऐप खुलता है, जहाँ आपकी डिवाइस पर साइन होता है।", "முழு செயலியும் WhatsApp-இல்: கேள்விகள், அறிக்கைகள், பதிவுகள், பில்கள், வங்கி அறிக்கைகள், விலைப்புள்ளிகள், நினைவூட்டல்கள். பதிவுக்கு ஒப்புதல் அளிக்கும்போது உங்கள் தொலைபேசியில் இந்தச் செயலி திறந்து, உங்கள் சாதனத்திலேயே கையொப்பமிடப்படும்."],
  "More": ["और", "மேலும்"], "Alerts": ["अलर्ट", "அலர்ட்கள்"], "My alerts": ["मेरे अलर्ट", "என் அலர்ட்கள்"], "Dismiss": ["हटाएँ", "மூடு"], "Stop": ["बंद करें", "நிறுத்து"], "No alerts yet.": ["अभी कोई अलर्ट नहीं।", "இன்னும் அலர்ட் இல்லை."],
  "Alert saved. You'll be told here and on WhatsApp.": ["अलर्ट सेव हो गया। आपको यहाँ और WhatsApp पर बताया जाएगा।", "அலர்ட் சேமிக்கப்பட்டது. இங்கும் WhatsApp-இலும் தெரிவிக்கப்படும்."],
  "Alert saved. It's already true right now; you'll be told the next time it happens.": ["अलर्ट सेव हो गया। यह अभी से सच है; अगली बार ऐसा होने पर बताया जाएगा।", "அலர்ட் சேமிக்கப்பட்டது. இது இப்போதே உண்மை; அடுத்த முறை நடக்கும்போது தெரிவிக்கப்படும்."],
  "Alerts are checked after every Tally sync. Create one by asking, e.g. “remind me when I receive payment from Sharma Traders”.": ["हर Tally सिंक के बाद अलर्ट जाँचे जाते हैं। पूछकर बनाएँ, जैसे “जब Sharma Traders से पेमेंट आए तो बताना”।", "ஒவ்வொரு Tally ஒத்திசைவுக்குப் பிறகும் அலர்ட்கள் சரிபார்க்கப்படும். கேட்டு உருவாக்குங்கள், எ.கா. “Sharma Traders-இடமிருந்து பணம் வந்தா சொல்லு”."], "Install app": ["ऐप इंस्टॉल करें", "செயலியை நிறுவு"], "Choose bill photos or PDFs": ["बिल की फ़ोटो या PDF चुनें", "பில் புகைப்படம் அல்லது PDF தேர்வு"], "Choose statement CSV": ["स्टेटमेंट CSV चुनें", "அறிக்கை CSV தேர்வு"],
  // dashboard
  "Bank & cash": ["बैंक और कैश", "வங்கி & ரொக்கம்"], "Customers owe you": ["ग्राहकों से लेना है", "வாடிக்கையாளர்கள் தர வேண்டியது"], "You owe suppliers": ["सप्लायर्स को देना है", "சப்ளையர்களுக்குத் தர வேண்டியது"],
  "Sales (FY to date)": ["बिक्री (वित्त वर्ष अब तक)", "விற்பனை (நிதியாண்டு இதுவரை)"], "as of today": ["आज तक", "இன்று வரை"], "none over 90 days": ["90 दिन से पुराना कुछ नहीं", "90 நாளுக்கு மேல் எதுவும் இல்லை"],
  "Sales vs purchases by month": ["महीनेवार बिक्री बनाम ख़रीद", "மாதவாரி விற்பனை vs கொள்முதல்"], "Receivables by age (days)": ["उम्र के हिसाब से बकाया (दिन)", "காலவாரி நிலுவை (நாட்கள்)"],
  "Recent entries": ["हाल की एंट्रियाँ", "சமீபத்திய பதிவுகள்"], "Largest dues": ["सबसे बड़े बकाये", "அதிக நிலுவைகள்"], "Send reminders →": ["रिमाइंडर भेजें →", "நினைவூட்டல் அனுப்பு →"],
  "Table": ["तालिका", "அட்டவணை"], "Chart": ["चार्ट", "வரைபடம்"], "Sales": ["बिक्री", "விற்பனை"], "Purchases": ["ख़रीद", "கொள்முதல்"], "Expenses": ["ख़र्च", "செலவுகள்"],
  // tables (common headers)
  "Date": ["तारीख़", "தேதி"], "Type": ["प्रकार", "வகை"], "No.": ["नं.", "எண்"], "Party": ["पार्टी", "தரப்பு"], "Party / narration": ["पार्टी / विवरण", "தரப்பு / விவரம்"],
  "Narration": ["विवरण", "விவரம்"], "Amount": ["राशि", "தொகை"], "Customer": ["ग्राहक", "வாடிக்கையாளர்"], "Supplier": ["सप्लायर", "சப்ளையர்"], "Outstanding": ["बकाया", "நிலுவை"],
  "Oldest": ["सबसे पुराना", "பழையது"], "Month": ["महीना", "மாதம்"], "Debit": ["डेबिट", "பற்று"], "Credit": ["क्रेडिट", "வரவு"], "Balance": ["बैलेंस", "இருப்பு"],
  "Vouchers": ["वाउचर", "வவுச்சர்கள்"], "Ledger": ["लेजर", "கணக்கு"], "Group": ["समूह", "குழு"], "Total": ["कुल", "மொத்தம்"], "Status": ["स्थिति", "நிலை"], "Value": ["मूल्य", "மதிப்பு"],
  "Check": ["जाँच", "சோதனை"], "Detail": ["विवरण", "விவரம்"], "Item": ["आइटम", "பொருள்"], "Age": ["उम्र", "காலம்"], "Account": ["खाता", "கணக்கு"], "Expense head": ["ख़र्च मद", "செலவுத் தலைப்பு"],
  "Last payment": ["आख़िरी भुगतान", "கடைசி செலுத்துதல்"], "Line": ["मद", "வரி"], "Due": ["देय", "செலுத்த வேண்டிய தேதி"], "When": ["कब", "எப்போது"], "Who": ["कौन", "யார்"], "What": ["क्या", "என்ன"],
  "Details": ["विवरण", "விவரங்கள்"], "Week": ["हफ़्ता", "வாரம்"], "Opening": ["शुरुआती", "தொடக்கம்"], "Closing": ["अंतिम", "இறுதி"], "Other": ["अन्य", "பிற"],
  // ask
  "Instant · from your books": ["तुरंत · आपके खातों से", "உடனடி · உங்கள் கணக்குகளிலிருந்து"], "Instant · cached": ["तुरंत · सहेजा हुआ", "உடனடி · சேமிக்கப்பட்டது"],
  "Smart match": ["स्मार्ट मिलान", "புத்திசாலிப் பொருத்தம்"], "AI analysis": ["AI विश्लेषण", "AI பகுப்பாய்வு"], "Where these numbers come from": ["ये आँकड़े कहाँ से आए", "இந்த எண்கள் எங்கிருந்து வந்தன"],
  "Looking at your books…": ["आपके खाते देख रहा हूँ…", "உங்கள் கணக்குகளைப் பார்க்கிறேன்…"], "New conversation": ["नई बातचीत", "புதிய உரையாடல்"],
  "Answers are computed from your synced Tally data; AI only explains them.": ["जवाब आपके Tally डेटा से गणना किए जाते हैं; AI सिर्फ़ समझाता है।", "பதில்கள் உங்கள் Tally தரவிலிருந்து கணக்கிடப்படுகின்றன; AI விளக்கம் மட்டுமே தருகிறது."],
  "Send payment reminders": ["भुगतान रिमाइंडर भेजें", "செலுத்தும் நினைவூட்டல் அனுப்பு"], "Open reminders": ["रिमाइंडर खोलें", "நினைவூட்டல்களைத் திற"], "Draft this entry": ["यह एंट्री ड्राफ़्ट करें", "இந்தப் பதிவை வரைவு செய்"],
  "AI analysis is unavailable right now, so this is the closest standard answer.": ["AI विश्लेषण अभी उपलब्ध नहीं, इसलिए यह सबसे नज़दीकी मानक जवाब है।", "AI பகுப்பாய்வு இப்போது கிடைக்கவில்லை; இது அருகிலுள்ள நிலையான பதில்."],
  "This month's AI analysis limit is reached; standard answers still work.": ["इस महीने की AI सीमा पूरी; मानक जवाब अब भी मिलेंगे।", "இந்த மாத AI வரம்பு முடிந்தது; நிலையான பதில்கள் தொடர்ந்து கிடைக்கும்."],
  "AI is off on this server (no API key). Standard questions are answered instantly from your books; open-ended analysis needs Claude.": ["इस सर्वर पर AI बंद है। मानक सवालों के जवाब तुरंत मिलते हैं; विस्तृत विश्लेषण के लिए Claude चाहिए।", "இந்த சர்வரில் AI முடக்கப்பட்டுள்ளது. நிலையான கேள்விகளுக்கு உடனடி பதில்; விரிவான பகுப்பாய்வுக்கு Claude தேவை."],
  "Question": ["सवाल", "கேள்வி"],
  // CFO desk
  "Cash today": ["आज का कैश", "இன்றைய ரொக்கம்"], "bank and cash": ["बैंक और कैश", "வங்கி மற்றும் ரொக்கம்"], "Lowest in 13 weeks": ["13 हफ़्तों में न्यूनतम", "13 வாரங்களில் குறைந்தபட்சம்"],
  "Customers pay in": ["ग्राहक भुगतान करते हैं", "வாடிக்கையாளர்கள் செலுத்தும் காலம்"], "You pay suppliers in": ["आप सप्लायर्स को भुगतान करते हैं", "சப்ளையர்களுக்கு நீங்கள் செலுத்தும் காலம்"],
  "Three things to do this week": ["इस हफ़्ते के तीन काम", "இந்த வாரம் செய்ய வேண்டிய மூன்று"], "Health check": ["स्वास्थ्य जाँच", "நிதி ஆரோக்கியச் சோதனை"],
  "13-week cash forecast": ["13 हफ़्ते का कैश अनुमान", "13 வார பண முன்கணிப்பு"], "Assumptions": ["मान्यताएँ", "அனுமானங்கள்"], "What if…": ["अगर ऐसा हो तो…", "இப்படி நடந்தால்…"],
  "Customer pays late:": ["ग्राहक देर से भुगतान करे:", "வாடிக்கையாளர் தாமதமாகச் செலுத்தினால்:"], "by weeks": ["हफ़्ते", "வாரங்கள்"], "New monthly cost ₹": ["नया मासिक ख़र्च ₹", "புதிய மாதச் செலவு ₹"],
  "Big order ₹": ["बड़ा ऑर्डर ₹", "பெரிய ஆர்டர் ₹"], "collected in week": ["वसूली हफ़्ते में", "வசூலாகும் வாரம்"], "Offer early-pay discount to:": ["जल्द भुगतान छूट दें:", "முன்கூட்டிச் செலுத்தும் தள்ளுபடி:"],
  "discount %": ["छूट %", "தள்ளுபடி %"], " Stress test: no new sales": [" स्ट्रेस टेस्ट: नई बिक्री नहीं", " அழுத்தச் சோதனை: புதிய விற்பனை இல்லை"], "Run scenario": ["परिदृश्य चलाएँ", "சூழ்நிலையை இயக்கு"],
  "Reset": ["रीसेट", "மீட்டமை"], "Ask AI to explain": ["AI से समझें", "AI விளக்கம் கேள்"], "Send reminder →": ["रिमाइंडर भेजें →", "நினைவூட்டல் அனுப்பு →"], "Draft payment": ["भुगतान ड्राफ़्ट करें", "செலுத்துதலை வரைவு செய்"],
  "DSO": ["DSO", "DSO"], "Collections": ["वसूली", "வசூல்"], "New sales": ["नई बिक्री", "புதிய விற்பனை"], "Suppliers": ["सप्लायर्स", "சப்ளையர்கள்"], "New purchases": ["नई ख़रीद", "புதிய கொள்முதல்"],
  // reports
  "Receipt": ["प्राप्ति", "வரவு"], "Payment": ["भुगतान", "செலுத்துதல்"], "Purchase": ["ख़रीद", "கொள்முதல்"], "Journal": ["जर्नल", "பத்திரிகை"], "Contra": ["कॉन्ट्रा", "கான்ட்ரா"],
  "Sales Order": ["सेल्स ऑर्डर", "விற்பனை ஆர்டர்"], "✓ good": ["✓ अच्छा", "✓ நன்று"], "! warn": ["! सावधान", "! எச்சரிக்கை"], "✕ bad": ["✕ ख़राब", "✕ மோசம்"],
  "· owner": ["· मालिक", "· உரிமையாளர்"], "· accountant": ["· अकाउंटेंट", "· கணக்காளர்"], "· viewer": ["· दर्शक", "· பார்வையாளர்"],
  "Stress test: no new sales": ["स्ट्रेस टेस्ट: नई बिक्री नहीं", "அழுத்தச் சோதனை: புதிய விற்பனை இல்லை"],
  "Profit & loss": ["लाभ-हानि", "லாப நட்டம்"], "Balance sheet": ["बैलेंस शीट", "இருப்புநிலைக் குறிப்பு"], "Trial balance": ["ट्रायल बैलेंस", "இருப்பாய்வு"], "Cash flow": ["कैश फ़्लो", "பணப் புழக்கம்"],
  "Receivables": ["लेनदारी", "வரவேண்டியவை"], "Payables": ["देनदारी", "செலுத்தவேண்டியவை"], "GST": ["GST", "GST"], "Stock": ["स्टॉक", "சரக்கு"], "Registers": ["रजिस्टर", "பதிவேடுகள்"],
  "Day book": ["डे बुक", "நாள் பதிவேடு"], "Ledger statement": ["लेजर स्टेटमेंट", "கணக்கு அறிக்கை"], "From": ["से", "முதல்"], "to": ["तक", "வரை"], "As of": ["तारीख़ तक", "தேதி வரை"],
  "Choose a ledger…": ["लेजर चुनें…", "கணக்கைத் தேர்ந்தெடுக்கவும்…"], "Pick a ledger to see its statement.": ["स्टेटमेंट देखने के लिए लेजर चुनें।", "அறிக்கையைப் பார்க்க ஒரு கணக்கைத் தேர்ந்தெடுக்கவும்."],
  "Export receivables CSV": ["लेनदारी CSV निर्यात", "வரவேண்டியவை CSV ஏற்றுமதி"], "Liabilities": ["देनदारियाँ", "பொறுப்புகள்"], "Assets": ["संपत्तियाँ", "சொத்துகள்"],
  "Gross profit": ["सकल लाभ", "மொத்த லாபம்"], "Net profit": ["शुद्ध लाभ", "நிகர லாபம்"], "Other income": ["अन्य आय", "பிற வருமானம்"], "Direct expenses": ["प्रत्यक्ष ख़र्च", "நேரடிச் செலவுகள்"],
  "Indirect expenses": ["अप्रत्यक्ष ख़र्च", "மறைமுகச் செலவுகள்"], "Taxable sales": ["कर योग्य बिक्री", "வரிக்குட்பட்ட விற்பனை"], "Output tax": ["आउटपुट टैक्स", "வெளியீட்டு வரி"],
  "Input credit": ["इनपुट क्रेडिट", "உள்ளீட்டு வரவு"], "Net payable": ["शुद्ध देय", "நிகர செலுத்த வேண்டியது"], "Closing qty": ["अंतिम मात्रा", "இறுதி அளவு"], "Avg cost": ["औसत लागत", "சராசரி விலை"],
  "Last sale": ["आख़िरी बिक्री", "கடைசி விற்பனை"], "✓ moving": ["✓ बिक रहा", "✓ விற்கிறது"], "! slow": ["! धीमा", "! மெதுவாக"], "✕ dead": ["✕ डेड", "✕ விற்கவில்லை"],
  "✓ Debits equal credits": ["✓ डेबिट = क्रेडिट", "✓ பற்று = வரவு"], "Voucher type": ["वाउचर प्रकार", "வவுச்சர் வகை"], "Expenses last month": ["पिछले महीने का ख़र्च", "கடந்த மாதச் செலவு"],
  // entries
  "Upload supplier bills": ["सप्लायर बिल अपलोड करें", "சப்ளையர் பில்களைப் பதிவேற்றவும்"], "Read bills": ["बिल पढ़ें", "பில்களைப் படி"],
  "Photos or PDFs, up to 5 × 10 MB. AI reads them; GST maths is double-checked; files aren't stored.": ["फ़ोटो या PDF, 5 × 10 MB तक। AI पढ़ता है; GST गणना दोबारा जाँची जाती है; फ़ाइलें सहेजी नहीं जातीं।", "புகைப்படம் அல்லது PDF, 5 × 10 MB வரை. AI படிக்கிறது; GST கணக்கு மறுசரிபார்க்கப்படுகிறது; கோப்புகள் சேமிக்கப்படுவதில்லை."],
  "Tally ledgers:": ["Tally लेजर:", "Tally லெட்ஜர்கள்:"], "Check and correct before submitting": ["भेजने से पहले जाँचें और सुधारें", "அனுப்பும் முன் சரிபார்த்துத் திருத்தவும்"],
  "Edited — re-checked against your books": ["बदला गया — खातों से दोबारा जाँचा गया", "திருத்தப்பட்டது — உங்கள் கணக்குகளுடன் மீண்டும் சரிபார்க்கப்பட்டது"],
  "Amount (₹)": ["राशि (₹)", "தொகை (₹)"], "Bank / cash": ["बैंक / नकद", "வங்கி / ரொக்கம்"],
  "Draft an entry": ["एंट्री ड्राफ़्ट करें", "பதிவை வரைவு செய்யவும்"], "Preview": ["पूर्वावलोकन", "முன்னோட்டம்"], "Submit for approval": ["मंज़ूरी के लिए भेजें", "ஒப்புதலுக்கு அனுப்பு"],
  "Submit purchase for approval": ["ख़रीद मंज़ूरी के लिए भेजें", "கொள்முதலை ஒப்புதலுக்கு அனுப்பு"], "Sent for approval": ["मंज़ूरी के लिए भेजा", "ஒப்புதலுக்கு அனுப்பப்பட்டது"],
  "Payments and receipts. You review it, an owner approves it, then it posts to Tally.": ["भुगतान और प्राप्तियाँ। आप जाँचें, मालिक मंज़ूर करें, फिर Tally में पोस्ट।", "செலுத்துதல் மற்றும் வரவுகள். நீங்கள் சரிபார்க்கிறீர்கள், உரிமையாளர் ஒப்புதல் அளிக்கிறார், பிறகு Tally-இல் பதிவாகும்."],
  "Sent for approval. Nothing reaches Tally until an owner signs it.": ["मंज़ूरी के लिए भेजा। मालिक के हस्ताक्षर तक कुछ भी Tally में नहीं जाता।", "ஒப்புதலுக்கு அனுப்பப்பட்டது. உரிமையாளர் கையொப்பமிடும் வரை எதுவும் Tally-க்குச் செல்லாது."],
  "Review & approve": ["जाँचें और मंज़ूर करें", "சரிபார்த்து ஒப்புதல் அளி"], "Reject": ["अस्वीकार", "நிராகரி"], "Waiting for an owner to approve.": ["मालिक की मंज़ूरी का इंतज़ार।", "உரிமையாளர் ஒப்புதலுக்காகக் காத்திருக்கிறது."],
  "You drafted this, so another owner must approve it.": ["यह आपने ड्राफ़्ट किया, इसलिए दूसरा मालिक मंज़ूर करेगा।", "இதை நீங்கள் வரைவு செய்தீர்கள்; வேறொரு உரிமையாளர் ஒப்புதல் அளிக்க வேண்டும்."],
  "No entries yet.": ["अभी कोई एंट्री नहीं।", "இன்னும் பதிவுகள் இல்லை."], "Approve and sign this entry?": ["यह एंट्री मंज़ूर करके हस्ताक्षर करें?", "இந்தப் பதிவை ஒப்புதல் அளித்து கையொப்பமிடவா?"],
  "Sign & approve": ["हस्ताक्षर करें और मंज़ूर करें", "கையொப்பமிட்டு ஒப்புதல் அளி"], "Cancel": ["रद्द करें", "ரத்து செய்"], "OK": ["ठीक है", "சரி"],
  "pending": ["लंबित", "நிலுவையில்"], "approved · posting…": ["मंज़ूर · पोस्ट हो रहा…", "ஒப்புதல் · பதிவாகிறது…"], "posted": ["पोस्ट हुआ", "பதிவானது"], "failed": ["विफल", "தோல்வி"], "rejected": ["अस्वीकृत", "நிராகரிக்கப்பட்டது"],
  "· read by AI": ["· AI ने पढ़ा", "· AI படித்தது"], "· read by rules": ["· नियमों से पढ़ा", "· விதிகளால் படிக்கப்பட்டது"], "Describe the entry": ["एंट्री का विवरण दें", "பதிவை விவரிக்கவும்"],
  "e.g. Paid ₹12,500 to Om Logistics from HDFC  ·  Received 1.2 lakh from Sharma Traders  ·  Electricity bill 8,400 paid yesterday": ["जैसे: HDFC से Om Logistics को ₹12,500 दिए · Sharma Traders से 1.2 लाख मिले", "எ.கா. HDFC-இலிருந்து Om Logistics க்கு ₹12,500 கொடுத்தேன் · Sharma Traders இடமிருந்து 1.2 லட்சம் வந்தது"],
  "Choose up to 5 bills.": ["5 तक बिल चुनें।", "5 பில்கள் வரை தேர்ந்தெடுக்கவும்."],
  // bank reco
  "Reconcile a bank statement": ["बैंक स्टेटमेंट का मिलान करें", "வங்கி அறிக்கையை ஒத்திசைக்கவும்"], "Reconcile": ["मिलान करें", "ஒத்திசை"],
  "Export your statement as CSV from net banking. It is read in this browser; only dates, descriptions and amounts are sent for matching. Missing entries become drafts that an owner approves.": ["नेट बैंकिंग से स्टेटमेंट CSV में निकालें। यह इसी ब्राउज़र में पढ़ा जाता है; सिर्फ़ तारीख़, विवरण और राशि मिलान के लिए भेजे जाते हैं। छूटी एंट्रियाँ ड्राफ़्ट बनती हैं जिन्हें मालिक मंज़ूर करता है।", "நெட் பேங்கிங்கிலிருந்து அறிக்கையை CSV ஆக எடுங்கள். இது இந்த உலாவியிலேயே படிக்கப்படுகிறது; தேதி, விவரம், தொகை மட்டுமே பொருத்துவதற்கு அனுப்பப்படும். விடுபட்ட பதிவுகள் உரிமையாளர் ஒப்புதலுக்கான வரைவுகளாகும்."],
  "Matched": ["मिलान हुआ", "பொருந்தியவை"], "In statement, not in books": ["स्टेटमेंट में, खातों में नहीं", "அறிக்கையில் உள்ளது, கணக்கில் இல்லை"], "In books, not in statement": ["खातों में, स्टेटमेंट में नहीं", "கணக்கில் உள்ளது, அறிக்கையில் இல்லை"],
  "In the statement but not in Tally": ["स्टेटमेंट में है पर Tally में नहीं", "அறிக்கையில் உள்ளது ஆனால் Tally-இல் இல்லை"], "In Tally but not on the statement": ["Tally में है पर स्टेटमेंट में नहीं", "Tally-இல் உள்ளது ஆனால் அறிக்கையில் இல்லை"],
  "Nothing missing.": ["कुछ भी छूटा नहीं।", "எதுவும் விடுபடவில்லை."], "Everything in Tally cleared the bank.": ["Tally की सब एंट्रियाँ बैंक में आ गईं।", "Tally-இல் உள்ள அனைத்தும் வங்கியில் தீர்வாகியுள்ளன."],
  "Draft entry": ["एंट्री ड्राफ़्ट करें", "பதிவை வரைவு செய்"], "Draft (pick party)": ["ड्राफ़्ट (पार्टी चुनें)", "வரைவு (தரப்பைத் தேர்வு செய்)"], "Description": ["विवरण", "விவரம்"],
  "Statement date": ["स्टेटमेंट तारीख़", "அறிக்கை தேதி"], "Tally date": ["Tally तारीख़", "Tally தேதி"], "Voucher": ["वाउचर", "வவுச்சர்"],
  // quotes
  "New quotation": ["नया कोटेशन", "புதிய விலைப்புள்ளி"], "Quotations": ["कोटेशन", "விலைப்புள்ளிகள்"], "+ Line": ["+ लाइन", "+ வரி"], "Save quotation": ["कोटेशन सहेजें", "விலைப்புள்ளியைச் சேமி"],
  "Qty": ["मात्रा", "அளவு"], "Rate": ["दर", "விலை"], "Disc %": ["छूट %", "தள்ளுபடி %"], "Print / PDF": ["प्रिंट / PDF", "அச்சு / PDF"], "Convert to sales order": ["सेल्स ऑर्डर बनाएँ", "விற்பனை ஆர்டராக மாற்று"],
  "No quotations yet.": ["अभी कोई कोटेशन नहीं।", "இன்னும் விலைப்புள்ளிகள் இல்லை."], "Notes / terms (optional)": ["नोट्स / शर्तें (वैकल्पिक)", "குறிப்புகள் / நிபந்தனைகள் (விருப்பம்)"], "open": ["खुला", "திறந்தது"], "ordered": ["ऑर्डर हुआ", "ஆர்டர் ஆனது"],
  // packs
  "Download a pack": ["पैक डाउनलोड करें", "தொகுப்பைப் பதிவிறக்கு"], "MIS pack (Excel)": ["MIS पैक (Excel)", "MIS தொகுப்பு (Excel)"], "Dunning pack": ["वसूली पैक", "வசூல் தொகுப்பு"],
  "Close checklist": ["क्लोज़ चेकलिस्ट", "மாத முடிவுச் சரிபார்ப்பு"], "Built from the same reports you see in the app, so the numbers always agree.": ["ऐप की उन्हीं रिपोर्टों से बना, इसलिए आँकड़े हमेशा मेल खाते हैं।", "செயலியில் உள்ள அதே அறிக்கைகளிலிருந்து உருவாக்கப்படுகிறது; எனவே எண்கள் எப்போதும் பொருந்தும்."],
  "Month-end close checklist": ["महीने के अंत की चेकलिस्ट", "மாத முடிவுச் சரிபார்ப்புப் பட்டியல்"], "Schedules": ["शेड्यूल", "அட்டவணைகள்"], "Schedule": ["शेड्यूल करें", "அட்டவணைப்படுத்து"],
  "Generated files": ["बनी फ़ाइलें", "உருவான கோப்புகள்"], "Download": ["डाउनलोड", "பதிவிறக்கு"], "Remove": ["हटाएँ", "நீக்கு"], "No schedules.": ["कोई शेड्यूल नहीं।", "அட்டவணைகள் இல்லை."],
  "Pack": ["पैक", "தொகுப்பு"], "Last run": ["आख़िरी बार", "கடைசியாக இயங்கியது"], "File": ["फ़ाइल", "கோப்பு"], "Created": ["बनाया", "உருவாக்கப்பட்டது"], "not yet": ["अभी नहीं", "இன்னும் இல்லை"],
  "MIS pack": ["MIS पैक", "MIS தொகுப்பு"], "Monthly on day": ["हर महीने, तारीख़", "மாதந்தோறும், தேதி"], "Weekly on weekday (1=Mon)": ["हर हफ़्ते, दिन (1=सोम)", "வாரந்தோறும், நாள் (1=திங்கள்)"],
  "✓ done": ["✓ पूरा", "✓ முடிந்தது"], "! attention": ["! ध्यान दें", "! கவனிக்கவும்"], "○ manual": ["○ मैन्युअल", "○ கைமுறை"],
  // reminders
  "WhatsApp": ["WhatsApp", "WhatsApp"], "Email": ["ईमेल", "மின்னஞ்சல்"], "Copy": ["कॉपी", "நகலெடு"], "Copied": ["कॉपी हुआ", "நகலெடுக்கப்பட்டது"], "Share statement": ["स्टेटमेंट शेयर करें", "அறிக்கையைப் பகிர்"],
  "Link copied (7 days)": ["लिंक कॉपी हुआ (7 दिन)", "இணைப்பு நகலெடுக்கப்பட்டது (7 நாட்கள்)"], "Message preview": ["संदेश पूर्वावलोकन", "செய்தி முன்னோட்டம்"], "Overdue (30+ d)": ["ओवरड्यू (30+ दिन)", "தாமதம் (30+ நாள்)"],
  // audit & usage
  "Activity": ["गतिविधि", "செயல்பாடு"], "Sync from Tally": ["Tally से सिंक", "Tally ஒத்திசைவு"], "Device": ["डिवाइस", "சாதனம்"], "Kind": ["प्रकार", "வகை"], "Records": ["रिकॉर्ड", "பதிவுகள்"],
  "Accepted": ["स्वीकृत", "ஏற்கப்பட்டவை"], "Stale": ["पुराने", "பழையவை"], "Deleted": ["हटाए", "நீக்கப்பட்டவை"], "Signed in": ["साइन इन", "உள்நுழைந்தார்"], "Failed sign-in": ["साइन इन विफल", "உள்நுழைவு தோல்வி"],
  "Drafted entry": ["एंट्री ड्राफ़्ट की", "பதிவு வரைவு"], "Approved & signed": ["मंज़ूर और हस्ताक्षरित", "ஒப்புதல் & கையொப்பம்"], "Rejected": ["अस्वीकृत", "நிராகரிக்கப்பட்டது"],
  "Posted to Tally": ["Tally में पोस्ट", "Tally-இல் பதிவானது"], "Tally refused": ["Tally ने अस्वीकार किया", "Tally மறுத்தது"], "Registered approval key": ["मंज़ूरी कुंजी दर्ज", "ஒப்புதல் சாவி பதிவு"],
  "AI spend this month": ["इस महीने AI ख़र्च", "இந்த மாத AI செலவு"], "Answers": ["जवाब", "பதில்கள்"], "Avg cost per answer": ["प्रति जवाब औसत लागत", "ஒரு பதிலுக்கான சராசரி செலவு"], "By path": ["रास्ते के हिसाब से", "வழிவாரியாக"],
  // settings
  "Two-step login": ["दो-चरण लॉगिन", "இரு-படி உள்நுழைவு"], "Set up two-step login": ["दो-चरण लॉगिन सेट करें", "இரு-படி உள்நுழைவை அமை"], "Verify & turn on": ["सत्यापित करें और चालू करें", "சரிபார்த்து இயக்கு"], "Turn off": ["बंद करें", "அணை"],
  "✓ Two-step login is on.": ["✓ दो-चरण लॉगिन चालू है।", "✓ இரு-படி உள்நுழைவு இயக்கத்தில் உள்ளது."], "Current code": ["मौजूदा कोड", "தற்போதைய குறியீடு"],
  "Protect your login with a code from Google Authenticator, Microsoft Authenticator or similar.": ["Google Authenticator या Microsoft Authenticator के कोड से अपना लॉगिन सुरक्षित करें।", "Google Authenticator, Microsoft Authenticator போன்றவற்றின் குறியீட்டால் உங்கள் உள்நுழைவைப் பாதுகாக்கவும்."],
  "Scan with your authenticator app, then enter the code it shows.": ["ऑथेंटिकेटर ऐप से स्कैन करें, फिर दिखा कोड डालें।", "அங்கீகார செயலியால் ஸ்கேன் செய்து, காட்டும் குறியீட்டை உள்ளிடவும்."],
  "Get link code": ["लिंक कोड पाएँ", "இணைப்புக் குறியீடு பெறு"], "Unlink": ["अनलिंक करें", "இணைப்பை நீக்கு"],
  "Ask questions on WhatsApp and get answers from your books. Entries can't be drafted or approved on WhatsApp.": ["WhatsApp पर सवाल पूछें और अपने खातों से जवाब पाएँ। WhatsApp पर एंट्री ड्राफ़्ट या मंज़ूर नहीं होती।", "WhatsApp-இல் கேள்வி கேட்டு உங்கள் கணக்குகளிலிருந்து பதில் பெறுங்கள். WhatsApp-இல் பதிவுகளை வரைவு செய்யவோ ஒப்புதல் அளிக்கவோ முடியாது."],
  "WhatsApp chat isn't configured on this server yet (needs a WhatsApp Business account).": ["इस सर्वर पर WhatsApp चैट अभी सेट नहीं है (WhatsApp Business खाता चाहिए)।", "இந்த சர்வரில் WhatsApp அரட்டை இன்னும் அமைக்கப்படவில்லை (WhatsApp Business கணக்கு தேவை)."],
  "Claude & ChatGPT connector (MCP)": ["Claude और ChatGPT कनेक्टर (MCP)", "Claude & ChatGPT இணைப்பி (MCP)"], "Create read-only token": ["केवल-पढ़ने वाला टोकन बनाएँ", "படிக்க-மட்டும் டோக்கன் உருவாக்கு"],
  "Let your own Claude or ChatGPT read this company's reports. Read-only, one company per token, expires in 30 days.": ["अपने Claude या ChatGPT को इस कंपनी की रिपोर्ट पढ़ने दें। केवल पढ़ना, एक टोकन एक कंपनी, 30 दिन में समाप्त।", "உங்கள் Claude அல்லது ChatGPT இந்த நிறுவன அறிக்கைகளைப் படிக்க அனுமதிக்கவும். படிக்க மட்டும், ஒரு டோக்கனுக்கு ஒரு நிறுவனம், 30 நாளில் காலாவதி."],
  "Name": ["नाम", "பெயர்"], "Expires": ["समाप्ति", "காலாவதி"], "Last used": ["आख़िरी उपयोग", "கடைசியாகப் பயன்படுத்தியது"], "never": ["कभी नहीं", "இதுவரை இல்லை"], "Revoke": ["रद्द करें", "திரும்பப் பெறு"],
  "Copy this token now; it won't be shown again:": ["यह टोकन अभी कॉपी करें; दोबारा नहीं दिखेगा:", "இந்த டோக்கனை இப்போதே நகலெடுங்கள்; மீண்டும் காட்டப்படாது:"],
  // notifications
  "Notifications": ["सूचनाएँ", "அறிவிப்புகள்"], "Mark all read": ["सब पढ़ा हुआ करें", "அனைத்தும் படித்ததாக்கு"],
  "No notifications yet. Alerts you create and updates on entries will show up here.": ["अभी कोई सूचना नहीं। आपके अलर्ट और एंट्री के अपडेट यहाँ दिखेंगे।", "இன்னும் அறிவிப்பு இல்லை. நீங்கள் உருவாக்கும் அலர்ட்களும் பதிவு மாற்றங்களும் இங்கே வரும்."],
  "Get these on this device, even when the app is closed.": ["ऐप बंद होने पर भी ये इस डिवाइस पर पाएँ।", "செயலி மூடியிருந்தாலும் இவற்றை இந்தச் சாதனத்தில் பெறுங்கள்."],
  "Turn on": ["चालू करें", "இயக்கு"], "✓ Notifications are on for this device.": ["✓ इस डिवाइस पर सूचनाएँ चालू हैं।", "✓ இந்தச் சாதனத்தில் அறிவிப்புகள் இயக்கப்பட்டன."],
  "On iPhone, first add this app to your Home Screen (Share → Add to Home Screen), then turn on notifications.": ["iPhone पर पहले इस ऐप को होम स्क्रीन पर जोड़ें (Share → Add to Home Screen), फिर सूचनाएँ चालू करें।", "iPhone-இல் முதலில் இந்தச் செயலியை முகப்புத் திரையில் சேர்க்கவும் (Share → Add to Home Screen), பிறகு அறிவிப்புகளை இயக்கவும்."],
  "This browser can't show notifications.": ["यह ब्राउज़र सूचनाएँ नहीं दिखा सकता।", "இந்த உலாவியால் அறிவிப்புகளைக் காட்ட முடியாது."],
  "This browser can't show notifications. Use Chrome, Edge, Firefox or Safari.": ["यह ब्राउज़र सूचनाएँ नहीं दिखा सकता। Chrome, Edge, Firefox या Safari इस्तेमाल करें।", "இந்த உலாவியால் அறிவிப்புகளைக் காட்ட முடியாது. Chrome, Edge, Firefox அல்லது Safari பயன்படுத்துங்கள்."],
  "Open this page in Chrome or Safari to turn on notifications.": ["सूचनाएँ चालू करने के लिए यह पेज Chrome या Safari में खोलें।", "அறிவிப்புகளை இயக்க இந்தப் பக்கத்தை Chrome அல்லது Safari-இல் திறக்கவும்."],
  "Notifications are blocked for this site. Allow them in the browser's site settings, then try again.": ["इस साइट के लिए सूचनाएँ ब्लॉक हैं। ब्राउज़र की साइट सेटिंग्स में अनुमति दें, फिर दोबारा कोशिश करें।", "இந்தத் தளத்துக்கு அறிவிப்புகள் தடுக்கப்பட்டுள்ளன. உலாவியின் தள அமைப்புகளில் அனுமதித்து மீண்டும் முயற்சிக்கவும்."],
  "Notifications are blocked for this site. Allow them in the browser's site settings, then come back here.": ["इस साइट के लिए सूचनाएँ ब्लॉक हैं। ब्राउज़र की साइट सेटिंग्स में अनुमति दें, फिर यहाँ लौटें।", "இந்தத் தளத்துக்கு அறிவிப்புகள் தடுக்கப்பட்டுள்ளன. உலாவியின் தள அமைப்புகளில் அனுமதித்து இங்கே திரும்பவும்."],
  "Notifications aren't set up on this server yet.": ["इस सर्वर पर अभी सूचनाएँ सेट नहीं हैं।", "இந்தச் சர்வரில் அறிவிப்புகள் இன்னும் அமைக்கப்படவில்லை."],
  "Send a test": ["टेस्ट भेजें", "சோதனை அனுப்பு"], "Turn on notifications": ["सूचनाएँ चालू करें", "அறிவிப்புகளை இயக்கு"], "✓ On for this device": ["✓ इस डिवाइस पर चालू", "✓ இந்தச் சாதனத்தில் இயக்கத்தில்"],
  "Alerts that fire, entries waiting for your approval, and entries posted or rejected. Shown on this device even when the app is closed.": ["अलर्ट, आपकी मंज़ूरी का इंतज़ार कर रही एंट्रियाँ, और दर्ज या अस्वीकार हुई एंट्रियाँ। ऐप बंद होने पर भी इस डिवाइस पर दिखेंगी।", "அலர்ட்கள், உங்கள் ஒப்புதலுக்குக் காத்திருக்கும் பதிவுகள், Tally-இல் பதிவான அல்லது நிராகரிக்கப்பட்ட பதிவுகள். செயலி மூடியிருந்தாலும் இந்தச் சாதனத்தில் காட்டப்படும்."],
  "no device is registered for notifications": ["सूचनाओं के लिए कोई डिवाइस दर्ज नहीं है", "அறிவிப்புகளுக்கு எந்தச் சாதனமும் பதிவு செய்யப்படவில்லை"],
  "The AI wasn't sure about this one. Please check the type, party, bank and amount before submitting.": ["AI को इस पर पूरा भरोसा नहीं था। सबमिट करने से पहले प्रकार, पार्टी, बैंक और रकम जाँच लें।", "இதில் AI-க்கு உறுதி இல்லை. சமர்ப்பிக்கும் முன் வகை, தரப்பு, வங்கி, தொகையைச் சரிபார்க்கவும்."],
  "Couldn't find the amount. Try: \"Paid ₹12,500 to Om Logistics from HDFC\".": ["रकम नहीं मिली। ऐसे लिखें: \"Paid ₹12,500 to Om Logistics from HDFC\"।", "தொகை கிடைக்கவில்லை. இப்படி எழுதுங்கள்: \"Paid ₹12,500 to Om Logistics from HDFC\"."],
  "Is this money paid out or received? Start with \"Paid …\" or \"Received …\", e.g. \"Paid ₹12,500 to Om Logistics from HDFC\".": ["यह पैसा दिया गया या मिला? \"Paid …\" या \"Received …\" से शुरू करें, जैसे \"Paid ₹12,500 to Om Logistics from HDFC\"।", "இது கொடுத்த பணமா, வந்த பணமா? \"Paid …\" அல்லது \"Received …\" என்று தொடங்குங்கள், எ.கா. \"Paid ₹12,500 to Om Logistics from HDFC\"."],
  "Couldn't find the party in your Tally ledgers. Use the name as it appears in Tally, e.g. \"Paid ₹12,500 to Om Logistics from HDFC\".": ["आपके Tally लेजर में यह पार्टी नहीं मिली। Tally में जो नाम है वही लिखें, जैसे \"Paid ₹12,500 to Om Logistics from HDFC\"।", "உங்கள் Tally லெட்ஜர்களில் இந்தத் தரப்பு இல்லை. Tally-இல் உள்ள பெயரையே பயன்படுத்துங்கள், எ.கா. \"Paid ₹12,500 to Om Logistics from HDFC\"."],
  "Couldn't read this entry. Try: \"Paid ₹12,500 to Om Logistics from HDFC\".": ["यह एंट्री पढ़ी नहीं जा सकी। ऐसे लिखें: \"Paid ₹12,500 to Om Logistics from HDFC\"।", "இந்தப் பதிவைப் படிக்க முடியவில்லை. இப்படி எழுதுங்கள்: \"Paid ₹12,500 to Om Logistics from HDFC\"."],
};

const RULES = [ // dynamic phrases: [regex, [hi, ta] builders]
  [/^Synced from Tally (.+)$/, (m, i) => [`Tally से सिंक: ${tr(m[1])}`, `Tally ஒத்திசைவு: ${tr(m[1])}`][i]],
  [/^(\d+) min ago$/, (m, i) => [`${m[1]} मिनट पहले`, `${m[1]} நிமிடம் முன்`][i]],
  [/^(\d+) h ago$/, (m, i) => [`${m[1]} घंटे पहले`, `${m[1]} மணி நேரம் முன்`][i]],
  [/^week of (.+)$/i, (m, i) => [`${m[1]} वाला हफ़्ता`, `${m[1]} வாரம்`][i]],
  [/^(.+) over 90 days$/, (m, i) => [`${m[1]} 90 दिन से पुराना`, `${m[1]} 90 நாளுக்கு மேல்`][i]],
  [/^Net profit (.+) · (.+)$/, (m, i) => [`शुद्ध लाभ ${m[1]} · ${m[2]}`, `நிகர லாபம் ${m[1]} · ${m[2]}`][i]],
  [/^DPO · cash cycle (.+)$/, (m, i) => [`DPO · कैश चक्र ${m[1]}`, `DPO · பணச் சுழற்சி ${m[1]}`][i]],
  [/^(\d+) days$/, (m, i) => [`${m[1]} दिन`, `${m[1]} நாட்கள்`][i]],
  [/^(\d+) d$/, (m, i) => [`${m[1]} दिन`, `${m[1]} நாள்`][i]],
  [/^✓ (\d+) figure\(s\) match your books$/, (m, i) => [`✓ ${m[1]} आँकड़े खातों से मेल खाते हैं`, `✓ ${m[1]} எண்கள் உங்கள் கணக்குகளுடன் பொருந்துகின்றன`][i]],
  [/^⚠ (\d+) figure\(s\) not found in reports$/, (m, i) => [`⚠ ${m[1]} आँकड़े रिपोर्ट में नहीं मिले`, `⚠ ${m[1]} எண்கள் அறிக்கைகளில் இல்லை`][i]],
  [/^Reading (\d+) bill\(s\)…$/, (m, i) => [`${m[1]} बिल पढ़ रहा हूँ…`, `${m[1]} பில்களைப் படிக்கிறேன்…`][i]],
  [/^Matching (\d+) statement lines…$/, (m, i) => [`${m[1]} लाइनों का मिलान…`, `${m[1]} வரிகளைப் பொருத்துகிறேன்…`][i]],
  [/^(\d+) matched lines$/, (m, i) => [`${m[1]} मिलान हुई लाइनें`, `${m[1]} பொருந்திய வரிகள்`][i]],
  [/^Total (.+) as of (.+)$/, (m, i) => [`कुल ${m[1]} · ${m[2]} तक`, `மொத்தம் ${m[1]} · ${m[2]} வரை`][i]],
  [/^Stock value (.+) · dead stock (.+)$/, (m, i) => [`स्टॉक मूल्य ${m[1]} · डेड स्टॉक ${m[2]}`, `சரக்கு மதிப்பு ${m[1]} · விற்காதவை ${m[2]}`][i]],
  [/^Taxable (.+) \+ GST (.+) = (.+)$/, (m, i) => [`कर योग्य ${m[1]} + GST ${m[2]} = ${m[3]}`, `வரிக்குட்பட்டது ${m[1]} + GST ${m[2]} = ${m[3]}`][i]],
  [/^Source: (.+)$/, (m, i) => [`स्रोत: ${m[1]}`, `மூலம்: ${m[1]}`][i]],
  [/^Drafted by (.+)$/, (m, i) => [`ड्राफ़्ट: ${m[1]}`, `வரைவு: ${m[1]}`][i]],
  [/^(.+) register$/, (m, i) => [`${tr(m[1])} रजिस्टर`, `${tr(m[1])} பதிவேடு`][i]],
  [/^"(.+)" isn't a ledger in Tally, so nothing was drafted\.(?: Did you mean (.+)\?)? If it's a new party, create the ledger in Tally first\.$/, (m, i) => [
    `"${m[1]}" Tally में लेजर नहीं है, इसलिए कुछ ड्राफ़्ट नहीं हुआ।${m[2] ? ` क्या आपका मतलब ${m[2].replace(/ or /g, " या ")} था?` : ""} नई पार्टी हो तो पहले Tally में लेजर बनाएँ।`,
    `"${m[1]}" Tally-இல் லெட்ஜராக இல்லை, அதனால் எதுவும் வரைவு செய்யப்படவில்லை.${m[2] ? ` ${m[2].replace(/ or /g, " அல்லது ")} என்பதைக் குறிப்பிட்டீர்களா?` : ""} புதிய தரப்பு என்றால், முதலில் Tally-இல் லெட்ஜரை உருவாக்கவும்.`][i]],
  [/^Week of (.+)$/, (m, i) => [`${m[1]} वाला हफ़्ता`, `${m[1]} வாரம்`][i]],
];

const UI_LANGS = [["en", "English"], ["hi", "हिन्दी"], ["ta", "தமிழ்"]];
function uiLang() { try { const l = localStorage.getItem("ui-lang"); if (l === "en" || l === "hi" || l === "ta") return l; } catch {} return "ta"; } // Tamil-first
function setUILang(l) { try { localStorage.setItem("ui-lang", l); localStorage.setItem("lang", l); localStorage.setItem("rem-lang", l); } catch {} document.documentElement.lang = l; }

function tr(s) {
  const i = { hi: 0, ta: 1 }[uiLang()];
  if (i === undefined || !s) return s;
  const t = s.trim();
  if (DICT[t]) return s.replace(t, DICT[t][i]);
  for (const [re, f] of RULES) { const m = t.match(re); if (m) return s.replace(t, f(m, i)); }
  return s;
}

// Inside a chat answer only the answer itself is left alone; its labels,
// buttons and table headers are app text and get translated.
function skipTr(e) {
  if (e.closest(".no-tr")) return true;
  return !!e.closest(".msg") && !e.closest("th, button, summary, .meta, .tier");
}
const SKIP = new Set(["SCRIPT", "STYLE", "TEXTAREA", "CODE", "OPTION"]);
function translateTree(root) {
  if (uiLang() === "en" || !root) return;
  const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT);
  for (let n = walk.currentNode; n; n = walk.nextNode()) {
    if (n.nodeType === 1) {
      if (n.closest && skipTr(n)) continue; // chat answers are already in the user's language; data cells are opted out
      for (const a of ["placeholder", "aria-label", "title"]) if (n.hasAttribute && n.hasAttribute(a)) n.setAttribute(a, tr(n.getAttribute(a)));
    } else if (n.parentElement && !SKIP.has(n.parentElement.tagName) && !skipTr(n.parentElement)) {
      const v = tr(n.nodeValue); if (v !== n.nodeValue) n.nodeValue = v;
    }
  }
}

// Translate everything the app renders, including content added later (lists, modals).
new MutationObserver((muts) => { for (const m of muts) for (const n of m.addedNodes) if (n.nodeType === 1) translateTree(n); else if (n.nodeType === 3 && n.parentElement) translateTree(n.parentElement); })
  .observe(document.documentElement, { childList: true, subtree: true });
document.documentElement.lang = uiLang();
