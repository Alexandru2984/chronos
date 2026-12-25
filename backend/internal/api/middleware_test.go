package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSecurityHeadersAndCORSMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(SecurityHeadersMiddleware())
	r.Use(CORSMiddleware([]string{"http://127.0.0.1:8080"}))
	r.Use(BodyLimitMiddleware(64))
	r.POST("/echo", func(c *gin.Context) {
		var body map[string]any
		if !bindJSON(c, &body) {
			return
		}
		c.JSON(http.StatusOK, body)
	})

	// Allowed origin preflight
	reqOpt := httptest.NewRequest(http.MethodOptions, "/echo", nil)
	reqOpt.Header.Set("Origin", "http://127.0.0.1:8080")
	recOpt := httptest.NewRecorder()
	r.ServeHTTP(recOpt, reqOpt)
	if recOpt.Code != http.StatusNoContent {
		t.Fatalf("expected 204 for preflight, got %d", recOpt.Code)
	}
	if recOpt.Header().Get("Access-Control-Allow-Origin") != "http://127.0.0.1:8080" {
		t.Fatalf("missing allowed CORS header")
	}
	if recOpt.Header().Get("X-Content-Type-Options") != "nosniff" || recOpt.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing security headers")
	}

	// Disallowed origin must not get ACAO header
	reqBad := httptest.NewRequest(http.MethodOptions, "/echo", nil)
	reqBad.Header.Set("Origin", "https://evil.example")
	recBad := httptest.NewRecorder()
	r.ServeHTTP(recBad, reqBad)
	if recBad.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("unexpected CORS header for disallowed origin")
	}

	// Body exceeding limit returns 413
	bigBody := append([]byte(`{"data":"`), append(bytes.Repeat([]byte("a"), 200), []byte(`"}`)...)...)
	reqBig := httptest.NewRequest(http.MethodPost, "/echo", bytes.NewReader(bigBody))
	recBig := httptest.NewRecorder()
	r.ServeHTTP(recBig, reqBig)
	if recBig.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized body, got %d", recBig.Code)
	}
}
