// Package web is the customer-facing app: dashboard, chat with your books,
// reports, drafted entries with maker-checker approval, WhatsApp reminders and
// an audit trail.
//
// Security: stateless HMAC sessions (HttpOnly, SameSite=Strict), CSRF header on
// every mutation, strict CSP (no inline script), PBKDF2 passwords, rate limits,
// role checks in handlers AND in the database (RLS + draft trigger), and the
// app connects to Postgres as web_app, which cannot bypass RLS.
package web

import (
	"context"
	"embed"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"agentlayer/internal/assistant"
	"agentlayer/internal/books"
	"agentlayer/internal/i18n"
	"agentlayer/internal/llm"
	"agentlayer/internal/posting"
	"agentlayer/internal/webpush"
)

//go:embed static
var static embed.FS

type Config struct {
	Secret            []byte
	SecureCookies     bool
	ShowCostOverride  bool            // operator/demo switch; customers see costs only if this or their tenant setting is on
	DemoApproversFile string          // DEMO ONLY: write pinned approver keys where the local connector reads them
	DataKey           []byte          // 32-byte key encrypting secrets at rest (TOTP)
	Push              *webpush.Sender // nil: push notifications off
	Now               func() time.Time
}

type Server struct {
	pool          *pgxpool.Pool
	ai            *assistant.Assistant
	models        *llm.Set // nil = rules-only mode
	log           *slog.Logger
	secret        []byte
	secureCookies bool
	showCost      bool
	demoApprovers string
	regions       regionCache
	now           func() time.Time
	loginLimit    *limiter
	askLimit      *limiter
	dataKey       []byte
	wa            *waConfig
	waQueue       chan waMsg
	push          *webpush.Sender
	voice         *voiceConfig
}

func init() { _ = mime.AddExtensionType(".webmanifest", "application/manifest+json") }

func New(pool *pgxpool.Pool, models *llm.Set, log *slog.Logger, cfg Config) *Server {
	s := &Server{pool: pool, models: models, log: log, secret: cfg.Secret, secureCookies: cfg.SecureCookies,
		showCost: cfg.ShowCostOverride, demoApprovers: cfg.DemoApproversFile, now: cfg.Now,
		loginLimit: newLimiter(10, 5), askLimit: newLimiter(40, 20), dataKey: cfg.DataKey, wa: waFromEnv(), push: cfg.Push, voice: voiceFromEnv()}
	if s.now == nil {
		s.now = time.Now
	}
	return s
}

// scoped runs fn in a transaction where RLS limits every row to tenant.
func (s *Server) scoped(ctx context.Context, tenant string, fn func(pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenant); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Server) assistantFor(tenant string) *assistant.Assistant {
	return &assistant.Assistant{AI: s.models, DB: func(ctx context.Context, fn func(pgx.Tx) error) error { return s.scoped(ctx, tenant, fn) }}
}

