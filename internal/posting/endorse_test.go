package posting

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

type testKey struct {
	priv *ecdsa.PrivateKey
	spki string
	id   string
}

func newKey(t *testing.T) testKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKIXPublicKey(&k.PublicKey)
	spki := base64.StdEncoding.EncodeToString(der)
	id, err := KeyID(spki)
	if err != nil {
		t.Fatal(err)
	}
	return testKey{k, spki, id}
}

// sign produces a WebCrypto-style P1363 signature (r||s, 64 bytes).
func (k testKey) sign(t *testing.T, msg string) string {
	h := sha256.Sum256([]byte(msg))
	r, s, err := ecdsa.Sign(rand.Reader, k.priv, h[:])
	if err != nil {
		t.Fatal(err)
	}
	out := make([]byte, 64)
	r.FillBytes(out[:32])
	s.FillBytes(out[32:])
	return base64.StdEncoding.EncodeToString(out)
}

func TestResolveDeviceEndorsement(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	root, phone, stranger := newKey(t), newKey(t), newKey(t)
	ap := Approvers{TenantID: "t1", Approvers: []Approver{{KeyID: root.id, Name: "Rahul (Owner)", SPKI: root.spki}}}

	endorse := func(e Endorsement, by testKey) *SignedEndorsement {
		b, _ := json.Marshal(e)
		return &SignedEndorsement{Payload: string(b), Signature: by.sign(t, string(b))}
	}
	good := Endorsement{Version: 1, Type: "device-endorsement", TenantID: "t1", OwnerID: "u1", OwnerName: "Rahul (Owner)",
		KeyID: phone.id, SPKI: phone.spki, Label: "Phone", EndorserKeyID: root.id,
		IssuedAt: now.Format(time.RFC3339), ExpiresAt: now.Add(365 * 24 * time.Hour).Format(time.RFC3339)}
	payload := func(e *SignedEndorsement) Payload {
		return Payload{Version: 1, ApproverID: "u1", KeyID: phone.id, DeviceSPKI: phone.spki, Endorsement: e}
	}

	// The pinned key itself still works.
	if spki, name, err := ap.Resolve(root.id, Payload{}, now); err != nil || spki != root.spki || name != "Rahul (Owner)" {
		t.Fatalf("pinned key: %v", err)
	}
	// A properly endorsed device works, and takes the owner's pinned name.
	if spki, name, err := ap.Resolve(phone.id, payload(endorse(good, root)), now); err != nil || spki != phone.spki || name != "Rahul (Owner)" {
		t.Fatalf("endorsed device: %v", err)
	}

	bad := func(name string, keyID string, pl Payload, want string) {
		t.Helper()
		if _, _, err := ap.Resolve(keyID, pl, now); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: want error containing %q, got %v", name, want, err)
		}
	}
	bad("no endorsement", phone.id, payload(nil), "not pinned")
	bad("endorsed by an unpinned key", phone.id, payload(endorse(func() Endorsement { e := good; e.EndorserKeyID = stranger.id; return e }(), stranger)), "not pinned")
	bad("forged endorsement signature", phone.id, payload(endorse(good, stranger)), "signature invalid")
	bad("other tenant", phone.id, payload(endorse(func() Endorsement { e := good; e.TenantID = "t2"; return e }(), root)), "different tenant")
	bad("other person", phone.id, func() Payload { p := payload(endorse(good, root)); p.ApproverID = "u2"; return p }(), "someone else")
	bad("swapped device key", stranger.id, func() Payload {
		p := payload(endorse(good, root))
		p.KeyID, p.DeviceSPKI = stranger.id, stranger.spki
		return p
	}(), "does not match")
	bad("expired", phone.id, payload(endorse(func() Endorsement { e := good; e.ExpiresAt = now.Add(-time.Hour).Format(time.RFC3339); return e }(), root)), "expired")
	bad("wrong type", phone.id, payload(endorse(func() Endorsement { e := good; e.Type = "anything"; return e }(), root)), "unsupported")
}
