// Package posting defines the signed instruction that lets an approved draft
// reach Tally. The owner's browser signs the exact payload bytes with a
// non-extractable ECDSA P-256 key (WebCrypto). The connector on the Tally PC
// verifies that signature against keys pinned locally at enrollment, so a
// compromised cloud cannot forge or alter a posting.
package posting

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"os"
	"strings"
	"time"
)

type Entry struct {
	Ledger string  `json:"ledger"`
	Amount float64 `json:"amount"` // Tally sign: negative = debit
}

type InvLine struct {
	Item string  `json:"item"`
	Qty  float64 `json:"qty"`
	Rate float64 `json:"rate"`
}

type Voucher struct {
	Type      string    `json:"type"` // Payment | Receipt | Purchase | Sales Order
	Date      string    `json:"date"` // YYYY-MM-DD
	Party     string    `json:"party,omitempty"`
	Narration string    `json:"narration"`
	Entries   []Entry   `json:"entries"`
	Inventory []InvLine `json:"inventory,omitempty"`
	Reference string    `json:"reference,omitempty"` // supplier invoice no., quotation no.
}

func (v Voucher) Total() float64 {
	var t float64
	for _, e := range v.Entries {
		if e.Amount > 0 {
			t += e.Amount
		}
	}
	return t
}

// AllowedTypes is the write allow-list; anything else is refused everywhere.
var AllowedTypes = map[string]bool{"Payment": true, "Receipt": true, "Purchase": true, "Sales Order": true}

// CheckShape validates what every layer re-validates: type, date, balance.
func (v Voucher) CheckShape() error {
	if !AllowedTypes[v.Type] {
		return fmt.Errorf("voucher type %q is not allowed", v.Type)
	}
	if _, err := time.Parse("2006-01-02", v.Date); err != nil {
		return fmt.Errorf("bad date %q", v.Date)
	}
	switch v.Type {
	case "Payment", "Receipt":
		if len(v.Entries) != 2 {
			return errors.New("payment/receipt must have exactly two ledger lines")
		}
	case "Purchase":
		if len(v.Entries) < 2 || len(v.Entries) > 8 || v.Party == "" {
			return errors.New("purchase needs a supplier and 2-8 ledger lines")
		}
	case "Sales Order":
		if v.Party == "" || len(v.Inventory) == 0 || len(v.Inventory) > 50 {
			return errors.New("sales order needs a customer and 1-50 item lines")
		}
	}
	for _, i := range v.Inventory {
		if strings.TrimSpace(i.Item) == "" || i.Qty <= 0 || i.Rate < 0 || math.IsNaN(i.Qty+i.Rate) || math.IsInf(i.Qty+i.Rate, 0) {
			return errors.New("each item line needs an item, a positive quantity and a rate")
		}
	}
	var sum float64
	for _, e := range v.Entries {
		if strings.TrimSpace(e.Ledger) == "" || e.Amount == 0 || math.IsNaN(e.Amount) || math.IsInf(e.Amount, 0) {
			return errors.New("each line needs a ledger and a non-zero amount")
		}
		sum += e.Amount
	}
	if math.Abs(sum) > 0.005 {
		return fmt.Errorf("debits and credits differ by %.2f", sum)
	}
	if len(v.Narration) > 500 {
		return errors.New("narration too long")
	}
	return nil
}

type Payload struct {
	Version      int     `json:"v"`
	DraftID      string  `json:"draft_id"`
	TenantID     string  `json:"tenant_id"`
	CompanyGUID  string  `json:"company_guid"`
	CompanyName  string  `json:"company_name"`
	ApproverID   string  `json:"approver_id"`
	ApproverName string  `json:"approver_name"`
	KeyID        string  `json:"key_id"`
	IssuedAt     string  `json:"issued_at"`
	ExpiresAt    string  `json:"expires_at"`
	Voucher      Voucher `json:"voucher"`
}

func KeyID(spkiB64 string) (string, error) {
	der, err := base64.StdEncoding.DecodeString(spkiB64)
	if err != nil {
		return "", err
	}
	if _, err := parseKey(der); err != nil {
		return "", err
	}
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:8]), nil
}

func parseKey(der []byte) (*ecdsa.PublicKey, error) {
	k, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, err
	}
	ek, ok := k.(*ecdsa.PublicKey)
	if !ok || ek.Curve.Params().Name != "P-256" {
		return nil, errors.New("approver key must be ECDSA P-256")
	}
	return ek, nil
}

// Verify checks a WebCrypto ECDSA-SHA256 signature (IEEE P1363 r||s, base64)
// over the exact payload bytes.
func Verify(payload, sigB64, spkiB64 string) error {
	der, err := base64.StdEncoding.DecodeString(spkiB64)
	if err != nil {
		return err
	}
	pub, err := parseKey(der)
	if err != nil {
		return err
	}
	sig, err := base64.StdEncoding.DecodeString(sigB64)
	if err != nil || len(sig) != 64 {
		return errors.New("signature must be 64 bytes (P1363)")
	}
	h := sha256.Sum256([]byte(payload))
	r, s := new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])
	if !ecdsa.Verify(pub, h[:], r, s) {
		return errors.New("signature does not verify")
	}
	return nil
}

// Approvers is the locally pinned trust file on the Tally PC.
type Approvers struct {
	TenantID  string     `json:"tenant_id"`
	Approvers []Approver `json:"approvers"`
}

type Approver struct {
	KeyID string `json:"key_id"`
	Name  string `json:"name"`
	SPKI  string `json:"spki"`
}

func LoadApprovers(path string) (Approvers, error) {
	var a Approvers
	b, err := os.ReadFile(path)
	if err != nil {
		return a, err
	}
	return a, json.Unmarshal(b, &a)
}

func (a Approvers) Key(id string) (Approver, bool) {
	for _, x := range a.Approvers {
		if x.KeyID == id {
			return x, true
		}
	}
	return Approver{}, false
}

// Marker tags a posted voucher's narration so a retry can detect it was
// already posted (idempotent write-back).
func Marker(draftID string) string { return "[al:" + draftID + "]" }
