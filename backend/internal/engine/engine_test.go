package engine

import (
	"math"
	"testing"

	"github.com/chronos/backend/internal/domain"
	"github.com/google/uuid"
)

func TestReferenceScenarioExact(t *testing.T) {
	initial, err := BuildInitialState(42, []domain.Faction{
		{
			Key:        "alpha",
			Name:       "Alpha",
			Population: 100,
			Food:       100,
			Energy:     100,
			Materials:  100,
			Technology: 10,
			Stability:  500,
		},
	}, nil)
	if err != nil {
		t.Fatalf("BuildInitialState failed: %v", err)
	}

	cfg := domain.DefaultRuleConfig()

	out1, err := ExecuteTick(TickInput{
		PreviousState: initial,
		Config:        cfg,
	})
	if err != nil {
		t.Fatalf("Tick 1 failed: %v", err)
	}

	f1 := out1.State.Factions[0]
	if f1.Population != 101 || f1.Food != 200 || f1.Energy != 100 || f1.Materials != 110 || f1.Technology != 10 || f1.Stability != 505 {
		t.Fatalf("Tick 1 mismatch: got %+v", f1)
	}
	if out1.State.Tick != 1 {
		t.Fatalf("expected tick 1, got %d", out1.State.Tick)
	}

	out2, err := ExecuteTick(TickInput{
		PreviousState: out1.State,
		Config:        cfg,
	})
	if err != nil {
		t.Fatalf("Tick 2 failed: %v", err)
	}

	f2 := out2.State.Factions[0]
	if f2.Population != 102 || f2.Food != 301 || f2.Energy != 100 || f2.Materials != 120 || f2.Technology != 10 || f2.Stability != 510 {
		t.Fatalf("Tick 2 mismatch: got %+v", f2)
	}
	if out2.State.Tick != 2 {
		t.Fatalf("expected tick 2, got %d", out2.State.Tick)
	}
}

func TestDeterministicExecutionOrderIndependent(t *testing.T) {
	fA := domain.Faction{Key: "a-faction", Name: "A", Population: 250, Food: 200, Energy: 200, Materials: 50, Technology: 20, Stability: 600}
	fB := domain.Faction{Key: "b-faction", Name: "B", Population: 150, Food: 120, Energy: 150, Materials: 80, Technology: 35, Stability: 520}
	r1 := domain.Relationship{SourceFactionKey: "a-faction", TargetFactionKey: "b-faction", Score: 30, Status: "cooperative"}
	r2 := domain.Relationship{SourceFactionKey: "b-faction", TargetFactionKey: "a-faction", Score: -10, Status: "neutral"}

	s1, err := BuildInitialState(1337, []domain.Faction{fA, fB}, []domain.Relationship{r1, r2})
	if err != nil {
		t.Fatalf("s1: %v", err)
	}
	s2, err := BuildInitialState(1337, []domain.Faction{fB, fA}, []domain.Relationship{r2, r1})
	if err != nil {
		t.Fatalf("s2: %v", err)
	}

	h1, _, err := ComputeStateHash(s1)
	if err != nil {
		t.Fatalf("h1: %v", err)
	}
	h2, _, err := ComputeStateHash(s2)
	if err != nil {
		t.Fatalf("h2: %v", err)
	}
	if h1 != h2 {
		t.Fatalf("initial hashes differ for reordered inputs: %s vs %s", h1, h2)
	}

	tick3 := int64(3)
	ev1 := domain.TimelineEvent{
		ID:            uuid.New(),
		Key:           "evt-1",
		Name:          "Event 1",
		EventType:     "scheduled",
		ScheduledTick: &tick3,
		Effects:       []domain.EventEffect{{Type: "food_delta", TargetFactionKey: "a-faction", Value: 50}},
	}
	ev2 := domain.TimelineEvent{
		ID:            uuid.New(),
		Key:           "evt-2",
		Name:          "Event 2",
		EventType:     "scheduled",
		ScheduledTick: &tick3,
		Effects:       []domain.EventEffect{{Type: "relationship_delta", SourceFactionKey: "a-faction", TargetFactionKey: "b-faction", Value: -45}},
	}

	cur1, cur2 := s1, s2
	cfg := domain.DefaultRuleConfig()
	for i := 0; i < 15; i++ {
		o1, err := ExecuteTick(TickInput{PreviousState: cur1, Config: cfg, Events: []domain.TimelineEvent{ev1, ev2}})
		if err != nil {
			t.Fatalf("run1 tick %d: %v", i+1, err)
		}
		o2, err := ExecuteTick(TickInput{PreviousState: cur2, Config: cfg, Events: []domain.TimelineEvent{ev2, ev1}})
		if err != nil {
			t.Fatalf("run2 tick %d: %v", i+1, err)
		}
		if o1.StateHash != o2.StateHash {
			t.Fatalf("tick %d hash mismatch: %s vs %s", i+1, o1.StateHash, o2.StateHash)
		}
		cur1, cur2 = o1.State, o2.State
	}
}

