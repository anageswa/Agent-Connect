package web

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	qrcode "github.com/skip2/go-qrcode"
)

func (s *Server) registerSecurity(mux *http.ServeMux, api func(string, string, func(http.ResponseWriter, *http.Request, Session))) {
	mux.HandleFunc("POST /api/login/mfa", s.handleLoginMFA)
	api("GET /api/security", "", s.handleSecurityStatus)
	api("POST /api/mfa/setup", "", s.handleMFASetup)
	api("POST /api/mfa/enable", "", s.handleMFAEnable)
	api("POST /api/mfa/disable", "", s.handleMFADisable)
	api("POST /api/tokens", "owner,accountant", s.handleTokenCreate)
	api("POST /api/tokens/{id}/revoke", "owner,accountant", s.handleTokenRevoke)
}

// ---------------- secret encryption (AES-256-GCM) ----------------

func (s *Server) seal(plain []byte) (string, error) {
	block, err := aes.NewCipher(s.dataKey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, plain, []byte("totp"))), nil
}

func (s *Server) open(enc string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(s.dataKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(raw) < gcm.NonceSize() {
		return nil, errors.New("short ciphertext")
	}
	return gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], []byte("totp"))
}

// ---------------- TOTP (RFC 6238, SHA-1, 30 s, 6 digits) ----------------

func totp(secret []byte, step int64) string {
	m := hmac.New(sha1.New, secret)
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], uint64(step))
	m.Write(b[:])
	h := m.Sum(nil)
	o := h[len(h)-1] & 0x0f
	v := binary.BigEndian.Uint32(h[o:o+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", v%1000000)
}

// checkTOTP accepts the current step ±1 and returns the matched step, which
// must be greater than the last used one (a code can't be replayed).
func checkTOTP(secret []byte, code string, lastStep int64, now time.Time) (int64, bool) {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	cur := now.Unix() / 30
	for _, st := range []int64{cur - 1, cur, cur + 1} {
		if st > lastStep && hmac.Equal([]byte(totp(secret, st)), []byte(code)) {
			return st, true
		}
	}
	return 0, false
}

// mfa tokens bridge the password step and the code step (5 minutes).
func (s *Server) mfaToken(sess Session) string {
	sess.Expires = s.now().Add(5 * time.Minute).Unix()
	raw, _ := json.Marshal(sess)
	m := hmac.New(sha256.New, append([]byte("mfa|"), s.secret...))
	m.Write(raw)
	return base64.RawURLEncoding.EncodeToString(raw) + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (s *Server) parseMFAToken(t string) (Session, error) {
	p := strings.SplitN(t, ".", 2)
	if len(p) != 2 {
		return Session{}, errors.New("bad token")
	}
	raw, e1 := base64.RawURLEncoding.DecodeString(p[0])
	mac, e2 := base64.RawURLEncoding.DecodeString(p[1])
	m := hmac.New(sha256.New, append([]byte("mfa|"), s.secret...))
	m.Write(raw)
	if e1 != nil || e2 != nil || !hmac.Equal(mac, m.Sum(nil)) {
		return Session{}, errors.New("bad token")
	}
	var sess Session
	if json.Unmarshal(raw, &sess) != nil || s.now().Unix() > sess.Expires {
		return Session{}, errors.New("expired")
	}
	return sess, nil
}

func (s *Server) handleLoginMFA(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Requested-With") != "agentlayer" {
		jsonErr(w, 403, "missing CSRF header")
		return
	}
	if !s.loginLimit.allow(clientIP(r)) {
		jsonErr(w, 429, "too many attempts; wait a minute")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	var in struct{ Token, Code string }
	if err := decode(r, &in); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	sess, err := s.parseMFAToken(in.Token)
	if err != nil {
		jsonErr(w, 401, "sign in again")
		return
	}
	ok := false
	err = s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		var enc string
		var last int64
		if err := tx.QueryRow(r.Context(), `SELECT totp_secret_enc, totp_last_step FROM app.users WHERE id = $1 AND totp_enabled`, sess.UserID).Scan(&enc, &last); err != nil {
			return err
		}
		secret, err := s.open(enc)
		if err != nil {
			return err
		}
		step, good := checkTOTP(secret, in.Code, last, s.now())
		if !good {
			return s.audit(r.Context(), tx, sess.Name, "mfa_failed", map[string]any{"ip": clientIP(r)})
		}
		ok = true
		if _, err := tx.Exec(r.Context(), `UPDATE app.users SET totp_last_step = $2 WHERE id = $1`, sess.UserID, step); err != nil {
			return err
		}
		return s.audit(r.Context(), tx, sess.Name, "login", map[string]any{"ip": clientIP(r), "mfa": true})
	})
	if err != nil || !ok {
		jsonErr(w, 401, "wrong code")
		return
	}
	s.setSession(w, sess)
	jsonOut(w, map[string]string{"name": sess.Name, "role": sess.Role})
}

