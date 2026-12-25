package api

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"github.com/chronos-sim/chronos/internal/config"
	"github.com/chronos-sim/chronos/internal/store"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	SessionCookieName = "chronos_session"
	CSRFCookieName    = "chronos_csrf"
	ctxUserKey        = "auth_user"
	ctxSessionKey     = "auth_session"
	ctxTokenHashKey   = "auth_token_hash"
)

type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func respondError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{
		"error": APIError{
			Code:    code,
			Message: message,
		},
	})
}

func mapStoreError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		respondError(c, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, store.ErrForbidden):
		respondError(c, http.StatusForbidden, "forbidden", "you do not have permission to perform this action")
	case errors.Is(err, store.ErrJobActive):
		respondError(c, http.StatusConflict, "job_active", err.Error())
	case errors.Is(err, store.ErrConflict):
		respondError(c, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, store.ErrValidation):
		respondError(c, http.StatusBadRequest, "validation_error", err.Error())
	default:
		respondError(c, http.StatusInternalServerError, "internal_error", "an internal error occurred")
	}
}

func SecurityHeadersMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Header("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		c.Header("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'")
		c.Next()
	}
}

func CORSMiddleware(allowedOrigins []string) gin.HandlerFunc {
	allowed := make(map[string]bool, len(allowedOrigins))
	for _, o := range allowedOrigins {
		allowed[strings.TrimRight(o, "/")] = true
	}
	return func(c *gin.Context) {
		origin := strings.TrimRight(c.GetHeader("Origin"), "/")
		if origin != "" {
			if allowed[origin] || isSameOrigin(origin, c.Request.Host) {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Vary", "Origin")
				c.Header("Access-Control-Allow-Credentials", "true")
				c.Header("Access-Control-Allow-Headers", "Content-Type, X-CSRF-Token")
				c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			}
		}
		if c.Request.Method == http.MethodOptions {
			if origin != "" && !allowed[origin] && !isSameOrigin(origin, c.Request.Host) {
				c.AbortWithStatus(http.StatusForbidden)
				return
			}
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func isSameOrigin(origin, host string) bool {
	if host == "" {
		return false
	}
	return origin == "http://"+host || origin == "https://"+host
}

func RequestSizeLimitMiddleware(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		}
		c.Next()
	}
}

func AuthMiddleware(st *store.Store, cfg config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		rawToken, err := c.Cookie(SessionCookieName)
		if err != nil || strings.TrimSpace(rawToken) == "" {
			respondError(c, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}
		tokenHash := HashToken(rawToken)
		sess, user, err := st.GetSessionWithUser(c.Request.Context(), tokenHash)
		if err != nil {
			respondError(c, http.StatusUnauthorized, "unauthorized", "invalid or expired session")
			return
		}

		// Enforce CSRF token on mutating requests
		switch c.Request.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			csrfHeader := c.GetHeader("X-CSRF-Token")
			if len(csrfHeader) == 0 || subtle.ConstantTimeCompare([]byte(csrfHeader), []byte(sess.CSRFToken)) != 1 {
				respondError(c, http.StatusForbidden, "csrf_invalid", "missing or invalid CSRF token")
				return
			}
		}

		c.Set(ctxUserKey, user)
		c.Set(ctxSessionKey, sess)
		c.Set(ctxTokenHashKey, tokenHash)
		c.Next()
	}
}

func currentUser(c *gin.Context) store.User {
	u, _ := c.Get(ctxUserKey)
	return u.(store.User)
}

func currentSession(c *gin.Context) store.Session {
	s, _ := c.Get(ctxSessionKey)
	return s.(store.Session)
}

func currentTokenHash(c *gin.Context) string {
	h, _ := c.Get(ctxTokenHashKey)
	return h.(string)
}

func parseUUIDParam(c *gin.Context, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil {
		respondError(c, http.StatusBadRequest, "invalid_id", "invalid UUID parameter: "+name)
		return uuid.Nil, false
	}
	return id, true
}

func GenerateRandomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func setSessionCookies(c *gin.Context, rawToken, csrfToken string, cfg config.Config) {
	maxAge := int(cfg.SessionTTL.Seconds())
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(SessionCookieName, rawToken, maxAge, "/", "", cfg.CookieSecure, true)
	c.SetCookie(CSRFCookieName, csrfToken, maxAge, "/", "", cfg.CookieSecure, false)
}

func clearSessionCookies(c *gin.Context, cfg config.Config) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(SessionCookieName, "", -1, "/", "", cfg.CookieSecure, true)
	c.SetCookie(CSRFCookieName, "", -1, "/", "", cfg.CookieSecure, false)
}
