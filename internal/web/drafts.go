package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"agentlayer/internal/assistant"
	"agentlayer/internal/books"
	"agentlayer/internal/posting"
)

func (s *Server) draftRequest(r *http.Request, sess Session, co string) (assistant.Request, error) {
	req := assistant.Request{TenantID: sess.TenantID, UserID: sess.UserID, CompanyGUID: co, Today: s.today()}
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		var err error
		req.CompanyName, err = companyName(r.Context(), tx, co)
		return err
	})
	return req, err
}

// validationError carries the reasons a voucher can't become a draft.
type validationError string

func (e validationError) Error() string { return string(e) }

// createDraft validates a voucher against the company's ledgers and stores it
// as a pending draft. Shared by the web app and WhatsApp so both apply exactly
// the same checks, storage and audit trail.
func (s *Server) createDraft(ctx context.Context, sess Session, co, text, method string, v posting.Voucher, channel string, edited ...bool) (string, error) {
	if method != "ai" {
		method = "rules"
	}
	if len(text) > 500 {
		text = text[:500]
	}
	req := assistant.Request{TenantID: sess.TenantID, UserID: sess.UserID, CompanyGUID: co, Today: s.today()}
	var ledgers []books.Ledger
	if err := s.scoped(ctx, sess.TenantID, func(tx pgx.Tx) error {
		var err error
		if req.CompanyName, err = companyName(ctx, tx, co); err != nil {
			return errNotFound
		}
		ledgers, err = books.Ledgers(ctx, tx, co)
		return err
	}); err != nil {
		return "", err
	}
	assistant.SetParty(&v, ledgers)
	if _, errs := s.assistantFor(sess.TenantID).ValidateDraft(ctx, req, v, ledgers); len(errs) > 0 {
		return "", validationError(strings.Join(errs, "; "))
	}
	var id string
	err := s.scoped(ctx, sess.TenantID, func(tx pgx.Tx) error {
		raw, _ := json.Marshal(v)
		if err := tx.QueryRow(ctx, `INSERT INTO app.drafts (tenant_id, company_guid, created_by, source_text, voucher, method)
			VALUES (current_setting('app.tenant_id')::uuid, $1, $2, $3, $4, $5) RETURNING id`,
			co, sess.UserID, text, raw, method).Scan(&id); err != nil {
			return err
		}
		return s.audit(ctx, tx, sess.Name, "draft_created", map[string]any{"draft": id, "type": v.Type,
			"amount": v.Total(), "method": method, "channel": channel, "edited": len(edited) > 0 && edited[0]})
	})
	return id, err
}

func (s *Server) handleDraftPreview(w http.ResponseWriter, r *http.Request, sess Session) {
	var in struct{ Company, Text string }
	if err := decode(r, &in); err != nil || len(in.Text) > 500 || strings.TrimSpace(in.Text) == "" {
		jsonErr(w, 400, "describe the entry in up to 500 characters")
		return
	}
	req, err := s.draftRequest(r, sess, in.Company)
	if err != nil {
		jsonErr(w, 404, "unknown company")
		return
	}
	pv, err := s.assistantFor(sess.TenantID).PreviewDraft(r.Context(), req, in.Text)
	if err != nil {
		s.fail(w, err)
		return
	}
	var st settings
	_ = s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error { st = s.settings(r.Context(), tx); return nil })
	if !st.ShowCost {
		pv.Cost = nil
	}
	jsonOut(w, pv)
}

// handleDraftCheck validates a voucher edited in the preview (nothing saved).
func (s *Server) handleDraftCheck(w http.ResponseWriter, r *http.Request, sess Session) {
	var in struct {
		Company string          `json:"company"`
		Voucher posting.Voucher `json:"voucher"`
	}
	if err := decode(r, &in); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	req, err := s.draftRequest(r, sess, in.Company)
	if err != nil {
		jsonErr(w, 404, "unknown company")
		return
	}
	var ledgers []books.Ledger
	if err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		var err error
		ledgers, err = books.Ledgers(r.Context(), tx, in.Company)
		return err
	}); err != nil {
		s.fail(w, err)
		return
	}
	assistant.SetParty(&in.Voucher, ledgers)
	warn, errs := s.assistantFor(sess.TenantID).ValidateDraft(r.Context(), req, in.Voucher, ledgers)
	jsonOut(w, map[string]any{"voucher": in.Voucher, "warnings": warn, "errors": errs})
}