func (s *Server) handleSecurityStatus(w http.ResponseWriter, r *http.Request, sess Session) {
	out := map[string]any{}
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		var mfa bool
		var phone, pending *string
		if err := tx.QueryRow(r.Context(), `SELECT totp_enabled, wa_phone, wa_pending_phone FROM app.users WHERE id = $1`, sess.UserID).Scan(&mfa, &phone, &pending); err != nil {
			return err
		}
		out["mfa_enabled"], out["wa_phone"], out["wa_pending"] = mfa, phone, pending
		rows, err := tx.Query(r.Context(), `SELECT id, name, created_at, expires_at, last_used_at FROM app.api_tokens WHERE user_id = $1 AND NOT revoked ORDER BY created_at DESC`, sess.UserID)
		if err != nil {
			return err
		}
		type tok struct {
			ID, Name         string
			Created, Expires time.Time
			LastUsed         *time.Time
		}
		toks, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (tok, error) {
			var t tok
			return t, r.Scan(&t.ID, &t.Name, &t.Created, &t.Expires, &t.LastUsed)
		})
		if toks == nil {
			toks = []tok{}
		}
		out["tokens"] = toks
		out["whatsapp_configured"] = s.wa != nil
		return err
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	jsonOut(w, out)
}

func (s *Server) handleMFASetup(w http.ResponseWriter, r *http.Request, sess Session) {
	secret := make([]byte, 20)
	_, _ = rand.Read(secret)
	enc, err := s.seal(secret)
	if err != nil {
		s.fail(w, err)
		return
	}
	err = s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `UPDATE app.users SET totp_secret_enc = $2, totp_last_step = 0 WHERE id = $1 AND NOT totp_enabled`, sess.UserID, enc)
		if err == nil && tag.RowsAffected() == 0 {
			err = errors.New("two-step login is already on; turn it off first")
		}
		return err
	})
	if err != nil {
		jsonErr(w, 409, err.Error())
		return
	}
	b32 := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret)
	uri := "otpauth://totp/" + url.PathEscape("AgentLayer:"+sess.Name) + "?secret=" + b32 + "&issuer=AgentLayer&digits=6&period=30"
	png, err := qrcode.Encode(uri, qrcode.Medium, 220)
	if err != nil {
		s.fail(w, err)
		return
	}
	jsonOut(w, map[string]string{"secret": b32, "qr": "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)})
}

func (s *Server) mfaCodeOK(r *http.Request, tx pgx.Tx, userID, code string, requireEnabled bool) (bool, error) {
	var enc *string
	var last int64
	var enabled bool
	if err := tx.QueryRow(r.Context(), `SELECT totp_secret_enc, totp_last_step, totp_enabled FROM app.users WHERE id = $1`, userID).Scan(&enc, &last, &enabled); err != nil {
		return false, err
	}
	if enc == nil || enabled != requireEnabled {
		return false, nil
	}
	secret, err := s.open(*enc)
	if err != nil {
		return false, err
	}
	step, ok := checkTOTP(secret, code, last, s.now())
	if ok {
		_, err = tx.Exec(r.Context(), `UPDATE app.users SET totp_last_step = $2 WHERE id = $1`, userID, step)
	}
	return ok, err
}

func (s *Server) handleMFAEnable(w http.ResponseWriter, r *http.Request, sess Session) {
	var in struct{ Code string }
	_ = decode(r, &in)
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		ok, err := s.mfaCodeOK(r, tx, sess.UserID, in.Code, false)
		if err != nil || !ok {
			return errors.New("that code didn't match; check the time on your phone")
		}
		if _, err := tx.Exec(r.Context(), `UPDATE app.users SET totp_enabled = true WHERE id = $1`, sess.UserID); err != nil {
			return err
		}
		return s.audit(r.Context(), tx, sess.Name, "mfa_enabled", nil)
	})
	if err != nil {
		jsonErr(w, 400, err.Error())
		return
	}
	jsonOut(w, map[string]bool{"mfa_enabled": true})
}

