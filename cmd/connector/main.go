// connector runs on the customer's Tally machine and syncs books to the cloud.
//
//	connector -ingest https://ingest.example.com:8443 -ca ca.pem -cert device.pem -key device-key.pem
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"agentlayer/internal/edge"
	"agentlayer/internal/pki"
	"agentlayer/internal/tally"
)

func main() {
	var (
		tallyURL       = flag.String("tally", "http://127.0.0.1:9000", "Tally XML server URL (loopback only unless -allow-remote-tally)")
		allowRemote    = flag.Bool("allow-remote-tally", false, "permit a non-loopback Tally URL (unencrypted on the LAN: avoid)")
		ingestURL      = flag.String("ingest", "", "ingest service base URL (https://...)")
		caFile         = flag.String("ca", "certs/ca.pem", "CA that signed the ingest server certificate")
		certFile       = flag.String("cert", "", "device certificate")
		keyFile        = flag.String("key", "", "device private key")
		statePath      = flag.String("state", "connector-state.json", "sync state file")
		interval       = flag.Duration("interval", 5*time.Minute, "sync interval")
		jitter         = flag.Duration("jitter", 60*time.Second, "random extra delay per cycle, spreads load across customers")
		once           = flag.Bool("once", false, "run one sync cycle and exit")
		kinds          = flag.String("kinds", strings.Join(tally.KindOrder, ","), "object kinds to sync")
		companies      = flag.String("companies", "", "comma-separated company names to sync (default: all loaded)")
		window         = flag.Int("window", 500, "objects per fetch/upload window")
		reconcileEvery = flag.Int("reconcile-every", 12, "check for deletions every N cycles (0 = off)")
		throttle       = flag.Duration("throttle", 200*time.Millisecond, "pause between Tally requests")
		enablePosting  = flag.Bool("enable-posting", false, "allow posting owner-approved, signed entries into Tally")
		approversFile  = flag.String("approvers", "approvers.json", "approver public keys pinned on this PC (required for posting)")
		maxAmount      = flag.Float64("max-amount", 500000, "refuse to post any entry above this amount (local safety limit)")
	)
	flag.Parse()
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))

	if err := checkTallyURL(*tallyURL, *allowRemote); err != nil {
		fatal(log, err)
	}
	if u, err := url.Parse(*ingestURL); err != nil || u.Scheme != "https" {
		fatal(log, errors.New("-ingest must be an https:// URL"))
	}
	if *certFile == "" || *keyFile == "" {
		fatal(log, errors.New("-cert and -key are required"))
	}
	deviceID, err := pki.CommonName(*certFile)
	if err != nil {
		fatal(log, fmt.Errorf("read device certificate: %w", err))
	}
	up, err := edge.NewHTTPUploader(strings.TrimRight(*ingestURL, "/"), *caFile, *certFile, *keyFile, log)
	if err != nil {
		fatal(log, err)
	}
	st, err := edge.LoadState(*statePath)
	if err != nil {
		fatal(log, fmt.Errorf("load state: %w", err))
	}
	cfg := edge.Config{DeviceID: deviceID, Kinds: split(*kinds), Companies: split(*companies),
		WindowSize: *window, ReconcileEvery: *reconcileEvery, Throttle: *throttle}
	tc := tally.New(*tallyURL)
	eng := edge.NewEngine(cfg, tc, up, st, log)
	var poster *edge.Poster
	if *enablePosting {
		poster = &edge.Poster{Tally: tc, Up: up, ApproversPath: *approversFile, MaxAmount: *maxAmount, Log: log, Now: time.Now}
		log.Info("posting enabled", "approvers", *approversFile, "max_amount", *maxAmount)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Info("connector starting", "device", deviceID, "tally", *tallyURL, "ingest", *ingestURL)

	backoff := 30 * time.Second
	for {
		start := time.Now()
		if poster != nil { // post first, so the new voucher syncs back in this same cycle
			if n, f, perr := poster.Run(ctx); perr != nil {
				log.Error("posting", "err", perr)
			} else if n+f > 0 {
				log.Info("posting done", "posted", n, "refused", f)
			}
		}
		sum, err := eng.RunOnce(ctx)
		var perm *edge.PermanentError
		switch {
		case err == nil:
			log.Info("sync cycle done", "companies", sum.Companies, "batches", sum.Batches, "accepted", sum.Accepted,
				"stale", sum.Stale, "duplicates", sum.Duplicates, "tombstoned", sum.Tombstoned, "unchanged_skipped", sum.SkippedUnchanged, "ms", time.Since(start).Milliseconds())
			backoff = 30 * time.Second
		case errors.As(err, &perm) && (perm.Status == 401 || perm.Status == 403):
			fatal(log, fmt.Errorf("device not authorised (revoked or unregistered): %w", err))
		default:
			log.Error("sync cycle failed", "err", err)
		}
		if *once {
			if err != nil {
				os.Exit(1)
			}
			return
		}
		wait := *interval + time.Duration(rand.Int64N(int64(*jitter)+1))
		if err != nil {
			wait, backoff = backoff, min(backoff*2, *interval)
		}
		select {
		case <-ctx.Done():
			log.Info("connector stopping")
			return
		case <-time.After(wait):
		}
	}
}

// checkTallyURL enforces the "Tally port is never exposed" rule: Tally's XML
// server has no authentication, so the connector must sit on the same machine.
func checkTallyURL(raw string, allowRemote bool) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("bad -tally URL %q", raw)
	}
	h := u.Hostname()
	ip := net.ParseIP(h)
	if h == "localhost" || (ip != nil && ip.IsLoopback()) {
		return nil
	}
	if !allowRemote {
		return fmt.Errorf("refusing non-loopback Tally URL %q: run the connector on the Tally machine, or pass -allow-remote-tally", raw)
	}
	return nil
}

func split(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func fatal(log *slog.Logger, err error) {
	log.Error("fatal", "err", err)
	os.Exit(1)
}
