package api_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"chronos/internal/api"
	"chronos/internal/config"
	"chronos/internal/db"
	"chronos/internal/jobs"
	"chronos/internal/store"
)

var (
	testServer *httptest.Server
	testStore  *store.Store
	testPool   *pgxpool.Pool
	testMgr    *jobs.Manager
	testBroker *jobs.Broker
)

func TestMain(m *testing.M) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		fmt.Println("skipping API integration tests: set TEST_DATABASE_URL")
		os.Exit(0)
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		fmt.Println("failed to connect test database:", err)
		os.Exit(1)
	}
	// Start from a clean schema for deterministic tests.
	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		fmt.Println("failed to reset schema:", err)
		os.Exit(1)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		fmt.Println("failed to migrate test database:", err)
		os.Exit(1)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Config{
		SessionTTL: time.Hour, MaxJobTicks: 100000, Workers: 2,
		MaxBodyBytes: 2 << 20, MaxImportBytes: 10 << 20,
		ShutdownGrace: 5 * time.Second,
	}
	testPool = pool
	testStore = store.New(pool)
	testBroker = jobs.NewBroker()
	testMgr = jobs.NewManager(testStore, cfg, testBroker, logger)
	if err := testMgr.Start(ctx); err != nil {
		fmt.Println("failed to start manager:", err)
		os.Exit(1)
	}
	srv := api.NewServer(testStore, testMgr, testBroker, cfg, logger)
	testServer = httptest.NewServer(srv.Router())

	code := m.Run()
	testServer.Close()
	testMgr.Stop()
	pool.Close()
	os.Exit(code)
}

func resetDB(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	_, err := testPool.Exec(ctx, `TRUNCATE users, sessions, universes, factions, relationships, timelines, snapshots, events, event_executions, simulation_jobs, universe_shares CASCADE`)
	if err != nil {
		t.Fatalf("reset db: %v", err)
	}
	// Give any in-flight poller a moment to notice there is no work.
	time.Sleep(5 * time.Millisecond)
}

type client struct {
	t    *testing.T
	http *http.Client
}

func newClient(t *testing.T) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, http: &http.Client{Jar: jar, Timeout: 30 * time.Second}}
}

func (c *client) do(method, path string, body any, headers map[string]string) (int, []byte) {
	c.t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			c.t.Fatalf("marshal body: %v", err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, testServer.URL+"/api/v1"+path, rdr)
	if err != nil {
		c.t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, data
}

func (c *client) mustStatus(method, path string, body any, want int) []byte {
	c.t.Helper()
	status, data := c.do(method, path, body, nil)
	if status != want {
		c.t.Fatalf("%s %s: status %d, want %d; body: %s", method, path, status, want, data)
	}
	return data
}

func decodeMap(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("decode JSON: %v; body: %s", err, data)
	}
	return m
}

func testEmail(prefix string) string {
	return prefix + "-" + uuid.NewString()[:8] + "@example.com"
}

func registerUser(t *testing.T, prefix string) (*client, string) {
	t.Helper()
	c := newClient(t)
	email := testEmail(prefix)
	data := c.mustStatus("POST", "/auth/register", map[string]any{
		"email": email, "password": "password123", "display_name": "User " + prefix,
	}, http.StatusCreated)
	user := decodeMap(t, data)["user"].(map[string]any)
	return c, user["id"].(string)
}

func refUniverseBody(name string) map[string]any {
	return map[string]any{
		"name": name, "description": "reference scenario", "seed": 42,
		"factions": []map[string]any{{
			"stable_id": "alpha", "name": "Alpha", "description": "",
			"population": 100, "food": 100, "energy": 100, "materials": 100,
			"technology": 10, "stability": 500,
		}},
	}
}

func createRefUniverse(t *testing.T, c *client, name string) (universeID, rootTimelineID string) {
	t.Helper()
	data := c.mustStatus("POST", "/universes", refUniverseBody(name), http.StatusCreated)
	u := decodeMap(t, data)
	universeID = u["id"].(string)
	tlData := c.mustStatus("GET", "/universes/"+universeID+"/timelines", nil, http.StatusOK)
	var timelines []map[string]any
	if err := json.Unmarshal(tlData, &timelines); err != nil {
		t.Fatal(err)
	}
	return universeID, timelines[0]["id"].(string)
}

func snapshotState(t *testing.T, c *client, timelineID string, tick int) map[string]any {
	t.Helper()
	data := c.mustStatus("GET", fmt.Sprintf("/timelines/%s/snapshots/%d", timelineID, tick), nil, http.StatusOK)
	snap := decodeMap(t, data)
	return snap["state"].(map[string]any)
}

func factionField(t *testing.T, state map[string]any, id, field string) float64 {
	t.Helper()
	for _, f := range state["factions"].([]any) {
		fm := f.(map[string]any)
		if fm["id"] == id {
			return fm[field].(float64)
		}
	}
	t.Fatalf("faction %s not found", id)
	return 0
}

