package web

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"agentlayer/internal/assistant"
	"agentlayer/internal/books"
	"agentlayer/internal/i18n"
)

// Two-way WhatsApp via Meta's WhatsApp Business Cloud API.
// Security: every webhook POST must carry X-Hub-Signature-256 (HMAC-SHA256 of
// the raw body with the app secret); message ids are de-duplicated (Meta
// retries); only phone numbers linked by a one-time code get answers; the
// channel is read-only (no drafts, no approvals); work happens off the
// request path so Meta always gets a fast 200.
type waConfig struct {
	AppSecret, VerifyToken, AccessToken, PhoneNumberID, APIBase string
	PublicURL                                                   string // app URL for approval and statement links (WEB_PUBLIC_URL)
}

func waFromEnv() *waConfig {
	c := &waConfig{AppSecret: os.Getenv("WA_APP_SECRET"), VerifyToken: os.Getenv("WA_VERIFY_TOKEN"), AccessToken: os.Getenv("WA_ACCESS_TOKEN"),
		PhoneNumberID: os.Getenv("WA_PHONE_NUMBER_ID"), APIBase: os.Getenv("WA_API_BASE"),
		PublicURL: strings.TrimRight(os.Getenv("WEB_PUBLIC_URL"), "/")}
	if c.AppSecret == "" || c.VerifyToken == "" || c.AccessToken == "" || c.PhoneNumberID == "" {
		return nil
	}
	if c.APIBase == "" {
		c.APIBase = "https://graph.facebook.com/v21.0"
	}
	return c
}

func (s *Server) registerWhatsApp(mux *http.ServeMux, api func(string, string, func(http.ResponseWriter, *http.Request, Session))) {
	api("POST /api/whatsapp/link", "", s.handleWALink)
	api("POST /api/whatsapp/unlink", "", s.handleWAUnlink)
	if s.wa == nil {
		return
	}
	mux.HandleFunc("GET /webhooks/whatsapp", s.handleWAVerify)
	mux.HandleFunc("POST /webhooks/whatsapp", s.handleWAWebhook)
	s.waQueue = make(chan waMsg, 200)
	for range 2 {
		go s.waWorker()
	}
	go s.waEvents(context.Background())
}

func (s *Server) handleWAVerify(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("hub.mode") == "subscribe" && hmac.Equal([]byte(q.Get("hub.verify_token")), []byte(s.wa.VerifyToken)) {
		_, _ = io.WriteString(w, q.Get("hub.challenge"))
		return
	}
	http.Error(w, "forbidden", http.StatusForbidden)
}

func (s *Server) handleWAWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad body", 400)
		return
	}
	m := hmac.New(sha256.New, []byte(s.wa.AppSecret))
	m.Write(body) // the raw bytes, before any JSON parsing
	want := "sha256=" + hex.EncodeToString(m.Sum(nil))
	if !hmac.Equal([]byte(r.Header.Get("X-Hub-Signature-256")), []byte(want)) {
		s.log.Warn("whatsapp webhook: bad signature", "ip", clientIP(r))
		http.Error(w, "bad signature", http.StatusUnauthorized)
		return
	}
	var p struct {
		Entry []struct {
			Changes []struct {
				Value struct {
					Messages []struct {
						ID, From, Type string
						Text           struct{ Body string }
						Interactive    struct {
							Type        string
							ButtonReply struct{ ID, Title string } `json:"button_reply"`
							ListReply   struct{ ID, Title string } `json:"list_reply"`
						}
						Button struct{ Payload, Text string } // quick reply on a template
						Image  struct {
							ID       string
							MimeType string `json:"mime_type"`
							Caption  string
						}
						Document struct {
							ID       string
							MimeType string `json:"mime_type"`
							Filename string
							Caption  string
						}
					}
				}
			}
		}
	}
	_ = json.Unmarshal(body, &p)
	for _, e := range p.Entry {
		for _, c := range e.Changes {
			for _, msg := range c.Value.Messages {
				if msg.ID == "" {
					continue
				}
				in := waMsg{ID: msg.ID, From: digits(msg.From), Type: msg.Type}
				switch msg.Type {
				case "text":
					in.Text = strings.TrimSpace(msg.Text.Body)
				case "interactive":
					in.ReplyID, in.Text = msg.Interactive.ButtonReply.ID, msg.Interactive.ButtonReply.Title
					if msg.Interactive.Type == "list_reply" {
						in.ReplyID, in.Text = msg.Interactive.ListReply.ID, msg.Interactive.ListReply.Title
					}
				case "button":
					in.Type, in.ReplyID, in.Text = "interactive", msg.Button.Payload, msg.Button.Text
				case "image":
					in.MediaID, in.Mime, in.Text = msg.Image.ID, msg.Image.MimeType, msg.Image.Caption
				case "document":
					in.MediaID, in.Mime, in.Filename, in.Text = msg.Document.ID, msg.Document.MimeType, clip(msg.Document.Filename, 120), msg.Document.Caption
				default:
					in.Type = "other"
				}
				if len(in.ReplyID) > 256 || len(in.Text) > 4096 {
					continue
				}
				tag, err := s.pool.Exec(r.Context(), `INSERT INTO app.wa_seen (message_id) VALUES ($1) ON CONFLICT DO NOTHING`, msg.ID)
				if err != nil || tag.RowsAffected() == 0 {
					continue // already processed (Meta retry)
				}
				select {
				case s.waQueue <- in:
				default:
					s.log.Error("whatsapp queue full; message dropped", "id", msg.ID)
				}
			}
		}
	}
	w.WriteHeader(http.StatusOK)
}

