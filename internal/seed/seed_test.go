package seed

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

func fingerprint(p Plan) string {
	b, _ := json.Marshal(p)
	return fmt.Sprintf("%x", sha256.Sum256(b))[:16]
}

// The India demo books must not change when the generator is refactored.
func TestIndiaUnchanged(t *testing.T) {
	from, to := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	full, edu := fingerprint(Generate(from, to, false, 1, 42, true)), fingerprint(Generate(from, to, true, 1, 42, true))
	t.Logf("full %s edu %s", full, edu)
	if want := indiaFull; want != "" && full != want {
		t.Errorf("India full plan changed: %s, want %s", full, want)
	}
	if want := indiaEdu; want != "" && edu != want {
		t.Errorf("India educational plan changed: %s, want %s", edu, want)
	}
}

// LedgerXML for India's bank and capital must match what the demo always loaded.
func TestIndiaOpenings(t *testing.T) {
	p := Generate(time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 4, 30, 0, 0, 0, 0, time.UTC), false, 1, 42, true)
	for _, l := range p.Ledgers {
		x := LedgerXML(l)
		switch l.Name {
		case "HDFC Bank Current A/c":
			if !strings.Contains(x, "<OPENINGBALANCE>-2500000.00</OPENINGBALANCE>") {
				t.Error(x)
			}
		case "Owner's Capital":
			if !strings.Contains(x, "<OPENINGBALANCE>3476100.00</OPENINGBALANCE>") {
				t.Error(x)
			}
		}
	}
}

// The UAE books are in dirhams with one 5% VAT ledger, and balanced.
func TestUAE(t *testing.T) {
	p := GenerateFor(UAE, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC), false, 1, 42, true)
	vat, quarters := 0, 0
	for _, v := range p.Vouchers {
		sum := 0.0
		for _, e := range v.Entries {
			sum += e.Amount
			if strings.Contains(e.Ledger, "CGST") || strings.Contains(e.Ledger, "HDFC") {
				t.Fatalf("Indian ledger in UAE books: %+v", v)
			}
			if e.Ledger == "Output VAT 5%" {
				vat++
			}
		}
		for _, e := range v.Entries {
			if e.Amount == 0 {
				t.Errorf("zero amount in %s %s: %+v", v.Type, v.Key, e)
			}
		}
		if math.Abs(sum) > 0.01 {
			t.Errorf("unbalanced %s: %v", v.Key, sum)
		}
		if strings.HasPrefix(v.Narration, "VAT paid for Q") {
			quarters++
		}
	}
	if vat == 0 || quarters != 3 {
		t.Errorf("VAT entries %d, quarterly returns %d (want 3: Q1-Q3)", vat, quarters)
	}
}

const indiaFull, indiaEdu = "398b359a6f0debd4", "5a79d3b69d56be7d"
