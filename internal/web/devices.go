package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"agentlayer/internal/i18n"
	"agentlayer/internal/posting"
)

// Approval devices.
//
// An owner's first device is their primary key: it is what the Tally PC pins
// (an administrator copies it there; the demo does it automatically). Any
// further device (a phone opened from a WhatsApp link, a second laptop) starts
// "pending" and becomes usable only when the primary device signs an
// endorsement for it. The Tally PC checks that endorsement against the pinned
// key (posting.Approvers.Resolve), so the server can carry trust but cannot
// create it. Revoking only removes trust. A lost primary is replaced by
// re-pinning on the Tally PC, never by a server-side reset.

const endorsementValidity = 365 * 24 * time.Hour

type device struct {
	KeyID       string     `json:"key_id"`
	Label       string     `json:"label"`
	Status      string     `json:"status"`
	IsPrimary   bool       `json:"is_primary"`
	CreatedAt   time.Time  `json:"created_at"`
	ActivatedAt *time.Time `json:"activated_at"`
	spki        string
	endorsement *string
	endorseSig  *string
}

func (s *Server) myDevices(ctx context.Context, tx pgx.Tx, userID string) ([]device, error) {
	rows, err := tx.Query(ctx, `SELECT key_id, label, status, is_primary, created_at, activated_at, spki, endorsement, endorsement_sig
		FROM app.approver_devices WHERE user_id = $1 AND status <> 'revoked' ORDER BY is_primary DESC, created_at`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (device, error) {
		var d device
		return d, r.Scan(&d.KeyID, &d.Label, &d.Status, &d.IsPrimary, &d.CreatedAt, &d.ActivatedAt, &d.spki, &d.endorsement, &d.endorseSig)
	})
}

func (s *Server) handleDeviceList(w http.ResponseWriter, r *http.Request, sess Session) {
	var ds []device
	if err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		var err error
		ds, err = s.myDevices(r.Context(), tx, sess.UserID)
		return err
	}); err != nil {
		s.fail(w, err)
		return
	}
	if ds == nil {
		ds = []device{}
	}
	jsonOut(w, ds)
}

func cleanLabel(l string) string {
	l = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 32 {
			return -1
		}
		return r
	}, l))
	if l == "" {
		l = "Device"
	}
	return clip(l, 60)
}

// handleRegisterKey registers this browser's key. The first device becomes the
// primary (pinned) key; later devices wait for an endorsement. Idempotent.
func (s *Server) handleRegisterKey(w http.ResponseWriter, r *http.Request, sess Session) {
	var in struct {
		SPKI  string `json:"spki"`
		Label string `json:"label"`
	}
	if err := decode(r, &in); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	kid, err := posting.KeyID(in.SPKI)
	if err != nil {
		jsonErr(w, 400, "invalid key: "+err.Error())
		return
	}
	label := cleanLabel(in.Label)
	var status string
	var primary bool
	err = s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		var owner string
		if err := tx.QueryRow(r.Context(), `SELECT user_id::text, status, is_primary FROM app.approver_devices WHERE key_id = $1`, kid).Scan(&owner, &status, &primary); err == nil {
			if owner != sess.UserID {
				return errors.New("this key belongs to someone else")
			}
			return nil // already registered: report its status
		}
		var active int
		if err := tx.QueryRow(r.Context(), `SELECT count(*) FROM app.approver_devices WHERE user_id = $1 AND is_primary AND status = 'active'`, sess.UserID).Scan(&active); err != nil {
			return err
		}
		status, primary = "pending", active == 0
		if primary {
			status = "active"
		}
		if _, err := tx.Exec(r.Context(), `INSERT INTO app.approver_devices (key_id, tenant_id, user_id, spki, label, is_primary, status, activated_at)
			VALUES ($1, current_setting('app.tenant_id')::uuid, $2, $3, $4, $5, $6, CASE WHEN $5 THEN now() END)`,
			kid, sess.UserID, in.SPKI, label, primary, status); err != nil {
			return err
		}
		if primary { // keep the legacy columns in step for older clients
			if _, err := tx.Exec(r.Context(), `UPDATE app.users SET approver_key_id = $1, approver_spki = $2 WHERE id = $3 AND approver_key_id IS NULL`, kid, in.SPKI, sess.UserID); err != nil {
				return err
			}
			return s.audit(r.Context(), tx, sess.Name, "approver_key_registered", map[string]any{"key_id": kid, "label": label, "primary": true})
		}
		return s.audit(r.Context(), tx, sess.Name, "approver_device_requested", map[string]any{"key_id": kid, "label": label})
	})
	if err != nil {
		jsonErr(w, 409, err.Error())
		return
	}
	if primary && status == "active" && s.demoApprovers != "" {
		s.writeDemoApprovers(r.Context(), sess.TenantID)
	}
	if !primary && status == "pending" {
		s.deviceAlert(sess, "wa.dev.requested", label)
	}
	jsonOut(w, map[string]any{"key_id": kid, "status": status, "is_primary": primary})
}

