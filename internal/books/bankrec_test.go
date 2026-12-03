package books

import (
	"testing"
	"time"
)

func TestClassifyUnmatched(t *testing.T) {
	lines := []StatementLine{
		{"2026-11-27", "CHQ DEP-IYER AND SONS-CHQ 004512", 45000},                    // 0 deposit, not in Tally
		{"2026-11-29", "CHQ RETURN-IYER AND SONS-004512-FUNDS INSUFFICIENT", -45000}, // 1 its return
		{"2026-11-29", "CHQ RETURN CHARGES INCL GST", -590},                          // 2 charges, not a bounce
		{"2026-12-01", "RTGS DR-GANESH PACKAGING-Pay0096", -28400},                   // 3 in Tally
		{"2026-12-02", "RTGS DR-GANESH PACKAGING-Pay0096", -28400},                   // 4 paid again
		{"2026-12-01", "UPI CR-XXXXXX2345@UPI-R KUMAR", 15000},                       // 5 unknown
		{"2026-12-01", "NEFT CR-SHARMA TRADERS-DEC ADV", 120000},                     // 6 known party
		{"2026-11-20", "NEFT CR-KHAN HARDWARE", 30000},                               // 7 in Tally
		{"2026-11-22", "CHQ RTN-KHAN HARDWARE-UNPAID", -30000},                       // 8 its receipt is in Tally
		{"2026-11-25", "RTGS DR-OM LOGISTICS", -9000},                                // 9 ordinary payment
		{"2026-11-28", "RTGS DR-LAKSHMI CHEMICALS", -9000},                           // 10 same amount, other party
	}
	dates := make([]time.Time, len(lines))
	for i, l := range lines {
		dates[i], _ = time.Parse("2006-01-02", l.Date)
	}
	done := make([]bool, len(lines))
	done[3], done[7] = true, true
	party := map[int]string{0: "Iyer & Sons", 1: "Iyer & Sons", 3: "Ganesh Packaging", 4: "Ganesh Packaging", 6: "Sharma Traders",
		7: "Khan Hardware", 8: "Khan Hardware", 9: "Om Logistics", 10: "Lakshmi Chemicals"}
	kind, rel := classifyUnmatched(lines, dates, done, func(i int) string { return party[i] })
	want := map[int]string{0: "bounce", 1: "bounce", 2: "charges", 4: "duplicate", 5: "unknown_in", 6: "missing", 8: "bounce_reverse", 9: "missing", 10: "missing"}
	for i, w := range want {
		if kind[i] != w {
			t.Errorf("line %d %q: kind %q, want %q", i, lines[i].Desc, kind[i], w)
		}
	}
	if rel[4] != "2026-12-01" || rel[1] != "2026-11-27" || rel[0] != "2026-11-29" || rel[8] != "2026-11-20" {
		t.Errorf("related dates %q", rel)
	}
}
