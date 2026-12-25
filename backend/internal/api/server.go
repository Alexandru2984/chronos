// Package api implements the Chronos REST and SSE HTTP interface.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"chronos/internal/auth"
	"chronos/internal/config"
	"chronos/internal/engine"
	"chronos/internal/jobs"
	"chronos/internal/store"
)

const (
	sessionCookie = "chronos_session"
	userCtxKey    = "chronos_user"
)

// Server holds HTTP dependencies.
type Server struct {
	store  *store.Store
	jobs   *jobs.Manager
	broker *jobs.Broker
	cfg    config.Config
	log    *slog.Logger
	rl     *rateLimiter
}

// NewServer creates an API server.
func NewServer(st *store.Store, jm *jobs.Manager, broker *jobs.Broker, cfg config.Config, log *slog.Logger) *Server {
	return &Server{store: st, jobs: jm, broker: broker, cfg: cfg, log: log, rl: newRateLimiter()}
}

// Router builds the Gin engine with middleware and routes.
func (s *Server) Router() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(s.recoveryMiddleware())
	r.Use(s.securityHeadersMiddleware())
	r.Use(s.corsMiddleware())
	r.Use(s.bodyLimitMiddleware())
	r.Use(s.originCheckMiddleware())
	r.Use(s.requestLogger())

	r.GET("/healthz", s.handleHealthz)
	r.GET("/readyz", s.handleReadyz)

	v1 := r.Group("/api/v1")
	v1.GET("/openapi.yaml", s.handleOpenAPI)

	// Auth routes.
	authGroup := v1.Group("/auth")
	authGroup.POST("/register", s.authRateLimit(), s.handleRegister)
	authGroup.POST("/login", s.authRateLimit(), s.handleLogin)
	authGroup.POST("/logout", s.handleLogout)
	authGroup.GET("/me", s.requireAuth(), s.handleMe)
	authGroup.PATCH("/me", s.requireAuth(), s.handlePatchMe)
	authGroup.POST("/me/password", s.requireAuth(), s.handleChangePassword)

	// Read-only shared routes (no login required).
	shared := v1.Group("/shared/:token")
	shared.GET("", s.handleSharedDetail)
	shared.GET("/timelines/:timelineId", s.handleSharedTimeline)
	shared.GET("/timelines/:timelineId/snapshots", s.handleSharedSnapshots)
	shared.GET("/timelines/:timelineId/snapshots/:tick", s.handleSharedSnapshot)
	shared.GET("/timelines/:timelineId/events", s.handleSharedEvents)
	shared.POST("/compare", s.handleSharedCompare)

	// Protected routes.
	p := v1.Group("")
	p.Use(s.requireAuth())

	p.GET("/universes", s.handleListUniverses)
	p.POST("/universes", s.handleCreateUniverse)
	p.POST("/universes/import", s.handleImportUniverse)
	p.GET("/universes/:id", s.handleGetUniverse)
	p.PATCH("/universes/:id", s.handlePatchUniverse)
	p.DELETE("/universes/:id", s.handleDeleteUniverse)
	p.POST("/universes/:id/duplicate", s.handleDuplicateUniverse)
	p.GET("/universes/:id/export", s.handleExportUniverse)
	p.GET("/universes/:id/share", s.handleListShares)
	p.POST("/universes/:id/share", s.handleCreateShare)
	p.DELETE("/universes/:id/share/:shareId", s.handleRevokeShare)

	p.GET("/universes/:id/factions", s.handleListFactions)
	p.POST("/universes/:id/factions", s.handleCreateFaction)
	p.PATCH("/factions/:id", s.handleUpdateFaction)
	p.DELETE("/factions/:id", s.handleDeleteFaction)

	p.GET("/universes/:id/relationships", s.handleListRelationships)
	p.POST("/universes/:id/relationships", s.handleCreateRelationship)
	p.PATCH("/relationships/:id", s.handleUpdateRelationship)
	p.DELETE("/relationships/:id", s.handleDeleteRelationship)

	p.GET("/universes/:id/timelines", s.handleListTimelines)
	p.POST("/universes/:id/timelines", s.handleCreateTimeline)
	p.GET("/timelines/:id", s.handleGetTimeline)
	p.PATCH("/timelines/:id", s.handlePatchTimeline)
	p.DELETE("/timelines/:id", s.handleDeleteTimeline)
	p.POST("/timelines/:id/fork", s.handleForkTimeline)
	p.POST("/timelines/:id/simulate", s.handleSimulate)
	p.POST("/timelines/:id/replay", s.handleReplay)
	p.GET("/timelines/:id/snapshots", s.handleListSnapshots)
	p.GET("/timelines/:id/snapshots/:tick", s.handleGetSnapshot)
	p.GET("/timelines/:id/events", s.handleListEvents)
	p.POST("/timelines/:id/events", s.handleCreateEvent)
	p.PATCH("/timelines/:id/events/:stableId", s.handleUpdateEvent)
	p.DELETE("/timelines/:id/events/:stableId", s.handleDeleteEvent)

	p.GET("/jobs/:id", s.handleGetJob)
	p.POST("/jobs/:id/cancel", s.handleCancelJob)
	p.GET("/jobs/:id/stream", s.handleJobStream)

	p.POST("/compare", s.handleCompare)

	r.NoRoute(func(c *gin.Context) {
		writeError(c, http.StatusNotFound, "not_found", "resource not found")
	})
	r.NoMethod(func(c *gin.Context) {
		writeError(c, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
	})
	return r
}

