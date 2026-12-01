// Package telemetry sends AI traces to a self-hosted Langfuse (MIT core,
// github.com/langfuse/langfuse) over its OpenTelemetry endpoint
// (POST /api/public/otel/v1/traces, OTLP/HTTP JSON, ingestion version 4).
//
// One trace per question: a root span records which tier answered (cache,
// rules, classifier, agent) and each Claude call is a "generation" child with
// model, tokens and cost. That is the data needed to show cost per answer
// falling over time and to train a router on real traffic.
//
// Privacy: by default no prompt or answer text leaves the server, only
// model, token counts, cost, latency, tier and opaque ids. Set
// LANGFUSE_CAPTURE_CONTENT=1 to include question text (do this only for a
// self-hosted Langfuse inside your own boundary).
//
// Reliability: export is asynchronous and best-effort. A slow or missing
// Langfuse never delays or fails an answer; when the buffer is full, spans
// are dropped and counted.
package telemetry

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Config struct {
	Host, PublicKey, SecretKey string
	CaptureContent             bool
	FlushEvery                 time.Duration
}

// FromEnv reads LANGFUSE_HOST, LANGFUSE_PUBLIC_KEY, LANGFUSE_SECRET_KEY and
// LANGFUSE_CAPTURE_CONTENT. It returns nil (tracing off) unless all three
// connection settings are present.
func FromEnv() *Config {
	c := &Config{Host: strings.TrimRight(os.Getenv("LANGFUSE_HOST"), "/"), PublicKey: os.Getenv("LANGFUSE_PUBLIC_KEY"),
		SecretKey: os.Getenv("LANGFUSE_SECRET_KEY"), CaptureContent: os.Getenv("LANGFUSE_CAPTURE_CONTENT") == "1"}
	if c.Host == "" || c.PublicKey == "" || c.SecretKey == "" {
		return nil
	}
	return c
}

type Tracer struct {
	cfg     Config
	http    *http.Client
	log     *slog.Logger
	ch      chan span
	done    chan struct{}
	wg      sync.WaitGroup
	Dropped atomic.Int64
	Sent    atomic.Int64
	Failed  atomic.Int64
}

var def atomic.Pointer[Tracer]

// Init starts the exporter and makes it the process default. A nil config
// leaves tracing off; every call below is then a no-op.
func Init(cfg *Config, log *slog.Logger) *Tracer {
	if cfg == nil {
		return nil
	}
	if cfg.FlushEvery <= 0 {
		cfg.FlushEvery = 3 * time.Second
	}
	t := &Tracer{cfg: *cfg, http: &http.Client{Timeout: 10 * time.Second}, log: log, ch: make(chan span, 2000), done: make(chan struct{})}
	t.wg.Add(1)
	go t.loop()
	def.Store(t)
	return t
}

// Close flushes what is buffered and stops the exporter.
func (t *Tracer) Close() {
	if t == nil {
		return
	}
	def.CompareAndSwap(t, nil)
	close(t.done)
	t.wg.Wait()
}

type attr struct {
	Key   string         `json:"key"`
	Value map[string]any `json:"value"`
}

func str(k, v string) attr { return attr{k, map[string]any{"stringValue": v}} }
func num(k string, v int64) attr {
	return attr{k, map[string]any{"intValue": strconv.FormatInt(v, 10)}} // OTLP JSON encodes int64 as a string
}

type span struct {
	TraceID      string `json:"traceId"`
	SpanID       string `json:"spanId"`
	ParentSpanID string `json:"parentSpanId,omitempty"`
	Name         string `json:"name"`
	Kind         int    `json:"kind"`
	Start        string `json:"startTimeUnixNano"`
	End          string `json:"endTimeUnixNano"`
	Attributes   []attr `json:"attributes"`
	Status       struct {
		Code    int    `json:"code,omitempty"`
		Message string `json:"message,omitempty"`
	} `json:"status"`
}

func ns(t time.Time) string { return strconv.FormatInt(t.UnixNano(), 10) }

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (t *Tracer) emit(s span) {
	select {
	case t.ch <- s:
	default:
		t.Dropped.Add(1)
	}
}

func (t *Tracer) loop() {
	defer t.wg.Done()
	tick := time.NewTicker(t.cfg.FlushEvery)
	defer tick.Stop()
	var buf []span
	flush := func() {
		if len(buf) == 0 {
			return
		}
		if err := t.send(buf); err != nil {
			t.Failed.Add(int64(len(buf)))
			if t.log != nil {
				t.log.Warn("langfuse export failed; spans dropped", "spans", len(buf), "err", err)
			}
		} else {
			t.Sent.Add(int64(len(buf)))
		}
		buf = buf[:0]
	}
	for {
		select {
		case s := <-t.ch:
			if buf = append(buf, s); len(buf) >= 200 {
				flush()
			}
		case <-tick.C:
			flush()
		case <-t.done:
			for {
				select {
				case s := <-t.ch:
					buf = append(buf, s)
				default:
					flush()
					return
				}
			}
		}
	}
}

