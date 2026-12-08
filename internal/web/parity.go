package web

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"agentlayer/internal/assistant"
	"agentlayer/internal/books"
	"agentlayer/internal/i18n"
	"agentlayer/internal/packs"
	"agentlayer/internal/posting"
)

func (s *Server) registerParity(mux *http.ServeMux, api func(string, string, func(http.ResponseWriter, *http.Request, Session))) {
	api("POST /api/bills/extract", "owner,accountant", s.handleBills)
	api("POST /api/bankrec/match", "owner,accountant", s.handleBankRec)
	api("GET /api/quotes", "owner,accountant", s.handleQuoteList)
	api("POST /api/quotes", "owner,accountant", s.handleQuoteCreate)
	api("POST /api/quotes/{id}/order", "owner,accountant", s.handleQuoteOrder)
	api("GET /api/items", "", s.handleItems)
	api("GET /api/packs/{pack}", "owner,accountant", s.handlePackDownload)
	api("GET /api/close", "owner,accountant", s.handleClose)
	api("GET /api/schedules", "owner,accountant", s.handleScheduleList)
	api("POST /api/schedules", "owner", s.handleScheduleCreate)
	api("POST /api/schedules/{id}/delete", "owner", s.handleScheduleDelete)
	api("GET /api/packfiles/{id}", "owner,accountant", s.handlePackFile)
	api("POST /api/share", "owner,accountant", s.handleShareCreate)
	mux.HandleFunc("GET /s/{token}", s.handleSharePage)
}

// ---------------- bills (Claude vision) ----------------

var allowedMIME = map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true, "image/gif": true, "application/pdf": true}

func (s *Server) handleBills(w http.ResponseWriter, r *http.Request, sess Session) {
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		jsonErr(w, 400, "upload up to 5 files, 10 MB each")
		return
	}
	defer r.MultipartForm.RemoveAll() // nothing is kept on disk
	co := r.FormValue("company")
	files := r.MultipartForm.File["files"]
	if len(files) == 0 || len(files) > 5 {
		jsonErr(w, 400, "choose 1 to 5 bills")
		return
	}
	req, err := s.draftRequest(r, sess, co)
	if err != nil {
		jsonErr(w, 404, "unknown company")
		return
	}
	var st settings
	_ = s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error { st = s.settings(r.Context(), tx); return nil })
	a := s.assistantFor(sess.TenantID)
	out := []assistant.BillPreview{}
	for _, fh := range files {
		if fh.Size > 10<<20 {
			out = append(out, assistant.BillPreview{File: fh.Filename, Errors: []string{"File is larger than 10 MB."}, Warnings: []string{}})
			continue
		}
		f, err := fh.Open()
		if err != nil {
			continue
		}
		data, _ := io.ReadAll(io.LimitReader(f, 10<<20))
		f.Close()
		mime := http.DetectContentType(data) // trust the bytes, not the browser's label
		if !allowedMIME[mime] {
			out = append(out, assistant.BillPreview{File: fh.Filename, Errors: []string{"Only JPG, PNG, WebP or PDF bills are accepted."}, Warnings: []string{}})
			continue
		}
		ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		pv, err := a.ExtractBill(ctx, req, fh.Filename, mime, data)
		cancel()
		if err != nil {
			s.log.Error("bill extract", "err", err)
			pv = assistant.BillPreview{File: fh.Filename, Errors: []string{"Couldn't read this bill right now."}, Warnings: []string{}}
		}
		if !st.ShowCost {
			pv.Cost = nil
		}
		s.pendingDuplicate(r.Context(), sess, co, &pv, out)
		out = append(out, pv)
	}
	_ = s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		return s.audit(r.Context(), tx, sess.Name, "bills_read", map[string]any{"files": len(files)})
	})
	jsonOut(w, out)
}

// ---------------- bank reconciliation ----------------

