package api_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"chronos/backend/internal/api"
	"chronos/backend/internal/jobs"
	"chronos/backend/internal/sim"
	"chronos/backend/internal/store"
)

const csrfHeader = api.CSRFHeader
const csrfValue = api.CSRFValue

type harness struct {
	t       *testing.T
	store   *store.Store
	server  *httptest.Server
	client  *http.Client
	baseURL string
}

func setup(t *testing.T) *harness {
	t.Helper()
	dsn := os.Getenv("CHRONOS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CHRONOS_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	st, err := store.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect test database: %v", err)
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	_, err = st.Pool().Exec(ctx, `TRUNCATE event_executions, simulation_jobs, snapshots, timeline_events,
		timelines, rules, relationships, factions, universe_shares, universes, sessions, users RESTART IDENTITY CASCADE`)
	if err != nil {
		t.Fatalf("truncate: %v", err)
	}
	manager := jobs.NewManager(st, 2, 1000)
	srv := api.NewServer(api.Config{
		Store: st, Jobs: manager, BcryptCost: 4,
		SessionTTL: time.Hour, MaxBodyBytes: 2 << 20,
	})
	ts := httptest.NewServer(srv.Handler())
	h := &harness{
		t: t, store: st, server: ts, baseURL: ts.URL,
		client: &http.Client{Timeout: 20 * time.Second},
	}
	t.Cleanup(func() {
		ts.Close()
		st.Close()
	})
	return h
}

type client struct {
	h     *harness
	cookie string
}

func (h *harness) newClient() *client { return &client{h: h} }

func (c *client) do(method, path string, body any, csrf bool) (int, []byte) {
	c.h.t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			c.h.t.Fatal(err)
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.h.baseURL+path, r)
	if err != nil {
		c.h.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if csrf {
		req.Header.Set(csrfHeader, csrfValue)
	}
	if c.cookie != "" {
		req.AddCookie(&http.Cookie{Name: api.SessionCookie, Value: c.cookie})
	}
	resp, err := c.h.client.Do(req)
	if err != nil {
		c.h.t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		c.h.t.Fatal(err)
	}
	if set := resp.Header.Get("Set-Cookie"); set != "" {
		for _, part := range strings.Split(set, ";") {
			if strings.HasPrefix(strings.TrimSpace(part), api.SessionCookie+"=") {
				c.cookie = strings.TrimPrefix(strings.TrimSpace(part), api.SessionCookie+"=")
			}
		}
	}
	return resp.StatusCode, data
}

func (c *client) must(method, path string, body any, want int) map[string]any {
	c.h.t.Helper()
	status, data := c.do(method, path, body, true)
	if status != want {
		c.h.t.Fatalf("%s %s: status %d, want %d; body=%s", method, path, status, want, data)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		c.h.t.Fatalf("decode %s: %v (%s)", path, err, data)
	}
	return out
}

func (c *client) register(email, name string) string {
	c.h.t.Helper()
	out := c.must("POST", "/api/v1/auth/register", map[string]any{
		"email": email, "display_name": name, "password": "password123",
	}, http.StatusCreated)
	return out["user"].(map[string]any)["id"].(string)
}

func defaultFactions() []sim.Faction {
	return []sim.Faction{
		{ID: "sol", Name: "Solarian Collective", Population: 100, Food: 100, Energy: 100, Materials: 100, Technology: 10, Stability: 500},
		{ID: "ves", Name: "Vesper League", Population: 50, Food: 80, Energy: 90, Materials: 60, Technology: 20, Stability: 450},
	}
}

func createUniverse(c *client, name string, extra ...map[string]any) string {
	c.h.t.Helper()
	body := map[string]any{
		"name": name, "description": "test universe", "seed": 42,
		"factions": defaultFactions(),
		"relationships": []sim.Relationship{
			{SourceFactionID: "sol", TargetFactionID: "ves", Score: 25, Status: sim.StatusCooperation},
		},
		"rules": sim.DefaultRules(),
		"events": []sim.Event{},
	}
	for _, m := range extra {
		for k, v := range m {
			body[k] = v
		}
	}
	out := c.must("POST", "/api/v1/universes", body, http.StatusCreated)
	return out["universe"].(map[string]any)["id"].(string)
}