func TestAuthAndAuthorization(t *testing.T) {
	resetDB(t)
	// Unauthenticated access denied.
	anon := newClient(t)
	status, _ := anon.do("GET", "/universes", nil, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", status)
	}

	// Weak password rejected.
	status, _ = anon.do("POST", "/auth/register", map[string]any{"email": "weak@example.com", "password": "short", "display_name": "Weak"}, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("expected 400 for weak password, got %d", status)
	}

	email := testEmail("alice")
	data := anon.mustStatus("POST", "/auth/register", map[string]any{"email": email, "password": "password123", "display_name": "Alice"}, http.StatusCreated)
	aliceID := decodeMap(t, data)["user"].(map[string]any)["id"].(string)
	// Duplicate email rejected (case insensitive).
	status, _ = anon.do("POST", "/auth/register", map[string]any{"email": strings.ToUpper(email), "password": "password123", "display_name": "Alice2"}, nil)
	if status != http.StatusConflict {
		t.Fatalf("expected 409 duplicate email, got %d", status)
	}

	// Me works with session cookie.
	data = anon.mustStatus("GET", "/auth/me", nil, http.StatusOK)
	if decodeMap(t, data)["user"].(map[string]any)["id"].(string) != aliceID {
		t.Fatal("wrong me user")
	}

	// Password change and re-login.
	anon.mustStatus("POST", "/auth/me/password", map[string]any{"current_password": "password123", "new_password": "newpassword456"}, http.StatusNoContent)
	anon.mustStatus("POST", "/auth/logout", nil, http.StatusNoContent)
	status, _ = anon.do("GET", "/auth/me", nil, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", status)
	}
	status, _ = anon.do("POST", "/auth/login", map[string]any{"email": email, "password": "password123"}, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("old password should fail, got %d", status)
	}
	anon.mustStatus("POST", "/auth/login", map[string]any{"email": email, "password": "newpassword456"}, http.StatusOK)

	// Ownership isolation.
	universeID, timelineID := createRefUniverse(t, anon, "Alice Universe")
	bob := newClient(t)
	bob.mustStatus("POST", "/auth/register", map[string]any{"email": testEmail("bob"), "password": "password123", "display_name": "Bob"}, http.StatusCreated)
	// Bob's list must not contain Alice's universe.
	listData := bob.mustStatus("GET", "/universes", nil, http.StatusOK)
	if strings.Contains(string(listData), universeID) {
		t.Fatal("bob can see alice's universe in list")
	}
	for _, path := range []string{
		"/universes/" + universeID,
		"/universes/" + universeID + "/timelines",
		"/timelines/" + timelineID,
		"/timelines/" + timelineID + "/snapshots/0",
		"/timelines/" + timelineID + "/events",
		"/universes/" + universeID + "/export",
	} {
		status, _ = bob.do("GET", path, nil, nil)
		if status != http.StatusNotFound {
			t.Fatalf("bob GET %s: expected 404, got %d", path, status)
		}
	}
	status, _ = bob.do("PATCH", "/universes/"+universeID, map[string]any{"name": "Hacked"}, nil)
	if status != http.StatusNotFound {
		t.Fatalf("bob PATCH universe expected 404, got %d", status)
	}
	status, _ = bob.do("DELETE", "/timelines/"+timelineID, nil, nil)
	if status != http.StatusNotFound {
		t.Fatalf("bob DELETE timeline expected 404, got %d", status)
	}
	status, _ = bob.do("POST", "/timelines/"+timelineID+"/simulate", map[string]any{"ticks": 1, "sync": true}, nil)
	if status != http.StatusNotFound {
		t.Fatalf("bob simulate expected 404, got %d", status)
	}

	// Cross-origin mutation rejected.
	status, _ = anon.do("POST", "/universes", refUniverseBody("Evil"), map[string]string{"Origin": "https://evil.example"})
	if status != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin POST, got %d", status)
	}
	// Password not exposed in responses.
	if strings.Contains(string(listData), "password") {
		t.Fatal("password field leaked in API response")
	}
}

