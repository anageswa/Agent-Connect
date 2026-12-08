// Package edge is the connector that runs on the customer's Tally PC.
//
// Security: read-only toward Tally (no import path exists here at all), talks
// to Tally on loopback only, talks to the cloud outbound-only over mTLS, and
// holds no credentials other than its own device certificate.
//
// Scale: incremental by AlterID, small windows so Tally is never asked for one
// huge export, throttled between requests, deterministic idempotency keys so
// retries are free, and periodic GUID reconciliation to catch deletes.
package edge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"agentlayer/internal/proto"
	"agentlayer/internal/tally"
)

type Uploader interface {
	Upload(ctx context.Context, b proto.Batch) (proto.BatchResult, error)
}

type Config struct {
	DeviceID       string
	Kinds          []string
	Companies      []string // allow-list by name; empty = all loaded companies
	WindowSize     int      // objects per Tally fetch and per upload
	ReconcileEvery int      // run delete reconciliation every N cycles (0 = never)
	Throttle       time.Duration
}

type Summary struct {
	Companies, Batches, Accepted, Stale, Duplicates, Tombstoned int
	SkippedUnchanged                                            int // kinds skipped because Tally's change counters didn't move
}

type Engine struct {
	cfg   Config
	tally *tally.Client
	up    Uploader
	state *State
	log   *slog.Logger
}

func NewEngine(cfg Config, t *tally.Client, up Uploader, st *State, log *slog.Logger) *Engine {
	if cfg.WindowSize <= 0 || cfg.WindowSize > proto.MaxRecordsPerBatch {
		cfg.WindowSize = 500
	}
	if len(cfg.Kinds) == 0 {
		cfg.Kinds = tally.KindOrder
	}
	return &Engine{cfg: cfg, tally: t, up: up, state: st, log: log}
}

func (e *Engine) RunOnce(ctx context.Context) (Summary, error) {
	var sum Summary
	comps, err := e.tally.Companies(ctx)
	if err != nil {
		return sum, fmt.Errorf("list companies: %w", err)
	}
	reconcile := e.cfg.ReconcileEvery > 0 && e.state.Cycles%e.cfg.ReconcileEvery == 0
	for _, c := range comps {
		if !e.allowed(c.Name) {
			continue
		}
		sum.Companies++
		seenMst, seenVch := e.state.Watermark(c.GUID, "_altmst"), e.state.Watermark(c.GUID, "_altvch")
		for _, kn := range e.cfg.Kinds {
			k, ok := tally.Kinds[kn]
			if !ok {
				return sum, fmt.Errorf("unknown kind %q", kn)
			}
			// One cheap counter read replaces an export per kind when nothing changed.
			if !reconcile && c.AltMst > 0 && c.AltVch > 0 &&
				((kn == "voucher" && c.AltVch == seenVch) || (kn != "voucher" && c.AltMst == seenMst)) {
				sum.SkippedUnchanged++
				continue
			}
			if err := e.syncKind(ctx, c, k, &sum); err != nil {
				return sum, fmt.Errorf("%s/%s: %w", c.Name, kn, err)
			}
			if reconcile {
				if err := e.reconcileKind(ctx, c, k, &sum); err != nil {
					return sum, fmt.Errorf("%s/%s reconcile: %w", c.Name, kn, err)
				}
			}
		}
		// Every kind for this company synced: remember Tally's counters.
		e.state.SetWatermark(c.GUID, "_altmst", c.AltMst)
		e.state.SetWatermark(c.GUID, "_altvch", c.AltVch)
	}
	e.state.Cycles++
	return sum, e.state.Save()
}

func (e *Engine) allowed(name string) bool {
	if len(e.cfg.Companies) == 0 {
		return true
	}
	for _, n := range e.cfg.Companies {
		if strings.EqualFold(n, name) {
			return true
		}
	}
	return false
}

