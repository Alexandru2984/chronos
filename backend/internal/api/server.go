// Package api exposes the service over HTTP.
package api

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"chronos/internal/config"
	"chronos/internal/service"
	"chronos/openapi"
)

// Server holds HTTP dependencies.
type Server struct {
	svc      *service.Service
	cfg      config.Config
	byIP     *limiter
	byEmail  *limiter
	shutdown chan struct{}
	once     sync.Once

	streamMu sync.Mutex
	streams  map[string]int
}

// New builds a Server.
func New(svc *service.Service, cfg config.Config) *Server {
	return &Server{
		svc: svc, cfg: cfg,
		byIP:     newLimiter(cfg.AuthRatePerMinute),
		byEmail:  newLimiter(max(5, cfg.AuthRatePerMinute/4)),
		shutdown: make(chan struct{}),
		streams:  map[string]int{},
	}
}

// Shutdown ends open event streams so the HTTP server can drain.
func (s *Server) Shutdown() { s.once.Do(func() { close(s.shutdown) }) }

// privateNetworks are where the reverse proxy lives in supported deployments.
var privateNetworks = []string{"127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "::1/128", "fc00::/7"}

// Router builds the handler tree.
func (s *Server) Router() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	_ = r.SetTrustedProxies(privateNetworks)
	r.RemoteIPHeaders = []string{"X-Real-IP"}
	r.HandleMethodNotAllowed = true
	r.Use(recovery(), securityHeaders(), originGuard(s.cfg.AllowedOrigins), timeout(60*time.Second))
	r.NoRoute(func(c *gin.Context) { writeError(c, http.StatusNotFound, "not_found", "resource not found", nil) })
	r.NoMethod(func(c *gin.Context) {
		writeError(c, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed", nil)
	})

	r.GET("/healthz", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
	r.GET("/readyz", s.ready)

	v1 := r.Group("/api/v1")
	v1.GET("/openapi.yaml", func(c *gin.Context) { c.Data(http.StatusOK, "application/yaml", openapi.Spec) })
	v1.POST("/auth/register", s.register)
	v1.POST("/auth/login", s.login)

	auth := v1.Group("", s.authenticate())
	auth.POST("/auth/logout", s.logout)
	auth.GET("/auth/me", s.me)
	auth.PATCH("/auth/me", s.updateProfile)
	auth.POST("/auth/password", s.changePassword)

	auth.GET("/universes", s.listUniverses)
	auth.POST("/universes", s.createUniverse)
	auth.POST("/universes/import", s.importUniverse)
	auth.GET("/universes/:id", s.getUniverse)
	auth.PATCH("/universes/:id", s.updateUniverse)
	auth.DELETE("/universes/:id", s.deleteUniverse)
	auth.POST("/universes/:id/duplicate", s.duplicateUniverse)
	auth.POST("/universes/:id/archive", s.setArchived(true))
	auth.POST("/universes/:id/restore", s.setArchived(false))
	auth.GET("/universes/:id/export", s.exportUniverse)
	auth.GET("/universes/:id/shares", s.listShares)
	auth.POST("/universes/:id/shares", s.addShare)
	auth.DELETE("/universes/:id/shares/:userId", s.removeShare)
	auth.GET("/universes/:id/timelines", s.listTimelines)
	auth.POST("/universes/:id/timelines", s.createTimeline)

	auth.GET("/timelines/:id", s.getTimeline)
	auth.PATCH("/timelines/:id", s.updateTimeline)
	auth.DELETE("/timelines/:id", s.deleteTimeline)
	auth.POST("/timelines/:id/fork", s.fork)
	auth.POST("/timelines/:id/simulate", s.simulate)
	auth.GET("/timelines/:id/jobs", s.listJobs)
	auth.POST("/timelines/:id/replay", s.replay)
	auth.GET("/timelines/:id/snapshots", s.listSnapshots)
	auth.GET("/timelines/:id/snapshots/:tick", s.getSnapshot)
	auth.GET("/timelines/:id/events", s.listEvents)
	auth.POST("/timelines/:id/events", s.addEvent)
	auth.DELETE("/timelines/:id/events/:eventId", s.cancelEvent)

	auth.GET("/jobs/:id", s.getJob)
	auth.POST("/jobs/:id/cancel", s.cancelJob)
	auth.GET("/jobs/:id/stream", s.streamJob)

	auth.POST("/compare", s.compare)
	return r
}

func (s *Server) ready(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	if err := s.svc.Ready(ctx); err != nil {
		writeError(c, http.StatusServiceUnavailable, "not_ready", "the database is unavailable", nil)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ready"})
}

func normalizedEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }
