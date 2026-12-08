// Package proto defines the wire contract between the edge connector and the
// cloud ingest service. Both sides validate it; the server never trusts the
// connector's claims about identity (that comes from the mTLS certificate).
package proto

import (
	"errors"
	"fmt"
)

const (
	MaxRecordsPerBatch = 5000
	MaxLiveGUIDs       = 500000
)

// Kinds is the allow-list of Tally object types the connector may sync.
var Kinds = map[string]bool{"group": true, "ledger": true, "stockitem": true, "voucher": true}

// Record is one Tally object. GUID is Tally's stable identity; AlterID grows
// every time the object changes, so it orders versions of the same object.
type Record struct {
	GUID     string         `json:"guid"`
	MasterID int64          `json:"master_id"`
	AlterID  int64          `json:"alter_id"`
	Fields   map[string]any `json:"fields"`
}

// Batch is one idempotent upload. The same IdempotencyKey always carries the
// same content, so retries after a timeout can never double-apply.
type Batch struct {
	IdempotencyKey string   `json:"idempotency_key"`
	CompanyGUID    string   `json:"company_guid"`
	CompanyName    string   `json:"company_name"`
	CompanyCountry string   `json:"company_country,omitempty"` // Tally's country for the company: sets currency and tax
	Kind           string   `json:"kind"`
	FromAlterID    int64    `json:"from_alter_id"` // exclusive
	ToAlterID      int64    `json:"to_alter_id"`   // inclusive
	Records        []Record `json:"records,omitempty"`

	// Reconcile batches carry the full set of live GUIDs for one kind so the
	// server can tombstone objects deleted in Tally (AlterID can't show deletes).
	Reconcile bool     `json:"reconcile,omitempty"`
	LiveGUIDs []string `json:"live_guids,omitempty"`
}

type BatchResult struct {
	Accepted   int  `json:"accepted"`
	Stale      int  `json:"stale"` // older than what the server already has
	Tombstoned int  `json:"tombstoned"`
	Duplicate  bool `json:"duplicate"` // idempotency key seen before; nothing re-applied
}

func (b *Batch) Validate() error {
	switch {
	case len(b.IdempotencyKey) < 16 || len(b.IdempotencyKey) > 128:
		return errors.New("idempotency_key: must be 16-128 chars")
	case b.CompanyGUID == "" || len(b.CompanyGUID) > 128:
		return errors.New("company_guid: required, max 128 chars")
	case len(b.CompanyName) > 512:
		return errors.New("company_name: max 512 chars")
	case len(b.CompanyCountry) > 64:
		return errors.New("company_country: max 64 chars")
	case !Kinds[b.Kind]:
		return fmt.Errorf("kind %q is not allowed", b.Kind)
	case len(b.Records) > MaxRecordsPerBatch:
		return fmt.Errorf("records: max %d per batch", MaxRecordsPerBatch)
	case len(b.LiveGUIDs) > MaxLiveGUIDs:
		return fmt.Errorf("live_guids: max %d", MaxLiveGUIDs)
	case b.Reconcile && len(b.Records) > 0:
		return errors.New("reconcile batches must not carry records")
	case b.Reconcile && len(b.LiveGUIDs) == 0:
		return errors.New("reconcile batch with no live GUIDs refused (would delete everything)")
	case !b.Reconcile && b.ToAlterID < b.FromAlterID:
		return errors.New("to_alter_id < from_alter_id")
	}
	for i, r := range b.Records {
		if r.GUID == "" || len(r.GUID) > 128 {
			return fmt.Errorf("records[%d]: bad guid", i)
		}
		if r.AlterID <= b.FromAlterID || r.AlterID > b.ToAlterID {
			return fmt.Errorf("records[%d]: alter_id %d outside batch window (%d,%d]", i, r.AlterID, b.FromAlterID, b.ToAlterID)
		}
	}
	return nil
}
