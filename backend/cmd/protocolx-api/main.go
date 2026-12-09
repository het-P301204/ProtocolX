// Command protocolx-api serves the ProtocolX HTTP API (docs/API.md).
//
// Configuration comes from PX_* environment variables; see
// internal/api.ConfigFromEnv and docs/ARCHITECTURE.md. When PX_DATABASE_URL
// is set results are stored in PostgreSQL, otherwise in memory.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"protocolx/internal/api"
	"protocolx/internal/store"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level()}))
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

// healthcheck is used by the container HEALTHCHECK (the image has no shell or curl).
func healthcheck() int {
	addr := os.Getenv("PX_API_ADDR")
	if addr == "" || addr[0] == ':' {
		addr = "127.0.0.1" + addr
		if addr == "127.0.0.1" {
			addr += ":8080"
		}
	}
	c := &http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get("http://" + addr + "/api/health")
	if err != nil {
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

func level() slog.Level {
	if os.Getenv("PX_LOG_LEVEL") == "debug" {
		return slog.LevelDebug
	}
	return slog.LevelInfo
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg := api.ConfigFromEnv()
	var st store.Store
	if dsn := os.Getenv("PX_DATABASE_URL"); dsn != "" {
		pctx, cancel := context.WithTimeout(ctx, 45*time.Second)
		pg, err := store.NewPostgres(pctx, dsn)
		cancel()
		if err != nil {
			return err
		}
		st = pg
		log.Info("storage", "kind", "postgres")
	} else {
		st = store.NewMemory()
		log.Info("storage", "kind", "memory", "note", "results are lost on restart; set PX_DATABASE_URL for persistence")
	}
	defer st.Close()

	srv, err := api.New(cfg, st, log)
	if err != nil {
		return err
	}
	defer srv.Close()

	hs := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		// SSE streams and long benchmarks are written incrementally; no WriteTimeout.
		IdleTimeout:    120 * time.Second,
		MaxHeaderBytes: 64 << 10,
	}
	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.Addr, "profile", cfg.Profile, "version", api.Version)
		errc <- hs.ListenAndServe()
	}()
	select {
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	sctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return hs.Shutdown(sctx)
}
