package edge

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"agentlayer/internal/mocktally"
	"agentlayer/internal/proto"
	"agentlayer/internal/seed"
	"agentlayer/internal/tally"
)

// memUploader is an in-memory ingest with the same semantics as the real one:
// idempotency by key, newest AlterID wins, reconcile tombstones.
type memUploader struct {
	mu      sync.Mutex
	seen    map[string]proto.BatchResult
	records map[string]proto.Record // kind|guid
	deleted map[string]bool
	calls   int
	failN   int // fail the next N calls (simulate network loss after apply)
}

func newMem() *memUploader {
	return &memUploader{seen: map[string]proto.BatchResult{}, records: map[string]proto.Record{}, deleted: map[string]bool{}}
}

func (m *memUploader) Upload(_ context.Context, b proto.Batch) (proto.BatchResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	if err := b.Validate(); err != nil {
		return proto.BatchResult{}, &PermanentError{Status: 422, Body: err.Error()}
	}
	if r, ok := m.seen[b.IdempotencyKey]; ok {
		r.Duplicate = true
		return r, nil
	}
	var res proto.BatchResult
	if b.Reconcile {
		live := map[string]bool{}
		for _, g := range b.LiveGUIDs {
			live[g] = true
		}
		for k, r := range m.records {
			if k[:len(b.Kind)] == b.Kind && !live[r.GUID] && !m.deleted[k] {
				m.deleted[k] = true
				res.Tombstoned++
			}
		}
	}
	for _, r := range b.Records {
		k := b.Kind + "|" + r.GUID
		if old, ok := m.records[k]; ok && old.AlterID >= r.AlterID && !m.deleted[k] {
			res.Stale++
			continue
		}
		m.records[k] = r
		delete(m.deleted, k)
		res.Accepted++
	}
	m.seen[b.IdempotencyKey] = res
	if m.failN > 0 { // applied, but the response is "lost"
		m.failN--
		return proto.BatchResult{}, io.ErrUnexpectedEOF
	}
	return res, nil
}

func (m *memUploader) live(kind string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for k := range m.records {
		if k[:len(kind)] == kind && !m.deleted[k] {
			n++
		}
	}
	return n
}

func setup(t *testing.T) (*httptest.Server, *tally.Client, seed.Plan) {
	t.Helper()
	mt := mocktally.New([]string{"Agent Demo Pvt Ltd"}, "20260401")
	mt.Educational, mt.UTF16 = true, true
	srv := httptest.NewServer(mt)
	t.Cleanup(srv.Close)
	c := tally.New(srv.URL)
	plan := seed.Generate(time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), true, 1, 42, true)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	rep, err := seed.Apply(context.Background(), c, "Agent Demo Pvt Ltd", plan, 25, log)
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	if rep.VouchersCreated != len(plan.Vouchers) {
		t.Fatalf("seeded %d of %d vouchers", rep.VouchersCreated, len(plan.Vouchers))
	}
	// Seeding twice must be a no-op.
	rep2, err := seed.Apply(context.Background(), c, "Agent Demo Pvt Ltd", plan, 25, log)
	if err != nil || rep2.VouchersCreated != 0 || rep2.LedgersCreated != 0 {
		t.Fatalf("re-seed not idempotent: %+v %v", rep2, err)
	}
	return srv, c, plan
}

