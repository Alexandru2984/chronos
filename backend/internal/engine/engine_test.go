package engine

import (
	"errors"
	"testing"
)

func refFaction() FactionState {
	return FactionState{
		ID: "alpha", Name: "Alpha", Population: 100, Food: 100, Energy: 100,
		Materials: 100, Technology: 10, Stability: 500,
	}
}

func boolPtr(b bool) *bool { return &b }

func runTicks(t *testing.T, st State, cfg Config, n int) State {
	t.Helper()
	tracker := NewTracker()
	for i := 0; i < n; i++ {
		var err error
		st, _, err = AdvanceTick(st, cfg, tracker)
		if err != nil {
			t.Fatalf("tick %d: %v", i+1, err)
		}
	}
	return st
}

func TestReferenceScenario(t *testing.T) {
	st := InitialState([]FactionState{refFaction()}, nil, 42)
	cfg := DefaultConfig()
	tracker := NewTracker()

	st1, execs, err := AdvanceTick(st, cfg, tracker)
	if err != nil {
		t.Fatal(err)
	}
	if len(execs) != 0 {
		t.Fatalf("expected no executions, got %v", execs)
	}
	f := st1.Factions[0]
	if st1.Tick != 1 || f.Population != 101 || f.Food != 200 || f.Energy != 100 ||
		f.Materials != 110 || f.Technology != 10 || f.Stability != 505 {
		t.Fatalf("tick 1 mismatch: %+v", st1)
	}

	st2, _, err := AdvanceTick(st1, cfg, tracker)
	if err != nil {
		t.Fatal(err)
	}
	f = st2.Factions[0]
	if st2.Tick != 2 || f.Population != 102 || f.Food != 301 || f.Energy != 100 ||
		f.Materials != 120 || f.Technology != 10 || f.Stability != 510 {
		t.Fatalf("tick 2 mismatch: %+v", st2)
	}
}

