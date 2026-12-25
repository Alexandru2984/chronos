package api

import (
	"context"
	"net/http"
	"time"

	"chronos/internal/bus"
	"chronos/internal/config"
	"chronos/internal/runner"
	"chronos/internal/store"

	"github.com/gin-gonic/gin"
)

// Session cookie names.
const (
	SessionCookieName = "chronos_session"
	CSRFCookieName    = "chronos_csrf"
	CSRFHeaderName    = "X-CSRF-Token"
)

// Server wires the HTTP API, persistence and simulation runner together.
type Server struct {
	cfg          config.Config
	store        *store.Store
	broker       *bus.Broker
	runner       *runner.Runner
	engine       *gin.Engine
	http         *http.Server
	runCtx       context.Context
	cancel       context.CancelFunc
	loginLimiter *rateLimiter
}

// New connects to PostgreSQL, applies migrations and starts the bounded worker
// pool.
func New(ctx context.Context, cfg config.Config) (*Server, error) {
	st, err := store.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	dir := cfg.MigrationsDir
	if dir == "" {
		dir = store.MigrateDir()
	}
	if err := store.Migrate(ctx, st.Pool(), dir); err != nil {
		st.Close()
		return nil, err
	}
	broker := bus.New(64)
	r := runner.New(st, broker, runner.Config{Workers: cfg.Workers})
	runCtx, cancel := context.WithCancel(context.Background())
	s := &Server{
		cfg: cfg, store: st, broker: broker, runner: r, runCtx: runCtx, cancel: cancel,
		loginLimiter: newRateLimiter(10, 15*time.Minute),
	}
	s.buildRouter()
	go func() {
		if err := r.Start(runCtx); err != nil {
			panic(err)
		}
	}()
	return s, nil
}

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler { return s.engine }

// Shutdown stops the worker pool and HTTP server.
func (s *Server) Shutdown(ctx context.Context) {
	s.cancel()
	if s.http != nil {
		_ = s.http.Shutdown(ctx)
	}
	s.store.Close()
}

// Serve starts the HTTP server and blocks until the listener fails.
func (s *Server) Serve(addr string) error {
	s.http = &http.Server{
		Addr:              addr,
		Handler:           s.engine,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		// No WriteTimeout: Server-Sent Events streams must stay open for the
		// lifetime of a simulation job. Heartbeats keep proxies alive.
		WriteTimeout:   0,
		IdleTimeout:    120 * time.Second,
		MaxHeaderBytes: 1 << 20,
	}
	return s.http.ListenAndServe()
}

func (s *Server) buildRouter() {
	gin.SetMode(gin.ReleaseMode)
	e := gin.New()
	e.Use(gin.Recovery())
	e.Use(s.securityHeaders())
	e.Use(s.requestSizeLimit())
	e.Use(s.cors())

	e.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	e.GET("/readyz", s.readyz)
	e.GET("/openapi.json", s.serveOpenAPI)
	e.GET("/api/v1/docs", s.serveDocs)

	v1 := e.Group("/api/v1")
	v1.Use(s.authMiddleware())
	v1.Use(s.csrfMiddleware())
	s.registerAuthRoutes(v1)
	s.registerUniverseRoutes(v1)
	s.registerTimelineRoutes(v1)
	s.registerJobRoutes(v1)
	s.registerCompareRoutes(v1)
	s.engine = e
}

func (s *Server) readyz(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	if err := s.store.Pool().Ping(ctx); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "not_ready", "database": false})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ready", "database": true})
}
