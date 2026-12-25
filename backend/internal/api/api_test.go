package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"chronos/internal/config"
	"chronos/internal/store"

	"github.com/jackc/pgx/v5/pgxpool"
)

type testClient struct {
	http  *http.Client
	base  string
	csrf  string
	token string
}

func (tc *testClient) do(t *testing.T, method, path string, body any) *http.Response {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rdr = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, tc.base+path, rdr)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if tc.csrf != "" {
		req.Header.Set(CSRFHeaderName, tc.csrf)
	}
	resp, err := tc.http.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	return resp
}

func (tc *testClient) json(t *testing.T, method, path string, body any, dst any) int {
	t.Helper()
	resp := tc.do(t, method, path, body)
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if dst != nil && len(data) > 0 {
		if err := json.Unmarshal(data, dst); err != nil {
			t.Fatalf("%s %s: decode %s: %v", method, path, string(data), err)
		}
	}
	return resp.StatusCode
}

type testEnv struct {
	server *Server
	db     *pgxpool.Pool
	ts     *httptest.Server
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	url := os.Getenv("CHRONOS_TEST_DATABASE_URL")
	if url == "" {
		url = "postgres://chronos:chronos@127.0.0.1:55991/chronos_api_test?sslmode=disable"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Skipf("database unavailable: %v", err)
	}
	if err := store.Migrate(ctx, admin, store.MigrateDir()); err != nil {
		admin.Close()
		t.Fatalf("migrate: %v", err)
	}
	if _, err := admin.Exec(ctx, `TRUNCATE event_executions, events, snapshots, timelines, simulation_jobs,
        universe_shares, universes, sessions, users RESTART IDENTITY CASCADE`); err != nil {
		admin.Close()
		t.Fatalf("truncate: %v", err)
	}
	cfg := config.Load()
	cfg.DatabaseURL = url
	cfg.MigrationsDir = store.MigrateDir()
	cfg.Workers = 2
	cfg.SessionTTL = time.Hour
	srv, err := New(ctx, cfg)
	if err != nil {
		admin.Close()
		t.Fatalf("new server: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	env := &testEnv{server: srv, db: admin, ts: ts}
	t.Cleanup(func() {
		ts.Close()
		shutdownCtx, c := context.WithTimeout(context.Background(), 5*time.Second)
		defer c()
		srv.Shutdown(shutdownCtx)
		admin.Close()
	})
	return env
}

func newClient(t *testing.T) *testClient {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &testClient{http: &http.Client{Jar: jar, Timeout: 20 * time.Second}}
}

func register(t *testing.T, env *testEnv, email, username string) *testClient {
	t.Helper()
	tc := newClient(t)
	tc.base = env.ts.URL
	var out struct {
		User      map[string]any `json:"user"`
		CSRFToken string         `json:"csrf_token"`
	}
	code := tc.json(t, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email": email, "username": username, "password": "supersecret123", "display_name": "Test",
	}, &out)
	if code != http.StatusCreated {
		t.Fatalf("register status %d: %+v", code, out)
	}
	tc.csrf = out.CSRFToken
	return tc
}

func login(t *testing.T, env *testEnv, loginID string) *testClient {
	t.Helper()
	tc := newClient(t)
	tc.base = env.ts.URL
	var out struct {
		CSRFToken string `json:"csrf_token"`
	}
	code := tc.json(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"login": loginID, "password": "supersecret123",
	}, &out)
	if code != http.StatusOK {
		t.Fatalf("login status %d", code)
	}
	tc.csrf = out.CSRFToken
	return tc
}

func referenceConfigBody(seed int64) map[string]any {
	return map[string]any{
		"name": "Reference", "seed": seed,
		"config": map[string]any{
			"factions": []any{map[string]any{
				"id": "f1", "name": "Alpha", "description": "reference",
				"initial_state": map[string]int64{
					"population": 100, "food": 100, "energy": 100,
					"materials": 100, "technology": 10, "stability": 500,
				},
			}},
		},
	}
}

