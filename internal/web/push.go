package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"agentlayer/internal/i18n"
	"agentlayer/internal/webpush"
)

// Push notifications to the installed app (Web Push). Each browser that allows
// notifications registers a subscription; alerts and entry updates are sent to
// every registered device of the user, encrypted to that device's key.
// Delivery is best-effort; the in-app notification list is the record.

const maxPushSubsPerUser = 10

type pushMsg struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
	Tag   string `json:"tag,omitempty"`
}

func (s *Server) registerPush(api func(string, string, func(http.ResponseWriter, *http.Request, Session))) {
	api("GET /api/push/key", "", s.handlePushKey)
	api("POST /api/push/subscribe", "", s.handlePushSubscribe)
	api("POST /api/push/unsubscribe", "", s.handlePushUnsubscribe)
	api("POST /api/push/test", "", s.handlePushTest)
}

func (s *Server) handlePushKey(w http.ResponseWriter, r *http.Request, sess Session) {
	if s.push == nil {
		jsonOut(w, map[string]any{"enabled": false})
		return
	}
	jsonOut(w, map[string]any{"enabled": true, "key": s.push.Keys.Public})
}

func (s *Server) handlePushSubscribe(w http.ResponseWriter, r *http.Request, sess Session) {
	if s.push == nil {
		jsonErr(w, 503, "notifications are not set up on this server")
		return
	}
	var in struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
		Lang  string `json:"lang"`
		Label string `json:"label"`
	}
	if err := decode(r, &in); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	if !s.push.AllowedEndpoint(in.Endpoint) || !webpush.ValidKeys(in.Keys.P256dh, in.Keys.Auth) {
		jsonErr(w, 400, "this browser's push service isn't supported")
		return
	}
	if in.Lang != "en" && in.Lang != "hi" {
		in.Lang = "ta"
	}
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `SELECT app.push_release($1)`, in.Endpoint); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `INSERT INTO app.push_subs (tenant_id, user_id, endpoint, p256dh, auth, lang, label)
			VALUES (current_setting('app.tenant_id')::uuid, $1, $2, $3, $4, $5, $6)`,
			sess.UserID, in.Endpoint, in.Keys.P256dh, in.Keys.Auth, in.Lang, clip(strings.TrimSpace(in.Label), 60)); err != nil {
			return err
		}
		// keep the newest few devices per user
		_, err := tx.Exec(r.Context(), `DELETE FROM app.push_subs WHERE user_id = $1 AND id NOT IN
			(SELECT id FROM app.push_subs WHERE user_id = $1 ORDER BY created_at DESC LIMIT $2)`, sess.UserID, maxPushSubsPerUser)
		return err
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	jsonOut(w, map[string]string{"status": "subscribed"})
}

func (s *Server) handlePushUnsubscribe(w http.ResponseWriter, r *http.Request, sess Session) {
	var in struct {
		Endpoint string `json:"endpoint"`
	}
	if err := decode(r, &in); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	_ = s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(r.Context(), `DELETE FROM app.push_subs WHERE user_id = $1 AND endpoint = $2`, sess.UserID, in.Endpoint)
		return err
	})
	w.WriteHeader(204)
}

// handlePushTest sends a test notification to the caller's own devices.
func (s *Server) handlePushTest(w http.ResponseWriter, r *http.Request, sess Session) {
	if s.push == nil {
		jsonErr(w, 503, "notifications are not set up on this server")
		return
	}
	if !s.askLimit.allow("pushtest|" + sess.UserID) {
		jsonErr(w, 429, "too many requests, try again in a minute")
		return
	}
	n := s.pushUser(r.Context(), sess.TenantID, sess.UserID, func(lang string) pushMsg {
		return pushMsg{Title: "AgentLayer", Body: i18n.T(lang, "pu.test"), URL: "/#/settings", Tag: "test"}
	})
	if n == 0 {
		jsonErr(w, 404, "no device is registered for notifications")
		return
	}
	jsonOut(w, map[string]int{"sent": n})
}

type pushSub struct {
	id, lang string
	sub      webpush.Subscription
}

// pushUser sends to every registered device of the user (message built in
// each device's language) and returns how many accepted it. Subscriptions the
// push service reports as gone are deleted.
func (s *Server) pushUser(ctx context.Context, tenant, userID string, build func(lang string) pushMsg) int {
	if s.push == nil {
		return 0
	}
	var subs []pushSub
	if err := s.scoped(ctx, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id::text, lang, endpoint, p256dh, auth FROM app.push_subs WHERE user_id = $1`, userID)
		if err != nil {
			return err
		}
		subs, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (pushSub, error) {
			var x pushSub
			return x, r.Scan(&x.id, &x.lang, &x.sub.Endpoint, &x.sub.P256dh, &x.sub.Auth)
		})
		return err
	}); err != nil {
		s.log.Warn("push subs", "err", err)
		return 0
	}
	var ok, gone []string
	for _, x := range subs {
		m := build(x.lang)
		m.Title, m.Body = clip(plainText(m.Title), 80), clip(plainText(m.Body), 1200)
		payload, _ := json.Marshal(m)
		sctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := s.push.Send(sctx, x.sub, payload, webpush.Options{TTL: 48 * time.Hour, Urgency: "high", Topic: topic(m.Tag)})
		cancel()
		switch {
		case err == nil:
			ok = append(ok, x.id)
		case errors.Is(err, webpush.ErrGone):
			gone = append(gone, x.id)
		default:
			s.log.Warn("push send", "err", err)
		}
	}
	if len(ok)+len(gone) > 0 {
		_ = s.scoped(ctx, tenant, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `UPDATE app.push_subs SET last_ok_at = now() WHERE id::text = ANY($1)`, ok); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `DELETE FROM app.push_subs WHERE id::text = ANY($1)`, gone)
			return err
		})
	}
	return len(ok)
}

// topic turns a tag into a Topic header value (url-safe, <= 32 chars), so a
// newer message replaces an undelivered older one about the same thing.
func topic(tag string) string {
	var b strings.Builder
	for _, c := range tag {
		if b.Len() == 32 {
			break
		}
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// plainText drops WhatsApp-style *bold* and _italic_ markers.
func plainText(s string) string {
	return strings.NewReplacer("*", "", "_", "").Replace(s)
}
