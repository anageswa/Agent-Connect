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

	"agentlayer/internal/llm"
	"agentlayer/internal/web"
	"agentlayer/internal/webpush"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	showCost := flag.Bool("show-cost", false, "show AI cost on answers for every tenant (operator/demo mode)")
	demoApprovers := flag.String("demo-approvers-file", "", "DEMO ONLY: write pinned approver keys here for a local connector")
	secure := flag.Bool("secure-cookies", false, "mark cookies Secure (set when served over HTTPS)")
	// Default models, on Anthropic. AI_CONFIG (a JSON file or JSON) can put
	// each role on any provider; see internal/llm/config.go and docs/AI-MODELS.md.
	analysis := flag.String("analysis-model", llm.Defaults[llm.Analysis].Model, "Anthropic model for open-ended analysis, unless AI_CONFIG sets one")
	classifier := flag.String("classifier-model", llm.Defaults[llm.Classifier].Model, "Anthropic model for routing and extraction, unless AI_CONFIG sets one")
	vision := flag.String("vision-model", llm.Defaults[llm.Vision].Model, "Anthropic model for reading bills, unless AI_CONFIG sets one")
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
	aiCfg, err := llm.ParseConfig(os.Getenv("AI_CONFIG"))
	if err != nil {
		log.Error("AI config", "err", err)
		os.Exit(1)
	}
	models, aiOff, err := llm.Resolve(aiCfg, map[llm.Role]llm.RoleConfig{
		llm.Analysis:   {Provider: "anthropic", Model: *analysis},
		llm.Classifier: {Provider: "anthropic", Model: *classifier},
		llm.Vision:     {Provider: "anthropic", Model: *vision},
	}, os.Getenv)
	if err != nil {
		log.Error("AI config", "err", err)
		os.Exit(1)
	}
	if models == nil {
		log.Warn(aiOff + ". Rules-only mode: standard questions work; AI analysis, bill reading and AI drafting are off")
	} else {
		log.Info("AI enabled", models.Describe()...)
	}
	if *demoApprovers != "" {
		log.Warn("DEMO MODE: approver keys will be written to a local file for the connector; never use in production", "file", *demoApprovers)
	}
	app := web.New(pool, models, log, web.Config{Secret: secret, SecureCookies: *secure, ShowCostOverride: *showCost,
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
