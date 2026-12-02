// web serves the customer app. Connect as the web_app role (non-superuser,
// cannot bypass RLS).
//
//	WEB_DATABASE_URL=postgres://web_app:...@localhost/agentlayer \
//	WEB_SESSION_SECRET=$(openssl rand -hex 32) ANTHROPIC_API_KEY=... web -addr 127.0.0.1:8080
package main

import (
	"agentlayer/internal/telemetry"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"agentlayer/internal/assistant"
	"agentlayer/internal/web"
	"agentlayer/internal/webpush"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	showCost := flag.Bool("show-cost", false, "show AI cost on answers for every tenant (operator/demo mode)")
	demoApprovers := flag.String("demo-approvers-file", "", "DEMO ONLY: write pinned approver keys here for a local connector")
	secure := flag.Bool("secure-cookies", false, "mark cookies Secure (set when served over HTTPS)")
	analysis := flag.String("analysis-model", assistant.DefaultModels.Analysis, "Claude model for open-ended analysis")
	classifier := flag.String("classifier-model", assistant.DefaultModels.Classifier, "Claude model for routing and extraction")
	vision := flag.String("vision-model", assistant.DefaultModels.Vision, "Claude model for reading bills (images and PDFs)")
	flag.Parse()
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if tr := telemetry.Init(telemetry.FromEnv(), log); tr != nil {
		defer tr.Close() // flush buffered traces on shutdown
		log.Info("AI tracing to Langfuse enabled", "host", os.Getenv("LANGFUSE_HOST"), "capture_content", os.Getenv("LANGFUSE_CAPTURE_CONTENT") == "1")
	}

	dsn := os.Getenv("WEB_DATABASE_URL")
	if dsn == "" {
		log.Error("WEB_DATABASE_URL is required")
		os.Exit(1)
	}
	secret, _ := hex.DecodeString(os.Getenv("WEB_SESSION_SECRET"))
	if len(secret) < 32 {
		secret = make([]byte, 32)
		_, _ = rand.Read(secret)
		log.Warn("WEB_SESSION_SECRET not set (64 hex chars); using a random one, sessions end on restart")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		log.Error("database", "err", err)
		os.Exit(1)
	}
	defer pool.Close()
	var unsafe bool
	if err := pool.QueryRow(ctx, `SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&unsafe); err != nil || unsafe {
		log.Error("refusing to run: database role is superuser or bypasses RLS (use web_app)", "err", err)
		os.Exit(1)
	}

	dataKey, _ := hex.DecodeString(os.Getenv("WEB_DATA_KEY"))
	if len(dataKey) != 32 {
		dataKey = make([]byte, 32)
		_, _ = rand.Read(dataKey)
		log.Warn("WEB_DATA_KEY not set (64 hex chars); using a random key, so two-step login secrets won't survive a restart")
	}
	// Push notifications: the VAPID key must persist (devices subscribe to it).
	var push *webpush.Sender
	if kf := os.Getenv("WEB_VAPID_KEY_FILE"); kf != "" {
		keys, err := webpush.LoadOrCreate(kf)
		if err != nil {
			log.Error("push key", "err", err)
			os.Exit(1)
		}
		subject := os.Getenv("WEB_PUSH_CONTACT") // mailto: or https:// contact for push services
		if subject == "" {
			subject = os.Getenv("WEB_PUBLIC_URL")
		}
		push = &webpush.Sender{Keys: keys, Subject: subject, TestOrigin: os.Getenv("WEB_PUSH_TEST_ORIGIN")}
		log.Info("push notifications enabled")
		if push.TestOrigin != "" {
			log.Warn("TEST ONLY: push to a local endpoint allowed", "origin", push.TestOrigin)
		}
	} else {
		log.Warn("WEB_VAPID_KEY_FILE not set: push notifications are off")
	}
	claude := assistant.NewClaude(os.Getenv("ANTHROPIC_API_KEY"), assistant.Models{Analysis: *analysis, Classifier: *classifier, Vision: *vision})
	if claude == nil {
		log.Warn("ANTHROPIC_API_KEY not set: rules-only mode (standard questions work, AI analysis and AI drafting are off)")
	} else {
		log.Info("Claude enabled", "analysis", *analysis, "classifier", *classifier)
	}
	if *demoApprovers != "" {
		log.Warn("DEMO MODE: approver keys will be written to a local file for the connector; never use in production", "file", *demoApprovers)
	}
	app := web.New(pool, claude, log, web.Config{Secret: secret, SecureCookies: *secure, ShowCostOverride: *showCost,
		DemoApproversFile: *demoApprovers, DataKey: dataKey, Push: push})
	go app.RunScheduler(ctx)
	srv := &http.Server{
		Addr:              *addr,
		Handler:           app.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	log.Info("web listening", "url", "http://"+*addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("serve", "err", err)
		os.Exit(1)
	}
}