func (s *Server) today() time.Time {
	t := s.now().In(time.FixedZone("IST", 5*3600+1800))
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(static, "static")
	files := http.FileServerFS(sub)
	mux.Handle("GET /", files)

	mux.HandleFunc("POST /api/login", s.handleLogin)
	mux.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) { s.clearSession(w); w.WriteHeader(204) })
	api := func(pattern string, roles string, h func(http.ResponseWriter, *http.Request, Session)) {
		mux.HandleFunc(pattern, s.authed(roles, h))
	}
	api("GET /api/me", "", s.handleMe)
	api("GET /api/dashboard", "", s.handleDashboard)
	api("POST /api/ask", "", s.handleAsk)
	api("GET /api/briefing", "", s.handleBriefing)
	api("GET /api/ledgers", "", s.handleLedgers)
	api("GET /api/reports/{name}", "", s.handleReport)
	api("GET /api/export/receivables.csv", "", s.handleReceivablesCSV)
	api("POST /api/drafts/preview", "owner,accountant", s.handleDraftPreview)
	api("POST /api/drafts/check", "owner,accountant", s.handleDraftCheck)
	api("POST /api/drafts", "owner,accountant", s.handleDraftCreate)
	api("GET /api/drafts", "", s.handleDraftList)
	api("POST /api/drafts/{id}/payload", "owner", s.handleDraftPayload)
	api("POST /api/drafts/{id}/approve", "owner", s.handleDraftApprove)
	api("POST /api/drafts/{id}/reject", "owner", s.handleDraftReject)
	api("POST /api/keys", "owner", s.handleRegisterKey)
	api("GET /api/devices", "owner", s.handleDeviceList)
	api("POST /api/devices/{kid}/endorse-payload", "owner", s.handleEndorsePayload)
	api("POST /api/devices/{kid}/endorse", "owner", s.handleEndorse)
	api("POST /api/devices/{kid}/revoke", "owner", s.handleDeviceRevoke)
	api("GET /api/reminders", "owner,accountant", s.handleReminders)
	api("GET /api/audit", "owner,accountant", s.handleAudit)
	api("GET /api/usage", "owner", s.handleUsage)
	api("POST /api/cfo", "owner,accountant", s.handleCFO)
	s.registerParity(mux, api)
	s.registerSecurity(mux, api)
	s.registerWhatsApp(mux, api)
	s.registerWatches(api)
	s.registerPush(api)
	s.registerVoice(api)
	mux.HandleFunc("POST /mcp", s.handleMCP) // own auth: API token, not the session cookie
	mux.HandleFunc("GET /mcp", s.handleMCP)  // answers 405: no SSE stream
	return securityHeaders(mux)
}

func securityHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(self), geolocation=()")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		h.ServeHTTP(w, r)
	})
}

func (s *Server) authed(roles string, h func(http.ResponseWriter, *http.Request, Session)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, err := s.session(r)
		if err != nil {
			jsonErr(w, 401, "please sign in")
			return
		}
		if r.Method != http.MethodGet && r.Header.Get("X-Requested-With") != "agentlayer" { // CSRF: custom header can't be sent cross-site without CORS
			jsonErr(w, 403, "missing CSRF header")
			return
		}
		if roles != "" && !strings.Contains(","+roles+",", ","+sess.Role+",") {
			jsonErr(w, 403, "your role ("+sess.Role+") can't do this")
			return
		}
		limit := int64(64 << 10)
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/bills/"):
			limit = 52 << 20 // up to 5 bills x 10 MB
		case strings.HasPrefix(r.URL.Path, "/api/bankrec/"):
			limit = 4 << 20
		case strings.HasPrefix(r.URL.Path, "/api/voice/"):
			limit = maxVoiceBytes + 64<<10
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		if reg := s.regionOf(r.Context(), sess.TenantID, requestCompany(r)); !reg.India() {
			lw := &localizing{ResponseWriter: w}
			h(lw, r, sess)
			lw.finish(reg)
			return
		}
		h(w, r, sess)
	}
}

func jsonOut(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func jsonErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	s.log.Error("request failed", "err", err)
	jsonErr(w, 500, "something went wrong")
}

func decode(r *http.Request, v any) error {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	return d.Decode(v)
}

func clientIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

func (s *Server) audit(ctx context.Context, tx pgx.Tx, actor, action string, detail map[string]any) error {
	raw, _ := json.Marshal(detail)
	_, err := tx.Exec(ctx, `INSERT INTO app.audit_events (tenant_id, actor, action, detail) VALUES (current_setting('app.tenant_id')::uuid, $1, $2, $3)`, actor, action, raw)
	return err
}

