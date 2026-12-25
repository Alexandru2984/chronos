package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"chronos/backend/internal/auth"
	"chronos/backend/internal/config"
	"chronos/backend/internal/domain"
	"chronos/backend/internal/engine"
	"chronos/backend/internal/jobs"
	"chronos/backend/internal/store"
	"chronos/backend/internal/store/teststore"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testEnv struct {
	t      *testing.T
	store  *teststore.Store
	runner *jobs.Runner
	server *httptest.Server
	cfg    config.Config
}

func newTestEnv(t *testing.T, tickDelay time.Duration) *testEnv {
	t.Helper()
	st := teststore.New()
	cfg := config.Config{
		HTTPAddr:           ":0",
		CSRFSecret:         []byte("test-csrf-secret-32-bytes-chronos"),
		CookieSecure:       false,
		SessionTTL:         24 * time.Hour,
		SimulationWorkers:  4,
		MaxJobTicks:        1000,
		TickDelay:          tickDelay,
		CORSAllowedOrigins: []string{"http://127.0.0.1:8080"},
	}
	runner := jobs.NewRunner(st, cfg.SimulationWorkers, cfg.MaxJobTicks, cfg.TickDelay)
	require.NoError(t, runner.Start(context.Background()))

	apiSrv := NewServer(cfg, st, runner)
	ts := httptest.NewServer(apiSrv.Router())

	t.Cleanup(func() {
		ts.Close()
		runner.Stop()
		st.Close()
	})

	return &testEnv{
		t:      t,
		store:  st,
		runner: runner,
		server: ts,
		cfg:    cfg,
	}
}

type apiClient struct {
	t         *testing.T
	baseURL   string
	http      *http.Client
	csrfToken string
}

func (e *testEnv) newClient() *apiClient {
	jar, err := cookiejar.New(nil)
	require.NoError(e.t, err)
	return &apiClient{
		t:       e.t,
		baseURL: e.server.URL,
		http:    &http.Client{Jar: jar, Timeout: 15 * time.Second},
	}
}

func (c *apiClient) doJSON(method, path string, body any, includeCSRF bool) (*http.Response, []byte) {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(c.t, err)
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.baseURL+path, reader)
	require.NoError(c.t, err)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if includeCSRF && c.csrfToken != "" {
		req.Header.Set(auth.CSRFHeaderName, c.csrfToken)
	}
	resp, err := c.http.Do(req)
	require.NoError(c.t, err)
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(resp.Body)
	require.NoError(c.t, err)
	return resp, respBytes
}

func (c *apiClient) registerAndLogin(email, username, password string) domain.User {
	c.t.Helper()
	resp, raw := c.doJSON(http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":        email,
		"username":     username,
		"display_name": username,
		"password":     password,
	}, false)
	require.Equal(c.t, http.StatusCreated, resp.StatusCode, string(raw))
	var parsed authResponse
	require.NoError(c.t, json.Unmarshal(raw, &parsed))
	require.NotEmpty(c.t, parsed.CSRFToken)
	c.csrfToken = parsed.CSRFToken
	return parsed.User
}

func TestHealthReadinessOpenAPIAndSecurityHeaders(t *testing.T) {
	env := newTestEnv(t, 0)
	client := env.newClient()

	resp, raw := client.doJSON(http.MethodGet, "/healthz", nil, false)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, string(raw), `"ok"`)
	assert.Equal(t, "nosniff", resp.Header.Get("X-Content-Type-Options"))
	assert.Equal(t, "DENY", resp.Header.Get("X-Frame-Options"))

	resp, raw = client.doJSON(http.MethodGet, "/readyz", nil, false)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, string(raw), `"ready"`)

	resp, raw = client.doJSON(http.MethodGet, "/api/v1/openapi.yaml", nil, false)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, string(raw), "openapi: 3.1.0")
}