var reLink = regexp.MustCompile(`(?i)^link\s+(\d{6})$`)

func (s *Server) waWorker() {
	for msg := range s.waQueue {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		for _, out := range s.waHandle(ctx, msg) {
			if err := s.waDeliver(ctx, msg.From, out); err != nil {
				s.log.Error("whatsapp send", "err", err)
				break
			}
		}
		cancel()
	}
}

func (s *Server) waHandle(ctx context.Context, msg waMsg) []waOut {
	lang := assistant.DetectLang(msg.Text)
	if lang == "en" && (reLink.MatchString(msg.Text) || !strings.ContainsAny(strings.ToLower(msg.Text), "abcdefghijklmnopqrstuvwxyz")) {
		lang = "ta" // Tamil-first: a bare code, emoji, photo or file gets Tamil system replies
	}
	T := func(k string, a ...any) string { return i18n.T(lang, k, a...) }
	var uid, tenant, name, role string
	var linked bool
	err := s.pool.QueryRow(ctx, `SELECT id::text, tenant_id::text, name, role, COALESCE(linked,false) FROM app.wa_user($1)`, msg.From).Scan(&uid, &tenant, &name, &role, &linked)
	if err != nil {
		if s.askLimit.allow("wa-unknown|" + msg.From) {
			return one(T("wa.unlinked"))
		}
		return nil
	}
	if m := reLink.FindStringSubmatch(msg.Text); m != nil && !linked && msg.Type == "text" {
		ok := false
		_ = s.scoped(ctx, tenant, func(tx pgx.Tx) error {
			var hash string
			if err := tx.QueryRow(ctx, `SELECT wa_code_hash FROM app.users WHERE id = $1 AND wa_pending_phone = $2 AND wa_code_expires > now()`, uid, msg.From).Scan(&hash); err != nil {
				return err
			}
			if !hmac.Equal([]byte(hash), []byte(hashToken(uid+"|"+m[1]))) {
				return nil
			}
			ok = true
			if _, err := tx.Exec(ctx, `UPDATE app.users SET wa_phone = $2, wa_pending_phone = NULL, wa_code_hash = NULL, wa_code_expires = NULL WHERE id = $1`, uid, msg.From); err != nil {
				return err
			}
			return s.audit(ctx, tx, name, "whatsapp_linked", map[string]any{"phone": mask(msg.From)})
		})
		if ok {
			return []waOut{{Text: T("wa.linked"), Buttons: []waBtn{{"menu:menu", T("wa.menu.button")}}}}
		}
		return one(T("wa.badcode"))
	}
	if !linked {
		return nil
	}
	if !s.askLimit.allow("wa|" + uid) {
		return one(T("wa.fast"))
	}
	u := &waUser{Sess: Session{UserID: uid, TenantID: tenant, Name: name, Role: role}}
	var prefCo, prefLang string
	_ = s.scoped(ctx, tenant, func(tx pgx.Tx) error {
		_ = tx.QueryRow(ctx, `SELECT COALESCE(wa_company,''), COALESCE(wa_lang,'') FROM app.users WHERE id = $1`, uid).Scan(&prefCo, &prefLang)
		var err error
		u.Companies, err = books.Companies(ctx, tx)
		return err
	})
	// Language: a real sentence sets it; commands, taps, photos and files keep the saved one.
	switch {
	case msg.Type == "text" && msg.Text != "" && !waCommand(msg.Text):
		u.Lang = lang
		if lang != prefLang {
			_ = s.scoped(ctx, tenant, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `UPDATE app.users SET wa_lang = $2 WHERE id = $1`, uid, lang)
				return err
			})
		}
	case prefLang != "":
		u.Lang = prefLang
	case msg.Type != "text" || waCommand(msg.Text):
		u.Lang = "ta" // Tamil-first until the user writes a real sentence or picks a language
	default:
		u.Lang = lang
	}
	for _, c := range u.Companies {
		if u.Co == "" || c.GUID == prefCo {
			u.Co, u.CoName = c.GUID, c.Name
		}
	}
	if u.Co == "" {
		return one(u.T("wa.nocompany"))
	}
	return s.waRoute(ctx, u, msg)
}

