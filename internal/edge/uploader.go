package edge

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"os"
	"time"

	"agentlayer/internal/proto"
)

// HTTPUploader sends batches to the ingest service over mutual TLS 1.3.
// The connector authenticates with its device certificate and only trusts the
// pinned CA, never the OS trust store, so a hostile proxy can't intercept it.
type HTTPUploader struct {
	BaseURL    string
	Client     *http.Client
	MaxRetries int
	Log        *slog.Logger
}

// PermanentError means retrying won't help (e.g. rejected, revoked device).
type PermanentError struct {
	Status int
	Body   string
}

func (e *PermanentError) Error() string {
	return fmt.Sprintf("ingest rejected batch: HTTP %d: %s", e.Status, e.Body)
}

func NewHTTPUploader(baseURL, caFile, certFile, keyFile string, log *slog.Logger) (*HTTPUploader, error) {
	caPEM, err := os.ReadFile(caFile)
	if err != nil {
		return nil, fmt.Errorf("read CA: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, errors.New("CA file has no certificates")
	}
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("load device cert: %w", err)
	}
	tr := &http.Transport{
		TLSClientConfig:     &tls.Config{RootCAs: pool, Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13},
		MaxIdleConns:        4,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 15 * time.Second,
		Proxy:               http.ProxyFromEnvironment, // corporate proxies work; mTLS still ends at our server
	}
	return &HTTPUploader{BaseURL: baseURL, Client: &http.Client{Transport: tr, Timeout: 2 * time.Minute}, MaxRetries: 6, Log: log}, nil
}

func (u *HTTPUploader) Upload(ctx context.Context, b proto.Batch) (proto.BatchResult, error) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if err := json.NewEncoder(zw).Encode(b); err != nil {
		return proto.BatchResult{}, err
	}
	if err := zw.Close(); err != nil {
		return proto.BatchResult{}, err
	}
	payload := buf.Bytes()
	backoff := time.Second
	for attempt := 0; ; attempt++ {
		res, retryable, err := u.try(ctx, b.IdempotencyKey, payload)
		if err == nil || !retryable || attempt >= u.MaxRetries {
			return res, err
		}
		wait := backoff + time.Duration(rand.Int64N(int64(backoff))) // full jitter avoids thundering herds
		u.Log.Warn("upload failed, retrying", "attempt", attempt+1, "wait", wait.Round(time.Millisecond), "err", err)
		select {
		case <-ctx.Done():
			return res, ctx.Err()
		case <-time.After(wait):
		}
		backoff = min(backoff*2, 2*time.Minute)
	}
}

func (u *HTTPUploader) try(ctx context.Context, key string, payload []byte) (proto.BatchResult, bool, error) {
	var res proto.BatchResult
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.BaseURL+"/v1/batches", bytes.NewReader(payload))
	if err != nil {
		return res, false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Content-Encoding", "gzip")
	req.Header.Set("Idempotency-Key", key)
	resp, err := u.Client.Do(req)
	if err != nil {
		var certErr *tls.CertificateVerificationError
		if errors.As(err, &certErr) {
			return res, false, fmt.Errorf("server certificate not trusted: %w", err)
		}
		return res, true, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	switch {
	case resp.StatusCode == http.StatusOK:
		return res, false, json.Unmarshal(body, &res)
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return res, true, fmt.Errorf("HTTP %d: %s", resp.StatusCode, bytes.TrimSpace(body))
	default:
		return res, false, &PermanentError{Status: resp.StatusCode, Body: string(bytes.TrimSpace(body))}
	}
}