func rootTimelineID(c *client, universeID string) string {
	c.h.t.Helper()
	out := c.must("GET", "/api/v1/universes/"+universeID, nil, http.StatusOK)
	tls := out["universe"].(map[string]any)["timelines"].([]any)
	return tls[0].(map[string]any)["id"].(string)
}

func waitJob(c *client, jobID string) map[string]any {
	c.h.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		out := c.must("GET", "/api/v1/jobs/"+jobID, nil, http.StatusOK)
		j := out["job"].(map[string]any)
		if j["status"] == "completed" || j["status"] == "failed" || j["status"] == "cancelled" {
			return j
		}
		time.Sleep(15 * time.Millisecond)
	}
	c.h.t.Fatalf("job %s did not finish in time", jobID)
	return nil
}

func TestAuthAndCSRF(t *testing.T) {
	h := setup(t)
	c := h.newClient()
	// Register without CSRF header must be rejected.
	status, _ := c.do("POST", "/api/v1/auth/register", map[string]any{
		"email": "a@example.com", "display_name": "Alice", "password": "password123",
	}, false)
	if status != http.StatusForbidden {
		t.Fatalf("expected CSRF rejection, got %d", status)
	}
	c.register("a@example.com", "Alice")
	me := c.must("GET", "/api/v1/auth/me", nil, http.StatusOK)
	if me["user"].(map[string]any)["email"] != "a@example.com" {
		t.Fatalf("unexpected me: %v", me)
	}
	status, _ = c.do("POST", "/api/v1/auth/register", map[string]any{
		"email": "a@example.com", "display_name": "Alice2", "password": "password123",
	}, true)
	if status != http.StatusConflict {
		t.Fatalf("duplicate email should be 409, got %d", status)
	}
	// Unauthenticated access.
	anon := h.newClient()
	status, _ = anon.do("GET", "/api/v1/universes", nil, false)
	if status != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", status)
	}
	c.must("POST", "/api/v1/auth/logout", nil, http.StatusOK)
	status, _ = c.do("GET", "/api/v1/auth/me", nil, false)
	if status != http.StatusUnauthorized {
		t.Fatalf("session should be revoked, got %d", status)
	}
	// Login success and failure.
	status, _ = c.do("POST", "/api/v1/auth/login", map[string]any{
		"email": "a@example.com", "password": "wrongpassword",
	}, true)
	if status != http.StatusUnauthorized {
		t.Fatalf("bad login should be 401, got %d", status)
	}
	c.must("POST", "/api/v1/auth/login", map[string]any{
		"email": "a@example.com", "password": "password123",
	}, http.StatusOK)
	me = c.must("GET", "/api/v1/auth/me", nil, http.StatusOK)
	if me["user"].(map[string]any)["display_name"] != "Alice" {
		t.Fatalf("login failed to restore profile")
	}
}

