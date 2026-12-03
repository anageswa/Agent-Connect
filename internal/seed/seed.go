// Package seed loads a realistic sample company into Tally (real or mock)
// through Tally's own XML import, so the connector has data to sync.
// Sales and purchases carry 18% GST (CGST 9% + SGST 9%) and, optionally,
// stock item lines. It is idempotent: existing ledgers/items and vouchers
// carrying their [seed:KEY] narration marker are skipped on re-runs.
package seed

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"math/rand"
	"regexp"
	"sort"
	"strings"
	"time"

	"agentlayer/internal/tally"
)

type Ledger struct{ Name, Parent, Email string }

// Entry follows Tally's sign convention: negative amount = debit.
type Entry struct {
	Ledger string
	Amount float64
}

type Inv struct {
	Item string
	Qty  float64
	Rate float64
}

type Voucher struct {
	Key, Type, Date, Number, Party, Narration string
	Entries                                   []Entry
	Inventory                                 []Inv
	Bills                                     []Bill // bill-wise references on the party's entry
}

// Bill is a Tally BILLALLOCATIONS line: "New Ref" raises a bill, "Agst Ref"
// settles one, "On Account" is an unallocated payment.
type Bill struct {
	Ledger, Name, Type string
	Amount             float64 // same sign as the ledger entry
	CreditDays         int
}

type StockItem struct {
	Name, Group    string
	OpeningQty     float64
	Rate, BuyPrice float64
}

type Plan struct {
	Ledgers  []Ledger
	Items    []StockItem
	Vouchers []Voucher
}

const (
	Bank      = "HDFC Bank Current A/c"
	Sales     = "Sales - Domestic"
	Purchases = "Purchases - Raw Material"
	CGSTOut   = "Output CGST 9%"
	SGSTOut   = "Output SGST 9%"
	CGSTIn    = "Input CGST 9%"
	SGSTIn    = "Input SGST 9%"
	Capital   = "Owner's Capital"
	Cash      = "Cash"
	Freight   = "Freight Inward"
	BankChg   = "Bank Charges"
	Repairs   = "Repairs & Maintenance"
	Suspense  = "Suspense A/c"
)

// Who each item is usually bought from, so supplier price trends are visible.
var itemSupplier = map[string]string{"Steel Brackets 40mm": "Bharat Steel Supplies", "PVC Conduit 25mm": "Sai Raw Materials",
	"Copper Wire 2.5sqmm (90m)": "Sai Raw Materials", "Industrial Adhesive 5L": "Lakshmi Chemicals", "Corrugated Box 18x12": "Ganesh Packaging",
	"Hydraulic Pump HP-200": "Bharat Steel Supplies", "Cast Iron Valve 2in": "Bharat Steel Supplies"}

var (
	Customers = []string{"Sharma Traders", "Gupta Electricals", "Patel Textiles", "Reddy Agro Foods",
		"Iyer & Sons", "Khan Hardware", "Mehta Pharma Distributors", "Singh Auto Parts"}
	Suppliers = []string{"Bharat Steel Supplies", "Ganesh Packaging", "Lakshmi Chemicals", "Om Logistics", "Sai Raw Materials"}
	Expenses  = []string{"Office Rent", "Electricity Charges", "Salaries & Wages", "Telephone & Internet"}
	Items     = []StockItem{
		{"Steel Brackets 40mm", "Hardware", 400, 180, 120},
		{"PVC Conduit 25mm", "Electrical", 800, 95, 60},
		{"Copper Wire 2.5sqmm (90m)", "Electrical", 150, 2400, 1750},
		{"Industrial Adhesive 5L", "Chemicals", 120, 1450, 980},
		{"Corrugated Box 18x12", "Packaging", 2000, 32, 19},
		{"Hydraulic Pump HP-200", "Machinery", 12, 38500, 29000}, // slow mover
		{"Cast Iron Valve 2in", "Machinery", 60, 2600, 1900},     // never sold: dead stock
	}
)

func email(name string) string {
	n := strings.ToLower(strings.NewReplacer(" & ", "", " ", "", ".", "").Replace(name))
	return "accounts@" + n + ".example"
}