func (s *Server) handleBankRec(w http.ResponseWriter, r *http.Request, sess Session) {
	var in struct {
		Company string                `json:"company"`
		Bank    string                `json:"bank"`
		Lines   []books.StatementLine `json:"lines"`
	}
	if err := decode(r, &in); err != nil || len(in.Lines) == 0 || len(in.Lines) > 3000 {
		jsonErr(w, 400, "send 1 to 3000 statement lines")
		return
	}
	for i := range in.Lines {
		if len(in.Lines[i].Desc) > 300 {
			in.Lines[i].Desc = in.Lines[i].Desc[:300]
		}
		if math.IsNaN(in.Lines[i].Amount) || math.IsInf(in.Lines[i].Amount, 0) {
			jsonErr(w, 400, "bad amount")
			return
		}
	}
	rec, err := s.reconcile(r.Context(), sess, in.Company, in.Bank, in.Lines, "web")
	if err != nil {
		jsonErr(w, 400, err.Error())
		return
	}
	jsonOut(w, rec)
}

// ---------------- quotations -> sales orders ----------------

type quoteDoc struct {
	Party    string  `json:"party"`
	Validity int     `json:"validity_days"`
	Notes    string  `json:"notes"`
	GSTPct   float64 `json:"gst_pct"`
	Lines    []struct {
		Item     string  `json:"item"`
		Qty      float64 `json:"qty"`
		Rate     float64 `json:"rate"`
		Discount float64 `json:"discount_pct"`
	} `json:"lines"`
	Taxable float64 `json:"taxable"`
	Tax     float64 `json:"tax"`
	Total   float64 `json:"total"`
	Date    string  `json:"date"`
}

func (s *Server) handleItems(w http.ResponseWriter, r *http.Request, sess Session) {
	var st books.Stock
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		var err error
		st, err = books.StockSummary(r.Context(), tx, company(r), s.today())
		return err
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	// last selling rate per item, from synced sales vouchers
	rates := map[string]float64{}
	_ = s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `SELECT DISTINCT ON (e->>'stockitemname') e->>'stockitemname',
			NULLIF(regexp_replace(COALESCE(e->>'rate',''),'[^0-9.]','','g'),'')::float8
			FROM app.records r, jsonb_array_elements(COALESCE(r.data->'allinventoryentries.list','[]'::jsonb)) e
			WHERE r.company_guid = $1 AND r.kind='voucher' AND r.deleted_at IS NULL AND r.data->>'vouchertypename' ILIKE 'sales%'
			ORDER BY e->>'stockitemname', r.data->>'date' DESC`, company(r))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var n string
			var v *float64
			if rows.Scan(&n, &v) == nil && v != nil {
				rates[n] = *v
			}
		}
		return nil
	})
	type item struct {
		Name  string  `json:"name"`
		Stock float64 `json:"stock"`
		Rate  float64 `json:"rate"`
	}
	out := []item{}
	for _, i := range st.Items {
		out = append(out, item{i.Item, i.ClosingQty, rates[i.Item]})
	}
	jsonOut(w, out)
}

func (s *Server) handleQuoteCreate(w http.ResponseWriter, r *http.Request, sess Session) {
	var in struct {
		Company string   `json:"company"`
		Doc     quoteDoc `json:"doc"`
	}
	if err := decode(r, &in); err != nil || in.Doc.Party == "" || len(in.Doc.Lines) == 0 || len(in.Doc.Lines) > 50 || len(in.Doc.Notes) > 1000 {
		jsonErr(w, 400, "a quotation needs a customer and 1-50 lines")
		return
	}
	id, number, err := s.createQuote(r.Context(), sess, in.Company, &in.Doc, "web")
	if err != nil {
		jsonErr(w, 400, err.Error())
		return
	}
	jsonOut(w, map[string]string{"id": id, "number": number})
}

func (s *Server) handleQuoteList(w http.ResponseWriter, r *http.Request, sess Session) {
	type q struct {
		ID      string          `json:"id"`
		Number  string          `json:"number"`
		Party   string          `json:"party"`
		Status  string          `json:"status"`
		Doc     json.RawMessage `json:"doc"`
		Created time.Time       `json:"created_at"`
		DraftID *string         `json:"draft_id"`
	}
	var out []q
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `SELECT id, number, party, status, doc, created_at, draft_id::text FROM app.quotes WHERE company_guid = $1 ORDER BY created_at DESC LIMIT 50`, company(r))
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (q, error) {
			var x q
			return x, r.Scan(&x.ID, &x.Number, &x.Party, &x.Status, &x.Doc, &x.Created, &x.DraftID)
		})
		return err
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	if out == nil {
		out = []q{}
	}
	jsonOut(w, out)
}

