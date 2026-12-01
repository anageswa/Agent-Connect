package books

import (
	"context"
	"math"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// TestAgeingTiesToLedgers runs against a synced database (set BOOKS_TEST_DB,
// e.g. the one scripts/e2e.sh leaves behind). Bill-wise ageing must equal each
// party's ledger balance, for both receivables and payables.
func TestAgeingTiesToLedgers(t *testing.T) {
	url := os.Getenv("BOOKS_TEST_DB")
	if url == "" {
		t.Skip("BOOKS_TEST_DB not set")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var tenant, company string
	if err := tx.QueryRow(ctx, `SELECT tenant_id::text, company_guid FROM app.records WHERE kind='voucher' LIMIT 1`).Scan(&tenant, &company); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenant); err != nil {
		t.Fatal(err)
	}
	asOf := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	tb, err := TrialBalanceReport(ctx, tx, company, asOf)
	if err != nil {
		t.Fatal(err)
	}
	for _, payables := range []bool{false, true} {
		group, want := "Sundry Debtors", map[string]float64{}
		if payables {
			group = "Sundry Creditors"
		}
		for _, r := range tb.Rows {
			if r.Group != group {
				continue
			}
			v := r.Debit - r.Credit
			if payables {
				v = -v
			}
			if v > 0.5 {
				want[r.Ledger] = v
			}
		}
		ag, err := AgeingReport(ctx, tx, company, asOf, payables)
		if err != nil {
			t.Fatal(err)
		}
		if len(want) == 0 {
			t.Fatalf("%s: no balances in the trial balance", group)
		}
		got := map[string]float64{}
		for _, p := range ag.Parties {
			got[p.Party] = p.Outstanding
		}
		for party, w := range want {
			if math.Abs(got[party]-w) > 1 {
				t.Errorf("%s %s: ageing %.2f, ledger %.2f", group, party, got[party], w)
			}
		}
		for party, g := range got {
			if _, ok := want[party]; !ok && g > 1 {
				t.Errorf("%s %s: ageing shows %.2f but ledger has no balance", group, party, g)
			}
		}
		t.Logf("%s: %d parties, total %.2f, buckets %v", group, len(ag.Parties), ag.Total, ag.Buckets)
	}
}