// ---- middleware ----

func (s *Server) recoveryMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if p := recover(); p != nil {
				s.log.Error("panic recovered", "panic", p, "path", c.Request.URL.Path)
				writeError(c, http.StatusInternalServerError, "internal_error", "internal server error")
				c.Abort()
			}
		}()
		c.Next()
	}
}

func (s *Server) requestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		s.log.Info("http", "method", c.Request.Method, "path", c.Request.URL.Path, "status", c.Writer.Status(), "duration_ms", time.Since(start).Milliseconds())
	}
}

func (s *Server) securityHeadersMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		if s.cfg.CookieSecure {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		c.Next()
	}
}

func (s *Server) corsMiddleware() gin.HandlerFunc {
	allowed := map[string]bool{}
	for _, o := range s.cfg.CORSOrigins {
		allowed[strings.TrimRight(o, "/")] = true
	}
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" && allowed[strings.TrimRight(origin, "/")] {
			h := c.Writer.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Credentials", "true")
			h.Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
			h.Set("Access-Control-Allow-Headers", "Content-Type")
			h.Add("Vary", "Origin")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func (s *Server) originCheckMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		method := c.Request.Method
		if method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions {
			c.Next()
			return
		}
		origin := c.GetHeader("Origin")
		if origin == "" {
			// Non-browser clients (curl, Go tests) are allowed. Browsers send Origin
			// for cross-origin state-changing requests.
			c.Next()
			return
		}
		originNorm := strings.TrimRight(origin, "/")
		if originNorm == s.requestOrigin(c) {
			c.Next()
			return
		}
		for _, o := range s.cfg.CORSOrigins {
			if originNorm == strings.TrimRight(o, "/") {
				c.Next()
				return
			}
		}
		writeError(c, http.StatusForbidden, "csrf_rejected", "cross-origin request rejected")
		c.Abort()
	}
}

func (s *Server) requestOrigin(c *gin.Context) string {
	scheme := "http"
	if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + c.Request.Host
}

func (s *Server) bodyLimitMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		limit := s.cfg.MaxBodyBytes
		if c.Request.URL.Path == "/api/v1/universes/import" {
			limit = s.cfg.MaxImportBytes
		}
		if c.Request.ContentLength > limit {
			writeError(c, http.StatusRequestEntityTooLarge, "payload_too_large", fmt.Sprintf("request body exceeds the %d byte limit", limit))
			c.Abort()
			return
		}
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		}
		c.Next()
	}
}

func (s *Server) authRateLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		key := c.ClientIP()
		if !s.rl.allow(key, 30, time.Minute) {
			writeError(c, http.StatusTooManyRequests, "rate_limited", "too many authentication attempts; try again later")
			c.Abort()
			return
		}
		c.Next()
	}
}

func (s *Server) requireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(sessionCookie)
		if err != nil || token == "" {
			writeError(c, http.StatusUnauthorized, "unauthorized", "authentication required")
			c.Abort()
			return
		}
		u, err := s.store.GetSessionUser(c.Request.Context(), auth.HashToken(token))
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				clearSessionCookie(c, s.cfg.CookieSecure)
				writeError(c, http.StatusUnauthorized, "unauthorized", "session expired or invalid")
			} else {
				s.internalError(c, err)
			}
			c.Abort()
			return
		}
		c.Set(userCtxKey, u)
		c.Next()
	}
}

func currentUser(c *gin.Context) store.User {
	v, _ := c.Get(userCtxKey)
	u, _ := v.(store.User)
	return u
}

