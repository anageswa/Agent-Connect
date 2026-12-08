package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"agentlayer/internal/assistant"
	"agentlayer/internal/books"
	"agentlayer/internal/i18n"
	"agentlayer/internal/packs"
	"agentlayer/internal/posting"
)

// The whole app on WhatsApp.
//
// Every feature reuses the web app's own functions (createDraft, rejectDraft,
// createQuote, quoteToOrder, shareLink, reconcile, the books and packs
// packages) and the same role rules, so the two channels can't drift apart.
//
// Approvals are the one deliberate difference: WhatsApp never approves. Owners
// get a secure link that opens the app on their phone, where the entry is
// signed with a key that never leaves that device, exactly as on the web.

type waMsg struct {
	ID, From string
	Type     string // text | interactive | image | document | other
	Text     string // message body (or the tapped option's title)
	ReplyID  string // id of a tapped button or list row
	MediaID  string
	Mime     string
	Filename string
}

type waUser struct {
	Sess      Session
	Lang      string
	Co        string
	CoName    string
	Companies []books.Company
}

func (u *waUser) T(k string, a ...any) string { return i18n.T(u.Lang, k, a...) }

func (u *waUser) can(roles ...string) bool {
	for _, r := range roles {
		if u.Sess.Role == r {
			return true
		}
	}
	return false
}

func one(s string) []waOut { return []waOut{{Text: s}} }

// ---------- commands (English, Hindi, Tamil, Tanglish) ----------

var (
	reMenu      = regexp.MustCompile(`(?i)^(menu|help|hi|hii|hello|hey|start|options|मेनू|मदद|नमस्ते|हेलो|மெனு|உதவி|வணக்கம்|vanakkam|namaste)[.!?]*$`)
	reSummary   = regexp.MustCompile(`(?i)^(summary|dashboard|overview|today|சுருக்கம்|முகப்பு|सारांश|डैशबोर्ड)[.!?]*$`)
	reReports   = regexp.MustCompile(`(?i)^(reports?|அறிக்கை|அறிக்கைகள்|रिपोर्ट|रिपोर्ट्स)[.!?]*$`)
	reApprovals = regexp.MustCompile(`(?i)^(approvals?|approve|pending|ஒப்புதல்|ஒப்புதல்கள்|मंज़ूरी|मंजूरी)[.!?]*$`)
	reEntries   = regexp.MustCompile(`(?i)^(entries|my entries|status|பதிவுகள்|என் பதிவுகள்|एंट्रियाँ|एंट्री|मेरी एंट्रियाँ)[.!?]*$`)
	reCFO       = regexp.MustCompile(`(?i)^(cfo|cfo desk|forecast|cash forecast|நிதி மேசை|முன்கணிப்பு|पूर्वानुमान|सीएफओ|कैश अनुमान)[.!?]*$`)
	reClose     = regexp.MustCompile(`(?i)^(close|month end|month-end|month end close|மாத இறுதி|மாத முடிவு|महीने का अंत|मंथ एंड)[.!?]*$`)
	rePacks     = regexp.MustCompile(`(?i)^(packs?|mis|excel|தொகுப்புகள்|பேக்|पैक|पैक्स)[.!?]*$`)
	reReminders = regexp.MustCompile(`(?i)^(reminders?|dunning|நினைவூட்டல்|நினைவூட்டல்கள்|रिमाइंडर|याद दिलाओ)[.!?]*$`)
	reQuotes    = regexp.MustCompile(`(?i)^(quotes?|quotations?|விலைப்புள்ளி|விலைப்புள்ளிகள்|कोटेशन)[.!?]*$`)
	reQuoteNew  = regexp.MustCompile(`(?i)^(quote|quotation|விலைப்புள்ளி|कोटेशन)\s+(.+)$`)
	reAudit     = regexp.MustCompile(`(?i)^(audit|audit trail|தணிக்கை|தணிக்கைப் பதிவு|ऑडिट)[.!?]*$`)
	reSettings  = regexp.MustCompile(`(?i)^(settings|company|companies|switch company|language|அமைப்புகள்|நிறுவனம்|மொழி|सेटिंग्स|कंपनी|भाषा)[.!?]*$`)
	reLangWord  = regexp.MustCompile(`(?i)^(english|hindi|tamil|हिन्दी|हिंदी|தமிழ்|ஆங்கிலம்|अंग्रेज़ी)$`)
	reCancel    = regexp.MustCompile(`(?i)^(cancel|stop|ரத்து|रद्द)[.!]*$`)
	reAlerts    = regexp.MustCompile(`(?i)^(alerts?|my alerts|அலர்ட்|அலர்ட்கள்|என் அலர்ட்கள்|अलर्ट|अलर्ट्स|मेरे अलर्ट)[.!?]*$`)
	reStopAlert = regexp.MustCompile(`(?i)^(?:stop|cancel|delete|remove)\s+alert\s+(\d{1,2})[.!]*$|^अलर्ट\s*(\d{1,2})\s*बंद|^அலர்ட்\s*(\d{1,2})\s*நிறுத்து`)
)

// waCommand reports whether text is a bare command word, which shouldn't
// change the user's language (a Tamil user typing "menu" stays in Tamil).
func waCommand(t string) bool {
	t = strings.TrimSpace(t)
	for _, re := range []*regexp.Regexp{reMenu, reSummary, reReports, reApprovals, reEntries, reCFO, reClose, rePacks, reReminders, reQuotes, reAudit, reSettings, reCancel, reAlerts, reStopAlert} {
		if re.MatchString(t) {
			return true
		}
	}
	return false
}

// report keywords typed as text (with an optional period: "GST last quarter").
var waReportWords = []struct {
	name string
	re   *regexp.Regexp
}{
	{"bs", regexp.MustCompile(`(?i)balance\s*sheet|இருப்புநிலை|बैलेंस\s*शीट|तुलन\s*पत्र`)},
	{"tb", regexp.MustCompile(`(?i)trial\s*balance|இருப்பாய்வு|ट्रायल\s*बैलेंस`)},
	{"cf", regexp.MustCompile(`(?i)cash\s*flow|பணப்\s*புழக்கம்|कैश\s*फ्लो|नकदी\s*प्रवाह`)},
	{"gst", regexp.MustCompile(`(?i)^gst\b|\bgst\s+(report|summary|payable|due)|ஜிஎஸ்டி|जीएसटी`)},
	{"stock", regexp.MustCompile(`(?i)^(stock|inventory)\b|stock\s+(summary|report|value)|சரக்கு|स्टॉक`)},
}

// ---------- entry point ----------

// waRoute handles one message from a linked, rate-limited user.
func (s *Server) waRoute(ctx context.Context, u *waUser, msg waMsg) []waOut {
	switch msg.Type {
	case "interactive":
		return s.waTap(ctx, u, msg.ReplyID)
	case "image", "document":
		return s.waFile(ctx, u, msg)
	case "text":
		return s.waText(ctx, u, msg.Text)
	}
	return one(u.T("wa.unsupported"))
}

