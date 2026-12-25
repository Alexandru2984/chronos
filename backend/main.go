package main

import (
	"context"
	"embed"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"chronos/internal/api"
	"chronos/internal/store"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

//go:embed openapi.yaml
var openapiData []byte

func main() {
	ctx := context.Background()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://chronos:chronos@localhost:5432/chronos?sslmode=disable"
	}
	st, err := store.New(ctx, dsn)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer st.Pool.Close()

	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		log.Fatalf("migrations dir: %v", err)
	}
	files := map[string]string{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		b, err := migrationsFS.ReadFile("migrations/" + e.Name())
		if err != nil {
			log.Fatalf("migration %s: %v", e.Name(), err)
		}
		files[e.Name()] = string(b)
	}
	if err := st.Migrate(ctx, files); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	log.Println("migrations applied")

	maxTicks := int64(1000)
	if v := os.Getenv("CHRONOS_MAX_JOB_TICKS"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			maxTicks = n
		}
	}
	workers := 4
	if v := os.Getenv("CHRONOS_WORKERS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 32 {
			workers = n
		}
	}
	hub := store.NewHub()
	worker := &store.Worker{Store: st, Hub: hub}
	worker.Recover(ctx)
	worker.Start(ctx, workers)

	srv := &api.Server{
		Store:        st,
		Hub:          hub,
		MaxJobTicks:  maxTicks,
		SecureCookie: os.Getenv("CHRONOS_COOKIE_SECURE") == "true",
	}
	router := srv.Router()
	router.GET("/openapi.yaml", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/yaml", openapiData)
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	httpSrv := &http.Server{
		Addr:              ":" + port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("chronos backend listening on :%s (workers=%d maxJobTicks=%d)", port, workers, maxTicks)
	if err := httpSrv.ListenAndServe(); err != nil {
		log.Fatalf("server: %v", err)
	}
}