// handleQuoteOrder turns a quotation into a Sales Order draft that goes
// through the same owner approval + signature as every other posting.
func (s *Server) handleQuoteOrder(w http.ResponseWriter, r *http.Request, sess Session) {
	draftID, err := s.quoteToOrder(r.Context(), sess, r.PathValue("id"), "web")
	if errors.Is(err, errNotFound) {
		jsonErr(w, 404, "quotation not found")
		return
	}
	if err != nil {
		jsonErr(w, 409, err.Error())
		return
	}
	jsonOut(w, map[string]string{"draft_id": draftID})
}

// quoteToOrder turns an open quotation into a pending Sales Order draft.
func (s *Server) quoteToOrder(ctx context.Context, sess Session, quoteID, channel string) (string, error) {
	var draftID string
	err := s.scoped(ctx, sess.TenantID, func(tx pgx.Tx) error {
		var co, number, status string
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT company_guid, number, status, doc FROM app.quotes WHERE id = $1`, quoteID).Scan(&co, &number, &status, &raw); err != nil {
			return errNotFound
		}
		if status != "open" {
			return errors.New("quotation is already " + status)
		}
		var d quoteDoc
		if err := json.Unmarshal(raw, &d); err != nil {
			return err
		}
		ledgers, err := books.Ledgers(ctx, tx, co)
		if err != nil {
			return err
		}
		sales := ""
		for _, l := range ledgers {
			if l.Group == "Sales Accounts" && sales == "" {
				sales = l.Name
			}
		}
		v := posting.Voucher{Type: "Sales Order", Date: s.today().Format("2006-01-02"), Party: d.Party, Reference: number,
			Narration: "Sales order against quotation " + number,
			Entries:   []posting.Entry{{Ledger: d.Party, Amount: -d.Taxable}, {Ledger: sales, Amount: d.Taxable}}}
		for _, l := range d.Lines {
			v.Inventory = append(v.Inventory, posting.InvLine{Item: l.Item, Qty: l.Qty, Rate: math.Round(l.Rate*(1-l.Discount/100)*100) / 100})
		}
		if err := v.CheckShape(); err != nil {
			return err
		}
		vraw, _ := json.Marshal(v)
		if err := tx.QueryRow(ctx, `INSERT INTO app.drafts (tenant_id, company_guid, created_by, source_text, voucher, method)
			VALUES (current_setting('app.tenant_id')::uuid, $1, $2, $3, $4, 'rules') RETURNING id`, co, sess.UserID, "Quotation "+number+" → sales order", vraw).Scan(&draftID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE app.quotes SET status = 'ordered', draft_id = $2 WHERE id = $1`, quoteID, draftID); err != nil {
			return err
		}
		return s.audit(ctx, tx, sess.Name, "draft_created", map[string]any{"draft": draftID, "type": "Sales Order", "quote": number, "amount": d.Taxable, "channel": channel})
	})
	return draftID, err
}

// ---------------- packs ----------------

func (s *Server) handlePackDownload(w http.ResponseWriter, r *http.Request, sess Session) {
	pack := strings.TrimSuffix(r.PathValue("pack"), ".xlsx")
	if packs.Names[pack] == "" {
		jsonErr(w, 404, "unknown pack")
		return
	}
	month, err := time.Parse("2006-01", r.URL.Query().Get("month"))
	if err != nil {
		month = s.today()
	}
	var data []byte
	var name string
	err = s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		cname, err := companyName(r.Context(), tx, company(r))
		if err != nil {
			return errNotFound
		}
		if data, name, err = packs.Build(r.Context(), tx, company(r), cname, pack, month, s.today(), uiLang(r)); err != nil {
			return err
		}
		return s.audit(r.Context(), tx, sess.Name, "pack_generated", map[string]any{"pack": pack, "month": month.Format("2006-01")})
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	sendXLSX(w, name, data)
}

func sendXLSX(w http.ResponseWriter, name string, data []byte) {
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = w.Write(data)
}

func (s *Server) handleClose(w http.ResponseWriter, r *http.Request, sess Session) {
	month, err := time.Parse("2006-01", r.URL.Query().Get("month"))
	if err != nil {
		month = s.today()
	}
	end := time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, -1)
	if end.After(s.today()) {
		end = s.today()
	}
	var items []books.CloseItem
	err = s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		var err error
		items, err = books.MonthEndClose(r.Context(), tx, company(r), end, uiLang(r))
		return err
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	jsonOut(w, items)
}

func (s *Server) handleScheduleCreate(w http.ResponseWriter, r *http.Request, sess Session) {
	var in struct {
		Company, Pack, Frequency string
		Day                      int
	}
	if err := decode(r, &in); err != nil || packs.Names[in.Pack] == "" || (in.Frequency != "monthly" && in.Frequency != "weekly") ||
		in.Day < 1 || in.Day > 28 || (in.Frequency == "weekly" && in.Day > 7) {
		jsonErr(w, 400, "choose a pack, monthly (day 1-28) or weekly (day 1-7)")
		return
	}
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		if _, err := companyName(r.Context(), tx, in.Company); err != nil {
			return err
		}
		_, err := tx.Exec(r.Context(), `INSERT INTO app.pack_schedules (tenant_id, company_guid, pack, frequency, day, created_by, lang)
			VALUES (current_setting('app.tenant_id')::uuid, $1, $2, $3, $4, $5, $6)`, in.Company, in.Pack, in.Frequency, in.Day, sess.UserID, uiLang(r))
		return err
	})
	if err != nil {
		jsonErr(w, 400, err.Error())
		return
	}
	jsonOut(w, map[string]string{"status": "scheduled"})
}

func (s *Server) handleScheduleDelete(w http.ResponseWriter, r *http.Request, sess Session) {
	_ = s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(r.Context(), `DELETE FROM app.pack_schedules WHERE id = $1`, r.PathValue("id"))
		return err
	})
	w.WriteHeader(204)
}

func (s *Server) handleScheduleList(w http.ResponseWriter, r *http.Request, sess Session) {
	out := map[string]any{}
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `SELECT id, pack, frequency, day, last_run_at FROM app.pack_schedules WHERE company_guid = $1 ORDER BY created_at`, company(r))
		if err != nil {
			return err
		}
		type sch struct {
			ID, Pack, Frequency string
			Day                 int
			LastRun             *time.Time
		}
		scheds, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (sch, error) {
			var x sch
			return x, r.Scan(&x.ID, &x.Pack, &x.Frequency, &x.Day, &x.LastRun)
		})
		if err != nil {
			return err
		}
		rows, err = tx.Query(r.Context(), `SELECT id, pack, filename, created_at, octet_length(content) FROM app.pack_files WHERE company_guid = $1 ORDER BY created_at DESC LIMIT 30`, company(r))
		if err != nil {
			return err
		}
		type file struct {
			ID, Pack, Filename string
			Created            time.Time
			Size               int
		}
		files, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (file, error) {
			var x file
			return x, r.Scan(&x.ID, &x.Pack, &x.Filename, &x.Created, &x.Size)
		})
		if scheds == nil {
			scheds = []sch{}
		}
		if files == nil {
			files = []file{}
		}
		out["schedules"], out["files"] = scheds, files
		return err
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	jsonOut(w, out)
}

func (s *Server) handlePackFile(w http.ResponseWriter, r *http.Request, sess Session) {
	var name string
	var data []byte
	err := s.scoped(r.Context(), sess.TenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(), `SELECT filename, content FROM app.pack_files WHERE id = $1`, r.PathValue("id")).Scan(&name, &data)
	})
	if err != nil {
		jsonErr(w, 404, "file not found")
		return
	}
	sendXLSX(w, name, data)
}

