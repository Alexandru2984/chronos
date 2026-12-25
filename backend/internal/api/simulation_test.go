package api_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestReferenceScenarioAndSnapshots(t *testing.T) {
	e := newEnv(t)
	e.startWorkers(nil)
	c := e.register("a@example.test")
	_, root := c.universe("Reference", definition(faction("alpha")))
	c.advance(root.ID, 2)

	want := [][4]int64{{100, 100, 100, 500}, {101, 200, 110, 505}, {102, 301, 120, 510}}
	for tick, w := range want {
		s := c.snapshot(root.ID, tick)
		f := s.State.Factions[0]
		if got := [4]int64{f.Population, f.Food, f.Materials, f.Stability}; got != w || f.Energy != 100 || f.Technology != 10 {
			t.Fatalf("tick %d = %+v", tick, f)
		}
		if len(s.Hash) != 64 {
			t.Fatalf("hash %q", s.Hash)
		}
	}
	c.expectError("GET", "/api/v1/timelines/"+root.ID+"/snapshots/3", nil, 404, "tick_not_found")

	// History cannot be rewritten, even with direct SQL.
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE snapshots SET state = '{}' WHERE timeline_id = $1 AND tick = 1`, root.ID); err == nil {
		t.Fatal("snapshot update was accepted")
	}

	var page struct {
		CurrentTick, Step int64
		Snapshots         []struct{ Tick int64 }
	}
	c.advance(root.ID, 98)
	c.do("GET", "/api/v1/timelines/"+root.ID+"/snapshots?limit=10", nil, 200, &page)
	if page.CurrentTick != 100 || len(page.Snapshots) > 12 || page.Snapshots[len(page.Snapshots)-1].Tick != 100 {
		t.Fatalf("page = %+v", page)
	}
	var detail struct {
		Snapshots []struct {
			Factions []struct{ Key string }
		}
	}
	c.do("GET", "/api/v1/timelines/"+root.ID+"/snapshots?factions=true&limit=5", nil, 200, &detail)
	if len(detail.Snapshots) == 0 || len(detail.Snapshots[0].Factions) != 1 || detail.Snapshots[0].Factions[0].Key != "alpha" {
		t.Fatalf("faction detail = %+v", detail)
	}
	c.verifyReplay(root.ID)
}

func TestSimulationLimits(t *testing.T) {
	e := newEnv(t)
	c := e.register("a@example.test")
	_, root := c.universe("U", definition(faction("alpha")))
	for _, ticks := range []int{0, -1, 1001} {
		c.expectError("POST", "/api/v1/timelines/"+root.ID+"/simulate", obj{"ticks": ticks}, 422, "validation_failed")
	}
	c.expectError("POST", "/api/v1/universes", obj{"name": "x", "definition": definition(
		obj{"key": "a", "name": "a", "population": -1})}, 422, "validation_failed")
	c.expectError("POST", "/api/v1/universes", obj{"name": "x", "definition": obj{"rules": []obj{
		{"id": "r", "name": "r", "actions": []obj{{"parameter": "shell", "operation": "set", "value": 1}}}}}},
		422, "validation_failed")
}

func TestBranchingAndIsolation(t *testing.T) {
	e := newEnv(t)
	e.startWorkers(nil)
	c := e.register("a@example.test")
	u, root := c.universe("U", definition(faction("alpha"), faction("beta")))
	c.advance(root.ID, 10)
	before := c.timeline(root.ID).Hash

	// Branch from a historical tick.
	child := c.fork(root.ID, 6, "Scarcity", obj{
		"params": obj{"foodProductionRate": 0},
		"events": []obj{{"id": "quake", "name": "Quake", "trigger": obj{"type": "scheduled", "tick": 8},
			"effects": []obj{{"type": "population", "faction": "*", "delta": -50}}}},
	})
	sibling := c.fork(root.ID, 6, "Control", nil)
	if child.CurrentTick != 6 || child.ForkTick != 6 || *child.ParentID != root.ID {
		t.Fatalf("child = %+v", child)
	}
	for tick := 0; tick <= 6; tick++ {
		if c.snapshot(child.ID, tick).Hash != c.snapshot(root.ID, tick).Hash {
			t.Fatalf("child differs from parent at inherited tick %d", tick)
		}
	}
	var configured struct {
		Params struct{ FoodProductionRate, EnergyProductionRate int64 }
	}
	c.do("GET", "/api/v1/timelines/"+child.ID, nil, 200, &configured)
	if configured.Params.FoodProductionRate != 0 || configured.Params.EnergyProductionRate != 1000 {
		t.Fatalf("overrides must merge with inherited params: %+v", configured.Params)
	}
	c.advance(child.ID, 4)
	if c.timeline(root.ID).Hash != before || c.timeline(root.ID).CurrentTick != 10 {
		t.Fatal("advancing a child changed its parent")
	}
	if c.timeline(sibling.ID).CurrentTick != 6 || c.timeline(sibling.ID).Hash != c.snapshot(root.ID, 6).Hash {
		t.Fatal("advancing a child changed its sibling")
	}
	if c.snapshot(child.ID, 10).Hash == c.snapshot(root.ID, 10).Hash {
		t.Fatal("child should have diverged")
	}
	// The sibling reproduces the parent because nothing differs.
	c.advance(sibling.ID, 4)
	if c.timeline(sibling.ID).Hash != before {
		t.Fatal("identical inputs produced different states")
	}

	// Nested branching, including a fork below the parent's own fork point.
	nested := c.fork(child.ID, 9, "Nested", nil)
	early := c.fork(child.ID, 3, "Early", nil)
	c.advance(nested.ID, 3)
	c.advance(early.ID, 7)
	if c.timeline(early.ID).Hash != before {
		t.Fatal("a fork before the child's own fork must not inherit the child's decisions")
	}
	for _, id := range []string{root.ID, child.ID, sibling.ID, nested.ID, early.ID} {
		c.verifyReplay(id)
	}

	for _, tick := range []int{-1, 11} {
		c.expectError("POST", "/api/v1/timelines/"+root.ID+"/fork", obj{"tick": tick, "name": "x"}, 422, "invalid_fork_tick")
	}
	c.expectError("POST", "/api/v1/timelines/"+root.ID+"/fork", obj{"name": "x"}, 422, "validation_failed")

	// Lineage is immutable, so cycles cannot be created.
	_, err := e.pool.Exec(context.Background(), `UPDATE timelines SET parent_id = $1, fork_tick = 0 WHERE id = $2`, nested.ID, root.ID)
	if err == nil {
		t.Fatal("lineage change was accepted")
	}

	c.expectError("DELETE", "/api/v1/timelines/"+child.ID, nil, 409, "timeline_has_children")
	c.expectError("DELETE", "/api/v1/timelines/"+root.ID, nil, 409, "timeline_has_children")
	c.do("DELETE", "/api/v1/timelines/"+nested.ID, nil, 204, nil)
	c.do("DELETE", "/api/v1/timelines/"+early.ID, nil, 204, nil)
	c.do("DELETE", "/api/v1/timelines/"+child.ID, nil, 204, nil)
	c.do("DELETE", "/api/v1/timelines/"+sibling.ID, nil, 204, nil)
	c.expectError("DELETE", "/api/v1/timelines/"+root.ID, nil, 409, "last_root_timeline")
	if got := c.timelines(u.ID); len(got) != 1 {
		t.Fatalf("timelines = %+v", got)
	}
}

func TestTimelineConfigurationIsFrozenByHistory(t *testing.T) {
	e := newEnv(t)
	e.startWorkers(nil)
	c := e.register("a@example.test")
	_, root := c.universe("U", definition(faction("alpha")))
	c.advance(root.ID, 3)
	c.expectError("PATCH", "/api/v1/timelines/"+root.ID, obj{"params": obj{"stabilityRecovery": 1}}, 409, "timeline_has_history")

	child := c.fork(root.ID, 3, "B", nil)
	c.do("PATCH", "/api/v1/timelines/"+child.ID, obj{"name": "Renamed", "params": obj{"stabilityRecovery": 50}}, 200, nil)
	c.advance(child.ID, 1)
	if got := c.snapshot(child.ID, 4).State.Factions[0].Stability; got != 565 {
		t.Fatalf("stability = %d", got)
	}
	c.verifyReplay(child.ID)

	c.do("PATCH", "/api/v1/timelines/"+child.ID, obj{"status": "archived"}, 200, nil)
	c.expectError("POST", "/api/v1/timelines/"+child.ID+"/simulate", obj{"ticks": 1}, 409, "timeline_archived")
}

func TestEvents(t *testing.T) {
	e := newEnv(t)
	e.startWorkers(nil)
	c := e.register("a@example.test")
	def := definition(faction("alpha"), faction("beta"))
	def["relationships"] = []obj{{"source": "alpha", "target": "beta", "score": 10}}
	def["events"] = []obj{
		{"id": "windfall", "name": "Windfall", "trigger": obj{"type": "conditional",
			"condition": obj{"field": "food", "faction": "alpha", "operator": "gte", "value": 300}},
			"effects": []obj{{"type": "technology", "faction": "alpha", "delta": 5}}},
		{"id": "treaty", "name": "Treaty", "trigger": obj{"type": "scheduled", "tick": 2},
			"effects": []obj{{"type": "relationship", "source": "alpha", "target": "beta", "delta": 30}}},
	}
	_, root := c.universe("U", def)
	for range 6 { // separate jobs must not repeat an execution
		c.advance(root.ID, 1)
	}
	if got := c.snapshot(root.ID, 2).State.Relationships[0]; got.Score != 40 || got.Status != "cooperative" {
		t.Fatalf("relationship = %+v", got)
	}

	var list struct {
		Events []struct {
			ID, Status     string
			ExecutionCount int64
		}
		History []struct {
			EventID string
			Tick    int64
		}
	}
	path := "/api/v1/timelines/" + root.ID + "/events"
	c.do("GET", path, nil, 200, &list)
	if len(list.History) != 2 {
		t.Fatalf("history = %+v", list.History)
	}
	for _, ev := range list.Events {
		if ev.Status != "executed" || ev.ExecutionCount != 1 {
			t.Fatalf("event = %+v", ev)
		}
	}

	later := obj{"id": "famine", "name": "Famine", "trigger": obj{"type": "scheduled", "tick": 9},
		"effects": []obj{{"type": "food", "faction": "*", "delta": -100000}}}
	c.do("POST", path, later, 201, nil)
	c.expectError("POST", path, later, 409, "event_exists")
	past := obj{"id": "past", "name": "P", "trigger": obj{"type": "scheduled", "tick": 6},
		"effects": []obj{{"type": "food", "faction": "*", "delta": 1}}}
	c.expectError("POST", path, past, 422, "validation_failed")
	c.expectError("DELETE", path+"/treaty", nil, 409, "event_completed")

	// A repeatable event cancelled midway keeps history replayable.
	c.do("POST", path, obj{"id": "tithe", "name": "Tithe", "trigger": obj{"type": "conditional", "once": false,
		"condition": obj{"field": "tick", "operator": "gt", "value": 0}},
		"effects": []obj{{"type": "materials", "faction": "alpha", "delta": -1}}}, 201, nil)
	c.advance(root.ID, 2)
	c.do("DELETE", path+"/tithe", nil, 204, nil)
	c.advance(root.ID, 2)
	c.verifyReplay(root.ID)

	// Forks inherit what had been decided at the fork tick, no more.
	c.do("POST", path, obj{"id": "late", "name": "Late", "trigger": obj{"type": "scheduled", "tick": 40},
		"effects": []obj{{"type": "food", "faction": "*", "delta": 1}}}, 201, nil)
	branch := c.fork(root.ID, 7, "B", nil)
	c.do("GET", "/api/v1/timelines/"+branch.ID+"/events", nil, 200, &list)
	ids := map[string]string{}
	for _, ev := range list.Events {
		ids[ev.ID] = ev.Status
	}
	if _, ok := ids["late"]; ok {
		t.Fatalf("an event added after the fork tick was inherited: %v", ids)
	}
	if ids["tithe"] != "armed" || ids["treaty"] != "executed" || ids["famine"] != "pending" {
		t.Fatalf("statuses = %v", ids)
	}
	c.advance(branch.ID, 3)
	c.verifyReplay(branch.ID)

	// The database itself refuses a duplicate execution.
	_, err := e.pool.Exec(context.Background(), `INSERT INTO event_executions
		SELECT * FROM event_executions WHERE timeline_id = $1 LIMIT 1`, root.ID)
	if err == nil {
		t.Fatal("duplicate execution accepted")
	}
}

// gate pauses the workers before a chosen tick.
type gate struct {
	at      int64
	reached chan struct{}
	open    chan struct{}
	once    sync.Once
}

func newGate(at int64) *gate {
	return &gate{at: at, reached: make(chan struct{}), open: make(chan struct{})}
}

func (g *gate) hook(ctx context.Context, _ uuid.UUID, next int64) {
	if next != g.at {
		return
	}
	g.once.Do(func() { close(g.reached) })
	select {
	case <-g.open:
	case <-ctx.Done():
	}
}

func (g *gate) wait(t *testing.T) {
	t.Helper()
	select {
	case <-g.reached:
	case <-time.After(20 * time.Second):
		t.Fatal("the job never reached the gate")
	}
}

func TestConcurrentJobsAreRejected(t *testing.T) {
	e := newEnv(t)
	g := newGate(3)
	e.startWorkers(g.hook)
	c := e.register("a@example.test")
	_, root := c.universe("U", definition(faction("alpha")))

	// Many simultaneous requests yield exactly one job.
	results := make(chan int, 8)
	for range cap(results) {
		go func() {
			status, _, _ := c.request("POST", "/api/v1/timelines/"+root.ID+"/simulate", obj{"ticks": 5}, nil)
			results <- status
		}()
	}
	counts := map[int]int{}
	for range cap(results) {
		counts[<-results]++
	}
	if counts[202] != 1 || counts[409] != 7 {
		t.Fatalf("statuses = %v", counts)
	}
	g.wait(t)
	c.expectError("POST", "/api/v1/timelines/"+root.ID+"/simulate", obj{"ticks": 1}, 409, "job_active")
	c.expectError("POST", "/api/v1/timelines/"+root.ID+"/events", obj{"id": "x", "name": "x",
		"trigger": obj{"type": "scheduled", "tick": 100}, "effects": []obj{{"type": "food", "faction": "*", "delta": 1}}},
		409, "job_active")
	c.expectError("DELETE", "/api/v1/timelines/"+root.ID, nil, 409, "job_active")
	close(g.open)
}

func TestCancellationKeepsCommittedTicks(t *testing.T) {
	e := newEnv(t)
	g := newGate(4)
	e.startWorkers(g.hook)
	c := e.register("a@example.test")
	_, root := c.universe("U", definition(faction("alpha")))

	j := c.simulate(root.ID, 100)
	g.wait(t)
	c.do("POST", "/api/v1/jobs/"+j.ID+"/cancel", nil, 200, nil)
	close(g.open)

	done := c.wait(j.ID)
	if done.Status != "cancelled" || done.CompletedTicks != 3 {
		t.Fatalf("job = %+v", done)
	}
	if got := c.timeline(root.ID); got.CurrentTick != 3 {
		t.Fatalf("current tick = %d", got.CurrentTick)
	}
	c.expectError("POST", "/api/v1/jobs/"+j.ID+"/cancel", nil, 409, "job_finished")
	c.verifyReplay(root.ID)
	c.advance(root.ID, 1)
}

func TestCancellingAQueuedJob(t *testing.T) {
	e := newEnv(t) // no workers
	c := e.register("a@example.test")
	_, root := c.universe("U", definition(faction("alpha")))
	j := c.simulate(root.ID, 5)
	var out job
	c.do("POST", "/api/v1/jobs/"+j.ID+"/cancel", nil, 200, &out)
	if out.Status != "cancelled" {
		t.Fatalf("job = %+v", out)
	}
}

func TestInterruptedJobsResumeAfterRestart(t *testing.T) {
	e := newEnv(t)
	g := newGate(5)
	e.startWorkers(g.hook)
	c := e.register("a@example.test")
	def := definition(faction("alpha"))
	def["events"] = []obj{{"id": "once", "name": "Once", "trigger": obj{"type": "conditional",
		"condition": obj{"field": "tick", "operator": "gte", "value": 2}},
		"effects": []obj{{"type": "food", "faction": "alpha", "delta": 7}}}}
	_, root := c.universe("U", def)
	j := c.simulate(root.ID, 8)
	g.wait(t)

	// Graceful shutdown returns the job to the queue.
	e.stopWorkers()
	var status string
	ctx := context.Background()
	if err := e.pool.QueryRow(ctx, `SELECT status FROM jobs WHERE id = $1`, j.ID).Scan(&status); err != nil || status != "queued" {
		t.Fatalf("status after shutdown = %q %v", status, err)
	}
	// A crash leaves it marked as running; recovery re-queues it.
	if _, err := e.pool.Exec(ctx, `UPDATE jobs SET status = 'running' WHERE id = $1`, j.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := e.svc.Recover(ctx); err != nil || n != 1 {
		t.Fatalf("recover = %d %v", n, err)
	}
	e.startWorkers(nil)
	if done := c.wait(j.ID); done.Status != "succeeded" || done.CompletedTicks != 8 {
		t.Fatalf("job = %+v", done)
	}
	var executions, snapshots int
	if err := e.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM event_executions WHERE timeline_id = $1),
		(SELECT count(*) FROM snapshots WHERE timeline_id = $1)`, root.ID).Scan(&executions, &snapshots); err != nil {
		t.Fatal(err)
	}
	if executions != 1 || snapshots != 9 {
		t.Fatalf("executions = %d, snapshots = %d", executions, snapshots)
	}
	c.verifyReplay(root.ID)
}

func TestJobStream(t *testing.T) {
	e := newEnv(t)
	e.startWorkers(nil)
	c := e.register("a@example.test")
	_, root := c.universe("U", definition(faction("alpha")))
	j := c.simulate(root.ID, 30)
	status, body, header := c.request("GET", "/api/v1/jobs/"+j.ID+"/stream", nil, nil)
	if status != 200 || header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("stream = %d %v", status, header)
	}
	text := string(body)
	if !containsAll(text, "event: done", `"status":"succeeded"`, `"completedTicks":30`) {
		t.Fatalf("stream body = %s", text)
	}
}