func TestSimulationReferenceAndSnapshots(t *testing.T) {
	resetDB(t)
	c, _ := registerUser(t, "sim")
	universeID, rootID := createRefUniverse(t, c, "Reference")
	// Tick zero snapshot exists.
	state0 := snapshotState(t, c, rootID, 0)
	if factionField(t, state0, "alpha", "population") != 100 {
		t.Fatal("bad tick 0 state")
	}
	// Simulate two ticks synchronously.
	res := c.mustStatus("POST", "/timelines/"+rootID+"/simulate", map[string]any{"ticks": 2, "sync": true}, http.StatusOK)
	job := decodeMap(t, res)["job"].(map[string]any)
	if job["status"] != "completed" || job["ticks_completed"].(float64) != 2 {
		t.Fatalf("unexpected job: %v", job)
	}
	state1 := snapshotState(t, c, rootID, 1)
	checks1 := map[string]float64{"population": 101, "food": 200, "energy": 100, "materials": 110, "technology": 10, "stability": 505}
	for k, want := range checks1 {
		if got := factionField(t, state1, "alpha", k); got != want {
			t.Fatalf("tick1 %s = %v, want %v", k, got, want)
		}
	}
	state2 := snapshotState(t, c, rootID, 2)
	checks2 := map[string]float64{"population": 102, "food": 301, "energy": 100, "materials": 120, "technology": 10, "stability": 510}
	for k, want := range checks2 {
		if got := factionField(t, state2, "alpha", k); got != want {
			t.Fatalf("tick2 %s = %v, want %v", k, got, want)
		}
	}
	// Snapshot hashes are deterministic and stored hash is valid SHA-256 hex.
	snap := decodeMap(t, c.mustStatus("GET", "/timelines/"+rootID+"/snapshots/2", nil, http.StatusOK))
	hash := snap["state_hash"].(string)
	if len(hash) != 64 {
		t.Fatalf("expected sha256 hex hash, got %q", hash)
	}
	// Re-simulating another universe with the same definition gives the same hash.
	_, root2 := createRefUniverse(t, c, "Reference Copy")
	c.mustStatus("POST", "/timelines/"+root2+"/simulate", map[string]any{"ticks": 2, "sync": true}, http.StatusOK)
	snap2 := decodeMap(t, c.mustStatus("GET", "/timelines/"+root2+"/snapshots/2", nil, http.StatusOK))
	if snap2["state_hash"].(string) != hash {
		t.Fatal("identical inputs produced different state hashes")
	}
	// Invalid simulation limits rejected.
	status, _ := c.do("POST", "/timelines/"+rootID+"/simulate", map[string]any{"ticks": 0}, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("expected 400 for ticks=0, got %d", status)
	}
	// Timeline config change after advancing is rejected.
	status, _ = c.do("PATCH", "/timelines/"+rootID, map[string]any{"config": map[string]any{
		"food_production_per_pop": 3, "food_consumption_per_pop": 1, "energy_production_per_pop": 1,
		"energy_consumption_per_pop": 1, "materials_per_ten_pop": 1, "growth_basis_points": 100,
		"decline_basis_points": 200, "shortage_stability_penalty": 20, "normal_stability_recovery": 5,
		"tech_growth_basis_points": 0,
	}}, nil)
	if status != http.StatusConflict {
		t.Fatalf("expected 409 config edit after simulation, got %d", status)
	}
	// Snapshot range validation.
	status, _ = c.do("GET", "/timelines/"+rootID+"/snapshots/99", nil, nil)
	if status != http.StatusNotFound {
		t.Fatalf("expected 404 for missing snapshot, got %d", status)
	}
	_ = universeID
}

func TestTimelineBranchingIsolationAndReplay(t *testing.T) {
	resetDB(t)
	c, _ := registerUser(t, "branch")
	universeID, rootID := createRefUniverse(t, c, "Branching")
	c.mustStatus("POST", "/timelines/"+rootID+"/simulate", map[string]any{"ticks": 4, "sync": true}, http.StatusOK)

	capture := func(timelineID string, tick int) string {
		data := c.mustStatus("GET", fmt.Sprintf("/timelines/%s/snapshots/%d", timelineID, tick), nil, http.StatusOK)
		return decodeMap(t, data)["state_hash"].(string)
	}
	rootHashes := map[int]string{}
	for tick := 0; tick <= 4; tick++ {
		rootHashes[tick] = capture(rootID, tick)
	}

	// Fork at tick 2.
	forkData := c.mustStatus("POST", "/timelines/"+rootID+"/fork", map[string]any{"name": "Child", "fork_tick": 2}, http.StatusCreated)
	child := decodeMap(t, forkData)
	childID := child["id"].(string)
	if child["current_tick"].(float64) != 2 || child["fork_tick"].(float64) != 2 {
		t.Fatalf("unexpected child: %v", child)
	}
	if len(child["parent_timeline_id"].(string)) == 0 {
		t.Fatal("missing parent reference")
	}
	for tick := 0; tick <= 2; tick++ {
		if capture(childID, tick) != rootHashes[tick] {
			t.Fatalf("child did not inherit parent history at tick %d", tick)
		}
	}
	// Invalid fork ticks rejected.
	for _, badTick := range []any{-1, 5, 100} {
		status, _ := c.do("POST", "/timelines/"+rootID+"/fork", map[string]any{"name": "Bad", "fork_tick": badTick}, nil)
		if status != http.StatusBadRequest {
			t.Fatalf("fork tick %v: expected 400, got %d", badTick, status)
		}
	}

	// Add a scheduled event on child only, then advance child.
	c.mustStatus("POST", "/timelines/"+childID+"/events", map[string]any{
		"id": "child-boost", "name": "Child Boost", "trigger_type": "scheduled", "scheduled_tick": 3,
		"target_faction_id": "alpha", "effects": map[string]any{"food_delta": 500, "stability_delta": 25}, "enabled": true,
	}, http.StatusCreated)
	c.mustStatus("POST", "/timelines/"+childID+"/simulate", map[string]any{"ticks": 2, "sync": true}, http.StatusOK)

	childState3 := snapshotState(t, c, childID, 3)
	rootState3 := snapshotState(t, c, rootID, 3)
	if factionField(t, childState3, "alpha", "food") == factionField(t, rootState3, "alpha", "food") {
		t.Fatal("child event did not cause divergence")
	}
	// Parent and its historical snapshots must not change.
	for tick := 0; tick <= 4; tick++ {
		if capture(rootID, tick) != rootHashes[tick] {
			t.Fatalf("parent snapshot %d mutated by child changes", tick)
		}
	}
	rootData := decodeMap(t, c.mustStatus("GET", "/timelines/"+rootID, nil, http.StatusOK))
	if rootData["current_tick"].(float64) != 4 {
		t.Fatal("parent current tick mutated")
	}
	// Parent has no snapshot at tick 5, child has ticks 0..4.
	status, _ := c.do("GET", "/timelines/"+rootID+"/snapshots/5", nil, nil)
	if status != http.StatusNotFound {
		t.Fatalf("expected 404 parent snapshot 5, got %d", status)
	}
	if capture(childID, 4) == rootHashes[4] {
		t.Fatal("child tick 4 unexpectedly equals parent tick 4")
	}

	// Nested branching from a historical tick of the child.
	nestedData := c.mustStatus("POST", "/timelines/"+childID+"/fork", map[string]any{"name": "Nested", "fork_tick": 3}, http.StatusCreated)
	nestedID := decodeMap(t, nestedData)["id"].(string)
	nestedState3 := snapshotState(t, c, nestedID, 3)
	if factionField(t, nestedState3, "alpha", "food") != factionField(t, childState3, "alpha", "food") {
		t.Fatal("nested fork did not inherit child state at tick 3")
	}

	// Replay consistency for root and child.
	for _, id := range []string{rootID, childID, nestedID} {
		data := c.mustStatus("POST", "/timelines/"+id+"/replay", map[string]any{}, http.StatusOK)
		replay := decodeMap(t, data)
		if replay["matches"] != true {
			t.Fatalf("replay mismatch for timeline %s: %s", id, data)
		}
	}

	// Deletion validation.
	status, _ = c.do("DELETE", "/timelines/"+rootID, nil, nil)
	if status != http.StatusConflict {
		t.Fatalf("expected 409 deleting root, got %d", status)
	}
	// Deleting a timeline that still has children is rejected.
	status, _ = c.do("DELETE", "/timelines/"+childID, nil, nil)
	if status != http.StatusConflict {
		t.Fatalf("expected 409 deleting parent with children, got %d", status)
	}
	c.mustStatus("DELETE", "/timelines/"+nestedID, nil, http.StatusNoContent)
	// After the leaf is removed, the parent can be deleted and its historical snapshots no longer exist.
	c.mustStatus("DELETE", "/timelines/"+childID, nil, http.StatusNoContent)
	status, _ = c.do("GET", "/timelines/"+childID+"/snapshots/0", nil, nil)
	if status != http.StatusNotFound {
		t.Fatalf("expected 404 after deleting timeline, got %d", status)
	}
	_ = universeID
}

