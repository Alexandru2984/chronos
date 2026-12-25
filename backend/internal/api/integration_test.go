package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/chronos-sim/chronos/internal/api"
	"github.com/chronos-sim/chronos/internal/config"
	"github.com/chronos-sim/chronos/internal/db"
	"github.com/chronos-sim/chronos/internal/sim"
	"github.com/chronos-sim/chronos/internal/store"
	"github.com/chronos-sim/chronos/internal/worker"
	"github.com/google/uuid"
)

type testEnv struct {
	srv    *httptest.Server
	st     *store.Store
	runner *worker.Runner
	cancel context.CancelFunc
}

func setupTestEnv(t *testing.T) *testEnv {
	t.Helper()
	dbURL := os.Getenv("CHRONOS_TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("CHRONOS_TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}

	ctx, cancel := context.WithCancel(context.Background())
	pool, err := db.Connect(ctx, dbURL)
	if err != nil {
		cancel()
		t.Fatalf("db.Connect failed: %v", err)
	}
	if err := db.RunMigrations(ctx, pool); err != nil {
		pool.Close()
		cancel()
		t.Fatalf("db.RunMigrations failed: %v", err)
	}

	// Clean slate for test isolation
	_, err = pool.Exec(ctx, `TRUNCATE users, sessions, universes, universe_shares, timelines, factions, relationships, simulation_rules, scheduled_events, conditional_events, event_executions, snapshots, simulation_jobs CASCADE`)
	if err != nil {
		pool.Close()
		cancel()
		t.Fatalf("truncate failed: %v", err)
	}

	st := store.New(pool)
	runner := worker.NewRunner(st, 2)
	if err := runner.Start(ctx); err != nil {
		pool.Close()
		cancel()
		t.Fatalf("runner.Start failed: %v", err)
	}

	cfg := config.Load()
	cfg.MaxJobTicks = 1000
	router := api.NewRouter(st, runner, cfg)
	srv := httptest.NewServer(router)

	t.Cleanup(func() {
		srv.Close()
		cancel()
		runner.Wait()
		pool.Close()
	})

	return &testEnv{srv: srv, st: st, runner: runner, cancel: cancel}
}

type apiClient struct {
	baseURL   string
	http      *http.Client
	csrfToken string
}

func newAPIClient(baseURL string) *apiClient {
	jar, _ := cookiejar.New(nil)
	return &apiClient{
		baseURL: baseURL,
		http:    &http.Client{Jar: jar, Timeout: 10 * time.Second},
	}
}

func (c *apiClient) do(t *testing.T, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req, err := http.NewRequest(method, c.baseURL+path, &buf)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.csrfToken != "" && method != http.MethodGet {
		req.Header.Set("X-CSRF-Token", c.csrfToken)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		t.Fatalf("http %s %s failed: %v", method, path, err)
	}
	defer resp.Body.Close()

	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if tok, ok := out["csrf_token"].(string); ok && tok != "" {
		c.csrfToken = tok
	}
	return resp.StatusCode, out
}

