package api

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"chronos/backend/internal/config"
	"chronos/backend/internal/jobs"
	"chronos/backend/internal/store"
	"chronos/backend/openapi"

	"github.com/gin-gonic/gin"
)

// Server wires HTTP routes, middleware, persistence store, and simulation job runner.
type Server struct {
	cfg    config.Config
	store  store.Store
	runner *jobs.Runner
	router *gin.Engine
}

// NewServer builds and configures the Chronos HTTP API server.
func NewServer(cfg config.Config, st store.Store, runner *jobs.Runner) *Server {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(securityHeadersMiddleware())
	r.Use(corsMiddleware(cfg.CORSAllowedOrigins))
	r.Use(bodyLimitMiddleware(DefaultMaxBodyBytes, ImportMaxBodyBytes))

	srv := &Server{
		cfg:    cfg,
		store:  st,
		runner: runner,
		router: r,
	}
	srv.registerRoutes()
	return srv
}

// Router returns the underlying http.Handler / gin.Engine.
func (s *Server) Router() *gin.Engine {
	return s.router
}

func (s *Server) registerRoutes() {
	s.router.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	s.router.GET("/readyz", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := s.store.Ping(ctx); err != nil {
			respondError(c, http.StatusServiceUnavailable, "not_ready", "database connection unavailable")
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ready"})
	})

	s.router.GET("/api/v1/openapi.yaml", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/yaml; charset=utf-8", openapi.SpecYAML)
	})

	v1 := s.router.Group("/api/v1")
	{
		v1.POST("/auth/register", s.handleRegister)
		v1.POST("/auth/login", s.handleLogin)
	}

	protected := v1.Group("")
	protected.Use(authMiddleware(s.store, s.cfg))
	{
		// Auth & Profile
		protected.POST("/auth/logout", s.handleLogout)
		protected.GET("/auth/me", s.handleMe)
		protected.PATCH("/auth/me", s.handleUpdateProfile)
		protected.POST("/auth/password", s.handleChangePassword)

		// Universes & Sharing & Import/Export
		protected.GET("/universes", s.handleListUniverses)
		protected.POST("/universes", s.handleCreateUniverse)
		protected.POST("/universes/import", s.handleImportUniverse)
		protected.GET("/universes/:id", s.handleGetUniverse)
		protected.PATCH("/universes/:id", s.handlePatchUniverse)
		protected.DELETE("/universes/:id", s.handleDeleteUniverse)
		protected.POST("/universes/:id/duplicate", s.handleDuplicateUniverse)
		protected.GET("/universes/:id/export", s.handleExportUniverse)

		protected.GET("/universes/:id/shares", s.handleListUniverseShares)
		protected.POST("/universes/:id/shares", s.handleAddUniverseShare)
		protected.DELETE("/universes/:id/shares/:shareId", s.handleRemoveUniverseShare)

		// Universe Timelines
		protected.GET("/universes/:id/timelines", s.handleListTimelines)
		protected.POST("/universes/:id/timelines", s.handleCreateTimeline)

		// Timelines, Branching, Simulation, Snapshots, Replay, Events
		protected.GET("/timelines/:id", s.handleGetTimeline)
		protected.PATCH("/timelines/:id", s.handlePatchTimeline)
		protected.DELETE("/timelines/:id", s.handleDeleteTimeline)
		protected.POST("/timelines/:id/fork", s.handleForkTimeline)
		protected.POST("/timelines/:id/simulate", s.handleSimulateTimeline)
		protected.POST("/timelines/:id/replay", s.handleReplayVerify)

		protected.GET("/timelines/:id/snapshots", s.handleListSnapshots)
		protected.GET("/timelines/:id/snapshots/:tick", s.handleGetSnapshotAtTick)

		protected.GET("/timelines/:id/events", s.handleListEvents)
		protected.POST("/timelines/:id/events", s.handleCreateEvent)
		protected.DELETE("/timelines/:id/events/:eventId", s.handleDeleteEvent)

		// Jobs & SSE Stream
		protected.GET("/jobs/:id", s.handleGetJob)
		protected.POST("/jobs/:id/cancel", s.handleCancelJob)
		protected.GET("/jobs/:id/stream", s.handleStreamJob)

		// Comparison
		protected.POST("/compare", s.handleCompare)
	}

	// Optional static SPA serving when STATIC_DIR is configured (e.g. standalone binary or Playwright E2E).
	if s.cfg.StaticDir != "" {
		s.registerSPAFallback(s.cfg.StaticDir)
	}
}

func (s *Server) registerSPAFallback(staticDir string) {
	absRoot, err := filepath.Abs(staticDir)
	if err != nil {
		return
	}
	s.router.NoRoute(func(c *gin.Context) {
		p := c.Request.URL.Path
		if strings.HasPrefix(p, "/api/") {
			respondError(c, http.StatusNotFound, "not_found", "endpoint not found")
			return
		}
		cleaned := filepath.Clean(strings.TrimPrefix(p, "/"))
		candidate := filepath.Join(absRoot, cleaned)
		if strings.HasPrefix(candidate, absRoot) {
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				c.File(candidate)
				return
			}
		}
		indexFile := filepath.Join(absRoot, "index.html")
		if _, err := os.Stat(indexFile); err == nil {
			c.File(indexFile)
			return
		}
		respondError(c, http.StatusNotFound, "not_found", "resource not found")
	})
}