func TestUniverseCRUDAuthorizationAndSharing(t *testing.T) {
	h := setup(t)
	alice := h.newClient()
	bob := h.newClient()
	aliceID := alice.register("alice@example.com", "Alice")
	bobID := bob.register("bob@example.com", "Bob")
	uid := createUniverse(alice, "Alpha")
	tl := rootTimelineID(alice, uid)

	// Bob cannot read Alice's universe or timeline.
	status, _ := bob.do("GET", "/api/v1/universes/"+uid, nil, false)
	if status != http.StatusForbidden {
		t.Fatalf("expected 403 for Bob, got %d", status)
	}
	status, _ = bob.do("GET", "/api/v1/timelines/"+tl, nil, false)
	if status != http.StatusForbidden {
		t.Fatalf("expected 403 timeline for Bob, got %d", status)
	}
	// Patching metadata and seed.
	alice.must("PATCH", "/api/v1/universes/"+uid, map[string]any{"name": "Alpha II", "seed": 99}, http.StatusOK)
	// Grant read-only share.
	alice.must("POST", "/api/v1/universes/"+uid+"/shares", map[string]any{"email": "bob@example.com"}, http.StatusCreated)
	out := bob.must("GET", "/api/v1/universes/"+uid, nil, http.StatusOK)
	if out["universe"].(map[string]any)["access"] != "read" {
		t.Fatalf("expected read access")
	}
	bob.must("GET", "/api/v1/universes/"+uid+"/export", nil, http.StatusOK)
	status, _ = bob.do("POST", "/api/v1/timelines/"+tl+"/simulate", map[string]any{"target_tick": 1}, true)
	if status != http.StatusForbidden {
		t.Fatalf("read-only share must not simulate, got %d", status)
	}
	alice.must("DELETE", "/api/v1/universes/"+uid+"/shares/"+bobID, nil, http.StatusOK)
	status, _ = bob.do("GET", "/api/v1/universes/"+uid, nil, false)
	if status != http.StatusForbidden {
		t.Fatalf("share revocation failed, got %d", status)
	}
	// Duplicate, archive, restore, delete with confirmation.
	dup := alice.must("POST", "/api/v1/universes/"+uid+"/duplicate", map[string]any{"name": "Alpha Copy"}, http.StatusCreated)
	copyID := dup["universe"].(map[string]any)["id"].(string)
	alice.must("POST", "/api/v1/universes/"+copyID+"/archive", map[string]any{"archived": true}, http.StatusOK)
	list := alice.must("GET", "/api/v1/universes", nil, http.StatusOK)
	if len(list["universes"].([]any)) != 1 {
		t.Fatalf("archived universe should be hidden by default")
	}
	alice.must("POST", "/api/v1/universes/"+copyID+"/archive", map[string]any{"archived": false}, http.StatusOK)
	status, _ = alice.do("DELETE", "/api/v1/universes/"+copyID, nil, true)
	if status != http.StatusBadRequest {
		t.Fatalf("delete without confirmation should be 400, got %d", status)
	}
	alice.must("DELETE", "/api/v1/universes/"+copyID+"?confirm=Alpha+Copy", nil, http.StatusOK)
	_ = aliceID
}

func TestReferenceScenarioAndReplayViaAPI(t *testing.T) {
	h := setup(t)
	c := h.newClient()
	c.register("ref@example.com", "Ref")
	uid := createUniverse(c, "Reference", map[string]any{
		"factions": []sim.Faction{{
			ID: "sol", Name: "Solarian Collective", Population: 100, Food: 100, Energy: 100,
			Materials: 100, Technology: 10, Stability: 500,
		}},
		"relationships": []sim.Relationship{},
	})
	tl := rootTimelineID(c, uid)
	allTL := c.must("GET", "/api/v1/timelines", nil, http.StatusOK)["timelines"].([]any)
	if len(allTL) != 1 || allTL[0].(map[string]any)["universe_name"] != "Reference" {
		t.Fatalf("accessible timelines endpoint failed: %v", allTL)
	}
	job1 := c.must("POST", "/api/v1/timelines/"+tl+"/simulate", map[string]any{"target_tick": 1}, http.StatusAccepted)
	j := waitJob(c, job1["job"].(map[string]any)["id"].(string))
	if j["status"] != "completed" {
		t.Fatalf("job failed: %v", j)
	}
	s1 := c.must("GET", "/api/v1/timelines/"+tl+"/snapshots/1", nil, http.StatusOK)["snapshot"].(map[string]any)
	f1 := s1["state"].(map[string]any)["factions"].([]any)[0].(map[string]any)
	if f1["population"] != float64(101) || f1["food"] != float64(200) || f1["energy"] != float64(100) ||
		f1["materials"] != float64(110) || f1["technology"] != float64(10) || f1["stability"] != float64(505) {
		t.Fatalf("tick 1 mismatch: %v", f1)
	}
	job2 := c.must("POST", "/api/v1/timelines/"+tl+"/simulate", map[string]any{"target_tick": 2}, http.StatusAccepted)
	waitJob(c, job2["job"].(map[string]any)["id"].(string))
	s2 := c.must("GET", "/api/v1/timelines/"+tl+"/snapshots/2", nil, http.StatusOK)["snapshot"].(map[string]any)
	f2 := s2["state"].(map[string]any)["factions"].([]any)[0].(map[string]any)
	if f2["population"] != float64(102) || f2["food"] != float64(301) || f2["energy"] != float64(100) ||
		f2["materials"] != float64(120) || f2["stability"] != float64(510) {
		t.Fatalf("tick 2 mismatch: %v", f2)
	}
	// Deterministic replay from tick 0 must reproduce head hash exactly.
	s0 := c.must("GET", "/api/v1/timelines/"+tl+"/snapshots/0", nil, http.StatusOK)["snapshot"].(map[string]any)
	var initial sim.State
	b0, _ := json.Marshal(s0["state"])
	if err := json.Unmarshal(b0, &initial); err != nil {
		t.Fatal(err)
	}
	replayed, err := sim.Replay(initial, sim.Config{Seed: 42, Rules: sim.DefaultRules()}, 2)
	if err != nil {
		t.Fatal(err)
	}
	rh, _ := sim.Hash(replayed)
	if rh != s2["state_hash"].(string) {
		t.Fatalf("replay hash mismatch: %s vs %s", rh, s2["state_hash"])
	}
}

