package edge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"agentlayer/internal/posting"
	"agentlayer/internal/tally"
)

// Poster is the only code path that writes to Tally. It is off unless the
// connector is started with -enable-posting, and it trusts nothing from the
// cloud on its own: every instruction must carry a valid signature from an
// approver key pinned in a local file on this PC, be unexpired, target a
// company loaded in this Tally, be an allowed voucher type, and be under the
// local amount limit. Posting is idempotent via a narration marker.
type Poster struct {
	Tally         *tally.Client
	Up            *HTTPUploader
	ApproversPath string
	MaxAmount     float64
	Log           *slog.Logger
	Now           func() time.Time
}

type command struct {
	DraftID   string `json:"draft_id"`
	Payload   string `json:"payload"`
	Signature string `json:"signature"`
	KeyID     string `json:"key_id"`
}

func (p *Poster) Run(ctx context.Context) (posted, failed int, err error) {
	var cmds []command
	if err := p.Up.getJSON(ctx, "/v1/commands", &cmds); err != nil {
		return 0, 0, fmt.Errorf("fetch commands: %w", err)
	}
	if len(cmds) == 0 {
		return 0, 0, nil
	}
	approvers, err := posting.LoadApprovers(p.ApproversPath)
	if err != nil {
		p.Log.Warn("approved entries waiting, but no approver keys are pinned on this PC; not posting", "file", p.ApproversPath, "waiting", len(cmds))
		return 0, 0, nil
	}
	comps, err := p.Tally.Companies(ctx)
	if err != nil {
		return 0, 0, err
	}
	for _, c := range cmds {
		status, detail, retry := p.one(ctx, c, approvers, comps)
		if retry {
			p.Log.Warn("posting deferred", "draft", c.DraftID, "reason", detail)
			continue
		}
		if err := p.Up.postJSON(ctx, "/v1/commands/"+c.DraftID+"/result", map[string]string{"status": status, "detail": detail}); err != nil {
			p.Log.Error("report result", "draft", c.DraftID, "err", err)
		}
		if status == "posted" {
			posted++
			p.Log.Info("posted to Tally", "draft", c.DraftID, "detail", detail)
		} else {
			failed++
			p.Log.Warn("refused to post", "draft", c.DraftID, "reason", detail)
		}
	}
	return posted, failed, nil
}

func (p *Poster) one(ctx context.Context, c command, ap posting.Approvers, comps []tally.Company) (status, detail string, retry bool) {
	var pl posting.Payload
	if err := json.Unmarshal([]byte(c.Payload), &pl); err != nil {
		return "failed", "payload unreadable", false
	}
	// The key must be pinned here, or be a device endorsed by a pinned key.
	spki, ownerName, err := ap.Resolve(c.KeyID, pl, p.Now())
	if err != nil {
		return "failed", err.Error(), false
	}
	if err := posting.Verify(c.Payload, c.Signature, spki); err != nil {
		return "failed", "signature invalid: " + err.Error(), false
	}
	pl.ApproverName = ownerName // name from the pinned trust file, never from the cloud
	exp, err := time.Parse(time.RFC3339, pl.ExpiresAt)
	switch {
	case pl.Version != 1:
		return "failed", "unsupported payload version", false
	case pl.DraftID != c.DraftID || pl.KeyID != c.KeyID:
		return "failed", "payload does not match command", false
	case pl.TenantID != ap.TenantID:
		return "failed", "payload is for a different tenant", false
	case err != nil || p.Now().After(exp):
		return "failed", "approval expired; approve again", false
	}
	var name string
	for _, co := range comps {
		if co.GUID == pl.CompanyGUID {
			name = co.Name
		}
	}
	if name == "" {
		return "", "company " + pl.CompanyName + " is not loaded in Tally right now", true
	}
	if err := pl.Voucher.CheckShape(); err != nil {
		return "failed", err.Error(), false
	}
	if p.MaxAmount > 0 && pl.Voucher.Total() > p.MaxAmount {
		return "failed", fmt.Sprintf("amount %.2f exceeds this PC's posting limit %.2f", pl.Voucher.Total(), p.MaxAmount), false
	}
	marker := posting.Marker(pl.DraftID)
	// Idempotency: if a previous attempt posted but crashed before reporting, don't post twice.
	vchs, err := p.Tally.Export(ctx, name, tally.Kinds["voucher"], []string{"GUID", "NARRATION"}, "")
	if err != nil {
		return "", "read Tally: " + err.Error(), true
	}
	for _, v := range vchs {
		if n, _ := v.Fields["narration"].(string); strings.Contains(n, marker) {
			return "posted", "already in Tally (voucher " + v.GUID + ")", false
		}
	}
	res, err := p.Tally.Import(ctx, name, "Vouchers", voucherXML(pl.Voucher, marker, pl.ApproverName))
	var ie *tally.ImportError
	if errors.As(err, &ie) {
		return "failed", "Tally rejected it: " + strings.Join(ie.Result.LineErrors, "; "), false
	}
	if err != nil {
		return "", err.Error(), true
	}
	if res.Created != 1 {
		return "failed", fmt.Sprintf("Tally created %d vouchers (expected 1)", res.Created), false
	}
	return "posted", fmt.Sprintf("%s of %.2f created in Tally", pl.Voucher.Type, pl.Voucher.Total()), false
}