func TestAuthenticationCSRFAndAuthorizationIsolation(t *testing.T) {
	env := newTestEnv(t, 0)
	alice := env.newClient()
	bob := env.newClient()
	anon := env.newClient()

	// Unauthenticated access rejected
	resp, _ := anon.doJSON(http.MethodGet, "/api/v1/universes", nil, false)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	aliceUser := alice.registerAndLogin("alice@chronos.test", "alice", "StrongPass!123")
	bobUser := bob.registerAndLogin("bob@chronos.test", "bob", "StrongPass!456")
	assert.NotEqual(t, aliceUser.ID, bobUser.ID)

	// Duplicate registration rejected
	dupResp, _ := anon.doJSON(http.MethodPost, "/api/v1/auth/register", map[string]any{
		"email":    "alice@chronos.test",
		"username": "alice2",
		"password": "StrongPass!123",
	}, false)
	assert.Equal(t, http.StatusConflict, dupResp.StatusCode)

	// Missing CSRF token on cookie-authenticated mutation MUST fail with 403 Forbidden
	noCSRFResp, _ := alice.doJSON(http.MethodPost, "/api/v1/universes", map[string]any{
		"name": "Blocked Without CSRF",
	}, false)
	assert.Equal(t, http.StatusForbidden, noCSRFResp.StatusCode)

	// Create private universe as Alice with valid CSRF token
	createResp, createRaw := alice.doJSON(http.MethodPost, "/api/v1/universes", map[string]any{
		"name":        "Alice Private Cosmos",
		"description": "Strictly private",
		"seed":        77,
	}, true)
	require.Equal(t, http.StatusCreated, createResp.StatusCode, string(createRaw))

	var created struct {
		Universe     domain.Universe `json:"universe"`
		RootTimeline domain.Timeline `json:"root_timeline"`
	}
	require.NoError(t, json.Unmarshal(createRaw, &created))

	// Bob cannot view, edit, delete, fork, or simulate Alice's private universe
	resp, _ = bob.doJSON(http.MethodGet, "/api/v1/universes/"+created.Universe.ID, nil, false)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	resp, _ = bob.doJSON(http.MethodPatch, "/api/v1/universes/"+created.Universe.ID, map[string]any{"name": "Hacked"}, true)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	resp, _ = bob.doJSON(http.MethodDelete, "/api/v1/universes/"+created.Universe.ID, nil, true)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	resp, _ = bob.doJSON(http.MethodPost, "/api/v1/timelines/"+created.RootTimeline.ID+"/simulate", map[string]any{"ticks": 1, "sync": true}, true)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	// Alice grants read-only share to Bob
	shareResp, _ := alice.doJSON(http.MethodPost, "/api/v1/universes/"+created.Universe.ID+"/shares", map[string]any{
		"identifier": "bob",
	}, true)
	require.Equal(t, http.StatusCreated, shareResp.StatusCode)

	// Bob CAN now read universe, timelines, snapshots, and export
	resp, _ = bob.doJSON(http.MethodGet, "/api/v1/universes/"+created.Universe.ID, nil, false)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	resp, _ = bob.doJSON(http.MethodGet, "/api/v1/timelines/"+created.RootTimeline.ID+"/snapshots/0", nil, false)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	resp, _ = bob.doJSON(http.MethodGet, "/api/v1/universes/"+created.Universe.ID+"/export", nil, false)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	// Bob STILL CANNOT mutate, fork, or simulate (read-only!)
	resp, _ = bob.doJSON(http.MethodPost, "/api/v1/timelines/"+created.RootTimeline.ID+"/fork", map[string]any{"name": "Bob Fork", "fork_tick": 0}, true)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	resp, _ = bob.doJSON(http.MethodPost, "/api/v1/timelines/"+created.RootTimeline.ID+"/simulate", map[string]any{"ticks": 1, "sync": true}, true)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	// Logout invalidates Alice's session
	logoutResp, _ := alice.doJSON(http.MethodPost, "/api/v1/auth/logout", nil, true)
	assert.Equal(t, http.StatusOK, logoutResp.StatusCode)
	meAfterLogout, _ := alice.doJSON(http.MethodGet, "/api/v1/auth/me", nil, false)
	assert.Equal(t, http.StatusUnauthorized, meAfterLogout.StatusCode)
}