func TestEventsRulesAndIdempotency(t *testing.T) {
	h := setup(t)
	c := h.newClient()
	c.register("ev@example.com", "Events")
	pred := sim.Predicate{Comparator: sim.CmpGTE, Field: "stability", Value: 505}
	events := []sim.Event{
		{ID: "e-sched", Name: "Supply", Trigger: sim.EventTrigger{Type: sim.TriggerScheduled, Tick: 2},
			Effects: []sim.Effect{{TargetFactionID: "sol", Resource: "food", Delta: 100}}},
		{ID: "e-cond", Name: "Stabilize", Trigger: sim.EventTrigger{Type: sim.TriggerConditional, Predicate: &pred, Once: true},
			Effects: []sim.Effect{{TargetFactionID: "sol", Resource: "stability", Delta: 40}}},
	}
	rules := sim.DefaultRules()
	rules.ConditionalRules = []sim.ConditionalRule{{
		ID: "r-low", Name: "Low stability", Priority: 5, Once: true,
		Predicate: sim.Predicate{Comparator: sim.CmpLT, Field: "stability", Value: 100},
		Effects:   []sim.Effect{{TargetFactionID: "sol", Resource: "food", Delta: 999}},
	}}
	uid := createUniverse(c, "Events", map[string]any{"events": events, "rules": rules})
	tl := rootTimelineID(c, uid)
	job := c.must("POST", "/api/v1/timelines/"+tl+"/simulate", map[string]any{"target_tick": 3}, http.StatusAccepted)
	waitJob(c, job["job"].(map[string]any)["id"].(string))
	execs := c.must("GET", "/api/v1/timelines/"+tl+"/executions", nil, http.StatusOK)["executions"].([]any)
	if len(execs) != 2 {
		t.Fatalf("expected exactly 2 event executions (scheduled + once conditional), got %d: %v", len(execs), execs)
	}
	// Invalid rule rejection.
	badRules := sim.DefaultRules()
	badRules.PopulationGrowthBasisPoints = -10
	status, _ := c.do("PUT", "/api/v1/timelines/"+tl+"/rules", map[string]any{"rules": badRules}, true)
	if status != http.StatusBadRequest {
		t.Fatalf("invalid rules should be 400, got %d", status)
	}
	// Add an event that fires on tick 5 and verify it only fires once.
	added := c.must("POST", "/api/v1/timelines/"+tl+"/events", sim.Event{
		ID: "e-added", Name: "Boost", Trigger: sim.EventTrigger{Type: sim.TriggerScheduled, Tick: 5},
		Effects: []sim.Effect{{TargetFactionID: "sol", Resource: "materials", Delta: 50}},
	}, http.StatusCreated)
	if added["event"].(map[string]any)["id"] != "e-added" {
		t.Fatalf("event creation failed")
	}
	job2 := c.must("POST", "/api/v1/timelines/"+tl+"/simulate", map[string]any{"target_tick": 7}, http.StatusAccepted)
	waitJob(c, job2["job"].(map[string]any)["id"].(string))
	execs = c.must("GET", "/api/v1/timelines/"+tl+"/executions", nil, http.StatusOK)["executions"].([]any)
	if len(execs) != 3 {
		t.Fatalf("expected 3 total executions, got %d", len(execs))
	}
}