func createUniverse(t *testing.T, tc *testClient, body map[string]any) (string, string) {
	t.Helper()
	var out struct {
		Universe struct {
			ID string `json:"id"`
		} `json:"universe"`
		RootTimelineID string `json:"root_timeline_id"`
	}
	code := tc.json(t, http.MethodPost, "/api/v1/universes", body, &out)
	if code != http.StatusCreated {
		t.Fatalf("create universe status %d", code)
	}
	return out.Universe.ID, out.RootTimelineID
}

func userID(t *testing.T, tc *testClient) string {
	t.Helper()
	var out struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if code := tc.json(t, http.MethodGet, "/api/v1/auth/me", nil, &out); code != http.StatusOK {
		t.Fatalf("me status %d", code)
	}
	return out.User.ID
}

func simulate(t *testing.T, tc *testClient, timelineID string, ticks int64) string {
	t.Helper()
	var out struct {
		Job struct {
			ID string `json:"id"`
		} `json:"job"`
	}
	code := tc.json(t, http.MethodPost, "/api/v1/timelines/"+timelineID+"/simulate", map[string]int64{"ticks": ticks}, &out)
	if code != http.StatusAccepted {
		t.Fatalf("simulate status %d", code)
	}
	return out.Job.ID
}

func waitJob(t *testing.T, tc *testClient, jobID, want string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		var out struct {
			Job map[string]any `json:"job"`
		}
		if code := tc.json(t, http.MethodGet, "/api/v1/jobs/"+jobID, nil, &out); code != http.StatusOK {
			t.Fatalf("get job status %d", code)
		}
		if out.Job["status"] == want || out.Job["status"] == "failed" || out.Job["status"] == "cancelled" {
			return out.Job
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("job %s did not reach %s", jobID, want)
	return nil
}

func snapshotState(t *testing.T, tc *testClient, timelineID string, tick int64) map[string]any {
	t.Helper()
	var out struct {
		State    map[string]any `json:"state"`
		Verified bool           `json:"verified"`
	}
	code := tc.json(t, http.MethodGet, fmt.Sprintf("/api/v1/timelines/%s/snapshots/%d", timelineID, tick), nil, &out)
	if code != http.StatusOK {
		t.Fatalf("snapshot status %d", code)
	}
	if !out.Verified {
		t.Fatalf("snapshot %d not verified", tick)
	}
	return out.State
}

func TestAuthenticationFlowAndCSRF(t *testing.T) {
	env := newTestEnv(t)
	tc := register(t, env, "auth@example.com", "authuser")

	var me struct {
		User map[string]any `json:"user"`
	}
	if code := tc.json(t, http.MethodGet, "/api/v1/auth/me", nil, &me); code != http.StatusOK {
		t.Fatalf("me status %d", code)
	}
	if me.User["username"] != "authuser" {
		t.Fatalf("unexpected user %+v", me.User)
	}

	// Duplicate registration must conflict.
	if code := tc.json(t, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email": "auth@example.com", "username": "other", "password": "supersecret123",
	}, nil); code != http.StatusConflict {
		t.Fatalf("duplicate register status %d, want 409", code)
	}
	// Wrong password rejected.
	bad := newClient(t)
	bad.base = env.ts.URL
	if code := bad.json(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"login": "authuser", "password": "wrongpassword",
	}, nil); code != http.StatusUnauthorized {
		t.Fatalf("bad login status %d, want 401", code)
	}
	// Missing CSRF token on mutation is forbidden.
	noCSRF := newClient(t)
	noCSRF.base = env.ts.URL
	var loginOut struct {
		CSRFToken string `json:"csrf_token"`
	}
	if code := noCSRF.json(t, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"login": "authuser", "password": "supersecret123",
	}, &loginOut); code != http.StatusOK {
		t.Fatalf("login status %d", code)
	}
	if code := noCSRF.json(t, http.MethodPost, "/api/v1/universes", referenceConfigBody(1), nil); code != http.StatusForbidden {
		t.Fatalf("mutation without CSRF status %d, want 403", code)
	}
	// Logout revokes the session.
	if code := tc.json(t, http.MethodPost, "/api/v1/auth/logout", nil, nil); code != http.StatusNoContent {
		t.Fatalf("logout status %d", code)
	}
	if code := tc.json(t, http.MethodGet, "/api/v1/auth/me", nil, nil); code != http.StatusUnauthorized {
		t.Fatalf("me after logout status %d, want 401", code)
	}
}