// primaryOf returns the caller's active primary device matching spki.
func primaryOf(ds []device, spki string) (device, bool) {
	kid, err := posting.KeyID(spki)
	if err != nil {
		return device{}, false
	}
	for _, d := range ds {
		if d.KeyID == kid && d.IsPrimary && d.Status == "active" {
			return d, true
		}
	}
	return device{}, false
}

// handleEndorsePayload builds the exact endorsement bytes the primary device signs.
func (s *Server) handleEndorsePayload(w http.ResponseWriter, r *http.Request, sess Session) {
	var in struct {
		EndorserSPKI string `json:"endorser_spki"`
	}
	if err := decode(r, &in); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	target := r.PathValue("kid")
	var payload string
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		ds, err := s.myDevices(r.Context(), tx, sess.UserID)
		if err != nil {
			return err
		}
		root, ok := primaryOf(ds, in.EndorserSPKI)
		if !ok {
			return errors.New("only your primary device can add another device")
		}
		var t *device
		for i := range ds {
			if ds[i].KeyID == target && ds[i].Status == "pending" {
				t = &ds[i]
			}
		}
		if t == nil {
			return errors.New("no device of yours is waiting with that key")
		}
		now := s.now().UTC()
		e := posting.Endorsement{Version: 1, Type: "device-endorsement", TenantID: sess.TenantID, OwnerID: sess.UserID, OwnerName: sess.Name,
			KeyID: t.KeyID, SPKI: t.spki, Label: t.Label, EndorserKeyID: root.KeyID,
			IssuedAt: now.Format(time.RFC3339), ExpiresAt: now.Add(endorsementValidity).Format(time.RFC3339)}
		b, _ := json.Marshal(e)
		payload = string(b)
		_, err = tx.Exec(r.Context(), `UPDATE app.approver_devices SET pending_payload = $1 WHERE key_id = $2 AND status = 'pending'`, payload, t.KeyID)
		return err
	})
	if err != nil {
		jsonErr(w, 409, err.Error())
		return
	}
	jsonOut(w, map[string]string{"payload": payload})
}