// RunScheduler generates due packs every minute. Claiming is atomic in the
// database, so it is safe to run in every web replica.
func (s *Server) RunScheduler(ctx context.Context) {
	go s.draftEventsLoop(ctx)
	t := time.NewTicker(20 * time.Second) // packs are claimed once per period; alerts once per sync
	defer t.Stop()
	for {
		s.runDuePacks(ctx)
		s.runWatches(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Server) runDuePacks(ctx context.Context) {
	rows, err := s.pool.Query(ctx, `SELECT id::text, tenant_id::text FROM app.claim_due_packs()`)
	if err != nil {
		s.log.Error("scheduler claim", "err", err)
		return
	}
	type due struct{ id, tenant string }
	dues, _ := pgx.CollectRows(rows, func(r pgx.CollectableRow) (due, error) { var d due; return d, r.Scan(&d.id, &d.tenant) })
	for _, d := range dues {
		var deliver struct {
			user, pack, name string
			month            time.Time
			data             []byte
		}
		err := s.scoped(ctx, d.tenant, func(tx pgx.Tx) error {
			var co, pack string
			if err := tx.QueryRow(ctx, `SELECT company_guid, pack FROM app.pack_schedules WHERE id = $1`, d.id).Scan(&co, &pack); err != nil {
				return err
			}
			cname, err := companyName(ctx, tx, co)
			if err != nil {
				return err
			}
			month := s.today()
			if pack != "dunning" { // MIS and close describe the month just ended
				month = month.AddDate(0, -1, 0)
			}
			var lang string
			_ = tx.QueryRow(ctx, `SELECT lang, created_by::text FROM app.pack_schedules WHERE id = $1`, d.id).Scan(&lang, &deliver.user)
			data, name, err := packs.Build(ctx, tx, co, cname, pack, month, s.today(), i18n.Norm(lang))
			if err != nil {
				return err
			}
			deliver.pack, deliver.name, deliver.month, deliver.data = pack, name, month, data
			_, err = tx.Exec(ctx, `INSERT INTO app.pack_files (tenant_id, company_guid, pack, schedule_id, filename, content)
				VALUES (current_setting('app.tenant_id')::uuid, $1, $2, $3, $4, $5)`, co, pack, d.id, name, data)
			return err
		})
		if err == nil && deliver.data != nil {
			s.waSendPack(ctx, d.tenant, deliver.user, deliver.pack, deliver.name, deliver.month, deliver.data) // after commit, outside the transaction
		}
		if err != nil {
			s.log.Error("scheduled pack", "schedule", d.id, "err", err)
		} else {
			s.log.Info("scheduled pack generated", "schedule", d.id)
		}
	}
}

// ---------------- party share links ----------------

func (s *Server) shareMAC(id string, exp int64) string {
	m := hmac.New(sha256.New, append([]byte("share-link-v1|"), s.secret...))
	fmt.Fprintf(m, "%s|%d", id, exp)
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil)[:18])
}

func (s *Server) handleShareCreate(w http.ResponseWriter, r *http.Request, sess Session) {
	var in struct {
		Company string `json:"company"`
		Party   string `json:"party"`
		Days    int    `json:"days"`
	}
	if err := decode(r, &in); err != nil || in.Party == "" {
		jsonErr(w, 400, "choose a customer")
		return
	}
	if in.Days <= 0 || in.Days > 30 {
		in.Days = 7
	}
	scheme := "http"
	if r.TLS != nil || s.secureCookies {
		scheme = "https"
	}
	u, exp, err := s.shareLink(r.Context(), sess, in.Company, in.Party, in.Days, scheme+"://"+r.Host, uiLang(r), "web")
	if err != nil {
		s.fail(w, err)
		return
	}
	jsonOut(w, map[string]string{"url": u, "expires": exp})
}

