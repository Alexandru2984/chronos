package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"chronos/backend/internal/api"
	"chronos/backend/internal/config"
	"chronos/backend/internal/jobs"
	"chronos/backend/internal/store"
	"chronos/backend/internal/store/migrations"
	"chronos/backend/internal/store/postgres"
	"chronos/backend/internal/store/teststore"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	cfg := config.Load()

	rootCtx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignals()

	var st store.Store
	if cfg.DatabaseURL == "" {
		if !cfg.AllowTestMemStore {
			log.Fatal("DATABASE_URL is required (PostgreSQL 17 authoritative data store)")
		}
		log.Println("WARNING: starting with ephemeral teststore (CHRONOS_E2E_MEMSTORE=true)")
		st = teststore.New()
	} else {
		poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
		if err != nil {
			log.Fatalf("invalid DATABASE_URL configuration: %v", err)
		}
		poolCfg.MaxConns = 20
		poolCfg.MinConns = 2
		poolCfg.MaxConnLifetime = 30 * time.Minute

		connectCtx, cancel := context.WithTimeout(rootCtx, 30*time.Second)
		pool, err := pgxpool.NewWithConfig(connectCtx, poolCfg)
		cancel()
		if err != nil {
			log.Fatalf("failed to create PostgreSQL connection pool: %v", err)
		}

		migCtx, migCancel := context.WithTimeout(rootCtx, 60*time.Second)
		if err := migrations.RunUp(migCtx, pool); err != nil {
			migCancel()
			pool.Close()
			log.Fatalf("database migration failed: %v", err)
		}
		migCancel()
		log.Println("database migrations verified and up to date")
		st = postgres.New(pool)
	}
	defer st.Close()

	runner := jobs.NewRunner(st, cfg.SimulationWorkers, cfg.MaxJobTicks, cfg.TickDelay)
	if err := runner.Start(rootCtx); err != nil {
		log.Fatalf("failed to start simulation job runner: %v", err)
	}
	defer runner.Stop()

	srv := api.NewServer(cfg, st, runner)
	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           srv.Router(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		// WriteTimeout is intentionally 0 so long-lived Server-Sent Events (/api/v1/jobs/:id/stream) are not prematurely killed.
		WriteTimeout: 0,
		IdleTimeout:  120 * time.Second,
	}

	go func() {
		log.Printf("Chronos server listening on %s", cfg.HTTPAddr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP server failure: %v", err)
		}
	}()

	<-rootCtx.Done()
	log.Println("shutting down Chronos server...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
}
