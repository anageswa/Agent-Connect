// Package tally talks to TallyPrime's built-in XML-over-HTTP server.
//
// Request shapes follow Tally's XML integration docs
// (help.tallysolutions.com/xml-integration). The inline-TDL collection export
// and the $AlterID filter are widely used by integrators but are NOT in that
// page; they are marked "verify on real Tally" until tested against a live
// install.
package tally

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf16"

	"agentlayer/internal/proto"
)

// Kind describes one syncable Tally object type.
type Kind struct {
	Name    string   // our name, e.g. "ledger"
	TDLType string   // Tally collection TYPE
	Tag     string   // element tag in responses
	Fetch   []string // fields to pull on a full fetch
}

var Kinds = map[string]Kind{
	"group": {"group", "Group", "GROUP",
		[]string{"GUID", "MASTERID", "ALTERID", "NAME", "PARENT", "ISREVENUE", "AFFECTSGROSSPROFIT"}},
	"ledger": {"ledger", "Ledger", "LEDGER",
		[]string{"GUID", "MASTERID", "ALTERID", "NAME", "PARENT", "OPENINGBALANCE", "CLOSINGBALANCE", "PARTYGSTIN", "LEDSTATENAME", "EMAIL"}},
	"stockitem": {"stockitem", "StockItem", "STOCKITEM",
		[]string{"GUID", "MASTERID", "ALTERID", "NAME", "PARENT", "BASEUNITS", "OPENINGBALANCE", "OPENINGRATE", "OPENINGVALUE", "CLOSINGBALANCE", "CLOSINGVALUE"}},
	"voucher": {"voucher", "Voucher", "VOUCHER",
		[]string{"GUID", "MASTERID", "ALTERID", "DATE", "VOUCHERTYPENAME", "VOUCHERNUMBER", "PARTYLEDGERNAME", "NARRATION",
			// Whole sub-collections (incl. nested BILLALLOCATIONS), as proven by tally-database-loader (MIT).
			"ISCANCELLED", "ISOPTIONAL", "REFERENCE", "ALLLEDGERENTRIES", "ALLINVENTORYENTRIES"}},
}

// KindOrder syncs masters before vouchers so references resolve downstream.
var KindOrder = []string{"group", "ledger", "stockitem", "voucher"}

type Client struct {
	// UTF16 sends requests as UTF-16LE, the encoding TallyPrime handles most
	// reliably for non-ASCII names (Tamil, ₹), per tally-database-loader (MIT).
	UTF16            bool
	URL              string
	HTTP             *http.Client
	MaxResponseBytes int64
}

func New(url string) *Client {
	return &Client{URL: url, UTF16: true, HTTP: &http.Client{Timeout: 5 * time.Minute}, MaxResponseBytes: 512 << 20}
}

// Error is a business error reported by Tally inside a 200 response.
type Error struct{ Messages []string }

func (e *Error) Error() string { return "tally: " + strings.Join(e.Messages, "; ") }

func (c *Client) post(ctx context.Context, body string) (*Node, error) {
	payload, ctype := []byte(body), "text/xml; charset=utf-8"
	if c.UTF16 {
		payload, ctype = encodeUTF16LE(body), "text/xml;charset=utf-16"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", ctype)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tally: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tally: HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, c.MaxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("tally: read: %w", err)
	}
	if int64(len(raw)) > c.MaxResponseBytes {
		return nil, errors.New("tally: response exceeds size limit; use smaller AlterID windows")
	}
	root, err := Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("tally: parse response: %w", err)
	}
	return root, nil
}

func checkExportError(root *Node) error {
	var msgs []string
	for _, le := range root.FindAll("LINEERROR") {
		msgs = append(msgs, strings.TrimSpace(le.Text))
	}
	if h := root.Find("HEADER"); h != nil && h.ChildText("STATUS") == "0" {
		msgs = append(msgs, "status 0")
		if d := root.Find("DESC"); d != nil && strings.TrimSpace(d.Text) != "" {
			msgs = append(msgs, strings.TrimSpace(d.Text))
		}
	}
	if len(msgs) > 0 {
		return &Error{Messages: msgs}
	}
	return nil
}

