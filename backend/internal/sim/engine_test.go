package sim

import (
	"encoding/json"
	"testing"
)

func testConfig(seed int64) *SimulationConfig {
	cfg := DefaultSimulationConfig(seed)
	cfg.Factions = []FactionConfig{{
		ID:          "f1",
		Name:        "Faction One",
		Description: "reference faction",
		InitialState: FactionState{
			Population: 100,
			Food:       100,
			Energy:     100,
			Materials:  100,
			Technology: 10,
			Stability:  500,
		},
	}}
	return &cfg
}

func TestReferenceScenarioExact(t *testing.T) {
	cfg := testConfig(42)
	st, err := NewState(cfg)
	if err != nil {
		t.Fatalf("NewState: %v", err)
	}
	st, execs, err := Step(1, cfg, st, nil)
	if err != nil {
		t.Fatalf("tick 1: %v", err)
	}
	if len(execs) != 0 {
		t.Fatalf("unexpected executions: %+v", execs)
	}
	got := st.Factions[0].State
	want := FactionState{Population: 101, Food: 200, Energy: 100, Materials: 110, Technology: 10, Stability: 505}
	if got != want {
		t.Fatalf("tick 1 state = %+v, want %+v", got, want)
	}
	st, _, err = Step(2, cfg, st, nil)
	if err != nil {
		t.Fatalf("tick 2: %v", err)
	}
	got = st.Factions[0].State
	want = FactionState{Population: 102, Food: 301, Energy: 100, Materials: 120, Technology: 10, Stability: 510}
	if got != want {
		t.Fatalf("tick 2 state = %+v, want %+v", got, want)
	}
}

func TestDeterministicExecution(t *testing.T) {
	cfg := testConfig(7)
	start, err := NewState(cfg)
	if err != nil {
		t.Fatal(err)
	}
	run := func() (*State, []Execution, string) {
		cur := start.Clone()
		var all []Execution
		for i := int64(1); i <= 250; i++ {
			next, execs, err := Step(i, cfg, cur, nil)
			if err != nil {
				t.Fatalf("tick %d: %v", i, err)
			}
			all = append(all, execs...)
			cur = next
		}
		h, err := HashCanonicalState(cfg, cur, all)
		if err != nil {
			t.Fatal(err)
		}
		return cur, all, h
	}
	s1, e1, h1 := run()
	s2, e2, h2 := run()
	if h1 != h2 {
		t.Fatalf("hashes differ: %s vs %s", h1, h2)
	}
	if !EqualStates(s1, s2) {
		t.Fatal("states differ")
	}
	if len(e1) != len(e2) {
		t.Fatal("execution counts differ")
	}
}

