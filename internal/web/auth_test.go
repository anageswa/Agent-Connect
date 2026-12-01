package web

import "testing"

func TestPasswordRoundTrip(t *testing.T) {
	h, err := HashPassword("demo-owner-pass")
	if err != nil {
		t.Fatal(err)
	}
	if !checkPassword("demo-owner-pass", h) {
		t.Fatalf("round trip failed for %s", h)
	}
	if checkPassword("wrong", h) {
		t.Fatal("wrong password accepted")
	}
}
