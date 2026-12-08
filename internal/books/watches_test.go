package books

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestWatchDecide(t *testing.T) {
	ev := WatchRule{Kind: WatchPayment, Repeat: "once"}
	if f, _, act := ev.Decide(WatchResult{Hit: true}, true); !f || act {
		t.Fatal("event once: fires, then switches off")
	}
	if f, _, act := ev.Decide(WatchResult{Hit: false}, true); f || !act {
		t.Fatal("event: no new receipts, no fire, stays on")
	}
	ev.Repeat = "rearm"
	if f, _, act := ev.Decide(WatchResult{Hit: true}, true); !f || !act {
		t.Fatal("event rearm: fires and stays on")
	}
	st := WatchRule{Kind: WatchStock, Repeat: "rearm"}
	steps := []struct {
		hit, armed           bool
		fire, armedAfter, on bool
	}{
		{true, true, true, false, true},   // drops below: fire, disarm
		{true, false, false, false, true}, // still below: silent
		{false, false, false, true, true}, // recovers: re-arm
		{true, true, true, false, true},   // drops again: fire again
	}
	for i, s := range steps {
		f, a, on := st.Decide(WatchResult{Hit: s.hit}, s.armed)
		if f != s.fire || a != s.armedAfter || on != s.on {
			t.Fatalf("state step %d: got fire=%v armed=%v on=%v", i, f, a, on)
		}
	}
	st.Repeat = "once"
	if f, _, on := st.Decide(WatchResult{Hit: true}, true); !f || on {
		t.Fatal("state once: fires then switches off")
	}
}

func TestWatchCheck(t *testing.T) {
	for _, w := range []WatchRule{{Kind: "nope"}, {Kind: WatchPayment}, {Kind: WatchStock, Item: "x"}, {Kind: WatchBalance}} {
		if err := w.Check(); err == nil {
			t.Errorf("%+v should be invalid", w)
		}
	}
	w := WatchRule{Kind: WatchBillsDue}
	if err := w.Check(); err != nil || w.Days != 7 || w.Repeat != "once" {
		t.Fatalf("defaults: %+v %v", w, err)
	}
}

func TestMatchItem(t *testing.T) {
	items := []StockRow{{Item: "PVC Pipe"}, {Item: "PVC Pipe 2in"}, {Item: "Steel Rod"}}
	for q, want := range map[string]string{"alert me if pvc pipe 2in stock drops below 50": "PVC Pipe 2in", "steel rod below 10": "Steel Rod", "copper wire below 5": "",
		"Steel": "Steel Rod", "pvc": "", "pipe 2in": "PVC Pipe 2in", "ro": ""} {
		if got, _ := MatchItem(items, q); got != want {
			t.Errorf("%q: got %q want %q", q, got, want)
		}
	}
}

// TestEvalWatches runs every kind against a synced database (BOOKS_TEST_DB).
func TestEvalWatches(t *testing.T) {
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
	tx, _ := conn.Begin(ctx)
	defer tx.Rollback(ctx)
	var tenant, co string
	if err := tx.QueryRow(ctx, `SELECT tenant_id::text, company_guid FROM app.records WHERE kind='voucher' LIMIT 1`).Scan(&tenant, &co); err != nil {
		t.Fatal(err)
	}
	_, _ = tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenant)
	today := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	st, _ := StockSummary(ctx, tx, co, today)
	ag, _ := AgeingReport(ctx, tx, co, today, false)
	party := ag.Parties[0].Party
	cases := []struct {
		w   WatchRule
		hit bool
	}{
		{WatchRule{Kind: WatchStock, Item: st.Items[0].Item, Qty: st.Items[0].ClosingQty + 1}, true},
		{WatchRule{Kind: WatchStock, Item: st.Items[0].Item, Qty: 0.0001}, st.Items[0].ClosingQty < 0.0001},
		{WatchRule{Kind: WatchOverdue, Party: party, Amount: 1}, ag.Parties[0].D31+ag.Parties[0].D61+ag.Parties[0].D90 >= 1},
		{WatchRule{Kind: WatchOverdue, Amount: 1e12}, false},
		{WatchRule{Kind: WatchBalance, Amount: 1e12}, true},
		{WatchRule{Kind: WatchBalance, Amount: 1}, false},
		{WatchRule{Kind: WatchPayment, Party: party}, false}, // since now: no receipts arrive in the future
	}
	for _, c := range cases {
		since := time.Now()
		r, err := EvalWatch(ctx, tx, co, c.w, since, today)
		if err != nil {
			t.Fatalf("%+v: %v", c.w, err)
		}
		if r.Hit != c.hit {
			t.Errorf("%+v: hit=%v want %v (value %.2f)", c.w, r.Hit, c.hit, r.Value)
		}
	}
	// payment_received since long ago sees past receipts from that customer
	r, err := EvalWatch(ctx, tx, co, WatchRule{Kind: WatchPayment, Party: party}, time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), today)
	if err != nil || !r.Hit || len(r.Lines) == 0 {
		t.Fatalf("payment since 2020: %+v %v", r, err)
	}
	r, err = EvalWatch(ctx, tx, co, WatchRule{Kind: WatchBillsDue, Days: 90}, time.Now(), today)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("bills due in 90 days: %v %v", r.Value, r.Lines)
}