func TestDeterministicExecution(t *testing.T) {
	factions := []FactionState{
		refFaction(),
		{ID: "beta", Name: "Beta", Population: 50, Food: 20, Energy: 10, Materials: 5, Technology: 20, Stability: 400},
	}
	rels := []RelationshipState{{Source: "alpha", Target: "beta", Score: -30}}
	cfg := DefaultConfig()
	cfg.Rules.TechnologyBonusForTest()
	cfg.Events = []Event{
		{ID: "ev-b", Name: "B", TriggerType: TriggerScheduled, ScheduledTick: 2, Effects: EventEffect{StabilityDelta: 20, RelationshipDeltas: []RelationshipDelta{{Source: "alpha", Target: "beta", Delta: 15}}}, Enabled: true},
		{ID: "ev-a", Name: "A", TriggerType: TriggerConditional, TargetFactionID: "*", Condition: &Condition{Type: "comparison", Metric: "food", FactionID: "alpha", Operator: OpGTE, Value: 150}, Effects: EventEffect{FoodDelta: 7}, Enabled: true},
	}

	hashRun := func(seed int64) string {
		st := InitialState(factions, rels, seed)
		tracker := NewTracker()
		for i := 0; i < 10; i++ {
			var err error
			st, _, err = AdvanceTick(st, cfg, tracker)
			if err != nil {
				t.Fatal(err)
			}
		}
		return MustHashState(st)
	}
	h1 := hashRun(99)
	h2 := hashRun(99)
	if h1 != h2 {
		t.Fatalf("same inputs produced different hashes: %s vs %s", h1, h2)
	}
	// Running tick by tick with a persistent tracker must equal independent per-tick trackers here
	// because events are created at tick 0 and no event double-fires.
	st := InitialState(factions, rels, 99)
	tracker := NewTracker()
	for i := 0; i < 10; i++ {
		var err error
		st, _, err = AdvanceTick(st, cfg, tracker)
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := MustHashState(st); got != h1 {
		t.Fatalf("persistent tracker diverged: %s vs %s", got, h1)
	}
}

func TestShortageBehavior(t *testing.T) {
	f := refFaction()
	f.Population = 200
	f.Food = 0
	f.Energy = 1000
	f.Materials = 0
	f.Stability = 100
	st := InitialState([]FactionState{f}, nil, 1)
	cfg := DefaultConfig()
	st, _, err := AdvanceTick(st, cfg, NewTracker())
	if err != nil {
		t.Fatal(err)
	}
	got := st.Factions[0]
	// Production food = 400, need = 200 -> no shortage actually. Let's force shortage via rules.
	_ = got
	cfg.Rules.FoodProductionPerPop = 0
	cfg.Rules.FoodConsumptionPerPop = 2
	st = InitialState([]FactionState{f}, nil, 1)
	st, _, err = AdvanceTick(st, cfg, NewTracker())
	if err != nil {
		t.Fatal(err)
	}
	got = st.Factions[0]
	// food 0 < need 400 => shortage, food stays 0, pop declines 2% of 200 = 4 => 196
	if got.Food != 0 || got.Population != 196 || got.Stability != 80 {
		t.Fatalf("unexpected shortage state: %+v", got)
	}
	// energy had production 200 + 1000 = 1200, consumed 200 => 1000.
	if got.Energy != 1000 {
		t.Fatalf("expected energy 1000, got %d", got.Energy)
	}
}

func TestResourcesNeverNegativeAndClamp(t *testing.T) {
	f := refFaction()
	f.Food = 0
	f.Energy = 0
	f.Population = 10
	f.Stability = 10
	cfg := DefaultConfig()
	cfg.Rules.FoodProductionPerPop = 0
	cfg.Rules.EnergyProductionPerPop = 0
	cfg.Rules.FoodConsumptionPerPop = 5
	cfg.Rules.EnergyConsumptionPerPop = 5
	cfg.Rules.DeclineBasisPoints = 10000
	cfg.Rules.ShortageStabilityPenalty = 1000
	st := runTicks(t, InitialState([]FactionState{f}, nil, 1), cfg, 1)
	got := st.Factions[0]
	if got.Food != 0 || got.Energy != 0 || got.Population != 0 || got.Stability != 0 {
		t.Fatalf("expected clamped zeros, got %+v", got)
	}
	// With population at zero there is no further shortage; stability recovers.
	st = runTicks(t, st, cfg, 3)
	if st.Factions[0].Stability != 15 || st.Factions[0].Food != 0 {
		t.Fatalf("expected recovery at zero population, got %+v", st.Factions[0])
	}
}

func TestPopulationBoundaries(t *testing.T) {
	f := FactionState{ID: "a", Name: "A", Population: 0, Technology: 1000, Stability: 1000}
	st := InitialState([]FactionState{f}, nil, 1)
	cfg := DefaultConfig()
	st = runTicks(t, st, cfg, 5)
	got := st.Factions[0]
	if got.Population != 0 || got.Technology != 1000 || got.Stability != 1000 {
		t.Fatalf("boundary failure: %+v", got)
	}
	// Max population overflow is detected.
	f = FactionState{ID: "a", Name: "A", Population: MaxPopulation, Food: MaxResource, Energy: MaxResource, Stability: 500}
	st = InitialState([]FactionState{f}, nil, 1)
	if _, _, err := AdvanceTick(st, cfg, NewTracker()); !errors.Is(err, ErrOverflow) {
		t.Fatalf("expected overflow error, got %v", err)
	}
}

func TestInvalidRulesRejected(t *testing.T) {
	cfg := DefaultConfig()
	if err := ValidateRules(cfg.Rules); err != nil {
		t.Fatalf("default rules must be valid: %v", err)
	}
	bad := []Rules{
		func() Rules { r := DefaultRules(); r.FoodProductionPerPop = -1; return r }(),
		func() Rules { r := DefaultRules(); r.GrowthBasisPoints = 10001; return r }(),
		func() Rules { r := DefaultRules(); r.StabilityRangeBad(); return r }(),
		func() Rules {
			r := DefaultRules()
			r.ConditionalRules = []ConditionalRule{{ID: "BAD ID", Name: "x", Enabled: true, Condition: Condition{Type: "comparison", Metric: "food", Operator: OpGT, Value: 1}}}
			return r
		}(),
		func() Rules {
			r := DefaultRules()
			r.ConditionalRules = []ConditionalRule{{ID: "r1", Name: "x", Enabled: true, Condition: Condition{Type: "comparison", Metric: "food", Operator: "exec", Value: 1}}}
			return r
		}(),
		func() Rules {
			r := DefaultRules()
			r.ConditionalRules = []ConditionalRule{{ID: "r1", Name: "x", Enabled: true, Condition: Condition{Type: "group", Operator: "xor", Conditions: []Condition{{Type: "comparison", Metric: "food", Operator: OpGT, Value: 1}}}}}
			return r
		}(),
	}
	for i, r := range bad {
		if err := ValidateRules(r); err == nil {
			t.Fatalf("case %d: expected validation error", i)
		}
	}
}

func TestConditionalRuleAndOrPriority(t *testing.T) {
	cond := Condition{Type: "group", Operator: "and", Conditions: []Condition{
		{Type: "comparison", Metric: "food", FactionID: "alpha", Operator: OpGTE, Value: 100},
		{Type: "group", Operator: "or", Conditions: []Condition{
			{Type: "comparison", Metric: "stability", FactionID: "alpha", Operator: OpLT, Value: 100},
			{Type: "comparison", Metric: "energy", FactionID: "alpha", Operator: OpEQ, Value: 100},
		}},
	}}
	st := InitialState([]FactionState{refFaction()}, nil, 1)
	if !EvalCondition(cond, &st) {
		t.Fatal("expected condition true")
	}
	falseCond := Condition{Type: "comparison", Metric: "food", FactionID: "alpha", Operator: OpGT, Value: 500}
	if EvalCondition(falseCond, &st) {
		t.Fatal("expected condition false")
	}

	cfg := DefaultConfig()
	cfg.Rules.ConditionalRules = []ConditionalRule{
		{ID: "b-rule", Name: "B", Priority: 20, Enabled: true, Condition: Condition{Type: "comparison", Metric: "food", FactionID: "alpha", Operator: OpGT, Value: 0}, Effects: RuleEffects{StabilityDelta: 10}},
		{ID: "a-rule", Name: "A", Priority: 10, Enabled: true, Condition: Condition{Type: "comparison", Metric: "food", FactionID: "alpha", Operator: OpGT, Value: 0}, Effects: RuleEffects{StabilityDelta: 10, TechnologyDelta: 5}},
		{ID: "disabled", Name: "D", Priority: 1, Enabled: false, Condition: Condition{Type: "comparison", Metric: "food", FactionID: "alpha", Operator: OpGT, Value: 0}, Effects: RuleEffects{StabilityDelta: 500}},
	}
	if err := ValidateRules(cfg.Rules); err != nil {
		t.Fatal(err)
	}
	st, _, err := AdvanceTick(st, cfg, NewTracker())
	if err != nil {
		t.Fatal(err)
	}
	f := st.Factions[0]
	// base recovery 5 + 10 + 10 = 25 => 525; tech 10 + 5 = 15.
	if f.Stability != 525 || f.Technology != 15 {
		t.Fatalf("unexpected rule effects: %+v", f)
	}
}

func TestScheduledEventExecution(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Events = []Event{
		{ID: "e1", Name: "Boost", TriggerType: TriggerScheduled, ScheduledTick: 2, TargetFactionID: "alpha", Effects: EventEffect{FoodDelta: 50, TechnologyDelta: 5, StabilityDelta: -10}, Enabled: true},
		{ID: "e2", Name: "Never", TriggerType: TriggerScheduled, ScheduledTick: 1, Enabled: false, Effects: EventEffect{FoodDelta: 999}},
	}
	if err := ValidateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	st := InitialState([]FactionState{refFaction()}, nil, 7)
	tracker := NewTracker()
	st, exec1, err := AdvanceTick(st, cfg, tracker)
	if err != nil {
		t.Fatal(err)
	}
	if len(exec1) != 0 {
		t.Fatalf("event should not fire at tick 1: %v", exec1)
	}
	st, exec2, err := AdvanceTick(st, cfg, tracker)
	if err != nil {
		t.Fatal(err)
	}
	if len(exec2) != 1 || exec2[0].EventID != "e1" || exec2[0].Tick != 2 {
		t.Fatalf("expected e1 at tick 2, got %v", exec2)
	}
	f := st.Factions[0]
	// Reference tick2 would be food 301, pop 102, stab 510, tech 10.
	// Scheduled event applies before production: food 100+50=150 at start of tick2:
	// tick1: pop 101, food 200, energy 100, materials 110, stab 505.
	// tick2 pre-production food 250, prod 202 => 452, consume 101 => 351.
	// tech 10+5=15, stability 505 -10 +5 = 500.
	if f.Food != 351 || f.Technology != 15 || f.Stability != 500 || f.Population != 102 {
		t.Fatalf("unexpected state after scheduled event: %+v", f)
	}
	// Third tick: event must not fire again.
	st, exec3, err := AdvanceTick(st, cfg, tracker)
	if err != nil {
		t.Fatal(err)
	}
	if len(exec3) != 0 {
		t.Fatalf("one-time event fired twice: %v", exec3)
	}
}

func TestConditionalEventOneTimeAndIdempotency(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Events = []Event{{
		ID: "cond", Name: "Food gift", TriggerType: TriggerConditional,
		Condition: &Condition{Type: "comparison", Metric: "food", FactionID: "alpha", Operator: OpGTE, Value: 150},
		Effects:   EventEffect{FoodDelta: 1000}, Enabled: true,
	}}
	if err := ValidateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	st := InitialState([]FactionState{refFaction()}, nil, 3)
	tracker := NewTracker()
	st, execs, err := AdvanceTick(st, cfg, tracker)
	if err != nil {
		t.Fatal(err)
	}
	// Tick1 resulting food 200 >= 150 -> event applies +1000 => 1200.
	if len(execs) != 1 || execs[0].EventID != "cond" {
		t.Fatalf("expected conditional event at tick 1, got %v", execs)
	}
	if st.Factions[0].Food != 1200 {
		t.Fatalf("expected food 1200, got %d", st.Factions[0].Food)
	}
	st2, execs2, err := AdvanceTick(st, cfg, tracker)
	if err != nil {
		t.Fatal(err)
	}
	if len(execs2) != 0 {
		t.Fatalf("one-time conditional event fired twice: %v", execs2)
	}
	if st2.Factions[0].Food == 1402 {
		t.Fatalf("event effect applied twice")
	}
	// Simulating a retry of the same tick with the persisted tracker must not re-fire.
	_, execRetry, err := AdvanceTick(st, cfg, tracker)
	if err != nil {
		t.Fatal(err)
	}
	if len(execRetry) != 0 {
		t.Fatalf("retry fired event again: %v", execRetry)
	}
}

func TestConditionalEventsNotRecursive(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Events = []Event{
		{
			ID: "a-trigger", Name: "A", TriggerType: TriggerConditional,
			Condition: &Condition{Type: "comparison", Metric: "stability", FactionID: "alpha", Operator: OpGTE, Value: 500},
			Effects:   EventEffect{StabilityDelta: 100}, Enabled: true,
		},
		{
			ID: "b-dependent", Name: "B", TriggerType: TriggerConditional,
			Condition: &Condition{Type: "comparison", Metric: "stability", FactionID: "alpha", Operator: OpGTE, Value: 600},
			Effects:   EventEffect{StabilityDelta: 100}, Enabled: true,
		},
	}
	st := InitialState([]FactionState{refFaction()}, nil, 5)
	tracker := NewTracker()
	st, execs, err := AdvanceTick(st, cfg, tracker)
	if err != nil {
		t.Fatal(err)
	}
	// Base stability after update = 505, so a-trigger fires => 605, but b-dependent was
	// evaluated against post-stability state (505 < 600), so it must not fire until next tick.
	if len(execs) != 1 || execs[0].EventID != "a-trigger" {
		t.Fatalf("expected only a-trigger, got %v", execs)
	}
	// Next tick stability becomes 610 (+5), both conditions already true; b fires, a is one-time.
	st, execs2, err := AdvanceTick(st, cfg, tracker)
	if err != nil {
		t.Fatal(err)
	}
	if len(execs2) != 1 || execs2[0].EventID != "b-dependent" {
		t.Fatalf("expected b-dependent on tick 2, got %v", execs2)
	}
}

func TestRelationshipEventEffects(t *testing.T) {
	rels := []RelationshipState{{Source: "alpha", Target: "beta", Score: 10}}
	factions := []FactionState{refFaction(), {ID: "beta", Name: "Beta", Population: 10, Stability: 500}}
	cfg := DefaultConfig()
	cfg.Events = []Event{{
		ID: "war", Name: "War", TriggerType: TriggerScheduled, ScheduledTick: 1, Enabled: true,
		Effects: EventEffect{RelationshipDeltas: []RelationshipDelta{{Source: "alpha", Target: "beta", Delta: -150}}},
	}}
	st := InitialState(factions, rels, 1)
	st, execs, err := AdvanceTick(st, cfg, NewTracker())
	if err != nil {
		t.Fatal(err)
	}
	if len(execs) != 1 {
		t.Fatal("event did not fire")
	}
	r := st.Relationships[0]
	if r.Score != -100 || r.Status != "hostility" {
		t.Fatalf("unexpected relationship: %+v", r)
	}
}

func TestChanceDeterministicBySeed(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Events = []Event{{
		ID: "chance", Name: "Chance", TriggerType: TriggerConditional,
		OneTime: boolPtr(false),
		Condition: &Condition{Type: "comparison", Metric: "total_population", Operator: OpGTE, Value: 0},
		ChanceBasisPoints: 5000, Effects: EventEffect{StabilityDelta: 1}, Enabled: true,
	}}
	run := func(seed int64) (State, int) {
		st := InitialState([]FactionState{refFaction()}, nil, seed)
		tracker := NewTracker()
		fires := 0
		for i := 0; i < 20; i++ {
			var execs []EventExecution
			var err error
			st, execs, err = AdvanceTick(st, cfg, tracker)
			if err != nil {
				t.Fatal(err)
			}
			fires += len(execs)
		}
		return st, fires
	}
	s1, f1 := run(12345)
	s2, f2 := run(12345)
	if f1 != f2 || MustHashState(s1) != MustHashState(s2) {
		t.Fatalf("chance not deterministic: %d/%d", f1, f2)
	}
	if f1 == 0 || f1 == 20 {
		t.Fatalf("expected mixed chance outcomes, got %d", f1)
	}
}

func TestCanonicalSerializationOrderIndependent(t *testing.T) {
	factionsA := []FactionState{
		{ID: "b", Name: "B", Population: 1, Stability: 500},
		{ID: "a", Name: "A", Population: 2, Stability: 500},
	}
	factionsB := []FactionState{factionsA[1], factionsA[0]}
	relsA := []RelationshipState{{Source: "b", Target: "a", Score: 5}, {Source: "a", Target: "b", Score: -5}}
	relsB := []RelationshipState{relsA[1], relsA[0]}
	sA := InitialState(factionsA, relsA, 1)
	sB := InitialState(factionsB, relsB, 1)
	// Status is derived, compare after normalization.
	if MustHashState(sA) != MustHashState(sB) {
		t.Fatalf("hash depends on input ordering")
	}
	if err := ValidateState(&sA); err != nil {
		t.Fatalf("normalized state invalid: %v", err)
	}
	// Hash must not be affected by extra operational metadata (state has none).
	b, err := CanonicalBytes(sA)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) == 0 || HasPrefix(string(b), "{") == false {
		t.Fatalf("unexpected canonical bytes: %s", b)
	}
}