func (s *Server) waText(ctx context.Context, u *waUser, text string) []waOut {
	t := strings.TrimSpace(text)
	switch {
	case reMenu.MatchString(t):
		return s.waMenu(u)
	case reSummary.MatchString(t):
		return s.waSummary(ctx, u)
	case reReports.MatchString(t):
		return s.waReportsMenu(u)
	case reApprovals.MatchString(t):
		return s.waApprovals(ctx, u)
	case reEntries.MatchString(t):
		return s.waMyEntries(ctx, u)
	case reCFO.MatchString(t):
		return s.waCFO(ctx, u)
	case reClose.MatchString(t):
		return s.waClose(ctx, u)
	case rePacks.MatchString(t):
		return s.waPacksMenu(u)
	case reReminders.MatchString(t):
		return s.waReminders(ctx, u)
	case reQuotes.MatchString(t):
		return s.waQuotes(ctx, u)
	case reAudit.MatchString(t):
		return s.waAudit(ctx, u)
	case reSettings.MatchString(t):
		return s.waSettings(u)
	case reCancel.MatchString(t):
		return one(u.T("wa.cancelled"))
	case reAlerts.MatchString(t):
		return s.waAlerts(ctx, u)
	case reStopAlert.MatchString(t):
		m := reStopAlert.FindStringSubmatch(t)
		n, _ := strconv.Atoi(m[1] + m[2] + m[3])
		return s.waStopNth(ctx, u, n)
	case reLangWord.MatchString(t):
		l := map[string]string{"english": "en", "ஆங்கிலம்": "en", "अंग्रेज़ी": "en", "hindi": "hi", "हिन्दी": "hi", "हिंदी": "hi", "tamil": "ta", "தமிழ்": "ta", "malayalam": "ml", "മലയാളം": "ml", "arabic": "ar", "العربية": "ar", "عربي": "ar"}[strings.ToLower(t)]
		return s.waSetLang(ctx, u, l)
	}
	if m := reQuoteNew.FindStringSubmatch(t); m != nil {
		return s.waQuoteNew(ctx, u, m[2])
	}
	for _, w := range waReportWords {
		if w.re.MatchString(t) {
			p, ok := books.ParsePeriod(t, s.today())
			if !ok {
				p = books.Period{From: books.FYStart(s.today()), To: s.today()}
			}
			return s.waReport(ctx, u, w.name, p)
		}
	}
	return s.waAsk(ctx, u, t, "")
}

// waTap handles a tapped button or list row. Ids are "verb:arg[:arg]".
// Ids come from the client, so every handler re-checks role and ownership.
func (s *Server) waTap(ctx context.Context, u *waUser, id string) []waOut {
	verb, arg, _ := strings.Cut(id, ":")
	switch verb {
	case "menu":
		return s.waText(ctx, u, arg)
	case "rep":
		return s.waReport(ctx, u, arg, books.Period{From: books.FYStart(s.today()), To: s.today()})
	case "dsub":
		return s.waSubmitDraft(ctx, u, arg)
	case "dcan", "qx":
		_ = s.waDiscard(ctx, u, arg)
		return one(u.T("wa.cancelled"))
	case "rj":
		return s.waRejectConfirm(ctx, u, arg)
	case "rjy":
		if !u.can("owner") {
			return one(u.T("wa.role"))
		}
		if err := s.rejectDraft(ctx, u.Sess, arg, "whatsapp"); err != nil {
			return one(u.T("wa.rejectfail"))
		}
		return one(u.T("wa.rejected"))
	case "co":
		return s.waSetCompany(ctx, u, arg)
	case "lang":
		return s.waSetLang(ctx, u, arg)
	case "bank":
		pid, idx, _ := strings.Cut(arg, ":")
		return s.waBankChosen(ctx, u, pid, idx)
	case "bx":
		pid, idx, _ := strings.Cut(arg, ":")
		return s.waBankDraft(ctx, u, pid, idx)
	case "pack":
		return s.waPack(ctx, u, arg)
	case "sched":
		return s.waSchedule(ctx, u, arg)
	case "qo":
		if !u.can("owner", "accountant") {
			return one(u.T("wa.role"))
		}
		if _, err := s.quoteToOrder(ctx, u.Sess, arg, "whatsapp"); err != nil {
			return one(u.T("wa.error"))
		}
		return one(u.T("wa.order.done"))
	case "qc":
		return s.waQuoteCreate(ctx, u, arg)
	case "wcr":
		return s.waWatchCreate(ctx, u, arg)
	case "wstop":
		if err := s.stopWatch(ctx, u.Sess, arg, "whatsapp"); err != nil {
			return one(u.T("al.stopfail"))
		}
		return one(u.T("al.stopped"))
	}
	return s.waMenu(u)
}

// ---------- menu, settings ----------

func (s *Server) waMenu(u *waUser) []waOut {
	rows := []waRow{
		{"menu:summary", u.T("wa.m.summary"), u.T("wa.m.summary.d")},
		{"menu:reports", u.T("wa.m.reports"), u.T("wa.m.reports.d")},
	}
	if u.can("owner") {
		rows = append(rows, waRow{"menu:approvals", u.T("wa.m.approvals"), u.T("wa.m.approvals.d")})
	} else if u.can("accountant") {
		rows = append(rows, waRow{"menu:entries", u.T("wa.m.entries"), u.T("wa.m.entries.d")})
	}
	if u.can("owner", "accountant") {
		rows = append(rows,
			waRow{"menu:cfo", u.T("wa.m.cfo"), u.T("wa.m.cfo.d")},
			waRow{"menu:reminders", u.T("wa.m.reminders"), u.T("wa.m.reminders.d")},
			waRow{"menu:quotes", u.T("wa.m.quotes"), u.T("wa.m.quotes.d")},
			waRow{"menu:packs", u.T("wa.m.packs"), u.T("wa.m.packs.d")},
			waRow{"menu:close", u.T("wa.m.close"), u.T("wa.m.close.d")},
			waRow{"menu:audit", u.T("wa.m.audit"), u.T("wa.m.audit.d")})
	}
	rows = append(rows, waRow{"menu:settings", u.T("wa.m.settings"), u.T("wa.m.settings.d")})
	help := u.T("wa.help.view")
	if u.can("owner", "accountant") {
		help = u.T("wa.help")
	}
	return []waOut{{Text: u.T("wa.menu.title", u.CoName) + "\n\n" + help, ListLabel: u.T("wa.menu.button"), Rows: rows}}
}

func (s *Server) waSettings(u *waUser) []waOut {
	rows := []waRow{{"menu:alerts", u.T("wa.m.alerts"), u.T("wa.m.alerts.d")}, {"lang:ta", "தமிழ்", ""}, {"lang:hi", "हिन्दी", ""}, {"lang:en", "English", ""}}
	for _, c := range u.Companies {
		if len(rows) == 10 {
			break
		}
		mark := ""
		if c.GUID == u.Co {
			mark = "✓ "
		}
		rows = append(rows, waRow{"co:" + c.GUID, mark + c.Name, u.T("wa.set.company")})
	}
	return []waOut{{Text: u.T("wa.set.title", u.CoName), ListLabel: u.T("wa.m.settings"), Rows: rows}}
}