const collID = "AgentLayerColl"

// exportCollection builds an inline-TDL collection export (verify on real Tally).
func exportCollection(company, tdlType string, fetch []string, filter string) string {
	var b strings.Builder
	b.WriteString(`<ENVELOPE><HEADER><VERSION>1</VERSION><TALLYREQUEST>Export</TALLYREQUEST><TYPE>Collection</TYPE><ID>` + collID + `</ID></HEADER>`)
	b.WriteString(`<BODY><DESC><STATICVARIABLES><SVEXPORTFORMAT>$$SysName:XML</SVEXPORTFORMAT>`)
	if company != "" {
		b.WriteString(`<SVCURRENTCOMPANY>` + Esc(company) + `</SVCURRENTCOMPANY>`)
	}
	b.WriteString(`</STATICVARIABLES><TDL><TDLMESSAGE><COLLECTION NAME="` + collID + `" ISMODIFY="No"><TYPE>` + tdlType + `</TYPE>`)
	b.WriteString(`<FETCH>` + Esc(strings.Join(fetch, ",")) + `</FETCH>`)
	if filter != "" {
		b.WriteString(`<FILTERS>AgentLayerFilter</FILTERS>`)
	}
	b.WriteString(`</COLLECTION>`)
	if filter != "" {
		b.WriteString(`<SYSTEM TYPE="Formulae" NAME="AgentLayerFilter">` + Esc(filter) + `</SYSTEM>`)
	}
	b.WriteString(`</TDLMESSAGE></TDL></DESC></BODY></ENVELOPE>`)
	return b.String()
}

// Company carries Tally's company-level change counters: AltMstId grows when
// any master changes, AltVchId when any voucher changes. Comparing them with
// the last sync lets the connector skip unchanged data with one cheap call.
type Company struct {
	Name, GUID, BooksFrom string
	Country               string // e.g. "India", "United Arab Emirates" (verify the field on real TallyPrime)
	AltMst, AltVch        int64
}

func encodeUTF16LE(s string) []byte {
	u := utf16.Encode([]rune(s))
	out := make([]byte, 2*len(u))
	for i, v := range u {
		out[2*i], out[2*i+1] = byte(v), byte(v>>8)
	}
	return out
}

func (c *Client) Companies(ctx context.Context) ([]Company, error) {
	root, err := c.post(ctx, exportCollection("", "Company", []string{"NAME", "GUID", "BOOKSFROM", "ALTMSTID", "ALTVCHID", "COUNTRYNAME"}, ""))
	if err != nil {
		return nil, err
	}
	if err := checkExportError(root); err != nil {
		return nil, err
	}
	var out []Company
	for _, n := range root.FindAll("COMPANY") {
		f := ToFields(n)
		co := Company{Name: NameOf(f), GUID: n.ChildText("GUID"), BooksFrom: n.ChildText("BOOKSFROM"), Country: n.ChildText("COUNTRYNAME"),
			AltMst: atoi(n.ChildText("ALTMSTID")), AltVch: atoi(n.ChildText("ALTVCHID"))}
		if co.Name != "" && co.GUID != "" {
			out = append(out, co)
		}
	}
	return out, nil
}

// Export runs a collection export and returns objects that have a GUID.
func (c *Client) Export(ctx context.Context, company string, k Kind, fetch []string, filter string) ([]proto.Record, error) {
	root, err := c.post(ctx, exportCollection(company, k.TDLType, fetch, filter))
	if err != nil {
		return nil, err
	}
	if err := checkExportError(root); err != nil {
		return nil, err
	}
	var out []proto.Record
	for _, n := range root.FindAll(k.Tag) {
		f := ToFields(n)
		r := proto.Record{GUID: n.ChildText("GUID"), MasterID: atoi(n.ChildText("MASTERID")), AlterID: atoi(n.ChildText("ALTERID")), Fields: f}
		if r.GUID != "" {
			out = append(out, r)
		}
	}
	return out, nil
}