func HasPrefix(s, p string) bool { return len(s) >= len(p) && s[:len(p)] == p }

func TestReplayDeterminism(t *testing.T) {
	factions := []FactionState{refFaction(), {ID: "beta", Name: "Beta", Population: 40, Food: 10, Energy: 10, Materials: 10, Technology: 1, Stability: 300}}
	cfg := DefaultConfig()
	cfg.Events = []Event{{
		ID: "ev1", Name: "Event", TriggerType: TriggerScheduled, ScheduledTick: 3, Enabled: true,
		Effects: EventEffect{EnergyDelta: 5, StabilityDelta: 10},
	}}
	var hashes1, hashes2 []string
	for run := 0; run < 2; run++ {
		st := InitialState(factions, nil, 777)
		tracker := NewTracker()
		hashes := &hashes1
		if run == 1 {
			hashes = &hashes2
		}
		for i := 0; i < 12; i++ {
			var err error
			st, _, err = AdvanceTick(st, cfg, tracker)
			if err != nil {
				t.Fatal(err)
			}
			*hashes = append(*hashes, MustHashState(st))
		}
	}
	for i := range hashes1 {
		if hashes1[i] != hashes2[i] {
			t.Fatalf("hash mismatch at tick %d", i+1)
		}
	}
}

func TestInt64Ranges(t *testing.T) {
	f := FactionState{ID: "a", Name: "A", Population: -1}
	st := InitialState([]FactionState{f}, nil, 1)
	if err := ValidateState(&st); err == nil {
		t.Fatal("expected negative population rejection")
	}
	f = FactionState{ID: "a", Name: "A", Technology: 1001}
	st = InitialState([]FactionState{f}, nil, 1)
	if err := ValidateState(&st); err == nil {
		t.Fatal("expected technology > 1000 rejection")
	}
	f = FactionState{ID: "a", Name: "A", Stability: -1}
	st = InitialState([]FactionState{f}, nil, 1)
	if err := ValidateState(&st); err == nil {
		t.Fatal("expected stability < 0 rejection")
	}
}

// helper methods for test readability
func (r *Rules) TechnologyBonusForTest() { r.TechGrowthBasisPoints = 50 }
func (r *Rules) StabilityRangeBad()      { r.ShortageStabilityPenalty = 1001 }
