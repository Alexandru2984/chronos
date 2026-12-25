package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/chronos/chronos/internal/config"
	"github.com/chronos/chronos/internal/db"
	"github.com/chronos/chronos/internal/httpapi"
	"github.com/chronos/chronos/internal/jobs"
	"github.com/chronos/chronos/internal/service"
	"github.com/chronos/chronos/internal/store"
)

func main() {
	cfg := config.Load()
	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	st := store.New(pool)
	sim := service.NewSimService(st)
	jm := jobs.NewManager(st, cfg.Workers)
	srv := httpapi.NewServer(st, sim, jm, cfg.MaxJobTicks)
	r := srv.Router()
	addr := ":" + cfg.Port
	log.Printf("listening on %s", addr)
	httpSrv := &http.Server{Addr: addr, Handler: r, ReadTimeout: 30 * time.Second, WriteTimeout: 300 * time.Second}
	if err := httpSrv.ListenAndServe(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