func TestEventsValidationAndIdempotency(t *testing.T) {
	resetDB(t)
	c, _ := registerUser(t, "events")
	_, rootID := createRefUniverse(t, c, "Events")
	// Invalid rules rejected.
	status, _ := c.do("PATCH", "/timelines/"+rootID, map[string]any{"config": map[string]any{
		"food_production_per_pop": -5, "food_consumption_per_pop": 1, "energy_production_per_pop": 1,
		"energy_consumption_per_pop": 1, "materials_per_ten_pop": 1, "growth_basis_points": 100,
		"decline_basis_points": 200, "shortage_stability_penalty": 20, "normal_stability_recovery": 5,
		"tech_growth_basis_points": 0,
	}}, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("expected 400 invalid rules, got %d", status)
	}
	// Invalid event operator rejected.
	status, _ = c.do("POST", "/timelines/"+rootID+"/events", map[string]any{
		"id": "bad-event", "name": "Bad", "trigger_type": "conditional", "enabled": true,
		"condition": map[string]any{"type": "comparison", "metric": "food", "operator": "eval", "value": 1},
		"effects": map[string]any{"food_delta": 10},
	}, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("expected 400 invalid operator, got %d", status)
	}
	// Valid conditional one-time event.
	c.mustStatus("POST", "/timelines/"+rootID+"/events", map[string]any{
		"id": "gift", "name": "Gift", "trigger_type": "conditional", "enabled": true,
		"condition": map[string]any{"type": "comparison", "metric": "food", "faction_id": "alpha", "operator": "gte", "value": 150},
		"effects": map[string]any{"food_delta": 1000},
	}, http.StatusCreated)
	// Scheduled event in the past rejected after advancing.
	c.mustStatus("POST", "/timelines/"+rootID+"/simulate", map[string]any{"ticks": 1, "sync": true}, http.StatusOK)
	status, _ = c.do("POST", "/timelines/"+rootID+"/events", map[string]any{
		"id": "past", "name": "Past", "trigger_type": "scheduled", "scheduled_tick": 1, "enabled": true,
		"effects": map[string]any{"food_delta": 10},
	}, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("expected 400 past scheduled event, got %d", status)
	}
	// Advance more ticks: one-time conditional executes exactly once.
	c.mustStatus("POST", "/timelines/"+rootID+"/simulate", map[string]any{"ticks": 3, "sync": true}, http.StatusOK)
	evData := c.mustStatus("GET", "/timelines/"+rootID+"/events", nil, http.StatusOK)
	var events []map[string]any
	if err := json.Unmarshal(evData, &events); err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	ev := events[0]
	if ev["status"] != "executed" || ev["execution_count"].(float64) != 1 {
		t.Fatalf("expected event executed once: %v", ev)
	}
	ticks := ev["execution_ticks"].([]any)
	if len(ticks) != 1 || ticks[0].(float64) != 1 {
		t.Fatalf("unexpected execution ticks: %v", ticks)
	}
	// Cannot disable or delete an executed event.
	status, _ = c.do("PATCH", "/timelines/"+rootID+"/events/gift", map[string]any{"enabled": false}, nil)
	if status != http.StatusConflict {
		t.Fatalf("expected 409 disabling executed event, got %d", status)
	}
	status, _ = c.do("DELETE", "/timelines/"+rootID+"/events/gift", nil, nil)
	if status != http.StatusConflict {
		t.Fatalf("expected 409 deleting executed event, got %d", status)
	}
	// Replay remains consistent after event history.
	replay := decodeMap(t, c.mustStatus("POST", "/timelines/"+rootID+"/replay", map[string]any{}, http.StatusOK))
	if replay["matches"] != true {
		t.Fatalf("replay failed: %v", replay)
	}
	// New unexecuted event can be deleted.
	c.mustStatus("POST", "/timelines/"+rootID+"/events", map[string]any{
		"id": "future", "name": "Future", "trigger_type": "scheduled", "scheduled_tick": 100, "enabled": true,
		"effects": map[string]any{"food_delta": 10},
	}, http.StatusCreated)
	c.mustStatus("DELETE", "/timelines/"+rootID+"/events/future", nil, http.StatusNoContent)
}

