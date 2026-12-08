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

type Ledger struct {
	Name, Parent, Email string
	Opening             float64 `json:"-"` // Tally sign: negative = debit; 0 = none
}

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

// Profile is a demo company's country: its ledgers, parties, amounts and tax.
// The planted "stories" (a bounced cheque, a double payment, a price rise...)
// are the same everywhere; only the names and amounts change.
type Profile struct {
	Bank, Sales, Purchases, Capital, Cash, Freight, BankChg, Repairs, Suspense string
	TaxOut, TaxIn                                                              []string // output and input tax ledgers, one per rate component
	TaxRate                                                                    float64  // per ledger: 0.09 (CGST, SGST) or 0.05 (VAT)
	Customers, Suppliers, Expenses                                             []string
	Items                                                                      []StockItem
	ItemSupplier                                                               map[string]string
	Scale                                                                      float64 // amounts relative to the India demo (1 = rupees as written)
	Rent, Salaries                                                             float64 // monthly, in local currency
	Quarterly                                                                  bool    // tax paid quarterly (UAE VAT) rather than monthly (GST)
	Electricity                                                                string  // expense ledger for the power bill
	Transfer, TransferIn                                                       string  // narration for outgoing and incoming bank transfers
	BigCustomer, SlowCustomer, StandInCustomer                                 string  // biggest customer; the one who bounces a cheque and stops paying; who pays instead
	FreightSupplier, TwiceSupplier, PriceSupplier, StandInSupplier             string  // unpaid freight; paid twice; raises prices; who is paid instead
	FreightTrip, CashFreightTrip, TaxName                                      string
}

// India is the original demo company: Chennai, rupees, 18% GST split CGST + SGST.
var India = Profile{
	Bank: "HDFC Bank Current A/c", Sales: "Sales - Domestic", Purchases: "Purchases - Raw Material", Capital: "Owner's Capital", Cash: "Cash",
	Freight: "Freight Inward", BankChg: "Bank Charges", Repairs: "Repairs & Maintenance", Suspense: "Suspense A/c",
	TaxOut: []string{"Output CGST 9%", "Output SGST 9%"}, TaxIn: []string{"Input CGST 9%", "Input SGST 9%"}, TaxRate: 0.09,
	Customers: []string{"Sharma Traders", "Gupta Electricals", "Patel Textiles", "Reddy Agro Foods",
		"Iyer & Sons", "Khan Hardware", "Mehta Pharma Distributors", "Singh Auto Parts"},
	Suppliers: []string{"Bharat Steel Supplies", "Ganesh Packaging", "Lakshmi Chemicals", "Om Logistics", "Sai Raw Materials"},
	Expenses:  []string{"Office Rent", "Electricity Charges", "Salaries & Wages", "Telephone & Internet"},
	Items: []StockItem{
		{"Steel Brackets 40mm", "Hardware", 400, 180, 120},
		{"PVC Conduit 25mm", "Electrical", 800, 95, 60},
		{"Copper Wire 2.5sqmm (90m)", "Electrical", 150, 2400, 1750},
		{"Industrial Adhesive 5L", "Chemicals", 120, 1450, 980},
		{"Corrugated Box 18x12", "Packaging", 2000, 32, 19},
		{"Hydraulic Pump HP-200", "Machinery", 12, 38500, 29000}, // slow mover
		{"Cast Iron Valve 2in", "Machinery", 60, 2600, 1900},     // never sold: dead stock
	},
	// Who each item is usually bought from, so supplier price trends are visible.
	ItemSupplier: map[string]string{"Steel Brackets 40mm": "Bharat Steel Supplies", "PVC Conduit 25mm": "Sai Raw Materials",
		"Copper Wire 2.5sqmm (90m)": "Sai Raw Materials", "Industrial Adhesive 5L": "Lakshmi Chemicals", "Corrugated Box 18x12": "Ganesh Packaging",
		"Hydraulic Pump HP-200": "Bharat Steel Supplies", "Cast Iron Valve 2in": "Bharat Steel Supplies"},
	Scale: 1, Rent: 45000, Salaries: 320000, Electricity: "Electricity Charges", Transfer: "RTGS", TransferIn: "NEFT",
	BigCustomer: "Gupta Electricals", SlowCustomer: "Iyer & Sons", StandInCustomer: "Reddy Agro Foods",
	FreightSupplier: "Om Logistics", TwiceSupplier: "Ganesh Packaging", PriceSupplier: "Lakshmi Chemicals", StandInSupplier: "Sai Raw Materials",
	FreightTrip: "Chennai - Coimbatore", CashFreightTrip: "Hosur", TaxName: "GST",
}