func (s *Server) handleDraftCreate(w http.ResponseWriter, r *http.Request, sess Session) {
	var in struct {
		Company string          `json:"company"`
		Text    string          `json:"text"`
		Method  string          `json:"method"`
		Voucher posting.Voucher `json:"voucher"`
		Edited  bool            `json:"edited"` // changed by hand in the preview
	}
	if err := decode(r, &in); err != nil || len(in.Text) > 500 {
		jsonErr(w, 400, "bad request")
		return
	}
	if in.Method != "ai" {
		in.Method = "rules"
	}
	id, err := s.createDraft(r.Context(), sess, in.Company, in.Text, in.Method, in.Voucher, "web", in.Edited)
	var ve validationError
	switch {
	case errors.Is(err, errNotFound):
		jsonErr(w, 404, "unknown company")
		return
	case errors.As(err, &ve):
		jsonErr(w, 422, string(ve))
		return
	case err != nil:
		s.fail(w, err)
		return
	}
	jsonOut(w, map[string]string{"id": id})
}

type draftRow struct {
	ID          string          `json:"id"`
	Status      string          `json:"status"`
	Voucher     posting.Voucher `json:"voucher"`
	Source      string          `json:"source_text"`
	Method      string          `json:"method"`
	CreatedBy   string          `json:"created_by"`
	CreatedByID string          `json:"created_by_id"`
	CreatedAt   time.Time       `json:"created_at"`
	ApprovedBy  *string         `json:"approved_by"`
	ApprovedAt  *time.Time      `json:"approved_at"`
	PostedAt    *time.Time      `json:"posted_at"`
	Result      *string         `json:"tally_result"`
}

func (s *Server) handleDraftList(w http.ResponseWriter, r *http.Request, sess Session) {
	var out []draftRow
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `SELECT d.id, d.status, d.voucher, d.source_text, d.method, cu.name, cu.id::text, d.created_at,
			au.name, d.approved_at, d.posted_at, d.tally_result
			FROM app.drafts d JOIN app.users cu ON cu.id = d.created_by LEFT JOIN app.users au ON au.id = d.approved_by
			WHERE d.company_guid = $1 ORDER BY d.created_at DESC LIMIT 50`, company(r))
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (draftRow, error) {
			var d draftRow
			var raw []byte
			err := r.Scan(&d.ID, &d.Status, &raw, &d.Source, &d.Method, &d.CreatedBy, &d.CreatedByID, &d.CreatedAt, &d.ApprovedBy, &d.ApprovedAt, &d.PostedAt, &d.Result)
			if err == nil {
				err = json.Unmarshal(raw, &d.Voucher)
			}
			return d, err
		})
		return err
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	if out == nil {
		out = []draftRow{}
	}
	jsonOut(w, out)
}