func TestShortageBehaviorAndClamping(t *testing.T) {
	initial, err := BuildInitialState(1, []domain.Faction{
		{
			Key:        "scarce",
			Name:       "Scarce",
			Population: 100,
			Food:       0,
			Energy:     0,
			Materials:  10,
			Technology: 5,
			Stability:  15,
		},
	}, nil)
	if err != nil {
		t.Fatalf("BuildInitialState: %v", err)
	}

	cfg := domain.DefaultRuleConfig()
	cfg.FoodProductionPerPop = 0 // Guarantees food shortage (0 < 100)
	cfg.EnergyProductionPerPop = 0

	out, err := ExecuteTick(TickInput{PreviousState: initial, Config: cfg})
	if err != nil {
		t.Fatalf("ExecuteTick: %v", err)
	}
	f := out.State.Factions[0]
	if !out.ShortageByKey["scarce"] {
		t.Fatalf("expected shortage for scarce faction")
	}
	if f.Food != 0 || f.Energy != 0 {
		t.Fatalf("resources became negative or nonzero: food=%d energy=%d", f.Food, f.Energy)
	}
	// Decline: floor(100 * 200 / 10000) = 2 -> 98
	if f.Population != 98 {
		t.Fatalf("expected population 98, got %d", f.Population)
	}
	// Stability: 15 - 20 clamped to 0
	if f.Stability != 0 {
		t.Fatalf("expected stability clamped to 0, got %d", f.Stability)
	}
}

func TestNumericalBoundariesNoOverflow(t *testing.T) {
	initial, err := BuildInitialState(99, []domain.Faction{
		{
			Key:        "giant",
			Name:       "Giant",
			Population: MaxSimValue,
			Food:       MaxSimValue,
			Energy:     MaxSimValue,
			Materials:  MaxSimValue,
			Technology: 1000,
			Stability:  1000,
		},
	}, nil)
	if err != nil {
		t.Fatalf("BuildInitialState: %v", err)
	}
	cfg := domain.DefaultRuleConfig()
	cfg.FoodProductionPerPop = 10000
	cfg.PopulationGrowthBps = 50000

	out, err := ExecuteTick(TickInput{PreviousState: initial, Config: cfg})
	if err != nil {
		t.Fatalf("ExecuteTick: %v", err)
	}
	f := out.State.Factions[0]
	if f.Population != MaxSimValue || f.Materials != MaxSimValue {
		t.Fatalf("expected pop/materials clamped at MaxSimValue, got %+v", f)
	}
	if f.Food < 0 || f.Food > MaxSimValue || f.Energy < 0 || f.Energy > MaxSimValue {
		t.Fatalf("expected food/energy within [0, MaxSimValue], got food=%d energy=%d", f.Food, f.Energy)
	}
	if f.Stability != 1000 || f.Technology != 1000 {
		t.Fatalf("expected tech/stability clamped at 1000, got tech=%d stab=%d", f.Technology, f.Stability)
	}
}

func TestInvalidRuleRejection(t *testing.T) {
	cases := []struct {
		name string
		rule domain.SimulationRule
	}{
		{
			name: "invalid field",
			rule: domain.SimulationRule{
				Key: "r1", Name: "R1", Priority: 1, Enabled: true,
				Condition: domain.Condition{Field: "exec_shell", Op: "eq", Value: 1},
			},
		},
		{
			name: "invalid operator",
			rule: domain.SimulationRule{
				Key: "r2", Name: "R2", Priority: 1, Enabled: true,
				Condition: domain.Condition{Field: "population", Op: "eval", Value: 10},
			},
		},
		{
			name: "out of range stability condition",
			rule: domain.SimulationRule{
				Key: "r3", Name: "R3", Priority: 1, Enabled: true,
				Condition: domain.Condition{Field: "stability", Op: "gt", Value: 5000},
			},
		},
		{
			name: "invalid logic operator",
			rule: domain.SimulationRule{
				Key: "r4", Name: "R4", Priority: 1, Enabled: true,
				Condition: domain.Condition{Logic: "xor", Children: []domain.Condition{{Field: "tick", Op: "gt", Value: 1}}},
			},
		},
		{
			name: "empty logic children",
			rule: domain.SimulationRule{
				Key: "r5", Name: "R5", Priority: 1, Enabled: true,
				Condition: domain.Condition{Logic: "and"},
			},
		},
		{
			name: "out of range effect",
			rule: domain.SimulationRule{
				Key: "r6", Name: "R6", Priority: 1, Enabled: true,
				Condition: domain.Condition{Field: "tick", Op: "gte", Value: 1},
				Effect:    domain.RuleEffect{TechnologyDelta: 5000},
			},
		},
	}

	for _, tc := range cases {
		if err := ValidateSimulationRule(tc.rule); err == nil {
			t.Errorf("case %q: expected validation error, got nil", tc.name)
		}
	}
}

