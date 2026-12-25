package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/chronos/backend/internal/api"
	"github.com/chronos/backend/internal/config"
	"github.com/chronos/backend/internal/db"
	"github.com/chronos/backend/internal/domain"
	"github.com/chronos/backend/internal/jobs"
	"github.com/chronos/backend/internal/repository"
	"github.com/chronos/backend/internal/service"
)

type testEnv struct {
	router http.Handler
	svc    *service.ChronosService
	runner *jobs.Runner
	close  func()
}

func setupTestEnv(t *testing.T) *testEnv {
	t.Helper()
	dbURL := os.Getenv("CHRONOS_TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("CHRONOS_TEST_DATABASE_URL not set; skipping PostgreSQL integration tests")
	}

	ctx := context.Background()
	pool, err := db.NewPool(ctx, dbURL)
	if err != nil {
		t.Fatalf("db.NewPool: %v", err)
	}
	if err := db.RunMigrations(ctx, pool); err != nil {
		pool.Close()
		t.Fatalf("db.RunMigrations: %v", err)
	}

	// Clean tables for test isolation.
	_, err = pool.Exec(ctx, `TRUNCATE users, sessions, universes, universe_shares, factions, relationships, timelines, simulation_rules, timeline_events, event_executions, snapshots, simulation_jobs CASCADE`)
	if err != nil {
		pool.Close()
		t.Fatalf("truncate tables: %v", err)
	}

	cfg := &config.Config{
		Port:               "8080",
		DatabaseURL:        dbURL,
		AllowedOrigins:     []string{"http://localhost:8080"},
		SessionTTL:         24 * time.Hour,
		CookieSecure:       false,
		MaxJobTicks:        1000,
		WorkerCount:        2,
		MaxRequestBodySize: 5 * 1024 * 1024,
		Environment:        "test",
	}

	authRepo := repository.NewAuthRepository(pool)
	universeRepo := repository.NewUniverseRepository(pool)
	timelineRepo := repository.NewTimelineRepository(pool)
	jobRepo := repository.NewJobRepository(pool)

	runner := jobs.NewRunner(timelineRepo, jobRepo, 2)
	runCtx, cancel := context.WithCancel(context.Background())
	if err := runner.Start(runCtx); err != nil {
		cancel()
		pool.Close()
		t.Fatalf("runner.Start: %v", err)
	}

	svc := service.NewChronosService(authRepo, universeRepo, timelineRepo, jobRepo, runner, cfg.SessionTTL, cfg.MaxJobTicks)
	router := api.NewRouter(cfg, svc, pool)

	return &testEnv{
		router: router,
		svc:    svc,
		runner: runner,
		close: func() {
			cancel()
			runner.Shutdown()
			pool.Close()
		},
	}
}

type authedClient struct {
	router  http.Handler
	cookies []*http.Cookie
	csrf    string
}