func TestUniverseAuthorizationAndSharing(t *testing.T) {
	env := newTestEnv(t)
	owner := register(t, env, "owner@example.com", "owneruser")
	other := register(t, env, "other@example.com", "otheruser")
	universeID, root := createUniverse(t, owner, referenceConfigBody(2))

	var out map[string]any
	if code := other.json(t, http.MethodGet, "/api/v1/universes/"+universeID, nil, &out); code != http.StatusNotFound {
		t.Fatalf("unauthenticated owner lookup status %d, want 404", code)
	}
	// Owner shares read-only access.
	if code := owner.json(t, http.MethodPost, "/api/v1/universes/"+universeID+"/shares", map[string]string{
		"email": "other@example.com", "permission": "read",
	}, nil); code != http.StatusNoContent {
		t.Fatalf("share status %d", code)
	}
	var uni struct {
		Universe map[string]any `json:"universe"`
	}
	if code := other.json(t, http.MethodGet, "/api/v1/universes/"+universeID, nil, &uni); code != http.StatusOK {
		t.Fatalf("shared read status %d", code)
	}
	if uni.Universe["access"] != "read" {
		t.Fatalf("access = %v, want read", uni.Universe["access"])
	}
	if code := other.json(t, http.MethodPatch, "/api/v1/universes/"+universeID, map[string]any{
		"name": "Hacked",
	}, nil); code != http.StatusForbidden {
		t.Fatalf("shared mutation status %d, want 403", code)
	}
	if code := other.json(t, http.MethodPost, "/api/v1/timelines/"+root+"/simulate", map[string]int64{"ticks": 1}, nil); code != http.StatusForbidden {
		t.Fatalf("shared simulate status %d, want 403", code)
	}
	// Deletion requires an exact name confirmation.
	if code := owner.json(t, http.MethodDelete, "/api/v1/universes/"+universeID, nil, nil); code != http.StatusConflict {
		t.Fatalf("delete without confirm status %d, want 409", code)
	}
	if code := owner.json(t, http.MethodDelete, "/api/v1/universes/"+universeID+"?confirm=Reference", nil, nil); code != http.StatusNoContent {
		t.Fatalf("delete confirmed status %d, want 204", code)
	}
}

func TestReferenceScenarioThroughAPI(t *testing.T) {
	env := newTestEnv(t)
	tc := register(t, env, "ref@example.com", "refuser")
	_, root := createUniverse(t, tc, referenceConfigBody(42))
	job := simulate(t, tc, root, 2)
	waitJob(t, tc, job, "completed")

	tick1 := snapshotState(t, tc, root, 1)
	got1 := tick1["factions"].([]any)[0].(map[string]any)["state"].(map[string]any)
	want1 := map[string]float64{"population": 101, "food": 200, "energy": 100, "materials": 110, "technology": 10, "stability": 505}
	for k, v := range want1 {
		if got1[k] != v {
			t.Fatalf("tick1 %s = %v, want %v", k, got1[k], v)
		}
	}
	tick2 := snapshotState(t, tc, root, 2)
	got2 := tick2["factions"].([]any)[0].(map[string]any)["state"].(map[string]any)
	want2 := map[string]float64{"population": 102, "food": 301, "energy": 100, "materials": 120, "technology": 10, "stability": 510}
	for k, v := range want2 {
		if got2[k] != v {
			t.Fatalf("tick2 %s = %v, want %v", k, got2[k], v)
		}
	}
	// Deterministic replay reproduces the same canonical hash.
	var replay struct {
		StateHash string `json:"state_hash"`
	}
	if code := tc.json(t, http.MethodPost, "/api/v1/timelines/"+root+"/replay", map[string]int64{
		"from_tick": 0, "to_tick": 2,
	}, &replay); code != http.StatusOK {
		t.Fatalf("replay status %d", code)
	}
	var snap struct {
		StateHash string `json:"state_hash"`
	}
	_ = tc.json(t, http.MethodGet, "/api/v1/timelines/"+root+"/snapshots/2", nil, &snap)
	if replay.StateHash != snap.StateHash {
		t.Fatalf("replay hash %s != committed hash %s", replay.StateHash, snap.StateHash)
	}
}