func TestEndToEndBranchingIsolationEventsReplayComparisonAndExportImport(t *testing.T) {
	env := newTestEnv(t, 0)
	client := env.newClient()
	client.registerAndLogin("architect@chronos.test", "architect", "ChronosPass!2026")

	// 1. Create universe matching Section 8.3 initial faction
	createResp, createRaw := client.doJSON(http.MethodPost, "/api/v1/universes", map[string]any{
		"name": "Triad Prime",
		"seed": 101,
		"initial_config": domain.InitialUniverseConfig{
			Factions: []domain.FactionState{
				{
					ID:         "solaris",
					Name:       "Solaris Union",
					Population: 100,
					Food:       100,
					Energy:     100,
					Materials:  100,
					Technology: 10,
					Stability:  500,
				},
			},
			Relationships: []domain.RelationshipState{},
			Rules:         engine.DefaultRuleSet(),
		},
	}, true)
	require.Equal(t, http.StatusCreated, createResp.StatusCode, string(createRaw))
	var created struct {
		Universe     domain.Universe `json:"universe"`
		RootTimeline domain.Timeline `json:"root_timeline"`
	}
	require.NoError(t, json.Unmarshal(createRaw, &created))
	rootID := created.RootTimeline.ID

	// 2. Advance root timeline 2 ticks synchronously and verify exact Section 8.3 snapshot values
	simResp, simRaw := client.doJSON(http.MethodPost, "/api/v1/timelines/"+rootID+"/simulate", map[string]any{
		"ticks": 2,
		"sync":  true,
	}, true)
	require.Equal(t, http.StatusOK, simResp.StatusCode, string(simRaw))

	snap2Resp, snap2Raw := client.doJSON(http.MethodGet, "/api/v1/timelines/"+rootID+"/snapshots/2", nil, false)
	require.Equal(t, http.StatusOK, snap2Resp.StatusCode)
	var snap2Wrap struct {
		Snapshot domain.Snapshot `json:"snapshot"`
	}
	require.NoError(t, json.Unmarshal(snap2Raw, &snap2Wrap))
	f2 := snap2Wrap.Snapshot.State.Factions[0]
	assert.Equal(t, int64(102), f2.Population)
	assert.Equal(t, int64(301), f2.Food)
	assert.Equal(t, int64(100), f2.Energy)
	assert.Equal(t, int64(120), f2.Materials)
	assert.Equal(t, int64(510), f2.Stability)

	// 3. Reject invalid fork tick (> current_tick)
	badForkResp, _ := client.doJSON(http.MethodPost, "/api/v1/timelines/"+rootID+"/fork", map[string]any{
		"name":      "Future Invalid Fork",
		"fork_tick": 99,
	}, true)
	assert.Equal(t, http.StatusBadRequest, badForkResp.StatusCode)

	// 4. Advance root timeline to tick 5 so we can test branching from historical tick 2!
	sim5Resp, _ := client.doJSON(http.MethodPost, "/api/v1/timelines/"+rootID+"/simulate", map[string]any{
		"ticks": 3,
		"sync":  true,
	}, true)
	require.Equal(t, http.StatusOK, sim5Resp.StatusCode)

	snap5BeforeForkResp, snap5BeforeForkRaw := client.doJSON(http.MethodGet, "/api/v1/timelines/"+rootID+"/snapshots/5", nil, false)
	require.Equal(t, http.StatusOK, snap5BeforeForkResp.StatusCode)
	var snap5Before struct {
		Snapshot domain.Snapshot `json:"snapshot"`
	}
	require.NoError(t, json.Unmarshal(snap5BeforeForkRaw, &snap5Before))

	// 5. Branch child timeline from historical tick 2 with a scheduled scarcity event at tick 3
	scarcityRules := engine.DefaultRuleSet()
	scarcityRules.BaseRules.FoodProductionBps = 5000 // Reduced food production
	forkResp, forkRaw := client.doJSON(http.MethodPost, "/api/v1/timelines/"+rootID+"/fork", map[string]any{
		"name":           "Scarcity Branch",
		"description":    "Resource collapse scenario",
		"fork_tick":      2,
		"rules_override": scarcityRules,
		"initial_events": []domain.TimelineEvent{
			{
				ID:        "evt-blight-3",
				Name:      "Crop Blight",
				EventType: "scheduled",
				Trigger:   domain.EventTrigger{TargetTick: 3},
				Effects:   []domain.EventEffect{{Type: "food_delta", TargetFactionID: "solaris", Delta: -300}},
			},
		},
	}, true)
	require.Equal(t, http.StatusCreated, forkResp.StatusCode, string(forkRaw))
	var forked struct {
		Timeline domain.Timeline `json:"timeline"`
	}
	require.NoError(t, json.Unmarshal(forkRaw, &forked))
	childID := forked.Timeline.ID
	assert.Equal(t, int64(2), forked.Timeline.CurrentTick)
	assert.Equal(t, snap2Wrap.Snapshot.StateHash, forked.Timeline.LatestStateHash, "child must inherit exact state hash at fork tick 2")

	// Nested branch from child at tick 2 to verify nested branching & deletion guard
	nestedResp, nestedRaw := client.doJSON(http.MethodPost, "/api/v1/timelines/"+childID+"/fork", map[string]any{
		"name":      "Nested Recovery Branch",
		"fork_tick": 2,
	}, true)
	require.Equal(t, http.StatusCreated, nestedResp.StatusCode, string(nestedRaw))
	var nested struct {
		Timeline domain.Timeline `json:"timeline"`
	}
	require.NoError(t, json.Unmarshal(nestedRaw, &nested))

	// Deleting childID while nested branch depends on it must return 409 Conflict
	delChildBlocked, _ := client.doJSON(http.MethodDelete, "/api/v1/timelines/"+childID, nil, true)
	assert.Equal(t, http.StatusConflict, delChildBlocked.StatusCode)
	// Delete nested leaf branch succeeds
	delNestedOK, _ := client.doJSON(http.MethodDelete, "/api/v1/timelines/"+nested.Timeline.ID, nil, true)
	assert.Equal(t, http.StatusOK, delNestedOK.StatusCode)

	// 6. Advance child timeline 3 ticks (to tick 5) and verify parent timeline was NEVER mutated
	simChildResp, _ := client.doJSON(http.MethodPost, "/api/v1/timelines/"+childID+"/simulate", map[string]any{
		"ticks": 3,
		"sync":  true,
	}, true)
	require.Equal(t, http.StatusOK, simChildResp.StatusCode)

	_, snap5AfterForkRaw := client.doJSON(http.MethodGet, "/api/v1/timelines/"+rootID+"/snapshots/5", nil, false)
	var snap5After struct {
		Snapshot domain.Snapshot `json:"snapshot"`
	}
	require.NoError(t, json.Unmarshal(snap5AfterForkRaw, &snap5After))
	assert.Equal(t, snap5Before.Snapshot.StateHash, snap5After.Snapshot.StateHash, "parent timeline must remain 100% immutable")

	// 7. Verify deterministic replay on both parent (0->5: 5 ticks) and branched child (2->5: 3 ticks)
	expectedVerified := map[string]int64{rootID: 5, childID: 3}
	for _, tid := range []string{rootID, childID} {
		repResp, repRaw := client.doJSON(http.MethodPost, "/api/v1/timelines/"+tid+"/replay", nil, true)
		require.Equal(t, http.StatusOK, repResp.StatusCode, string(repRaw))
		var rep struct {
			Verification domain.ReplayVerification `json:"verification"`
		}
		require.NoError(t, json.Unmarshal(repRaw, &rep))
		assert.True(t, rep.Verification.Deterministic)
		assert.Equal(t, expectedVerified[tid], rep.Verification.VerifiedTicks)
	}

	// 8. Compare root timeline and child timeline via POST /api/v1/compare
	cmpResp, cmpRaw := client.doJSON(http.MethodPost, "/api/v1/compare", map[string]any{
		"timeline_ids": []string{rootID, childID},
	}, true)
	require.Equal(t, http.StatusOK, cmpResp.StatusCode, string(cmpRaw))
	var cmpResult domain.ComparisonResult
	require.NoError(t, json.Unmarshal(cmpRaw, &cmpResult))
	require.Len(t, cmpResult.Timelines, 2)
	require.NotNil(t, cmpResult.Timelines[1].DivergenceTick)
	assert.Equal(t, int64(2), *cmpResult.Timelines[1].DivergenceTick, "must pinpoint exact divergence at tick 2")
	assert.Less(t, cmpResult.Timelines[1].Food.Value, cmpResult.Timelines[0].Food.Value)
	assert.Equal(t, int64(1), cmpResult.Timelines[1].ExecutedEvents.Value)

	// 9. Export universe, verify zero credentials leaked, and re-import transactionally
	expResp, expRaw := client.doJSON(http.MethodGet, "/api/v1/universes/"+created.Universe.ID+"/export", nil, false)
	require.Equal(t, http.StatusOK, expResp.StatusCode)
	assert.NotContains(t, strings.ToLower(string(expRaw)), "password")
	assert.NotContains(t, strings.ToLower(string(expRaw)), "token")
	assert.NotContains(t, strings.ToLower(string(expRaw)), "architect@chronos.test")

	var exportDoc domain.UniverseExportDocument
	require.NoError(t, json.Unmarshal(expRaw, &exportDoc))
	assert.Len(t, exportDoc.Timelines, 2)

	impResp, impRaw := client.doJSON(http.MethodPost, "/api/v1/universes/import", exportDoc, true)
	require.Equal(t, http.StatusCreated, impResp.StatusCode, string(impRaw))
}

