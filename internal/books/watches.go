package books

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// User-defined alerts ("watches"): read-only checks on synced Tally data.
// They are only as fresh as the last sync from the Tally PC.

// Watch kinds.
const (
	WatchPayment  = "payment_received" // event: a receipt from Party arrives (optionally >= Amount)
	WatchStock    = "stock_below"      // state: Item's closing quantity < Qty
	WatchOverdue  = "overdue_above"    // state: overdue (older than Days) for Party, or all customers, >= Amount
	WatchBalance  = "balance_below"    // state: Ledger's balance (or total bank & cash) < Amount
	WatchBillsDue = "bill_due_in"      // state: supplier bills fall due within Days
)

var WatchKinds = map[string]bool{WatchPayment: true, WatchStock: true, WatchOverdue: true, WatchBalance: true, WatchBillsDue: true}

// WatchRule is what a user asked to be alerted about.
type WatchRule struct {
	Kind   string  `json:"kind"`
	Party  string  `json:"party,omitempty"`
	Item   string  `json:"item,omitempty"`
	Ledger string  `json:"ledger,omitempty"`
	Amount float64 `json:"amount,omitempty"`
	Qty    float64 `json:"qty,omitempty"`
	Days   int     `json:"days,omitempty"`
	Repeat string  `json:"repeat"` // once | rearm
}

// IsEvent reports whether the watch fires on new events (receipts) rather
// than on a condition becoming true.
func (w WatchRule) IsEvent() bool { return w.Kind == WatchPayment }

// Check validates a rule's shape (names are resolved against masters separately).
func (w *WatchRule) Check() error {
	if !WatchKinds[w.Kind] {
		return errors.New("unknown alert type")
	}
	if w.Repeat != "rearm" {
		w.Repeat = "once"
	}
	switch w.Kind {
	case WatchPayment:
		if w.Party == "" {
			return errors.New("which customer's payment?")
		}
	case WatchStock:
		if w.Item == "" || w.Qty <= 0 {
			return errors.New("which item, and below what quantity?")
		}
	case WatchOverdue:
		if w.Days <= 0 {
			w.Days = 30
		}
	case WatchBalance:
		if w.Amount <= 0 {
			return errors.New("below what amount?")
		}
	case WatchBillsDue:
		if w.Days <= 0 || w.Days > 90 {
			w.Days = 7
		}
	}
	if w.Amount < 0 || w.Qty < 0 || w.Days > 365 {
		return errors.New("numbers out of range")
	}
	return nil
}

// WatchResult is the outcome of one check.
type WatchResult struct {
	Hit   bool
	Value float64  // the measured amount or quantity
	Lines []string // details for the notification (receipts, bills)
}