// Generate builds a deterministic plan between from and to (inclusive).
// educational=true keeps dates on the 1st, 2nd and 31st (TallyPrime
// Educational Mode). inventory=true adds stock items and item lines.
func Generate(from, to time.Time, educational bool, perDay int, seed int64, inventory bool) Plan {
	r := rand.New(rand.NewSource(seed))
	var p Plan
	for _, c := range Customers {
		p.Ledgers = append(p.Ledgers, Ledger{c, "Sundry Debtors", email(c)})
	}
	for _, s := range Suppliers {
		p.Ledgers = append(p.Ledgers, Ledger{s, "Sundry Creditors", email(s)})
	}
	for _, e := range Expenses {
		p.Ledgers = append(p.Ledgers, Ledger{e, "Indirect Expenses", ""})
	}
	p.Ledgers = append(p.Ledgers, Ledger{Bank, "Bank Accounts", ""}, Ledger{Sales, "Sales Accounts", ""}, Ledger{Purchases, "Purchase Accounts", ""},
		Ledger{CGSTOut, "Duties & Taxes", ""}, Ledger{SGSTOut, "Duties & Taxes", ""}, Ledger{CGSTIn, "Duties & Taxes", ""}, Ledger{SGSTIn, "Duties & Taxes", ""},
		Ledger{Capital, "Capital Account", ""}, Ledger{Freight, "Direct Expenses", ""}, // "Cash" is built into Tally
		Ledger{BankChg, "Indirect Expenses", ""}, Ledger{Repairs, "Indirect Expenses", ""}, Ledger{Suspense, "Suspense A/c", ""})
	if inventory {
		p.Items = Items
	}
	if perDay < 1 {
		perDay = 1
	}
	num := map[string]int{}
	next := func(t string) string { num[t]++; return fmt.Sprintf("%s/%04d", t[:3], num[t]) }
	r100 := func(v float64) float64 { return math.Round(v/100) * 100 }
	gst := func(v float64) float64 { return math.Round(v*0.09*100) / 100 }

	saleable := Items[:6] // the last item is never sold
	stock := map[string]float64{}
	for _, it := range Items {
		stock[it.Name] = it.OpeningQty
	}
	type gstAcc struct{ outC, outS, inC, inS float64 }
	gstBy := map[string]*gstAcc{}    // by YYYYMM
	openRefs := map[string][]*Bill{} // party -> bills not yet fully settled
	acc := func(t time.Time) *gstAcc {
		k := t.Format("200601")
		if gstBy[k] == nil {
			gstBy[k] = &gstAcc{}
		}
		return gstBy[k]
	}
	// Stories for the demo to find, dated relative to the last day so they stay
	// current (full mode only; Educational Mode keeps its fixed dates). None of
	// them draws from r, so the rest of the books are unchanged.
	stories := !educational
	ago := func(n int) time.Time { return to.AddDate(0, 0, -n) }
	thisMonth := time.Date(to.Year(), to.Month(), 1, 0, 0, 0, 0, time.UTC)
	priceUp := thisMonth.AddDate(0, -2, 0) // Lakshmi Chemicals' adhesive goes up 8% from here
	powerUp := thisMonth.AddDate(0, -2, 0) // a new furnace: electricity more than doubles
	iyerSlow, omUnpaid := ago(75), ago(55) // Iyer & Sons stops paying; Om Logistics isn't paid
	planted := map[string][]Voucher{}      // YYYYMMDD -> vouchers
	plant := func(t time.Time, v Voucher) {
		if stories && !t.Before(from) && !t.After(to) {
			planted[t.Format("20060102")] = append(planted[t.Format("20060102")], v)
		}
	}
	plant(ago(52), Voucher{Type: "Purchase", Party: "Om Logistics", Narration: "Freight bill OL/TN/7320 (Chennai - Coimbatore, 3 trips)",
		Entries: []Entry{{Freight, -20000}, {CGSTIn, -1800}, {SGSTIn, -1800}, {"Om Logistics", 23600}}})
	plant(ago(20), Voucher{Type: "Payment", Narration: "Cash withdrawn for petty expenses", Entries: []Entry{{Cash, -50000}, {Bank, 50000}}})
	plant(ago(18), Voucher{Type: "Payment", Narration: "Cash paid for urgent freight to Hosur", Entries: []Entry{{Freight, -18000}, {Cash, 18000}}})
	plant(ago(12), Voucher{Type: "Payment", Party: "Ganesh Packaging", Narration: "Payment to Ganesh Packaging via RTGS (bill GP-0911)",
		Entries: []Entry{{"Ganesh Packaging", -28400}, {Bank, 28400}}})
	plant(ago(11), Voucher{Type: "Payment", Party: "Ganesh Packaging", Narration: "Payment to Ganesh Packaging via RTGS (bill GP-0911)",
		Entries: []Entry{{"Ganesh Packaging", -28400}, {Bank, 28400}}})
	plant(ago(10), Voucher{Type: "Receipt", Party: "Iyer & Sons", Narration: "Cheque 004512 from Iyer & Sons deposited",
		Entries: []Entry{{Bank, -45000}, {"Iyer & Sons", 45000}}})
	plant(ago(8), Voucher{Type: "Payment", Party: "Iyer & Sons", Narration: "Cheque 004512 from Iyer & Sons returned unpaid (insufficient funds)",
		Entries: []Entry{{"Iyer & Sons", -45000}, {Bank, 45000}}})
	plant(ago(8), Voucher{Type: "Payment", Narration: "Cheque return charges incl GST", Entries: []Entry{{BankChg, -590}, {Bank, 590}}})
	plant(ago(6), Voucher{Type: "Payment", Narration: "Cash purchase of hand tools for the workshop", Entries: []Entry{{Repairs, -12500}, {Cash, 12500}}})
	saleN, recN := 0, 0

	for m := time.Date(from.Year(), from.Month(), 1, 0, 0, 0, 0, time.UTC); !m.After(to); m = m.AddDate(0, 1, 0) {
		days := []int{1, 2}
		if m.AddDate(0, 1, -1).Day() == 31 {
			days = append(days, 31)
		}
		if !educational {
			days = []int{1, 2, 5, 9, 14, 18, 22, 27}
		}
		standard := map[int]bool{}
		for _, d := range days {
			standard[d] = true
		}
		for d := 1; d <= 31; d++ { // planted stories can fall on other days
			if t := time.Date(m.Year(), m.Month(), d, 0, 0, 0, 0, time.UTC); t.Month() == m.Month() && !standard[d] && planted[t.Format("20060102")] != nil {
				days = append(days, d)
			}
		}
		sort.Ints(days)
		for _, d := range days {
			day := time.Date(m.Year(), m.Month(), d, 0, 0, 0, 0, time.UTC)
			if day.Before(from) || day.After(to) {
				continue
			}
			ds := day.Format("20060102")
			seq := 0
			add := func(v Voucher) {
				seq++
				v.Key = fmt.Sprintf("%s-%03d", ds, seq)
				v.Date = ds
				v.Number = next(v.Type)
				v.Bills = billRefs(v, openRefs)
				v.Narration = strings.TrimSpace(v.Narration + " [seed:" + v.Key + "]")
				if !inventory {
					v.Inventory = nil
				}
				p.Vouchers = append(p.Vouchers, v)
			}
			// GST for the previous month is paid on the 18th (2nd in Educational Mode): output tax less input credit.
			if (d == 18 || (educational && d == 2)) && gstBy[day.AddDate(0, -1, 0).Format("200601")] != nil {
				g := gstBy[day.AddDate(0, -1, 0).Format("200601")]
				if net := math.Round((g.outC+g.outS-g.inC-g.inS)*100) / 100; net > 0 {
					add(Voucher{Type: "Payment", Narration: "GST paid for " + day.AddDate(0, -1, 0).Format("January 2006") + " (GSTR-3B)",
						Entries: []Entry{{CGSTOut, -g.outC}, {SGSTOut, -g.outS}, {CGSTIn, g.inC}, {SGSTIn, g.inS}, {Bank, net}}})
				}
			}
			for _, v := range planted[ds] {
				if v.Type == "Purchase" {
					a := acc(day)
					a.inC, a.inS = a.inC+1800, a.inS+1800
				}
				add(v)
			}
			if !standard[d] {
				continue
			}
			for range perDay {
				for range 2 {
					c := Customers[r.Intn(len(Customers))]
					if saleN++; stories && saleN%4 == 0 {
						c = "Gupta Electricals" // the biggest customer: about a third of sales
					}
					it := saleable[r.Intn(len(saleable))]
					if it.Name == "Hydraulic Pump HP-200" && day.Month() > time.July {
						it = saleable[r.Intn(5)] // the pump stops selling after July: slow mover
					}
					qty := math.Max(1, math.Round(r100(15000+float64(r.Intn(220000)))/it.Rate))
					if stock[it.Name] < qty { // replenish before selling, so stock never goes negative
						s := Suppliers[r.Intn(len(Suppliers))]
						buy := it.BuyPrice
						if stories {
							s = itemSupplier[it.Name]
							if s == "Lakshmi Chemicals" && !day.Before(priceUp) {
								buy = math.Round(it.BuyPrice*1.08/10) * 10 // ₹980 -> ₹1,060
							}
						}
						bq := math.Ceil(qty*1.5 - stock[it.Name])
						taxable := bq * buy
						c9, s9 := gst(taxable), gst(taxable)
						add(Voucher{Type: "Purchase", Party: s, Narration: "Material purchased from " + s,
							Entries:   []Entry{{Purchases, -taxable}, {CGSTIn, -c9}, {SGSTIn, -s9}, {s, taxable + c9 + s9}},
							Inventory: []Inv{{it.Name, bq, buy}}})
						stock[it.Name] += bq
						a := acc(day)
						a.inC, a.inS = a.inC+c9, a.inS+s9
					}
					stock[it.Name] -= qty
					taxable := qty * it.Rate
					c9, s9 := gst(taxable), gst(taxable)
					add(Voucher{Type: "Sales", Party: c, Narration: "Goods sold to " + c,
						Entries:   []Entry{{c, -(taxable + c9 + s9)}, {Sales, taxable}, {CGSTOut, c9}, {SGSTOut, s9}},
						Inventory: []Inv{{it.Name, -qty, it.Rate}}})
					a := acc(day)
					a.outC, a.outS = a.outC+c9, a.outS+s9
				}
				for range 2 {
					c, ra := Customers[r.Intn(len(Customers))], r100(20000+float64(r.Intn(240000)))
					if recN++; stories && recN%4 == 0 {
						c = "Gupta Electricals" // pays in step with its share of sales
					}
					if stories && c == "Iyer & Sons" && day.After(iyerSlow) {
						c = "Reddy Agro Foods" // Iyer & Sons has stopped paying
					}
					add(Voucher{Type: "Receipt", Party: c, Narration: "Payment received from " + c + " via NEFT",
						Entries: []Entry{{Bank, -ra}, {c, ra}}})
				}
				s2, pa := Suppliers[r.Intn(len(Suppliers))], r100(15000+float64(r.Intn(160000)))
				if stories { // pay whoever has the oldest unpaid bill, as a real accounts team would
					oldest := ""
					for _, sup := range Suppliers {
						if bills := openRefs[sup]; len(bills) > 0 && (sup != "Om Logistics" || !day.After(omUnpaid)) {
							if oldest == "" || bills[0].Name < openRefs[oldest][0].Name {
								oldest = sup
							}
						}
					}
					if oldest != "" {
						s2, pa = oldest, math.Min(r100(openRefs[oldest][0].Amount+50), 400000) // settle that bill
					}
				}
				if stories && s2 == "Om Logistics" && day.After(omUnpaid) {
					s2 = "Sai Raw Materials" // Om Logistics' freight bill stays unpaid (MSME 45-day rule)
				}
				add(Voucher{Type: "Payment", Party: s2, Narration: "Payment to " + s2 + " via RTGS",
					Entries: []Entry{{s2, -pa}, {Bank, pa}}})
			}
			if d == 1 {
				add(Voucher{Type: "Payment", Narration: "Monthly office rent", Entries: []Entry{{"Office Rent", -45000}, {Bank, 45000}}})
				add(Voucher{Type: "Payment", Narration: "Salaries for previous month", Entries: []Entry{{"Salaries & Wages", -320000}, {Bank, 320000}}})
			}
			if d == 2 {
				e, what := r100(6000+float64(r.Intn(12000))), "Electricity bill"
				if stories && !day.Before(powerUp) {
					e, what = r100(e*2.4+30000), "Electricity bill (new furnace running)"
				}
				add(Voucher{Type: "Payment", Narration: what, Entries: []Entry{{"Electricity Charges", -e}, {Bank, e}}})
			}
		}
	}
	return p
}

