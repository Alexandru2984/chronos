// Command chronos runs the Chronos API and simulation workers.
//
// Usage:
//
//	chronos              migrate the database, then serve
//	chronos migrate      apply migrations and exit
//	chronos healthcheck  exit 0 if the local server is ready
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"chronos/internal/api"
	"chronos/internal/config"
	"chronos/internal/db"
	"chronos/internal/service"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	command := ""
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	if err := run(command); err != nil {
		slog.Error("chronos stopped", "error", err)
		os.Exit(1)
	}
}

func run(command string) error {
	if command == "healthcheck" {
		return healthcheck()
	}
	cfg, err := config.Load(config.Getenv)
	if err != nil {
		return fmt.Errorf("configuration: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL, cfg.DatabasePassword, int32(cfg.Workers)+10, time.Minute)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	switch command {
	case "migrate":
		return nil
	case "":
	default:
		return fmt.Errorf("unknown command %q", command)
	}

	svc := service.New(pool, cfg.Limits, cfg.SessionTTL)
	recovered, err := svc.Recover(ctx)
	if err != nil {
		return err
	}
	if recovered > 0 {
		slog.Info("resuming interrupted jobs", "count", recovered)
	}

	workerCtx, stopWorkers := context.WithCancel(ctx)
	defer stopWorkers()
	var background sync.WaitGroup
	background.Go(func() { (&service.Worker{Service: svc, Concurrency: cfg.Workers}).Run(workerCtx) })
	background.Go(func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			if err := svc.PurgeSessions(workerCtx); err != nil && workerCtx.Err() == nil {
				slog.Warn("purge sessions", "error", err)
			}
			select {
			case <-workerCtx.Done():
				return
			case <-ticker.C:
			}
		}
	})

	handler := api.New(svc, cfg)
	server := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           handler.Router(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    32 << 10,
	}
	server.RegisterOnShutdown(handler.Shutdown)
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.ListenAndServe() }()
	slog.Info("listening", "addr", cfg.ListenAddr)

	select {
	case err = <-serveErr:
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		err = server.Shutdown(shutdownCtx)
	}
	stopWorkers()
	background.Wait()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func healthcheck() error {
	addr := os.Getenv("CHRONOS_LISTEN_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	client := &http.Client{Timeout: 3 * time.Second}
	response, err := client.Get("http://" + net.JoinHostPort(host, port) + "/readyz")
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("not ready: status %d", response.StatusCode)
	}
	return nil
}
