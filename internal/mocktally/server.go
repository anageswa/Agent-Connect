// Package mocktally is an in-memory stand-in for TallyPrime's XML server, used
// for development and tests on machines without Windows. It implements only
// what the connector and seeder use. Behaviour that real Tally may differ on
// (exact error texts, educational-mode rules) is approximate.
package mocktally

import (
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode/utf16"

	"agentlayer/internal/tally"
)

type object struct {
	Tag      string // GROUP, LEDGER, STOCKITEM, VOUCHER
	GUID     string
	MasterID int64
	AlterID  int64
	Name     string // masters only
	VchType  string // vouchers only
	Fields   []tally.Node
	Deleted  bool
}

type company struct {
	Name, GUID, BooksFrom string
	Country               string
	objects               []*object
	byGUID                map[string]*object
	byName                map[string]*object // TAG|lower(name), masters only
	nextMaster, nextAlter int64
}

type Server struct {
	mu          sync.Mutex
	companies   map[string]*company
	Educational bool // allow vouchers only on the 1st, 2nd and 31st
	UTF16       bool // reply in UTF-16LE, as some Tally setups do
	Requests    int
}

var defaultGroups = []string{"Primary", "Capital Account", "Current Assets", "Current Liabilities", "Bank Accounts",
	"Cash-in-Hand", "Sundry Debtors", "Sundry Creditors", "Duties & Taxes", "Sales Accounts", "Purchase Accounts",
	"Direct Expenses", "Indirect Expenses", "Direct Incomes", "Indirect Incomes", "Stock-in-Hand", "Suspense A/c",
	"Fixed Assets", "Loans (Liability)", "Investments"}

func New(companyNames []string, booksFrom string) *Server {
	s := &Server{companies: map[string]*company{}}
	for i, n := range companyNames {
		c := &company{Name: n, GUID: fmt.Sprintf("a1b2c3d4-0000-4000-8000-%012d", i+1), BooksFrom: booksFrom,
			byGUID: map[string]*object{}, byName: map[string]*object{}}
		for _, g := range defaultGroups {
			c.add(&object{Tag: "GROUP", Name: g, Fields: []tally.Node{leaf("PARENT", "")}})
		}
		c.add(&object{Tag: "LEDGER", Name: "Cash", Fields: []tally.Node{leaf("PARENT", "Cash-in-Hand")}})
		s.companies[n] = c
	}
	return s
}

func (c *company) countryName() string {
	if c.Country == "" {
		return "India"
	}
	return c.Country
}

// SetCompany sets a company's country and books-from date (YYYYMMDD), as in Tally's company settings.
func (s *Server) SetCompany(name, country, booksFrom string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.companies[name]; c != nil {
		c.Country = country
		if booksFrom != "" {
			c.BooksFrom = booksFrom
		}
	}
}

func leaf(tag, text string) tally.Node {
	n := tally.Node{Text: text}
	n.XMLName.Local = tag
	return n
}

func (c *company) add(o *object) {
	c.nextMaster++
	c.nextAlter++
	o.MasterID, o.AlterID = c.nextMaster, c.nextAlter
	o.GUID = fmt.Sprintf("%s-%08x", c.GUID, o.MasterID)
	c.objects = append(c.objects, o)
	c.byGUID[o.GUID] = o
	if o.Tag != "VOUCHER" {
		c.byName[o.Tag+"|"+strings.ToLower(o.Name)] = o
	}
}

func (c *company) touch(o *object) {
	c.nextAlter++
	o.AlterID = c.nextAlter
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/__mock/delete" { // test hook: simulate a user deleting an object in Tally
		s.adminDelete(w, r)
		return
	}
	if r.URL.Path == "/__mock/alter" { // test hook: simulate a user editing an object
		s.adminAlter(w, r)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "TallyPrime Server is Running", http.StatusOK)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	root, err := tally.Parse(raw)
	if err != nil {
		s.write(w, statusError("Unable to parse XML: "+err.Error()))
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Requests++
	req := ""
	if n := root.Find("TALLYREQUEST"); n != nil {
		req = strings.ToUpper(strings.TrimSpace(n.Text))
	}
	switch req {
	case "EXPORT", "EXPORT DATA":
		s.write(w, s.export(root))
	case "IMPORT", "IMPORT DATA":
		s.write(w, s.importData(root))
	default:
		s.write(w, statusError("Unknown Request"))
	}
}