// ---------------- auth ----------------

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Requested-With") != "agentlayer" {
		jsonErr(w, 403, "missing CSRF header")
		return
	}
	if !s.loginLimit.allow(clientIP(r)) {
		jsonErr(w, 429, "too many attempts; wait a minute")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	var in struct{ Email, Password string }
	if err := decode(r, &in); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	var sess Session
	var hash string
	err := s.pool.QueryRow(r.Context(), `SELECT id::text, tenant_id::text, name, role, pw_hash FROM app.find_user($1)`, strings.TrimSpace(in.Email)).
		Scan(&sess.UserID, &sess.TenantID, &sess.Name, &sess.Role, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		checkPassword(in.Password, dummyHash)
		jsonErr(w, 401, "wrong email or password")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	if !checkPassword(in.Password, hash) {
		_ = s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
			return s.audit(r.Context(), tx, in.Email, "login_failed", map[string]any{"ip": clientIP(r)})
		})
		jsonErr(w, 401, "wrong email or password")
		return
	}
	var mfa bool
	_ = s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(), `SELECT totp_enabled FROM app.users WHERE id = $1`, sess.UserID).Scan(&mfa)
	})
	if mfa { // second step: no session until the authenticator code is checked
		jsonOut(w, map[string]any{"mfa_required": true, "mfa_token": s.mfaToken(sess)})
		return
	}
	_ = s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		return s.audit(r.Context(), tx, sess.Name, "login", map[string]any{"ip": clientIP(r)})
	})
	s.setSession(w, sess)
	jsonOut(w, map[string]string{"name": sess.Name, "role": sess.Role})
}

type settings struct {
	ShowCost  bool    `json:"show_cost"`
	BudgetUSD float64 `json:"-"`
}

func (s *Server) settings(ctx context.Context, tx pgx.Tx) settings {
	st := settings{BudgetUSD: 2}
	_ = tx.QueryRow(ctx, `SELECT show_ai_cost, monthly_ai_budget_usd::float8 FROM app.tenant_settings`).Scan(&st.ShowCost, &st.BudgetUSD)
	st.ShowCost = st.ShowCost || s.showCost
	return st
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request, sess Session) {
	out := map[string]any{"name": sess.Name, "role": sess.Role, "user_id": sess.UserID, "ai_enabled": s.models != nil, "voice": s.voice.mode()}
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		cs, err := books.Companies(r.Context(), tx)
		if err != nil {
			return err
		}
		type co struct {
			GUID     string `json:"guid"`
			Name     string `json:"name"`
			LastSync string `json:"last_sync"`
			Region   string `json:"region"`   // IN | AE
			Currency string `json:"currency"` // INR | AED
		}
		list := []co{}
		for _, c := range cs {
			reg := books.RegionByCode(c.Region)
			list = append(list, co{c.GUID, c.Name, c.LastSync.Format(time.RFC3339), reg.Code, reg.Currency})
		}
		out["companies"] = list
		var devices int
		_ = tx.QueryRow(r.Context(), `SELECT count(*) FROM app.approver_devices WHERE user_id = $1 AND status = 'active'`, sess.UserID).Scan(&devices)
		out["has_key"] = devices > 0
		out["devices"] = devices
		out["settings"] = s.settings(r.Context(), tx)
		out["today"] = s.today().Format("2006-01-02")
		return nil
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	jsonOut(w, out)
}

func company(r *http.Request) string { return r.URL.Query().Get("company") }

// uiLang is the interface language the browser sent (one of i18n.Langs).
func uiLang(r *http.Request) string {
	if l := r.URL.Query().Get("lang"); l != "" {
		return i18n.Norm(l)
	}
	return i18n.Norm(r.Header.Get("X-UI-Lang"))
}

// localizeNotes translates the fixed notes some reports carry.
func localizeNotes(v any, lang string) {
	switch x := v.(type) {
	case *books.PnL:
		x.Note = i18n.T(lang, "note.pnl")
	case *books.GSTSummary:
		x.Note = i18n.T(lang, "note.gst")
	case *books.BalanceSheet:
		if x.Note != "" {
			x.Note = i18n.T(lang, "note.bs")
		}
	}
}

// companyName also proves the company belongs to this tenant (RLS).
func companyName(ctx context.Context, tx pgx.Tx, guid string) (string, error) {
	var n string
	err := tx.QueryRow(ctx, `SELECT name FROM app.companies WHERE guid = $1`, guid).Scan(&n)
	return n, err
}