// UAE is a Dubai trading company: dirhams, 5% VAT in one ledger, VAT returns
// filed quarterly. All names are fictitious.
var UAE = Profile{
	Bank: "Emirates NBD Current A/c", Sales: "Sales - Local", Purchases: "Purchases - Trading Goods", Capital: "Owner's Capital", Cash: "Cash",
	Freight: "Freight Inward", BankChg: "Bank Charges", Repairs: "Repairs & Maintenance", Suspense: "Suspense A/c",
	TaxOut: []string{"Output VAT 5%"}, TaxIn: []string{"Input VAT 5%"}, TaxRate: 0.05,
	Customers: []string{"Falcon Building Systems", "Marina Electromech", "Corniche Interiors", "Oasis Facilities Management",
		"Palm Engineering Works", "Jebel Steel Fabrication", "Saif Al Hamad Trading", "Creek Auto Parts"},
	Suppliers: []string{"Gulf Steel Supplies", "Desert Rose Packaging", "Al Waha Chemicals", "Khaleej Logistics", "Al Reem Raw Materials"},
	Expenses:  []string{"Office Rent", "DEWA Charges", "Salaries & Wages", "Telephone & Internet"},
	Items: []StockItem{
		{"Steel Brackets 40mm", "Hardware", 400, 18, 12},
		{"PVC Conduit 25mm", "Electrical", 800, 9.5, 6},
		{"Copper Wire 2.5sqmm (90m)", "Electrical", 150, 240, 175},
		{"Industrial Adhesive 5L", "Chemicals", 120, 145, 98},
		{"Corrugated Box 18x12", "Packaging", 2000, 3.2, 1.9},
		{"Hydraulic Pump HP-200", "Machinery", 12, 3850, 2900},
		{"Cast Iron Valve 2in", "Machinery", 60, 260, 190},
	},
	ItemSupplier: map[string]string{"Steel Brackets 40mm": "Gulf Steel Supplies", "PVC Conduit 25mm": "Al Reem Raw Materials",
		"Copper Wire 2.5sqmm (90m)": "Al Reem Raw Materials", "Industrial Adhesive 5L": "Al Waha Chemicals", "Corrugated Box 18x12": "Desert Rose Packaging",
		"Hydraulic Pump HP-200": "Gulf Steel Supplies", "Cast Iron Valve 2in": "Gulf Steel Supplies"},
	Scale: 0.1, Rent: 5000, Salaries: 28000, Quarterly: true, Electricity: "DEWA Charges", Transfer: "bank transfer", TransferIn: "bank transfer",
	BigCustomer: "Falcon Building Systems", SlowCustomer: "Corniche Interiors", StandInCustomer: "Oasis Facilities Management",
	FreightSupplier: "Khaleej Logistics", TwiceSupplier: "Desert Rose Packaging", PriceSupplier: "Al Waha Chemicals", StandInSupplier: "Al Reem Raw Materials",
	FreightTrip: "Jebel Ali - Abu Dhabi", CashFreightTrip: "Sharjah", TaxName: "VAT",
}

// Profiles by the name agentctl seed -profile takes.
var Profiles = map[string]Profile{"india": India, "uae": UAE}

// The India profile's names, kept for callers that refer to them directly.
var (
	Bank, Sales, Purchases = India.Bank, India.Sales, India.Purchases
	Customers, Suppliers   = India.Customers, India.Suppliers
	Expenses, Items        = India.Expenses, India.Items
)

