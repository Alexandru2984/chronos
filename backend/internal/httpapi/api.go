package httpapi

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/chronos-lab/chronos/backend/internal/auth"
	"github.com/chronos-lab/chronos/backend/internal/store"
	"github.com/chronos-lab/chronos/backend/internal/worker"
	"github.com/gin-gonic/gin"
)

type Server struct {
	Store    *store.Store
	Worker   *worker.Manager
	MaxTicks int
}

func New(st *store.Store, wm *worker.Manager, maxTicks int) *Server {
	return &Server{Store: st, Worker: wm, MaxTicks: maxTicks}
}

func (s *Server) Register(r *gin.Engine) {
	r.GET("/healthz", s.healthz)
	r.GET("/readyz", s.readyz)

	api := r.Group("/api/v1")
	{
		api.POST("/auth/register", s.register)
		api.POST("/auth/login", s.login)
		api.POST("/auth/logout", s.logout)
		api.GET("/auth/me", s.requireAuth, s.me)

		api.GET("/universes", s.requireAuth, s.listUniverses)
		api.POST("/universes", s.requireAuth, s.createUniverse)
		api.POST("/universes/import", s.requireAuth, s.importUniverse)
		api.GET("/universes/:id", s.requireAuth, s.getUniverse)
		api.PATCH("/universes/:id", s.requireAuth, s.patchUniverse)
		api.DELETE("/universes/:id", s.requireAuth, s.deleteUniverse)
		api.GET("/universes/:id/export", s.requireAuth, s.exportUniverse)
		api.POST("/universes/:id/share", s.requireAuth, s.shareUniverse)
		api.GET("/universes/:id/shares", s.requireAuth, s.listShares)
		api.POST("/universes/:id/duplicate", s.requireAuth, s.duplicateUniverse)

		api.GET("/universes/:id/timelines", s.requireAuth, s.listTimelines)
		api.POST("/universes/:id/timelines", s.requireAuth, s.createTimeline)

		api.GET("/timelines/:id", s.requireAuth, s.getTimeline)
		api.PATCH("/timelines/:id", s.requireAuth, s.patchTimeline)
		api.DELETE("/timelines/:id", s.requireAuth, s.deleteTimeline)
		api.POST("/timelines/:id/fork", s.requireAuth, s.forkTimeline)
		api.POST("/timelines/:id/simulate", s.requireAuth, s.simulate)
		api.GET("/timelines/:id/snapshots", s.requireAuth, s.listSnapshots)
		api.GET("/timelines/:id/snapshots/:tick", s.requireAuth, s.getSnapshot)
		api.GET("/timelines/:id/events", s.requireAuth, s.listEvents)
		api.POST("/timelines/:id/events", s.requireAuth, s.createEvent)

		api.GET("/jobs/:id", s.requireAuth, s.getJob)
		api.POST("/jobs/:id/cancel", s.requireAuth, s.cancelJob)
		api.GET("/jobs/:id/stream", s.requireAuth, s.streamJob)

		api.POST("/compare", s.requireAuth, s.compare)
	}
}

func (s *Server) healthz(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) }
func (s *Server) readyz(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	if err := s.Store.Pool.Ping(ctx); err != nil {
		c.JSON(503, gin.H{"status": "not_ready", "error": "db unavailable"})
		return
	}
	c.JSON(200, gin.H{"status": "ready"})
}

type apiError struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func errJSON(c *gin.Context, status int, code, msg string) {
	var e apiError
	e.Error.Code = code
	e.Error.Message = msg
	c.JSON(status, e)
}

func (s *Server) requireAuth(c *gin.Context) {
	token := ""
	if cookie, err := c.Cookie("chronos_session"); err == nil && cookie != "" {
		token = cookie
	}
	if token == "" {
		h := c.GetHeader("Authorization")
		if strings.HasPrefix(strings.ToLower(h), "bearer ") {
			token = strings.TrimSpace(h[7:])
		}
	}
	if token == "" {
		errJSON(c, 401, "unauthorized", "authentication required")
		c.Abort()
		return
	}
	hash := auth.HashToken(token)
	sess, err := s.Store.GetSessionByTokenHash(c.Request.Context(), hash)
	if err != nil {
		errJSON(c, 401, "unauthorized", "invalid or expired session")
		c.Abort()
		return
	}
	user, err := s.Store.GetUserByID(c.Request.Context(), sess.UserID)
	if err != nil {
		errJSON(c, 401, "unauthorized", "user not found")
		c.Abort()
		return
	}
	c.Set("user", user)
	c.Set("session_token", token)
	c.Next()
}

func currentUser(c *gin.Context) store.User {
	v, _ := c.Get("user")
	return v.(store.User)
}

func setSessionCookie(c *gin.Context, token string) {
	secure := false
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie("chronos_session", token, 7*24*3600, "/", "", secure, true)
}

func clearSessionCookie(c *gin.Context) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie("chronos_session", "", -1, "/", "", false, true)
}