func voucherXML(v posting.Voucher, marker, approver string) string {
	d := strings.ReplaceAll(v.Date, "-", "")
	narr := strings.TrimSpace(v.Narration + " (approved by " + approver + ") " + marker)
	var b strings.Builder
	fmt.Fprintf(&b, `<VOUCHER VCHTYPE="%s" ACTION="Create" OBJVIEW="Accounting Voucher View">`, tally.Esc(v.Type))
	fmt.Fprintf(&b, `<DATE>%s</DATE><EFFECTIVEDATE>%s</EFFECTIVEDATE><VOUCHERTYPENAME>%s</VOUCHERTYPENAME>`, d, d, tally.Esc(v.Type))
	if v.Party != "" {
		fmt.Fprintf(&b, `<PARTYLEDGERNAME>%s</PARTYLEDGERNAME>`, tally.Esc(v.Party))
	}
	fmt.Fprintf(&b, `<NARRATION>%s</NARRATION><PERSISTEDVIEW>Accounting Voucher View</PERSISTEDVIEW>`, tally.Esc(narr))
	if v.Reference != "" {
		fmt.Fprintf(&b, `<REFERENCE>%s</REFERENCE>`, tally.Esc(v.Reference))
	}
	for _, e := range v.Entries {
		pos := "No"
		if e.Amount < 0 {
			pos = "Yes"
		}
		fmt.Fprintf(&b, `<ALLLEDGERENTRIES.LIST><LEDGERNAME>%s</LEDGERNAME><ISDEEMEDPOSITIVE>%s</ISDEEMEDPOSITIVE><AMOUNT>%.2f</AMOUNT></ALLLEDGERENTRIES.LIST>`,
			tally.Esc(e.Ledger), pos, e.Amount)
	}
	// Item lines: sales orders are outward (negative qty sign in our convention), purchases inward. Verify on real Tally.
	for _, i := range v.Inventory {
		sign := 1.0
		if v.Type == "Sales Order" {
			sign = -1
		}
		fmt.Fprintf(&b, `<ALLINVENTORYENTRIES.LIST><STOCKITEMNAME>%s</STOCKITEMNAME><ACTUALQTY>%.2f Nos</ACTUALQTY><BILLEDQTY>%.2f Nos</BILLEDQTY><RATE>%.2f/Nos</RATE><AMOUNT>%.2f</AMOUNT></ALLINVENTORYENTRIES.LIST>`,
			tally.Esc(i.Item), sign*i.Qty, i.Qty, i.Rate, -sign*i.Qty*i.Rate)
	}
	b.WriteString(`</VOUCHER>`)
	return b.String()
}

func (u *HTTPUploader) getJSON(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.BaseURL+path, nil)
	if err != nil {
		return err
	}
	resp, err := u.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != 200 {
		return &PermanentError{Status: resp.StatusCode, Body: string(bytes.TrimSpace(body))}
	}
	return json.Unmarshal(body, out)
}

func (u *HTTPUploader) postJSON(ctx context.Context, path string, in any) error {
	raw, _ := json.Marshal(in)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.BaseURL+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := u.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, bytes.TrimSpace(body))
	}
	return nil
}