func (s *Server) write(w http.ResponseWriter, body string) {
	if !s.UTF16 {
		w.Header().Set("Content-Type", "text/xml; charset=utf-8")
		_, _ = io.WriteString(w, body)
		return
	}
	w.Header().Set("Content-Type", "text/xml; charset=utf-16")
	u := utf16.Encode([]rune(body))
	out := make([]byte, 2+2*len(u))
	out[0], out[1] = 0xFF, 0xFE
	for i, v := range u {
		out[2+2*i], out[3+2*i] = byte(v), byte(v>>8)
	}
	_, _ = w.Write(out)
}

func statusError(desc string) string {
	return `<ENVELOPE><HEADER><VERSION>1</VERSION><STATUS>0</STATUS></HEADER><BODY><DATA><LINEERROR>` + tally.Esc(desc) + `</LINEERROR></DATA></BODY></ENVELOPE>`
}

func (s *Server) companyFor(root *tally.Node) *company {
	name := ""
	if n := root.Find("SVCURRENTCOMPANY"); n != nil {
		name = strings.TrimSpace(n.Text)
	}
	if name == "" && len(s.companies) == 1 {
		for _, c := range s.companies {
			return c
		}
	}
	return s.companies[name]
}

var (
	reGT = regexp.MustCompile(`(?i)\$AlterID\s*>\s*(\d+)`)
	reLE = regexp.MustCompile(`(?i)\$AlterID\s*<=\s*(\d+)`)
)

var tagFor = map[string]string{"GROUP": "GROUP", "LEDGER": "LEDGER", "STOCKITEM": "STOCKITEM", "VOUCHER": "VOUCHER"}

func (s *Server) export(root *tally.Node) string {
	coll := root.Find("COLLECTION")
	if coll == nil {
		return statusError("Could not find Collection")
	}
	typ := strings.ToUpper(coll.ChildText("TYPE"))
	var b strings.Builder
	b.WriteString(`<ENVELOPE><HEADER><VERSION>1</VERSION><STATUS>1</STATUS></HEADER><BODY><DESC></DESC><DATA><COLLECTION>`)
	if typ == "COMPANY" {
		for _, c := range s.companies {
			var mst, vch int64
			for _, o := range c.objects {
				if o.Tag == "VOUCHER" {
					vch = max(vch, o.AlterID)
				} else {
					mst = max(mst, o.AlterID)
				}
			}
			fmt.Fprintf(&b, `<COMPANY NAME="%s"><NAME>%s</NAME><GUID TYPE="String">%s</GUID><BOOKSFROM TYPE="Date">%s</BOOKSFROM><ALTMSTID TYPE="Number"> %d</ALTMSTID><ALTVCHID TYPE="Number"> %d</ALTVCHID><COUNTRYNAME>%s</COUNTRYNAME></COMPANY>`,
				tally.Esc(c.Name), tally.Esc(c.Name), c.GUID, c.BooksFrom, mst, vch, tally.Esc(c.countryName()))
		}
		b.WriteString(`</COLLECTION></DATA></BODY></ENVELOPE>`)
		return b.String()
	}
	tag, ok := tagFor[typ]
	if !ok {
		return statusError("Unsupported collection type " + typ)
	}
	c := s.companyFor(root)
	if c == nil {
		return statusError("Could not set 'SVCurrentCompany'")
	}
	var fetch []string
	for _, f := range strings.Split(coll.ChildText("FETCH"), ",") {
		if f = strings.ToUpper(strings.TrimSpace(f)); f != "" {
			fetch = append(fetch, f)
		}
	}
	want := func(f string) bool {
		if len(fetch) == 0 {
			return true
		}
		for _, x := range fetch {
			if x == f || strings.HasPrefix(x, f+".") {
				return true
			}
		}
		return false
	}
	lo, hi := int64(-1), int64(math.MaxInt64)
	if sys := root.Find("SYSTEM"); sys != nil {
		if m := reGT.FindStringSubmatch(sys.Text); m != nil {
			lo, _ = strconv.ParseInt(m[1], 10, 64)
		}
		if m := reLE.FindStringSubmatch(sys.Text); m != nil {
			hi, _ = strconv.ParseInt(m[1], 10, 64)
		}
	}
	var balances map[string]float64
	if tag == "LEDGER" && want("CLOSINGBALANCE") {
		balances = c.closingBalances()
	}
	for _, o := range c.objects {
		if o.Tag != tag || o.Deleted || o.AlterID <= lo || o.AlterID > hi {
			continue
		}
		if tag == "VOUCHER" {
			fmt.Fprintf(&b, `<VOUCHER VCHTYPE="%s">`, tally.Esc(o.VchType))
		} else {
			fmt.Fprintf(&b, `<%s NAME="%s" RESERVEDNAME="">`, tag, tally.Esc(o.Name))
		}
		if want("GUID") {
			fmt.Fprintf(&b, `<GUID TYPE="String">%s</GUID>`, o.GUID)
		}
		if want("MASTERID") {
			fmt.Fprintf(&b, `<MASTERID TYPE="Number"> %d</MASTERID>`, o.MasterID)
		}
		if want("ALTERID") {
			fmt.Fprintf(&b, `<ALTERID TYPE="Number"> %d</ALTERID>`, o.AlterID)
		}
		if want("NAME") && tag != "VOUCHER" {
			fmt.Fprintf(&b, `<NAME.LIST TYPE="String"><NAME>%s</NAME></NAME.LIST>`, tally.Esc(o.Name))
		}
		for i := range o.Fields {
			f := &o.Fields[i]
			if want(strings.TrimSuffix(f.Tag(), ".LIST")) || want(f.Tag()) {
				render(&b, f)
			}
		}
		if balances != nil {
			fmt.Fprintf(&b, `<CLOSINGBALANCE TYPE="Amount">%.2f</CLOSINGBALANCE>`, balances[strings.ToLower(o.Name)])
		}
		fmt.Fprintf(&b, `</%s>`, tag)
	}
	b.WriteString(`</COLLECTION></DATA></BODY></ENVELOPE>`)
	return b.String()
}