// ---------------- dashboard ----------------

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request, sess Session) {
	ctx, co, today := r.Context(), company(r), s.today()
	fy := books.Period{From: books.FYStart(today), To: today, Label: "FY to date"}
	out := map[string]any{}
	err := s.scoped(ctx, sess.TenantID, func(tx pgx.Tx) error {
		if _, err := companyName(ctx, tx, co); err != nil {
			return errNotFound
		}
		pos, err := books.CashPosition(ctx, tx, co, today)
		if err != nil {
			return err
		}
		pnl, err := books.ProfitAndLoss(ctx, tx, co, fy)
		if err != nil {
			return err
		}
		mon, _, err := books.Monthly(ctx, tx, co, fy)
		if err != nil {
			return err
		}
		ag, err := books.AgeingReport(ctx, tx, co, today, false)
		if err != nil {
			return err
		}
		recent, _, err := books.DayBook(ctx, tx, co, fy, "", 8)
		if err != nil {
			return err
		}
		var pending int
		_ = tx.QueryRow(ctx, `SELECT count(*) FROM app.drafts WHERE company_guid = $1 AND status = 'pending'`, co).Scan(&pending)
		var lastSync time.Time
		_ = tx.QueryRow(ctx, `SELECT last_sync_at FROM app.companies WHERE guid = $1`, co).Scan(&lastSync)
		top := ag.Parties
		if len(top) > 5 {
			top = top[:5]
		}
		out["position"], out["pnl"], out["monthly"], out["recent"] = pos, pnl, mon, recent
		out["ageing"] = map[string]any{"total": ag.Total, "buckets": ag.Buckets, "top": top}
		out["pending_drafts"], out["last_sync"] = pending, lastSync.Format(time.RFC3339)
		return nil
	})
	if errors.Is(err, errNotFound) {
		jsonErr(w, 404, "unknown company")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	jsonOut(w, out)
}

var errNotFound = errors.New("not found")

// ---------------- ask ----------------

func (s *Server) handleAsk(w http.ResponseWriter, r *http.Request, sess Session) {
	var in struct {
		Company  string           `json:"company"`
		Question string           `json:"question"`
		History  []assistant.Turn `json:"history"`
	}
	if err := decode(r, &in); err != nil || len(in.Question) > 500 || strings.TrimSpace(in.Question) == "" {
		jsonErr(w, 400, "ask a question of up to 500 characters")
		return
	}
	if !s.askLimit.allow(sess.UserID) {
		jsonErr(w, 429, "you're asking very fast; wait a moment")
		return
	}
	if len(in.History) > 6 {
		in.History = in.History[len(in.History)-6:]
	}
	var name string
	var st settings
	if err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		var err error
		name, err = companyName(r.Context(), tx, in.Company)
		st = s.settings(r.Context(), tx)
		return err
	}); err != nil {
		jsonErr(w, 404, "unknown company")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	ans, err := s.assistantFor(sess.TenantID).Ask(ctx, assistant.Request{TenantID: sess.TenantID, UserID: sess.UserID,
		CompanyGUID: in.Company, CompanyName: name, Question: in.Question, History: in.History, Today: s.today(), BudgetUSD: st.BudgetUSD})
	if err != nil {
		s.log.Error("ask", "err", err)
		if ans.Text == "" {
			jsonErr(w, 502, "the assistant couldn't answer right now; standard reports still work")
			return
		}
	}
	if !st.ShowCost {
		ans.Cost = nil // tracked for budgets, hidden from customers
	}
	jsonOut(w, ans)
}

// ---------------- reports ----------------

func (s *Server) handleLedgers(w http.ResponseWriter, r *http.Request, sess Session) {
	var out []books.Ledger
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		var err error
		out, err = books.Ledgers(r.Context(), tx, company(r))
		return err
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	jsonOut(w, out)
}

func (s *Server) period(r *http.Request) books.Period {
	today := s.today()
	p := books.Period{From: books.FYStart(today), To: today}
	if f, err := time.Parse("2006-01-02", r.URL.Query().Get("from")); err == nil {
		p.From = f
	}
	if t, err := time.Parse("2006-01-02", r.URL.Query().Get("to")); err == nil {
		p.To = t
	}
	p.Label = p.String()
	return p
}