func (s *Server) handleMFADisable(w http.ResponseWriter, r *http.Request, sess Session) {
	var in struct{ Code string }
	_ = decode(r, &in)
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		ok, err := s.mfaCodeOK(r, tx, sess.UserID, in.Code, true)
		if err != nil || !ok {
			return errors.New("enter a current code to turn two-step login off")
		}
		if _, err := tx.Exec(r.Context(), `UPDATE app.users SET totp_enabled = false, totp_secret_enc = NULL WHERE id = $1`, sess.UserID); err != nil {
			return err
		}
		return s.audit(r.Context(), tx, sess.Name, "mfa_disabled", nil)
	})
	if err != nil {
		jsonErr(w, 400, err.Error())
		return
	}
	jsonOut(w, map[string]bool{"mfa_enabled": false})
}

// ---------------- API tokens (for the MCP connector) ----------------

func hashToken(t string) string { h := sha256.Sum256([]byte(t)); return hex.EncodeToString(h[:]) }

func (s *Server) handleTokenCreate(w http.ResponseWriter, r *http.Request, sess Session) {
	var in struct {
		Company string `json:"company"`
		Name    string `json:"name"`
		Days    int    `json:"days"`
	}
	if err := decode(r, &in); err != nil || strings.TrimSpace(in.Name) == "" || len(in.Name) > 80 {
		jsonErr(w, 400, "give the token a name")
		return
	}
	if in.Days <= 0 || in.Days > 90 {
		in.Days = 30
	}
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	token := "al_pat_" + base64.RawURLEncoding.EncodeToString(raw)
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		if _, err := companyName(r.Context(), tx, in.Company); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `INSERT INTO app.api_tokens (tenant_id, user_id, company_guid, name, token_hash, expires_at)
			VALUES (current_setting('app.tenant_id')::uuid, $1, $2, $3, $4, now() + make_interval(days => $5))`,
			sess.UserID, in.Company, in.Name, hashToken(token), in.Days); err != nil {
			return err
		}
		return s.audit(r.Context(), tx, sess.Name, "api_token_created", map[string]any{"name": in.Name, "days": in.Days})
	})
	if err != nil {
		jsonErr(w, 400, err.Error())
		return
	}
	jsonOut(w, map[string]string{"token": token, "note": "Shown once. Read-only access to this company's reports."})
}

func (s *Server) handleTokenRevoke(w http.ResponseWriter, r *http.Request, sess Session) {
	_ = s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(r.Context(), `UPDATE app.api_tokens SET revoked = true WHERE id = $1 AND user_id = $2`, r.PathValue("id"), sess.UserID)
		if err == nil {
			err = s.audit(r.Context(), tx, sess.Name, "api_token_revoked", map[string]any{"id": r.PathValue("id")})
		}
		return err
	})
	w.WriteHeader(204)
}
