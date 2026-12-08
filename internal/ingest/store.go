package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"agentlayer/internal/books"
	"agentlayer/internal/proto"
)

var (
	ErrUnknownDevice  = errors.New("unknown or revoked device")
	ErrUnsafeDeletion = errors.New("reconcile would delete too much; held for manual review")
)

type Device struct{ ID, TenantID string }

type Store struct{ Pool *pgxpool.Pool }

func (s *Store) LookupDevice(ctx context.Context, certSHA256 string) (Device, error) {
	var d Device
	err := s.Pool.QueryRow(ctx, `SELECT device_id, tenant_id::text FROM app.lookup_device($1)`, certSHA256).Scan(&d.ID, &d.TenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, ErrUnknownDevice
	}
	return d, err
}

// ApplyBatch applies one batch in a single transaction scoped to the device's
// tenant. The tenant comes from the certificate lookup, never from the body.
func (s *Store) ApplyBatch(ctx context.Context, d Device, b proto.Batch) (proto.BatchResult, error) {
	var res proto.BatchResult
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return res, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, d.TenantID); err != nil {
		return res, err
	}

	// Idempotency: a key we've seen means this exact batch was already applied.
	err = tx.QueryRow(ctx, `SELECT accepted, stale, tombstoned FROM app.ingest_batches WHERE tenant_id = $1 AND idempotency_key = $2`,
		d.TenantID, b.IdempotencyKey).Scan(&res.Accepted, &res.Stale, &res.Tombstoned)
	if err == nil {
		res.Duplicate = true
		return res, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return res, err
	}

	// The region follows the country set in Tally; a batch without one (older connector) keeps what's stored.
	if _, err := tx.Exec(ctx, `INSERT INTO app.companies (tenant_id, guid, name, region) VALUES ($1, $2, $3, $4)
		ON CONFLICT (tenant_id, guid) DO UPDATE SET name = EXCLUDED.name, last_sync_at = now(),
			region = CASE WHEN $5 THEN EXCLUDED.region ELSE app.companies.region END`,
		d.TenantID, b.CompanyGUID, b.CompanyName, books.RegionCode(b.CompanyCountry), b.CompanyCountry != ""); err != nil {
		return res, fmt.Errorf("upsert company: %w", err)
	}

	if b.Reconcile {
		if res.Tombstoned, err = reconcile(ctx, tx, d, b); err != nil {
			return res, err
		}
	} else if len(b.Records) > 0 {
		if res.Accepted, err = upsert(ctx, tx, d, b); err != nil {
			return res, err
		}
		res.Stale = len(dedupe(b.Records)) - res.Accepted
	}

	if _, err := tx.Exec(ctx, `INSERT INTO app.ingest_batches
		(tenant_id, idempotency_key, device_id, company_guid, kind, from_alter_id, to_alter_id, record_count, accepted, stale, tombstoned)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		d.TenantID, b.IdempotencyKey, d.ID, b.CompanyGUID, b.Kind, b.FromAlterID, b.ToAlterID,
		len(b.Records)+len(b.LiveGUIDs), res.Accepted, res.Stale, res.Tombstoned); err != nil {
		return res, fmt.Errorf("record batch: %w", err)
	}
	return res, tx.Commit(ctx)
}

// dedupe keeps the newest version per GUID (a window can't contain a GUID
// twice in practice, but ON CONFLICT would fail the whole batch if it did).
func dedupe(recs []proto.Record) []proto.Record {
	best := map[string]int{}
	var out []proto.Record
	for _, r := range recs {
		if i, ok := best[r.GUID]; ok {
			if r.AlterID > out[i].AlterID {
				out[i] = r
			}
			continue
		}
		best[r.GUID] = len(out)
		out = append(out, r)
	}
	return out
}

// upsert writes all records in one statement. The WHERE clause makes it
// order-independent: an older version never overwrites a newer one.
func upsert(ctx context.Context, tx pgx.Tx, d Device, b proto.Batch) (int, error) {
	recs := dedupe(b.Records)
	guids := make([]string, len(recs))
	masters := make([]int64, len(recs))
	alters := make([]int64, len(recs))
	data := make([]string, len(recs))
	for i, r := range recs {
		j, err := json.Marshal(r.Fields)
		if err != nil {
			return 0, err
		}
		guids[i], masters[i], alters[i], data[i] = r.GUID, r.MasterID, r.AlterID, string(j)
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO app.records (tenant_id, company_guid, kind, guid, master_id, alter_id, data)
		SELECT $1, $2, $3, g, m, a, d::jsonb
		FROM unnest($4::text[], $5::bigint[], $6::bigint[], $7::text[]) AS t(g, m, a, d)
		ON CONFLICT (tenant_id, company_guid, kind, guid) DO UPDATE
		  SET master_id = EXCLUDED.master_id, alter_id = EXCLUDED.alter_id, data = EXCLUDED.data,
		      deleted_at = NULL, synced_at = now()
		  WHERE app.records.alter_id < EXCLUDED.alter_id OR app.records.deleted_at IS NOT NULL`,
		d.TenantID, b.CompanyGUID, b.Kind, guids, masters, alters, data)
	if err != nil {
		return 0, fmt.Errorf("upsert records: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// reconcile tombstones objects missing from Tally's live set. A circuit
// breaker refuses mass deletion (e.g. a wrong company loaded, a Tally glitch
// returning a partial list) instead of silently wiping the customer's data.
func reconcile(ctx context.Context, tx pgx.Tx, d Device, b proto.Batch) (int, error) {
	var live, missing int
	err := tx.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE NOT (guid = ANY($4::text[])))
		FROM app.records WHERE tenant_id = $1 AND company_guid = $2 AND kind = $3 AND deleted_at IS NULL`,
		d.TenantID, b.CompanyGUID, b.Kind, b.LiveGUIDs).Scan(&live, &missing)
	if err != nil {
		return 0, err
	}
	if missing > max(10, live/5) {
		return 0, fmt.Errorf("%w: %d of %d %s records", ErrUnsafeDeletion, missing, live, b.Kind)
	}
	if missing == 0 {
		return 0, nil
	}
	tag, err := tx.Exec(ctx, `
		UPDATE app.records SET deleted_at = now()
		WHERE tenant_id = $1 AND company_guid = $2 AND kind = $3 AND deleted_at IS NULL AND NOT (guid = ANY($4::text[]))`,
		d.TenantID, b.CompanyGUID, b.Kind, b.LiveGUIDs)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// Command is an approved, signed draft waiting to be posted by the connector.
type Command struct {
	DraftID   string `json:"draft_id"`
	Payload   string `json:"payload"`
	Signature string `json:"signature"`
	KeyID     string `json:"key_id"`
}

func (s *Store) PendingCommands(ctx context.Context, d Device) ([]Command, error) {
	var out []Command
	err := s.scoped(ctx, d, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id::text, pending_payload, signature, approver_key_id FROM app.drafts
			WHERE status = 'approved' ORDER BY approved_at LIMIT 10`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Command, error) {
			var c Command
			return c, r.Scan(&c.DraftID, &c.Payload, &c.Signature, &c.KeyID)
		})
		return err
	})
	if out == nil {
		out = []Command{}
	}
	return out, err
}

// CompleteCommand records the connector's outcome. Only approved -> posted/failed
// is possible (enforced again by the app.draft_guard trigger).
func (s *Store) CompleteCommand(ctx context.Context, d Device, draftID, status, detail string) error {
	if status != "posted" && status != "failed" {
		return errors.New("status must be posted or failed")
	}
	return s.scoped(ctx, d, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE app.drafts SET status = $2, posted_at = now(), tally_result = $3 WHERE id = $1 AND status = 'approved'`,
			draftID, status, detail)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrUnknownDevice // nothing to complete; treat as not found
		}
		raw, _ := json.Marshal(map[string]string{"draft": draftID, "device": d.ID, "result": detail})
		_, err = tx.Exec(ctx, `INSERT INTO app.audit_events (tenant_id, actor, action, detail) VALUES ($1, $2, $3, $4)`,
			d.TenantID, "connector:"+d.ID, "draft_"+status, raw)
		return err
	})
}

func (s *Store) scoped(ctx context.Context, d Device, fn func(pgx.Tx) error) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, d.TenantID); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
