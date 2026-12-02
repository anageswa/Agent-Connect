package webpush

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// RFC 8291 Appendix A test vector.
func TestRFC8291Vector(t *testing.T) {
	must := func(s string) []byte {
		b, err := decodeB64(s)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	eph, err := ecdh.P256().NewPrivateKey(must("yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	sub := Subscription{P256dh: "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4", Auth: "BTBZMqHH6r4Tts7J_aSIgg"}
	got, err := encrypt(sub, must("V2hlbiBJIGdyb3cgdXAsIEkgd2FudCB0byBiZSBhIHdhdGVybWVsb24"), must("DGv6ra1nlYgDCS1FRnbzlw"), eph)
	if err != nil {
		t.Fatal(err)
	}
	want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if b64.EncodeToString(got) != want {
		t.Fatalf("ciphertext mismatch\n got %s\nwant %s", b64.EncodeToString(got), want)
	}
}

// decrypt plays the browser: recovers the plaintext with the UA private key.
func decrypt(t *testing.T, ua *ecdh.PrivateKey, auth, body []byte) []byte {
	salt, rs, idlen := body[:16], binary.BigEndian.Uint32(body[16:20]), int(body[20])
	asPub := body[21 : 21+idlen]
	if rs != 4096 {
		t.Fatalf("rs %d", rs)
	}
	pub, err := ecdh.P256().NewPublicKey(asPub)
	if err != nil {
		t.Fatal(err)
	}
	shared, _ := ua.ECDH(pub)
	cek, nonce := deriveKeys(shared, auth, ua.PublicKey().Bytes(), asPub, salt)
	blk, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(blk)
	pt, err := gcm.Open(nil, nonce, body[21+idlen:], nil)
	if err != nil {
		t.Fatal("decrypt:", err)
	}
	if pt[len(pt)-1] != 0x02 {
		t.Fatal("missing record delimiter")
	}
	return pt[:len(pt)-1]
}

func TestSendEndToEnd(t *testing.T) {
	keys, err := LoadOrCreate(filepath.Join(t.TempDir(), "vapid.pem"))
	if err != nil {
		t.Fatal(err)
	}
	ua, _ := ecdh.P256().GenerateKey(nil)
	auth := []byte("0123456789abcdef")
	var got []byte
	var hdr http.Header
	status := 201
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ = io.ReadAll(r.Body)
		hdr = r.Header
		w.WriteHeader(status)
	}))
	defer srv.Close()
	s := &Sender{Keys: keys, Subject: "https://demo.example", TestOrigin: srv.URL}
	sub := Subscription{Endpoint: srv.URL + "/push/abc", P256dh: b64.EncodeToString(ua.PublicKey().Bytes()), Auth: b64.EncodeToString(auth)}
	msg := []byte(`{"title":"Alert","body":"🔔 Payment received from Khan Hardware: ₹7,700."}`)
	if err := s.Send(context.Background(), sub, msg, Options{TTL: time.Hour, Urgency: "high", Topic: "alert1"}); err != nil {
		t.Fatal(err)
	}
	if string(decrypt(t, ua, auth, got)) != string(msg) {
		t.Fatal("payload mismatch")
	}
	if hdr.Get("Content-Encoding") != "aes128gcm" || hdr.Get("TTL") != "3600" || hdr.Get("Urgency") != "high" || hdr.Get("Topic") != "alert1" {
		t.Fatalf("headers %v", hdr)
	}
	// VAPID: k= is our public key, t= is an ES256 JWT for the endpoint origin.
	a := hdr.Get("Authorization")
	if !strings.HasPrefix(a, "vapid t=") || !strings.HasSuffix(a, ", k="+keys.Public) {
		t.Fatalf("authorization %q", a)
	}
	jwt := strings.TrimSuffix(strings.TrimPrefix(a, "vapid t="), ", k="+keys.Public)
	parts := strings.Split(jwt, ".")
	var claims struct {
		Aud string `json:"aud"`
		Exp int64  `json:"exp"`
		Sub string `json:"sub"`
	}
	cj, _ := b64.DecodeString(parts[1])
	_ = json.Unmarshal(cj, &claims)
	if claims.Aud != srv.URL || claims.Sub != "https://demo.example" || claims.Exp > time.Now().Add(24*time.Hour).Unix() {
		t.Fatalf("claims %+v", claims)
	}
	pubRaw, _ := b64.DecodeString(keys.Public)
	x, y := elliptic.Unmarshal(elliptic.P256(), pubRaw) //nolint:staticcheck // test-only parse
	sig, _ := b64.DecodeString(parts[2])
	h := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if !ecdsa.Verify(&ecdsa.PublicKey{Curve: elliptic.P256(), X: x, Y: y}, h[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("VAPID signature does not verify")
	}
	status = 410
	if err := s.Send(context.Background(), sub, msg, Options{}); err != ErrGone {
		t.Fatalf("410 -> %v, want ErrGone", err)
	}
}

func TestKeyFilePersistsAndIsPrivate(t *testing.T) {
	p := filepath.Join(t.TempDir(), "k", "vapid.pem")
	a, err := LoadOrCreate(p)
	if err != nil {
		t.Fatal(err)
	}
	b, err := LoadOrCreate(p)
	if err != nil || a.Public != b.Public {
		t.Fatal("key not reloaded", err)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode())
	}
}

func TestAllowedEndpoint(t *testing.T) {
	s := &Sender{TestOrigin: "http://127.0.0.1:19901"}
	for ep, want := range map[string]bool{
		"https://fcm.googleapis.com/fcm/send/abc":              true,
		"https://web.push.apple.com/QF3k":                      true,
		"https://updates.push.services.mozilla.com/wpush/v2/x": true,
		"https://wns2-par02p.notify.windows.com/w/?token=x":    true,
		"http://127.0.0.1:19901/push/1":                        true,
		"http://fcm.googleapis.com/fcm/send/abc":               false, // not https
		"https://fcm.googleapis.com:8443/x":                    false, // odd port
		"https://evil.com/fcm.googleapis.com":                  false,
		"https://fcm.googleapis.com.evil.com/x":                false,
		"https://user@fcm.googleapis.com/x":                    false,
		"http://127.0.0.1:8080/api/drafts":                     false,
		"http://169.254.169.254/latest/meta-data":              false,
	} {
		if s.AllowedEndpoint(ep) != want {
			t.Errorf("%s: want %v", ep, want)
		}
	}
	if !ValidKeys("BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4", "BTBZMqHH6r4Tts7J_aSIgg") || ValidKeys("AAAA", "BTBZMqHH6r4Tts7J_aSIgg") {
		t.Error("ValidKeys")
	}
}