func (s *Server) handleEndorse(w http.ResponseWriter, r *http.Request, sess Session) {
	var in struct {
		EndorserSPKI string `json:"endorser_spki"`
		Signature    string `json:"signature"`
	}
	if err := decode(r, &in); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	target := r.PathValue("kid")
	var label string
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		ds, err := s.myDevices(r.Context(), tx, sess.UserID)
		if err != nil {
			return err
		}
		root, ok := primaryOf(ds, in.EndorserSPKI)
		if !ok {
			return errors.New("only your primary device can add another device")
		}
		var payload string
		if err := tx.QueryRow(r.Context(), `SELECT pending_payload, label FROM app.approver_devices
			WHERE key_id = $1 AND user_id = $2 AND status = 'pending' AND pending_payload IS NOT NULL`, target, sess.UserID).Scan(&payload, &label); err != nil {
			return errors.New("no endorsement is waiting for that device")
		}
		if err := posting.Verify(payload, in.Signature, root.spki); err != nil {
			return errors.New("signature check failed: " + err.Error())
		}
		var e posting.Endorsement
		if err := json.Unmarshal([]byte(payload), &e); err != nil || e.EndorserKeyID != root.KeyID || e.KeyID != target || e.OwnerID != sess.UserID {
			return errors.New("endorsement does not match")
		}
		if _, err := tx.Exec(r.Context(), `UPDATE app.approver_devices SET status = 'active', endorser_key_id = $2, endorsement = $3,
			endorsement_sig = $4, pending_payload = NULL, activated_at = now() WHERE key_id = $1`, target, root.KeyID, payload, in.Signature); err != nil {
			return err
		}
		return s.audit(r.Context(), tx, sess.Name, "approver_device_added", map[string]any{"key_id": target, "label": label, "endorsed_by": root.KeyID})
	})
	if err != nil {
		jsonErr(w, 409, err.Error())
		return
	}
	s.deviceAlert(sess, "wa.dev.added", label)
	jsonOut(w, map[string]string{"status": "active"})
}

// handleDeviceRevoke removes one of the caller's devices: it can't approve
// anything afterwards. Entries it already approved still post (the draft
// guard forbids rewinding an approval the Tally PC may be posting).
func (s *Server) handleDeviceRevoke(w http.ResponseWriter, r *http.Request, sess Session) {
	kid := r.PathValue("kid")
	var label string
	var primary bool
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), `UPDATE app.approver_devices SET status = 'revoked', revoked_at = now(), pending_payload = NULL
			WHERE key_id = $1 AND user_id = $2 AND status <> 'revoked' RETURNING label, is_primary`, kid, sess.UserID).Scan(&label, &primary); err != nil {
			return errNotFound
		}
		return s.audit(r.Context(), tx, sess.Name, "approver_device_revoked", map[string]any{"key_id": kid, "label": label, "primary": primary})
	})
	if errors.Is(err, errNotFound) {
		jsonErr(w, 404, "device not found")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.deviceAlert(sess, "wa.dev.revoked", label)
	out := map[string]any{"status": "revoked"}
	if primary {
		out["note"] = "This was your primary key. Ask your administrator to remove it from the Tally PC's pinned approvers and pin your new primary key."
	}
	jsonOut(w, out)
}

// deviceAlert tells the owner on WhatsApp whenever their approval devices change.
func (s *Server) deviceAlert(sess Session, key, label string) {
	if s.wa == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var phone, lang string
		if err := s.scoped(ctx, sess.TenantID, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT wa_phone, COALESCE(wa_lang,'ta') FROM app.users WHERE id = $1 AND wa_phone IS NOT NULL`, sess.UserID).Scan(&phone, &lang)
		}); err != nil {
			return
		}
		if err := s.waNotify(ctx, phone, lang, waOut{Text: i18n.T(lang, key, label)}); err != nil {
			s.log.Warn("device alert", "err", err)
		}
	}()
}

// deviceForApproval finds the caller's active device for spki and what the
// Tally PC needs to trust it (nothing for a primary; the endorsement otherwise).
func (s *Server) deviceForApproval(ctx context.Context, tx pgx.Tx, userID, spki string) (device, error) {
	kid, err := posting.KeyID(spki)
	if err != nil {
		return device{}, errors.New("this device has no valid approval key")
	}
	ds, err := s.myDevices(ctx, tx, userID)
	if err != nil {
		return device{}, err
	}
	for _, d := range ds {
		if d.KeyID != kid {
			continue
		}
		if d.Status == "pending" {
			return device{}, errors.New("this device is waiting to be added from your primary device (Settings → Approval devices)")
		}
		return d, nil
	}
	return device{}, errors.New("this device isn't registered for approvals yet")
}
