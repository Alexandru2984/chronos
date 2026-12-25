package store

import (
	"context"
	"os"
	"testing"
	"time"

	"chronos/internal/sim"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	url := os.Getenv("CHRONOS_TEST_DATABASE_URL")
	if url == "" {
		url = "postgres://chronos:chronos@127.0.0.1:55991/chronos_test?sslmode=disable"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	st, err := Connect(ctx, url)
	if err != nil {
		t.Skipf("database unavailable: %v", err)
	}
	if err := Migrate(ctx, st.Pool(), MigrateDir()); err != nil {
		st.Close()
		t.Fatalf("migrate: %v", err)
	}
	_, err = st.Pool().Exec(ctx, `TRUNCATE event_executions, events, snapshots, timelines, simulation_jobs,
        universe_shares, universes, sessions, users RESTART IDENTITY CASCADE`)
	if err != nil {
		st.Close()
		t.Fatalf("truncate: %v", err)
	}
	t.Cleanup(st.Close)
	return st
}

func testUser(t *testing.T, st *Store, email string) *User {
	t.Helper()
	u, err := st.CreateUser(context.Background(), email, email[:len(email)-len("@example.com")], "", "$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0$aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	return u
}

func testConfig(seed int64) *sim.SimulationConfig {
	cfg := sim.DefaultSimulationConfig(seed)
	cfg.Factions = []sim.FactionConfig{{
		ID: "f1", Name: "Alpha",
		InitialState: sim.FactionState{Population: 100, Food: 100, Energy: 100, Materials: 100, Technology: 10, Stability: 500},
	}}
	return &cfg
}

func TestConcurrentJobRejection(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	u := testUser(t, st, "owner@example.com")
	universe, _, err := st.CreateUniverse(ctx, u.ID, "U", "", 1, testConfig(1))
	if err != nil {
		t.Fatal(err)
	}
	root, err := st.RootTimelineID(ctx, universe.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateJob(ctx, root, 5, u.ID); err != nil {
		t.Fatalf("first job: %v", err)
	}
	if _, err := st.CreateJob(ctx, root, 5, u.ID); err == nil {
		t.Fatal("expected conflict for concurrent active job")
	}
}

func TestForkIsolationAndHistory(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	u := testUser(t, st, "forker@example.com")
	_, root, err := st.CreateUniverse(ctx, u.ID, "U", "", 9, testConfig(9))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := st.LoadTimelineConfig(ctx, root.ID)
	if err != nil {
		t.Fatal(err)
	}
	state, err := sim.NewState(cfg)
	if err != nil {
		t.Fatal(err)
	}
	tx, _ := st.Pool().Begin(ctx)
	for tick := int64(1); tick <= 3; tick++ {
		next, execs, err := sim.Step(tick, cfg, state, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.CommitTick(ctx, tx, root.ID, tick, cfg, next, execs, ""); err != nil {
			t.Fatal(err)
		}
		state = next
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	parentSnap2, err := st.GetSnapshot(ctx, root.ID, 2)
	if err != nil {
		t.Fatal(err)
	}
	child, err := st.ForkTimeline(ctx, root.ID, "Child", "", 2)
	if err != nil {
		t.Fatal(err)
	}
	childCfg, err := st.LoadTimelineConfig(ctx, child.ID)
	if err != nil {
		t.Fatal(err)
	}
	childStart, err := sim.NewState(childCfg)
	if err != nil {
		t.Fatal(err)
	}
	forkState, err := decodeState(parentSnap2.State)
	if err != nil {
		t.Fatal(err)
	}
	*childStart = *forkState
	childStart.Tick = 2
	next, execs, err := sim.Step(3, childCfg, childStart, nil)
	if err != nil {
		t.Fatal(err)
	}
	tx, _ = st.Pool().Begin(ctx)
	if err := st.CommitTick(ctx, tx, child.ID, 3, childCfg, next, execs, ""); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	// Parent must be untouched.
	parentAfter, err := st.GetTimeline(ctx, root.ID)
	if err != nil {
		t.Fatal(err)
	}
	if parentAfter.CurrentTick != 3 {
		t.Fatalf("parent current_tick changed to %d", parentAfter.CurrentTick)
	}
	parentSnap2After, err := st.GetSnapshot(ctx, root.ID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if parentSnap2After.StateHash != parentSnap2.StateHash {
		t.Fatal("parent historical snapshot was mutated")
	}
	childSnap, err := st.GetSnapshot(ctx, child.ID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !sim.EqualStates(forkState, mustDecodeState(t, childSnap.State)) {
		t.Fatal("child did not inherit the exact fork state")
	}
	// Historical execution history must be inherited.
	parentExecs, err := st.ListExecutions(ctx, root.ID, 2)
	if err != nil {
		t.Fatal(err)
	}
	childExecs, err := st.ListExecutions(ctx, child.ID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(parentExecs) != len(childExecs) {
		t.Fatalf("child inherited %d executions, want %d", len(childExecs), len(parentExecs))
	}
}

func TestJobCancellationAndRestartRecovery(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	u := testUser(t, st, "jobs@example.com")
	_, root, err := st.CreateUniverse(ctx, u.ID, "U", "", 4, testConfig(4))
	if err != nil {
		t.Fatal(err)
	}
	pending, err := st.CreateJob(ctx, root.ID, 5, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	status, err := st.RequestCancel(ctx, pending.ID)
	if err != nil {
		t.Fatal(err)
	}
	if status != "cancelled" {
		t.Fatalf("pending cancellation status = %s, want cancelled", status)
	}
	running, err := st.CreateJob(ctx, root.ID, 5, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := st.ClaimNextPending(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if claimed.ID != running.ID || claimed.Status != "running" {
		t.Fatalf("claimed %+v", claimed)
	}
	status, err = st.RequestCancel(ctx, running.ID)
	if err != nil {
		t.Fatal(err)
	}
	if status != "running" {
		t.Fatalf("running cancellation status = %s, want running", status)
	}
	cancelled, _ := st.JobByID(ctx, running.ID)
	if !cancelled.CancelRequested {
		t.Fatal("cancel flag was not persisted")
	}
	recovered, err := st.RecoverInterruptedJobs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if recovered != 1 {
		t.Fatalf("recovered %d jobs, want 1", recovered)
	}
	final, _ := st.JobByID(ctx, running.ID)
	if final.Status != "failed" || final.Error == nil || *final.Error != "interrupted by application restart" {
		t.Fatalf("restart recovery produced %+v", final)
	}
}

func mustDecodeState(t *testing.T, raw []byte) *sim.State {
	t.Helper()
	st, err := decodeState(raw)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestEventIdempotency(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	u := testUser(t, st, "events@example.com")
	_, root, err := st.CreateUniverse(ctx, u.ID, "U", "", 3, testConfig(3))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := st.LoadTimelineConfig(ctx, root.ID)
	if err != nil {
		t.Fatal(err)
	}
	state, _ := sim.NewState(cfg)
	tx, _ := st.Pool().Begin(ctx)
	next, _, err := sim.Step(1, cfg, state, nil)
	if err != nil {
		t.Fatal(err)
	}
	execs := []sim.Execution{{EventID: "e1", Tick: 1}}
	if err := st.CommitTick(ctx, tx, root.ID, 1, cfg, next, execs, ""); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	tx, _ = st.Pool().Begin(ctx)
	err = st.CommitTick(ctx, tx, root.ID, 1, cfg, next, execs, "")
	if err == nil {
		_ = tx.Rollback(ctx)
		t.Fatal("expected duplicate execution to be rejected")
	}
	_ = tx.Rollback(ctx)
}

func TestExportImportRoundTrip(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	owner := testUser(t, st, "exp@example.com")
	importer := testUser(t, st, "imp@example.com")
	_, root, err := st.CreateUniverse(ctx, owner.ID, "Exportable", "desc", 17, testConfig(17))
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ := st.LoadTimelineConfig(ctx, root.ID)
	state, _ := sim.NewState(cfg)
	tx, _ := st.Pool().Begin(ctx)
	for tick := int64(1); tick <= 2; tick++ {
		next, execs, err := sim.Step(tick, cfg, state, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.CommitTick(ctx, tx, root.ID, tick, cfg, next, execs, ""); err != nil {
			t.Fatal(err)
		}
		state = next
	}
	_ = tx.Commit(ctx)
	doc, err := st.ExportUniverse(ctx, mustUniverseID(t, st, owner.ID, root.ID))
	if err != nil {
		t.Fatal(err)
	}
	imported, err := st.ImportUniverse(ctx, importer.ID, doc)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if imported.OwnerID != importer.ID {
		t.Fatal("importer does not own imported universe")
	}
	timelines, err := st.ListTimelines(ctx, imported.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(timelines) != len(doc.Timelines) {
		t.Fatalf("imported %d timelines, want %d", len(timelines), len(doc.Timelines))
	}
	var totalSnaps int
	for _, tl := range timelines {
		snaps, err := st.ListSnapshots(ctx, tl.ID)
		if err != nil {
			t.Fatal(err)
		}
		totalSnaps += len(snaps)
	}
	if totalSnaps != len(doc.Snapshots) {
		t.Fatalf("imported %d snapshots, want %d", totalSnaps, len(doc.Snapshots))
	}
}

func mustUniverseID(t *testing.T, st *Store, ownerID string, rootTimelineID string) string {
	t.Helper()
	var id string
	err := st.Pool().QueryRow(context.Background(),
		`SELECT universe_id::text FROM timelines WHERE id=$1::uuid`, rootTimelineID).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestImportRejectsTamperedAndCyclicDocuments(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	owner := testUser(t, st, "tamper@example.com")
	u := testUser(t, st, "victim@example.com")
	_, root, err := st.CreateUniverse(ctx, owner.ID, "Original", "", 1, testConfig(1))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := st.ExportUniverse(ctx, mustUniverseID(t, st, owner.ID, root.ID))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Snapshots) > 0 {
		doc.Snapshots[0].StateHash = "deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef"
		if _, err := st.ImportUniverse(ctx, u.ID, doc); err == nil {
			t.Fatal("expected tampered snapshot hash to be rejected")
		}
	}
	// Restore valid document, then build a cyclic timeline reference.
	doc, err = st.ExportUniverse(ctx, mustUniverseID(t, st, owner.ID, root.ID))
	if err != nil {
		t.Fatal(err)
	}
	id := doc.Timelines[0].ID
	doc.Timelines[0].ParentID = &id
	if _, err := st.ImportUniverse(ctx, u.ID, doc); err == nil {
		t.Fatal("expected cyclic timeline reference to be rejected")
	}
}
