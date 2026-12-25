package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"chronos/internal/store"

	"github.com/gin-gonic/gin"
)

type ctxKey int

const (
	ctxUserID ctxKey = iota
	ctxSession
	ctxCSRF
)

// securityHeaders sets baseline HTTP security headers.
func (s *Server) securityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'")
		c.Next()
	}
}

// requestSizeLimit bounds request bodies to the configured maximum.
func (s *Server) requestSizeLimit() gin.HandlerFunc {
	limit := s.cfg.MaxRequestBytes
	if limit <= 0 {
		limit = 8 << 20
	}
	return func(c *gin.Context) {
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		}
		c.Next()
	}
}

// cors applies a restricted cross-origin policy. No origins are allowed by
// default; deployments may list explicit origins via CORS_ORIGINS.
func (s *Server) cors() gin.HandlerFunc {
	allowed := map[string]bool{}
	for _, o := range s.cfg.CORSOrigins {
		allowed[o] = true
	}
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" && allowed[origin] {
			h := c.Writer.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Credentials", "true")
			h.Set("Vary", "Origin")
			if c.Request.Method == http.MethodOptions {
				h.Set("Access-Control-Allow-Methods", "GET,POST,PATCH,DELETE,OPTIONS")
				h.Set("Access-Control-Allow-Headers", "Content-Type,X-CSRF-Token")
				h.Set("Access-Control-Max-Age", "600")
				c.AbortWithStatus(http.StatusNoContent)
				return
			}
		}
		c.Next()
	}
}

func digestToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

var publicAuthPaths = map[string]bool{
	"/api/v1/auth/register": true,
	"/api/v1/auth/login":    true,
}

// authMiddleware resolves the session cookie into the request context. Invalid
// or missing sessions leave the request anonymous; protected handlers enforce
// authentication explicitly.
func (s *Server) authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, err := c.Cookie(SessionCookieName)
		if err != nil || raw == "" {
			c.Next()
			return
		}
		sess, user, err := s.store.SessionByTokenHash(c.Request.Context(), digestToken(raw))
		if err != nil || sess.ExpiresAt.Before(time.Now()) {
			clearSessionCookies(c, s.cfg.CookieSecure)
			c.Next()
			return
		}
		c.Set(ctxUserID, user.ID)
		c.Set(ctxSession, sess)
		c.Set(ctxCSRF, sess.CSRFToken)
		c.Set("user", user)
		c.Next()
	}
}

// csrfMiddleware enforces the double-submit token for unsafe methods on
// authenticated requests.
func (s *Server) csrfMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead || c.Request.Method == http.MethodOptions {
			c.Next()
			return
		}
		if publicAuthPaths[c.Request.URL.Path] {
			c.Next()
			return
		}
		userID, _ := c.Get(ctxUserID)
		if userID == nil {
			respondError(c, errUnauthorized("authentication required"))
			c.Abort()
			return
		}
		expected, _ := c.Get(ctxCSRF)
		header := c.GetHeader(CSRFHeaderName)
		exp, _ := expected.(string)
		if exp == "" || header == "" || !strings.EqualFold(header, exp) {
			respondError(c, newAPIError(http.StatusForbidden, CodeForbidden, "missing or invalid CSRF token"))
			c.Abort()
			return
		}
		c.Next()
	}
}

func clearSessionCookies(c *gin.Context, secure bool) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(SessionCookieName, "", -1, "/", "", secure, true)
	c.SetCookie(CSRFCookieName, "", -1, "/", "", secure, false)
}

func setSessionCookies(c *gin.Context, rawSession, csrf string, expires time.Time, secure bool) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(SessionCookieName, rawSession, int(time.Until(expires).Seconds()), "/", "", secure, true)
	c.SetCookie(CSRFCookieName, csrf, int(time.Until(expires).Seconds()), "/", "", secure, false)
}

// currentUser returns the authenticated user from the context.
func currentUser(c *gin.Context) (*store.User, bool) {
	v, ok := c.Get("user")
	if !ok {
		return nil, false
	}
	u, _ := v.(*store.User)
	return u, u != nil
}

// requireUser aborts unless a user is authenticated.
func requireUser(c *gin.Context) (*store.User, bool) {
	u, ok := currentUser(c)
	if !ok {
		respondError(c, errUnauthorized("authentication required"))
		return nil, false
	}
	return u, true
}

// --- authorization ------------------------------------------------------

// accessFor loads the caller's effective access to a universe.
func (s *Server) accessFor(c *gin.Context, universeID string) (string, bool) {
	u, ok := requireUser(c)
	if !ok {
		return "", false
	}
	access, err := s.store.UniverseAccess(c.Request.Context(), universeID, u.ID)
	if err != nil {
		respondError(c, errNotFound("universe not found"))
		return "", false
	}
	if access == "" {
		respondError(c, errNotFound("universe not found"))
		return "", false
	}
	return access, true
}

// requireRead enforces read access.
func (s *Server) requireRead(c *gin.Context, universeID string) (string, bool) {
	return s.accessFor(c, universeID)
}

// requireOwner enforces ownership for mutating operations.
func (s *Server) requireOwner(c *gin.Context, universeID string) (string, bool) {
	access, ok := s.accessFor(c, universeID)
	if !ok {
		return "", false
	}
	if access != "owner" {
		respondError(c, errForbidden("only the universe owner can perform this action"))
		return "", false
	}
	return access, true
}

// requireTimelineLoad loads a timeline and checks read access to its universe.
func (s *Server) requireTimelineLoad(c *gin.Context) (*store.Timeline, string, bool) {
	t, err := s.store.GetTimeline(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondError(c, errNotFound("timeline not found"))
		return nil, "", false
	}
	access, ok := s.requireRead(c, t.UniverseID)
	if !ok {
		return nil, "", false
	}
	return t, access, true
}

func withUserID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxUserID, id)
}
