package books

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var months = map[string]time.Month{"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6, "jul": 7, "aug": 8,
	"sep": 9, "oct": 10, "nov": 11, "dec": 12}

var reMonth = regexp.MustCompile(`\b(jan|feb|mar|apr|may|jun|jul|aug|sep|sept|oct|nov|dec)[a-z]*\b`)

// FYStart returns 1 April of the Indian financial year containing t.
func FYStart(t time.Time) time.Time {
	y := t.Year()
	if t.Month() < time.April {
		y--
	}
	return time.Date(y, time.April, 1, 0, 0, 0, 0, time.UTC)
}

func day(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }

// ParsePeriod understands common English and Hinglish phrases. ok=false
// means no period was mentioned (callers default to FY to date).
func ParsePeriod(q string, today time.Time) (Period, bool) {
	q = tamilPeriods.Replace(q) // Tamil and Devanagari phrases -> English, before ASCII normalisation drops them
	q = hindiPeriods.Replace(q)
	q = normalize(q)
	today = day(today)
	monthStart := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	switch {
	case has(q, "today", "aaj", "inniki", "innaikku", "indru", "inaikku"):
		return Period{today, today, "today"}, true
	case has(q, "yesterday", "kal", "nethu", "naethu", "neththu", "netru"):
		y := today.AddDate(0, 0, -1)
		return Period{y, y, "yesterday"}, true
	case has(q, "this week", "is hafte", "indha vaaram", "intha vaaram"):
		s := today.AddDate(0, 0, -int((today.Weekday()+6)%7))
		return Period{s, today, "this week"}, true
	case has(q, "last month", "previous month", "pichle mahine", "pichhle mahine", "last mahine", "pona maasam", "poona maasam", "pona masam", "kadantha maasam", "last maasam"):
		s := monthStart.AddDate(0, -1, 0)
		return Period{s, monthStart.AddDate(0, 0, -1), s.Format("January 2006")}, true
	case has(q, "this month", "is mahine", "current month", "month to date", "mtd", "indha maasam", "intha maasam", "indha masam", "intha masam", "inda maasam"):
		return Period{monthStart, today, "this month"}, true
	case has(q, "last quarter", "pichle quarter"):
		s := quarterStart(today).AddDate(0, -3, 0)
		return Period{s, quarterStart(today).AddDate(0, 0, -1), "last quarter"}, true
	case has(q, "this quarter", "is quarter"):
		return Period{quarterStart(today), today, "this quarter"}, true
	case has(q, "last 3 months", "last three months", "pichle 3 mahine"):
		return Period{monthStart.AddDate(0, -2, 0), today, "last 3 months"}, true
	case has(q, "last 6 months", "last six months"):
		return Period{monthStart.AddDate(0, -5, 0), today, "last 6 months"}, true
	case has(q, "last year", "previous year", "last fy", "pichle saal", "pona varusham", "pona varudam"):
		s := FYStart(today).AddDate(-1, 0, 0)
		return Period{s, FYStart(today).AddDate(0, 0, -1), "FY " + fy(s)}, true
	case has(q, "this year", "this fy", "financial year", "fy", "ytd", "year to date", "is saal", "indha varusham", "intha varusham", "indha varudam"):
		return Period{FYStart(today), today, "FY " + fy(FYStart(today)) + " to date"}, true
	}
	if m := reMonth.FindStringSubmatch(q); m != nil {
		mon := months[m[1][:3]]
		y := today.Year()
		if mon > today.Month() {
			y--
		}
		s := time.Date(y, mon, 1, 0, 0, 0, 0, time.UTC)
		e := s.AddDate(0, 1, -1)
		if e.After(today) {
			e = today
		}
		return Period{s, e, s.Format("January 2006")}, true
	}
	return Period{FYStart(today), today, "FY " + fy(FYStart(today)) + " to date"}, false
}

var hindiPeriods = strings.NewReplacer("इस महीने", " this month ", "इस माह", " this month ", "पिछले महीने", " last month ",
	"पिछला महीना", " last month ", "आज", " today ", "कल", " yesterday ", "इस हफ़्ते", " this week ", "इस हफ्ते", " this week ",
	"इस साल", " this year ", "इस वर्ष", " this year ", "पिछले साल", " last year ", "इस तिमाही", " this quarter ",
	"जनवरी", " jan ", "फ़रवरी", " feb ", "फरवरी", " feb ", "मार्च", " mar ", "अप्रैल", " apr ", "मई", " may ", "जून", " jun ",
	"जुलाई", " jul ", "अगस्त", " aug ", "सितंबर", " sep ", "अक्टूबर", " oct ", "नवंबर", " nov ", "दिसंबर", " dec ")

var tamilPeriods = strings.NewReplacer("இந்த மாதம்", " this month ", "இந்த மாத", " this month ", "கடந்த மாதம்", " last month ",
	"போன மாதம்", " last month ", "இன்று", " today ", "நேற்று", " yesterday ", "இந்த வாரம்", " this week ",
	"இந்த ஆண்டு", " this year ", "இந்த வருடம்", " this year ", "கடந்த ஆண்டு", " last year ", "இந்த காலாண்டு", " this quarter ",
	"ஜனவரி", " jan ", "பிப்ரவரி", " feb ", "மார்ச்", " mar ", "ஏப்ரல்", " apr ", "ஜூன்", " jun ", "ஜூலை", " jul ",
	"ஆகஸ்ட்", " aug ", "செப்டம்பர்", " sep ", "அக்டோபர்", " oct ", "நவம்பர்", " nov ", "டிசம்பர்", " dec ")

func quarterStart(t time.Time) time.Time {
	m := ((int(t.Month())-4+12)%12)/3*3 + 4 // FY quarters start Apr, Jul, Oct, Jan
	y := t.Year()
	if m > 12 {
		m -= 12
	}
	if time.Month(m) > t.Month() {
		y--
	}
	return time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.UTC)
}

func fy(start time.Time) string { return fmt.Sprintf("%d-%02d", start.Year(), (start.Year()+1)%100) }

func has(q string, phrases ...string) bool {
	for _, p := range phrases {
		if strings.Contains(" "+q+" ", " "+p+" ") || (len(p) > 6 && strings.Contains(q, p)) {
			return true
		}
	}
	return false
}

// INR formats with Indian digit grouping: ₹12,34,567.
func INR(v float64) string {
	neg := v < 0
	v = math.Abs(math.Round(v))
	s := strconv.FormatFloat(v, 'f', 0, 64)
	if len(s) > 3 {
		head, tail := s[:len(s)-3], s[len(s)-3:]
		var parts []string
		for len(head) > 2 {
			parts = append([]string{head[len(head)-2:]}, parts...)
			head = head[:len(head)-2]
		}
		if head != "" {
			parts = append([]string{head}, parts...)
		}
		s = strings.Join(parts, ",") + "," + tail
	}
	if neg {
		return "-₹" + s
	}
	return "₹" + s
}

// Lakh renders large amounts the way Indian owners say them: ₹12.3 lakh, ₹1.2 crore.
func Lakh(v float64) string {
	a := math.Abs(v)
	switch {
	case a >= 1e7:
		return fmt.Sprintf("₹%.2f crore", v/1e7)
	case a >= 1e5:
		return fmt.Sprintf("₹%.2f lakh", v/1e5)
	}
	return INR(v)
}