// handleDraftPayload builds and stores the exact bytes the owner will sign.
func (s *Server) handleDraftPayload(w http.ResponseWriter, r *http.Request, sess Session) {
	id := r.PathValue("id")
	var in struct {
		SPKI string `json:"spki"` // this device's public key
	}
	_ = decode(r, &in)
	var payload string
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		var p posting.Payload
		var raw []byte
		var createdBy, status string
		err := tx.QueryRow(r.Context(), `SELECT d.company_guid, c.name, d.voucher, d.created_by::text, d.status
			FROM app.drafts d JOIN app.companies c ON c.guid = d.company_guid
			WHERE d.id = $1`, id).Scan(&p.CompanyGUID, &p.CompanyName, &raw, &createdBy, &status)
		if err != nil {
			return errNotFound
		}
		switch {
		case status != "pending":
			return errors.New("this draft is already " + status)
		case createdBy == sess.UserID:
			return errors.New("maker-checker: you created this draft, so someone else must approve it")
		}
		dev, err := s.deviceForApproval(r.Context(), tx, sess.UserID, in.SPKI)
		if err != nil {
			return err
		}
		keyID := &dev.KeyID
		if !dev.IsPrimary { // the Tally PC trusts this device through its endorsement
			if dev.endorsement == nil || dev.endorseSig == nil {
				return errors.New("this device has no endorsement; add it again from your primary device")
			}
			p.DeviceSPKI = dev.spki
			p.Endorsement = &posting.SignedEndorsement{Payload: *dev.endorsement, Signature: *dev.endorseSig}
		}
		if err := json.Unmarshal(raw, &p.Voucher); err != nil {
			return err
		}
		now := s.now().UTC()
		p.Version, p.DraftID, p.TenantID, p.ApproverID, p.ApproverName, p.KeyID = 1, id, sess.TenantID, sess.UserID, sess.Name, *keyID
		p.IssuedAt, p.ExpiresAt = now.Format(time.RFC3339), now.Add(24*time.Hour).Format(time.RFC3339)
		b, _ := json.Marshal(p)
		payload = string(b)
		_, err = tx.Exec(r.Context(), `UPDATE app.drafts SET pending_payload = $1 WHERE id = $2 AND status = 'pending'`, payload, id)
		return err
	})
	if errors.Is(err, errNotFound) {
		jsonErr(w, 404, "draft not found")
		return
	}
	if err != nil {
		jsonErr(w, 409, err.Error())
		return
	}
	jsonOut(w, map[string]string{"payload": payload})
}

func (s *Server) handleDraftApprove(w http.ResponseWriter, r *http.Request, sess Session) {
	id := r.PathValue("id")
	var in struct {
		Signature string `json:"signature"`
	}
	if err := decode(r, &in); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		var payload string
		if err := tx.QueryRow(r.Context(), `SELECT pending_payload FROM app.drafts WHERE id = $1 AND status = 'pending' AND pending_payload IS NOT NULL`, id).Scan(&payload); err != nil {
			return errors.New("draft is not awaiting your signature")
		}
		var p posting.Payload
		if err := json.Unmarshal([]byte(payload), &p); err != nil || p.ApproverID != sess.UserID {
			return errors.New("payload does not belong to you")
		}
		kid, spki := p.KeyID, ""
		if err := tx.QueryRow(r.Context(), `SELECT spki FROM app.approver_devices WHERE key_id = $1 AND user_id = $2 AND status = 'active'`, kid, sess.UserID).Scan(&spki); err != nil {
			return errors.New("the device that requested this approval is no longer active")
		}
		if err := posting.Verify(payload, in.Signature, spki); err != nil {
			return errors.New("signature check failed: " + err.Error())
		}
		if _, err := tx.Exec(r.Context(), `UPDATE app.drafts SET status = 'approved', approved_by = $2, approved_at = now(),
			signature = $3, approver_key_id = $4 WHERE id = $1`, id, sess.UserID, in.Signature, kid); err != nil {
			return err
		}
		return s.audit(r.Context(), tx, sess.Name, "draft_approved", map[string]any{"draft": id, "key_id": kid, "amount": p.Voucher.Total()})
	})
	if err != nil {
		jsonErr(w, 409, err.Error())
		return
	}
	jsonOut(w, map[string]string{"status": "approved"})
}

func (s *Server) handleDraftReject(w http.ResponseWriter, r *http.Request, sess Session) {
	if err := s.rejectDraft(r.Context(), sess, r.PathValue("id"), "web"); err != nil {
		jsonErr(w, 409, err.Error())
		return
	}
	jsonOut(w, map[string]string{"status": "rejected"})
}

// rejectDraft marks a pending draft rejected. Only an owner who didn't draft
// it may reject (maker-checker); the caller checks the role.
func (s *Server) rejectDraft(ctx context.Context, sess Session, id, channel string) error {
	return s.scoped(ctx, sess.TenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE app.drafts SET status = 'rejected' WHERE id = $1 AND status = 'pending' AND created_by <> $2`, id, sess.UserID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errors.New("can't reject this draft")
		}
		return s.audit(ctx, tx, sess.Name, "draft_rejected", map[string]any{"draft": id, "channel": channel})
	})
}