func (c *company) closingBalances() map[string]float64 {
	out := map[string]float64{}
	for _, o := range c.objects {
		if o.Tag != "VOUCHER" || o.Deleted {
			continue
		}
		for _, e := range entries(o.Fields) {
			amt, _ := strconv.ParseFloat(e.ChildText("AMOUNT"), 64)
			out[strings.ToLower(e.ChildText("LEDGERNAME"))] += amt
		}
	}
	return out
}

func entries(fields []tally.Node) []*tally.Node {
	var out []*tally.Node
	for i := range fields {
		if t := fields[i].Tag(); t == "ALLLEDGERENTRIES.LIST" || t == "LEDGERENTRIES.LIST" {
			out = append(out, &fields[i])
		}
	}
	return out
}

func render(b *strings.Builder, n *tally.Node) {
	b.WriteString("<" + n.XMLName.Local)
	for _, a := range n.Attrs {
		if a.Name.Space == "" {
			fmt.Fprintf(b, ` %s="%s"`, a.Name.Local, tally.Esc(a.Value))
		}
	}
	b.WriteString(">")
	if len(n.Children) == 0 {
		b.WriteString(tally.Esc(strings.TrimSpace(n.Text)))
	}
	for i := range n.Children {
		render(b, &n.Children[i])
	}
	b.WriteString("</" + n.XMLName.Local + ">")
}

func (s *Server) importData(root *tally.Node) string {
	c := s.companyFor(root)
	if c == nil {
		return `<RESPONSE><LINEERROR>Could not set 'SVCurrentCompany'</LINEERROR><CREATED>0</CREATED><ERRORS>1</ERRORS></RESPONSE>`
	}
	msg := root.Find("TALLYMESSAGE")
	var created, altered, errs int
	var lineErrs []string
	if msg != nil {
		for i := range msg.Children {
			n := &msg.Children[i]
			var err error
			var wasAlter bool
			switch n.Tag() {
			case "GROUP", "LEDGER", "STOCKITEM":
				wasAlter, err = s.importMaster(c, n)
			case "VOUCHER":
				err = s.importVoucher(c, n)
			default:
				continue
			}
			switch {
			case err != nil:
				errs++
				lineErrs = append(lineErrs, err.Error())
			case wasAlter:
				altered++
			default:
				created++
			}
		}
	}
	var b strings.Builder
	b.WriteString("<RESPONSE>")
	for _, e := range lineErrs {
		b.WriteString("<LINEERROR>" + tally.Esc(e) + "</LINEERROR>")
	}
	fmt.Fprintf(&b, "<CREATED>%d</CREATED><ALTERED>%d</ALTERED><DELETED>0</DELETED><LASTVCHID>%d</LASTVCHID><LASTMID>0</LASTMID>"+
		"<COMBINED>0</COMBINED><IGNORED>0</IGNORED><ERRORS>%d</ERRORS><CANCELLED>0</CANCELLED><EXCEPTIONS>0</EXCEPTIONS></RESPONSE>",
		created, altered, c.nextMaster, errs)
	return b.String()
}

func copyFields(n *tally.Node, skip ...string) []tally.Node {
	var out []tally.Node
outer:
	for _, ch := range n.Children {
		for _, s := range skip {
			if ch.Tag() == s {
				continue outer
			}
		}
		out = append(out, ch)
	}
	return out
}