func (t *Tracer) send(spans []span) error {
	body := map[string]any{"resourceSpans": []any{map[string]any{
		"resource":   map[string]any{"attributes": []attr{str("service.name", "agentlayer-web")}},
		"scopeSpans": []any{map[string]any{"scope": map[string]any{"name": "agentlayer"}, "spans": spans}},
	}}}
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, t.cfg.Host+"/api/public/otel/v1/traces", bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-langfuse-ingestion-version", "4")
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(t.cfg.PublicKey+":"+t.cfg.SecretKey)))
	resp, err := t.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("langfuse %d: %s", resp.StatusCode, msg)
	}
	return nil
}

// ---------- API used by the assistant ----------

type ctxKey struct{}

// Trace is one question's root span. A nil *Trace is valid and does nothing.
type Trace struct {
	t                  *Tracer
	traceID, spanID    string
	name, tenant, user string
	session, input     string
	start              time.Time
	mu                 sync.Mutex
	generations        int64
	once               sync.Once
}

// Start opens a trace and puts it in the context so Claude calls made with
// that context become its children.
func Start(ctx context.Context, name, tenant, user, session, input string) (context.Context, *Trace) {
	t := def.Load()
	if t == nil {
		return ctx, nil
	}
	tr := &Trace{t: t, traceID: randHex(16), spanID: randHex(8), name: name, tenant: tenant, user: user, session: session, start: time.Now()}
	if t.cfg.CaptureContent {
		tr.input = input
	}
	return context.WithValue(ctx, ctxKey{}, tr), tr
}

func FromContext(ctx context.Context) *Trace {
	tr, _ := ctx.Value(ctxKey{}).(*Trace)
	return tr
}

// End closes the root span with the tier that answered and the total cost.
func (tr *Trace) End(tier string, usd float64, err error) {
	if tr == nil {
		return
	}
	tr.once.Do(func() { tr.end(tier, usd, err) })
}

func (tr *Trace) end(tier string, usd float64, err error) {
	tr.mu.Lock()
	gens := tr.generations
	tr.mu.Unlock()
	s := span{TraceID: tr.traceID, SpanID: tr.spanID, Name: tr.name, Kind: 2, Start: ns(tr.start), End: ns(time.Now())}
	s.Attributes = []attr{
		str("langfuse.observation.type", "chain"),
		str("langfuse.trace.name", tr.name),
		str("langfuse.user.id", tr.user),
		str("langfuse.trace.metadata.tenant", tr.tenant),
		str("langfuse.trace.metadata.tier", tier),
		str("langfuse.observation.metadata.tier", tier),
		str("langfuse.observation.metadata.usd", strconv.FormatFloat(usd, 'f', 6, 64)),
		num("langfuse.observation.metadata.claude_calls", gens),
		attr{"langfuse.trace.tags", map[string]any{"arrayValue": map[string]any{"values": []any{map[string]any{"stringValue": "tier:" + tier}}}}},
	}
	if tr.session != "" {
		s.Attributes = append(s.Attributes, str("langfuse.session.id", tr.session))
	}
	if tr.input != "" {
		in, _ := json.Marshal(tr.input)
		s.Attributes = append(s.Attributes, str("langfuse.observation.input", string(in)))
	}
	if err != nil {
		s.Status.Code, s.Status.Message = 2, err.Error()
	}
	tr.t.emit(s)
}

// Usage is one Claude call's token counts.
type Usage struct {
	Input, Output, CacheRead, CacheWrite int64
}

// Generation records one Claude call. With no trace in ctx it becomes a
// trace of its own (bill reading, drafts), named by name.
func Generation(ctx context.Context, name, model string, start time.Time, u Usage, usd float64, err error) {
	t := def.Load()
	if t == nil {
		return
	}
	tr := FromContext(ctx)
	s := span{SpanID: randHex(8), Name: name, Kind: 3, Start: ns(start), End: ns(time.Now())}
	if tr != nil {
		s.TraceID, s.ParentSpanID = tr.traceID, tr.spanID
		tr.mu.Lock()
		tr.generations++
		tr.mu.Unlock()
	} else {
		s.TraceID = randHex(16)
		s.Attributes = append(s.Attributes, str("langfuse.trace.name", name))
	}
	usage, _ := json.Marshal(map[string]int64{"input": u.Input, "output": u.Output,
		"cache_read_input_tokens": u.CacheRead, "cache_creation_input_tokens": u.CacheWrite})
	cost, _ := json.Marshal(map[string]float64{"total": usd})
	s.Attributes = append(s.Attributes,
		str("langfuse.observation.type", "generation"),
		str("langfuse.observation.model.name", model),
		str("langfuse.observation.usage_details", string(usage)),
		str("langfuse.observation.cost_details", string(cost)),
	)
	if err != nil {
		s.Status.Code, s.Status.Message = 2, err.Error()
		s.Attributes = append(s.Attributes, str("langfuse.observation.level", "ERROR"))
	}
	t.emit(s)
}
