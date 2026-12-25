package api_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"chronos/internal/config"
)

func TestAuthentication(t *testing.T) {
	e := newEnv(t)
	alice := e.register("alice@example.test")

	var me session
	alice.do("GET", "/api/v1/auth/me", nil, 200, &me)
	if me.User.Email != "alice@example.test" || me.CSRFToken != alice.csrf {
		t.Fatalf("me = %+v", me)
	}

	anon := e.anonymous()
	anon.expectError("GET", "/api/v1/auth/me", nil, 401, "unauthenticated")
	anon.expectError("GET", "/api/v1/universes", nil, 401, "unauthenticated")
	anon.expectError("POST", "/api/v1/auth/register",
		obj{"email": "ALICE@example.test", "password": password, "displayName": "x"}, 409, "email_taken")
	anon.expectError("POST", "/api/v1/auth/register",
		obj{"email": "bob@example.test", "password": "short", "displayName": "x"}, 422, "validation_failed")
	anon.expectError("POST", "/api/v1/auth/register",
		obj{"email": "not-an-address", "password": password, "displayName": "x"}, 422, "validation_failed")
	anon.expectError("POST", "/api/v1/auth/register",
		obj{"email": "bob@example.test", "password": password, "displayName": "x", "admin": true}, 400, "invalid_json")
	anon.expectError("POST", "/api/v1/auth/login",
		obj{"email": "alice@example.test", "password": "wrong password!"}, 401, "invalid_credentials")
	anon.expectError("POST", "/api/v1/auth/login",
		obj{"email": "nobody@example.test", "password": password}, 401, "invalid_credentials")

	// Credentials are never stored in clear text.
	var hash string
	var tokens int
	ctx := context.Background()
	if err := e.pool.QueryRow(ctx, `SELECT password_hash FROM users`).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") || strings.Contains(hash, password) {
		t.Fatalf("unexpected password hash %q", hash)
	}
	cookie := sessionCookieValue(t, alice)
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM sessions WHERE token_hash = convert_to($1, 'UTF8')`, cookie).
		Scan(&tokens); err != nil || tokens != 0 {
		t.Fatalf("session token stored in clear: %d %v", tokens, err)
	}

	alice.do("POST", "/api/v1/auth/logout", nil, 204, nil)
	alice.expectError("GET", "/api/v1/auth/me", nil, 401, "unauthenticated")
}

func sessionCookieValue(t *testing.T, c *client) string {
	t.Helper()
	u, _ := url.Parse(c.e.server.URL)
	for _, cookie := range c.http.Jar.Cookies(u) {
		if cookie.Name == "chronos_session" {
			return cookie.Value
		}
	}
	t.Fatal("no session cookie")
	return ""
}

func TestCookieAttributesAndSecurityHeaders(t *testing.T) {
	e := newEnv(t)
	status, body, header := e.anonymous().request("POST", "/api/v1/auth/register",
		obj{"email": "a@example.test", "password": password, "displayName": "a"},
		map[string]string{"X-Forwarded-Proto": "https"})
	if status != http.StatusCreated {
		t.Fatalf("status %d %s", status, body)
	}
	cookie := header.Get("Set-Cookie")
	for _, attribute := range []string{"HttpOnly", "Secure", "SameSite=Strict"} {
		if !strings.Contains(cookie, attribute) {
			t.Errorf("cookie %q lacks %s", cookie, attribute)
		}
	}
	for name, want := range map[string]string{
		"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Cache-Control": "no-store",
	} {
		if got := header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if header.Get("Access-Control-Allow-Origin") != "" {
		t.Error("CORS must not be open by default")
	}
}

func TestCSRFAndOriginProtection(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.AllowedOrigins = []string{"https://ui.example.test"} })
	alice := e.register("alice@example.test")
	body := obj{"name": "U"}

	token := alice.csrf
	alice.csrf = ""
	alice.expectError("POST", "/api/v1/universes", body, 403, "csrf_failed")
	alice.csrf = "forged"
	alice.expectError("POST", "/api/v1/universes", body, 403, "csrf_failed")
	alice.csrf = token

	status, data, _ := alice.request("POST", "/api/v1/universes", body, map[string]string{"Origin": "https://evil.example"})
	if status != 403 || !strings.Contains(string(data), "origin_rejected") {
		t.Fatalf("foreign origin: %d %s", status, data)
	}
	status, _, header := alice.request("POST", "/api/v1/universes", body, map[string]string{"Origin": "https://ui.example.test"})
	if status != 201 || header.Get("Access-Control-Allow-Origin") != "https://ui.example.test" {
		t.Fatalf("allowed origin: %d %v", status, header)
	}
	status, _, _ = alice.request("POST", "/api/v1/universes", body, map[string]string{"Origin": e.server.URL})
	if status != 201 {
		t.Fatalf("same origin rejected: %d", status)
	}

	// Simple form content types cannot reach state-changing handlers.
	status, _, _ = e.anonymous().request("POST", "/api/v1/auth/login", []byte(`{}`), map[string]string{"Content-Type": "text/plain"})
	if status != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain login: %d", status)
	}
}

func TestProfileAndPasswordChange(t *testing.T) {
	e := newEnv(t)
	alice := e.register("alice@example.test")
	other := e.anonymous()
	var s session
	other.do("POST", "/api/v1/auth/login", obj{"email": "alice@example.test", "password": password}, 200, &s)

	alice.do("PATCH", "/api/v1/auth/me", obj{"displayName": "Alice A."}, 200, nil)
	alice.expectError("POST", "/api/v1/auth/password",
		obj{"currentPassword": "nope nope nope", "newPassword": "another long secret"}, 422, "validation_failed")
	alice.do("POST", "/api/v1/auth/password",
		obj{"currentPassword": password, "newPassword": "another long secret"}, 204, nil)

	alice.do("GET", "/api/v1/auth/me", nil, 200, &s)
	if s.User.DisplayName != "Alice A." {
		t.Fatalf("display name = %q", s.User.DisplayName)
	}
	other.expectError("GET", "/api/v1/auth/me", nil, 401, "unauthenticated")
	e.anonymous().do("POST", "/api/v1/auth/login",
		obj{"email": "alice@example.test", "password": "another long secret"}, 200, nil)
}

func TestLoginRateLimit(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.AuthRatePerMinute = 20 })
	anon := e.anonymous()
	body := obj{"email": "victim@example.test", "password": "wrong password!"}
	for range 5 {
		anon.expectError("POST", "/api/v1/auth/login", body, 401, "invalid_credentials")
	}
	anon.expectError("POST", "/api/v1/auth/login", body, 429, "rate_limited")
}

// Every protected route must refuse strangers, whatever their role elsewhere.
func TestAuthorizationAndSharing(t *testing.T) {
	e := newEnv(t)
	e.startWorkers(nil)
	owner := e.register("owner@example.test")
	stranger := e.register("stranger@example.test")

	u, root := owner.universe("Private", definition(faction("alpha")))
	j := owner.simulate(root.ID, 2)
	owner.wait(j.ID)
	child := owner.fork(root.ID, 1, "Branch", nil)

	var exported obj
	owner.do("GET", "/api/v1/universes/"+u.ID+"/export", nil, 200, &exported)

	event := obj{"id": "e1", "name": "E", "trigger": obj{"type": "scheduled", "tick": 50},
		"effects": []obj{{"type": "food", "faction": "alpha", "delta": 1}}}
	reads := []string{
		"/api/v1/universes/" + u.ID,
		"/api/v1/universes/" + u.ID + "/timelines",
		"/api/v1/universes/" + u.ID + "/export",
		"/api/v1/timelines/" + root.ID,
		"/api/v1/timelines/" + root.ID + "/snapshots",
		"/api/v1/timelines/" + root.ID + "/snapshots/1",
		"/api/v1/timelines/" + root.ID + "/events",
		"/api/v1/timelines/" + root.ID + "/jobs",
		"/api/v1/jobs/" + j.ID,
		"/api/v1/jobs/" + j.ID + "/stream",
	}
	writes := []struct {
		method, path string
		body         any
	}{
		{"PATCH", "/api/v1/universes/" + u.ID, obj{"name": "stolen"}},
		{"DELETE", "/api/v1/universes/" + u.ID, nil},
		{"POST", "/api/v1/universes/" + u.ID + "/duplicate", nil},
		{"POST", "/api/v1/universes/" + u.ID + "/archive", nil},
		{"POST", "/api/v1/universes/" + u.ID + "/restore", nil},
		{"POST", "/api/v1/universes/" + u.ID + "/timelines", obj{"name": "x"}},
		{"POST", "/api/v1/universes/" + u.ID + "/shares", obj{"email": "stranger@example.test"}},
		{"PATCH", "/api/v1/timelines/" + root.ID, obj{"name": "x"}},
		{"DELETE", "/api/v1/timelines/" + child.ID, nil},
		{"POST", "/api/v1/timelines/" + root.ID + "/fork", obj{"tick": 0, "name": "x"}},
		{"POST", "/api/v1/timelines/" + root.ID + "/simulate", obj{"ticks": 1}},
		{"POST", "/api/v1/timelines/" + root.ID + "/events", event},
		{"DELETE", "/api/v1/timelines/" + root.ID + "/events/e1", nil},
		{"POST", "/api/v1/jobs/" + j.ID + "/cancel", nil},
	}
	compare := obj{"timelineIds": []string{root.ID, child.ID}}

	anon := e.anonymous()
	for _, path := range reads {
		anon.expectError("GET", path, nil, 401, "unauthenticated")
		stranger.expectError("GET", path, nil, 404, "not_found")
	}
	for _, w := range writes {
		anon.expectError(w.method, w.path, w.body, 401, "unauthenticated")
		stranger.expectError(w.method, w.path, w.body, 404, "not_found")
	}
	stranger.expectError("POST", "/api/v1/compare", compare, 404, "not_found")
	stranger.expectError("POST", "/api/v1/timelines/"+root.ID+"/replay", nil, 404, "not_found")

	// A read-only share grants reading and nothing else.
	owner.do("POST", "/api/v1/universes/"+u.ID+"/shares", obj{"email": "Stranger@example.test"}, 204, nil)
	viewer := stranger
	for _, path := range reads {
		viewer.do("GET", path, nil, 200, nil)
	}
	viewer.do("POST", "/api/v1/compare", compare, 200, nil)
	viewer.do("POST", "/api/v1/timelines/"+root.ID+"/replay", nil, 200, nil)
	for _, w := range writes {
		viewer.expectError(w.method, w.path, w.body, 403, "read_only")
	}
	viewer.expectError("GET", "/api/v1/universes/"+u.ID+"/shares", nil, 403, "read_only")
	var list struct{ Universes []universe }
	viewer.do("GET", "/api/v1/universes", nil, 200, &list)
	if len(list.Universes) != 1 || list.Universes[0].Role != "viewer" {
		t.Fatalf("viewer list = %+v", list.Universes)
	}

	owner.do("DELETE", "/api/v1/universes/"+u.ID+"/shares/"+viewer.id, nil, 204, nil)
	viewer.expectError("GET", "/api/v1/universes/"+u.ID, nil, 404, "not_found")
}