func TestBranchingIsolationAndComparison(t *testing.T) {
	h := setup(t)
	c := h.newClient()
	c.register("branch@example.com", "Branch")
	uid := createUniverse(c, "Branching")
	root := rootTimelineID(c, uid)
	job := c.must("POST", "/api/v1/timelines/"+root+"/simulate", map[string]any{"target_tick": 4}, http.StatusAccepted)
	waitJob(c, job["job"].(map[string]any)["id"].(string))
	snap2 := c.must("GET", "/api/v1/timelines/"+root+"/snapshots/2", nil, http.StatusOK)["snapshot"].(map[string]any)

	// Invalid fork tick rejected.
	status, _ := c.do("POST", "/api/v1/timelines/"+root+"/fork", map[string]any{"fork_tick": 99, "name": "Invalid"}, true)
	if status != http.StatusBadRequest {
		t.Fatalf("invalid fork tick should be 400, got %d", status)
	}
	child := c.must("POST", "/api/v1/timelines/"+root+"/fork", map[string]any{
		"fork_tick": 2, "name": "Cooperative Future",
	}, http.StatusCreated)["timeline"].(map[string]any)
	childID := child["id"].(string)
	if child["fork_tick"] != float64(2) || child["current_tick"] != float64(2) {
		t.Fatalf("child fork metadata wrong: %v", child)
	}
	childSnap2 := c.must("GET", "/api/v1/timelines/"+childID+"/snapshots/2", nil, http.StatusOK)["snapshot"].(map[string]any)
	if childSnap2["state_hash"] != snap2["state_hash"] {
		t.Fatalf("child did not inherit exact parent state")
	}
	// Divergent event on child only.
	c.must("POST", "/api/v1/timelines/"+childID+"/events", sim.Event{
		ID: "coop-aid", Name: "Mutual Aid", Trigger: sim.EventTrigger{Type: sim.TriggerScheduled, Tick: 3},
		Effects: []sim.Effect{{TargetFactionID: "sol", Resource: "food", Delta: 500}},
	}, http.StatusCreated)
	job2 := c.must("POST", "/api/v1/timelines/"+childID+"/simulate", map[string]any{"target_tick": 5}, http.StatusAccepted)
	waitJob(c, job2["job"].(map[string]any)["id"].(string))

	// Parent must be untouched.
	parentHead := c.must("GET", "/api/v1/timelines/"+root+"/snapshots/4", nil, http.StatusOK)["snapshot"].(map[string]any)
	rootInfo := c.must("GET", "/api/v1/timelines/"+root, nil, http.StatusOK)["timeline"].(map[string]any)
	if rootInfo["current_tick"] != float64(4) || parentHead["state_hash"] == "" {
		t.Fatalf("parent mutated")
	}
	// Nested branching from the child.
	grandchild := c.must("POST", "/api/v1/timelines/"+childID+"/fork", map[string]any{
		"fork_tick": 3, "name": "Nested",
	}, http.StatusCreated)["timeline"].(map[string]any)
	if grandchild["parent_timeline_id"] != childID {
		t.Fatalf("nested parent wrong")
	}
	// Comparison.
	cmp := c.must("POST", "/api/v1/compare", map[string]any{
		"timeline_ids": []string{root, childID},
	}, http.StatusOK)
	pairs := cmp["pairs"].([]any)
	if len(pairs) != 1 {
		t.Fatalf("expected one pair, got %d", len(pairs))
	}
	pair := pairs[0].(map[string]any)
	if pair["divergence_tick"] != float64(3) {
		t.Fatalf("expected divergence at tick 3, got %v", pair["divergence_tick"])
	}
	foundFood := false
	for _, m := range pair["metrics"].([]any) {
		md := m.(map[string]any)
		if md["faction_id"] == "sol" && md["metric"] == "food" {
			foundFood = true
			if md["absolute"] != float64(500) {
				t.Fatalf("expected food difference 500, got %v", md)
			}
		}
		if md["percent"] != nil {
			p := md["percent"].(float64)
			if p != p || p > 1e15 || p < -1e15 {
				t.Fatalf("invalid percent value: %v", p)
			}
		}
	}
	if !foundFood {
		t.Fatalf("missing food metric diff")
	}
	if len(cmp["series"].([]any)) == 0 {
		t.Fatalf("missing chart series")
	}
}