func (s *Server) handleReport(w http.ResponseWriter, r *http.Request, sess Session) {
	ctx, co, p := r.Context(), company(r), s.period(r)
	var out any
	var src books.Source
	err := s.scoped(ctx, sess.TenantID, func(tx pgx.Tx) error {
		var err error
		switch r.PathValue("name") {
		case "pnl":
			var v books.PnL
			v, err = books.ProfitAndLoss(ctx, tx, co, p)
			localizeNotes(&v, uiLang(r))
			out, src = v, v.Source
		case "receivables", "payables":
			var v books.Ageing
			v, err = books.AgeingReport(ctx, tx, co, p.To, r.PathValue("name") == "payables")
			out, src = v, v.Source
		case "daybook":
			out, src, err = books.DayBook(ctx, tx, co, p, r.URL.Query().Get("q"), 200)
		case "ledger":
			var v books.Statement
			v, err = books.LedgerStatement(ctx, tx, co, r.URL.Query().Get("ledger"), p, 500)
			out, src = v, v.Source
		case "expenses":
			out, src, err = books.Expenses(ctx, tx, co, p, 50)
		case "monthly":
			out, src, err = books.Monthly(ctx, tx, co, p)
		case "trial-balance":
			var v books.TrialBalance
			v, err = books.TrialBalanceReport(ctx, tx, co, p.To)
			out, src = v, v.Source
		case "balance-sheet":
			var v books.BalanceSheet
			v, err = books.BalanceSheetReport(ctx, tx, co, p.To)
			localizeNotes(&v, uiLang(r))
			out, src = v, v.Source
		case "cash-flow":
			var v books.CashFlow
			v, err = books.CashFlowReport(ctx, tx, co, p)
			out, src = v, v.Source
		case "gst":
			var v books.GSTSummary
			v, err = books.GSTSummaryReport(ctx, tx, co, p)
			localizeNotes(&v, uiLang(r))
			out, src = v, v.Source
		case "stock":
			var v books.Stock
			v, err = books.StockSummary(ctx, tx, co, p.To)
			out, src = v, v.Source
		case "register":
			vt := r.URL.Query().Get("type")
			if !map[string]bool{"Sales": true, "Purchase": true, "Receipt": true, "Payment": true, "Journal": true, "Contra": true}[vt] {
				return errNotFound
			}
			out, src, err = books.Register(ctx, tx, co, p, vt, 300)
		default:
			return errNotFound
		}
		return err
	})
	if errors.Is(err, errNotFound) {
		jsonErr(w, 404, "unknown report")
		return
	}
	if err != nil {
		jsonErr(w, 400, err.Error())
		return
	}
	jsonOut(w, map[string]any{"data": out, "source": src})
}

func (s *Server) handleReceivablesCSV(w http.ResponseWriter, r *http.Request, sess Session) {
	var ag books.Ageing
	if err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		var err error
		ag, err = books.AgeingReport(r.Context(), tx, company(r), s.today(), false)
		return err
	}); err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="receivables-`+s.today().Format("2006-01-02")+`.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"Party", "Outstanding", "0-30 days", "31-60 days", "61-90 days", "90+ days", "Oldest (days)", "Last payment"})
	for _, p := range ag.Parties {
		_ = cw.Write([]string{csvSafe(p.Party), f2(p.Outstanding), f2(p.Current), f2(p.D31), f2(p.D61), f2(p.D90), fmt.Sprint(p.OldestDays), p.LastPayment})
	}
	cw.Flush()
}

// csvSafe neutralises spreadsheet formula injection from party names.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func f2(v float64) string { return fmt.Sprintf("%.2f", v) }

// ---------------- CFO desk ----------------