func TestSyncEndToEndAgainstMockTally(t *testing.T) {
	srv, c, plan := setup(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	mem := newMem()
	st, _ := LoadState(filepath.Join(t.TempDir(), "state.json"))
	eng := NewEngine(Config{DeviceID: "test-dev", WindowSize: 40, ReconcileEvery: 1}, c, mem, st, log)

	// 1. First sync pulls everything in windows of 40.
	sum, err := eng.RunOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := mem.live("voucher"); got != len(plan.Vouchers) {
		t.Fatalf("synced %d vouchers, want %d", got, len(plan.Vouchers))
	}
	if got := mem.live("ledger"); got != len(plan.Ledgers)+1 { // + default Cash
		t.Fatalf("synced %d ledgers, want %d", got, len(plan.Ledgers)+1)
	}
	if sum.Batches < len(plan.Vouchers)/40 {
		t.Fatalf("expected windowed batches, got %d", sum.Batches)
	}
	t.Logf("first sync: %+v", sum)

	// 2. Nothing changed: incremental sync sends no record batches.
	before := mem.calls
	sum, err = eng.RunOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Accepted != 0 {
		t.Fatalf("idle sync accepted %d records", sum.Accepted)
	}
	t.Logf("idle sync: %+v (%d calls, reconcile only)", sum, mem.calls-before)

	// 3. User edits one voucher and deletes another in Tally.
	vchs, _ := c.Export(ctx, "Agent Demo Pvt Ltd", tally.Kinds["voucher"], []string{"GUID"}, "")
	edit, del := vchs[3].GUID, vchs[7].GUID
	mustGet(t, srv.URL+"/__mock/alter?"+url.Values{"company": {"Agent Demo Pvt Ltd"}, "guid": {edit}, "narration": {"corrected"}}.Encode())
	mustGet(t, srv.URL+"/__mock/delete?"+url.Values{"company": {"Agent Demo Pvt Ltd"}, "guid": {del}}.Encode())
	sum, err = eng.RunOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Accepted != 1 || sum.Tombstoned != 1 {
		t.Fatalf("after edit+delete want accepted=1 tombstoned=1, got %+v", sum)
	}
	if n, _ := mem.records["voucher|"+edit].Fields["narration"].(string); n != "corrected" {
		t.Fatalf("edit not synced: %q", n)
	}
}

func TestLostResponseIsRetriedWithoutDoubleApply(t *testing.T) {
	_, c, plan := setup(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	mem := newMem()
	mem.failN = 1 // server applies the first batch but the response never arrives
	st, _ := LoadState(filepath.Join(t.TempDir(), "state.json"))
	eng := NewEngine(Config{DeviceID: "test-dev", WindowSize: 1000}, c, mem, st, log)
	if _, err := eng.RunOnce(ctx); err == nil {
		t.Fatal("expected the first cycle to fail")
	}
	sum, err := eng.RunOnce(ctx) // retry: same content -> same key -> recognised
	if err != nil {
		t.Fatal(err)
	}
	if sum.Duplicates != 1 {
		t.Fatalf("expected the retried batch to be detected as duplicate, got %+v", sum)
	}
	if got := mem.live("voucher"); got != len(plan.Vouchers) {
		t.Fatalf("vouchers %d, want %d", got, len(plan.Vouchers))
	}
}

func mustGet(t *testing.T, u string) {
	t.Helper()
	resp, err := http.Get(u)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("GET %s: %v %v", u, err, resp)
	}
	resp.Body.Close()
}

// Tally's company counters (AltMstId/AltVchId) let an idle cycle skip every
// per-kind export, and an edit to one voucher re-syncs only vouchers.
func TestChangeCountersSkipUnchangedKinds(t *testing.T) {
	srv, c, _ := setup(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	mem := newMem()
	st, _ := LoadState(filepath.Join(t.TempDir(), "state.json"))
	eng := NewEngine(Config{DeviceID: "test-dev", WindowSize: 40}, c, mem, st, log)
	if _, err := eng.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	sum, err := eng.RunOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if sum.SkippedUnchanged != len(tally.KindOrder) || sum.Batches != 0 {
		t.Fatalf("idle cycle should skip all %d kinds, got %+v", len(tally.KindOrder), sum)
	}
	vchs, _ := c.Export(ctx, "Agent Demo Pvt Ltd", tally.Kinds["voucher"], []string{"GUID"}, "")
	mustGet(t, srv.URL+"/__mock/alter?"+url.Values{"company": {"Agent Demo Pvt Ltd"}, "guid": {vchs[2].GUID}, "narration": {"changed"}}.Encode())
	sum, err = eng.RunOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Accepted != 1 || sum.SkippedUnchanged != len(tally.KindOrder)-1 {
		t.Fatalf("after one voucher edit want accepted=1 and masters skipped, got %+v", sum)
	}
}
