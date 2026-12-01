package books

import "testing"

func TestParseStatementCSV(t *testing.T) {
	csv := "HDFC BANK\nAccount 123\nDate,Narration,Chq/Ref,Withdrawal Amt.,Deposit Amt.,Closing Balance\n" +
		"01/11/26,NEFT-CR-SHARMA TRADERS,,,\"1,20,000.00\",5\n" +
		"03-Nov-2026,RTGS DR OM LOGISTICS,,12500.00,,4\n" +
		"5/11/2026,\"BANK CHARGES, GST\",,118,,3\n" +
		",opening balance,,,,\n"
	ls, err := ParseStatement("s.csv", []byte(csv))
	if err != nil {
		t.Fatal(err)
	}
	want := []StatementLine{{"2026-11-01", "NEFT-CR-SHARMA TRADERS", 120000}, {"2026-11-03", "RTGS DR OM LOGISTICS", -12500}, {"2026-11-05", "BANK CHARGES, GST", -118}}
	if len(ls) != len(want) {
		t.Fatalf("got %d lines: %+v", len(ls), ls)
	}
	for i := range want {
		if ls[i] != want[i] {
			t.Errorf("line %d: got %+v want %+v", i, ls[i], want[i])
		}
	}
	if _, err := ParseStatement("x.csv", []byte("a,b\n1,2\n")); err == nil {
		t.Fatal("expected an error without a Date column")
	}
}
