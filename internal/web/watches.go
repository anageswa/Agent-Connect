package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"agentlayer/internal/assistant"
	"agentlayer/internal/books"
	"agentlayer/internal/i18n"
)

// Alerts ("watches"). Created from a confirmed read-back (web or WhatsApp),
// checked after each Tally sync by RunScheduler, delivered as an in-app
// notification and on WhatsApp. Read-only: no approval signature involved.
// Every role may create alerts on what it can already read; today all roles
// read all ledgers, so no extra filter applies (revisit with per-role views).

const maxWatchesPerUser = 20

var errWatchCap = errors.New("watch cap")

type watchRow struct {
	ID        string          `json:"id"`
	Rule      books.WatchRule `json:"rule"`
	Readback  string          `json:"readback"`
	FiredAt   *time.Time      `json:"last_fired_at"`
	Fired     int             `json:"fired_count"`
	CreatedAt time.Time       `json:"created_at"`
}

// resolveWatch checks a rule against the company's masters: every name must
// be a real ledger or stock item of the right kind.
func resolveWatch(ctx context.Context, tx pgx.Tx, co string, w *books.WatchRule, today time.Time) error {
	if err := w.Check(); err != nil {
		return err
	}
	ledgers, err := books.Ledgers(ctx, tx, co)
	if err != nil {
		return err
	}
	has := func(name string, groups ...string) bool {
		for _, l := range ledgers {
			if l.Name == name {
				for _, g := range groups {
					if l.Group == g {
						return true
					}
				}
			}
		}
		return false
	}
	switch {
	case w.Party != "" && !has(w.Party, "Sundry Debtors"):
		return errors.New("customer not found in Tally")
	case w.Ledger != "" && !has(w.Ledger, "Bank Accounts", "Cash-in-Hand"):
		return errors.New("bank or cash ledger not found in Tally")
	case w.Item != "":
		st, err := books.StockSummary(ctx, tx, co, today)
		if err != nil {
			return err
		}
		found := false
		for _, it := range st.Items {
			found = found || it.Item == w.Item
		}
		if !found {
			return errors.New("stock item not found in Tally")
		}
	}
	return nil
}

// createWatch saves a confirmed alert. A condition that is already true right
// now is reported back and the alert starts disarmed, so it fires the next
// time the condition becomes true rather than immediately.
func (s *Server) createWatch(ctx context.Context, sess Session, co string, w books.WatchRule, lang, channel string) (id string, alreadyNow *books.WatchResult, err error) {
	lang = i18n.Norm(lang)
	err = s.scoped(ctx, sess.TenantID, func(tx pgx.Tx) error {
		if _, err := companyName(ctx, tx, co); err != nil {
			return errNotFound
		}
		if err := resolveWatch(ctx, tx, co, &w, s.today()); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM app.watches WHERE user_id = $1 AND active`, sess.UserID).Scan(&n); err != nil {
			return err
		}
		if n >= maxWatchesPerUser {
			return errWatchCap
		}
		armed := true
		if !w.IsEvent() {
			res, err := books.EvalWatch(ctx, tx, co, w, s.now(), s.today())
			if err != nil {
				return err
			}
			if res.Hit {
				armed, alreadyNow = false, &res
			}
		}
		params, _ := json.Marshal(w)
		if err := tx.QueryRow(ctx, `INSERT INTO app.watches (tenant_id, company_guid, user_id, kind, params, repeat, armed, lang)
			VALUES (current_setting('app.tenant_id')::uuid, $1, $2, $3, $4, $5, $6, $7) RETURNING id`,
			co, sess.UserID, w.Kind, params, w.Repeat, armed, lang).Scan(&id); err != nil {
			return err
		}
		return s.audit(ctx, tx, sess.Name, "watch_created", map[string]any{"watch": id, "kind": w.Kind, "channel": channel})
	})
	return id, alreadyNow, err
}

func (s *Server) listWatches(ctx context.Context, sess Session, co, lang string) ([]watchRow, error) {
	var out []watchRow
	err := s.scoped(ctx, sess.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id::text, params, last_fired_at, fired_count, created_at FROM app.watches
			WHERE user_id = $1 AND company_guid = $2 AND active ORDER BY created_at`, sess.UserID, co)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (watchRow, error) {
			var x watchRow
			var raw []byte
			err := r.Scan(&x.ID, &raw, &x.FiredAt, &x.Fired, &x.CreatedAt)
			if err == nil {
				err = json.Unmarshal(raw, &x.Rule)
			}
			x.Readback = assistant.WatchReadback(lang, x.Rule)
			return x, err
		})
		return err
	})
	if out == nil {
		out = []watchRow{}
	}
	return out, err
}

