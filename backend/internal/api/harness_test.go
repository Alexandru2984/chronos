package api_test

// Integration tests run the real router, service, workers and migrations
// against PostgreSQL. Set CHRONOS_TEST_DATABASE_URL to a server on which the
// role may create databases; each test gets its own database.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"chronos/internal/api"
	"chronos/internal/config"
	"chronos/internal/db"
	"chronos/internal/service"
)

type env struct {
	t      *testing.T
	pool   *pgxpool.Pool
	svc    *service.Service
	server *httptest.Server
	routes *api.Server

	mu     sync.Mutex
	stop   context.CancelFunc
	worker sync.WaitGroup
}

func databaseURL(t *testing.T, name string) (admin, scoped string) {
	t.Helper()
	admin = os.Getenv("CHRONOS_TEST_DATABASE_URL")
	if admin == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("CHRONOS_TEST_DATABASE_URL must be set in CI")
		}
		t.Skip("CHRONOS_TEST_DATABASE_URL is not set")
	}
	parsed, err := url.Parse(admin)
	if err != nil {
		t.Fatal("CHRONOS_TEST_DATABASE_URL must be a postgres:// URL")
	}
	parsed.Path = "/" + name
	return admin, parsed.String()
}

type option func(*config.Config)

// newEnv starts an application. Workers are started separately.
func newEnv(t *testing.T, options ...option) *env {
	t.Helper()
	suffix := make([]byte, 8)
	_, _ = rand.Read(suffix)
	name := "chronos_test_" + hex.EncodeToString(suffix)
	adminURL, scopedURL := databaseURL(t, name)

	ctx := context.Background()
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)")
		_ = admin.Close(ctx)
	})

	pool, err := db.Open(ctx, scopedURL, "", 20, 10*time.Second)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	cfg := config.Config{CookieSecure: config.CookieAuto, AuthRatePerMinute: 10_000, Limits: service.DefaultLimits()}
	for _, apply := range options {
		apply(&cfg)
	}
	svc := service.New(pool, cfg.Limits, time.Hour)
	routes := api.New(svc, cfg)
	server := httptest.NewServer(routes.Router())
	e := &env{t: t, pool: pool, svc: svc, server: server, routes: routes}
	t.Cleanup(func() {
		e.stopWorkers()
		routes.Shutdown()
		server.Close()
	})
	return e
}

func (e *env) startWorkers(hook func(context.Context, uuid.UUID, int64)) {
	e.mu.Lock()
	defer e.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	e.stop = cancel
	w := &service.Worker{Service: e.svc, Concurrency: 2, PollEvery: 20 * time.Millisecond, BeforeTick: hook}
	e.worker.Go(func() { w.Run(ctx) })
}

func (e *env) stopWorkers() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.stop != nil {
		e.stop()
		e.worker.Wait()
		e.stop = nil
	}
}

type client struct {
	e    *env
	http *http.Client
	csrf string
	id   string
}

func (e *env) anonymous() *client {
	jar, _ := cookiejar.New(nil)
	return &client{e: e, http: &http.Client{Jar: jar, Timeout: 30 * time.Second}}
}

const password = "correct horse battery"

func (e *env) register(email string) *client {
	e.t.Helper()
	c := e.anonymous()
	var out session
	c.do("POST", "/api/v1/auth/register", obj{"email": email, "password": password, "displayName": email}, 201, &out)
	c.csrf, c.id = out.CSRFToken, out.User.ID
	return c
}

type session struct {
	User      struct{ ID, Email, DisplayName string }
	CSRFToken string
}

type obj = map[string]any

func (c *client) request(method, path string, body any, headers map[string]string) (int, []byte, http.Header) {
	c.e.t.Helper()
	var reader io.Reader
	switch b := body.(type) {
	case nil:
	case []byte:
		reader = bytes.NewReader(b)
	default:
		data, err := json.Marshal(b)
		if err != nil {
			c.e.t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, c.e.server.URL+path, reader)
	if err != nil {
		c.e.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.e.t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		c.e.t.Fatal(err)
	}
	return res.StatusCode, data, res.Header
}

// do performs a request, requires the status and decodes the response.
func (c *client) do(method, path string, body any, status int, out any) {
	c.e.t.Helper()
	got, data, _ := c.request(method, path, body, nil)
	if got != status {
		c.e.t.Fatalf("%s %s = %d, want %d: %s", method, path, got, status, data)
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			c.e.t.Fatalf("%s %s: decode: %v: %s", method, path, err, data)
		}
	}
}

