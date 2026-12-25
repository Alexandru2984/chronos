package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"chronos/backend/internal/api"
	"chronos/backend/internal/jobs"
	"chronos/backend/internal/store"
)

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
		slog.Warn("invalid integer environment variable; using default", "key", key, "default", fallback)
	}
	return fallback
}

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))
	dsn := env("CHRONOS_DATABASE_URL", "postgres://chronos:chronos@postgres:5432/chronos?sslmode=disable")
	ctx := context.Background()
	st, err := store.New(ctx, dsn)
	if err != nil {
		slog.Error("database connection failed", "error", err)
		os.Exit(1)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		slog.Error("database migration failed", "error", err)
		os.Exit(1)
	}
	recovered, err := st.RecoverInterruptedJobs(ctx)
	if err != nil {
		slog.Error("job recovery failed", "error", err)
		os.Exit(1)
	}
	if recovered > 0 {
		slog.Info("recovered interrupted simulation jobs", "count", recovered)
	}
	ttl, err := time.ParseDuration(env("CHRONOS_SESSION_TTL", "168h"))
	if err != nil {
		ttl = 168 * time.Hour
	}
	var origins []string
	if raw := os.Getenv("CHRONOS_CORS_ORIGINS"); raw != "" {
		for _, o := range strings.Split(raw, ",") {
			if o = strings.TrimSpace(o); o != "" {
				origins = append(origins, o)
			}
		}
	}
	manager := jobs.NewManager(st, envInt("CHRONOS_MAX_CONCURRENT_JOBS", 4), envInt("CHRONOS_MAX_JOB_TICKS", 1000))
	srv := api.NewServer(api.Config{
		Store:           st,
		Jobs:            manager,
		SessionTTL:      ttl,
		CookieSecure:    env("CHRONOS_COOKIE_SECURE", "false") == "true",
		MaxBodyBytes:    int64(envInt("CHRONOS_MAX_BODY_BYTES", 2<<20)),
		BcryptCost:      envInt("CHRONOS_BCRYPT_COST", 12),
		AllowedOrigins:  origins,
		RateLimitBucket: envInt("CHRONOS_LOGIN_RATE_LIMIT", 10),
	})
	handler := srv.Handler()
	if staticDir := os.Getenv("CHRONOS_STATIC_DIR"); staticDir != "" {
		handler = staticHandler(handler, staticDir)
	}
	port := env("CHRONOS_BACKEND_PORT", "8081")
	httpSrv := &http.Server{
		Addr:              ":" + port,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 16,
	}
	go func() {
		slog.Info("chronos backend listening", "port", port)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("http server failed", "error", err)
			os.Exit(1)
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		slog.Error("graceful shutdown failed", "error", err)
	}
}

// staticHandler serves built frontend assets and falls back to index.html for
// client-side routes, while leaving all /api, /healthz and /readyz paths alone.
func staticHandler(api http.Handler, dir string) http.Handler {
	fileServer := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			api.ServeHTTP(w, r)
			return
		}
		clean := filepath.Clean(strings.TrimPrefix(r.URL.Path, "/"))
		if clean != "." && !strings.HasPrefix(clean, "..") {
			if info, err := os.Stat(filepath.Join(dir, clean)); err == nil && !info.IsDir() {
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		http.ServeFile(w, r, filepath.Join(dir, "index.html"))
	})
}