func (s *Server) waSetLang(ctx context.Context, u *waUser, l string) []waOut {
	if !i18n.Supported(l) {
		return s.waSettings(u)
	}
	u.Lang = l
	_ = s.scoped(ctx, u.Sess.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE app.users SET wa_lang = $2 WHERE id = $1`, u.Sess.UserID, l)
		return err
	})
	return append(one(u.T("wa.lang.set")), s.waMenu(u)...)
}

func (s *Server) waSetCompany(ctx context.Context, u *waUser, guid string) []waOut {
	for _, c := range u.Companies {
		if c.GUID == guid {
			u.Co, u.CoName = c.GUID, c.Name
			_ = s.scoped(ctx, u.Sess.TenantID, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `UPDATE app.users SET wa_company = $2 WHERE id = $1`, u.Sess.UserID, guid)
				return err
			})
			return one(u.T("wa.company.set", c.Name))
		}
	}
	return s.waSettings(u)
}

// ---------- questions & drafting ----------

// waAsk answers like the web Ask box. When the message is an entry ("Paid
// 12,500 to Om Logistics from HDFC") it becomes a draft preview instead.
func (s *Server) waAsk(ctx context.Context, u *waUser, q, lang string) []waOut {
	var st settings
	_ = s.scoped(ctx, u.Sess.TenantID, func(tx pgx.Tx) error { st = s.settings(ctx, tx); return nil })
	ans, err := s.assistantFor(u.Sess.TenantID).Ask(ctx, assistant.Request{TenantID: u.Sess.TenantID, UserID: u.Sess.UserID,
		CompanyGUID: u.Co, CompanyName: u.CoName, Question: q, Today: s.today(), BudgetUSD: st.BudgetUSD, Lang: lang})
	if err != nil && ans.Text == "" {
		return one(u.T("wa.error"))
	}
	for _, act := range ans.Actions {
		if act.Kind == "watch" { // an alert: read it back and save only on "Create alert"
			var rule books.WatchRule
			if json.Unmarshal([]byte(act.Value), &rule) != nil {
				return one(u.T("wa.error"))
			}
			pid, err := s.waPend(ctx, u, "watch", rule)
			if err != nil {
				return one(u.T("wa.error"))
			}
			return []waOut{{Text: ans.Text, Buttons: []waBtn{{"wcr:" + pid, u.T("wa.b.createalert")}, {"dcan:" + pid, u.T("wa.b.cancel")}}}}
		}
		if act.Kind == "draft" {
			if !u.can("owner", "accountant") {
				return one(u.T("wa.role"))
			}
			return s.waDraftPreview(ctx, u, act.Value)
		}
	}
	out := []waOut{{Text: waFormat(ans, u.CoName, u.Lang)}}
	if ans.Table != nil && len(ans.Table.Rows) > 8 {
		if doc := s.waTableDoc(u, clipName(q), ans.Table); doc != nil {
			out = append(out, *doc)
		}
	}
	return out
}

func clipName(q string) string {
	q = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == '"' || r == ':' || r == '?' || r == '*' {
			return ' '
		}
		return r
	}, q)
	return strings.TrimSpace(clip(q, 40))
}

// waTableDoc attaches the full table as Excel when it's too long for a chat message.
func (s *Server) waTableDoc(u *waUser, title string, t *assistant.Table) *waOut {
	rows := make([][]any, 0, len(t.Rows))
	for _, r := range t.Rows {
		row := make([]any, len(r))
		for i, c := range r {
			row[i] = c
			if i < len(t.Numeric) && t.Numeric[i] {
				if v, err := strconv.ParseFloat(strings.NewReplacer("₹", "", ",", "", " ", "").Replace(c), 64); err == nil {
					row[i] = v
				}
			}
		}
		rows = append(rows, row)
	}
	data, err := packs.Table(title, u.CoName+" — "+title, t.Columns, rows)
	if err != nil {
		return nil
	}
	return &waOut{Text: u.T("wa.excel"), DocName: fileSafe(title) + ".xlsx", DocMime: xlsxMime, Doc: data}
}

const xlsxMime = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

func fileSafe(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-':
			return r
		}
		return '-'
	}, strings.ToLower(s))
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	s = strings.Trim(s, "-")
	if s == "" {
		s = "report"
	}
	return clip(s, 40)
}

type waDraftPayload struct {
	Text    string          `json:"text"`
	Method  string          `json:"method"`
	Voucher posting.Voucher `json:"voucher"`
}

// waDraftPreview shows what would be posted and asks to submit or cancel.
func (s *Server) waDraftPreview(ctx context.Context, u *waUser, text string) []waOut {
	req := assistant.Request{TenantID: u.Sess.TenantID, UserID: u.Sess.UserID, CompanyGUID: u.Co, CompanyName: u.CoName, Today: s.today()}
	pv, err := s.assistantFor(u.Sess.TenantID).PreviewDraft(ctx, req, clip(text, 500))
	if err != nil {
		return one(u.T("wa.error"))
	}
	return s.waOfferDraft(ctx, u, waDraftPayload{Text: clip(text, 500), Method: pv.Method, Voucher: pv.Voucher}, pv.Warnings, pv.Errors)
}

func (s *Server) waOfferDraft(ctx context.Context, u *waUser, d waDraftPayload, warnings, errs []string) []waOut {
	if len(errs) > 0 {
		return one(u.T("wa.draft.cant") + "\n• " + strings.Join(errs, "\n• "))
	}
	pid, err := s.waPend(ctx, u, "draft", d)
	if err != nil {
		return one(u.T("wa.error"))
	}
	body := u.T("wa.draft.preview") + "\n\n" + voucherText(d.Voucher)
	if len(warnings) > 0 {
		body += "\n\n⚠️ " + strings.Join(warnings, "\n⚠️ ")
	}
	return []waOut{{Text: body, Buttons: []waBtn{{"dsub:" + pid, u.T("wa.b.submit")}, {"dcan:" + pid, u.T("wa.b.cancel")}}}}
}

func voucherText(v posting.Voucher) string {
	var b strings.Builder
	fmt.Fprintf(&b, "*%s %s* · %s", v.Type, books.INR(v.Total()), v.Date)
	if v.Party != "" {
		fmt.Fprintf(&b, "\n%s", v.Party)
	}
	for _, e := range v.Entries {
		side := "Cr"
		if e.Amount < 0 {
			side = "Dr"
		}
		fmt.Fprintf(&b, "\n%s %s %s", side, e.Ledger, books.INR(math.Abs(e.Amount)))
	}
	for _, l := range v.Inventory {
		fmt.Fprintf(&b, "\n· %s × %g @ %s", l.Item, math.Abs(l.Qty), books.INR(l.Rate))
	}
	if v.Narration != "" {
		fmt.Fprintf(&b, "\n_%s_", clip(v.Narration, 200))
	}
	return b.String()
}

func (s *Server) waSubmitDraft(ctx context.Context, u *waUser, pid string) []waOut {
	if !u.can("owner", "accountant") {
		return one(u.T("wa.role"))
	}
	var d waDraftPayload
	if err := s.waTake(ctx, u, pid, "draft", &d); err != nil {
		return one(u.T("wa.expired"))
	}
	if _, err := s.createDraft(ctx, u.Sess, u.Co, d.Text, d.Method, d.Voucher, "whatsapp"); err != nil {
		var ve validationError
		if errors.As(err, &ve) {
			return one(u.T("wa.draft.cant") + "\n• " + string(ve))
		}
		return one(u.T("wa.error"))
	}
	return one(u.T("wa.draft.sent"))
}

// ---------- pending actions (single-use, 30 minutes, owned by the user) ----------

func (s *Server) waPend(ctx context.Context, u *waUser, kind string, payload any) (string, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	var id string
	err = s.scoped(ctx, u.Sess.TenantID, func(tx pgx.Tx) error {
		_, _ = tx.Exec(ctx, `DELETE FROM app.wa_pending WHERE expires_at < now()`)
		return tx.QueryRow(ctx, `INSERT INTO app.wa_pending (tenant_id, user_id, kind, payload)
			VALUES (current_setting('app.tenant_id')::uuid, $1, $2, $3) RETURNING id`, u.Sess.UserID, kind, raw).Scan(&id)
	})
	return id, err
}

// waTake reads and deletes a pending action (so a button works once).
func (s *Server) waTake(ctx context.Context, u *waUser, id, kind string, out any) error {
	return s.waPendingGet(ctx, u, id, kind, out, true)
}

// waPeek reads a pending action and keeps it (a list the user can tap more than once).
func (s *Server) waPeek(ctx context.Context, u *waUser, id, kind string, out any) error {
	return s.waPendingGet(ctx, u, id, kind, out, false)
}

func (s *Server) waPendingGet(ctx context.Context, u *waUser, id, kind string, out any, del bool) error {
	q := `SELECT payload FROM app.wa_pending WHERE id = $1 AND user_id = $2 AND kind = $3 AND expires_at > now()`
	if del {
		q = `DELETE FROM app.wa_pending WHERE id = $1 AND user_id = $2 AND kind = $3 AND expires_at > now() RETURNING payload`
	}
	return s.scoped(ctx, u.Sess.TenantID, func(tx pgx.Tx) error {
		var raw []byte
		if err := tx.QueryRow(ctx, q, id, u.Sess.UserID, kind).Scan(&raw); err != nil {
			return err
		}
		return json.Unmarshal(raw, out)
	})
}

func (s *Server) waDiscard(ctx context.Context, u *waUser, id string) error {
	return s.scoped(ctx, u.Sess.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM app.wa_pending WHERE id = $1 AND user_id = $2`, id, u.Sess.UserID)
		return err
	})
}