func LedgerXML(l Ledger) string {
	extra := ""
	if l.Name == Bank {
		extra += `<OPENINGBALANCE>-2500000.00</OPENINGBALANCE>` // ₹25 lakh debit balance at books beginning
	}
	if l.Name == Capital { // capital = opening bank + opening stock, so opening balances tally
		var stockValue float64
		for _, it := range Items {
			stockValue += it.OpeningQty * it.BuyPrice
		}
		extra += fmt.Sprintf(`<OPENINGBALANCE>%.2f</OPENINGBALANCE>`, 2500000+stockValue)
	}
	if l.Email != "" {
		extra += `<EMAIL>` + tally.Esc(l.Email) + `</EMAIL>`
	}
	return fmt.Sprintf(`<LEDGER NAME="%s" ACTION="Create"><NAME.LIST><NAME>%s</NAME></NAME.LIST><PARENT>%s</PARENT><ISBILLWISEON>No</ISBILLWISEON>%s</LEDGER>`,
		tally.Esc(l.Name), tally.Esc(l.Name), tally.Esc(l.Parent), extra)
}

func StockItemXML(s StockItem) string {
	return fmt.Sprintf(`<STOCKITEM NAME="%s" ACTION="Create"><NAME.LIST><NAME>%s</NAME></NAME.LIST><PARENT>%s</PARENT><BASEUNITS>Nos</BASEUNITS>`+
		`<OPENINGBALANCE>%.0f Nos</OPENINGBALANCE><OPENINGRATE>%.2f/Nos</OPENINGRATE><OPENINGVALUE>-%.2f</OPENINGVALUE></STOCKITEM>`,
		tally.Esc(s.Name), tally.Esc(s.Name), tally.Esc(s.Group), s.OpeningQty, s.BuyPrice, s.OpeningQty*s.BuyPrice)
}