func (s *Server) stopWatch(ctx context.Context, sess Session, id, channel string) error {
	return s.scoped(ctx, sess.TenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE app.watches SET active = false WHERE id::text = $1 AND user_id = $2 AND active`, id, sess.UserID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errNotFound
		}
		return s.audit(ctx, tx, sess.Name, "watch_stopped", map[string]any{"watch": id, "channel": channel})
	})
}

// ---------- HTTP ----------

func (s *Server) registerWatches(api func(string, string, func(http.ResponseWriter, *http.Request, Session))) {
	api("GET /api/watches", "", s.handleWatchList)
	api("POST /api/watches", "", s.handleWatchCreate)
	api("POST /api/watches/{id}/stop", "", s.handleWatchStop)
	api("GET /api/notifications", "", s.handleNotifications)
	api("POST /api/notifications/read", "", s.handleNotificationsRead)
}

func (s *Server) handleWatchList(w http.ResponseWriter, r *http.Request, sess Session) {
	out, err := s.listWatches(r.Context(), sess, company(r), uiLang(r))
	if err != nil {
		s.fail(w, err)
		return
	}
	jsonOut(w, out)
}

func (s *Server) handleWatchCreate(w http.ResponseWriter, r *http.Request, sess Session) {
	var in struct {
		Company string          `json:"company"`
		Rule    books.WatchRule `json:"rule"`
		Lang    string          `json:"lang"`
	}
	if err := decode(r, &in); err != nil {
		jsonErr(w, 400, "bad request")
		return
	}
	id, now, err := s.createWatch(r.Context(), sess, in.Company, in.Rule, in.Lang, "web")
	switch {
	case errors.Is(err, errNotFound):
		jsonErr(w, 404, "unknown company")
		return
	case errors.Is(err, errWatchCap):
		jsonErr(w, 409, fmt.Sprintf("you already have %d alerts; stop one first", maxWatchesPerUser))
		return
	case err != nil:
		jsonErr(w, 400, err.Error())
		return
	}
	out := map[string]any{"id": id}
	if now != nil {
		out["already_now"] = books.INR(now.Value)
	}
	jsonOut(w, out)
}

func (s *Server) handleWatchStop(w http.ResponseWriter, r *http.Request, sess Session) {
	if err := s.stopWatch(r.Context(), sess, r.PathValue("id"), "web"); err != nil {
		jsonErr(w, 404, "alert not found")
		return
	}
	jsonOut(w, map[string]string{"status": "stopped"})
}

// handleNotifications lists the user's notifications for a company:
// by default unread alerts (the dashboard card); with all=1 the latest 50 of
// every kind, read or not (the bell).
func (s *Server) handleNotifications(w http.ResponseWriter, r *http.Request, sess Session) {
	type note struct {
		ID        string    `json:"id"`
		Kind      string    `json:"kind"`
		Body      string    `json:"body"`
		URL       *string   `json:"url"`
		Read      bool      `json:"read"`
		CreatedAt time.Time `json:"created_at"`
	}
	q := `SELECT id::text, kind, body, url, read_at IS NOT NULL, created_at FROM app.notifications
		WHERE user_id = $1 AND company_guid = $2 AND read_at IS NULL AND kind = 'alert' ORDER BY created_at DESC LIMIT 20`
	if r.URL.Query().Get("all") == "1" {
		q = `SELECT id::text, kind, body, url, read_at IS NOT NULL, created_at FROM app.notifications
			WHERE user_id = $1 AND company_guid = $2 ORDER BY created_at DESC LIMIT 50`
	}
	var out []note
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), q, sess.UserID, company(r))
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (note, error) {
			var x note
			return x, r.Scan(&x.ID, &x.Kind, &x.Body, &x.URL, &x.Read, &x.CreatedAt)
		})
		return err
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	if out == nil {
		out = []note{}
	}
	jsonOut(w, out)
}

// handleNotificationsRead marks the given notifications (or, with all, every
// notification of the company) as read.
func (s *Server) handleNotificationsRead(w http.ResponseWriter, r *http.Request, sess Session) {
	var in struct {
		IDs     []string `json:"ids"`
		All     bool     `json:"all"`
		Company string   `json:"company"`
	}
	if err := decode(r, &in); err != nil || len(in.IDs) > 100 {
		jsonErr(w, 400, "bad request")
		return
	}
	_ = s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		if in.All {
			_, err := tx.Exec(r.Context(), `UPDATE app.notifications SET read_at = now() WHERE user_id = $1 AND read_at IS NULL AND company_guid = $2`, sess.UserID, in.Company)
			return err
		}
		_, err := tx.Exec(r.Context(), `UPDATE app.notifications SET read_at = now() WHERE user_id = $1 AND read_at IS NULL AND id::text = ANY($2)`, sess.UserID, in.IDs)
		return err
	})
	w.WriteHeader(204)
}

// ---------- checking after each sync ----------

// watchMessage is the notification text for a fired alert, in its language.
func watchMessage(lang, company string, w books.WatchRule, res books.WatchResult) string {
	T := func(k string, a ...any) string { return i18n.T(lang, k, a...) }
	var s string
	switch w.Kind {
	case books.WatchPayment:
		s = T("al.fired.payment", w.Party, books.INR(res.Value))
	case books.WatchStock:
		s = T("al.fired.stock", w.Item, strconv.FormatFloat(res.Value, 'f', -1, 64), strconv.FormatFloat(w.Qty, 'f', -1, 64))
	case books.WatchOverdue:
		who := T("al.allcustomers")
		if w.Party != "" {
			who = w.Party
		}
		s = T("al.fired.overdue", who, w.Days, books.INR(res.Value))
	case books.WatchBalance:
		acct := T("al.bankcash")
		if w.Ledger != "" {
			acct = w.Ledger
		}
		s = T("al.fired.balance", acct, books.INR(res.Value), books.INR(w.Amount))
	case books.WatchBillsDue:
		s = T("al.fired.bills", books.INR(res.Value), w.Days)
	}
	if len(res.Lines) > 0 {
		s += "\n• " + strings.Join(res.Lines, "\n• ")
	}
	return s + "\n— " + company + " · " + T("al.fresh")
}

type watchDelivery struct {
	userID, watchID, lang, body, company string
	rule                                 books.WatchRule
	res                                  books.WatchResult
}

// runWatches checks every company whose data changed since its watches were
// last checked (claimed atomically, so each sync is checked once).
func (s *Server) runWatches(ctx context.Context) {
	rows, err := s.pool.Query(ctx, `SELECT tenant_id::text, company_guid FROM app.claim_watch_checks()`)
	if err != nil {
		s.log.Error("watch claim", "err", err)
		return
	}
	type co struct{ tenant, guid string }
	cos, _ := pgx.CollectRows(rows, func(r pgx.CollectableRow) (co, error) { var c co; return c, r.Scan(&c.tenant, &c.guid) })
	for _, c := range cos {
		var out []watchDelivery
		err := s.scoped(ctx, c.tenant, func(tx pgx.Tx) error {
			cname, err := companyName(ctx, tx, c.guid)
			if err != nil {
				return err
			}
			type wrow struct {
				id, user, lang string
				rule           books.WatchRule
				armed          bool
				since          time.Time
			}
			rs, err := tx.Query(ctx, `SELECT id::text, user_id::text, lang, params, armed, COALESCE(last_fired_at, created_at)
				FROM app.watches WHERE company_guid = $1 AND active`, c.guid)
			if err != nil {
				return err
			}
			ws, err := pgx.CollectRows(rs, func(r pgx.CollectableRow) (wrow, error) {
				var x wrow
				var raw []byte
				err := r.Scan(&x.id, &x.user, &x.lang, &raw, &x.armed, &x.since)
				if err == nil {
					err = json.Unmarshal(raw, &x.rule)
				}
				return x, err
			})
			if err != nil {
				return err
			}
			for _, x := range ws {
				res, err := books.EvalWatch(ctx, tx, c.guid, x.rule, x.since, s.today())
				if err != nil {
					s.log.Warn("watch check", "watch", x.id, "err", err)
					continue
				}
				fire, armed, active := x.rule.Decide(res, x.armed)
				if fire {
					body := watchMessage(x.lang, cname, x.rule, res)
					if _, err := tx.Exec(ctx, `UPDATE app.watches SET armed = $2, active = $3, fired_count = fired_count + 1, last_fired_at = now() WHERE id = $1`, x.id, armed, active); err != nil {
						return err
					}
					if _, err := tx.Exec(ctx, `INSERT INTO app.notifications (tenant_id, user_id, company_guid, watch_id, body)
						VALUES (current_setting('app.tenant_id')::uuid, $1, $2, $3, $4)`, x.user, c.guid, x.id, body); err != nil {
						return err
					}
					out = append(out, watchDelivery{x.user, x.id, x.lang, body, cname, x.rule, res})
				} else if armed != x.armed || !active {
					if _, err := tx.Exec(ctx, `UPDATE app.watches SET armed = $2, active = $3 WHERE id = $1`, x.id, armed, active); err != nil {
						return err
					}
				}
			}
			return nil
		})
		if err != nil {
			s.log.Error("watch run", "company", c.guid, "err", err)
			// let the next sync (or restart) retry: forget that this sync was checked
			_ = s.scoped(ctx, c.tenant, func(tx pgx.Tx) error {
				_, e := tx.Exec(ctx, `DELETE FROM app.watch_runs WHERE company_guid = $1`, c.guid)
				return e
			})
			continue
		}
		s.deliverWatches(ctx, c.tenant, out)
	}
}

// deliverWatches pushes fired alerts to the user's devices and sends them on
// WhatsApp to users who linked a number (the in-app notification is already stored).
func (s *Server) deliverWatches(ctx context.Context, tenant string, ds []watchDelivery) {
	for _, d := range ds {
		s.pushUser(ctx, tenant, d.userID, func(lang string) pushMsg {
			return pushMsg{Title: i18n.T(lang, "pu.alert"), Body: watchMessage(lang, d.company, d.rule, d.res), URL: "/#/dashboard", Tag: "alert-" + d.watchID}
		})
		if s.wa == nil {
			continue
		}
		var phone string
		if err := s.scoped(ctx, tenant, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT wa_phone FROM app.users WHERE id = $1 AND wa_phone IS NOT NULL`, d.userID).Scan(&phone)
		}); err != nil {
			continue
		}
		if err := s.waNotify(ctx, phone, d.lang, waOut{Text: d.body}); err != nil {
			s.log.Warn("alert delivery", "err", err)
		}
	}
}
