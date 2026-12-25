package api

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"chronos/internal/config"
	"chronos/internal/service"
	"chronos/internal/sim"
)

const (
	sessionCookie = "chronos_session"
	csrfHeader    = "X-CSRF-Token"
	userKey       = "chronos.user"
	tokenKey      = "chronos.token"

	bodyLimit       = 2 << 20
	importBodyLimit = 32 << 20
)

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string           `json:"code"`
	Message string           `json:"message"`
	Details []sim.FieldError `json:"details,omitempty"`
}

func writeError(c *gin.Context, status int, code, message string, details []sim.FieldError) {
	c.AbortWithStatusJSON(status, errorBody{errorDetail{Code: code, Message: message, Details: details}})
}

var statusByKind = map[service.Kind]int{
	service.KindInvalid:       http.StatusBadRequest,
	service.KindUnauthorized:  http.StatusUnauthorized,
	service.KindForbidden:     http.StatusForbidden,
	service.KindNotFound:      http.StatusNotFound,
	service.KindConflict:      http.StatusConflict,
	service.KindUnprocessable: http.StatusUnprocessableEntity,
	service.KindLimit:         http.StatusTooManyRequests,
}

// fail maps a service error to a response. Unknown errors are logged and
// reported without internal detail.
func fail(c *gin.Context, err error) {
	var known *service.Error
	if errors.As(err, &known) {
		writeError(c, statusByKind[known.Kind], known.Code, known.Message, known.Details)
		return
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		writeError(c, http.StatusServiceUnavailable, "timeout", "the request took too long", nil)
		return
	}
	slog.Error("request failed", "method", c.Request.Method, "route", c.FullPath(), "error", err)
	writeError(c, http.StatusInternalServerError, "internal", "an internal error occurred", nil)
}

// decode reads exactly one JSON value, rejecting unknown fields and bodies over
// the limit. It writes the error response itself.
func decode(c *gin.Context, target any, limit int64) bool {
	if mediaType := strings.TrimSpace(strings.Split(c.ContentType(), ";")[0]); mediaType != "application/json" {
		writeError(c, http.StatusUnsupportedMediaType, "unsupported_media_type", "send application/json", nil)
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, limit))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(target)
	if err == nil {
		if _, extra := decoder.Token(); extra != io.EOF {
			err = errors.New("unexpected data after the JSON value")
		}
	}
	if err == nil {
		return true
	}
	var tooLarge *http.MaxBytesError
	var typeError *json.UnmarshalTypeError
	switch {
	case errors.As(err, &tooLarge):
		writeError(c, http.StatusRequestEntityTooLarge, "body_too_large", "the request body is too large", nil)
	case errors.As(err, &typeError):
		writeError(c, http.StatusBadRequest, "invalid_json", "a value has the wrong type",
			[]sim.FieldError{{Field: typeError.Field, Message: "expected " + typeError.Type.String()}})
	case strings.HasPrefix(err.Error(), "json: unknown field"):
		writeError(c, http.StatusBadRequest, "invalid_json", strings.TrimPrefix(err.Error(), "json: "), nil)
	default:
		writeError(c, http.StatusBadRequest, "invalid_json", "the request body is not valid JSON", nil)
	}
	return false
}

func pathID(c *gin.Context, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil {
		writeError(c, http.StatusNotFound, "not_found", "resource not found", nil)
		return id, false
	}
	return id, true
}

func recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				if r == http.ErrAbortHandler {
					panic(r)
				}
				slog.Error("panic", "route", c.FullPath(), "panic", r, "stack", string(debug.Stack()))
				writeError(c, http.StatusInternalServerError, "internal", "an internal error occurred", nil)
			}
		}()
		c.Next()
	}
}

func securityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Cache-Control", "no-store")
		c.Next()
	}
}

func unsafeMethod(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}

// originGuard grants CORS only to configured origins and rejects state-changing
// requests from any other foreign origin.
func originGuard(allowed []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin == "" {
			c.Next()
			return
		}
		listed := slices.Contains(allowed, origin)
		if listed {
			h := c.Writer.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Credentials", "true")
			h.Set("Vary", "Origin")
			if c.Request.Method == http.MethodOptions {
				h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
				h.Set("Access-Control-Allow-Headers", "Content-Type, "+csrfHeader)
				h.Set("Access-Control-Max-Age", "600")
				c.AbortWithStatus(http.StatusNoContent)
				return
			}
		}
		if unsafeMethod(c.Request.Method) && !listed {
			parsed, err := url.Parse(origin)
			if err != nil || parsed.Host == "" || !strings.EqualFold(parsed.Host, c.Request.Host) {
				writeError(c, http.StatusForbidden, "origin_rejected", "cross-origin request rejected", nil)
				return
			}
		}
		c.Next()
	}
}

// csrfToken is derived from the session token, which scripts cannot read, so it
// needs no separate storage.
func csrfToken(sessionToken string) string {
	sum := sha256.Sum256([]byte("chronos-csrf:" + sessionToken))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (s *Server) authenticate() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(sessionCookie)
		if err != nil {
			writeError(c, http.StatusUnauthorized, "unauthenticated", "sign in to continue", nil)
			return
		}
		user, err := s.svc.Authenticate(c.Request.Context(), token)
		if err != nil {
			fail(c, err)
			return
		}
		if unsafeMethod(c.Request.Method) &&
			subtle.ConstantTimeCompare([]byte(c.GetHeader(csrfHeader)), []byte(csrfToken(token))) != 1 {
			writeError(c, http.StatusForbidden, "csrf_failed", "missing or invalid CSRF token", nil)
			return
		}
		c.Set(userKey, user)
		c.Set(tokenKey, token)
		c.Next()
	}
}

func currentUser(c *gin.Context) service.User {
	return c.MustGet(userKey).(service.User)
}

func (s *Server) secureCookie(c *gin.Context) bool {
	switch s.cfg.CookieSecure {
	case config.CookieAlways:
		return true
	case config.CookieNever:
		return false
	}
	return c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https"
}

func (s *Server) setSession(c *gin.Context, session service.Session) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: sessionCookie, Value: session.Token, Path: "/", Expires: session.ExpiresAt,
		HttpOnly: true, Secure: s.secureCookie(c), SameSite: http.SameSiteStrictMode,
	})
}

func (s *Server) clearSession(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: s.secureCookie(c), SameSite: http.SameSiteStrictMode,
	})
}

// limiter is a fixed window counter kept in memory. Losing it on restart is
// harmless.
type limiter struct {
	mu     sync.Mutex
	limit  int
	window time.Time
	counts map[string]int
}

func newLimiter(perMinute int) *limiter {
	return &limiter{limit: perMinute, counts: map[string]int{}}
}

func (l *limiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now := time.Now(); now.Sub(l.window) >= time.Minute {
		l.window, l.counts = now, map[string]int{}
	}
	// Refusing new keys once full keeps memory bounded under address spraying.
	if _, known := l.counts[key]; !known && len(l.counts) >= 10_000 {
		return false
	}
	l.counts[key]++
	return l.counts[key] <= l.limit
}

func tooManyAttempts(c *gin.Context) {
	c.Header("Retry-After", "60")
	writeError(c, http.StatusTooManyRequests, "rate_limited", "too many attempts; try again in a minute", nil)
}

func timeout(d time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		if strings.HasSuffix(c.FullPath(), "/stream") {
			c.Next()
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), d)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}