// expectError requires a status and an error code.
func (c *client) expectError(method, path string, body any, status int, code string) {
	c.e.t.Helper()
	var out struct {
		Error struct{ Code, Message string }
	}
	c.do(method, path, body, status, &out)
	if out.Error.Code != code {
		c.e.t.Fatalf("%s %s: error code %q (%s), want %q", method, path, out.Error.Code, out.Error.Message, code)
	}
}

type universe struct {
	ID, Name, Role string
	Revision       int64
	TimelineCount  int
	FactionCount   int
}

type timeline struct {
	ID          string
	UniverseID  string
	ParentID    *string
	ForkTick    int64
	CurrentTick int64
	Name        string
	Status      string
	Hash        string
}

type job struct {
	ID             string
	Status         string
	CompletedTicks int64
	TargetTick     int64
	Error          string
}

type snapshot struct {
	Tick  int64
	Hash  string
	State struct {
		Factions []struct {
			Key                                                        string
			Population, Food, Energy, Materials, Technology, Stability int64
		}
		Relationships []struct {
			Source, Target, Status string
			Score                  int64
		}
		Fired []string
	}
	Executions []struct {
		EventID string
		Tick    int64
	}
}

func faction(key string) obj {
	return obj{"key": key, "name": key, "population": 100, "food": 100, "energy": 100,
		"materials": 100, "technology": 10, "stability": 500}
}

func definition(factions ...obj) obj {
	return obj{"factions": factions}
}

// universe creates a universe and returns it with its root timeline.
func (c *client) universe(name string, def obj) (universe, timeline) {
	c.e.t.Helper()
	var u universe
	c.do("POST", "/api/v1/universes", obj{"name": name, "seed": 7, "definition": def}, 201, &u)
	return u, c.timelines(u.ID)[0]
}

func (c *client) timelines(universeID string) []timeline {
	c.e.t.Helper()
	var out struct{ Timelines []timeline }
	c.do("GET", "/api/v1/universes/"+universeID+"/timelines", nil, 200, &out)
	return out.Timelines
}

func (c *client) timeline(id string) timeline {
	c.e.t.Helper()
	var out timeline
	c.do("GET", "/api/v1/timelines/"+id, nil, 200, &out)
	return out
}

func (c *client) snapshot(timelineID string, tick int) snapshot {
	c.e.t.Helper()
	var out snapshot
	c.do("GET", "/api/v1/timelines/"+timelineID+"/snapshots/"+itoa(tick), nil, 200, &out)
	return out
}

func (c *client) simulate(timelineID string, ticks int) job {
	c.e.t.Helper()
	var j job
	c.do("POST", "/api/v1/timelines/"+timelineID+"/simulate", obj{"ticks": ticks}, 202, &j)
	return j
}

func (c *client) wait(jobID string) job {
	c.e.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		var j job
		c.do("GET", "/api/v1/jobs/"+jobID, nil, 200, &j)
		if j.Status == "succeeded" || j.Status == "failed" || j.Status == "cancelled" {
			return j
		}
		if time.Now().After(deadline) {
			c.e.t.Fatalf("job %s still %s", jobID, j.Status)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (c *client) advance(timelineID string, ticks int) {
	c.e.t.Helper()
	if j := c.wait(c.simulate(timelineID, ticks).ID); j.Status != "succeeded" {
		c.e.t.Fatalf("job %s: %s", j.Status, j.Error)
	}
}

func (c *client) fork(timelineID string, tick int, name string, extra obj) timeline {
	c.e.t.Helper()
	body := obj{"tick": tick, "name": name}
	for k, v := range extra {
		body[k] = v
	}
	var out timeline
	c.do("POST", "/api/v1/timelines/"+timelineID+"/fork", body, 201, &out)
	return out
}

func (c *client) verifyReplay(timelineID string) {
	c.e.t.Helper()
	var out struct {
		Verified         bool
		Hash, StoredHash string
	}
	c.do("POST", "/api/v1/timelines/"+timelineID+"/replay", nil, 200, &out)
	if !out.Verified || out.Hash != out.StoredHash || out.Hash == "" {
		c.e.t.Fatalf("replay of %s not verified: %+v", timelineID, out)
	}
}

func itoa(n int) string {
	data, _ := json.Marshal(n)
	return string(data)
}
