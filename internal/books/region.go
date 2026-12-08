package books

import (
	"context"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Region is a company's country rules: currency, tax and the checks that
// apply. It comes from the country set on the company in Tally.
type Region struct {
	Code     string // IN | AE
	Currency string // ISO code
	Tax      string // GST | VAT
	TaxID    string // GSTIN | TRN
}

var (
	RegionIN = Region{Code: "IN", Currency: "INR", Tax: "GST", TaxID: "GSTIN"}
	RegionAE = Region{Code: "AE", Currency: "AED", Tax: "VAT", TaxID: "TRN"}
)

// India reports whether Indian tax rules (GST, MSME 45 days, the ₹10,000 cash limit) apply.
func (r Region) India() bool { return r.Code != "AE" }

// RegionCode maps Tally's company country to a region code; unknown or empty is India.
func RegionCode(country string) string {
	switch strings.ToLower(strings.TrimSpace(country)) {
	case "united arab emirates", "uae", "u.a.e.", "ae":
		return "AE"
	}
	return "IN"
}

// RegionByCode returns the Region for a code, India by default.
func RegionByCode(code string) Region {
	if code == "AE" {
		return RegionAE
	}
	return RegionIN
}

// RegionOf looks up a company's region (inside the tenant-scoped transaction).
func RegionOf(ctx context.Context, tx pgx.Tx, company string) Region {
	var code string
	_ = tx.QueryRow(ctx, `SELECT region FROM app.companies WHERE guid = $1`, company).Scan(&code)
	return RegionByCode(code)
}

var (
	reLakhAmt  = regexp.MustCompile(`(-?)₹\s?(\d+(?:\.\d+)?) (lakh|crore)`)
	reRupee    = regexp.MustCompile(`(-?)₹\s?(\d[\d,]*(?:\.\d+)?)`)
	reTaxWords = strings.NewReplacer("GSTR-3B", "VAT return", "GSTR-2B", "purchase VAT records", "GSTIN", "TRN", "CGST", "VAT", "SGST", "VAT", "IGST", "VAT", "GST", "VAT",
		"روبية", "درهم", "रुपये", "दिरहम")
)

// Localize rewrites text built in rupees and GST terms for the region. For India
// it returns s unchanged. For the UAE, amounts become dirhams with Western digit
// grouping (₹12,34,567 -> AED 1,234,567, ₹1.2 lakh -> AED 120,000) and GST terms
// become VAT ones. Every amount in the books is already in the company's own
// currency; only the symbol and grouping were Indian.
func (r Region) Localize(s string) string {
	if r.India() || s == "" {
		return s
	}
	s = reLakhAmt.ReplaceAllStringFunc(s, func(m string) string {
		p := reLakhAmt.FindStringSubmatch(m)
		v, _ := strconv.ParseFloat(p[2], 64)
		if p[3] == "crore" {
			v *= 1e7
		} else {
			v *= 1e5
		}
		return p[1] + "AED " + groupWestern(strconv.FormatFloat(math.Round(v), 'f', 0, 64))
	})
	s = reRupee.ReplaceAllStringFunc(s, func(m string) string {
		p := reRupee.FindStringSubmatch(m)
		num, frac, _ := strings.Cut(strings.ReplaceAll(p[2], ",", ""), ".")
		out := groupWestern(num)
		if frac != "" {
			out += "." + frac
		}
		return p[1] + "AED " + out
	})
	s = strings.ReplaceAll(strings.ReplaceAll(s, "(₹)", "(AED)"), "₹", "AED ")
	return reTaxWords.Replace(s)
}

// Money formats an amount for the region, like INR does for India.
func (r Region) Money(v float64) string { return r.Localize(INR(v)) }

func groupWestern(digits string) string {
	if len(digits) <= 3 {
		return digits
	}
	var b strings.Builder
	pre := len(digits) % 3
	if pre > 0 {
		b.WriteString(digits[:pre])
	}
	for i := pre; i < len(digits); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(digits[i : i+3])
	}
	return b.String()
}
