// Package webpush sends Web Push notifications (RFC 8030) with end-to-end
// encrypted payloads (RFC 8291, aes128gcm) and VAPID server identification
// (RFC 8292). Standard library only.
//
// The push service (Google, Apple, Mozilla, Microsoft) relays the message but
// cannot read it: the payload is encrypted to the browser's own key.
package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var b64 = base64.RawURLEncoding

// Keys is the server's VAPID key pair.
type Keys struct {
	priv   *ecdsa.PrivateKey
	Public string // base64url uncompressed P-256 point: the browser's applicationServerKey
}

// LoadOrCreate reads the VAPID private key from path, creating it (mode 0600)
// if the file does not exist. Keep this file: browsers' subscriptions are tied
// to the key, so a new key means every device must subscribe again.
func LoadOrCreate(path string) (*Keys, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}
		der, err := x509.MarshalPKCS8PrivateKey(k)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, err
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return nil, err
		}
		if err := pem.Encode(f, &pem.Block{Type: "PRIVATE KEY", Bytes: der}); err != nil {
			f.Close()
			return nil, err
		}
		if err := f.Close(); err != nil {
			return nil, err
		}
		return fromKey(k)
	}
	if err != nil {
		return nil, err
	}
	blk, _ := pem.Decode(raw)
	if blk == nil {
		return nil, errors.New("webpush: key file is not PEM")
	}
	key, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
	if err != nil {
		return nil, err
	}
	k, ok := key.(*ecdsa.PrivateKey)
	if !ok || k.Curve != elliptic.P256() {
		return nil, errors.New("webpush: key must be ECDSA P-256")
	}
	return fromKey(k)
}

func fromKey(k *ecdsa.PrivateKey) (*Keys, error) {
	pub, err := k.PublicKey.ECDH()
	if err != nil {
		return nil, err
	}
	return &Keys{priv: k, Public: b64.EncodeToString(pub.Bytes())}, nil
}

// Subscription is what the browser's PushManager.subscribe() returns.
type Subscription struct {
	Endpoint string
	P256dh   string // base64url browser public key (65 bytes)
	Auth     string // base64url auth secret (16 bytes)
}

// ErrGone means the subscription no longer exists (404/410): delete it.
var ErrGone = errors.New("webpush: subscription gone")

// Push services we deliver to. Endpoints come from browsers, so anything else
// is refused (no requests to arbitrary hosts from the server).
var pushHosts = []string{"fcm.googleapis.com", "android.googleapis.com", "push.apple.com", "push.services.mozilla.com", "notify.windows.com"}

// Sender delivers notifications.
type Sender struct {
	Keys    *Keys
	Subject string       // "mailto:..." or "https://..." contact for the push service (RFC 8292)
	Client  *http.Client // defaults to a 10s-timeout client
	// TestOrigin, if set (e.g. "http://127.0.0.1:19901"), is also allowed.
	// For local tests only.
	TestOrigin string
}

// AllowedEndpoint reports whether endpoint is an https URL on a known push
// service (or the configured test origin).
func (s *Sender) AllowedEndpoint(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.User != nil || len(endpoint) > 1000 {
		return false
	}
	if s.TestOrigin != "" && strings.HasPrefix(endpoint, strings.TrimRight(s.TestOrigin, "/")+"/") {
		return true
	}
	if u.Scheme != "https" || u.Port() != "" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	for _, p := range pushHosts {
		if h == p || strings.HasSuffix(h, "."+p) {
			return true
		}
	}
	return false
}

// Options for one message.
type Options struct {
	TTL     time.Duration // how long the push service keeps it if the device is offline
	Urgency string        // very-low | low | normal | high
	Topic   string        // replaces an undelivered message with the same topic (<= 32 url-safe chars)
}

// MaxPayload is the largest plaintext that fits one 4096-byte record.
const MaxPayload = 3800

