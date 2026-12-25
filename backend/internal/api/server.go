package api

import (
	_ "embed"
	"net/http"
	"strings"
	"sync"
	"time"

	"chronos/backend/internal/jobs"
	"chronos/backend/internal/store"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

const SessionCookie = "chronos_session"
const CSRFHeader = "X-Chronos-Request"
const CSRFValue = "chronos"

//go:embed openapi.yaml
var OpenAPISpec []byte

type Config struct {
	Store           *store.Store
	Jobs            *jobs.Manager
	SessionTTL      time.Duration
	CookieSecure    bool
	MaxBodyBytes    int64
	BcryptCost      int
	AllowedOrigins  []string
	RateLimitBucket int
}

type Server struct {
	cfg      Config
	rateMu   sync.Mutex
	attempts map[string]*rateEntry
}

type rateEntry struct {
	count   int
	resetAt time.Time
}

func NewServer(cfg Config) *Server {
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = 7 * 24 * time.Hour
	}
	if cfg.MaxBodyBytes <= 0 {
		cfg.MaxBodyBytes = 2 << 20
	}
	if cfg.BcryptCost < 4 || cfg.BcryptCost > 14 {
		cfg.BcryptCost = 12
	}
	if cfg.RateLimitBucket < 1 {
		cfg.RateLimitBucket = 10
	}
	return &Server{cfg: cfg, attempts: map[string]*rateEntry{}}
}

func (s *Server) Handler() http.Handler {
	if gin.Mode() != gin.TestMode {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(securityHeaders())
	r.Use(bodyLimit(s.cfg.MaxBodyBytes))
	if len(s.cfg.AllowedOrigins) > 0 {
		corsCfg := cors.Config{
			AllowOrigins:     s.cfg.AllowedOrigins,
			AllowMethods:     []string{"GET", "POST", "PATCH", "PUT", "DELETE", "OPTIONS"},
			AllowHeaders:     []string{"Content-Type", "Authorization", CSRFHeader},
			AllowCredentials: true,
			MaxAge:           12 * time.Hour,
		}
		r.Use(cors.New(corsCfg))
	}

	r.GET("/healthz", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
	r.GET("/readyz", func(c *gin.Context) {
		if err := s.cfg.Store.Ping(c.Request.Context()); err != nil {
			fail(c, http.StatusServiceUnavailable, "unavailable", "database unavailable")
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ready"})
	})

	v1 := r.Group("/api/v1")
	v1.Use(s.csrfGuard())
	v1.GET("/openapi.yaml", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/yaml", OpenAPISpec)
	})
	v1.POST("/auth/register", s.register)
	v1.POST("/auth/login", s.login)

	protected := v1.Group("")
	protected.Use(s.requireAuth())
	{
		protected.POST("/auth/logout", s.logout)
		protected.GET("/auth/me", s.me)
		protected.PATCH("/auth/me", s.updateProfile)

		protected.GET("/universes", s.listUniverses)
		protected.POST("/universes", s.createUniverse)
		protected.POST("/universes/import", s.importUniverse)
		protected.GET("/universes/:id", s.getUniverse)
		protected.PATCH("/universes/:id", s.patchUniverse)
		protected.PUT("/universes/:id", s.replaceUniverse)
		protected.DELETE("/universes/:id", s.deleteUniverse)
		protected.POST("/universes/:id/duplicate", s.duplicateUniverse)
		protected.POST("/universes/:id/archive", s.setArchive)
		protected.GET("/universes/:id/export", s.exportUniverse)
		protected.GET("/universes/:id/shares", s.listShares)
		protected.POST("/universes/:id/shares", s.addShare)
		protected.DELETE("/universes/:id/shares/:userId", s.removeShare)
		protected.GET("/universes/:id/timelines", s.listTimelines)
		protected.POST("/universes/:id/timelines", s.createTimeline)

		protected.GET("/timelines", s.listAccessibleTimelines)
		protected.GET("/timelines/:id", s.getTimeline)
		protected.PATCH("/timelines/:id", s.patchTimeline)
		protected.DELETE("/timelines/:id", s.deleteTimeline)
		protected.PUT("/timelines/:id/rules", s.putTimelineRules)
		protected.POST("/timelines/:id/fork", s.forkTimeline)
		protected.POST("/timelines/:id/simulate", s.simulateTimeline)
		protected.GET("/timelines/:id/snapshots", s.listSnapshots)
		protected.GET("/timelines/:id/snapshots/:tick", s.getSnapshot)
		protected.GET("/timelines/:id/events", s.listTimelineEvents)
		protected.POST("/timelines/:id/events", s.addTimelineEvent)
		protected.PATCH("/timelines/:id/events/:eventId", s.updateTimelineEvent)
		protected.DELETE("/timelines/:id/events/:eventId", s.deleteTimelineEvent)
		protected.GET("/timelines/:id/executions", s.listExecutions)

		protected.GET("/jobs/:id", s.getJob)
		protected.POST("/jobs/:id/cancel", s.cancelJob)
		protected.GET("/jobs/:id/stream", s.streamJob)
		protected.POST("/compare", s.compare)
	}
	return r
}

func securityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		c.Next()
	}
}

