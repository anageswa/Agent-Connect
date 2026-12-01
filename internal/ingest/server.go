// Package ingest is the cloud endpoint connectors upload to.
//
// Security: mTLS 1.3 only; the device is identified by its certificate's
// SHA-256 fingerprint (pinned in the database, revocable instantly), never by
// anything in the request body. Bodies are size-capped before and after gzip
// (zip-bomb safe), strictly decoded, and validated against the contract.
// Scale: stateless handlers (any number of replicas behind a TCP load
// balancer), per-device token-bucket rate limits, one transaction per batch.
package ingest

import (
	"compress/gzip"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	"agentlayer/internal/proto"
)

const (
	maxCompressed   = 16 << 20
	maxDecompressed = 128 << 20
)

type Server struct {
	Store   *Store
	Log     *slog.Logger
	limiter *limiter
}

func NewServer(st *Store, log *slog.Logger) *Server {
	return &Server{Store: st, Log: log, limiter: newLimiter(5, 20)} // 5 batches/s sustained, burst 20, per device
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/batches", s.handleBatch)
	mux.HandleFunc("GET /v1/commands", s.device(s.handleCommands))
	mux.HandleFunc("POST /v1/commands/{id}/result", s.device(s.handleCommandResult))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok\n") })
	return mux
}

// TLSConfig requires a client certificate signed by the device CA.
func TLSConfig(caFile, certFile, keyFile string) (*tls.Config, error) {
	caPEM, err := os.ReadFile(caFile)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, errors.New("no CA certificates")
	}
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{cert},
		ClientCAs:    pool,
		ClientAuth:   tls.RequireAndVerifyClientCert,
	}, nil
}

func (s *Server) fail(w http.ResponseWriter, code int, msg string, attrs ...any) {
	s.Log.Warn("batch rejected", append([]any{"status", code, "reason", msg}, attrs...)...)
	http.Error(w, msg, code)
}

func (s *Server) handleBatch(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
		s.fail(w, http.StatusUnauthorized, "client certificate required")
		return
	}
	sum := sha256.Sum256(r.TLS.PeerCertificates[0].Raw)
	fp := hex.EncodeToString(sum[:])
	dev, err := s.Store.LookupDevice(r.Context(), fp)
	if errors.Is(err, ErrUnknownDevice) {
		s.fail(w, http.StatusForbidden, "device not registered or revoked", "cert_sha256", fp)
		return
	}
	if err != nil {
		s.Log.Error("device lookup", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if !s.limiter.allow(dev.ID) {
		w.Header().Set("Retry-After", "2")
		s.fail(w, http.StatusTooManyRequests, "rate limited", "device", dev.ID)
		return
	}

	var body io.Reader = http.MaxBytesReader(w, r.Body, maxCompressed)
	if r.Header.Get("Content-Encoding") == "gzip" {
		zr, err := gzip.NewReader(body)
		if err != nil {
			s.fail(w, http.StatusBadRequest, "bad gzip", "device", dev.ID)
			return
		}
		defer zr.Close()
		body = zr
	}
	lr := &io.LimitedReader{R: body, N: maxDecompressed + 1}
	dec := json.NewDecoder(lr)
	dec.DisallowUnknownFields()
	var b proto.Batch
	if err := dec.Decode(&b); err != nil {
		if lr.N <= 0 {
			s.fail(w, http.StatusRequestEntityTooLarge, "batch too large", "device", dev.ID)
			return
		}
		s.fail(w, http.StatusBadRequest, "invalid JSON: "+err.Error(), "device", dev.ID)
		return
	}
	if r.Header.Get("Idempotency-Key") != b.IdempotencyKey {
		s.fail(w, http.StatusBadRequest, "Idempotency-Key header does not match body", "device", dev.ID)
		return
	}
	if err := b.Validate(); err != nil {
		s.fail(w, http.StatusUnprocessableEntity, err.Error(), "device", dev.ID)
		return
	}

	res, err := s.Store.ApplyBatch(r.Context(), dev, b)
	if errors.Is(err, ErrUnsafeDeletion) {
		s.fail(w, http.StatusConflict, err.Error(), "device", dev.ID, "company", b.CompanyGUID)
		return
	}
	if err != nil {
		s.Log.Error("apply batch", "device", dev.ID, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	s.Log.Info("batch applied", "device", dev.ID, "tenant", dev.TenantID, "company", b.CompanyName, "kind", b.Kind,
		"records", len(b.Records), "accepted", res.Accepted, "stale", res.Stale, "tombstoned", res.Tombstoned,
		"duplicate", res.Duplicate, "ms", time.Since(start).Milliseconds())
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

// limiter is a per-key token bucket. In a multi-replica deployment this moves
// to a shared store (e.g. Redis) or the load balancer; per-replica is fine to start.
type limiter struct {
	mu      sync.Mutex
	rate    float64
	burst   float64
	buckets map[string]*bucket
}

type bucket struct {
	tokens float64
	last   time.Time
}

func newLimiter(rate, burst float64) *limiter {
	return &limiter{rate: rate, burst: burst, buckets: map[string]*bucket{}}
}

func (l *limiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	b := l.buckets[key]
	if b == nil {
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	}
	b.tokens = min(l.burst, b.tokens+now.Sub(b.last).Seconds()*l.rate)
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// device authenticates a request by its client certificate (same as batches).
func (s *Server) device(h func(http.ResponseWriter, *http.Request, Device)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
			s.fail(w, http.StatusUnauthorized, "client certificate required")
			return
		}
		sum := sha256.Sum256(r.TLS.PeerCertificates[0].Raw)
		dev, err := s.Store.LookupDevice(r.Context(), hex.EncodeToString(sum[:]))
		if err != nil {
			s.fail(w, http.StatusForbidden, "device not registered or revoked")
			return
		}
		if !s.limiter.allow(dev.ID) {
			s.fail(w, http.StatusTooManyRequests, "rate limited")
			return
		}
		h(w, r, dev)
	}
}

func (s *Server) handleCommands(w http.ResponseWriter, r *http.Request, d Device) {
	cmds, err := s.Store.PendingCommands(r.Context(), d)
	if err != nil {
		s.Log.Error("commands", "err", err)
		http.Error(w, "internal error", 500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(cmds)
}

func (s *Server) handleCommandResult(w http.ResponseWriter, r *http.Request, d Device) {
	var in struct {
		Status string `json:"status"`
		Detail string `json:"detail"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		s.fail(w, http.StatusBadRequest, "bad request")
		return
	}
	if len(in.Detail) > 2000 {
		in.Detail = in.Detail[:2000]
	}
	if err := s.Store.CompleteCommand(r.Context(), d, r.PathValue("id"), in.Status, in.Detail); err != nil {
		s.fail(w, http.StatusConflict, "cannot complete: "+err.Error())
		return
	}
	s.Log.Info("draft completed", "device", d.ID, "draft", r.PathValue("id"), "status", in.Status)
	w.WriteHeader(http.StatusNoContent)
}
