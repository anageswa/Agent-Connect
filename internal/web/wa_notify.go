package web

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"agentlayer/internal/i18n"
	"agentlayer/internal/posting"
)

// draftEventsLoop announces draft status changes:
//   - pending  -> every owner except the drafter, with the secure "Review &
//     approve" link (approval itself happens in the app);
//   - posted / failed / rejected -> the person who drafted it.
//
// Each announcement is stored in-app (the bell), pushed to the person's
// devices, and sent on WhatsApp if they linked a number. Events are claimed
// atomically in the database, so with several web replicas each event is
// sent once. Delivery is best-effort.
func (s *Server) draftEventsLoop(ctx context.Context) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		s.draftEvents(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

type waRecipient struct{ phone, lang string }

type eventRecipient struct {
	id      string
	phone   *string
	waLang  string // WhatsApp language
	appLang string // language of the in-app note: the latest device's, else WhatsApp's
}

func (s *Server) draftEvents(ctx context.Context) {
	rows, err := s.pool.Query(ctx, `SELECT tenant_id::text, draft_id::text, status FROM app.claim_draft_events()`)
	if err != nil {
		s.log.Error("draft events", "err", err)
		return
	}
	type ev struct{ tenant, id, status string }
	evs, _ := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ev, error) { var e ev; return e, r.Scan(&e.tenant, &e.id, &e.status) })
	for _, e := range evs {
		var v posting.Voucher
		var drafter, coName, co string
		var result *string
		var to []eventRecipient
		// message builds the announcement in a language.
		message := func(lang string) string {
			body := voucherText(v) + "\n— " + coName
			switch e.status {
			case "pending":
				return i18n.T(lang, "wa.n.pending", drafter) + "\n\n" + body
			case "posted":
				return i18n.T(lang, "wa.n.posted") + "\n\n" + body
			case "failed":
				detail := ""
				if result != nil {
					detail = "\n" + clip(*result, 300)
				}
				return i18n.T(lang, "wa.n.failed") + detail + "\n\n" + body
			}
			return i18n.T(lang, "wa.n.rejected") + "\n\n" + body
		}
		err := s.scoped(ctx, e.tenant, func(tx pgx.Tx) error {
			var raw []byte
			var drafterID string
			if err := tx.QueryRow(ctx, `SELECT d.voucher, d.created_by::text, u.name, d.company_guid, d.tally_result
				FROM app.drafts d JOIN app.users u ON u.id = d.created_by WHERE d.id = $1`, e.id).Scan(&raw, &drafterID, &drafter, &co, &result); err != nil {
				return err
			}
			if err := json.Unmarshal(raw, &v); err != nil {
				return err
			}
			coName, _ = companyName(ctx, tx, co)
			who := `u.id = $1`
			if e.status == "pending" {
				who = `u.role = 'owner' AND u.id <> $1`
			}
			rs, err := tx.Query(ctx, `SELECT u.id::text, u.wa_phone, COALESCE(u.wa_lang,'ta'),
				COALESCE((SELECT p.lang FROM app.push_subs p WHERE p.user_id = u.id ORDER BY p.created_at DESC LIMIT 1), u.wa_lang, 'ta')
				FROM app.users u WHERE `+who, drafterID)
			if err != nil {
				return err
			}
			to, err = pgx.CollectRows(rs, func(r pgx.CollectableRow) (eventRecipient, error) {
				var x eventRecipient
				return x, r.Scan(&x.id, &x.phone, &x.waLang, &x.appLang)
			})
			if err != nil {
				return err
			}
			for _, r := range to {
				if _, err := tx.Exec(ctx, `INSERT INTO app.notifications (tenant_id, user_id, company_guid, kind, url, body)
					VALUES (current_setting('app.tenant_id')::uuid, $1, $2, 'entry', '/#/entries', $3)`, r.id, co, clip(plainText(message(r.appLang)), 2000)); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			s.log.Error("draft event", "draft", e.id, "err", err)
			continue
		}
		for _, r := range to {
			s.pushUser(ctx, e.tenant, r.id, func(lang string) pushMsg {
				return pushMsg{Title: coName, Body: message(lang), URL: "/#/entries", Tag: "draft-" + e.id}
			})
			if s.wa == nil || r.phone == nil {
				continue
			}
			m := waOut{Text: message(r.waLang)}
			if e.status == "pending" {
				m = s.waApproveLink(r.waLang, message(r.waLang))
			}
			if err := s.waNotify(ctx, *r.phone, r.waLang, m); err != nil {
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