// EvalWatch runs one watch against the synced books. since is when the watch
// was created or last fired (used by event watches).
func EvalWatch(ctx context.Context, tx pgx.Tx, company string, w WatchRule, since, today time.Time) (WatchResult, error) {
	var r WatchResult
	switch w.Kind {
	case WatchPayment:
		// Receipts that reached us after `since` and are dated around or after it, so
		// an edit to an old receipt (which re-syncs it) never looks like a new payment.
		rows, err := tx.Query(ctx, `
			SELECT to_date(r.data->>'date','YYYYMMDD'), COALESCE(r.data->>'vouchernumber',''),
			       sum(COALESCE(NULLIF(regexp_replace(COALESCE(e->>'amount',''),'[^0-9.\-]','','g'),'')::numeric, 0))::float8
			FROM app.records r, jsonb_array_elements(COALESCE(r.data->'allledgerentries.list', r.data->'ledgerentries.list', '[]'::jsonb)) e
			WHERE r.company_guid = $1 AND r.kind = 'voucher' AND r.deleted_at IS NULL
			  AND COALESCE(r.data->>'vouchertypename','') ILIKE 'receipt%'
			  AND COALESCE(r.data->>'iscancelled','No') <> 'Yes' AND COALESCE(r.data->>'isoptional','No') <> 'Yes'
			  AND e->>'ledgername' = $2 AND r.synced_at > $3
			  AND to_date(r.data->>'date','YYYYMMDD') >= ($3::timestamptz AT TIME ZONE 'Asia/Kolkata')::date - 3
			GROUP BY 1, 2 HAVING sum(COALESCE(NULLIF(regexp_replace(COALESCE(e->>'amount',''),'[^0-9.\-]','','g'),'')::numeric, 0)) > 0
			ORDER BY 1`, company, w.Party, since)
		if err != nil {
			return r, err
		}
		defer rows.Close()
		for rows.Next() {
			var d time.Time
			var no string
			var amt float64
			if err := rows.Scan(&d, &no, &amt); err != nil {
				return r, err
			}
			r.Value += amt
			if len(r.Lines) < 3 {
				r.Lines = append(r.Lines, strings.TrimSpace(fmt.Sprintf("%s %s %s", d.Format("2 Jan"), INR(amt), no)))
			}
		}
		if err := rows.Err(); err != nil {
			return r, err
		}
		r.Value = round(r.Value)
		r.Hit = r.Value > 0 && r.Value >= w.Amount
	case WatchStock:
		st, err := StockSummary(ctx, tx, company, today)
		if err != nil {
			return r, err
		}
		found := false
		for _, it := range st.Items {
			if it.Item == w.Item {
				found, r.Value = true, it.ClosingQty
			}
		}
		if !found {
			return r, fmt.Errorf("stock item %q not found", w.Item)
		}
		r.Hit = r.Value < w.Qty
	case WatchOverdue:
		ag, err := AgeingReport(ctx, tx, company, today, false)
		if err != nil {
			return r, err
		}
		over := func(p PartyDue) float64 {
			switch {
			case w.Days <= 30:
				return p.D31 + p.D61 + p.D90
			case w.Days <= 60:
				return p.D61 + p.D90
			}
			return p.D90
		}
		for _, p := range ag.Parties {
			if w.Party == "" || p.Party == w.Party {
				if v := over(p); v > 0 {
					r.Value += v
					if len(r.Lines) < 5 {
						r.Lines = append(r.Lines, p.Party+" "+INR(v))
					}
				}
			}
		}
		r.Value = round(r.Value)
		r.Hit = r.Value > 0 && r.Value >= w.Amount
	case WatchBalance:
		pos, err := CashPosition(ctx, tx, company, today)
		if err != nil {
			return r, err
		}
		r.Value = pos.BankAndCash
		if w.Ledger != "" {
			found := false
			for _, a := range pos.Accounts {
				if a.Name == w.Ledger {
					found, r.Value = true, a.Balance
				}
			}
			if !found {
				return r, fmt.Errorf("bank or cash ledger %q not found", w.Ledger)
			}
		}
		r.Hit = r.Value < w.Amount
	case WatchBillsDue:
		bills, err := OpenBills(ctx, tx, company, today, true)
		if err != nil {
			return r, err
		}
		until := today.AddDate(0, 0, w.Days)
		for _, b := range bills {
			if !b.Due.Before(today) && !b.Due.After(until) {
				r.Value += b.Amount
				if len(r.Lines) < 5 {
					r.Lines = append(r.Lines, fmt.Sprintf("%s %s (%s)", b.Party, INR(b.Amount), b.Due.Format("2 Jan")))
				}
			}
		}
		r.Value = round(r.Value)
		r.Hit = r.Value > 0
	default:
		return r, errors.New("unknown alert type")
	}
	return r, nil
}

// Decide applies the anti-spam rules. Event watches fire on any new event;
// state watches fire only when the condition becomes true while armed, and a
// "rearm" watch is re-armed once the condition clears. A "once" watch is
// switched off after it fires.
func (w WatchRule) Decide(res WatchResult, armed bool) (fire, nowArmed, active bool) {
	if w.IsEvent() {
		return res.Hit, true, !(res.Hit && w.Repeat == "once")
	}
	switch {
	case res.Hit && armed:
		return true, false, w.Repeat == "rearm"
	case !res.Hit && !armed:
		return false, true, true
	}
	return false, armed, true
}

// MatchItem finds the stock item named in text: the longest item name that
// appears in it (case-insensitive), or the only item containing the text.
func MatchItem(items []StockRow, text string) (string, bool) {
	t := " " + normalize(text) + " "
	best := ""
	for _, it := range items {
		n := normalize(it.Item)
		if n != "" && strings.Contains(t, " "+n+" ") && len(n) > len(normalize(best)) {
			best = it.Item
		}
	}
	if best != "" {
		return best, true
	}
	// A short name ("Copper Wire" for "Copper Wire 2.5sqmm (90m)"), as the AI
	// often writes it: accept it only when exactly one item contains it.
	short := strings.TrimSpace(t)
	if len(short) < 3 {
		return "", false
	}
	var only string
	for _, it := range items {
		if strings.Contains(" "+normalize(it.Item)+" ", " "+short+" ") {
			if only != "" {
				return "", false // ambiguous: "PVC Pipe" could be either size
			}
			only = it.Item
		}
	}
	return only, only != ""
}