func TestConcurrentSimulationJobRejection(t *testing.T) {
	env := newTestEnv(t)
	tc := register(t, env, "conc@example.com", "concuser")
	_, root := createUniverse(t, tc, referenceConfigBody(3))
	u, _ := env.server.store.GetTimeline(context.Background(), root)
	// Occupy the single active job slot directly.
	if _, err := env.server.store.CreateJob(context.Background(), u.ID, 5, userID(t, tc)); err != nil {
		t.Fatalf("occupy job: %v", err)
	}
	var out map[string]any
	code := tc.json(t, http.MethodPost, "/api/v1/timelines/"+root+"/simulate", map[string]int64{"ticks": 5}, &out)
	if code != http.StatusConflict {
		t.Fatalf("concurrent simulate status %d, want 409: %v", code, out)
	}
}

func TestScheduledEventExecutesExactlyOnce(t *testing.T) {
	env := newTestEnv(t)
	tc := register(t, env, "evt@example.com", "evtuser")
	_, root := createUniverse(t, tc, referenceConfigBody(4))
	var evOut struct {
		Event map[string]any `json:"event"`
	}
	if code := tc.json(t, http.MethodPost, "/api/v1/timelines/"+root+"/events", map[string]any{
		"name":    "Harvest",
		"trigger": map[string]any{"kind": "scheduled", "at_tick": 2},
		"effects": []any{map[string]any{
			"kind": "resource", "resource": "food", "source_faction_id": "f1", "amount": 50,
		}},
	}, &evOut); code != http.StatusCreated {
		t.Fatalf("create event status %d", code)
	}
	job := simulate(t, tc, root, 5)
	waitJob(t, tc, job, "completed")
	st := snapshotState(t, tc, root, 3)
	fs := st["factions"].([]any)[0].(map[string]any)["state"].(map[string]any)
	if fs["food"] != float64(453) {
		t.Fatalf("food at tick 3 = %v, want 453", fs["food"])
	}
	// Run additional ticks; the one-time scheduled effect must not be applied again.
	job = simulate(t, tc, root, 2)
	waitJob(t, tc, job, "completed")
	st = snapshotState(t, tc, root, 5)
	fs = st["factions"].([]any)[0].(map[string]any)["state"].(map[string]any)
	if fs["food"] != float64(660) {
		t.Fatalf("food at tick 5 = %v, want 660", fs["food"])
	}
	var events struct {
		Events []map[string]any `json:"events"`
	}
	_ = tc.json(t, http.MethodGet, "/api/v1/timelines/"+root+"/events", nil, &events)
	found := false
	for _, e := range events.Events {
		if e["name"] == "Harvest" {
			found = true
			if e["status"] != "executed" || e["execution_tick"] != float64(2) {
				t.Fatalf("event status = %v tick %v", e["status"], e["execution_tick"])
			}
		}
	}
	if !found {
		t.Fatal("created event missing")
	}
}