// Send encrypts payload to the subscription and posts it to the push service.
func (s *Sender) Send(ctx context.Context, sub Subscription, payload []byte, o Options) error {
	if !s.AllowedEndpoint(sub.Endpoint) {
		return errors.New("webpush: endpoint not allowed")
	}
	if len(payload) > MaxPayload {
		return errors.New("webpush: payload too large")
	}
	body, err := Encrypt(sub, payload)
	if err != nil {
		return err
	}
	u, _ := url.Parse(sub.Endpoint)
	jwt, err := s.vapidJWT(u.Scheme+"://"+u.Host, time.Now())
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	ttl := o.TTL
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	req.Header.Set("TTL", strconv.Itoa(int(ttl.Seconds())))
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Authorization", "vapid t="+jwt+", k="+s.Keys.Public)
	if o.Urgency != "" {
		req.Header.Set("Urgency", o.Urgency)
	}
	if o.Topic != "" {
		req.Header.Set("Topic", o.Topic)
	}
	c := s.Client
	if c == nil {
		c = &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	switch {
	case resp.StatusCode == 404 || resp.StatusCode == 410:
		return ErrGone
	case resp.StatusCode >= 300:
		return fmt.Errorf("webpush: push service answered %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	return nil
}

// vapidJWT signs the RFC 8292 token (ES256) for the push service's origin.
func (s *Sender) vapidJWT(aud string, now time.Time) (string, error) {
	sub := s.Subject
	if !strings.HasPrefix(sub, "mailto:") && !strings.HasPrefix(sub, "https://") {
		sub = "mailto:webpush@localhost"
	}
	hdr := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`))
	claims, _ := json.Marshal(map[string]any{"aud": aud, "exp": now.Add(12 * time.Hour).Unix(), "sub": sub})
	signing := hdr + "." + b64.EncodeToString(claims)
	h := sha256.Sum256([]byte(signing))
	r, ss, err := ecdsa.Sign(rand.Reader, s.Keys.priv, h[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	ss.FillBytes(sig[32:])
	return signing + "." + b64.EncodeToString(sig), nil
}

// Encrypt produces the RFC 8291 aes128gcm body for one record.
func Encrypt(sub Subscription, plaintext []byte) ([]byte, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	eph, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return encrypt(sub, plaintext, salt, eph)
}

func encrypt(sub Subscription, plaintext, salt []byte, eph *ecdh.PrivateKey) ([]byte, error) {
	uaRaw, err := decodeB64(sub.P256dh)
	if err != nil {
		return nil, errors.New("webpush: bad p256dh")
	}
	auth, err := decodeB64(sub.Auth)
	if err != nil || len(auth) < 16 {
		return nil, errors.New("webpush: bad auth secret")
	}
	ua, err := ecdh.P256().NewPublicKey(uaRaw)
	if err != nil {
		return nil, errors.New("webpush: bad p256dh")
	}
	shared, err := eph.ECDH(ua)
	if err != nil {
		return nil, err
	}
	asPub := eph.PublicKey().Bytes()
	cek, nonce := deriveKeys(shared, auth, uaRaw, asPub, salt)
	blk, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}
	rec := append(append([]byte{}, plaintext...), 0x02) // last-record delimiter, no padding
	const rs = 4096
	if len(rec)+16 > rs {
		return nil, errors.New("webpush: payload too large")
	}
	out := make([]byte, 0, 16+4+1+len(asPub)+len(rec)+16)
	out = append(out, salt...)
	out = binary.BigEndian.AppendUint32(out, rs)
	out = append(out, byte(len(asPub)))
	out = append(out, asPub...)
	return gcm.Seal(out, nonce, rec, nil), nil
}

// deriveKeys is the RFC 8291 §3.4 key schedule.
func deriveKeys(shared, auth, uaPub, asPub, salt []byte) (cek, nonce []byte) {
	info := append(append([]byte("WebPush: info\x00"), uaPub...), asPub...)
	prkKey := hmacSHA256(auth, shared)
	ikm := hmacSHA256(prkKey, append(info, 0x01))
	prk := hmacSHA256(salt, ikm)
	cek = hmacSHA256(prk, []byte("Content-Encoding: aes128gcm\x00\x01"))[:16]
	nonce = hmacSHA256(prk, []byte("Content-Encoding: nonce\x00\x01"))[:12]
	return cek, nonce
}

func hmacSHA256(key, data []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write(data)
	return m.Sum(nil)
}

func decodeB64(s string) ([]byte, error) {
	s = strings.TrimRight(strings.NewReplacer("+", "-", "/", "_").Replace(s), "=")
	return b64.DecodeString(s)
}

// ValidKeys checks the browser's subscription keys without sending anything.
func ValidKeys(p256dh, auth string) bool {
	raw, err := decodeB64(p256dh)
	if err != nil {
		return false
	}
	if _, err := ecdh.P256().NewPublicKey(raw); err != nil {
		return false
	}
	a, err := decodeB64(auth)
	return err == nil && len(a) == 16
}
