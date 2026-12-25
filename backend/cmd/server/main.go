package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"chronos/internal/api"
	"chronos/internal/config"
)

func main() {
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := config.Load()
	srv, err := api.New(ctx, cfg)
	if err != nil {
		log.Fatalf("chronos: initialize server: %v", err)
	}
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(":" + cfg.Port)
	}()
	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("chronos: HTTP server: %v", err)
		}
	case <-stop:
		log.Printf("chronos: shutting down")
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer shutdownCancel()
		srv.Shutdown(shutdownCtx)
	}
}
