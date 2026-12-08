package web

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"agentlayer/internal/books"
)

// A company's region (from its country in Tally) decides currency and tax
// wording. Handlers and reports work in the books' own amounts and say "₹" and
// "GST"; for a UAE company every JSON response passes through Region.Localize
// on the way out, so the user sees AED and VAT.

type regionEntry struct {
	r  books.Region
	at time.Time
}

type regionCache struct {
	mu sync.Mutex
	m  map[string]regionEntry // tenant|company
}

func (s *Server) regionOf(ctx context.Context, tenant, company string) books.Region {
	if company == "" {
		return books.RegionIN
	}
	k := tenant + "|" + company
	s.regions.mu.Lock()
	e, ok := s.regions.m[k]
	s.regions.mu.Unlock()
	if ok && time.Since(e.at) < 5*time.Minute {
		return e.r
	}
	r := books.RegionIN
	_ = s.scoped(ctx, tenant, func(tx pgx.Tx) error { r = books.RegionOf(ctx, tx, company); return nil })
	s.regions.mu.Lock()
	if s.regions.m == nil {
		s.regions.m = map[string]regionEntry{}
	}
	s.regions.m[k] = regionEntry{r, time.Now()}
	s.regions.mu.Unlock()
	return r
}

// requestCompany is the company a request is about: ?company= or the X-Company header the app sends.
func requestCompany(r *http.Request) string {
	if c := r.URL.Query().Get("company"); c != "" {
		return c
	}
	return r.Header.Get("X-Company")
}

// localizing buffers a JSON response so it can be rewritten for the region.
type localizing struct {
	http.ResponseWriter
	buf  bytes.Buffer
	code int
}

func (l *localizing) WriteHeader(code int) { l.code = code }
func (l *localizing) Write(b []byte) (int, error) {
	if !strings.HasPrefix(l.Header().Get("Content-Type"), "application/json") {
		if l.code != 0 {
			l.ResponseWriter.WriteHeader(l.code)
			l.code = 0
		}
		return l.ResponseWriter.Write(b) // files (Excel packs) pass straight through
	}
	return l.buf.Write(b)
}
func (l *localizing) finish(r books.Region) {
	if l.buf.Len() == 0 {
		if l.code != 0 {
			l.ResponseWriter.WriteHeader(l.code)
		}
		return
	}
	out := []byte(r.Localize(l.buf.String()))
	l.Header().Del("Content-Length")
	if l.code != 0 {
		l.ResponseWriter.WriteHeader(l.code)
	}
	_, _ = l.ResponseWriter.Write(out)
}