func (s *Server) importMaster(c *company, n *tally.Node) (alter bool, err error) {
	name := n.Attr("NAME")
	if name == "" {
		name = tally.NameOf(tally.ToFields(n))
	}
	if name == "" {
		return false, fmt.Errorf("%s: name is required", strings.ToLower(n.Tag()))
	}
	kindLabel := map[string]string{"GROUP": "Group", "LEDGER": "Ledger", "STOCKITEM": "Stock Item"}[n.Tag()]
	if n.Tag() == "LEDGER" {
		parent := n.ChildText("PARENT")
		if c.byName["GROUP|"+strings.ToLower(parent)] == nil {
			return false, fmt.Errorf("Group '%s' does not exist!", parent)
		}
	}
	existing := c.byName[n.Tag()+"|"+strings.ToLower(name)]
	action := strings.ToUpper(n.Attr("ACTION"))
	if existing != nil {
		if action == "CREATE" || action == "" {
			return false, fmt.Errorf("%s '%s' already exists!", kindLabel, name)
		}
		existing.Fields = copyFields(n, "NAME.LIST", "GUID", "ALTERID", "MASTERID")
		c.touch(existing)
		return true, nil
	}
	if action == "ALTER" {
		return false, fmt.Errorf("%s '%s' does not exist!", kindLabel, name)
	}
	c.add(&object{Tag: n.Tag(), Name: name, Fields: copyFields(n, "NAME.LIST", "GUID", "ALTERID", "MASTERID")})
	return false, nil
}

var reDate = regexp.MustCompile(`^\d{8}$`)

func (s *Server) importVoucher(c *company, n *tally.Node) error {
	date := n.ChildText("DATE")
	if !reDate.MatchString(date) {
		return fmt.Errorf("Voucher date '%s' is invalid", date)
	}
	if date < c.BooksFrom {
		return fmt.Errorf("Voucher date %s is before books beginning %s", date, c.BooksFrom)
	}
	if s.Educational {
		if d := date[6:]; d != "01" && d != "02" && d != "31" {
			return fmt.Errorf("Educational Mode: vouchers allowed only on 1, 2 and 31 (got %s)", date)
		}
	}
	vt := n.ChildText("VOUCHERTYPENAME")
	if vt == "" {
		vt = n.Attr("VCHTYPE")
	}
	if p := n.ChildText("PARTYLEDGERNAME"); p != "" && c.byName["LEDGER|"+strings.ToLower(p)] == nil {
		return fmt.Errorf("Ledger '%s' does not exist!", p)
	}
	var total float64
	es := entries(n.Children)
	if len(es) < 2 {
		return fmt.Errorf("Voucher needs at least two ledger entries")
	}
	for _, e := range es {
		l := e.ChildText("LEDGERNAME")
		if c.byName["LEDGER|"+strings.ToLower(l)] == nil {
			return fmt.Errorf("Ledger '%s' does not exist!", l)
		}
		amt, err := strconv.ParseFloat(e.ChildText("AMOUNT"), 64)
		if err != nil {
			return fmt.Errorf("Invalid amount '%s'", e.ChildText("AMOUNT"))
		}
		total += amt
	}
	if math.Abs(total) > 0.005 {
		return fmt.Errorf("Voucher totals do not match! Difference: %.2f", total)
	}
	c.add(&object{Tag: "VOUCHER", VchType: vt, Fields: copyFields(n, "GUID", "ALTERID", "MASTERID")})
	return nil
}

func (s *Server) adminDelete(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.companies[r.URL.Query().Get("company")]
	if c == nil {
		http.Error(w, "no such company", 404)
		return
	}
	o := c.byGUID[r.URL.Query().Get("guid")]
	if o == nil {
		http.Error(w, "no such guid", 404)
		return
	}
	o.Deleted = true
	fmt.Fprintln(w, "deleted", o.GUID)
}

func (s *Server) adminAlter(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.companies[r.URL.Query().Get("company")]
	if c == nil {
		http.Error(w, "no such company", 404)
		return
	}
	o := c.byGUID[r.URL.Query().Get("guid")]
	if o == nil {
		http.Error(w, "no such guid", 404)
		return
	}
	for i := range o.Fields {
		if o.Fields[i].Tag() == "NARRATION" {
			o.Fields[i].Text = r.URL.Query().Get("narration")
		}
	}
	c.touch(o)
	fmt.Fprintln(w, "altered", o.GUID, o.AlterID)
}