func (s *Server) handleCFO(w http.ResponseWriter, r *http.Request, sess Session) {
	var in struct {
		Company string       `json:"company"`
		WhatIf  books.WhatIf `json:"what_if"`
	}
	if err := decode(r, &in); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	if in.WhatIf.DelayWeeks < 0 || in.WhatIf.DelayWeeks > 12 || in.WhatIf.EarlyDiscount < 0 || in.WhatIf.EarlyDiscount > 20 ||
		in.WhatIf.ExtraMonthly < 0 || in.WhatIf.OrderAmount < 0 || in.WhatIf.OrderWeek < 0 || in.WhatIf.OrderWeek > 12 {
		jsonErr(w, 400, "what-if values out of range")
		return
	}
	var out books.CFODesk
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		if _, err := companyName(r.Context(), tx, in.Company); err != nil {
			return errNotFound
		}
		var err error
		out, err = books.Desk(r.Context(), tx, in.Company, s.today(), in.WhatIf, uiLang(r))
		return err
	})
	if errors.Is(err, errNotFound) {
		jsonErr(w, 404, "unknown company")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	jsonOut(w, out)
}

// ---------------- reminders ----------------

func (s *Server) handleReminders(w http.ResponseWriter, r *http.Request, sess Session) {
	var ag books.Ageing
	var name string
	emails := map[string]string{}
	if err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		var err error
		if name, err = companyName(r.Context(), tx, company(r)); err != nil {
			return err
		}
		ag, err = books.AgeingReport(r.Context(), tx, company(r), s.today(), false)
		if err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), `SELECT COALESCE(NULLIF(data->>'name',''), data->'name.list'->0->>'name'), data->>'email'
			FROM app.records WHERE company_guid = $1 AND kind = 'ledger' AND deleted_at IS NULL AND COALESCE(data->>'email','') <> ''`, company(r))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var n, e string
			if rows.Scan(&n, &e) == nil {
				emails[n] = e
			}
		}
		return rows.Err()
	}); err != nil {
		s.fail(w, err)
		return
	}
	type rem struct {
		books.PartyDue
		Overdue   float64 `json:"overdue"`
		MessageEN string  `json:"message_en"`
		MessageHI string  `json:"message_hi"`
		MessageTA string  `json:"message_ta"`
		MessageML string  `json:"message_ml"`
		MessageAR string  `json:"message_ar"`
		LinkEN    string  `json:"link_en"`
		LinkHI    string  `json:"link_hi"`
		LinkTA    string  `json:"link_ta"`
		LinkML    string  `json:"link_ml"`
		LinkAR    string  `json:"link_ar"`
		Email     string  `json:"email"`
	}
	out := []rem{}
	for _, p := range ag.Parties {
		overdue := p.D31 + p.D61 + p.D90
		en := fmt.Sprintf("Dear %s, this is a gentle reminder from %s that %s is outstanding on your account (oldest bill %d days). Kindly arrange payment at the earliest. Thank you!",
			p.Party, name, books.INR(p.Outstanding), p.OldestDays)
		hi := fmt.Sprintf("नमस्ते %s जी, %s की ओर से याद दिलाना था कि आपके खाते में %s बकाया है (सबसे पुराना बिल %d दिन)। कृपया जल्द भुगतान करें। धन्यवाद!",
			p.Party, name, books.INR(p.Outstanding), p.OldestDays)
		ta := fmt.Sprintf("வணக்கம் %s, %s சார்பாக ஒரு அன்பான நினைவூட்டல்: உங்கள் கணக்கில் %s நிலுவையில் உள்ளது (பழைய பில் %d நாட்கள்). தயவுசெய்து விரைவில் செலுத்துமாறு கேட்டுக்கொள்கிறோம். நன்றி!",
			p.Party, name, books.INR(p.Outstanding), p.OldestDays)
		// Click-to-chat: opens the user's own WhatsApp with the text ready. Nothing is sent automatically.
		wa := func(m string) string { return "https://wa.me/?text=" + url.QueryEscape(m) }
		ml, ar := reminderText("ml", p.Party, name, p.Outstanding, p.OldestDays), reminderText("ar", p.Party, name, p.Outstanding, p.OldestDays)
		out = append(out, rem{p, overdue, en, hi, ta, ml, ar, wa(en), wa(hi), wa(ta), wa(ml), wa(ar), emails[p.Party]})
	}
	jsonOut(w, map[string]any{"as_of": ag.AsOf, "total": ag.Total, "parties": out})
}