func TestConcurrentJobRejectionAndCancellation(t *testing.T) {
	resetDB(t)
	c, userID := registerUser(t, "jobs")
	universeID, rootID := createRefUniverse(t, c, "Jobs")

	// Deterministic concurrent job rejection: insert an active job row for the timeline.
	timelineUUID := uuid.MustParse(rootID)
	universeUUID := uuid.MustParse(universeID)
	ownerUUID := uuid.MustParse(userID)
	_, err := testPool.Exec(context.Background(), `
		INSERT INTO simulation_jobs (id, timeline_id, universe_id, owner_id, status, start_tick, end_tick, ticks_requested)
		VALUES ($1,$2,$3,$4,'running',0,10,10)`, uuid.New(), timelineUUID, universeUUID, ownerUUID)
	if err != nil {
		t.Fatalf("insert active job: %v", err)
	}
	status, _ := c.do("POST", "/timelines/"+rootID+"/simulate", map[string]any{"ticks": 1, "sync": true}, nil)
	if status != http.StatusConflict {
		t.Fatalf("expected 409 concurrent job rejection, got %d", status)
	}
	// Mark orphan running job interrupted via store recovery.
	n, err := testStore.InterruptRunningJobs(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("interrupt running jobs: n=%d err=%v", n, err)
	}
	// Now simulation works again.
	c.mustStatus("POST", "/timelines/"+rootID+"/simulate", map[string]any{"ticks": 1, "sync": true}, http.StatusOK)

	// Queue cancellation.
	job := decodeMap(t, c.mustStatus("POST", "/timelines/"+rootID+"/simulate", map[string]any{"ticks": 50000}, http.StatusAccepted))["job"].(map[string]any)
	jobID := job["id"].(string)
	// Wait for at least one committed tick, then cancel.
	deadline := time.Now().Add(15 * time.Second)
	var current map[string]any
	for {
		current = decodeMap(t, c.mustStatus("GET", "/jobs/"+jobID, nil, http.StatusOK))
		if current["status"] != "queued" && current["status"] != "running" {
			break
		}
		if current["ticks_completed"].(float64) >= 5 {
			c.mustStatus("POST", "/jobs/"+jobID+"/cancel", map[string]any{}, http.StatusOK)
		}
		if time.Now().After(deadline) {
			t.Fatalf("job did not finish in time: %v", current)
		}
		time.Sleep(25 * time.Millisecond)
	}
	if current["status"] != "cancelled" {
		t.Fatalf("expected cancelled job, got %v", current)
	}
	// Last committed tick is preserved and matches ticks_completed.
	tl := decodeMap(t, c.mustStatus("GET", "/timelines/"+rootID, nil, http.StatusOK))
	completed := int(current["ticks_completed"].(float64))
	if int(tl["current_tick"].(float64)) != 1+completed {
		t.Fatalf("timeline tick %v not consistent with committed ticks %d", tl["current_tick"], completed)
	}
	// Snapshot at last committed tick exists and timeline can advance again.
	c.mustStatus("GET", fmt.Sprintf("/timelines/%s/snapshots/%d", rootID, 1+completed), nil, http.StatusOK)
	c.mustStatus("POST", "/timelines/"+rootID+"/simulate", map[string]any{"ticks": 1, "sync": true}, http.StatusOK)

	// Queued job cancellation directly.
	queuedJob := decodeMap(t, c.mustStatus("POST", "/timelines/"+rootID+"/simulate", map[string]any{"ticks": 50000}, http.StatusAccepted))["job"].(map[string]any)
	// It is likely running already; cancellation must still end terminal.
	cancelRes := decodeMap(t, c.mustStatus("POST", "/jobs/"+queuedJob["id"].(string)+"/cancel", map[string]any{}, http.StatusOK))
	if cancelRes["cancel_requested"] != true {
		t.Fatalf("cancel_requested not set: %v", cancelRes)
	}
	deadline = time.Now().Add(15 * time.Second)
	for {
		cur := decodeMap(t, c.mustStatus("GET", "/jobs/"+queuedJob["id"].(string), nil, http.StatusOK))
		if cur["status"] == "completed" || cur["status"] == "cancelled" || cur["status"] == "failed" || cur["status"] == "interrupted" {
			if cur["status"] != "cancelled" && cur["status"] != "completed" {
				t.Fatalf("unexpected final cancellation status: %v", cur)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("second job did not reach terminal state")
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestAsyncJobSSE(t *testing.T) {
	resetDB(t)
	c, _ := registerUser(t, "sse")
	_, rootID := createRefUniverse(t, c, "SSE")
	job := decodeMap(t, c.mustStatus("POST", "/timelines/"+rootID+"/simulate", map[string]any{"ticks": 5}, http.StatusAccepted))["job"].(map[string]any)
	jobID := job["id"].(string)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", testServer.URL+"/api/v1/jobs/"+jobID+"/stream", nil)
	resp, err := c.http.Do(req)
	if err != nil {
		t.Fatalf("stream request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stream status %d", resp.StatusCode)
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("unexpected content type %q", resp.Header.Get("Content-Type"))
	}
	scanner := bufio.NewScanner(resp.Body)
	sawDone := false
	for scanner.Scan() {
		line := scanner.Text()
		if line == "event: done" {
			sawDone = true
		}
		if sawDone && strings.HasPrefix(line, "data: ") {
			payload := decodeMap(t, []byte(strings.TrimPrefix(line, "data: ")))
			if payload["status"] != "completed" {
				t.Fatalf("unexpected terminal payload: %v", payload)
			}
			break
		}
	}
	if !sawDone {
		t.Fatal("did not receive done event")
	}
	tl := decodeMap(t, c.mustStatus("GET", "/timelines/"+rootID, nil, http.StatusOK))
	if tl["current_tick"].(float64) != 5 {
		t.Fatalf("expected tick 5, got %v", tl["current_tick"])
	}
}

func TestExportImportAndSharing(t *testing.T) {
	resetDB(t)
	c, _ := registerUser(t, "export")
	body := map[string]any{
		"name": "Exportable", "description": "demo", "seed": 99,
		"factions": []map[string]any{
			{"stable_id": "alpha", "name": "Alpha", "population": 100, "food": 100, "energy": 100, "materials": 100, "technology": 10, "stability": 500},
			{"stable_id": "beta", "name": "Beta", "population": 50, "food": 50, "energy": 50, "materials": 20, "technology": 5, "stability": 400},
		},
		"relationships": []map[string]any{{"source": "alpha", "target": "beta", "score": 25}},
		"events": []map[string]any{{
			"id": "ev0", "name": "Initial Event", "trigger_type": "scheduled", "scheduled_tick": 2, "enabled": true,
			"effects": map[string]any{"food_delta": 30},
		}},
	}
	u := decodeMap(t, c.mustStatus("POST", "/universes", body, http.StatusCreated))
	universeID := u["id"].(string)
	timelinesData := c.mustStatus("GET", "/universes/"+universeID+"/timelines", nil, http.StatusOK)
	var timelines []map[string]any
	_ = json.Unmarshal(timelinesData, &timelines)
	rootID := timelines[0]["id"].(string)
	c.mustStatus("POST", "/timelines/"+rootID+"/simulate", map[string]any{"ticks": 3, "sync": true}, http.StatusOK)
	c.mustStatus("POST", "/timelines/"+rootID+"/fork", map[string]any{"name": "Branch", "fork_tick": 2}, http.StatusCreated)

	exportData := c.mustStatus("GET", "/universes/"+universeID+"/export", nil, http.StatusOK)
	doc := decodeMap(t, exportData)
	if doc["format"] != "chronos.universe" || doc["schema_version"].(float64) != 1 {
		t.Fatalf("unexpected export header: %v", doc)
	}
	if strings.Contains(string(exportData), "password") || strings.Contains(string(exportData), "token") {
		t.Fatal("export leaked credentials")
	}
	// Other user imports it.
	c2, _ := registerUser(t, "importer")
	imported := decodeMap(t, c2.mustStatus("POST", "/universes/import", doc, http.StatusCreated))
	importedID := imported["id"].(string)
	detail := decodeMap(t, c2.mustStatus("GET", "/universes/"+importedID, nil, http.StatusOK))
	if len(detail["timelines"].([]any)) != 2 || len(detail["factions"].([]any)) != 2 || len(detail["relationships"].([]any)) != 1 {
		t.Fatalf("imported detail incomplete: %v", detail)
	}
	// Compare imported root snapshot hash with original.
	var importedTimelines []map[string]any
	for _, tlm := range detail["timelines"].([]any) {
		importedTimelines = append(importedTimelines, tlm.(map[string]any))
	}
	var importedRootID string
	for _, tl := range importedTimelines {
		if tl["parent_timeline_id"] == nil {
			importedRootID = tl["id"].(string)
		}
	}
	origSnap := decodeMap(t, c.mustStatus("GET", "/timelines/"+rootID+"/snapshots/3", nil, http.StatusOK))
	impSnap := decodeMap(t, c2.mustStatus("GET", "/timelines/"+importedRootID+"/snapshots/3", nil, http.StatusOK))
	if origSnap["state_hash"] != impSnap["state_hash"] {
		t.Fatal("imported snapshot hash differs")
	}
	// Imported timeline replay works.
	replay := decodeMap(t, c2.mustStatus("POST", "/timelines/"+importedRootID+"/replay", map[string]any{}, http.StatusOK))
	if replay["matches"] != true {
		t.Fatalf("imported replay mismatch: %v", replay)
	}

	// Tampered snapshot hash rejected.
	tampered := deepCopyDoc(t, doc)
	snap0 := tampered["timelines"].([]any)[0].(map[string]any)["snapshots"].([]any)[0].(map[string]any)
	faction := snap0["state"].(map[string]any)["factions"].([]any)[0].(map[string]any)
	faction["food"] = float64(999999)
	status, _ := c2.do("POST", "/universes/import", tampered, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("expected 400 tampered hash, got %d", status)
	}
	// Invalid values rejected.
	badValues := deepCopyDoc(t, doc)
	badFactions := badValues["universe"].(map[string]any)["factions"].([]any)
	badFactions[0].(map[string]any)["stability"] = float64(5000)
	status, _ = c2.do("POST", "/universes/import", badValues, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("expected 400 invalid faction values, got %d", status)
	}
	// Unsupported schema version rejected.
	badVersion := deepCopyDoc(t, doc)
	badVersion["schema_version"] = float64(99)
	status, _ = c2.do("POST", "/universes/import", badVersion, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("expected 400 unsupported schema version, got %d", status)
	}
	// Cyclic timeline references rejected.
	cyclic := deepCopyDoc(t, doc)
	tls := cyclic["timelines"].([]any)
	// Find branch and point its parent to itself.
	for _, raw := range tls {
		m := raw.(map[string]any)
		if m["parent_ref"] != nil {
			ref := m["ref"].(string)
			m["parent_ref"] = ref
		}
	}
	status, _ = c2.do("POST", "/universes/import", cyclic, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("expected 400 cyclic timelines, got %d", status)
	}

	// Export round-trip of a universe without extra branches.
	// Sharing read-only.
	shareRes := decodeMap(t, c.mustStatus("POST", "/universes/"+universeID+"/share", map[string]any{"label": "friends"}, http.StatusCreated))
	token := shareRes["token"].(string)
	anon := newClient(t)
	shared := decodeMap(t, anon.mustStatus("GET", "/shared/"+token, nil, http.StatusOK))
	if shared["universe"].(map[string]any)["id"].(string) != universeID {
		t.Fatal("shared universe mismatch")
	}
	anon.mustStatus("GET", "/shared/"+token+"/timelines/"+rootID+"/snapshots/3", nil, http.StatusOK)
	// Shared access is read-only.
	status, _ = anon.do("PATCH", "/universes/"+universeID, map[string]any{"name": "Nope"}, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated mutation, got %d", status)
	}
	// Shared compare works for timelines in the shared universe.
	tlData2 := c.mustStatus("GET", "/universes/"+universeID+"/timelines", nil, http.StatusOK)
	var tl2 []map[string]any
	_ = json.Unmarshal(tlData2, &tl2)
	if len(tl2) != 2 {
		t.Fatalf("expected 2 timelines, got %d", len(tl2))
	}
	cmp := decodeMap(t, anon.mustStatus("POST", "/shared/"+token+"/compare", map[string]any{"timeline_ids": []string{tl2[0]["id"].(string), tl2[1]["id"].(string)}}, http.StatusOK))
	if len(cmp["comparisons"].([]any)) != 1 {
		t.Fatal("shared comparison missing")
	}
	// Timelines from another universe are not accessible through the share token.
	status, _ = anon.do("POST", "/shared/"+token+"/compare", map[string]any{"timeline_ids": []string{rootID, importedTimelines[0]["id"].(string)}}, nil)
	if status != http.StatusNotFound {
		t.Fatalf("expected 404 cross-universe shared compare, got %d", status)
	}
	// Revoke share.
	shareID := shareRes["share"].(map[string]any)["id"].(string)
	c.mustStatus("DELETE", "/universes/"+universeID+"/share/"+shareID, nil, http.StatusNoContent)
	status, _ = anon.do("GET", "/shared/"+token, nil, nil)
	if status != http.StatusNotFound {
		t.Fatalf("expected 404 revoked share, got %d", status)
	}

	// Archive, restore, duplicate, delete.
	c.mustStatus("PATCH", "/universes/"+universeID, map[string]any{"archived": true}, http.StatusOK)
	status, _ = c.do("POST", "/timelines/"+rootID+"/simulate", map[string]any{"ticks": 1, "sync": true}, nil)
	if status != http.StatusConflict {
		t.Fatalf("expected 409 simulating archived universe, got %d", status)
	}
	c.mustStatus("PATCH", "/universes/"+universeID, map[string]any{"archived": false}, http.StatusOK)
	dup := decodeMap(t, c.mustStatus("POST", "/universes/"+universeID+"/duplicate", map[string]any{"name": "Exportable Copy"}, http.StatusCreated))
	dupID := dup["id"].(string)
	c.mustStatus("GET", "/universes/"+dupID+"/timelines", nil, http.StatusOK)
	c.mustStatus("DELETE", "/universes/"+dupID, nil, http.StatusNoContent)
	status, _ = c.do("GET", "/universes/"+dupID, nil, nil)
	if status != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", status)
	}
}

func deepCopyDoc(t *testing.T, doc map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestCompareEndpoint(t *testing.T) {
	resetDB(t)
	c, _ := registerUser(t, "compare")
	_, rootID := createRefUniverse(t, c, "Compare")
	c.mustStatus("POST", "/timelines/"+rootID+"/simulate", map[string]any{"ticks": 3, "sync": true}, http.StatusOK)
	child := decodeMap(t, c.mustStatus("POST", "/timelines/"+rootID+"/fork", map[string]any{"name": "Rich", "fork_tick": 1}, http.StatusCreated))
	childID := child["id"].(string)
	c.mustStatus("POST", "/timelines/"+childID+"/events", map[string]any{
		"id": "windfall", "name": "Windfall", "trigger_type": "scheduled", "scheduled_tick": 2,
		"effects": map[string]any{"food_delta": 100, "population_delta": 10}, "enabled": true,
	}, http.StatusCreated)
	c.mustStatus("POST", "/timelines/"+childID+"/simulate", map[string]any{"ticks": 2, "sync": true}, http.StatusOK)

	cmp := decodeMap(t, c.mustStatus("POST", "/compare", map[string]any{"timeline_ids": []string{rootID, childID}}, http.StatusOK))
	if cmp["compare_tick"].(float64) != 3 {
		t.Fatalf("unexpected compare tick: %v", cmp["compare_tick"])
	}
	comparisons := cmp["comparisons"].([]any)
	if len(comparisons) != 1 {
		t.Fatalf("expected one comparison, got %d", len(comparisons))
	}
	pair := comparisons[0].(map[string]any)
	if pair["divergence_tick"].(float64) != 2 {
		t.Fatalf("expected divergence at tick 2, got %v", pair["divergence_tick"])
	}
	metrics := pair["at_compare_tick"].(map[string]any)["metrics"].(map[string]any)
	foodMetrics := metrics["food"].(map[string]any)
	if foodMetrics["absolute_difference"].(float64) <= 0 {
		t.Fatalf("expected positive food difference: %v", foodMetrics)
	}
	if len(pair["executions_only_in_other"].([]any)) != 1 {
		t.Fatalf("expected windfall only in other: %v", pair["executions_only_in_other"])
	}
	if len(cmp["series"].([]any)) != 4 {
		t.Fatalf("expected 4 series points, got %d", len(cmp["series"].([]any)))
	}
	if len(cmp["divergence_points"].([]any)) != 1 {
		t.Fatalf("expected one divergence point")
	}
	// Invalid comparison requests.
	status, _ := c.do("POST", "/compare", map[string]any{"timeline_ids": []string{rootID}}, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("expected 400 single timeline, got %d", status)
	}
	status, _ = c.do("POST", "/compare", map[string]any{"timeline_ids": []string{rootID, childID}, "tick": 99}, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("expected 400 invalid compare tick, got %d", status)
	}
	// Unknown timeline not accessible.
	status, _ = c.do("POST", "/compare", map[string]any{"timeline_ids": []string{rootID, uuid.NewString()}}, nil)
	if status != http.StatusNotFound {
		t.Fatalf("expected 404 unknown timeline, got %d", status)
	}
}

func TestZeroDenominatorPercentageNull(t *testing.T) {
	resetDB(t)
	c, _ := registerUser(t, "zero")
	body := refUniverseBody("Zero")
	body["factions"] = []map[string]any{{
		"stable_id": "alpha", "name": "Alpha", "population": 0, "food": 0, "energy": 0,
		"materials": 0, "technology": 0, "stability": 0,
	}}
	u := decodeMap(t, c.mustStatus("POST", "/universes", body, http.StatusCreated))
	tlData := c.mustStatus("GET", "/universes/"+u["id"].(string)+"/timelines", nil, http.StatusOK)
	var tls []map[string]any
	_ = json.Unmarshal(tlData, &tls)
	rootID := tls[0]["id"].(string)
	c.mustStatus("POST", "/timelines/"+rootID+"/simulate", map[string]any{"ticks": 1, "sync": true}, http.StatusOK)
	child := decodeMap(t, c.mustStatus("POST", "/timelines/"+rootID+"/fork", map[string]any{"name": "Child", "fork_tick": 0}, http.StatusCreated))
	childID := child["id"].(string)
	c.mustStatus("POST", "/timelines/"+childID+"/events", map[string]any{
		"id": "gift", "name": "Gift", "trigger_type": "scheduled", "scheduled_tick": 1,
		"effects": map[string]any{"food_delta": 5}, "enabled": true,
	}, http.StatusCreated)
	c.mustStatus("POST", "/timelines/"+childID+"/simulate", map[string]any{"ticks": 1, "sync": true}, http.StatusOK)
	cmp := decodeMap(t, c.mustStatus("POST", "/compare", map[string]any{"timeline_ids": []string{rootID, childID}}, http.StatusOK))
	metrics := cmp["comparisons"].([]any)[0].(map[string]any)["at_compare_tick"].(map[string]any)["metrics"].(map[string]any)
	food := metrics["food"].(map[string]any)
	if food["baseline"].(float64) != 0 || food["other"].(float64) != 5 {
		t.Fatalf("unexpected zero baseline metrics: %v", food)
	}
	if food["percentage_difference"] != nil {
		t.Fatalf("expected null percentage_difference for zero baseline, got %v", food["percentage_difference"])
	}
	raw, _ := json.Marshal(cmp)
	if strings.Contains(string(raw), "NaN") || strings.Contains(string(raw), "Infinity") {
		t.Fatal("comparison contains NaN/Infinity")
	}
}
