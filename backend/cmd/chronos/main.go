package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/chronos-sim/chronos/internal/api"
	"github.com/chronos-sim/chronos/internal/config"
	"github.com/chronos-sim/chronos/internal/db"
	"github.com/chronos-sim/chronos/internal/store"
	"github.com/chronos-sim/chronos/internal/worker"
)

func main() {
	cfg := config.Load()

	rootCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(rootCtx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("chronos: database connection failed: %v", err)
	}
	defer pool.Close()

	if err := db.RunMigrations(rootCtx, pool); err != nil {
		log.Fatalf("chronos: database migrations failed: %v", err)
	}
	log.Println("chronos: database migrations applied successfully")

	st := store.New(pool)
	runner := worker.NewRunner(st, cfg.WorkerCount)
	if err := runner.Start(rootCtx); err != nil {
		log.Fatalf("chronos: failed to start job runner: %v", err)
	}

	router := api.NewRouter(st, runner, cfg)
	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("chronos: HTTP server listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("chronos: server failed: %v", err)
		}
	}()

	<-rootCtx.Done()
	log.Println("chronos: shutting down gracefully...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("chronos: http shutdown error: %v", err)
	}
	runner.Wait()
	log.Println("chronos: shutdown complete")
}
