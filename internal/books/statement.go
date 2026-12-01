package books

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

// ParseStatement reads a bank statement exported from net banking (CSV or
// XLSX) into lines. It finds the header row by its "Date" column and reads
// either separate withdrawal/deposit columns or a single signed amount.
// Same rules as the browser parser in static/app.js.
func ParseStatement(name string, data []byte) ([]StatementLine, error) {
	var rows [][]string
	if bytes.HasPrefix(data, []byte("PK")) || strings.HasSuffix(strings.ToLower(name), ".xlsx") {
		f, err := excelize.OpenReader(bytes.NewReader(data))
		if err != nil {
			return nil, errors.New("couldn't open the Excel file")
		}
		defer f.Close()
		sheets := f.GetSheetList()
		if len(sheets) == 0 {
			return nil, errors.New("the Excel file has no sheets")
		}
		if rows, err = f.GetRows(sheets[0]); err != nil {
			return nil, err
		}
	} else {
		r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})))
		r.FieldsPerRecord, r.LazyQuotes = -1, true
		var err error
		if rows, err = r.ReadAll(); err != nil {
			return nil, errors.New("couldn't read the CSV file")
		}
	}
	hi := -1
	for i, r := range rows {
		for _, c := range r {
			if strings.Contains(strings.ToLower(c), "date") {
				hi = i
				break
			}
		}
		if hi >= 0 {
			break
		}
	}
	if hi < 0 {
		return nil, errors.New("couldn't find a header row with a Date column")
	}
	h := make([]string, len(rows[hi]))
	for i, c := range rows[hi] {
		h[i] = strings.ToLower(strings.TrimSpace(c))
	}
	col := func(re *regexp.Regexp) int {
		for i, c := range h {
			if re.MatchString(c) {
				return i
			}
		}
		return -1
	}
	d, desc := col(regexp.MustCompile(`date`)), col(regexp.MustCompile(`narration|description|particular|details|remarks`))
	dr, cr, amt := col(regexp.MustCompile(`withdraw|debit|dr\b`)), col(regexp.MustCompile(`deposit|credit|cr\b`)), col(regexp.MustCompile(`^amount`))
	cell := func(r []string, i int) string {
		if i < 0 || i >= len(r) {
			return ""
		}
		return strings.TrimSpace(r[i])
	}
	var out []StatementLine
	for _, r := range rows[hi+1:] {
		date := parseStatementDate(cell(r, d))
		var a float64
		if amt >= 0 && dr < 0 {
			a = money(cell(r, amt))
		} else {
			a = money(cell(r, cr)) - money(cell(r, dr))
		}
		if date == "" || a == 0 {
			continue
		}
		line := StatementLine{Date: date, Desc: cell(r, desc), Amount: a}
		if len(line.Desc) > 300 {
			line.Desc = line.Desc[:300]
		}
		out = append(out, line)
		if len(out) > 3000 {
			return nil, errors.New("statement has more than 3000 lines; split it by month")
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no dated lines with amounts found")
	}
	return out, nil
}

var (
	reISO   = regexp.MustCompile(`^(\d{4})-(\d{1,2})-(\d{1,2})`)
	reDMY   = regexp.MustCompile(`^(\d{1,2})[/\-.](\d{1,2})[/\-.](\d{2,4})`)
	reDMon  = regexp.MustCompile(`^(\d{1,2})[\s\-]([A-Za-z]{3})[a-z]*[\s\-,]+(\d{2,4})`)
	monAbbr = map[string]int{"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6, "jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12}
)

func parseStatementDate(s string) string {
	pad := func(v string) string {
		if len(v) == 1 {
			return "0" + v
		}
		return v
	}
	year := func(y string) string {
		if len(y) == 2 {
			return "20" + y
		}
		return y
	}
	if m := reISO.FindStringSubmatch(s); m != nil {
		return m[1] + "-" + pad(m[2]) + "-" + pad(m[3])
	}
	if m := reDMY.FindStringSubmatch(s); m != nil {
		return year(m[3]) + "-" + pad(m[2]) + "-" + pad(m[1])
	}
	if m := reDMon.FindStringSubmatch(s); m != nil {
		mo := monAbbr[strings.ToLower(m[2])]
		if mo == 0 {
			return ""
		}
		return fmt.Sprintf("%s-%02d-%s", year(m[3]), mo, pad(m[1]))
	}
	return ""
}

var reNotNum = regexp.MustCompile(`[^0-9.\-]`)

func money(s string) float64 {
	v, _ := strconv.ParseFloat(reNotNum.ReplaceAllString(s, ""), 64)
	return v
}