func (c *authedClient) do(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	for _, ck := range c.cookies {
		req.AddCookie(ck)
	}
	if c.csrf != "" {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	rec := httptest.NewRecorder()
	c.router.ServeHTTP(rec, req)
	return rec
}

func registerUser(t *testing.T, router http.Handler, email, username, password string) *authedClient {
	t.Helper()
	c := &authedClient{router: router}
	rec := c.do(t, http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":        email,
		"username":     username,
		"display_name": username,
		"password":     password,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("register %s failed (%d): %s", email, rec.Code, rec.Body.String())
	}
	c.cookies = rec.Result().Cookies()
	var resp struct {
		CSRFToken string `json:"csrf_token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	c.csrf = resp.CSRFToken
	return c
}

func TestIntegrationEndToEndLifecycle(t *testing.T) {
	env := setupTestEnv(t)
	defer env.close()

	// 1. Health & Readiness
	for _, path := range []string{"/healthz", "/readyz", "/api/v1/openapi.yaml"} {
		rec := httptest.NewRecorder()
		env.router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", path, rec.Code)
		}
	}

	// 2. Auth, CSRF enforcement, and Account Isolation
	alice := registerUser(t, env.router, "alice@chronos.test", "alice", "StrongPass#123")
	bob := registerUser(t, env.router, "bob@chronos.test", "bob", "StrongPass#456")

	// Missing CSRF token on cookie-authenticated POST must be rejected with 403.
	noCsrf := &authedClient{router: env.router, cookies: alice.cookies, csrf: ""}
	recCSRF := noCsrf.do(t, http.MethodPost, "/api/v1/universes", map[string]any{"name": "Blocked"})
	if recCSRF.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for missing CSRF token, got %d", recCSRF.Code)
	}

	// 3. Create Universe matching Section 8.3 reference scenario
	recCreate := alice.do(t, http.MethodPost, "/api/v1/universes", map[string]any{
		"name":        "Reference Cosmos",
		"description": "Verification universe",
		"seed":        42,
		"factions": []map[string]any{
			{
				"key": "alpha", "name": "Alpha Civilization",
				"population": 100, "food": 100, "energy": 100, "materials": 100,
				"technology": 10, "stability": 500,
			},
		},
	})
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("create universe failed (%d): %s", recCreate.Code, recCreate.Body.String())
	}
	var createResp struct {
		Universe     domain.Universe `json:"universe"`
		RootTimeline domain.Timeline `json:"root_timeline"`
	}
	_ = json.Unmarshal(recCreate.Body.Bytes(), &createResp)
	universeID := createResp.Universe.ID.String()
	rootID := createResp.RootTimeline.ID.String()

	// Bob must NOT be able to access Alice's private universe.
	if recBob := bob.do(t, http.MethodGet, "/api/v1/universes/"+universeID, nil); recBob.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for Bob accessing Alice's private universe, got %d", recBob.Code)
	}

	// Share read-only with Bob: Bob CAN read, CANNOT mutate.
	recShare := alice.do(t, http.MethodPost, "/api/v1/universes/"+universeID+"/shares", map[string]any{
		"target_identifier": "bob",
		"label":             "Peer review",
	})
	if recShare.Code != http.StatusCreated {
		t.Fatalf("share failed (%d): %s", recShare.Code, recShare.Body.String())
	}
	if recBobGet := bob.do(t, http.MethodGet, "/api/v1/universes/"+universeID, nil); recBobGet.Code != http.StatusOK {
		t.Fatalf("expected 200 for Bob read-only share, got %d", recBobGet.Code)
	}
	if recBobPatch := bob.do(t, http.MethodPatch, "/api/v1/universes/"+universeID, map[string]any{"name": "Hijacked"}); recBobPatch.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for Bob mutating read-only universe, got %d", recBobPatch.Code)
	}

	// 4. Advance 2 ticks synchronously and verify Section 8.3 exact values!
	for expectedTick := int64(1); expectedTick <= 2; expectedTick++ {
		recSim := alice.do(t, http.MethodPost, "/api/v1/timelines/"+rootID+"/simulate", map[string]any{
			"ticks": 1,
			"async": false,
		})
		if recSim.Code != http.StatusOK {
			t.Fatalf("sync simulate tick %d failed (%d): %s", expectedTick, recSim.Code, recSim.Body.String())
		}
	}

	recSnap2 := alice.do(t, http.MethodGet, "/api/v1/timelines/"+rootID+"/snapshots/2", nil)
	if recSnap2.Code != http.StatusOK {
		t.Fatalf("get snapshot 2 failed: %d", recSnap2.Code)
	}
	var snap2Resp struct {
		Snapshot domain.Snapshot `json:"snapshot"`
	}
	_ = json.Unmarshal(recSnap2.Body.Bytes(), &snap2Resp)
	f2 := snap2Resp.Snapshot.State.Factions[0]
	if f2.Population != 102 || f2.Food != 301 || f2.Energy != 100 || f2.Materials != 120 || f2.Technology != 10 || f2.Stability != 510 {
		t.Fatalf("persisted tick 2 reference scenario mismatch: %+v", f2)
	}

	// 5. Branching from historical tick 1 + Parent/Child isolation
	recForkBad := alice.do(t, http.MethodPost, "/api/v1/timelines/"+rootID+"/fork", map[string]any{
		"fork_tick": 99,
		"name":      "Invalid Fork",
	})
	if recForkBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid fork_tick 99, got %d", recForkBad.Code)
	}

	recFork := alice.do(t, http.MethodPost, "/api/v1/timelines/"+rootID+"/fork", map[string]any{
		"fork_tick":   1,
		"name":        "Scarcity Branch",
		"description": "Diverges at tick 1 with famine",
	})
	if recFork.Code != http.StatusCreated {
		t.Fatalf("fork failed (%d): %s", recFork.Code, recFork.Body.String())
	}
	var forkResp struct {
		Timeline domain.Timeline `json:"timeline"`
	}
	_ = json.Unmarshal(recFork.Body.Bytes(), &forkResp)
	childID := forkResp.Timeline.ID.String()

	// Verify child inherited exact tick-1 snapshot hash from parent.
	recParentS1 := alice.do(t, http.MethodGet, "/api/v1/timelines/"+rootID+"/snapshots/1", nil)
	recChildS1 := alice.do(t, http.MethodGet, "/api/v1/timelines/"+childID+"/snapshots/1", nil)
	var ps1, cs1 struct {
		Snapshot domain.Snapshot `json:"snapshot"`
	}
	_ = json.Unmarshal(recParentS1.Body.Bytes(), &ps1)
	_ = json.Unmarshal(recChildS1.Body.Bytes(), &cs1)
	if ps1.Snapshot.StateHash != cs1.Snapshot.StateHash {
		t.Fatalf("child tick-1 hash %s != parent tick-1 hash %s", cs1.Snapshot.StateHash, ps1.Snapshot.StateHash)
	}

	// Add a scheduled event on child timeline at tick 2 (reducing food by 200) and simulate child!
	recEv := alice.do(t, http.MethodPost, "/api/v1/timelines/"+childID+"/events", map[string]any{
		"key":            "famine-2",
		"name":           "Blight",
		"event_type":     "scheduled",
		"scheduled_tick": 2,
		"one_time":       true,
		"effects":        []map[string]any{{"type": "food_delta", "target_faction_key": "alpha", "value": -200}},
	})
	if recEv.Code != http.StatusCreated {
		t.Fatalf("create event failed (%d): %s", recEv.Code, recEv.Body.String())
	}

	// Async multi-tick simulation on child (10 ticks) + concurrent job rejection check
	recAsync := alice.do(t, http.MethodPost, "/api/v1/timelines/"+childID+"/simulate", map[string]any{
		"ticks": 10,
		"async": true,
	})
	if recAsync.Code != http.StatusAccepted {
		t.Fatalf("async simulate failed (%d): %s", recAsync.Code, recAsync.Body.String())
	}
	var jobResp struct {
		Job domain.SimulationJob `json:"job"`
	}
	_ = json.Unmarshal(recAsync.Body.Bytes(), &jobResp)

	// Wait for child job to finish.
	waitJobTerminal(t, alice, jobResp.Job.ID.String())

	// Verify parent tick-2 snapshot was completely untouched by child mutation!
	recParentS2After := alice.do(t, http.MethodGet, "/api/v1/timelines/"+rootID+"/snapshots/2", nil)
	var ps2After struct {
		Snapshot domain.Snapshot `json:"snapshot"`
	}
	_ = json.Unmarshal(recParentS2After.Body.Bytes(), &ps2After)
	if ps2After.Snapshot.StateHash != snap2Resp.Snapshot.StateHash {
		t.Fatalf("parent snapshot mutated after child evolution!")
	}

	// 6. Replay Consistency on child timeline
	recReplay := alice.do(t, http.MethodPost, "/api/v1/timelines/"+childID+"/replay", map[string]any{})
	if recReplay.Code != http.StatusOK {
		t.Fatalf("replay failed (%d): %s", recReplay.Code, recReplay.Body.String())
	}
	var replayResp service.ReplayResult
	_ = json.Unmarshal(recReplay.Body.Bytes(), &replayResp)
	if !replayResp.Consistent || replayResp.TicksVerified != 10 {
		t.Fatalf("expected consistent replay of 10 ticks, got %+v", replayResp)
	}

	// 7. Compare Parent and Child Timelines
	recCompare := alice.do(t, http.MethodPost, "/api/v1/compare", map[string]any{
		"timeline_ids": []string{rootID, childID},
		"tick":         2,
	})
	if recCompare.Code != http.StatusOK {
		t.Fatalf("compare failed (%d): %s", recCompare.Code, recCompare.Body.String())
	}
	if !strings.Contains(recCompare.Body.String(), `"divergence_tick":2`) {
		t.Fatalf("expected divergence_tick 2 in comparison output, got: %s", recCompare.Body.String())
	}

	// 8. Concurrent job rejection & Job cancellation
	recLong := alice.do(t, http.MethodPost, "/api/v1/timelines/"+rootID+"/simulate", map[string]any{
		"ticks": 500,
		"async": true,
	})
	if recLong.Code != http.StatusAccepted {
		t.Fatalf("expected 202 for long job, got %d: %s", recLong.Code, recLong.Body.String())
	}
	var longJob struct {
		Job domain.SimulationJob `json:"job"`
	}
	_ = json.Unmarshal(recLong.Body.Bytes(), &longJob)

	// Immediately try to launch a second conflicting job on the same timeline -> must return 409 Conflict!
	recConflict := alice.do(t, http.MethodPost, "/api/v1/timelines/"+rootID+"/simulate", map[string]any{
		"ticks": 10,
		"async": true,
	})
	if recConflict.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict for concurrent simulation job on same timeline, got %d", recConflict.Code)
	}

	// Cancel the long job and verify terminal status is cancelled (or completed if super fast) and snapshot integrity holds!
	recCancel := alice.do(t, http.MethodPost, "/api/v1/jobs/"+longJob.Job.ID.String()+"/cancel", nil)
	if recCancel.Code != http.StatusOK {
		t.Fatalf("cancel job failed (%d): %s", recCancel.Code, recCancel.Body.String())
	}
	finalLong := waitJobTerminal(t, alice, longJob.Job.ID.String())
	if finalLong.Status != "cancelled" && finalLong.Status != "completed" {
		t.Fatalf("unexpected job status after cancel: %s", finalLong.Status)
	}
	// Verify snapshot at last committed tick exists!
	recLastSnap := alice.do(t, http.MethodGet, fmt.Sprintf("/api/v1/timelines/%s/snapshots/%d", rootID, finalLong.CurrentTick), nil)
	if recLastSnap.Code != http.StatusOK {
		t.Fatalf("expected committed snapshot at tick %d after cancellation, got %d", finalLong.CurrentTick, recLastSnap.Code)
	}

	// 9. Export & Transactional Import Roundtrip
	recExport := alice.do(t, http.MethodGet, "/api/v1/universes/"+universeID+"/export", nil)
	if recExport.Code != http.StatusOK {
		t.Fatalf("export failed (%d): %s", recExport.Code, recExport.Body.String())
	}
	if strings.Contains(recExport.Body.String(), "password_hash") || strings.Contains(recExport.Body.String(), "token_hash") {
		t.Fatalf("export leaked sensitive auth fields!")
	}
	var exportDoc repository.ExportDocument
	if err := json.Unmarshal(recExport.Body.Bytes(), &exportDoc); err != nil {
		t.Fatalf("unmarshal export: %v", err)
	}
	exportDoc.Universe.Name = "Imported Reference Cosmos"
	recImport := bob.do(t, http.MethodPost, "/api/v1/universes/import", exportDoc)
	if recImport.Code != http.StatusCreated {
		t.Fatalf("import failed (%d): %s", recImport.Code, recImport.Body.String())
	}
}

func waitJobTerminal(t *testing.T, client *authedClient, jobID string) domain.SimulationJob {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		rec := client.do(t, http.MethodGet, "/api/v1/jobs/"+jobID, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("poll job %s failed (%d)", jobID, rec.Code)
		}
		var resp struct {
			Job domain.SimulationJob `json:"job"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp.Job.Status == "completed" || resp.Job.Status == "cancelled" || resp.Job.Status == "failed" {
			return resp.Job
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for job %s to finish", jobID)
	return domain.SimulationJob{}
}
