package api

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"chronos/backend/internal/auth"
	"chronos/backend/internal/config"
	"chronos/backend/internal/domain"
	"chronos/backend/internal/store"

	"github.com/gin-gonic/gin"
)

const (
	ctxUserKey      = "chronos_user"
	ctxTokenHashKey = "chronos_token_hash"
	ctxAuthViaKey   = "chronos_auth_via" // "cookie" | "bearer"

	DefaultMaxBodyBytes int64 = 1 << 20  // 1 MiB
	ImportMaxBodyBytes  int64 = 10 << 20 // 10 MiB
)

// ErrorEnvelope is the uniform JSON error structure returned across all endpoints.
type ErrorEnvelope struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func respondError(c *gin.Context, status int, code, msg string) {
	c.AbortWithStatusJSON(status, ErrorEnvelope{
		Error: ErrorDetail{
			Code:    code,
			Message: msg,
		},
	})
}

func respondStoreError(c *gin.Context, err error) {
	var maxBytesErr *http.MaxBytesError
	switch {
	case errors.As(err, &maxBytesErr):
		respondError(c, http.StatusRequestEntityTooLarge, "payload_too_large", "request body exceeds maximum allowed size")
	case errors.Is(err, store.ErrNotFound):
		respondError(c, http.StatusNotFound, "not_found", "requested resource was not found")
	case errors.Is(err, store.ErrForbidden):
		respondError(c, http.StatusForbidden, "forbidden", "you do not have permission to perform this action")
	case errors.Is(err, store.ErrActiveJobExists):
		respondError(c, http.StatusConflict, "active_job_conflict", err.Error())
	case errors.Is(err, store.ErrTimelineHasChildren):
		respondError(c, http.StatusConflict, "timeline_has_children", err.Error())
	case errors.Is(err, store.ErrConflict):
		respondError(c, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, store.ErrValidation):
		msg := strings.TrimPrefix(err.Error(), store.ErrValidation.Error()+": ")
		respondError(c, http.StatusBadRequest, "validation_error", msg)
	default:
		respondError(c, http.StatusInternalServerError, "internal_error", "an unexpected internal error occurred")
	}
}

func securityHeadersMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; font-src 'self' data:; frame-ancestors 'none'")
		c.Next()
	}
}

func corsMiddleware(allowedOrigins []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" && slices.Contains(allowedOrigins, origin) {
			h := c.Writer.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Vary", "Origin")
			h.Set("Access-Control-Allow-Credentials", "true")
			h.Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-CSRF-Token")
			h.Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
			if c.Request.Method == http.MethodOptions {
				c.AbortWithStatus(http.StatusNoContent)
				return
			}
		} else if c.Request.Method == http.MethodOptions && origin != "" {
			respondError(c, http.StatusForbidden, "cors_forbidden", "origin is not allowed")
			return
		}
		c.Next()
	}
}

func bodyLimitMiddleware(defaultMax, importMax int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil {
			limit := defaultMax
			if c.Request.URL.Path == "/api/v1/universes/import" {
				limit = importMax
			}
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		}
		c.Next()
	}
}

func authMiddleware(st store.Store, cfg config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		var rawToken string
		var authVia string

		authHeader := strings.TrimSpace(c.GetHeader("Authorization"))
		if strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
			rawToken = strings.TrimSpace(authHeader[7:])
			authVia = "bearer"
		} else if cookieVal, err := c.Cookie(auth.SessionCookieName); err == nil && strings.TrimSpace(cookieVal) != "" {
			rawToken = strings.TrimSpace(cookieVal)
			authVia = "cookie"
		}

		if rawToken == "" {
			respondError(c, http.StatusUnauthorized, "unauthorized", "authentication required")
			return
		}

		tokenHash := auth.HashToken(rawToken)
		_, user, err := st.GetSessionAndUser(c.Request.Context(), tokenHash)
		if err != nil {
			respondError(c, http.StatusUnauthorized, "unauthorized", "invalid or expired session")
			return
		}

		// Enforce session-bound CSRF token on state-changing requests authenticated via cookies.
		if authVia == "cookie" && isMutatingMethod(c.Request.Method) {
			csrfHeader := strings.TrimSpace(c.GetHeader(auth.CSRFHeaderName))
			if !auth.VerifyCSRFToken(cfg.CSRFSecret, tokenHash, csrfHeader) {
				respondError(c, http.StatusForbidden, "csrf_invalid", "missing or invalid X-CSRF-Token header")
				return
			}
		}

		c.Set(ctxUserKey, user)
		c.Set(ctxTokenHashKey, tokenHash)
		c.Set(ctxAuthViaKey, authVia)
		c.Next()
	}
}

func isMutatingMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func currentUser(c *gin.Context) domain.User {
	val, _ := c.Get(ctxUserKey)
	u, _ := val.(domain.User)
	return u
}

func currentTokenHash(c *gin.Context) string {
	val, _ := c.Get(ctxTokenHashKey)
	s, _ := val.(string)
	return s
}
