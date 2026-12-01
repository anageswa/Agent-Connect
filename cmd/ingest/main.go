// ingest is the cloud endpoint connectors upload to. Connect it to Postgres
// as the low-privilege ingest_app role (never a superuser or table owner).
//
//	INGEST_DATABASE_URL=postgres://ingest_app:...@localhost/agentlayer ingest -addr :8443
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"agentlayer/internal/ingest"
)

func main() {
	addr := flag.String("addr", ":8443", "listen address")
	ca := flag.String("ca", "certs/ca.pem", "device CA (client certificates must chain to it)")
	cert := flag.String("cert", "certs/server.pem", "server certificate")
	key := flag.String("key", "certs/server-key.pem", "server key")
	flag.Parse()
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))

	dsn := os.Getenv("INGEST_DATABASE_URL")
	if dsn == "" {
		log.Error("INGEST_DATABASE_URL is required")
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pcfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		log.Error("bad database URL", "err", err)
		os.Exit(1)
	}
	pcfg.MaxConns = 20
	pool, err := pgxpool.NewWithConfig(ctx, pcfg)
	if err != nil {
		log.Error("connect database", "err", err)
		os.Exit(1)
	}
	defer pool.Close()
	var super bool
	if err := pool.QueryRow(ctx, `SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&super); err != nil || super {
		log.Error("refusing to run: database role is superuser or bypasses RLS (use ingest_app)", "err", err)
		os.Exit(1)
	}

	tcfg, err := ingest.TLSConfig(*ca, *cert, *key)
	if err != nil {
		log.Error("TLS config", "err", err)
		os.Exit(1)
	}
	srv := &http.Server{
		Addr:              *addr,
		Handler:           ingest.NewServer(&ingest.Store{Pool: pool}, log).Handler(),
		TLSConfig:         tcfg,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    16 << 10,
	}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	log.Info("ingest listening", "addr", *addr)
	if err := srv.ListenAndServeTLS("", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("serve", "err", err)
		os.Exit(1)
	}
}