// waFormat turns an answer into plain WhatsApp text (no tables, ≤ 4000 chars).
func waFormat(a assistant.Answer, company, lang string) string {
	var b strings.Builder
	b.WriteString(strings.ReplaceAll(a.Text, "**", "*")) // WhatsApp bold is *single*
	if a.Table != nil && len(a.Table.Rows) > 0 {
		b.WriteString("\n")
		for i, row := range a.Table.Rows {
			if i == 8 {
				b.WriteString("\n" + i18n.T(lang, "wa.more", len(a.Table.Rows)-8))
				break
			}
			b.WriteString("\n• " + strings.Join(row[:min(len(row), 3)], " · "))
		}
	}
	b.WriteString("\n\n— " + company)
	out := b.String()
	if len(out) > 4000 {
		out = out[:3990] + "…"
	}
	return out
}

func digits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func mask(p string) string {
	if len(p) < 6 {
		return "****"
	}
	return p[:3] + strings.Repeat("*", len(p)-5) + p[len(p)-2:]
}

func (s *Server) handleWALink(w http.ResponseWriter, r *http.Request, sess Session) {
	var in struct{ Phone string }
	if err := decode(r, &in); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	p := digits(in.Phone)
	if len(p) == 10 {
		p = "91" + p // Indian mobile without country code
	}
	if len(p) < 11 || len(p) > 15 {
		jsonErr(w, 400, "enter a mobile number with country code, e.g. +91 98xxxxxxx")
		return
	}
	n, _ := rand.Int(rand.Reader, big.NewInt(1000000))
	code := fmt.Sprintf("%06d", n.Int64())
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(r.Context(), `UPDATE app.users SET wa_pending_phone = $2, wa_code_hash = $3, wa_code_expires = now() + interval '10 minutes' WHERE id = $1`,
			sess.UserID, p, hashToken(sess.UserID+"|"+code))
		return err
	})
	if err != nil {
		jsonErr(w, 409, "that number is already linked to another user")
		return
	}
	jsonOut(w, map[string]any{"code": code, "phone": "+" + p, "configured": s.wa != nil,
		"instruction": "From WhatsApp on +" + p + ", send \"LINK " + code + "\" to the business number within 10 minutes."})
}

func (s *Server) handleWAUnlink(w http.ResponseWriter, r *http.Request, sess Session) {
	_ = s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(r.Context(), `UPDATE app.users SET wa_phone = NULL, wa_pending_phone = NULL, wa_code_hash = NULL WHERE id = $1`, sess.UserID)
		if err == nil {
			err = s.audit(r.Context(), tx, sess.Name, "whatsapp_unlinked", nil)
		}
		return err
	})
	w.WriteHeader(204)
}
