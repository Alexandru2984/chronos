package api

import (
	"net/http"
	"strings"

	"github.com/chronos/backend/internal/auth"
	"github.com/chronos/backend/internal/domain"
	"github.com/chronos/backend/internal/service"
	"github.com/gin-gonic/gin"
)

const (
	sessionCookieName = "chronos_session"
	csrfCookieName    = "chronos_csrf"
	csrfHeaderName    = "X-CSRF-Token"

	ctxKeyUser     = "auth_user"
	ctxKeySession  = "auth_session"
	ctxKeyViaCookie = "auth_via_cookie"
)

func SecurityHeadersMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Header("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		c.Header("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; font-src 'self' data:; frame-ancestors 'none'")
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
		if origin != "" && allowed[origin] {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Credentials", "true")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization, X-CSRF-Token")
			c.Header("Access-Control-Max-Age", "600")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func BodyLimitMiddleware(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		}
		c.Next()
	}
}

func AuthMiddleware(svc *service.ChronosService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var rawToken string
		viaCookie := false

		authHeader := c.GetHeader("Authorization")
		if strings.HasPrefix(authHeader, "Bearer ") {
			rawToken = strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		}
		if rawToken == "" {
			if cookie, err := c.Cookie(sessionCookieName); err == nil && cookie != "" {
				rawToken = cookie
				viaCookie = true
			}
		}

		if rawToken == "" {
			writeError(c, http.StatusUnauthorized, "unauthorized", "Authentication required")
			c.Abort()
			return
		}

		sess, user, err := svc.AuthenticateSession(c.Request.Context(), rawToken)
		if err != nil {
			writeError(c, http.StatusUnauthorized, "unauthorized", "Invalid or expired session")
			c.Abort()
			return
		}

		// Enforce server-verified CSRF token on state-changing cookie-authenticated requests.
		if viaCookie && isMutatingMethod(c.Request.Method) {
			csrfHeader := c.GetHeader(csrfHeaderName)
			if csrfHeader == "" || !auth.ConstantTimeHashEqual(auth.HashToken(csrfHeader), sess.CSRFTokenHash) {
				writeError(c, http.StatusForbidden, "csrf_invalid", "Missing or invalid CSRF token")
				c.Abort()
				return
			}
		}

		c.Set(ctxKeyUser, user)
		c.Set(ctxKeySession, sess)
		c.Set(ctxKeyViaCookie, viaCookie)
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
	v, _ := c.Get(ctxKeyUser)
	u, _ := v.(domain.User)
	return u
}

func currentSession(c *gin.Context) domain.Session {
	v, _ := c.Get(ctxKeySession)
	s, _ := v.(domain.Session)
	return s
}
