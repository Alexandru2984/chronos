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

	"github.com/chronos/backend/internal/api"
	"github.com/chronos/backend/internal/config"
	"github.com/chronos/backend/internal/db"
	"github.com/chronos/backend/internal/jobs"
	"github.com/chronos/backend/internal/repository"
	"github.com/chronos/backend/internal/service"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("failed to connect to PostgreSQL", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := db.RunMigrations(ctx, pool); err != nil {
		slog.Error("failed to run database migrations", "error", err)
		os.Exit(1)
	}
	slog.Info("database migrations up to date")

	authRepo := repository.NewAuthRepository(pool)
	universeRepo := repository.NewUniverseRepository(pool)
	timelineRepo := repository.NewTimelineRepository(pool)
	jobRepo := repository.NewJobRepository(pool)

	runner := jobs.NewRunner(timelineRepo, jobRepo, cfg.WorkerCount)
	if err := runner.Start(ctx); err != nil {
		slog.Error("failed to start simulation worker pool", "error", err)
		os.Exit(1)
	}
	defer runner.Shutdown()

	// Periodically purge expired sessions.
	go func() {
		ticker := time.NewTicker(30 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = authRepo.PurgeExpiredSessions(context.Background())
			}
		}
	}()

	svc := service.NewChronosService(authRepo, universeRepo, timelineRepo, jobRepo, runner, cfg.SessionTTL, cfg.MaxJobTicks)
	router := api.NewRouter(cfg, svc, pool)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		slog.Info("chronos backend listening", "port", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("http server error", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	slog.Info("shutting down chronos backend")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("graceful http shutdown failed", "error", err)
	}
	runner.Shutdown()
	slog.Info("chronos backend stopped")
}
