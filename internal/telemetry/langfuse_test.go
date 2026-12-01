package telemetry

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type capture struct {
	mu     sync.Mutex
	bodies [][]byte
	hdr    http.Header
}

func (c *capture) handler(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	c.mu.Lock()
	c.bodies, c.hdr = append(c.bodies, b), r.Header.Clone()
	c.mu.Unlock()
	if r.URL.Path != "/api/public/otel/v1/traces" {
		w.WriteHeader(404)
	}
}

func spansOf(t *testing.T, bodies [][]byte) []map[string]any {
	var out []map[string]any
	for _, b := range bodies {
		var p struct {
			ResourceSpans []struct {
				ScopeSpans []struct{ Spans []map[string]any }
			}
		}
		if err := json.Unmarshal(b, &p); err != nil {
			t.Fatal(err)
		}
		for _, rs := range p.ResourceSpans {
			for _, ss := range rs.ScopeSpans {
				out = append(out, ss.Spans...)
			}
		}
	}
	return out
}

func attrOf(s map[string]any, key string) (string, bool) {
	for _, a := range s["attributes"].([]any) {
		m := a.(map[string]any)
		if m["key"] == key {
			v := m["value"].(map[string]any)
			for _, k := range []string{"stringValue", "intValue"} {
				if x, ok := v[k].(string); ok {
					return x, true
				}
			}
			return "", true
		}
	}
	return "", false
}

func run(t *testing.T, withContent bool) (*capture, []map[string]any) {
	c := &capture{}
	srv := httptest.NewServer(http.HandlerFunc(c.handler))
	defer srv.Close()
	tr := Init(&Config{Host: srv.URL, PublicKey: "pk-lf-test", SecretKey: "sk-lf-test", CaptureContent: withContent, FlushEvery: time.Hour}, nil)
	ctx, root := Start(context.Background(), "ask", "tenant-1", "user-1", "", "Sharma Traders owes how much?")
	Generation(ctx, "claude", "claude-haiku-5-5", time.Now(), Usage{Input: 120, Output: 30, CacheRead: 900}, 0.0002, nil)
	Generation(ctx, "claude", "claude-opus-5-5", time.Now(), Usage{}, 0, errors.New("overloaded"))
	root.End("agent", 0.0312, nil)
	root.End("cache", 0, nil) // second End is ignored
	Generation(context.Background(), "bill-read", "claude-opus-5-5", time.Now(), Usage{Input: 1500, Output: 200}, 0.01, nil)
	tr.Close() // flushes
	return c, spansOf(t, c.bodies)
}

func TestExportShapeAndLinks(t *testing.T) {
	c, spans := run(t, false)
	if len(spans) != 4 {
		t.Fatalf("want 4 spans (root, 2 generations, standalone), got %d", len(spans))
	}
	if got := c.hdr.Get("x-langfuse-ingestion-version"); got != "4" {
		t.Fatalf("ingestion version header %q", got)
	}
	if got := c.hdr.Get("Authorization"); got != "Basic "+base64.StdEncoding.EncodeToString([]byte("pk-lf-test:sk-lf-test")) {
		t.Fatalf("auth header %q", got)
	}
	var root map[string]any
	for _, s := range spans {
		if s["name"] == "ask" {
			root = s
		}
	}
	if root == nil {
		t.Fatal("no root span")
	}
	if v, _ := attrOf(root, "langfuse.trace.metadata.tier"); v != "agent" {
		t.Fatalf("tier %q (second End must be ignored)", v)
	}
	if v, _ := attrOf(root, "langfuse.observation.metadata.claude_calls"); v != "2" {
		t.Fatalf("claude_calls %q", v)
	}
	children, errs := 0, 0
	for _, s := range spans {
		if s["parentSpanId"] == root["spanId"] {
			children++
			if s["traceId"] != root["traceId"] {
				t.Fatal("child in a different trace")
			}
			if lv, _ := attrOf(s, "langfuse.observation.level"); lv == "ERROR" {
				errs++
			}
		}
		if s["name"] == "bill-read" {
			if s["traceId"] == root["traceId"] || s["parentSpanId"] != nil {
				t.Fatal("standalone generation should be its own trace")
			}
			u, _ := attrOf(s, "langfuse.observation.usage_details")
			if !strings.Contains(u, `"input":1500`) {
				t.Fatalf("usage %s", u)
			}
		}
	}
	if children != 2 || errs != 1 {
		t.Fatalf("children=%d errors=%d", children, errs)
	}
	for _, b := range c.bodies {
		if strings.Contains(string(b), "Sharma") {
			t.Fatal("question text exported although content capture is off")
		}
	}
}

func TestContentCaptureOptIn(t *testing.T) {
	c, _ := run(t, true)
	found := false
	for _, b := range c.bodies {
		found = found || strings.Contains(string(b), "Sharma Traders owes how much?")
	}
	if !found {
		t.Fatal("question text missing with capture on")
	}
}

func TestOffIsNoop(t *testing.T) {
	ctx, tr := Start(context.Background(), "ask", "t", "u", "", "q")
	if tr != nil || FromContext(ctx) != nil {
		t.Fatal("tracing should be off without Init")
	}
	tr.End("rules", 0, nil)                                     // nil-safe
	Generation(ctx, "claude", "m", time.Now(), Usage{}, 0, nil) // no panic
	if Init(nil, nil) != nil {
		t.Fatal("nil config must leave tracing off")
	}
}