func TestScheduledAndConditionalEventsAndIdempotency(t *testing.T) {
	initial, err := BuildInitialState(7, []domain.Faction{
		{
			Key:        "terra",
			Name:       "Terra",
			Population: 100,
			Food:       100,
			Energy:     100,
			Materials:  100,
			Technology: 10,
			Stability:  500,
		},
	}, nil)
	if err != nil {
		t.Fatalf("BuildInitialState: %v", err)
	}

	t1 := int64(1)
	events := []domain.TimelineEvent{
		{
			ID:            uuid.New(),
			Key:           "sched-boost",
			Name:          "Scheduled Harvest",
			EventType:     "scheduled",
			ScheduledTick: &t1,
			OneTime:       true,
			Effects:       []domain.EventEffect{{Type: "food_delta", TargetFactionKey: "terra", Value: 50}},
		},
		{
			ID:        uuid.New(),
			Key:       "cond-boom",
			Name:      "Tech Boom",
			EventType: "conditional",
			OneTime:   true,
			Priority:  10,
			Condition: &domain.Condition{
				Logic: "and",
				Children: []domain.Condition{
					{Field: "food", Op: "gte", Value: 250, FactionKey: "terra"},
					{Field: "stability", Op: "gt", Value: 500, FactionKey: "terra"},
				},
			},
			Effects: []domain.EventEffect{{Type: "technology_delta", TargetFactionKey: "terra", Value: 25}},
		},
		{
			// Should NOT fire on tick 1 because conditional events are non-recursive within same tick
			// (post-stability tech is 10, not 35 yet!). Should fire on tick 2!
			ID:        uuid.New(),
			Key:       "cond-chained",
			Name:      "Follow-on Breakthrough",
			EventType: "conditional",
			OneTime:   true,
			Priority:  20,
			Condition: &domain.Condition{Field: "technology", Op: "gte", Value: 35, FactionKey: "terra"},
			Effects:   []domain.EventEffect{{Type: "materials_delta", TargetFactionKey: "terra", Value: 500}},
		},
	}

	cfg := domain.DefaultRuleConfig()
	out1, err := ExecuteTick(TickInput{PreviousState: initial, Config: cfg, Events: events})
	if err != nil {
		t.Fatalf("tick 1: %v", err)
	}
	f1 := out1.State.Factions[0]
	// Food: 100 + 50 (scheduled) + 200 (prod) - 100 (cons) = 250
	if f1.Food != 250 {
		t.Fatalf("expected food 250, got %d", f1.Food)
	}
	// Tech: 10 + 25 (cond-boom) = 35
	if f1.Technology != 35 {
		t.Fatalf("expected tech 35, got %d", f1.Technology)
	}
	// cond-chained must NOT have fired on tick 1 -> materials should be 110 (not 610)
	if f1.Materials != 110 {
		t.Fatalf("expected materials 110 (non-recursive conditional events), got %d", f1.Materials)
	}
	if len(out1.ExecutedEvents) != 2 {
		t.Fatalf("expected 2 executed events on tick 1, got %d", len(out1.ExecutedEvents))
	}

	// Tick 2: cond-boom must NOT fire again (idempotency), cond-chained SHOULD fire now.
	out2, err := ExecuteTick(TickInput{PreviousState: out1.State, Config: cfg, Events: events})
	if err != nil {
		t.Fatalf("tick 2: %v", err)
	}
	f2 := out2.State.Factions[0]
	if f2.Technology != 35 {
		t.Fatalf("one-time event cond-boom executed twice! tech=%d", f2.Technology)
	}
	// Materials: 110 + 10 (prod) + 500 (cond-chained) = 620
	if f2.Materials != 620 {
		t.Fatalf("expected materials 620 after cond-chained on tick 2, got %d", f2.Materials)
	}
	if len(out2.ExecutedEvents) != 1 || out2.ExecutedEvents[0].EventKey != "cond-chained" {
		t.Fatalf("unexpected executed events on tick 2: %+v", out2.ExecutedEvents)
	}
}

func TestComparisonZeroDenominatorAndDivergence(t *testing.T) {
	dZero := ComputeMetricDiff(0, 50)
	if dZero.AbsoluteDiff != 50 {
		t.Fatalf("expected diff 50, got %d", dZero.AbsoluteDiff)
	}
	if dZero.PercentDiff != nil {
		t.Fatalf("expected nil percent diff for zero base, got %v", *dZero.PercentDiff)
	}

	dNonZero := ComputeMetricDiff(100, 125)
	if dNonZero.PercentDiff == nil || math.Abs(*dNonZero.PercentDiff-25.0) > 0.001 {
		t.Fatalf("expected 25%% diff, got %+v", dNonZero)
	}

	res := CompareTimelines([]ComparedTimelineData{
		{
			TimelineID: "t1",
			Series: []TimelineSeriesPoint{
				{Tick: 0, StateHash: "aaa"},
				{Tick: 1, StateHash: "bbb"},
				{Tick: 2, StateHash: "ccc"},
			},
		},
		{
			TimelineID: "t2",
			Series: []TimelineSeriesPoint{
				{Tick: 0, StateHash: "aaa"},
				{Tick: 1, StateHash: "bbb"},
				{Tick: 2, StateHash: "ddd"},
			},
		},
	})
	if len(res.Comparisons) != 1 || res.Comparisons[0].DivergenceTick == nil || *res.Comparisons[0].DivergenceTick != 2 {
		t.Fatalf("expected divergence tick 2, got %+v", res.Comparisons)
	}
}