func email(name string) string {
	n := strings.ToLower(strings.NewReplacer(" & ", "", " ", "", ".", "").Replace(name))
	return "accounts@" + n + ".example"
}

// Generate builds the India demo plan; see GenerateFor.
func Generate(from, to time.Time, educational bool, perDay int, seed int64, inventory bool) Plan {
	return GenerateFor(India, from, to, educational, perDay, seed, inventory)
}

// GenerateFor builds a deterministic plan for a country profile between from
// and to (inclusive). educational=true keeps dates on the 1st, 2nd and 31st
// (TallyPrime Educational Mode). inventory=true adds stock items and item lines.
func GenerateFor(pf Profile, from, to time.Time, educational bool, perDay int, seed int64, inventory bool) Plan {
	r := rand.New(rand.NewSource(seed))
	var p Plan
	for _, c := range pf.Customers {
		p.Ledgers = append(p.Ledgers, Ledger{c, "Sundry Debtors", email(c), 0})
	}
	for _, s := range pf.Suppliers {
		p.Ledgers = append(p.Ledgers, Ledger{s, "Sundry Creditors", email(s), 0})
	}
	for _, e := range pf.Expenses {
		p.Ledgers = append(p.Ledgers, Ledger{e, "Indirect Expenses", "", 0})
	}
	// Opening balances tally: capital = opening bank (₹25 lakh, or AED 250,000) + opening stock at cost.
	openBank, stockValue := 2500000*pf.Scale, 0.0
	for _, it := range pf.Items {
		stockValue += it.OpeningQty * it.BuyPrice
	}
	p.Ledgers = append(p.Ledgers, Ledger{pf.Bank, "Bank Accounts", "", -openBank}, Ledger{pf.Sales, "Sales Accounts", "", 0}, Ledger{pf.Purchases, "Purchase Accounts", "", 0})
	for _, t := range append(append([]string{}, pf.TaxOut...), pf.TaxIn...) {
		p.Ledgers = append(p.Ledgers, Ledger{t, "Duties & Taxes", "", 0})
	}
	p.Ledgers = append(p.Ledgers, Ledger{pf.Capital, "Capital Account", "", openBank + stockValue}, Ledger{pf.Freight, "Direct Expenses", "", 0}, // "Cash" is built into Tally
		Ledger{pf.BankChg, "Indirect Expenses", "", 0}, Ledger{pf.Repairs, "Indirect Expenses", "", 0}, Ledger{pf.Suspense, "Suspense A/c", "", 0})
	if inventory {
		p.Items = pf.Items
	}
	if perDay < 1 {
		perDay = 1
	}
	Bank, Cash, Freight, BankChg, Repairs := pf.Bank, pf.Cash, pf.Freight, pf.BankChg, pf.Repairs
	Customers, Suppliers := pf.Customers, pf.Suppliers
	num := map[string]int{}
	next := func(t string) string { num[t]++; return fmt.Sprintf("%s/%04d", t[:3], num[t]) }
	r100 := func(v float64) float64 { return math.Round(v/100) * 100 }
	// amt scales a rupee amount from the India demo into this profile's currency.
	amt := func(v float64) float64 {
		if pf.Scale == 1 {
			return v
		}
		return math.Round(v*pf.Scale/10) * 10
	}
	rnd := func(v float64) float64 { // a rounded random ticket size
		if pf.Scale == 1 {
			return r100(v)
		}
		return amt(v)
	}
	tax := func(v float64) float64 { return math.Round(v*pf.TaxRate*100) / 100 }
	// taxEntries returns the tax lines on v and v plus tax, added in ledger order
	// (the order matters for floating-point totals).
	taxEntries := func(ledgers []string, v float64, sign float64) ([]Entry, float64) {
		var es []Entry
		total := v
		for _, l := range ledgers {
			t := tax(v)
			es = append(es, Entry{l, sign * t})
			total += t
		}
		return es, total
	}

	saleable := pf.Items[:6] // the last item is never sold
	stock := map[string]float64{}
	for _, it := range pf.Items {
		stock[it.Name] = it.OpeningQty
	}
	type taxAcc struct{ out, in []float64 } // per ledger, in TaxOut / TaxIn order
	taxBy := map[string]*taxAcc{}           // by period: YYYYMM, or YYYY-Qn when quarterly
	openRefs := map[string][]*Bill{}        // party -> bills not yet fully settled
	period := func(t time.Time) string {
		if pf.Quarterly {
			return fmt.Sprintf("%d-Q%d", t.Year(), (int(t.Month())-1)/3+1)
		}
		return t.Format("200601")
	}
	acc := func(t time.Time) *taxAcc {
		k := period(t)
		if taxBy[k] == nil {
			taxBy[k] = &taxAcc{out: make([]float64, len(pf.TaxOut)), in: make([]float64, len(pf.TaxIn))}
		}
		return taxBy[k]
	}
	// Stories for the demo to find, dated relative to the last day so they stay
	// current (full mode only; Educational Mode keeps its fixed dates). None of
	// them draws from r, so the rest of the books are unchanged.
	stories := !educational
	ago := func(n int) time.Time { return to.AddDate(0, 0, -n) }
	thisMonth := time.Date(to.Year(), to.Month(), 1, 0, 0, 0, 0, time.UTC)
	priceUp := thisMonth.AddDate(0, -2, 0)      // the adhesive supplier puts prices up 8% from here
	powerUp := thisMonth.AddDate(0, -2, 0)      // a new furnace: electricity more than doubles
	slowFrom, freightUnpaid := ago(75), ago(55) // the slow customer stops paying; the freight bill isn't paid
	planted := map[string][]Voucher{}           // YYYYMMDD -> vouchers
	plant := func(t time.Time, v Voucher) {
		if stories && !t.Before(from) && !t.After(to) {
			planted[t.Format("20060102")] = append(planted[t.Format("20060102")], v)
		}
	}
	freight := amt(20000)
	ftax, ftotal := taxEntries(pf.TaxIn, freight, -1)
	plant(ago(52), Voucher{Type: "Purchase", Party: pf.FreightSupplier, Narration: fmt.Sprintf("Freight bill %s (%s, 3 trips)", map[bool]string{true: "OL/TN/7320", false: "KL/DXB/7320"}[pf.Scale == 1], pf.FreightTrip),
		Entries: append(append([]Entry{{Freight, -freight}}, ftax...), Entry{pf.FreightSupplier, ftotal})})
	plant(ago(20), Voucher{Type: "Payment", Narration: "Cash withdrawn for petty expenses", Entries: []Entry{{Cash, -amt(50000)}, {Bank, amt(50000)}}})
	plant(ago(18), Voucher{Type: "Payment", Narration: "Cash paid for urgent freight to " + pf.CashFreightTrip, Entries: []Entry{{Freight, -amt(18000)}, {Cash, amt(18000)}}})
	twice, twiceBill := amt(28400), map[bool]string{true: "GP-0911", false: "DRP-0911"}[pf.Scale == 1]
	plant(ago(12), Voucher{Type: "Payment", Party: pf.TwiceSupplier, Narration: "Payment to " + pf.TwiceSupplier + " via " + pf.Transfer + " (bill " + twiceBill + ")",
		Entries: []Entry{{pf.TwiceSupplier, -twice}, {Bank, twice}}})
	plant(ago(11), Voucher{Type: "Payment", Party: pf.TwiceSupplier, Narration: "Payment to " + pf.TwiceSupplier + " via " + pf.Transfer + " (bill " + twiceBill + ")",
		Entries: []Entry{{pf.TwiceSupplier, -twice}, {Bank, twice}}})
	bounce := amt(45000)
	plant(ago(10), Voucher{Type: "Receipt", Party: pf.SlowCustomer, Narration: "Cheque 004512 from " + pf.SlowCustomer + " deposited",
		Entries: []Entry{{Bank, -bounce}, {pf.SlowCustomer, bounce}}})
	plant(ago(8), Voucher{Type: "Payment", Party: pf.SlowCustomer, Narration: "Cheque 004512 from " + pf.SlowCustomer + " returned unpaid (insufficient funds)",
		Entries: []Entry{{pf.SlowCustomer, -bounce}, {Bank, bounce}}})
	chg := map[bool]float64{true: 590, false: 52.5}[pf.Scale == 1] // UAE: AED 50 + 5% VAT
	plant(ago(8), Voucher{Type: "Payment", Narration: "Cheque return charges incl " + pf.TaxName, Entries: []Entry{{BankChg, -chg}, {Bank, chg}}})
	plant(ago(6), Voucher{Type: "Payment", Narration: "Cash purchase of hand tools for the workshop", Entries: []Entry{{Repairs, -amt(12500)}, {Cash, amt(12500)}}})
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
			// Tax for the last period: GST for the previous month on the 18th (2nd in Educational Mode);
			// UAE VAT for the previous quarter on the 27th of the month after it ends (due by the 28th).
			due, prev, label := false, "", ""
			if pf.Quarterly {
				if d == 27 && (day.Month()-1)%3 == 0 {
					q := day.AddDate(0, -1, 0)
					due, prev, label = true, period(q), fmt.Sprintf("VAT paid for Q%d %d (VAT return)", (int(q.Month())-1)/3+1, q.Year())
				}
			} else if d == 18 || (educational && d == 2) {
				due, prev, label = true, period(day.AddDate(0, -1, 0)), "GST paid for "+day.AddDate(0, -1, 0).Format("January 2006")+" (GSTR-3B)"
			}
			if g := taxBy[prev]; due && g != nil {
				net := 0.0
				var es []Entry
				for i, l := range pf.TaxOut {
					es, net = append(es, Entry{l, -g.out[i]}), net+g.out[i]
				}
				for i, l := range pf.TaxIn {
					es, net = append(es, Entry{l, g.in[i]}), net-g.in[i]
				}
				if net = math.Round(net*100) / 100; net > 0 {
					add(Voucher{Type: "Payment", Narration: label, Entries: append(es, Entry{Bank, net})})
				}
			}
			for _, v := range planted[ds] {
				if v.Type == "Purchase" {
					a := acc(day)
					for _, e := range v.Entries {
						for i, l := range pf.TaxIn {
							if e.Ledger == l {
								a.in[i] -= e.Amount
							}
						}
					}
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
						c = pf.BigCustomer // the biggest customer: about a third of sales
					}
					it := saleable[r.Intn(len(saleable))]
					if it.Name == "Hydraulic Pump HP-200" && day.Month() > time.July {
						it = saleable[r.Intn(5)] // the pump stops selling after July: slow mover
					}
					qty := math.Max(1, math.Round(rnd(15000+float64(r.Intn(220000)))/it.Rate))
					if stock[it.Name] < qty { // replenish before selling, so stock never goes negative
						s := Suppliers[r.Intn(len(Suppliers))]
						buy := it.BuyPrice
						if stories {
							s = pf.ItemSupplier[it.Name]
							if s == pf.PriceSupplier && !day.Before(priceUp) {
								buy = math.Round(it.BuyPrice*1.08/10*float64(pf.scaleDiv())) * 10 / float64(pf.scaleDiv()) // ₹980 -> ₹1,060; AED 98 -> AED 106
							}
						}
						bq := math.Ceil(qty*1.5 - stock[it.Name])
						taxable := bq * buy
						te, tt := taxEntries(pf.TaxIn, taxable, -1)
						add(Voucher{Type: "Purchase", Party: s, Narration: "Material purchased from " + s,
							Entries:   append(append([]Entry{{pf.Purchases, -taxable}}, te...), Entry{s, tt}),
							Inventory: []Inv{{it.Name, bq, buy}}})
						stock[it.Name] += bq
						a := acc(day)
						for i := range pf.TaxIn {
							a.in[i] += tax(taxable)
						}
					}
					stock[it.Name] -= qty
					taxable := qty * it.Rate
					te, tt := taxEntries(pf.TaxOut, taxable, 1)
					add(Voucher{Type: "Sales", Party: c, Narration: "Goods sold to " + c,
						Entries:   append([]Entry{{c, -tt}, {pf.Sales, taxable}}, te...),
						Inventory: []Inv{{it.Name, -qty, it.Rate}}})
					a := acc(day)
					for i := range pf.TaxOut {
						a.out[i] += tax(taxable)
					}
				}
				for range 2 {
					c, ra := Customers[r.Intn(len(Customers))], rnd(20000+float64(r.Intn(240000)))
					if recN++; stories && recN%4 == 0 {
						c = pf.BigCustomer // pays in step with its share of sales
					}
					if stories && c == pf.SlowCustomer && day.After(slowFrom) {
						c = pf.StandInCustomer // the slow customer has stopped paying
					}
					add(Voucher{Type: "Receipt", Party: c, Narration: "Payment received from " + c + " via " + pf.TransferIn,
						Entries: []Entry{{Bank, -ra}, {c, ra}}})
				}
				s2, pa := Suppliers[r.Intn(len(Suppliers))], rnd(15000+float64(r.Intn(160000)))
				if stories { // pay whoever has the oldest unpaid bill, as a real accounts team would
					oldest := ""
					for _, sup := range Suppliers {
						if bills := openRefs[sup]; len(bills) > 0 && (sup != pf.FreightSupplier || !day.After(freightUnpaid)) {
							if oldest == "" || bills[0].Name < openRefs[oldest][0].Name {
								oldest = sup
							}
						}
					}
					if oldest != "" {
						settle := r100(openRefs[oldest][0].Amount + 50) // bill amounts are already in local currency: round, don't rescale
						if pf.Scale != 1 {
							settle = math.Round((openRefs[oldest][0].Amount+5)/10) * 10
						}
						s2, pa = oldest, math.Min(settle, amt(400000)) // settle that bill
					}
				}
				if stories && s2 == pf.FreightSupplier && day.After(freightUnpaid) {
					s2 = pf.StandInSupplier // the freight bill stays unpaid (MSME 45-day rule in India)
				}
				add(Voucher{Type: "Payment", Party: s2, Narration: "Payment to " + s2 + " via " + pf.Transfer,
					Entries: []Entry{{s2, -pa}, {Bank, pa}}})
			}
			if d == 1 {
				add(Voucher{Type: "Payment", Narration: "Monthly office rent", Entries: []Entry{{"Office Rent", -pf.Rent}, {Bank, pf.Rent}}})
				add(Voucher{Type: "Payment", Narration: "Salaries for previous month", Entries: []Entry{{"Salaries & Wages", -pf.Salaries}, {Bank, pf.Salaries}}})
			}
			if d == 2 {
				e, what := rnd(6000+float64(r.Intn(12000))), "Electricity bill"
				if !pf.isIndia() {
					what = "DEWA bill"
				}
				if stories && !day.Before(powerUp) {
					e, what = rnd(e/pf.Scale*2.4+30000), what+" (new furnace running)"
				}
				add(Voucher{Type: "Payment", Narration: what, Entries: []Entry{{pf.Electricity, -e}, {Bank, e}}})
			}
		}
	}
	return p
}

func (pf Profile) isIndia() bool { return pf.Scale == 1 }

// scaleDiv is 1 for rupees and 10 for dirhams: price rounding works on the same digits.
func (pf Profile) scaleDiv() int {
	if pf.Scale == 1 {
		return 1
	}
	return 10
}

func LedgerXML(l Ledger) string {
	extra := ""
	if l.Opening != 0 {
		extra += fmt.Sprintf(`<OPENINGBALANCE>%.2f</OPENINGBALANCE>`, l.Opening)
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