func TestConditionalEventOnce(t *testing.T) {
	env := newTestEnv(t)
	tc := register(t, env, "cond@example.com", "conduser")
	_, root := createUniverse(t, tc, referenceConfigBody(5))
	var evOut struct {
		Event map[string]any `json:"event"`
	}
	if code := tc.json(t, http.MethodPost, "/api/v1/timelines/"+root+"/events", map[string]any{
		"name": "Boom",
		"trigger": map[string]any{
			"kind": "conditional", "once": true,
			"conditions": []any{map[string]any{
				"faction_id": "f1", "field": "population", "operator": "gte", "value": 101,
			}},
		},
		"effects": []any{map[string]any{
			"kind": "technology", "source_faction_id": "f1", "amount": 5,
		}},
	}, &evOut); code != http.StatusCreated {
		t.Fatalf("create conditional event status %d: %v", code, evOut)
	}
	job := simulate(t, tc, root, 4)
	waitJob(t, tc, job, "completed")
	var replay struct {
		Executions []map[string]any `json:"executions"`
	}
	if code := tc.json(t, http.MethodPost, "/api/v1/timelines/"+root+"/replay", map[string]int64{"from_tick": 0, "to_tick": 4}, &replay); code != http.StatusOK {
		t.Fatalf("replay status %d", code)
	}
	count := 0
	for _, x := range replay.Executions {
		if x["event_id"] == evOut.Event["id"] {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("one-time conditional event executed %d times, want 1", count)
	}
	st := snapshotState(t, tc, root, 4)
	fs := st["factions"].([]any)[0].(map[string]any)["state"].(map[string]any)
	if fs["technology"] != float64(15) {
		t.Fatalf("technology = %v, want 15", fs["technology"])
	}
}

func TestBranchIsolationThroughAPI(t *testing.T) {
	env := newTestEnv(t)
	tc := register(t, env, "branch@example.com", "branchuser")
	_, root := createUniverse(t, tc, referenceConfigBody(6))
	job := simulate(t, tc, root, 3)
	waitJob(t, tc, job, "completed")

	var forkOut struct {
		Timeline struct {
			ID       string `json:"id"`
			ParentID string `json:"parent_id"`
		} `json:"timeline"`
	}
	if code := tc.json(t, http.MethodPost, "/api/v1/timelines/"+root+"/fork", map[string]any{
		"fork_tick": 2, "name": "Branch",
	}, &forkOut); code != http.StatusCreated {
		t.Fatalf("fork status %d", code)
	}
	child := forkOut.Timeline.ID
	parentSnap2 := snapshotState(t, tc, root, 2)
	childSnap2 := snapshotState(t, tc, child, 2)
	if fmt.Sprint(parentSnap2["factions"]) != fmt.Sprint(childSnap2["factions"]) {
		t.Fatal("child did not inherit the exact fork state")
	}
	job = simulate(t, tc, child, 2)
	waitJob(t, tc, job, "completed")
	var timeline struct {
		Timeline struct {
			CurrentTick int64 `json:"current_tick"`
		} `json:"timeline"`
	}
	_ = tc.json(t, http.MethodGet, "/api/v1/timelines/"+root, nil, &timeline)
	if timeline.Timeline.CurrentTick != 3 {
		t.Fatalf("parent tick = %d, want 3 (parent mutated)", timeline.Timeline.CurrentTick)
	}
	parentSnap2After := snapshotState(t, tc, root, 2)
	if fmt.Sprint(parentSnap2["factions"]) != fmt.Sprint(parentSnap2After["factions"]) {
		t.Fatal("parent historical snapshot changed after child simulation")
	}
	// Nested branching from the child.
	var nested struct {
		Timeline struct {
			ID string `json:"id"`
		} `json:"timeline"`
	}
	if code := tc.json(t, http.MethodPost, "/api/v1/timelines/"+child+"/fork", map[string]any{
		"fork_tick": 3, "name": "Nested",
	}, &nested); code != http.StatusCreated {
		t.Fatalf("nested fork status %d", code)
	}
}

func TestCancellationStateAndAPI(t *testing.T) {
	env := newTestEnv(t)
	tc := register(t, env, "cancel@example.com", "canceluser")
	_, root := createUniverse(t, tc, referenceConfigBody(7))
	u, err := env.server.store.GetTimeline(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	job, err := env.server.store.CreateJob(context.Background(), u.ID, 10, userID(t, tc))
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if code := tc.json(t, http.MethodPost, "/api/v1/jobs/"+job.ID+"/cancel", nil, &out); code != http.StatusOK {
		t.Fatalf("cancel status %d", code)
	}
	if out["status"] != "cancelled" {
		t.Fatalf("status = %v, want cancelled", out["status"])
	}
	var tl struct {
		Timeline struct {
			CurrentTick int64 `json:"current_tick"`
		} `json:"timeline"`
	}
	_ = tc.json(t, http.MethodGet, "/api/v1/timelines/"+root, nil, &tl)
	if tl.Timeline.CurrentTick != 0 {
		t.Fatalf("cancellation changed committed tick to %d", tl.Timeline.CurrentTick)
	}
}

func TestImportExportValidation(t *testing.T) {
	env := newTestEnv(t)
	tc := register(t, env, "imp@example.com", "impuser")
	universeID, _ := createUniverse(t, tc, referenceConfigBody(8))

	var exp struct {
		Format  string `json:"format"`
		Version int    `json:"version"`
	}
	if code := tc.json(t, http.MethodGet, "/api/v1/universes/"+universeID+"/export", nil, &exp); code != http.StatusOK {
		t.Fatalf("export status %d", code)
	}
	// Malformed documents are rejected.
	var errOut map[string]any
	if code := tc.json(t, http.MethodPost, "/api/v1/universes/import", map[string]any{
		"document": map[string]any{"format": "nope", "version": 99},
	}, &errOut); code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid import status %d, want 422: %v", code, errOut)
	}
	// Valid export round-trips into a new universe owned by the importer.
	var doc map[string]any
	_ = tc.json(t, http.MethodGet, "/api/v1/universes/"+universeID+"/export", nil, &doc)
	var imported struct {
		Universe struct {
			ID string `json:"id"`
		} `json:"universe"`
	}
	if code := tc.json(t, http.MethodPost, "/api/v1/universes/import", map[string]any{
		"document": doc,
	}, &imported); code != http.StatusCreated {
		t.Fatalf("valid import status %d", code)
	}
	if imported.Universe.ID == universeID {
		t.Fatal("import reused the original identifier")
	}
}

func TestCompareAvoidsNaNAndInfinity(t *testing.T) {
	env := newTestEnv(t)
	tc := register(t, env, "cmp@example.com", "cmpuser")
	// Baseline faction has population zero so percentage differences must be null.
	body := map[string]any{
		"name": "Compare", "seed": 9,
		"config": map[string]any{
			"factions": []any{map[string]any{
				"id": "z", "name": "Zero",
				"initial_state": map[string]int64{"population": 0, "food": 0, "energy": 0, "materials": 0, "technology": 0, "stability": 0},
			}},
		},
	}
	_, root := createUniverse(t, tc, body)
	job := simulate(t, tc, root, 2)
	waitJob(t, tc, job, "completed")
	var forkOut struct {
		Timeline struct {
			ID string `json:"id"`
		} `json:"timeline"`
	}
	code := tc.json(t, http.MethodPost, "/api/v1/timelines/"+root+"/fork", map[string]any{"name": "Other"}, &forkOut)
	if code != http.StatusCreated {
		t.Fatalf("fork status %d", code)
	}
	child := forkOut.Timeline.ID
	if code := tc.json(t, http.MethodPost, "/api/v1/timelines/"+child+"/events", map[string]any{
		"name":    "Gift",
		"trigger": map[string]any{"kind": "scheduled", "at_tick": 3},
		"effects": []any{map[string]any{
			"kind": "resource", "resource": "food", "source_faction_id": "z", "amount": 100,
		}},
	}, nil); code != http.StatusCreated {
		t.Fatalf("event status %d", code)
	}
	job = simulate(t, tc, child, 1)
	waitJob(t, tc, job, "completed")
	job = simulate(t, tc, root, 1)
	waitJob(t, tc, job, "completed")

	var cmpResp struct {
		Tick           int64  `json:"tick"`
		DivergenceTick *int64 `json:"divergence_tick"`
	}
	resp := tc.do(t, http.MethodPost, "/api/v1/compare", map[string]any{
		"timeline_ids": []string{root, child}, "tick": 3,
	})
	data, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("compare status %d: %s", resp.StatusCode, string(data))
	}
	if bytes.Contains(data, []byte("NaN")) || bytes.Contains(data, []byte("Infinity")) {
		t.Fatalf("comparison response contains NaN/Infinity: %s", string(data))
	}
	if err := json.Unmarshal(data, &cmpResp); err != nil {
		t.Fatal(err)
	}
	if cmpResp.DivergenceTick == nil || *cmpResp.DivergenceTick != 3 {
		t.Fatalf("divergence tick = %v, want 3", cmpResp.DivergenceTick)
	}

}