// ---- response helpers ----

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string          `json:"code"`
	Message string          `json:"message"`
	Details json.RawMessage `json:"details,omitempty"`
}

func writeError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, errorBody{Error: errorDetail{Code: code, Message: message}})
}

func writeValidationError(c *gin.Context, err error) {
	var ve *engine.ValidationError
	if errors.As(err, &ve) {
		details, _ := json.Marshal(ve.Errors)
		c.AbortWithStatusJSON(http.StatusBadRequest, errorBody{Error: errorDetail{
			Code: "validation_error", Message: "validation failed", Details: details,
		}})
		return
	}
	writeError(c, http.StatusBadRequest, "validation_error", err.Error())
}

func (s *Server) internalError(c *gin.Context, err error) {
	s.log.Error("internal error", "path", c.Request.URL.Path, "error", err)
	writeError(c, http.StatusInternalServerError, "internal_error", "internal server error")
}

func (s *Server) handleStoreError(c *gin.Context, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(c, http.StatusNotFound, "not_found", "resource not found")
		return
	}
	if errors.Is(err, store.ErrInvalid) {
		writeError(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	if errors.Is(err, store.ErrConflict) {
		writeError(c, http.StatusConflict, "conflict", err.Error())
		return
	}
	s.internalError(c, err)
}

func decodeJSON(c *gin.Context, dst any) error {
	if c.Request.Body == nil {
		return errors.New("request body is required")
	}
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return fmt.Errorf("request body too large")
		}
		if errors.Is(err, io.EOF) {
			return errors.New("request body is required")
		}
		return fmt.Errorf("invalid JSON: %v", err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

func decodeOptionalJSON(c *gin.Context, dst any) error {
	if c.Request.Body == nil {
		return nil
	}
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return fmt.Errorf("invalid JSON: %v", err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

func parseUUIDParam(c *gin.Context, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil {
		writeError(c, http.StatusBadRequest, "invalid_id", fmt.Sprintf("%s must be a valid UUID", name))
		return uuid.Nil, false
	}
	return id, true
}

func (s *Server) ownedUniverse(c *gin.Context, id uuid.UUID) (store.Universe, bool) {
	u, err := s.store.GetUniverse(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(c, http.StatusNotFound, "not_found", "universe not found")
		} else {
			s.internalError(c, err)
		}
		return store.Universe{}, false
	}
	if u.OwnerID != currentUser(c).ID {
		writeError(c, http.StatusNotFound, "not_found", "universe not found")
		return store.Universe{}, false
	}
	return u, true
}

func (s *Server) ownedTimeline(c *gin.Context, id uuid.UUID) (store.Timeline, store.Universe, bool) {
	t, err := s.store.GetTimeline(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(c, http.StatusNotFound, "not_found", "timeline not found")
		} else {
			s.internalError(c, err)
		}
		return store.Timeline{}, store.Universe{}, false
	}
	u, err := s.store.GetUniverse(c.Request.Context(), t.UniverseID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(c, http.StatusNotFound, "not_found", "timeline not found")
		} else {
			s.internalError(c, err)
		}
		return store.Timeline{}, store.Universe{}, false
	}
	if u.OwnerID != currentUser(c).ID {
		writeError(c, http.StatusNotFound, "not_found", "timeline not found")
		return store.Timeline{}, store.Universe{}, false
	}
	return t, u, true
}

// ---- rate limiter ----

type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
}

type bucket struct {
	count int
	reset time.Time
}

func newRateLimiter() *rateLimiter {
	return &rateLimiter{buckets: make(map[string]*bucket)}
}

func (r *rateLimiter) allow(key string, limit int, window time.Duration) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	if len(r.buckets) > 10000 {
		for k, b := range r.buckets {
			if now.After(b.reset) {
				delete(r.buckets, k)
			}
		}
	}
	b, ok := r.buckets[key]
	if !ok || now.After(b.reset) {
		r.buckets[key] = &bucket{count: 1, reset: now.Add(window)}
		return true
	}
	if b.count >= limit {
		return false
	}
	b.count++
	return true
}

// ---- health ----

func (s *Server) handleHealthz(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (s *Server) handleReadyz(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Pool.Ping(ctx); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "not_ready", "database": "unavailable"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ready", "database": "ok"})
}

// ContentTypeJSON helper for tests.
func isJSONRequest(c *gin.Context) bool {
	ct := c.GetHeader("Content-Type")
	if ct == "" {
		return true
	}
	mt, _, err := mime.ParseMediaType(ct)
	return err == nil && mt == "application/json"
}