func bodyLimit(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.ContentLength > maxBytes {
			fail(c, http.StatusRequestEntityTooLarge, "payload_too_large", "request body too large")
			return
		}
		c.Next()
	}
}

// csrfGuard rejects state-changing requests without the custom application
// header and validates Origin/Referer host when present. Combined with
// SameSite=Strict HttpOnly session cookies this prevents cross-site writes.
func (s *Server) csrfGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead || c.Request.Method == http.MethodOptions {
			c.Next()
			return
		}
		if c.GetHeader(CSRFHeader) != CSRFValue {
			fail(c, http.StatusForbidden, "csrf", "missing CSRF request header")
			return
		}
		origin := c.GetHeader("Origin")
		if origin == "" {
			origin = c.GetHeader("Referer")
		}
		if origin != "" {
			host := c.Request.Host
			if !sameOrigin(origin, host) && !allowedOrigin(origin, s.cfg.AllowedOrigins) {
				fail(c, http.StatusForbidden, "csrf", "origin not allowed")
				return
			}
		}
		c.Next()
	}
}

func sameOrigin(origin, host string) bool {
	rest := strings.TrimPrefix(strings.TrimPrefix(origin, "https://"), "http://")
	return rest == host
}

func allowedOrigin(origin string, allowed []string) bool {
	for _, a := range allowed {
		if a == "*" {
			continue
		}
		if a == origin {
			return true
		}
	}
	return false
}

func (s *Server) requireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(SessionCookie)
		if err != nil || token == "" {
			fail(c, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		user, sess, err := s.cfg.Store.GetSessionUser(c.Request.Context(), token)
		if err != nil {
			fail(c, http.StatusUnauthorized, "unauthorized", "invalid or expired session")
			return
		}
		c.Set("user", user)
		c.Set("session", sess)
		c.Set("token", token)
		c.Next()
	}
}

func currentUser(c *gin.Context) store.User {
	return c.MustGet("user").(store.User)
}

func (s *Server) allowIP(key string) bool {
	s.rateMu.Lock()
	defer s.rateMu.Unlock()
	now := time.Now()
	if len(s.attempts) > 5000 {
		for k, v := range s.attempts {
			if v.resetAt.Before(now) {
				delete(s.attempts, k)
			}
		}
	}
	e := s.attempts[key]
	if e == nil || e.resetAt.Before(now) {
		e = &rateEntry{resetAt: now.Add(15 * time.Minute)}
		s.attempts[key] = e
	}
	e.count++
	return e.count <= s.cfg.RateLimitBucket
}

func (s *Server) resetIP(key string) {
	s.rateMu.Lock()
	delete(s.attempts, key)
	s.rateMu.Unlock()
}