func TestArchiveRestoreDuplicateDelete(t *testing.T) {
	env := newTestEnv(t)
	tc := register(t, env, "arch@example.com", "archuser")
	universeID, _ := createUniverse(t, tc, referenceConfigBody(10))
	var out struct {
		Universe struct {
			Status string `json:"status"`
		} `json:"universe"`
	}
	if code := tc.json(t, http.MethodPost, "/api/v1/universes/"+universeID+"/archive", nil, &out); code != http.StatusOK {
		t.Fatalf("archive status %d", code)
	}
	if out.Universe.Status != "archived" {
		t.Fatalf("status = %s, want archived", out.Universe.Status)
	}
	if code := tc.json(t, http.MethodPost, "/api/v1/universes/"+universeID+"/restore", nil, &out); code != http.StatusOK {
		t.Fatalf("restore status %d", code)
	}
	if out.Universe.Status != "active" {
		t.Fatalf("status = %s, want active", out.Universe.Status)
	}
	var dupe struct {
		Universe struct {
			ID string `json:"id"`
		} `json:"universe"`
	}
	if code := tc.json(t, http.MethodPost, "/api/v1/universes/"+universeID+"/duplicate", nil, &dupe); code != http.StatusCreated {
		t.Fatalf("duplicate status %d", code)
	}
	if dupe.Universe.ID == universeID {
		t.Fatal("duplicate reused identifier")
	}
	_ = tc.json(t, http.MethodDelete, "/api/v1/universes/"+universeID+"?confirm=Reference", nil, nil)
	var list struct {
		Universes []map[string]any `json:"universes"`
	}
	_ = tc.json(t, http.MethodGet, "/api/v1/universes", nil, &list)
	if len(list.Universes) != 1 {
		t.Fatalf("after delete list has %d universes, want 1", len(list.Universes))
	}
}

func TestSSEStreamDeliversProgress(t *testing.T) {
	env := newTestEnv(t)
	tc := register(t, env, "sse@example.com", "sseuser")
	_, root := createUniverse(t, tc, referenceConfigBody(11))
	job := simulate(t, tc, root, 2)
	req, err := http.NewRequest(http.MethodGet, env.ts.URL+"/api/v1/jobs/"+job+"/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, ck := range tc.http.Jar.Cookies(req.URL) {
		req.AddCookie(ck)
	}
	resp, err := tc.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("content type = %q", ct)
	}
	buf := make([]byte, 0, 4096)
	tmp := make([]byte, 1024)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && !bytes.Contains(buf, []byte(`"status":"completed"`)) {
		n, err := resp.Body.Read(tmp)
		buf = append(buf, tmp[:n]...)
		if err != nil {
			break
		}
	}
	if !bytes.Contains(buf, []byte(`"status":"completed"`)) {
		t.Fatalf("stream did not deliver completion: %s", string(buf))
	}
}