// ---------------- audit & usage ----------------

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request, sess Session) {
	out := map[string]any{}
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `SELECT received_at, device_id, kind, record_count, accepted, stale, tombstoned
			FROM app.ingest_batches ORDER BY received_at DESC LIMIT 25`)
		if err != nil {
			return err
		}
		type sync struct {
			At                                   time.Time `json:"at"`
			Device, Kind                         string
			Records, Accepted, Stale, Tombstoned int
		}
		syncs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (sync, error) {
			var x sync
			return x, r.Scan(&x.At, &x.Device, &x.Kind, &x.Records, &x.Accepted, &x.Stale, &x.Tombstoned)
		})
		if err != nil {
			return err
		}
		rows, err = tx.Query(r.Context(), `SELECT at, actor, action, detail FROM app.audit_events ORDER BY at DESC LIMIT 40`)
		if err != nil {
			return err
		}
		type ev struct {
			At     time.Time       `json:"at"`
			Actor  string          `json:"actor"`
			Action string          `json:"action"`
			Detail json.RawMessage `json:"detail"`
		}
		evs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ev, error) {
			var x ev
			return x, r.Scan(&x.At, &x.Actor, &x.Action, &x.Detail)
		})
		out["syncs"], out["events"] = syncs, evs
		return err
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	jsonOut(w, out)
}

func (s *Server) handleUsage(w http.ResponseWriter, r *http.Request, sess Session) {
	out := map[string]any{}
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		st := s.settings(r.Context(), tx)
		if !st.ShowCost {
			return errNotFound
		}
		rows, err := tx.Query(r.Context(), `SELECT tier, count(*), COALESCE(sum(usd),0)::float8,
			COALESCE(sum(input_tokens+cache_read_tokens+cache_write_tokens),0), COALESCE(sum(output_tokens),0)
			FROM app.ai_usage WHERE at >= date_trunc('month', now()) GROUP BY tier ORDER BY tier`)
		if err != nil {
			return err
		}
		type tier struct {
			Tier         string  `json:"tier"`
			Answers      int     `json:"answers"`
			USD          float64 `json:"usd"`
			InputTokens  int64   `json:"input_tokens"`
			OutputTokens int64   `json:"output_tokens"`
		}
		tiers, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (tier, error) {
			var x tier
			return x, r.Scan(&x.Tier, &x.Answers, &x.USD, &x.InputTokens, &x.OutputTokens)
		})
		out["tiers"], out["budget_usd"] = tiers, st.BudgetUSD
		return err
	})
	if errors.Is(err, errNotFound) {
		jsonErr(w, 404, "cost display is turned off")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	jsonOut(w, out)
}

// ---------------- approver keys ----------------

// writeDemoApprovers simulates the out-of-band step where an administrator
// pins approver keys on the Tally PC. DEMO ONLY: in production the cloud must
// never be able to change what the connector trusts.
func (s *Server) writeDemoApprovers(ctx context.Context, tenant string) {
	a := posting.Approvers{TenantID: tenant}
	_ = s.scoped(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT d.key_id, u.name, d.spki FROM app.approver_devices d JOIN app.users u ON u.id = d.user_id
			WHERE d.is_primary AND d.status = 'active' AND u.role = 'owner'`)
		if err != nil {
			return err
		}
		a.Approvers, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (posting.Approver, error) {
			var x posting.Approver
			return x, r.Scan(&x.KeyID, &x.Name, &x.SPKI)
		})
		return err
	})
	raw, _ := json.MarshalIndent(a, "", "  ")
	tmp := s.demoApprovers + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err == nil {
		_ = os.Rename(tmp, s.demoApprovers)
		s.log.Warn("DEMO: pinned approver keys for the local connector", "file", s.demoApprovers, "keys", len(a.Approvers))
	}
}