func TestShortageBehavior(t *testing.T) {
	cfg := DefaultSimulationConfig(1)
	cfg.Factions = []FactionConfig{{
		ID: "f1", Name: "Faction",
		InitialState: FactionState{Population: 100, Food: 0, Energy: 0, Materials: 0, Technology: 10, Stability: 500},
	}}
	st, _ := NewState(&cfg)
	next, _, err := Step(1, &cfg, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	fs := next.Factions[0].State
	// Production 200 food / 100 energy; consumption 100 each: no shortage.
	if fs.Population != 101 || fs.Stability != 505 || fs.Food != 100 || fs.Energy != 0 {
		t.Fatalf("unexpected state %+v", fs)
	}
	// Force a severe shortage: consumption above production.
	cfg.Rules.FoodConsumptionPerPopulation = 5
	cfg.Rules.EnergyConsumptionPerPopulation = 5
	st2, _ := NewState(&cfg)
	next2, _, err := Step(1, &cfg, st2, nil)
	if err != nil {
		t.Fatal(err)
	}
	fs2 := next2.Factions[0].State
	if fs2.Food != 0 || fs2.Energy != 0 {
		t.Fatalf("resources must be clamped at zero: %+v", fs2)
	}
	if fs2.Population != 98 { // floor(100*200/10000)=2 decline
		t.Fatalf("population = %d, want 98", fs2.Population)
	}
	if fs2.Stability != 480 {
		t.Fatalf("stability = %d, want 480", fs2.Stability)
	}
}

func TestClampAndOverflowSafety(t *testing.T) {
	cfg := DefaultSimulationConfig(1)
	cfg.Factions = []FactionConfig{{
		ID: "f1", Name: "Faction",
		InitialState: FactionState{Population: MaxResourceValue, Food: MaxResourceValue, Energy: MaxResourceValue, Materials: MaxResourceValue, Technology: 1000, Stability: 1000},
	}}
	st, _ := NewState(&cfg)
	next, _, err := Step(1, &cfg, st, nil)
	if err != nil {
		t.Fatalf("overflow must not error: %v", err)
	}
	fs := next.Factions[0].State
	if fs.Food < 0 || fs.Energy < 0 || fs.Materials < 0 || fs.Population < 0 {
		t.Fatalf("negative resource after saturation: %+v", fs)
	}
	if fs.Technology > MaxTechnologyStability || fs.Stability > MaxTechnologyStability {
		t.Fatalf("technology/stability exceeded bound: %+v", fs)
	}
}

func TestInvalidRuleRejection(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*SimulationConfig)
	}{
		{"bad schema", func(c *SimulationConfig) { c.SchemaVersion = 99 }},
		{"duplicate faction", func(c *SimulationConfig) { c.Factions = append(c.Factions, c.Factions[0]) }},
		{"bad technology", func(c *SimulationConfig) { c.Factions[0].InitialState.Technology = 1001 }},
		{"negative food", func(c *SimulationConfig) { c.Factions[0].InitialState.Food = -1 }},
		{"unknown modifier resource", func(c *SimulationConfig) {
			c.Factions[0].ProductionModifiers = map[string]int64{"gold": 100}
		}},
		{"negative growth", func(c *SimulationConfig) { c.Rules.PopulationGrowthBp = -1 }},
		{"zero divisor", func(c *SimulationConfig) { c.Rules.MaterialsProductionDivisor = 0 }},
		{"bad operator", func(c *SimulationConfig) {
			c.Rules.Conditional = []ConditionalRule{{ID: "r1", Name: "rule", Conditions: []Condition{{FactionID: "f1", Field: FieldFood, Operator: "≈", Value: 1}}, Effects: []Effect{{Kind: EffectStability, SourceFactionID: "f1", Amount: 1}}}}
		}},
		{"missing condition", func(c *SimulationConfig) {
			c.Rules.Conditional = []ConditionalRule{{ID: "r1", Name: "rule", Effects: []Effect{{Kind: EffectStability, SourceFactionID: "f1", Amount: 1}}}}
		}},
		{"job limit too large", func(c *SimulationConfig) { c.Settings.MaxTicksPerJob = MaxTicksPerJobLimit + 1 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := testConfig(1)
			tc.mut(cfg)
			if err := ValidateConfig(cfg); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}
}

func TestScheduledEvent(t *testing.T) {
	cfg := testConfig(1)
	ev := EventDefinition{
		ID: "e1", Name: "Harvest",
		Trigger: Trigger{Kind: TriggerScheduled, AtTick: 2},
		Effects: []Effect{
			{Kind: EffectResource, Resource: "food", SourceFactionID: "f1", Amount: 50},
			{Kind: EffectStability, SourceFactionID: "f1", Amount: -5},
		},
		Enabled: true,
	}
	if err := ValidateEvent(&ev, cfg); err != nil {
		t.Fatal(err)
	}
	cur, _ := NewState(cfg)
	var execs []Execution
	for i := int64(1); i <= 3; i++ {
		next, ex, err := Step(i, cfg, cur, []EventDefinition{ev})
		if err != nil {
			t.Fatal(err)
		}
		execs = append(execs, ex...)
		cur = next
	}
	if len(execs) != 1 || execs[0].Tick != 2 {
		t.Fatalf("executions = %+v", execs)
	}
	st := cur.Factions[0].State
	// Tick 3 applied the +50 food once. Base tick 3 would be food=403 before event.
	if st.Food != 453 {
		t.Fatalf("food = %d, want 453", st.Food)
	}
}

func TestConditionalEventOnceAndRepeat(t *testing.T) {
	cfg := testConfig(1)
	once := EventDefinition{
		ID: "once", Name: "Boom",
		Trigger: Trigger{Kind: TriggerConditional, Once: true, Conditions: []Condition{{FactionID: "f1", Field: FieldPopulation, Operator: OpGTE, Value: 101}}},
		Effects: []Effect{{Kind: EffectTechnology, SourceFactionID: "f1", Amount: 5}},
		Enabled: true,
	}
	repeat := once
	repeat.ID = "repeat"
	repeat.Trigger.Once = false
	repeat.Effects = []Effect{{Kind: EffectStability, SourceFactionID: "f1", Amount: 1}}
	cur, _ := NewState(cfg)
	executed := map[string]bool{}
	var execs []Execution
	for i := int64(1); i <= 4; i++ {
		pending := make([]EventDefinition, 0, 2)
		for _, ev := range []EventDefinition{once, repeat} {
			if ev.Trigger.Once && executed[ev.ID] {
				continue
			}
			pending = append(pending, ev)
		}
		next, ex, err := Step(i, cfg, cur, pending)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range ex {
			executed[e.EventID] = true
		}
		execs = append(execs, ex...)
		cur = next
	}
	counts := map[string]int{}
	for _, e := range execs {
		counts[e.EventID]++
	}
	if counts["once"] != 1 {
		t.Fatalf("one-time event fired %d times", counts["once"])
	}
	if counts["repeat"] != 4 {
		t.Fatalf("repeatable event fired %d times, want 4", counts["repeat"])
	}
}

func TestConditionalRulePriority(t *testing.T) {
	cfg := testConfig(1)
	low := ConditionalRule{
		ID: "low", Name: "low", Priority: 1,
		Conditions: []Condition{{FactionID: "f1", Field: FieldStability, Operator: OpGT, Value: 0}},
		Effects:    []Effect{{Kind: EffectStability, SourceFactionID: "f1", Amount: -100}},
	}
	high := ConditionalRule{
		ID: "high", Name: "high", Priority: 10,
		Conditions: []Condition{{FactionID: "f1", Field: FieldStability, Operator: OpLT, Value: 1000}},
		Effects:    []Effect{{Kind: EffectStability, SourceFactionID: "f1", Amount: 20}},
	}
	cfg.Rules.Conditional = []ConditionalRule{low, high}
	if err := ValidateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	cur, _ := NewState(cfg)
	next, _, err := Step(1, cfg, cur, nil)
	if err != nil {
		t.Fatal(err)
	}
	// High priority adds 20 first (stability 505 -> 525), then low subtracts
	// 100 because 525 > 0 (525 -> 425). Without priority ordering the result
	// would differ.
	if got := next.Factions[0].State.Stability; got != 425 {
		t.Fatalf("stability = %d, want 425", got)
	}
}

func TestReplayConsistency(t *testing.T) {
	cfg := testConfig(11)
	ev := EventDefinition{
		ID: "e1", Name: "Shock",
		Trigger: Trigger{Kind: TriggerScheduled, AtTick: 10},
		Effects: []Effect{{Kind: EffectResource, Resource: "energy", SourceFactionID: "f1", Amount: -200}},
		Enabled: true,
	}
	start, _ := NewState(cfg)
	final, execs, err := Replay(0, 60, cfg, start, []EventDefinition{ev})
	if err != nil {
		t.Fatal(err)
	}
	hashA, err := HashCanonicalState(cfg, final, execs)
	if err != nil {
		t.Fatal(err)
	}
	// Independent second replay from the same committed start.
	final2, execs2, err := Replay(0, 60, cfg, start, []EventDefinition{ev})
	if err != nil {
		t.Fatal(err)
	}
	hashB, _ := HashCanonicalState(cfg, final2, execs2)
	if hashA != hashB {
		t.Fatal("replay hashes differ")
	}
	if !EqualStates(final, final2) {
		t.Fatal("replay states differ")
	}
}

func TestRelationshipEffectsAndPredicates(t *testing.T) {
	cfg := testConfig(1)
	cfg.Factions = append(cfg.Factions, FactionConfig{
		ID: "f2", Name: "Faction Two",
		InitialState: FactionState{Population: 50, Food: 50, Energy: 50, Materials: 50, Technology: 5, Stability: 500},
	})
	cfg.Relationships = []RelationshipConfig{{ID: "r1", SourceID: "f1", TargetID: "f2", Score: 20}}
	if err := ValidateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	ev := EventDefinition{
		ID: "e1", Name: "Alliance",
		Trigger: Trigger{Kind: TriggerConditional, Once: true, Conditions: []Condition{{FactionID: "f1", TargetFactionID: "f2", Field: FieldRelationshipScore, Operator: OpLTE, Value: 20}}},
		Effects: []Effect{{Kind: EffectRelationship, SourceFactionID: "f1", TargetFactionID: "f2", ScoreDelta: 40}},
		Enabled: true,
	}
	cur, _ := NewState(cfg)
	next, execs, err := Step(1, cfg, cur, []EventDefinition{ev})
	if err != nil {
		t.Fatal(err)
	}
	if len(execs) != 1 {
		t.Fatalf("executions = %+v", execs)
	}
	score, ok := next.Relationship("f1", "f2")
	if !ok || score != 60 {
		t.Fatalf("score = %d, ok=%v, want 60", score, ok)
	}
}

func TestCanonicalSerializationStable(t *testing.T) {
	cfg := testConfig(3)
	st, _ := NewState(cfg)
	st2, _, _ := Step(1, cfg, st, nil)
	h1, err := HashCanonicalState(cfg, st2, nil)
	if err != nil {
		t.Fatal(err)
	}
	data, err := MarshalCanonicalState(cfg, st2, nil)
	if err != nil {
		t.Fatal(err)
	}
	var generic map[string]any
	if err := json.Unmarshal(data, &generic); err != nil {
		t.Fatal(err)
	}
	h2, _ := HashCanonicalState(cfg, st2, nil)
	if h1 != h2 {
		t.Fatal("hash not stable")
	}
	if generic["format"] != CanonicalFormat {
		t.Fatalf("unexpected format %v", generic["format"])
	}
}