func TestConcurrentJobRejectionAndCancellation(t *testing.T) {
	h := setup(t)
	c := h.newClient()
	c.register("jobs@example.com", "Jobs")
	uid := createUniverse(c, "Jobs")
	tl := rootTimelineID(c, uid)
	first := c.must("POST", "/api/v1/timelines/"+tl+"/simulate", map[string]any{"target_tick": 200}, http.StatusAccepted)
	firstID := first["job"].(map[string]any)["id"].(string)
	status, body := c.do("POST", "/api/v1/timelines/"+tl+"/simulate", map[string]any{"target_tick": 201}, true)
	if status != http.StatusConflict {
		t.Fatalf("concurrent job should be 409, got %d: %s", status, body)
	}
	// Let a few ticks commit, then cancel.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		j := c.must("GET", "/api/v1/jobs/"+firstID, nil, http.StatusOK)["job"].(map[string]any)
		if j["progressed_ticks"].(float64) >= 3 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	c.must("POST", "/api/v1/jobs/"+firstID+"/cancel", nil, http.StatusOK)
	j := waitJob(c, firstID)
	if j["status"] != "cancelled" {
		t.Fatalf("expected cancelled, got %v", j)
	}
	progressed := int(j["progressed_ticks"].(float64))
	if progressed < 1 || progressed >= 200 {
		t.Fatalf("unexpected committed progress: %d", progressed)
	}
	tlInfo := c.must("GET", "/api/v1/timelines/"+tl, nil, http.StatusOK)["timeline"].(map[string]any)
	if tlInfo["current_tick"] != float64(progressed) {
		t.Fatalf("head tick does not match last committed tick: %v vs %d", tlInfo["current_tick"], progressed)
	}
	snaps := c.must("GET", "/api/v1/timelines/"+tl+"/snapshots?limit=1000", nil, http.StatusOK)["snapshots"].([]any)
	if len(snaps) != progressed+1 {
		t.Fatalf("snapshot count %d does not match tick %d", len(snaps), progressed)
	}
}

func TestSSEStreamAndJobLengthLimit(t *testing.T) {
	h := setup(t)
	c := h.newClient()
	c.register("sse@example.com", "SSE")
	uid := createUniverse(c, "SSE")
	tl := rootTimelineID(c, uid)
	status, _ := c.do("POST", "/api/v1/timelines/"+tl+"/simulate", map[string]any{"target_tick": 1001}, true)
	if status != http.StatusBadRequest {
		t.Fatalf("job exceeding 1000 ticks should be 400, got %d", status)
	}
	job := c.must("POST", "/api/v1/timelines/"+tl+"/simulate", map[string]any{"target_tick": 2}, http.StatusAccepted)
	jobID := job["job"].(map[string]any)["id"].(string)
	req, err := http.NewRequest("GET", h.baseURL+"/api/v1/jobs/"+jobID+"/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: api.SessionCookie, Value: c.cookie})
	resp, err := h.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("bad SSE response: %d %v", resp.StatusCode, resp.Header)
	}
	scanner := bufio.NewScanner(resp.Body)
	done := false
	for scanner.Scan() {
		if strings.HasPrefix(scanner.Text(), "event: done") {
			done = true
			break
		}
	}
	if !done {
		t.Fatalf("SSE stream did not emit done event")
	}
}