// ---------- files: bills and bank statements ----------

var statementMIME = map[string]bool{"text/csv": true, "text/plain": true, "application/csv": true, "application/vnd.ms-excel": true,
	xlsxMime: true, "application/zip": true, "application/octet-stream": true}

func (s *Server) waFile(ctx context.Context, u *waUser, msg waMsg) []waOut {
	if !u.can("owner", "accountant") {
		return one(u.T("wa.role"))
	}
	name := strings.ToLower(msg.Filename)
	isStatement := msg.Type == "document" && (strings.HasSuffix(name, ".csv") || strings.HasSuffix(name, ".xlsx") ||
		msg.Mime == "text/csv" || msg.Mime == xlsxMime)
	if isStatement {
		data, err := s.waDownload(ctx, msg.MediaID, 5<<20)
		if err != nil {
			return one(u.T("wa.file.big"))
		}
		if !statementMIME[http.DetectContentType(data)] && !strings.HasPrefix(http.DetectContentType(data), "text/") {
			return one(u.T("wa.file.type"))
		}
		return s.waStatement(ctx, u, msg.Filename, data)
	}
	// Anything else is treated as a bill: photo or PDF, checked by content.
	data, err := s.waDownload(ctx, msg.MediaID, 10<<20)
	if err != nil {
		return one(u.T("wa.file.big"))
	}
	mime := http.DetectContentType(data)
	if !allowedMIME[mime] {
		return one(u.T("wa.file.type"))
	}
	req := assistant.Request{TenantID: u.Sess.TenantID, UserID: u.Sess.UserID, CompanyGUID: u.Co, CompanyName: u.CoName, Today: s.today()}
	cctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	fname := msg.Filename
	if fname == "" {
		fname = "whatsapp-bill"
	}
	pv, err := s.assistantFor(u.Sess.TenantID).ExtractBill(cctx, req, fname, mime, data)
	_ = s.scoped(ctx, u.Sess.TenantID, func(tx pgx.Tx) error {
		return s.audit(ctx, tx, u.Sess.Name, "bills_read", map[string]any{"files": 1, "channel": "whatsapp"})
	})
	if err != nil {
		s.log.Error("whatsapp bill", "err", err)
		return one(u.T("wa.bill.fail"))
	}
	text := "Bill " + fname
	if pv.Extract != nil {
		text = clip(fmt.Sprintf("Bill %s %s", pv.Extract.VendorName, pv.Extract.InvoiceNumber), 500)
	}
	return s.waOfferDraft(ctx, u, waDraftPayload{Text: text, Method: "ai", Voucher: pv.Voucher}, pv.Warnings, pv.Errors)
}

type waBankPayload struct {
	Lines       []books.StatementLine `json:"lines,omitempty"`
	Banks       []string              `json:"banks,omitempty"`
	Suggestions []string              `json:"suggestions,omitempty"`
}

func (s *Server) waStatement(ctx context.Context, u *waUser, name string, data []byte) []waOut {
	lines, err := books.ParseStatement(name, data)
	if err != nil {
		return one(u.T("wa.stmt.bad", err.Error()))
	}
	var banks []string
	_ = s.scoped(ctx, u.Sess.TenantID, func(tx pgx.Tx) error {
		ls, err := books.Ledgers(ctx, tx, u.Co)
		for _, l := range ls {
			if l.Group == "Bank Accounts" {
				banks = append(banks, l.Name)
			}
		}
		return err
	})
	switch len(banks) {
	case 0:
		return one(u.T("wa.stmt.nobank"))
	case 1:
		return s.waReconcile(ctx, u, banks[0], lines)
	}
	pid, err := s.waPend(ctx, u, "bankrec", waBankPayload{Lines: lines, Banks: banks})
	if err != nil {
		return one(u.T("wa.error"))
	}
	var rows []waRow
	for i, b := range banks {
		if i == 10 {
			break
		}
		rows = append(rows, waRow{fmt.Sprintf("bank:%s:%d", pid, i), b, ""})
	}
	return []waOut{{Text: u.T("wa.stmt.which", len(lines)), ListLabel: u.T("wa.stmt.pick"), Rows: rows}}
}

func (s *Server) waBankChosen(ctx context.Context, u *waUser, pid, idx string) []waOut {
	if !u.can("owner", "accountant") {
		return one(u.T("wa.role"))
	}
	var p waBankPayload
	i, _ := strconv.Atoi(idx)
	if err := s.waTake(ctx, u, pid, "bankrec", &p); err != nil || i < 0 || i >= len(p.Banks) || len(p.Lines) == 0 {
		return one(u.T("wa.expired"))
	}
	return s.waReconcile(ctx, u, p.Banks[i], p.Lines)
}

func (s *Server) waReconcile(ctx context.Context, u *waUser, bank string, lines []books.StatementLine) []waOut {
	rec, err := s.reconcile(ctx, u.Sess, u.Co, bank, lines, "whatsapp")
	if err != nil {
		return one(u.T("wa.error"))
	}
	text := u.T("wa.stmt.result", bank, len(rec.Matched), len(rec.OnlyInStatement), len(rec.OnlyInBooks))
	if len(rec.OnlyInStatement) == 0 {
		return one(text + "\n\n" + u.T("wa.stmt.allgood"))
	}
	p := waBankPayload{}
	var rows []waRow
	for i, m := range rec.OnlyInStatement {
		if i == 10 {
			break
		}
		p.Suggestions = append(p.Suggestions, m.Suggestion)
		rows = append(rows, waRow{"", books.INR(m.Line.Amount) + " · " + m.Line.Date, m.Line.Desc})
	}
	pid, err := s.waPend(ctx, u, "bankrec", p)
	if err != nil {
		return one(text)
	}
	for i := range rows {
		rows[i].ID = fmt.Sprintf("bx:%s:%d", pid, i)
	}
	more := ""
	if len(rec.OnlyInStatement) > 10 {
		more = "\n" + u.T("wa.more", len(rec.OnlyInStatement)-10)
	}
	return []waOut{{Text: text + "\n\n" + u.T("wa.stmt.tap") + more, ListLabel: u.T("wa.stmt.missing"), Rows: rows}}
}

func (s *Server) waBankDraft(ctx context.Context, u *waUser, pid, idx string) []waOut {
	if !u.can("owner", "accountant") {
		return one(u.T("wa.role"))
	}
	var p waBankPayload
	i, _ := strconv.Atoi(idx)
	if err := s.waPeek(ctx, u, pid, "bankrec", &p); err != nil || i < 0 || i >= len(p.Suggestions) {
		return one(u.T("wa.expired"))
	}
	return s.waDraftPreview(ctx, u, p.Suggestions[i])
}

// ---------- approvals and entries ----------

type waDraftInfo struct {
	ID, Status, CreatedBy, CreatedByID string
	Voucher                            posting.Voucher
	CreatedAt                          time.Time
}

