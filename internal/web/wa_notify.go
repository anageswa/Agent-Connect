package web

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"agentlayer/internal/i18n"
	"agentlayer/internal/posting"
)

// waEvents announces draft status changes on WhatsApp:
//   - pending  -> every owner with a linked number except the drafter, with
//     the secure "Review & approve" link (approval itself happens in the app);
//   - posted / failed / rejected -> the person who drafted it.
//
// Events are claimed atomically in the database, so with several web
// replicas each event is sent once. Delivery is best-effort.
func (s *Server) waEvents(ctx context.Context) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		s.waDraftEvents(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

type waRecipient struct{ phone, lang string }

func (s *Server) waDraftEvents(ctx context.Context) {
	rows, err := s.pool.Query(ctx, `SELECT tenant_id::text, draft_id::text, status FROM app.claim_draft_events()`)
	if err != nil {
		s.log.Error("whatsapp draft events", "err", err)
		return
	}
	type ev struct{ tenant, id, status string }
	evs, _ := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ev, error) { var e ev; return e, r.Scan(&e.tenant, &e.id, &e.status) })
	for _, e := range evs {
		var v posting.Voucher
		var drafter, coName string
		var result *string
		var to []waRecipient
		err := s.scoped(ctx, e.tenant, func(tx pgx.Tx) error {
			var raw []byte
			var drafterID, co string
			if err := tx.QueryRow(ctx, `SELECT d.voucher, d.created_by::text, u.name, d.company_guid, d.tally_result
				FROM app.drafts d JOIN app.users u ON u.id = d.created_by WHERE d.id = $1`, e.id).Scan(&raw, &drafterID, &drafter, &co, &result); err != nil {
				return err
			}
			if err := json.Unmarshal(raw, &v); err != nil {
				return err
			}
			coName, _ = companyName(ctx, tx, co)
			q := `SELECT wa_phone, COALESCE(wa_lang,'ta') FROM app.users WHERE wa_phone IS NOT NULL AND id = $1`
			if e.status == "pending" {
				q = `SELECT wa_phone, COALESCE(wa_lang,'ta') FROM app.users WHERE wa_phone IS NOT NULL AND role = 'owner' AND id <> $1`
			}
			rs, err := tx.Query(ctx, q, drafterID)
			if err != nil {
				return err
			}
			to, err = pgx.CollectRows(rs, func(r pgx.CollectableRow) (waRecipient, error) {
				var x waRecipient
				return x, r.Scan(&x.phone, &x.lang)
			})
			return err
		})
		if err != nil {
			s.log.Error("whatsapp draft event", "draft", e.id, "err", err)
			continue
		}
		for _, r := range to {
			body := voucherText(v) + "\n— " + coName
			var m waOut
			switch e.status {
			case "pending":
				m = s.waApproveLink(r.lang, i18n.T(r.lang, "wa.n.pending", drafter)+"\n\n"+body)
			case "posted":
				m = waOut{Text: i18n.T(r.lang, "wa.n.posted") + "\n\n" + body}
			case "failed":
				detail := ""
				if result != nil {
					detail = "\n" + clip(*result, 300)
				}
				m = waOut{Text: i18n.T(r.lang, "wa.n.failed") + detail + "\n\n" + body}
			case "rejected":
				m = waOut{Text: i18n.T(r.lang, "wa.n.rejected") + "\n\n" + body}
			}
			if err := s.waNotify(ctx, r.phone, r.lang, m); err != nil {
				s.log.Warn("whatsapp notify", "draft", e.id, "err", err)
			}
		}
	}
}

// waSendPack delivers a scheduled pack to the person who scheduled it.
func (s *Server) waSendPack(ctx context.Context, tenant, userID, pack, name string, month time.Time, data []byte) {
	if s.wa == nil {
		return
	}
	var r waRecipient
	if err := s.scoped(ctx, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT wa_phone, COALESCE(wa_lang,'ta') FROM app.users WHERE id = $1 AND wa_phone IS NOT NULL`, userID).Scan(&r.phone, &r.lang)
	}); err != nil {
		return // not linked
	}
	m := waOut{Text: i18n.T(r.lang, "wa.p.ready", i18n.T(r.lang, "wa.p."+pack), month.Format("Jan 2006")), DocName: name, DocMime: xlsxMime, Doc: data}
	if err := s.waNotify(ctx, r.phone, r.lang, m); err != nil {
		s.log.Warn("whatsapp scheduled pack", "err", err)
	}
}