// shareLink creates a signed, expiring, read-only statement link for one customer.
func (s *Server) shareLink(ctx context.Context, sess Session, co, party string, days int, base, lang, channel string) (string, string, error) {
	if days <= 0 || days > 30 {
		days = 7
	}
	exp := s.now().Add(time.Duration(days) * 24 * time.Hour)
	var id string
	err := s.scoped(ctx, sess.TenantID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO app.share_links (tenant_id, company_guid, party, created_by, expires_at)
			VALUES (current_setting('app.tenant_id')::uuid, $1, $2, $3, $4) RETURNING id`, co, party, sess.UserID, exp).Scan(&id); err != nil {
			return err
		}
		return s.audit(ctx, tx, sess.Name, "share_link_created", map[string]any{"party": party, "days": days, "channel": channel})
	})
	if err != nil {
		return "", "", err
	}
	token := id + "." + fmt.Sprint(exp.Unix()) + "." + s.shareMAC(id, exp.Unix())
	return base + "/s/" + token + "?lang=" + lang, exp.Format("2 Jan 2006"), nil
}

var sharePage = template.Must(template.New("s").Parse(`<!doctype html><html lang="{{.Lang}}"{{if eq .Lang "ar"}} dir="rtl"{{end}}><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1"><meta name="robots" content="noindex, nofollow">
<title>{{.L.Title}} — {{.Company}}</title><link rel="stylesheet" href="/app.css"></head>
<body><main class="main"><div class="card"><h2>{{.Company}}</h2>
{{if .Error}}<p class="note bad">{{.Error}}</p>{{else}}
<p>{{.L.For}} <b>{{.Party}}</b> · {{.L.AsOf}} {{.AsOf}}</p>
<p class="kpi"><span class="label">{{.L.Total}}</span><br><span class="value">{{.Total}}</span></p>
<table class="tbl"><thead><tr><th>{{.L.BillDate}}</th><th class="num">{{.L.Days}}</th><th class="num">{{.L.Due}}</th></tr></thead><tbody>
{{range .Bills}}<tr><td>{{.Date}}</td><td class="num">{{.Days}}</td><td class="num">{{.Amount}}</td></tr>{{end}}
</tbody></table><p class="small muted">{{.Footer}}</p>{{end}}
</div></main></body></html>`))

// handleSharePage is public (no login): a signed, expiring, revocable,
// read-only view of one customer's open bills. Nothing else is reachable.
func (s *Server) handleSharePage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	type bill struct{ Date, Days, Amount string }
	lang := uiLang(r)
	type labels struct{ Title, For, AsOf, Total, BillDate, Days, Due string }
	data := struct {
		Company, Party, AsOf, Total, Expires, Error, Lang, Footer string
		L                                                         labels
		Bills                                                     []bill
	}{Company: i18n.T(lang, "share.title"), Lang: lang, L: labels{i18n.T(lang, "share.title"), i18n.T(lang, "share.for"), i18n.T(lang, "share.asof"),
		i18n.T(lang, "share.total"), i18n.T(lang, "share.billdate"), i18n.T(lang, "share.days"), i18n.T(lang, "share.due")}}
	render := func(code int) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(code)
		_ = sharePage.Execute(w, data)
	}
	if !s.loginLimit.allow("share|" + clientIP(r)) {
		data.Error = "Too many requests; try again in a minute."
		render(429)
		return
	}
	parts := strings.Split(r.PathValue("token"), ".")
	var exp int64
	if len(parts) == 3 {
		exp, _ = strconv.ParseInt(parts[1], 10, 64)
	}
	if len(parts) != 3 || exp == 0 || !hmac.Equal([]byte(parts[2]), []byte(s.shareMAC(parts[0], exp))) || time.Now().Unix() > exp {
		data.Error = i18n.T(lang, "share.invalid")
		render(404)
		return
	}
	var tenant, co, party string
	var expires time.Time
	var revoked bool
	if err := s.pool.QueryRow(r.Context(), `SELECT tenant_id::text, company_guid, party, expires_at, revoked FROM app.share_link($1)`, parts[0]).
		Scan(&tenant, &co, &party, &expires, &revoked); err != nil || revoked || time.Now().After(expires) {
		data.Error = i18n.T(lang, "share.invalid")
		render(404)
		return
	}
	err := s.scoped(r.Context(), tenant, func(tx pgx.Tx) error {
		name, err := companyName(r.Context(), tx, co)
		if err != nil {
			return err
		}
		bills, err := books.OpenBills(r.Context(), tx, co, s.today(), false)
		if err != nil {
			return err
		}
		var total float64
		for _, b := range bills {
			if b.Party == party {
				total += b.Amount
				data.Bills = append(data.Bills, bill{b.Date.Format("2 Jan 2006"), fmt.Sprint(int(s.today().Sub(b.Date).Hours() / 24)), books.INR(b.Amount)})
			}
		}
		data.Company, data.Party, data.AsOf, data.Total, data.Expires = name, party, s.today().Format("2 Jan 2006"), books.INR(total), expires.Format("2 Jan 2006")
		data.Footer = i18n.T(lang, "share.expires", data.Expires, name)
		_, err = tx.Exec(r.Context(), `UPDATE app.share_links SET views = views + 1 WHERE id = $1`, parts[0])
		return err
	})
	if err != nil {
		s.log.Error("share page", "err", err)
		data.Error = "Statement unavailable right now."
		render(500)
		return
	}
	render(200)
}

// createQuote validates and stores a quotation; totals are always recomputed here.
func (s *Server) createQuote(ctx context.Context, sess Session, co string, d *quoteDoc, channel string) (string, string, error) {
	if d.Party == "" || len(d.Lines) == 0 || len(d.Lines) > 50 || len(d.Notes) > 1000 {
		return "", "", errors.New("a quotation needs a customer and 1-50 lines")
	}
	if d.GSTPct != 0 && d.GSTPct != 5 && d.GSTPct != 12 && d.GSTPct != 18 && d.GSTPct != 28 {
		return "", "", errors.New("GST must be 0, 5, 12, 18 or 28%")
	}
	if d.Validity <= 0 || d.Validity > 90 {
		d.Validity = 15
	}
	d.Taxable = 0 // totals are always recomputed on the server
	for _, l := range d.Lines {
		if l.Qty <= 0 || l.Rate < 0 || l.Discount < 0 || l.Discount > 50 {
			return "", "", errors.New("each line needs a positive quantity, a rate and a discount of 0-50%")
		}
		d.Taxable += math.Round(l.Qty*l.Rate*(1-l.Discount/100)*100) / 100
	}
	d.Tax = math.Round(d.Taxable*d.GSTPct) / 100
	d.Total = d.Taxable + d.Tax
	d.Date = s.today().Format("2006-01-02")
	var id, number string
	err := s.scoped(ctx, sess.TenantID, func(tx pgx.Tx) error {
		ledgers, err := books.Ledgers(ctx, tx, co)
		if err != nil {
			return err
		}
		found := false
		for _, l := range ledgers {
			found = found || (l.Name == d.Party && l.Group == "Sundry Debtors")
		}
		if !found {
			return errors.New("customer must be a Sundry Debtors ledger in Tally")
		}
		var n int
		_ = tx.QueryRow(ctx, `SELECT count(*) + 1 FROM app.quotes WHERE company_guid = $1`, co).Scan(&n)
		number = fmt.Sprintf("QT/%s/%04d", s.today().Format("06"), n)
		raw, _ := json.Marshal(d)
		if err := tx.QueryRow(ctx, `INSERT INTO app.quotes (tenant_id, company_guid, number, party, doc, created_by)
			VALUES (current_setting('app.tenant_id')::uuid, $1, $2, $3, $4, $5) RETURNING id`, co, number, d.Party, raw, sess.UserID).Scan(&id); err != nil {
			return err
		}
		return s.audit(ctx, tx, sess.Name, "quote_created", map[string]any{"number": number, "party": d.Party, "total": d.Total, "channel": channel})
	})
	return id, number, err
}

// reconcile matches statement lines against a bank ledger and records it in the audit trail.
func (s *Server) reconcile(ctx context.Context, sess Session, co, bank string, lines []books.StatementLine, channel string) (books.Reconciliation, error) {
	var rec books.Reconciliation
	err := s.scoped(ctx, sess.TenantID, func(tx pgx.Tx) error {
		var err error
		if rec, err = books.Reconcile(ctx, tx, co, bank, lines); err != nil {
			return err
		}
		return s.audit(ctx, tx, sess.Name, "bank_reconciled", map[string]any{"bank": bank, "lines": len(lines),
			"matched": len(rec.Matched), "unmatched": len(rec.OnlyInStatement), "channel": channel})
	})
	return rec, err
}

// pendingDuplicate refuses a bill that is already waiting for approval (or was
// read earlier in the same upload): the check against Tally alone would miss it
// until the first copy is posted.
func (s *Server) pendingDuplicate(ctx context.Context, sess Session, co string, pv *assistant.BillPreview, earlier []assistant.BillPreview) {
	v := pv.Voucher
	if v.Reference == "" || v.Party == "" || len(pv.Errors) > 0 {
		return
	}
	for _, e := range earlier {
		if e.Voucher.Reference == v.Reference && e.Voucher.Party == v.Party {
			pv.Errors = append(pv.Errors, fmt.Sprintf("Invoice %s from %s is in this upload twice (%s).", v.Reference, v.Party, e.File))
			return
		}
	}
	var when time.Time
	err := s.scoped(ctx, sess.TenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT created_at FROM app.drafts WHERE company_guid = $1 AND status = 'pending'
			AND voucher->>'party' = $2 AND voucher->>'reference' = $3 ORDER BY created_at LIMIT 1`, co, v.Party, v.Reference).Scan(&when)
	})
	if err == nil {
		pv.Errors = append(pv.Errors, fmt.Sprintf("Invoice %s from %s is already waiting for approval (drafted %s).", v.Reference, v.Party, when.In(time.FixedZone("IST", 5*3600+1800)).Format("2 Jan, 3:04 pm")))
	}
}