func TestConcurrentJobRejectionJobCancellationSSEAndRestartRecovery(t *testing.T) {
	// Use 15ms tick delay so multi-tick async jobs stay in-flight long enough to test concurrency, SSE, and cancellation deterministically.
	env := newTestEnv(t, 15*time.Millisecond)
	client := env.newClient()
	user := client.registerAndLogin("operator@chronos.test", "operator", "ChronosJob!999")

	_, createRaw := client.doJSON(http.MethodPost, "/api/v1/universes", map[string]any{
		"name": "Async Job Lab",
		"seed": 55,
	}, true)
	var created struct {
		Universe     domain.Universe `json:"universe"`
		RootTimeline domain.Timeline `json:"root_timeline"`
	}
	require.NoError(t, json.Unmarshal(createRaw, &created))
	tlID := created.RootTimeline.ID

	// 1. Start a 40-tick async simulation job
	sim1Resp, sim1Raw := client.doJSON(http.MethodPost, "/api/v1/timelines/"+tlID+"/simulate", map[string]any{
		"ticks": 40,
	}, true)
	require.Equal(t, http.StatusAccepted, sim1Resp.StatusCode, string(sim1Raw))
	var job1Wrap struct {
		Job domain.SimulationJob `json:"job"`
	}
	require.NoError(t, json.Unmarshal(sim1Raw, &job1Wrap))
	job1ID := job1Wrap.Job.ID

	// 2. Concurrent simulation job on the SAME timeline MUST be rejected with 409 Conflict!
	sim2Resp, _ := client.doJSON(http.MethodPost, "/api/v1/timelines/"+tlID+"/simulate", map[string]any{
		"ticks": 10,
	}, true)
	assert.Equal(t, http.StatusConflict, sim2Resp.StatusCode)

	// 3. Connect to SSE stream (/api/v1/jobs/:id/stream) and observe live progress frames
	sseReq, err := http.NewRequest(http.MethodGet, env.server.URL+"/api/v1/jobs/"+job1ID+"/stream", nil)
	require.NoError(t, err)
	sseResp, err := client.http.Do(sseReq)
	require.NoError(t, err)
	defer sseResp.Body.Close()
	require.Equal(t, http.StatusOK, sseResp.StatusCode)
	assert.Contains(t, sseResp.Header.Get("Content-Type"), "text/event-stream")

	scanner := bufio.NewScanner(sseResp.Body)
	sawEvent := false
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "data: ") {
			sawEvent = true
			break
		}
	}
	assert.True(t, sawEvent, "SSE stream must emit JSON progress data frames")

	// Wait until at least 2 ticks are committed, then cancel the running job!
	require.Eventually(t, func() bool {
		_, jRaw := client.doJSON(http.MethodGet, "/api/v1/jobs/"+job1ID, nil, false)
		var jw struct {
			Job domain.SimulationJob `json:"job"`
		}
		_ = json.Unmarshal(jRaw, &jw)
		return jw.Job.CompletedTicks >= 2
	}, 3*time.Second, 20*time.Millisecond)

	cancelResp, cancelRaw := client.doJSON(http.MethodPost, "/api/v1/jobs/"+job1ID+"/cancel", nil, true)
	require.Equal(t, http.StatusOK, cancelResp.StatusCode, string(cancelRaw))
	var cancelledWrap struct {
		Job domain.SimulationJob `json:"job"`
	}
	require.NoError(t, json.Unmarshal(cancelRaw, &cancelledWrap))
	assert.Equal(t, "cancelled", cancelledWrap.Job.Status)
	assert.GreaterOrEqual(t, cancelledWrap.Job.CurrentTick, int64(2))
	assert.Less(t, cancelledWrap.Job.CurrentTick, int64(40))

	// Verify timeline preserved the exact last committed tick and snapshot!
	_, tlRaw := client.doJSON(http.MethodGet, "/api/v1/timelines/"+tlID, nil, false)
	var tlWrap struct {
		Timeline domain.Timeline `json:"timeline"`
	}
	require.NoError(t, json.Unmarshal(tlRaw, &tlWrap))
	assert.GreaterOrEqual(t, tlWrap.Timeline.CurrentTick, int64(2))
	snapCheckResp, _ := client.doJSON(http.MethodGet, "/api/v1/timelines/"+tlID+"/snapshots", nil, false)
	assert.Equal(t, http.StatusOK, snapCheckResp.StatusCode)

	// 4. Test Restart Recovery: stop current runner, insert a queued/interrupted job directly into store,
	// start a new Runner instance (simulating process restart), and verify the interrupted job completes!
	env.runner.Stop()
	interruptedJob, err := env.store.CreateSimulationJob(context.Background(), tlID, user.ID, 5)
	require.NoError(t, err)
	_, err = env.store.MarkJobRunning(context.Background(), interruptedJob.ID)
	require.NoError(t, err)

	restartedRunner := jobs.NewRunner(env.store, 2, 1000, 0)
	require.NoError(t, restartedRunner.Start(context.Background()))
	defer restartedRunner.Stop()

	require.Eventually(t, func() bool {
		j, err := env.store.GetSimulationJobInternal(context.Background(), interruptedJob.ID)
		return err == nil && j.Status == "completed" && j.CompletedTicks == 5
	}, 3*time.Second, 15*time.Millisecond)

	var _ = store.ErrNotFound
}