func VoucherXML(v Voucher) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<VOUCHER VCHTYPE="%s" ACTION="Create" OBJVIEW="Accounting Voucher View">`, tally.Esc(v.Type))
	fmt.Fprintf(&b, `<DATE>%s</DATE><EFFECTIVEDATE>%s</EFFECTIVEDATE><VOUCHERTYPENAME>%s</VOUCHERTYPENAME><VOUCHERNUMBER>%s</VOUCHERNUMBER>`,
		v.Date, v.Date, tally.Esc(v.Type), tally.Esc(v.Number))
	if v.Party != "" {
		fmt.Fprintf(&b, `<PARTYLEDGERNAME>%s</PARTYLEDGERNAME>`, tally.Esc(v.Party))
	}
	fmt.Fprintf(&b, `<NARRATION>%s</NARRATION><PERSISTEDVIEW>Accounting Voucher View</PERSISTEDVIEW>`, tally.Esc(v.Narration))
	for _, e := range v.Entries {
		pos := "No"
		if e.Amount < 0 {
			pos = "Yes"
		}
		fmt.Fprintf(&b, `<ALLLEDGERENTRIES.LIST><LEDGERNAME>%s</LEDGERNAME><ISDEEMEDPOSITIVE>%s</ISDEEMEDPOSITIVE><AMOUNT>%.2f</AMOUNT>`,
			tally.Esc(e.Ledger), pos, e.Amount)
		for _, bl := range v.Bills {
			if bl.Ledger == e.Ledger {
				fmt.Fprintf(&b, `<BILLALLOCATIONS.LIST><NAME>%s</NAME><BILLTYPE>%s</BILLTYPE><AMOUNT>%.2f</AMOUNT>`, tally.Esc(bl.Name), bl.Type, bl.Amount)
				if bl.CreditDays > 0 {
					fmt.Fprintf(&b, `<BILLCREDITPERIOD>%d Days</BILLCREDITPERIOD>`, bl.CreditDays)
				}
				b.WriteString(`</BILLALLOCATIONS.LIST>`)
			}
		}
		b.WriteString(`</ALLLEDGERENTRIES.LIST>`)
	}
	for _, i := range v.Inventory { // qty sign: + inward (purchase), - outward (sale)
		fmt.Fprintf(&b, `<ALLINVENTORYENTRIES.LIST><STOCKITEMNAME>%s</STOCKITEMNAME><ACTUALQTY>%.0f Nos</ACTUALQTY><RATE>%.2f/Nos</RATE><AMOUNT>%.2f</AMOUNT></ALLINVENTORYENTRIES.LIST>`,
			tally.Esc(i.Item), i.Qty, i.Rate, -i.Qty*i.Rate)
	}
	b.WriteString(`</VOUCHER>`)
	return b.String()
}

type Report struct{ LedgersCreated, LedgersSkipped, ItemsCreated, VouchersCreated, VouchersSkipped int }

var marker = regexp.MustCompile(`\[seed:([^\]]+)\]`)

// Apply loads the plan into the named company, skipping what is already there.
func Apply(ctx context.Context, c *tally.Client, company string, p Plan, chunk int, log *slog.Logger) (Report, error) {
	var rep Report
	have := map[string]bool{}
	for _, k := range []string{"ledger", "stockitem"} {
		existing, err := c.Export(ctx, company, tally.Kinds[k], []string{"GUID", "NAME"}, "")
		if err != nil {
			return rep, fmt.Errorf("list %s: %w", k, err)
		}
		for _, r := range existing {
			have[k+"|"+strings.ToLower(tally.NameOf(r.Fields))] = true
		}
	}
	var masters strings.Builder
	for _, l := range p.Ledgers {
		if have["ledger|"+strings.ToLower(l.Name)] {
			rep.LedgersSkipped++
			continue
		}
		masters.WriteString(LedgerXML(l))
		rep.LedgersCreated++
	}
	for _, s := range p.Items {
		if !have["stockitem|"+strings.ToLower(s.Name)] {
			masters.WriteString(StockItemXML(s))
			rep.ItemsCreated++
		}
	}
	if masters.Len() > 0 {
		if _, err := c.Import(ctx, company, "All Masters", masters.String()); err != nil {
			return rep, fmt.Errorf("import masters: %w", err)
		}
	}
	log.Info("masters", "ledgers_created", rep.LedgersCreated, "items_created", rep.ItemsCreated, "already_present", rep.LedgersSkipped)

	vchs, err := c.Export(ctx, company, tally.Kinds["voucher"], []string{"GUID", "NARRATION"}, "")
	if err != nil {
		return rep, fmt.Errorf("list vouchers: %w", err)
	}
	done := map[string]bool{}
	for _, v := range vchs {
		if n, _ := v.Fields["narration"].(string); n != "" {
			if m := marker.FindStringSubmatch(n); m != nil {
				done[m[1]] = true
			}
		}
	}
	if chunk < 1 {
		chunk = 50
	}
	var todo []Voucher
	for _, v := range p.Vouchers {
		if done[v.Key] {
			rep.VouchersSkipped++
		} else {
			todo = append(todo, v)
		}
	}
	for i := 0; i < len(todo); i += chunk {
		var b strings.Builder
		end := min(i+chunk, len(todo))
		for _, v := range todo[i:end] {
			b.WriteString(VoucherXML(v))
		}
		res, err := c.Import(ctx, company, "Vouchers", b.String())
		rep.VouchersCreated += int(res.Created)
		if err != nil {
			return rep, fmt.Errorf("import vouchers %d-%d: %w", i, end, err)
		}
		log.Info("vouchers", "imported", rep.VouchersCreated, "of", len(todo))
	}
	return rep, nil
}

// billRefs makes Tally-style bill allocations: sales and purchases raise a
// bill named after the voucher number (30 days credit); receipts and payments
// settle the party's oldest open bills, and any excess stays On Account.
func billRefs(v Voucher, open map[string][]*Bill) []Bill {
	if v.Party == "" {
		return nil
	}
	var amt float64
	for _, e := range v.Entries {
		if e.Ledger == v.Party {
			amt += e.Amount
		}
	}
	if amt == 0 {
		return nil
	}
	switch v.Type {
	case "Sales", "Purchase":
		b := &Bill{Ledger: v.Party, Name: v.Number, Type: "New Ref", Amount: amt, CreditDays: 30}
		open[v.Party] = append(open[v.Party], &Bill{Name: v.Number, Amount: math.Abs(amt)})
		return []Bill{*b}
	case "Receipt", "Payment":
		left, sign := math.Abs(amt), math.Copysign(1, amt)
		var out []Bill
		q := open[v.Party]
		for len(q) > 0 && left > 0.005 {
			take := math.Min(left, q[0].Amount)
			out = append(out, Bill{Ledger: v.Party, Name: q[0].Name, Type: "Agst Ref", Amount: sign * take})
			q[0].Amount -= take
			left -= take
			if q[0].Amount <= 0.005 {
				q = q[1:]
			}
		}
		open[v.Party] = q
		if left > 0.005 {
			out = append(out, Bill{Ledger: v.Party, Name: "", Type: "On Account", Amount: sign * left})
		}
		return out
	}
	return nil
}
