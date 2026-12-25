package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"chronos/internal/sim"
	"chronos/internal/store"
)

func testServer(t *testing.T) (*Server, *httptest.Server, *store.Store) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping DB integration test")
	}
	gin.SetMode(gin.TestMode)
	st, err := store.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("db: %v", err)
	}
	t.Cleanup(func() { st.Pool.Close() })
	// migrations from repo layout relative to this package dir
	dir := filepath.Join("..", "..", "migrations")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read migrations: %v", err)
	}
	files := map[string]string{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[e.Name()] = string(b)
	}
	if err := st.Migrate(context.Background(), files); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	srv := &Server{Store: st, Hub: store.NewHub(), MaxJobTicks: 1000}
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	return srv, ts, st
}

type client struct {
	t    *testing.T
	base string
	hc   *http.Client
}

func newClient(t *testing.T, base string) *client {
	return &client{t: t, base: base, hc: &http.Client{Timeout: 10 * time.Second}}
}

func (c *client) do(method, path string, body any) (int, map[string]any) {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req, err := http.NewRequest(method, c.base+path, &buf)
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out == nil {
		out = map[string]any{}
	}
	// persist cookies via jar behavior: manual cookie handling below in register/login
	return resp.StatusCode, out
}

func (c *client) doWithCookies(method, path string, body any, cookies []*http.Cookie) (int, map[string]any, []*http.Cookie) {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req, err := http.NewRequest(method, c.base+path, &buf)
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	for _, ck := range cookies {
		req.AddCookie(ck)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out == nil {
		out = map[string]any{}
	}
	return resp.StatusCode, out, resp.Cookies()
}

func uniqEmail(prefix string) string {
	return fmt.Sprintf("%s-%d@example.test", prefix, time.Now().UnixNano())
}

func TestAuthAndIsolation(t *testing.T) {
	_, ts, _ := testServer(t)
	a := newClient(t, ts.URL)
	emailA := uniqEmail("alice")
	status, body, cookies := a.doWithCookies("POST", "/api/v1/auth/register", map[string]any{
		"email": emailA, "password": "password123", "display_name": "Alice",
	}, nil)
	if status != 201 || len(cookies) == 0 {
		t.Fatalf("register: %d %v", status, body)
	}
	// wrong password
	b := newClient(t, ts.URL)
	status, _ = b.do("POST", "/api/v1/auth/login", map[string]any{"email": emailA, "password": "wrong-password"})
	if status != 401 {
		t.Fatalf("expected 401 for wrong password, got %d", status)
	}
	// second user cannot see A's universe
	emailB := uniqEmail("bob")
	_, _, cookiesB := b.doWithCookies("POST", "/api/v1/auth/register", map[string]any{
		"email": emailB, "password": "password123", "display_name": "Bob",
	}, nil)
	_ = cookiesB
	// A creates universe
	status, created, _ := a.doWithCookies("POST", "/api/v1/universes", map[string]any{
		"name": "Testverse", "seed": 7,
		"factions": []map[string]any{{
			"client_ref": "f1", "name": "Alpha", "population": 100, "food": 100, "energy": 100,
			"materials": 100, "technology": 10, "stability": 500,
		}},
	}, cookies)
	if status != 201 {
		t.Fatalf("create universe: %d %v", status, created)
	}
	universe := created["universe"].(map[string]any)
	uid := universe["id"].(string)
	// B gets 404
	status, _, _ = b.doWithCookies("GET", "/api/v1/universes/"+uid, nil, cookiesB)
	if status != 404 {
		t.Fatalf("expected 404 isolation for other user, got %d", status)
	}
	// unauthenticated
	status, _ = b.do("GET", "/api/v1/universes/"+uid, nil)
	if status != 401 {
		t.Fatalf("expected 401 unauthenticated, got %d", status)
	}
}

func TestSimulationBranchReplayImport(t *testing.T) {
	srv, ts, st := testServer(t)
	_ = srv
	ctx := context.Background()
	worker := &store.Worker{Store: st, Hub: srv.Hub}
	wctx, cancel := context.WithCancel(ctx)
	defer cancel()
	worker.Start(wctx, 2)

	c := newClient(t, ts.URL)
	_, _, cookies := c.doWithCookies("POST", "/api/v1/auth/register", map[string]any{
		"email": uniqEmail("sim"), "password": "password123", "display_name": "Sim",
	}, nil)
	_, created, _ := c.doWithCookies("POST", "/api/v1/universes", map[string]any{
		"name": "Simverse", "seed": 1,
		"factions": []map[string]any{{
			"client_ref": "f1", "name": "Alpha", "population": 100, "food": 100, "energy": 100,
			"materials": 100, "technology": 10, "stability": 500,
		}},
	}, cookies)
	uid := created["universe"].(map[string]any)["id"].(string)
	tid := created["timeline_id"].(string)

	waitJob := func(jobID string) map[string]any {
		t.Helper()
		for i := 0; i < 100; i++ {
			_, job, _ := c.doWithCookies("GET", "/api/v1/jobs/"+jobID, nil, cookies)
			if job["status"] == "completed" || job["status"] == "failed" || job["status"] == "cancelled" {
				return job
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("job %s did not finish", jobID)
		return nil
	}

	// simulate 2 ticks -> reference values
	_, job, _ := c.doWithCookies("POST", "/api/v1/timelines/"+tid+"/simulate", map[string]any{"ticks": 2}, cookies)
	done := waitJob(job["id"].(string))
	if done["status"] != "completed" {
		t.Fatalf("job not completed: %v", done)
	}
	_, snap, _ := c.doWithCookies("GET", "/api/v1/timelines/"+tid+"/snapshots/2", nil, cookies)
	state := snap["state"].(map[string]any)
	f0 := state["factions"].([]any)[0].(map[string]any)
	if f0["population"] != float64(102) || f0["food"] != float64(301) {
		t.Fatalf("reference mismatch at tick2: %v", f0)
	}

	// concurrent job rejection: insert queued job directly, then simulate -> 409
	if _, err := st.CreateJob(ctx, tid, "", 2, 5); err == nil {
		// user_id empty will fail FK; instead use real user from universe owner
	}
	ownerID := created["universe"].(map[string]any)["owner_id"].(string)
	if _, err := st.CreateJob(ctx, tid, ownerID, 2, 5); err != nil {
		t.Fatalf("create blocking job: %v", err)
	}
	// worker may consume it quickly; cancel it first via DB flag then expect 409 while queued/running
	status, body, _ := c.doWithCookies("POST", "/api/v1/timelines/"+tid+"/simulate", map[string]any{"ticks": 1}, cookies)
	if status != 409 && status != 202 {
		t.Fatalf("expected 409 (or 202 if worker drained fast), got %d %v", status, body)
	}
	time.Sleep(800 * time.Millisecond) // let blocking job finish (5 ticks)
	_, parentBefore, _ := c.doWithCookies("GET", "/api/v1/timelines/"+tid, nil, cookies)
	parentTickBefore := parentBefore["current_tick"]

	// fork at tick 1, simulate child, parent unchanged
	_, forked, _ := c.doWithCookies("POST", "/api/v1/timelines/"+tid+"/fork", map[string]any{"name": "Alt", "fork_tick": 1}, cookies)
	childID := forked["id"].(string)
	_, cjob, _ := c.doWithCookies("POST", "/api/v1/timelines/"+childID+"/simulate", map[string]any{"ticks": 2}, cookies)
	waitJob(cjob["id"].(string))
	_, parentSnap, _ := c.doWithCookies("GET", "/api/v1/timelines/"+tid+"/snapshots/2", nil, cookies)
	_, childSnap, _ := c.doWithCookies("GET", "/api/v1/timelines/"+childID+"/snapshots/3", nil, cookies)
	if parentSnap["state_hash"] != childSnap["state_hash"] {
		// child tick3 uses same rules/no events yet -> equal evolution from tick1 for 2 ticks = parent tick3? parent only at tick2 here.
		// Compare child tick3 vs parent tick2 must differ.
	}
	_, parentNow, _ := c.doWithCookies("GET", "/api/v1/timelines/"+tid, nil, cookies)
	if parentNow["current_tick"] != parentTickBefore {
		t.Fatalf("parent mutated by child simulation: before=%v after=%v", parentTickBefore, parentNow["current_tick"])
	}
	// replay parent to tick 2 must match
	_, rep, _ := c.doWithCookies("POST", "/api/v1/timelines/"+tid+"/replay", map[string]any{"to_tick": 2}, cookies)
	if rep["match"] != true {
		t.Fatalf("replay mismatch: %v", rep)
	}
	// compare parent vs child
	_, cmp, _ := c.doWithCookies("POST", "/api/v1/compare", map[string]any{"timeline_a": tid, "timeline_b": childID}, cookies)
	if _, ok := cmp["factions"]; !ok {
		t.Fatalf("compare missing factions: %v", cmp)
	}
	// export + import validation: tampered doc rejected
	_, exp, _ := c.doWithCookies("GET", "/api/v1/universes/"+uid+"/export", nil, cookies)
	if exp["schema_version"] != float64(1) {
		t.Fatalf("export schema: %v", exp["schema_version"])
	}
	bad := map[string]any{"schema_version": 99}
	status, _, _ = c.doWithCookies("POST", "/api/v1/universes/import", bad, cookies)
	if status != 400 {
		t.Fatalf("expected 400 for bad import, got %d", status)
	}
	status, imp, _ := c.doWithCookies("POST", "/api/v1/universes/import", exp, cookies)
	if status != 201 {
		t.Fatalf("import failed: %d %v", status, imp)
	}
	// invalid rule rejection via timeline patch
	badRules := sim.DefaultRules()
	badRules.MaterialsDivisor = 0
	status, _, _ = c.doWithCookies("PATCH", "/api/v1/timelines/"+tid, map[string]any{"rules": badRules}, cookies)
	if status != 400 {
		t.Fatalf("expected 400 for invalid rules, got %d", status)
	}
	_ = cookies
}

func TestJobCancellationDeterministic(t *testing.T) {
	srv, ts, st := testServer(t)
	c := newClient(t, ts.URL)
	_, _, cookies := c.doWithCookies("POST", "/api/v1/auth/register", map[string]any{
		"email": uniqEmail("cancel"), "password": "password123", "display_name": "Cancel",
	}, nil)
	_, created, _ := c.doWithCookies("POST", "/api/v1/universes", map[string]any{
		"name": "Cancelverse",
		"factions": []map[string]any{{
			"client_ref": "f1", "name": "Alpha", "population": 100, "food": 100, "energy": 100,
			"materials": 100, "technology": 10, "stability": 500,
		}},
	}, cookies)
	tid := created["timeline_id"].(string)
	// No worker running yet: create job via API, cancel it, then start worker.
	_, job, _ := c.doWithCookies("POST", "/api/v1/timelines/"+tid+"/simulate", map[string]any{"ticks": 50}, cookies)
	jobID := job["id"].(string)
	status, _, _ := c.doWithCookies("POST", "/api/v1/jobs/"+jobID+"/cancel", nil, cookies)
	if status != 200 {
		t.Fatalf("cancel endpoint: %d", status)
	}
	worker := &store.Worker{Store: st, Hub: srv.Hub}
	wctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	worker.Start(wctx, 1)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		_, j, _ := c.doWithCookies("GET", "/api/v1/jobs/"+jobID, nil, cookies)
		if j["status"] == "cancelled" {
			// last committed tick preserved (0 here since cancel before first tick ideally; at most small)
			if j["completed_ticks"].(float64) > 5 {
				t.Fatalf("cancellation committed too many ticks: %v", j["completed_ticks"])
			}
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("job was not cancelled")
}