func (e *Engine) syncKind(ctx context.Context, c tally.Company, k tally.Kind, sum *Summary) error {
	since := e.state.Watermark(c.GUID, k.Name)
	idx, err := e.tally.Index(ctx, c.Name, k, since)
	if err != nil {
		return fmt.Errorf("index: %w", err)
	}
	if len(idx) == 0 {
		return nil
	}
	e.log.Info("changes found", "company", c.Name, "kind", k.Name, "since", since, "count", len(idx))
	lo := since
	for start := 0; start < len(idx); start += e.cfg.WindowSize {
		end := min(start+e.cfg.WindowSize, len(idx))
		hi := idx[end-1].AlterID
		recs, err := e.tally.Range(ctx, c.Name, k, lo, hi)
		if err != nil {
			return fmt.Errorf("fetch (%d,%d]: %w", lo, hi, err)
		}
		b := proto.Batch{CompanyGUID: c.GUID, CompanyName: c.Name, CompanyCountry: c.Country, Kind: k.Name, FromAlterID: lo, ToAlterID: hi, Records: recs}
		b.IdempotencyKey = batchKey(e.cfg.DeviceID, b)
		res, err := e.up.Upload(ctx, b)
		if err != nil {
			return fmt.Errorf("upload (%d,%d]: %w", lo, hi, err)
		}
		e.state.SetWatermark(c.GUID, k.Name, hi)
		if err := e.state.Save(); err != nil { // persist progress per window: a crash re-sends at most one window
			return fmt.Errorf("save state: %w", err)
		}
		sum.Batches++
		sum.Accepted += res.Accepted
		sum.Stale += res.Stale
		if res.Duplicate {
			sum.Duplicates++
		}
		lo = hi
		e.sleep(ctx)
	}
	return nil
}

func (e *Engine) reconcileKind(ctx context.Context, c tally.Company, k tally.Kind, sum *Summary) error {
	guids, err := e.tally.GUIDs(ctx, c.Name, k)
	if err != nil {
		return err
	}
	if len(guids) == 0 {
		e.log.Warn("reconcile skipped: Tally returned no objects", "company", c.Name, "kind", k.Name)
		return nil
	}
	if len(guids) > proto.MaxLiveGUIDs {
		e.log.Warn("reconcile skipped: too many objects for one batch", "count", len(guids))
		return nil
	}
	sort.Strings(guids)
	b := proto.Batch{CompanyGUID: c.GUID, CompanyName: c.Name, CompanyCountry: c.Country, Kind: k.Name, Reconcile: true, LiveGUIDs: guids}
	b.IdempotencyKey = batchKey(e.cfg.DeviceID, b)
	res, err := e.up.Upload(ctx, b)
	if err != nil {
		return err
	}
	sum.Batches++
	sum.Tombstoned += res.Tombstoned
	if res.Tombstoned > 0 {
		e.log.Info("deletions detected", "company", c.Name, "kind", k.Name, "tombstoned", res.Tombstoned)
	}
	e.sleep(ctx)
	return nil
}

func (e *Engine) sleep(ctx context.Context) {
	if e.cfg.Throttle <= 0 {
		return
	}
	select {
	case <-ctx.Done():
	case <-time.After(e.cfg.Throttle):
	}
}

// batchKey is derived from content, so the same data always yields the same
// key: a retry after a lost response is recognised and not applied twice.
func batchKey(device string, b proto.Batch) string {
	h := sha256.New()
	fmt.Fprintf(h, "v1|%s|%s|%s|%d|%d|%t|", device, b.CompanyGUID, b.Kind, b.FromAlterID, b.ToAlterID, b.Reconcile)
	for _, r := range b.Records {
		fmt.Fprintf(h, "%s:%d|", r.GUID, r.AlterID)
	}
	for _, g := range b.LiveGUIDs {
		fmt.Fprintf(h, "%s|", g)
	}
	return hex.EncodeToString(h.Sum(nil))
}
