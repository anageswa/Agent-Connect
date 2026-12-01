package tally

import (
	"testing"
	"unicode/utf16"
)

func TestParseUTF16AndControlChars(t *testing.T) {
	doc := `<?xml version="1.0" encoding="UTF-16"?><ENVELOPE><LEDGER NAME="A&#4;B"><GUID> g-1 </GUID><ALTERID> 7</ALTERID>` +
		"<NARRATION>bad\x01byte</NARRATION></LEDGER></ENVELOPE>"
	u := utf16.Encode([]rune(doc))
	raw := []byte{0xFF, 0xFE}
	for _, v := range u {
		raw = append(raw, byte(v), byte(v>>8))
	}
	root, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	l := root.FindAll("LEDGER")
	if len(l) != 1 {
		t.Fatalf("want 1 ledger, got %d", len(l))
	}
	if g := l[0].ChildText("GUID"); g != "g-1" {
		t.Errorf("guid %q", g)
	}
	if a := atoi(l[0].ChildText("ALTERID")); a != 7 {
		t.Errorf("alterid %d", a)
	}
	if n := l[0].Attr("NAME"); n != "AB" {
		t.Errorf("name %q: control char ref should be stripped", n)
	}
	if n := l[0].ChildText("NARRATION"); n != "badbyte" {
		t.Errorf("narration %q", n)
	}
}

func TestToFieldsAndNameOf(t *testing.T) {
	root, err := Parse([]byte(`<VOUCHER VCHTYPE="Sales"><NAME.LIST><NAME>X</NAME></NAME.LIST><DATE>20260401</DATE>` +
		`<ALLLEDGERENTRIES.LIST><LEDGERNAME>A</LEDGERNAME><AMOUNT>-10.00</AMOUNT></ALLLEDGERENTRIES.LIST>` +
		`<ALLLEDGERENTRIES.LIST><LEDGERNAME>B</LEDGERNAME><AMOUNT>10.00</AMOUNT></ALLLEDGERENTRIES.LIST></VOUCHER>`))
	if err != nil {
		t.Fatal(err)
	}
	f := ToFields(root)
	if f["date"] != "20260401" || f["@vchtype"] != "Sales" {
		t.Errorf("fields %v", f)
	}
	if e, _ := f["allledgerentries.list"].([]any); len(e) != 2 {
		t.Errorf("entries %v", f["allledgerentries.list"])
	}
	if NameOf(f) != "X" {
		t.Errorf("NameOf = %q", NameOf(f))
	}
}

func TestEscapeInRequests(t *testing.T) {
	x := exportCollection(`A&B "Co" <x>`, "Ledger", []string{"GUID"}, "$AlterID > 5")
	if _, err := Parse([]byte(x)); err != nil {
		t.Fatalf("request with special chars is not well-formed XML: %v\n%s", err, x)
	}
}