func (s *Server) waDrafts(ctx context.Context, u *waUser, where string, args ...any) ([]waDraftInfo, error) {
	var out []waDraftInfo
	err := s.scoped(ctx, u.Sess.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT d.id::text, d.status, cu.name, cu.id::text, d.voucher, d.created_at
			FROM app.drafts d JOIN app.users cu ON cu.id = d.created_by WHERE d.company_guid = $1 AND `+where+` ORDER BY d.created_at DESC LIMIT 8`,
			append([]any{u.Co}, args...)...)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (waDraftInfo, error) {
			var d waDraftInfo
			var raw []byte
			err := r.Scan(&d.ID, &d.Status, &d.CreatedBy, &d.CreatedByID, &raw, &d.CreatedAt)
			if err == nil {
				err = json.Unmarshal(raw, &d.Voucher)
			}
			return d, err
		})
		return err
	})
	return out, err
}

// waApprovals lists entries waiting for an owner. Approval happens only in
// the app (signed on the owner's device); WhatsApp sends a secure link.
func (s *Server) waApprovals(ctx context.Context, u *waUser) []waOut {
	if !u.can("owner") {
		return s.waMyEntries(ctx, u)
	}
	ds, err := s.waDrafts(ctx, u, `d.status = 'pending'`)
	if err != nil {
		return one(u.T("wa.error"))
	}
	if len(ds) == 0 {
		return one(u.T("wa.appr.none"))
	}
	out := one(u.T("wa.appr.title", len(ds)))
	var rejectRows []waRow
	for i, d := range ds {
		if i == 5 {
			out = append(out, waOut{Text: u.T("wa.more", len(ds)-5)})
			break
		}
		body := voucherText(d.Voucher) + "\n" + u.T("wa.appr.by", d.CreatedBy)
		if d.CreatedByID == u.Sess.UserID {
			out = append(out, waOut{Text: body + "\n" + u.T("wa.appr.own")})
			continue
		}
		out = append(out, s.waApproveLink(u.Lang, body))
		rejectRows = append(rejectRows, waRow{"rj:" + d.ID, books.INR(d.Voucher.Total()) + " " + d.Voucher.Type, d.Voucher.Party})
	}
	if len(rejectRows) > 0 {
		out = append(out, waOut{Text: u.T("wa.appr.rejecthint"), ListLabel: u.T("wa.b.reject"), Rows: rejectRows})
	}
	return out
}

// waApproveLink opens the app's Entries page, where the owner signs.
func (s *Server) waApproveLink(lang, body string) waOut {
	if s.wa.PublicURL == "" {
		return waOut{Text: body + "\n\n" + i18n.T(lang, "wa.appr.app")}
	}
	return waOut{Text: body + "\n\n" + i18n.T(lang, "wa.appr.how"), URL: s.wa.PublicURL + "/#/entries", URLLabel: i18n.T(lang, "wa.b.review")}
}

func (s *Server) waRejectConfirm(ctx context.Context, u *waUser, id string) []waOut {
	if !u.can("owner") {
		return one(u.T("wa.role"))
	}
	ds, err := s.waDrafts(ctx, u, `d.id::text = $2 AND d.status = 'pending'`, id)
	if err != nil || len(ds) == 0 {
		return one(u.T("wa.rejectfail"))
	}
	return []waOut{{Text: u.T("wa.reject.sure") + "\n\n" + voucherText(ds[0].Voucher),
		Buttons: []waBtn{{"rjy:" + id, u.T("wa.b.reject")}, {"menu:approvals", u.T("wa.b.keep")}}}}
}

var statusIcon = map[string]string{"pending": "🕒", "approved": "✍️", "posted": "✅", "failed": "⚠️", "rejected": "✖️"}

func (s *Server) waMyEntries(ctx context.Context, u *waUser) []waOut {
	ds, err := s.waDrafts(ctx, u, `d.created_by = $2`, u.Sess.UserID)
	if err != nil {
		return one(u.T("wa.error"))
	}
	if len(ds) == 0 {
		return one(u.T("wa.entries.none"))
	}
	var b strings.Builder
	b.WriteString(u.T("wa.entries.title"))
	for _, d := range ds {
		fmt.Fprintf(&b, "\n%s %s %s · %s — %s", statusIcon[d.Status], d.Voucher.Type, books.INR(d.Voucher.Total()), d.Voucher.Party, u.T("st."+d.Status))
	}
	return one(b.String())
}

// ---------- summary, reports, CFO, close ----------

func (s *Server) waSummary(ctx context.Context, u *waUser) []waOut {
	today := s.today()
	var pos books.Position
	var pnl books.PnL
	var ag books.Ageing
	var pending int
	err := s.scoped(ctx, u.Sess.TenantID, func(tx pgx.Tx) error {
		var err error
		if pos, err = books.CashPosition(ctx, tx, u.Co, today); err != nil {
			return err
		}
		if pnl, err = books.ProfitAndLoss(ctx, tx, u.Co, books.Period{From: books.FYStart(today), To: today}); err != nil {
			return err
		}
		if ag, err = books.AgeingReport(ctx, tx, u.Co, today, false); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT count(*) FROM app.drafts WHERE company_guid = $1 AND status = 'pending'`, u.Co).Scan(&pending)
	})
	if err != nil {
		return one(u.T("wa.error"))
	}
	text := u.T("wa.sum", u.CoName, books.INR(pos.BankAndCash), books.INR(pos.Receivables), books.INR(ag.Buckets[3]),
		books.INR(pos.Payables), books.INR(pnl.Sales), books.INR(pnl.NetProfit), pnl.NetMarginPct)
	out := waOut{Text: text}
	if pending > 0 && u.can("owner") {
		out.Text += "\n\n" + u.T("wa.sum.pending", pending)
		out.Buttons = []waBtn{{"menu:approvals", u.T("wa.m.approvals")}, {"menu:reports", u.T("wa.m.reports")}}
	} else {
		out.Buttons = []waBtn{{"menu:reports", u.T("wa.m.reports")}, {"menu:menu", u.T("wa.menu.button")}}
	}
	return []waOut{out}
}

func (s *Server) waReportsMenu(u *waUser) []waOut {
	ids := []string{"pnl", "bs", "tb", "cf", "gst", "stock", "recv", "pay", "exp", "day"}
	rows := make([]waRow, 0, len(ids))
	for _, id := range ids {
		rows = append(rows, waRow{"rep:" + id, u.T("wa.r." + id), u.T("wa.r." + id + ".d")})
	}
	return []waOut{{Text: u.T("wa.r.title") + "\n" + u.T("wa.r.tip"), ListLabel: u.T("wa.m.reports"), Rows: rows}}
}

// Reports the rules tier already answers (free, verified, localized).
var waCanonical = map[string]string{"pnl": "Profit and loss this year", "recv": "Who owes us money?", "pay": "Payables",
	"exp": "Expenses this year", "day": "Day book today"}

