// mocktally imitates TallyPrime's XML server for development without Windows.
package main

import (
	"flag"
	"log"
	"net/http"
	"strings"
	"time"

	"agentlayer/internal/mocktally"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:9000", "listen address (loopback, like a real Tally PC should be)")
	companies := flag.String("companies", "Agent Demo Pvt Ltd", "comma-separated company names")
	booksFrom := flag.String("books-from", "20260401", "books beginning date YYYYMMDD")
	educational := flag.Bool("educational", true, "enforce Educational Mode date rule (1st, 2nd, 31st)")
	utf16 := flag.Bool("utf16", false, "reply in UTF-16LE")
	flag.Parse()
	s := mocktally.New(strings.Split(*companies, ","), *booksFrom)
	s.Educational, s.UTF16 = *educational, *utf16
	log.Printf("mock Tally on http://%s companies=%q educational=%v utf16=%v", *addr, *companies, *educational, *utf16)
	srv := &http.Server{Addr: *addr, Handler: s, ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