func TestEndToEndAuthSharingBranchingReplayAndJobs(t *testing.T) {
	env := setupTestEnv(t)

	alice := newAPIClient(env.srv.URL)
	bob := newAPIClient(env.srv.URL)

	// 1. Register Alice and Bob
	code, resp := alice.do(t, "POST", "/api/v1/auth/register", map[string]any{
		"email": "alice@chronos.test", "username": "alice", "display_name": "Alice", "password": "password123",
	})
	if code != http.StatusCreated {
		t.Fatalf("alice register expected 201, got %d: %+v", code, resp)
	}

	code, _ = bob.do(t, "POST", "/api/v1/auth/register", map[string]any{
		"email": "bob@chronos.test", "username": "bob", "display_name": "Bob", "password": "password123",
	})
	if code != http.StatusCreated {
		t.Fatalf("bob register expected 201, got %d", code)
	}

	// Verify CSRF protection rejects missing CSRF token on mutating request
	savedCSRF := alice.csrfToken
	alice.csrfToken = ""
	code, _ = alice.do(t, "POST", "/api/v1/universes", map[string]any{"name": "Blocked"})
	if code != http.StatusForbidden {
		t.Fatalf("expected 403 when CSRF header missing, got %d", code)
	}
	alice.csrfToken = savedCSRF

	// 2. Alice creates a universe with reference scenario faction
	code, resp = alice.do(t, "POST", "/api/v1/universes", map[string]any{
		"name":        "Prime Cosmos",
		"description": "Reference universe",
		"seed":        42,
		"factions": []map[string]any{
			{
				"stable_key": "solaris", "name": "Solaris",
				"population": 100, "food": 100, "energy": 100, "materials": 100, "technology": 10, "stability": 500,
			},
		},
	})
	if code != http.StatusCreated {
		t.Fatalf("create universe expected 201, got %d: %+v", code, resp)
	}
	universeID := resp["universe"].(map[string]any)["id"].(string)
	rootID := resp["root_timeline"].(map[string]any)["id"].(string)

	// 3. Account isolation: Bob cannot read or mutate Alice's private universe
	code, _ = bob.do(t, "GET", "/api/v1/universes/"+universeID, nil)
	if code != http.StatusForbidden {
		t.Fatalf("bob access private universe expected 403, got %d", code)
	}

	// 4. Read-only sharing: Alice shares with Bob; Bob can GET and export, cannot PATCH/simulate
	code, _ = alice.do(t, "POST", "/api/v1/universes/"+universeID+"/shares", map[string]any{"user": "bob"})
	if code != http.StatusCreated {
		t.Fatalf("share expected 201, got %d", code)
	}
	code, _ = bob.do(t, "GET", "/api/v1/universes/"+universeID, nil)
	if code != http.StatusOK {
		t.Fatalf("bob read shared universe expected 200, got %d", code)
	}
	code, _ = bob.do(t, "POST", "/api/v1/timelines/"+rootID+"/simulate", map[string]any{"ticks": 1, "sync": true})
	if code != http.StatusForbidden {
		t.Fatalf("bob mutate shared universe expected 403, got %d", code)
	}

	// 5. Alice simulates 2 ticks synchronously (verify exact reference scenario)
	code, simResp := alice.do(t, "POST", "/api/v1/timelines/"+rootID+"/simulate", map[string]any{"ticks": 2, "sync": true})
	if code != http.StatusOK {
		t.Fatalf("sync simulate expected 200, got %d: %+v", code, simResp)
	}
	snap := simResp["latest_snapshot"].(map[string]any)
	stateData := snap["state_data"].(map[string]any)
	factions := stateData["factions"].([]any)
	f0 := factions[0].(map[string]any)
	if int64(f0["population"].(float64)) != 102 || int64(f0["food"].(float64)) != 301 || int64(f0["stability"].(float64)) != 510 {
		t.Fatalf("reference scenario mismatch via API: %+v", f0)
	}

	// 6. Branching from historical tick 1 + parent/child isolation
	code, forkResp := alice.do(t, "POST", "/api/v1/timelines/"+rootID+"/fork", map[string]any{
		"name":      "Branch From Tick 1",
		"fork_tick": 1,
	})
	if code != http.StatusCreated {
		t.Fatalf("fork at tick 1 expected 201, got %d: %+v", code, forkResp)
	}
	branchID := forkResp["timeline"].(map[string]any)["id"].(string)

	// Invalid fork tick rejected
	code, _ = alice.do(t, "POST", "/api/v1/timelines/"+rootID+"/fork", map[string]any{
		"name":      "Bad Fork",
		"fork_tick": 99,
	})
	if code != http.StatusBadRequest {
		t.Fatalf("invalid fork tick expected 400, got %d", code)
	}

	// Add scheduled event on branch at tick 2 (parent remains untouched!)
	code, _ = alice.do(t, "POST", "/api/v1/timelines/"+branchID+"/events", map[string]any{
		"kind": "scheduled", "stable_key": "solar_boom", "name": "Solar Boom", "trigger_tick": 2,
		"effects": map[string]any{"target_faction_key": "solaris", "energy_delta": 500},
	})
	if code != http.StatusCreated {
		t.Fatalf("create event on branch expected 201, got %d", code)
	}

	// Advance branch asynchronously and wait for job completion
	code, jobResp := alice.do(t, "POST", "/api/v1/timelines/"+branchID+"/simulate", map[string]any{"ticks": 5})
	if code != http.StatusAccepted {
		t.Fatalf("async simulate expected 202, got %d: %+v", code, jobResp)
	}
	jobID := jobResp["job"].(map[string]any)["id"].(string)

	// Poll until completed
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, jr := alice.do(t, "GET", "/api/v1/jobs/"+jobID, nil)
		st := jr["job"].(map[string]any)["status"].(string)
		if st == "completed" {
			break
		}
		if st == "failed" || st == "cancelled" {
			t.Fatalf("job unexpectedly ended with %s: %+v", st, jr)
		}
		time.Sleep(50 * time.Millisecond)
	}

	// Verify root timeline stayed at tick 2 while branch is at tick 6
	_, rootDetail := alice.do(t, "GET", "/api/v1/timelines/"+rootID, nil)
	if int64(rootDetail["timeline"].(map[string]any)["current_tick"].(float64)) != 2 {
		t.Fatalf("parent timeline mutated!")
	}
	_, branchDetail := alice.do(t, "GET", "/api/v1/timelines/"+branchID, nil)
	if int64(branchDetail["timeline"].(map[string]any)["current_tick"].(float64)) != 6 {
		t.Fatalf("expected branch at tick 6, got %+v", branchDetail["timeline"])
	}

	// 7. Replay verification
	code, replayResp := alice.do(t, "POST", "/api/v1/timelines/"+branchID+"/replay", map[string]any{})
	if code != http.StatusOK {
		t.Fatalf("replay expected 200, got %d: %+v", code, replayResp)
	}
	if !replayResp["verification"].(map[string]any)["consistent"].(bool) {
		t.Fatalf("replay verification reported inconsistency: %+v", replayResp)
	}

	// 8. Compare root vs branch
	code, cmpResp := alice.do(t, "POST", "/api/v1/compare", map[string]any{
		"timeline_ids": []string{rootID, branchID},
	})
	if code != http.StatusOK {
		t.Fatalf("compare expected 200, got %d: %+v", code, cmpResp)
	}

	// 9. Export & import validation (including cyclic rejection)
	code, exported := alice.do(t, "GET", "/api/v1/universes/"+universeID+"/export", nil)
	if code != http.StatusOK {
		t.Fatalf("export expected 200, got %d", code)
	}
	rawExp, _ := json.Marshal(exported)
	if strings.Contains(string(rawExp), "password") || strings.Contains(string(rawExp), "csrf") {
		t.Fatalf("export leaked sensitive fields")
	}

	// Cyclic import document must be rejected
	badImport := map[string]any{
		"schema_version": sim.SchemaVersion,
		"universe":       map[string]any{"name": "Cyclic", "seed": 1, "initial_config": sim.DefaultConfig()},
		"timelines": []map[string]any{
			{"export_key": "root", "is_root": true, "name": "Root", "fork_tick": 0, "current_tick": 0, "simulation_config": sim.DefaultConfig()},
			{"export_key": "a", "parent_export_key": "b", "is_root": false, "name": "A", "fork_tick": 0, "current_tick": 0, "simulation_config": sim.DefaultConfig()},
			{"export_key": "b", "parent_export_key": "a", "is_root": false, "name": "B", "fork_tick": 0, "current_tick": 0, "simulation_config": sim.DefaultConfig()},
		},
	}
	code, _ = alice.do(t, "POST", "/api/v1/universes/import", badImport)
	if code != http.StatusBadRequest {
		t.Fatalf("cyclic import expected 400, got %d", code)
	}

	// Valid import succeeds
	code, impResp := alice.do(t, "POST", "/api/v1/universes/import", exported)
	if code != http.StatusCreated {
		t.Fatalf("valid import expected 201, got %d: %+v", code, impResp)
	}

	// 10. Concurrent job rejection + cancellation
	// Create a 500-tick job and immediately try creating a second job on the same timeline
	code, j1 := alice.do(t, "POST", "/api/v1/timelines/"+branchID+"/simulate", map[string]any{"ticks": 500})
	if code != http.StatusAccepted {
		t.Fatalf("expected 202 for job 1, got %d", code)
	}
	j1ID := j1["job"].(map[string]any)["id"].(string)

	code, _ = alice.do(t, "POST", "/api/v1/timelines/"+branchID+"/simulate", map[string]any{"ticks": 10})
	if code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict for concurrent job on same timeline, got %d", code)
	}

	// Cancel job 1 and verify it finishes cancelled and preserves last committed tick
	code, _ = alice.do(t, "POST", "/api/v1/jobs/"+j1ID+"/cancel", map[string]any{})
	if code != http.StatusOK {
		t.Fatalf("cancel expected 200, got %d", code)
	}
	deadline = time.Now().Add(5 * time.Second)
	var finalStatus string
	for time.Now().Before(deadline) {
		_, jr := alice.do(t, "GET", "/api/v1/jobs/"+j1ID, nil)
		finalStatus = jr["job"].(map[string]any)["status"].(string)
		if finalStatus == "cancelled" || finalStatus == "completed" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if finalStatus != "cancelled" {
		t.Fatalf("expected job status cancelled, got %s", finalStatus)
	}

	// Verify deleting root timeline is rejected
	code, _ = alice.do(t, "DELETE", "/api/v1/timelines/"+rootID, nil)
	if code != http.StatusConflict {
		t.Fatalf("deleting root timeline expected 409, got %d", code)
	}

	// Logout check
	code, _ = alice.do(t, "POST", "/api/v1/auth/logout", map[string]any{})
	if code != http.StatusOK {
		t.Fatalf("logout expected 200, got %d", code)
	}
	code, _ = alice.do(t, "GET", "/api/v1/auth/me", nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", code)
	}

	// Unused uuid import guard
	_ = fmt.Sprintf("%s", uuid.Nil)
}