func (s *Server) waReport(ctx context.Context, u *waUser, name string, p books.Period) []waOut {
	if q, ok := waCanonical[name]; ok {
		return s.waAsk(ctx, u, q, u.Lang)
	}
	p.Label = p.String()
	var text, title string
	var cols []string
	var rows [][]any
	err := s.scoped(ctx, u.Sess.TenantID, func(tx pgx.Tx) error {
		switch name {
		case "bs":
			v, err := books.BalanceSheetReport(ctx, tx, u.Co, p.To)
			if err != nil {
				return err
			}
			title, cols = u.T("wa.r.bs"), []string{u.T("wa.c.side"), u.T("wa.c.group"), u.T("wa.c.amount")}
			text = u.T("wa.bs", v.AsOf, books.INR(v.TotalAssets), books.INR(v.TotalLiabilities))
			text += topLines(u.T("wa.bs.assets"), v.Assets) + topLines(u.T("wa.bs.liab"), v.Liabilities)
			for _, l := range v.Assets {
				rows = append(rows, []any{u.T("wa.bs.assets"), l.Group, l.Amount})
			}
			for _, l := range v.Liabilities {
				rows = append(rows, []any{u.T("wa.bs.liab"), l.Group, l.Amount})
			}
		case "tb":
			v, err := books.TrialBalanceReport(ctx, tx, u.Co, p.To)
			if err != nil {
				return err
			}
			title, cols = u.T("wa.r.tb"), []string{u.T("wa.c.ledger"), u.T("wa.c.group"), u.T("wa.c.debit"), u.T("wa.c.credit")}
			text = u.T("wa.tb", v.AsOf, books.INR(v.TotalDebit), books.INR(v.TotalCredit), len(v.Rows))
			if math.Abs(v.Difference) > 0.5 {
				text += "\n⚠️ " + u.T("wa.tb.diff", books.INR(v.Difference))
			}
			for _, r := range v.Rows {
				rows = append(rows, []any{r.Ledger, r.Group, r.Debit, r.Credit})
			}
		case "cf":
			v, err := books.CashFlowReport(ctx, tx, u.Co, p)
			if err != nil {
				return err
			}
			title, cols = u.T("wa.r.cf"), []string{u.T("wa.c.month"), u.T("wa.c.opening"), u.T("wa.c.in"), u.T("wa.c.out"), u.T("wa.c.closing")}
			text = u.T("wa.cf", v.Period)
			for i, m := range v.Months {
				if i >= len(v.Months)-4 { // last four months in chat; all in Excel
					text += fmt.Sprintf("\n• %s: +%s −%s → %s", m.Month, books.INR(m.TotalIn), books.INR(m.TotOut), books.INR(m.Closing))
				}
				rows = append(rows, []any{m.Month, m.Opening, m.TotalIn, m.TotOut, m.Closing})
			}
		case "gst":
			v, err := books.GSTSummaryReport(ctx, tx, u.Co, p)
			if err != nil {
				return err
			}
			title, cols = u.T("wa.r.gst"), []string{u.T("wa.c.month"), u.T("wa.c.taxable"), "Output CGST", "Output SGST", "Output IGST", "Input CGST", "Input SGST", "Input IGST", u.T("wa.c.net"), u.T("wa.c.due")}
			text = u.T("wa.gst", v.Period)
			for i, m := range v.Months {
				if i >= len(v.Months)-4 {
					text += fmt.Sprintf("\n• %s: %s (%s)", m.Month, books.INR(m.NetPayable), m.DueDate)
				}
				rows = append(rows, []any{m.Month, m.Taxable, m.OutputCGST, m.OutputSGST, m.OutputIGST, m.InputCGST, m.InputSGST, m.InputIGST, m.NetPayable, m.DueDate})
			}
		case "stock":
			v, err := books.StockSummary(ctx, tx, u.Co, p.To)
			if err != nil {
				return err
			}
			title, cols = u.T("wa.r.stock"), []string{u.T("wa.c.item"), u.T("wa.c.qty"), u.T("wa.c.value"), u.T("wa.c.idle"), u.T("wa.c.status")}
			text = u.T("wa.stock", v.AsOf, books.INR(v.ClosingValue), books.INR(v.DeadValue))
			n := 0
			for _, it := range v.Items {
				if it.Status != "moving" && n < 5 {
					text += fmt.Sprintf("\n• %s: %s (%d %s)", it.Item, books.INR(it.ClosingValue), it.DaysIdle, u.T("wa.days"))
					n++
				}
				rows = append(rows, []any{it.Item, it.ClosingQty, it.ClosingValue, it.DaysIdle, it.Status})
			}
		default:
			return errNotFound
		}
		return nil
	})
	if errors.Is(err, errNotFound) {
		return s.waReportsMenu(u)
	}
	if err != nil {
		return one(u.T("wa.error"))
	}
	out := []waOut{{Text: text + "\n\n— " + u.CoName}}
	if data, err := packs.Table(title, u.CoName+" — "+title+" ("+p.Label+")", cols, rows); err == nil && len(rows) > 0 {
		out = append(out, waOut{Text: u.T("wa.excel"), DocName: fileSafe(name+"-"+p.To.Format("2006-01-02")) + ".xlsx", DocMime: xlsxMime, Doc: data})
	}
	return out
}

func topLines(label string, ls []books.BSLine) string {
	sorted := append([]books.BSLine(nil), ls...)
	sort.Slice(sorted, func(i, j int) bool { return math.Abs(sorted[i].Amount) > math.Abs(sorted[j].Amount) })
	var b strings.Builder
	fmt.Fprintf(&b, "\n\n*%s*", label)
	for i, l := range sorted {
		if i == 5 {
			break
		}
		fmt.Fprintf(&b, "\n• %s: %s", l.Group, books.INR(l.Amount))
	}
	return b.String()
}

var checkIcon = map[string]string{"good": "✅", "warn": "⚠️", "bad": "🔴", "done": "✅", "attention": "⚠️", "manual": "📝"}

func (s *Server) waCFO(ctx context.Context, u *waUser) []waOut {
	if !u.can("owner", "accountant") {
		return one(u.T("wa.role"))
	}
	var d books.CFODesk
	if err := s.scoped(ctx, u.Sess.TenantID, func(tx pgx.Tx) error {
		var err error
		d, err = books.Desk(ctx, tx, u.Co, s.today(), books.WhatIf{}, u.Lang)
		return err
	}); err != nil {
		return one(u.T("wa.error"))
	}
	var b strings.Builder
	b.WriteString(u.T("wa.cfo.title", u.CoName))
	for _, c := range d.Checks {
		fmt.Fprintf(&b, "\n%s %s: %s", checkIcon[c.Status], c.Name, c.Value)
	}
	if len(d.Actions) > 0 {
		b.WriteString("\n\n" + u.T("wa.cfo.actions"))
		for i, a := range d.Actions {
			if i == 4 {
				break
			}
			fmt.Fprintf(&b, "\n%d. %s", i+1, a.Title)
			if a.Amount != 0 {
				fmt.Fprintf(&b, " — %s", books.INR(a.Amount))
			}
		}
	}
	f := d.Forecast
	b.WriteString("\n\n" + u.T("wa.cfo.low", books.INR(f.Opening), books.INR(f.MinClosing), f.MinWeek))
	b.WriteString("\n\n" + u.T("wa.cfo.whatif"))
	cols := []string{u.T("wa.c.week"), u.T("wa.c.opening"), u.T("wa.c.collections"), u.T("wa.c.supplierpay"), u.T("wa.c.expenses"), "GST", u.T("wa.c.net"), u.T("wa.c.closing")}
	var rows [][]any
	for _, w := range f.Weeks {
		rows = append(rows, []any{w.Start, w.Opening, w.Collections + w.NewSales, -(w.SupplierPay + w.NewPurchases), -w.Expenses, -w.GST, w.Net, w.Closing})
	}
	out := []waOut{{Text: b.String()}}
	if data, err := packs.Table(u.T("wa.c.forecast"), u.CoName+" — "+u.T("wa.c.forecast"), cols, rows); err == nil {
		out = append(out, waOut{Text: u.T("wa.excel"), DocName: "cash-forecast-13-weeks.xlsx", DocMime: xlsxMime, Doc: data})
	}
	return out
}

func (s *Server) waClose(ctx context.Context, u *waUser) []waOut {
	if !u.can("owner", "accountant") {
		return one(u.T("wa.role"))
	}
	var items []books.CloseItem
	if err := s.scoped(ctx, u.Sess.TenantID, func(tx pgx.Tx) error {
		var err error
		items, err = books.MonthEndClose(ctx, tx, u.Co, s.today(), u.Lang)
		return err
	}); err != nil {
		return one(u.T("wa.error"))
	}
	var b strings.Builder
	b.WriteString(u.T("wa.close.title", s.today().Format("Jan 2006")))
	for _, it := range items {
		fmt.Fprintf(&b, "\n%s %s", checkIcon[it.Status], it.Item)
		if it.Status == "attention" && it.Detail != "" {
			fmt.Fprintf(&b, " — %s", clip(it.Detail, 120))
		}
	}
	return []waOut{{Text: b.String(), Buttons: []waBtn{{"pack:close:cur", u.T("wa.b.excel")}}}}
}

// ---------- packs & schedules ----------

func (s *Server) waPacksMenu(u *waUser) []waOut {
	if !u.can("owner", "accountant") {
		return one(u.T("wa.role"))
	}
	rows := []waRow{
		{"pack:mis:last", u.T("wa.p.mis"), u.T("wa.p.last")},
		{"pack:mis:cur", u.T("wa.p.mis"), u.T("wa.p.cur")},
		{"pack:dunning:cur", u.T("wa.p.dunning"), u.T("wa.p.today")},
		{"pack:close:last", u.T("wa.p.close"), u.T("wa.p.last")},
		{"pack:close:cur", u.T("wa.p.close"), u.T("wa.p.cur")},
	}
	return []waOut{{Text: u.T("wa.p.title"), ListLabel: u.T("wa.m.packs"), Rows: rows}}
}