func TestImportExportValidation(t *testing.T) {
	h := setup(t)
	c := h.newClient()
	c.register("imp@example.com", "Import")
	uid := createUniverse(c, "Export Me")
	tl := rootTimelineID(c, uid)
	job := c.must("POST", "/api/v1/timelines/"+tl+"/simulate", map[string]any{"target_tick": 3}, http.StatusAccepted)
	waitJob(c, job["job"].(map[string]any)["id"].(string))
	doc := c.must("GET", "/api/v1/universes/"+uid+"/export", nil, http.StatusOK)
	// Modify name and re-import.
	doc["universe"].(map[string]any)["name"] = "Imported Universe"
	imported := c.must("POST", "/api/v1/universes/import", doc, http.StatusCreated)
	impUID := imported["universe"].(map[string]any)["id"].(string)
	if impUID == uid {
		t.Fatalf("import should create a new universe id")
	}
	impTL := rootTimelineID(c, impUID)
	head := c.must("GET", "/api/v1/timelines/"+impTL+"/snapshots/3", nil, http.StatusOK)["snapshot"].(map[string]any)
	if head["state_hash"] == "" {
		t.Fatalf("imported snapshots missing")
	}
	// Reject malformed/tampered documents.
	bad := map[string]any{"format": "chronos-universe", "version": 1, "universe": doc["universe"], "timelines": []any{}}
	status, _ := c.do("POST", "/api/v1/universes/import", bad, true)
	if status != http.StatusBadRequest {
		t.Fatalf("empty timelines import should be 400, got %d", status)
	}
	// Tamper with a snapshot hash.
	tampered, _ := json.Marshal(doc)
	var copyDoc map[string]any
	_ = json.Unmarshal(tampered, &copyDoc)
	tlDoc := copyDoc["timelines"].([]any)[0].(map[string]any)
	tlDoc["snapshots"].([]any)[1].(map[string]any)["state_hash"] = "deadbeef"
	status, _ = c.do("POST", "/api/v1/universes/import", copyDoc, true)
	if status != http.StatusBadRequest {
		t.Fatalf("tampered snapshot hash should be 400, got %d", status)
	}
}

func TestZeroBaseComparisonNoNaN(t *testing.T) {
	h := setup(t)
	c := h.newClient()
	c.register("zero@example.com", "Zero")
	uid := createUniverse(c, "ZeroBase", map[string]any{
		"factions": []sim.Faction{{
			ID: "sol", Name: "Sol", Population: 0, Food: 0, Energy: 0, Materials: 0,
			Technology: 0, Stability: 0,
		}},
		"relationships": []sim.Relationship{},
	})
	root := rootTimelineID(c, uid)
	child := c.must("POST", "/api/v1/timelines/"+root+"/fork", map[string]any{
		"fork_tick": 0, "name": "Branch",
	}, http.StatusCreated)["timeline"].(map[string]any)["id"].(string)
	cmpBytes, _ := json.Marshal(map[string]any{"timeline_ids": []string{root, child}})
	req, _ := http.NewRequest("POST", h.baseURL+"/api/v1/compare", bytes.NewReader(cmpBytes))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(csrfHeader, csrfValue)
	req.AddCookie(&http.Cookie{Name: api.SessionCookie, Value: c.cookie})
	resp, err := h.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if strings.Contains(string(body), "NaN") || strings.Contains(string(body), "Infinity") || resp.StatusCode != 200 {
		t.Fatalf("comparison produced invalid JSON: %d %s", resp.StatusCode, body)
	}
	var out map[string]any
	_ = json.Unmarshal(body, &out)
	for _, m := range out["pairs"].([]any)[0].(map[string]any)["metrics"].([]any) {
		if m.(map[string]any)["percent"] != nil {
			t.Fatalf("percent should be null for zero base: %v", m)
		}
	}
}
