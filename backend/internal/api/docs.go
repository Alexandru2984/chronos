package api

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
)

func openAPIPath() string {
	candidates := []string{
		os.Getenv("OPENAPI_PATH"),
		"/app/api/openapi.yaml",
		"/app/openapi.yaml",
		filepath.Join("..", "..", "api", "openapi.yaml"),
		filepath.Join("api", "openapi.yaml"),
	}
	for _, p := range candidates {
		if p == "" {
			continue
		}
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func (s *Server) serveOpenAPI(c *gin.Context) {
	p := openAPIPath()
	if p == "" {
		respondError(c, errNotFound("OpenAPI specification not available"))
		return
	}
	data, err := os.ReadFile(p)
	if err != nil {
		respondError(c, errNotFound("OpenAPI specification not available"))
		return
	}
	c.Data(http.StatusOK, "application/yaml; charset=utf-8", data)
}

func (s *Server) serveDocs(c *gin.Context) {
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>Chronos API documentation</title>
<style>body{font-family:system-ui,sans-serif;margin:3rem auto;max-width:52rem;padding:0 1rem;color:#1c1c1c;line-height:1.6}
code{background:#f1f1f1;padding:.15rem .35rem;border-radius:4px}a{color:#0b5fff}</style></head>
<body><h1>Chronos REST API</h1>
<p>The machine-readable OpenAPI specification is served at <a href="/openapi.json">/openapi.json</a>.</p>
<h2>Quick start</h2>
<ol><li>Register with <code>POST /api/v1/auth/register</code>.</li>
<li>Login with <code>POST /api/v1/auth/login</code>; the response includes a CSRF token.</li>
<li>Send <code>X-CSRF-Token</code> on every mutating request.</li>
<li>Create a universe, configure factions/rules/events, then run <code>POST /api/v1/timelines/:id/simulate</code>.</li></ol>
<p>All endpoints are prefixed with <code>/api/v1</code>. Errors use the envelope
<code>{"error":{"code":"...","message":"..."}}</code>.</p>
</body></html>`))
}