func (s *Server) waPack(ctx context.Context, u *waUser, arg string) []waOut {
	if !u.can("owner", "accountant") {
		return one(u.T("wa.role"))
	}
	pack, when, _ := strings.Cut(arg, ":")
	if packs.Names[pack] == "" {
		return s.waPacksMenu(u)
	}
	month := s.today()
	if when == "last" {
		month = month.AddDate(0, -1, 0)
	}
	var data []byte
	var name string
	if err := s.scoped(ctx, u.Sess.TenantID, func(tx pgx.Tx) error {
		var err error
		if data, name, err = packs.Build(ctx, tx, u.Co, u.CoName, pack, month, s.today(), u.Lang); err != nil {
			return err
		}
		return s.audit(ctx, tx, u.Sess.Name, "pack_generated", map[string]any{"pack": pack, "month": month.Format("2006-01"), "channel": "whatsapp"})
	}); err != nil {
		return one(u.T("wa.error"))
	}
	out := []waOut{{Text: u.T("wa.p.ready", u.T("wa.p."+pack), month.Format("Jan 2006")), DocName: name, DocMime: xlsxMime, Doc: data}}
	if u.can("owner") {
		out = append(out, waOut{Text: u.T("wa.p.schedq"), Buttons: []waBtn{{"sched:" + pack, u.T("wa.b.monthly")}}})
	}
	return out
}

// waSchedule creates a monthly schedule; the scheduler then delivers the pack
// to the owner's WhatsApp (see runDuePacks).
func (s *Server) waSchedule(ctx context.Context, u *waUser, pack string) []waOut {
	if !u.can("owner") {
		return one(u.T("wa.role"))
	}
	if packs.Names[pack] == "" {
		return s.waPacksMenu(u)
	}
	exists := false
	err := s.scoped(ctx, u.Sess.TenantID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM app.pack_schedules WHERE company_guid = $1 AND pack = $2 AND frequency = 'monthly')`, u.Co, pack).Scan(&exists); err != nil || exists {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO app.pack_schedules (tenant_id, company_guid, pack, frequency, day, created_by, lang)
			VALUES (current_setting('app.tenant_id')::uuid, $1, $2, 'monthly', 1, $3, $4)`, u.Co, pack, u.Sess.UserID, u.Lang)
		return err
	})
	switch {
	case err != nil:
		return one(u.T("wa.error"))
	case exists:
		return one(u.T("wa.sched.exists"))
	}
	return one(u.T("wa.sched.done", u.T("wa.p."+pack)))
}

// ---------- reminders (forwardable messages + statement links) ----------

// reminderText is the customer-facing reminder in the given language.
func reminderText(lang, party, company string, outstanding float64, oldest int) string {
	switch lang {
	case "ml":
		return fmt.Sprintf("നമസ്കാരം %s, %s-ൽ നിന്നുള്ള ഒരു സൗഹൃദ ഓർമ്മപ്പെടുത്തൽ: നിങ്ങളുടെ അക്കൗണ്ടിൽ %s കുടിശ്ശികയുണ്ട് (ഏറ്റവും പഴയ ബിൽ %d ദിവസം). ദയവായി എത്രയും വേഗം പണം അടയ്ക്കുക. നന്ദി!",
			party, company, books.INR(outstanding), oldest)
	case "ar":
		return fmt.Sprintf("عزيزي %s، تذكير ودّي من %s بأن مبلغ %s مستحق على حسابكم (أقدم فاتورة %d يومًا). نرجو السداد في أقرب وقت. شكرًا لكم!",
			party, company, books.INR(outstanding), oldest)
	case "hi":
		return fmt.Sprintf("नमस्ते %s जी, %s की ओर से याद दिलाना था कि आपके खाते में %s बकाया है (सबसे पुराना बिल %d दिन)। कृपया जल्द भुगतान करें। धन्यवाद!",
			party, company, books.INR(outstanding), oldest)
	case "ta":
		return fmt.Sprintf("வணக்கம் %s, %s சார்பாக ஒரு அன்பான நினைவூட்டல்: உங்கள் கணக்கில் %s நிலுவையில் உள்ளது (பழைய பில் %d நாட்கள்). தயவுசெய்து விரைவில் செலுத்துமாறு கேட்டுக்கொள்கிறோம். நன்றி!",
			party, company, books.INR(outstanding), oldest)
	}
	return fmt.Sprintf("Dear %s, this is a gentle reminder from %s that %s is outstanding on your account (oldest bill %d days). Kindly arrange payment at the earliest. Thank you!",
		party, company, books.INR(outstanding), oldest)
}

func (s *Server) waReminders(ctx context.Context, u *waUser) []waOut {
	if !u.can("owner", "accountant") {
		return one(u.T("wa.role"))
	}
	var ag books.Ageing
	if err := s.scoped(ctx, u.Sess.TenantID, func(tx pgx.Tx) error {
		var err error
		ag, err = books.AgeingReport(ctx, tx, u.Co, s.today(), false)
		return err
	}); err != nil {
		return one(u.T("wa.error"))
	}
	var due []books.PartyDue
	for _, p := range ag.Parties {
		if p.D31+p.D61+p.D90 > 0 {
			due = append(due, p)
		}
	}
	if len(due) == 0 {
		return one(u.T("wa.rem.none"))
	}
	out := one(u.T("wa.rem.title", len(due)))
	for i, p := range due {
		if i == 5 {
			out = append(out, waOut{Text: u.T("wa.more", len(due)-5)})
			break
		}
		msg := reminderText(u.Lang, p.Party, u.CoName, p.Outstanding, p.OldestDays)
		if s.wa.PublicURL != "" {
			if link, exp, err := s.shareLink(ctx, u.Sess, u.Co, p.Party, 7, s.wa.PublicURL, u.Lang, "whatsapp"); err == nil {
				msg += "\n\n" + u.T("wa.rem.link", exp) + " " + link
			}
		}
		out = append(out, waOut{Text: u.T("wa.rem.head", p.Party, books.INR(p.D31+p.D61+p.D90), p.OldestDays) + "\n\n" + msg})
	}
	return out
}

// ---------- quotations ----------

func (s *Server) waQuotes(ctx context.Context, u *waUser) []waOut {
	if !u.can("owner", "accountant") {
		return one(u.T("wa.role"))
	}
	type q struct {
		ID, Number, Party string
		Total             float64
	}
	var qs []q
	err := s.scoped(ctx, u.Sess.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id::text, number, party, COALESCE((doc->>'total')::float8, 0) FROM app.quotes
			WHERE company_guid = $1 AND status = 'open' ORDER BY created_at DESC LIMIT 10`, u.Co)
		if err != nil {
			return err
		}
		qs, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (q, error) {
			var x q
			return x, r.Scan(&x.ID, &x.Number, &x.Party, &x.Total)
		})
		return err
	})
	if err != nil {
		return one(u.T("wa.error"))
	}
	help := u.T("wa.q.how")
	if len(qs) == 0 {
		return one(u.T("wa.q.none") + "\n\n" + help)
	}
	var rows []waRow
	for _, x := range qs {
		rows = append(rows, waRow{"qo:" + x.ID, x.Number + " " + books.INR(x.Total), x.Party})
	}
	return []waOut{{Text: u.T("wa.q.title", len(qs)) + "\n\n" + help, ListLabel: u.T("wa.q.order"), Rows: rows}}
}

// "quote Sharma Traders 10 Steel Rod @ 450, 5 PVC Pipe @ 120 gst 18"
var (
	reQLine = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(?:x|×|nos|pcs|units?)?\s+([^@,;]+?)\s*@\s*(?:₹|rs\.?)?\s*([\d,]+(?:\.\d+)?)`)
	reQGST  = regexp.MustCompile(`(?i)\bgst\s*(\d{1,2})\s*%?`)
)