type IndexEntry struct {
	GUID    string
	AlterID int64
}

// Index is a cheap first pass: only GUID+AlterID of objects changed since
// `since`. The engine uses it to plan small windows so a large first sync
// never asks Tally for one giant export (which can freeze the user's Tally).
func (c *Client) Index(ctx context.Context, company string, k Kind, since int64) ([]IndexEntry, error) {
	recs, err := c.Export(ctx, company, k, []string{"GUID", "ALTERID"}, fmt.Sprintf("$AlterID > %d", since))
	if err != nil {
		return nil, err
	}
	out := make([]IndexEntry, len(recs))
	for i, r := range recs {
		out[i] = IndexEntry{r.GUID, r.AlterID}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].AlterID < out[j].AlterID })
	return out, nil
}

// Range fetches full objects with lo < AlterID <= hi.
func (c *Client) Range(ctx context.Context, company string, k Kind, lo, hi int64) ([]proto.Record, error) {
	return c.Export(ctx, company, k, k.Fetch, fmt.Sprintf("$AlterID > %d AND $AlterID <= %d", lo, hi))
}

// GUIDs lists every live object of a kind, for delete reconciliation.
func (c *Client) GUIDs(ctx context.Context, company string, k Kind) ([]string, error) {
	recs, err := c.Export(ctx, company, k, []string{"GUID"}, "")
	if err != nil {
		return nil, err
	}
	out := make([]string, len(recs))
	for i, r := range recs {
		out[i] = r.GUID
	}
	return out, nil
}

type ImportResult struct {
	Created, Altered, Deleted, Ignored, Errors, Exceptions int64
	LineErrors                                             []string
}

type ImportError struct{ Result ImportResult }

func (e *ImportError) Error() string {
	return fmt.Sprintf("tally import: %d errors: %s", e.Result.Errors, strings.Join(e.Result.LineErrors, "; "))
}

// Import posts a TALLYMESSAGE body (e.g. <LEDGER>... or <VOUCHER>...) using
// the "Import Data" envelope from Tally's XML docs. report is "All Masters" or
// "Vouchers".
func (c *Client) Import(ctx context.Context, company, report, tallyMessage string) (ImportResult, error) {
	var b strings.Builder
	b.WriteString(`<ENVELOPE><HEADER><TALLYREQUEST>Import Data</TALLYREQUEST></HEADER><BODY><IMPORTDATA><REQUESTDESC>`)
	b.WriteString(`<REPORTNAME>` + Esc(report) + `</REPORTNAME><STATICVARIABLES><SVCURRENTCOMPANY>` + Esc(company) + `</SVCURRENTCOMPANY></STATICVARIABLES>`)
	b.WriteString(`</REQUESTDESC><REQUESTDATA><TALLYMESSAGE xmlns:UDF="TallyUDF">` + tallyMessage + `</TALLYMESSAGE></REQUESTDATA></IMPORTDATA></BODY></ENVELOPE>`)
	root, err := c.post(ctx, b.String())
	if err != nil {
		return ImportResult{}, err
	}
	txt := func(tag string) int64 {
		if n := root.Find(tag); n != nil {
			return atoi(n.Text)
		}
		return 0
	}
	r := ImportResult{Created: txt("CREATED"), Altered: txt("ALTERED"), Deleted: txt("DELETED"),
		Ignored: txt("IGNORED"), Errors: txt("ERRORS"), Exceptions: txt("EXCEPTIONS")}
	for _, le := range root.FindAll("LINEERROR") {
		r.LineErrors = append(r.LineErrors, strings.TrimSpace(le.Text))
	}
	if root.Tag() == "LINEERROR" {
		r.LineErrors = append(r.LineErrors, strings.TrimSpace(root.Text))
	}
	if r.Errors > 0 || r.Exceptions > 0 || len(r.LineErrors) > 0 {
		if r.Errors == 0 {
			r.Errors = int64(len(r.LineErrors))
		}
		return r, &ImportError{Result: r}
	}
	return r, nil
}