func (s *Server) waQuoteNew(ctx context.Context, u *waUser, text string) []waOut {
	if !u.can("owner", "accountant") {
		return one(u.T("wa.role"))
	}
	var ledgers []books.Ledger
	var items []books.StockRow
	err := s.scoped(ctx, u.Sess.TenantID, func(tx pgx.Tx) error {
		var err error
		if ledgers, err = books.Ledgers(ctx, tx, u.Co); err != nil {
			return err
		}
		st, err := books.StockSummary(ctx, tx, u.Co, s.today())
		items = st.Items
		return err
	})
	if err != nil {
		return one(u.T("wa.error"))
	}
	cust, ok := books.MatchLedger(ledgers, text, "Sundry Debtors")
	if !ok {
		return one(u.T("wa.q.nocust") + "\n\n" + u.T("wa.q.how"))
	}
	d := quoteDoc{Party: cust.Name, GSTPct: 18, Validity: 15}
	if m := reQGST.FindStringSubmatch(text); m != nil {
		d.GSTPct, _ = strconv.ParseFloat(m[1], 64)
	}
	for _, m := range reQLine.FindAllStringSubmatch(text, 50) {
		qty, _ := strconv.ParseFloat(m[1], 64)
		rate, _ := strconv.ParseFloat(strings.ReplaceAll(m[3], ",", ""), 64)
		name := strings.TrimSpace(m[2])
		if i := strings.Index(strings.ToLower(name), strings.ToLower(cust.Name)); i >= 0 { // "Sharma Traders 10 x" -> keep the item only
			name = strings.TrimSpace(name[i+len(cust.Name):])
		}
		item, ok := matchItem(items, name)
		if !ok {
			return one(u.T("wa.q.noitem", name))
		}
		d.Lines = append(d.Lines, struct {
			Item     string  `json:"item"`
			Qty      float64 `json:"qty"`
			Rate     float64 `json:"rate"`
			Discount float64 `json:"discount_pct"`
		}{Item: item, Qty: qty, Rate: rate})
	}
	if len(d.Lines) == 0 {
		return one(u.T("wa.q.how"))
	}
	var taxable float64
	var b strings.Builder
	for _, l := range d.Lines {
		taxable += l.Qty * l.Rate
		fmt.Fprintf(&b, "\n· %s × %g @ %s", l.Item, l.Qty, books.INR(l.Rate))
	}
	pid, err := s.waPend(ctx, u, "quote", d)
	if err != nil {
		return one(u.T("wa.error"))
	}
	body := u.T("wa.q.preview", d.Party) + b.String() + "\n" + u.T("wa.q.totals", books.INR(taxable), d.GSTPct, books.INR(taxable*(1+d.GSTPct/100)))
	return []waOut{{Text: body, Buttons: []waBtn{{"qc:" + pid, u.T("wa.b.createquote")}, {"qx:" + pid, u.T("wa.b.cancel")}}}}
}

// matchItem finds a stock item by exact, then contained, name (case-insensitive).
func matchItem(items []books.StockRow, name string) (string, bool) {
	n := strings.ToLower(strings.Join(strings.Fields(name), " "))
	if n == "" {
		return "", false
	}
	for _, it := range items {
		if strings.ToLower(it.Item) == n {
			return it.Item, true
		}
	}
	best := ""
	for _, it := range items {
		l := strings.ToLower(it.Item)
		if strings.Contains(l, n) || strings.Contains(n, l) {
			if best != "" {
				return "", false // ambiguous
			}
			best = it.Item
		}
	}
	return best, best != ""
}

func (s *Server) waQuoteCreate(ctx context.Context, u *waUser, pid string) []waOut {
	if !u.can("owner", "accountant") {
		return one(u.T("wa.role"))
	}
	var d quoteDoc
	if err := s.waTake(ctx, u, pid, "quote", &d); err != nil {
		return one(u.T("wa.expired"))
	}
	id, number, err := s.createQuote(ctx, u.Sess, u.Co, &d, "whatsapp")
	if err != nil {
		return one(u.T("wa.draft.cant") + "\n• " + err.Error())
	}
	return []waOut{{Text: u.T("wa.q.created", number, d.Party, books.INR(d.Total)),
		Buttons: []waBtn{{"qo:" + id, u.T("wa.b.order")}}}}
}

// ---------- audit ----------

func (s *Server) waAudit(ctx context.Context, u *waUser) []waOut {
	if !u.can("owner", "accountant") {
		return one(u.T("wa.role"))
	}
	var b strings.Builder
	b.WriteString(u.T("wa.audit.title"))
	err := s.scoped(ctx, u.Sess.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT at, actor, action FROM app.audit_events ORDER BY at DESC LIMIT 12`)
		if err != nil {
			return err
		}
		defer rows.Close()
		ist := time.FixedZone("IST", 5*3600+1800)
		for rows.Next() {
			var at time.Time
			var actor, action string
			if err := rows.Scan(&at, &actor, &action); err != nil {
				return err
			}
			fmt.Fprintf(&b, "\n%s · %s · %s", at.In(ist).Format("2 Jan 15:04"), actor, strings.ReplaceAll(action, "_", " "))
		}
		return rows.Err()
	})
	if err != nil {
		return one(u.T("wa.error"))
	}
	return one(b.String())
}

// ---------- alerts ----------

func (s *Server) waWatchCreate(ctx context.Context, u *waUser, pid string) []waOut {
	var rule books.WatchRule
	if err := s.waTake(ctx, u, pid, "watch", &rule); err != nil {
		return one(u.T("wa.expired"))
	}
	_, now, err := s.createWatch(ctx, u.Sess, u.Co, rule, u.Lang, "whatsapp")
	switch {
	case errors.Is(err, errWatchCap):
		return one(u.T("al.cap"))
	case err != nil:
		return one(u.T("al.invalid", err.Error()))
	}
	msg := u.T("al.created")
	if now != nil {
		msg += "\n\n" + u.T("al.already", books.INR(now.Value))
	}
	return one(msg)
}

func watchTitle(w books.WatchRule) string {
	switch w.Kind {
	case books.WatchPayment:
		return "💰 " + w.Party
	case books.WatchStock:
		return "📦 " + w.Item + " < " + strconv.FormatFloat(w.Qty, 'f', -1, 64)
	case books.WatchOverdue:
		if w.Party != "" {
			return "⏰ " + w.Party
		}
		return "⏰ ≥ " + books.INR(w.Amount)
	case books.WatchBalance:
		return "🏦 < " + books.INR(w.Amount)
	case books.WatchBillsDue:
		return "🧾 " + strconv.Itoa(w.Days) + "d"
	}
	return w.Kind
}

func (s *Server) waAlerts(ctx context.Context, u *waUser) []waOut {
	ws, err := s.listWatches(ctx, u.Sess, u.Co, u.Lang)
	if err != nil {
		return one(u.T("wa.error"))
	}
	if len(ws) == 0 {
		return one(u.T("al.list.none"))
	}
	var b strings.Builder
	b.WriteString(u.T("al.list.title", len(ws)))
	var rows []waRow
	for i, w := range ws {
		fmt.Fprintf(&b, "\n%d. %s", i+1, w.Readback)
		if i < 10 {
			rows = append(rows, waRow{"wstop:" + w.ID, fmt.Sprintf("%d. %s", i+1, watchTitle(w.Rule)), w.Readback})
		}
	}
	return []waOut{{Text: b.String() + "\n\n" + u.T("al.list.stophint"), ListLabel: u.T("wa.b.stopalert"), Rows: rows}}
}

// waStopNth stops the nth alert in the list order shown by "alerts".
func (s *Server) waStopNth(ctx context.Context, u *waUser, n int) []waOut {
	ws, err := s.listWatches(ctx, u.Sess, u.Co, u.Lang)
	if err != nil || n < 1 || n > len(ws) {
		return one(u.T("al.stopfail"))
	}
	if err := s.stopWatch(ctx, u.Sess, ws[n-1].ID, "whatsapp"); err != nil {
		return one(u.T("al.stopfail"))
	}
	return one(u.T("al.stopped") + "\n" + ws[n-1].Readback)
}
