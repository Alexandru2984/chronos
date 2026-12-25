package sim

import (
	"encoding/json"
	"strings"
	"testing"
)

func referenceFaction() Faction {
	return Faction{
		ID: "sol", Name: "Solarian Collective",
		Population: 100, Food: 100, Energy: 100, Materials: 100,
		Technology: 10, Stability: 500,
	}
}

func referenceConfig() Config {
	return Config{Seed: 42, Rules: DefaultRules()}
}

func assertFaction(t *testing.T, s State, pop, food, energy, materials, tech, stability int64) {
	t.Helper()
	f := s.Factions[0]
	if f.Population != pop || f.Food != food || f.Energy != energy ||
		f.Materials != materials || f.Technology != tech || f.Stability != stability {
		t.Fatalf("got pop=%d food=%d energy=%d materials=%d tech=%d stab=%d; want %d %d %d %d %d %d",
			f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability,
			pop, food, energy, materials, tech, stability)
	}
}

func TestReferenceScenario(t *testing.T) {
	s := InitialState(42, []Faction{referenceFaction()}, nil)
	cfg := referenceConfig()
	s1, execs, err := Step(s, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(execs) != 0 {
		t.Fatalf("unexpected executions: %v", execs)
	}
	assertFaction(t, s1, 101, 200, 100, 110, 10, 505)
	s2, _, err := Step(s1, cfg)
	if err != nil {
		t.Fatal(err)
	}
	assertFaction(t, s2, 102, 301, 100, 120, 10, 510)
	// Input state must not be mutated.
	assertFaction(t, s, 100, 100, 100, 100, 10, 500)
}

func TestDeterministicExecutionAndHash(t *testing.T) {
	f := referenceFaction()
	other := Faction{ID: "alt", Name: "Alt", Population: 50, Food: 80, Energy: 90, Materials: 10, Technology: 30, Stability: 400}
	initial := InitialState(777, []Faction{f, other}, []Relationship{
		{SourceFactionID: "alt", TargetFactionID: "sol", Score: 20, Status: StatusCooperation},
	})
	cfg := Config{Seed: 777, Rules: DefaultRules(), Events: []Event{
		{ID: "b", Name: "Boom", Status: EventStatusPending, Trigger: EventTrigger{Type: TriggerScheduled, Tick: 3},
			Effects: []Effect{{TargetFactionID: "sol", Resource: "food", Delta: 50}}},
		{ID: "a", Name: "Aid", Status: EventStatusPending, Trigger: EventTrigger{Type: TriggerScheduled, Tick: 2},
			Effects: []Effect{{SourceFactionID: "alt", DestinationFactionID: "sol", Resource: "relationship", Delta: 15}}},
	}}
	// Reverse input ordering to prove canonicalization removes ordering dependence.
	shuffled := cloneState(initial)
	shuffled.Factions[0], shuffled.Factions[1] = shuffled.Factions[1], shuffled.Factions[0]
	cfg2 := cfg
	cfg2.Events = []Event{cfg.Events[1], cfg.Events[0]}

	a, err := Replay(initial, cfg, 8)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Replay(shuffled, cfg2, 8)
	if err != nil {
		t.Fatal(err)
	}
	ha, err := Hash(a)
	if err != nil {
		t.Fatal(err)
	}
	hb, err := Hash(b)
	if err != nil {
		t.Fatal(err)
	}
	if ha != hb || len(ha) != 64 {
		t.Fatalf("non-deterministic hash: %s vs %s", ha, hb)
	}
	canonical, err := CanonicalBytes(a)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(canonical), "timeline_id") || strings.Contains(string(canonical), "created_at") {
		t.Fatalf("canonical state contains operational metadata: %s", canonical)
	}
	var parsed map[string]any
	if err := json.Unmarshal(canonical, &parsed); err != nil {
		t.Fatal(err)
	}
}

func TestShortageBehaviorAndPopulationDecline(t *testing.T) {
	f := referenceFaction()
	f.Food = 0
	f.Energy = 1000
	f.Population = 1000
	s := InitialState(1, []Faction{f}, nil)
	// production: food 2000 >= consumption 1000 -> no food shortage; energy 1000 < 1000? equal -> no shortage.
	// Force energy shortage by setting zero production of energy.
	cfg := referenceConfig()
	cfg.Rules.EnergyProductionPerPopulation = 0
	s1, _, err := Step(s, cfg)
	if err != nil {
		t.Fatal(err)
	}
	// food: 0+2000-1000=1000; energy: 1000+0-1000=0; no shortage (equal).
	assertFaction(t, s1, 1010, 1000, 0, 200, 10, 505)
	s2, _, err := Step(s1, cfg)
	if err != nil {
		t.Fatal(err)
	}
	// energy available 0 < consumption 1010 -> shortage.
	// pop decline floor(1010*200/10000)=20 -> 990; stability 505-20=485;
	// food 1000+2020-1010=2010; energy clamped 0; materials += floor(1010/10)=101.
	assertFaction(t, s2, 990, 2010, 0, 301, 10, 485)
}

func TestResourceClampingAndBounds(t *testing.T) {
	f := referenceFaction()
	f.Population = MaxResource
	f.Food = MaxResource - 10
	f.Stability = 1000
	s := InitialState(2, []Faction{f}, nil)
	cfg := referenceConfig()
	cfg.Rules.FoodProductionPerPopulation = 100000
	cfg.Rules.FoodConsumptionPerPopulation = 0
	cfg.Rules.EnergyProductionPerPopulation = 100000
	cfg.Rules.EnergyConsumptionPerPopulation = 0
	s1, _, err := Step(s, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if s1.Factions[0].Food != MaxResource || s1.Factions[0].Stability != 1000 {
		t.Fatalf("clamping failed: %+v", s1.Factions[0])
	}
	f2 := referenceFaction()
	f2.Population = MaxResource
	f2.Food = 0
	s2 := InitialState(2, []Faction{f2}, nil)
	cfg2 := referenceConfig()
	cfg2.Rules.FoodProductionPerPopulation = 0
	cfg2.Rules.EnergyProductionPerPopulation = 0
	out, _, err := Step(s2, cfg2)
	if err != nil {
		t.Fatal(err)
	}
	if out.Factions[0].Population < 0 || out.Factions[0].Food < 0 || out.Factions[0].Energy < 0 {
		t.Fatalf("negative values or overflow: %+v", out.Factions[0])
	}
}

func TestInvalidRuleRejection(t *testing.T) {
	s := InitialState(1, []Faction{referenceFaction()}, nil)
	badRules := []Rules{
		func() Rules { r := DefaultRules(); r.PopulationGrowthBasisPoints = -1; return r }(),
		func() Rules { r := DefaultRules(); r.FoodProductionPerPopulation = 100001; return r }(),
		func() Rules {
			r := DefaultRules()
			r.ConditionalRules = []ConditionalRule{{
				ID: "r1", Name: "Bad", Priority: 0,
				Predicate: Predicate{Op: "XOR", Comparator: "gt", Field: "food", Value: 10},
			}}
			return r
		}(),
		func() Rules {
			r := DefaultRules()
			r.ConditionalRules = []ConditionalRule{{
				ID: "r1", Name: "Bad", Priority: 0,
				Predicate: Predicate{Comparator: "approx", Field: "food", Value: 10},
			}}
			return r
		}(),
	}
	for i, r := range badRules {
		if _, _, err := Step(s, Config{Seed: 1, Rules: r}); err == nil {
			t.Fatalf("bad rules[%d] accepted", i)
		}
	}
}

func TestScheduledEventExecution(t *testing.T) {
	s := InitialState(1, []Faction{referenceFaction()}, nil)
	cfg := referenceConfig()
	cfg.Events = []Event{{
		ID: "ev-1", Name: "Harvest", Status: EventStatusPending,
		Trigger: EventTrigger{Type: TriggerScheduled, Tick: 2},
		Effects: []Effect{{TargetFactionID: "sol", Resource: "food", Delta: 500}},
	}}
	s1, e1, err := Step(s, cfg)
	if err != nil || len(e1) != 0 {
		t.Fatalf("tick 1: %v %v", err, e1)
	}
	assertFaction(t, s1, 101, 200, 100, 110, 10, 505)
	s2, e2, err := Step(s1, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(e2) != 1 || e2[0].EventID != "ev-1" {
		t.Fatalf("expected ev-1 execution, got %v", e2)
	}
	// Food 200 + 202 + 500 - 101 = 801
	assertFaction(t, s2, 102, 801, 100, 120, 10, 510)
	if len(s2.ExecutedEventIDs) != 1 || s2.ExecutedEventIDs[0] != "ev-1" {
		t.Fatalf("executed marker missing: %v", s2.ExecutedEventIDs)
	}
}

func TestConditionalEventOnceAndNoRecursiveEvaluation(t *testing.T) {
	s := InitialState(1, []Faction{referenceFaction()}, nil)
	cfg := referenceConfig()
	pred := Predicate{Comparator: CmpGTE, Field: "stability", Value: 505}
	cfg.Events = []Event{
		{ID: "c-first", Name: "First", Status: EventStatusPending,
			Trigger: EventTrigger{Type: TriggerConditional, Predicate: &pred, Once: true},
			Effects: []Effect{{TargetFactionID: "sol", Resource: "stability", Delta: 100}}},
		{ID: "c-second", Name: "Second", Status: EventStatusPending,
			Trigger: EventTrigger{Type: TriggerConditional, Predicate: &pred, Once: true},
			Effects: []Effect{{TargetFactionID: "sol", Resource: "food", Delta: 25}}},
	}
	s1, e1, err := Step(s, cfg)
	if err != nil {
		t.Fatal(err)
	}
	// Both predicates evaluated against the post-stability state (505), one pass.
	if len(e1) != 2 || e1[0].EventID != "c-first" || e1[1].EventID != "c-second" {
		t.Fatalf("expected both conditional events in stable order: %v", e1)
	}
	if s1.Factions[0].Stability != 605 {
		t.Fatalf("expected stability 605, got %d", s1.Factions[0].Stability)
	}
	_, e2, err := Step(s1, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(e2) != 0 {
		t.Fatalf("one-time conditional events fired twice: %v", e2)
	}
}

func TestConditionalRulePriority(t *testing.T) {
	s := InitialState(1, []Faction{referenceFaction()}, nil)
	cfg := referenceConfig()
	p := Predicate{Comparator: CmpEQ, Field: "tick", Value: 1}
	cfg.Rules.ConditionalRules = []ConditionalRule{
		{ID: "high", Name: "High", Priority: 1, Predicate: p,
			Effects: []Effect{{TargetFactionID: "sol", Resource: "technology", Delta: 3}}},
		{ID: "low", Name: "Low", Priority: 10, Predicate: Predicate{Comparator: CmpGTE, Field: "technology", Value: 13},
			Effects: []Effect{{TargetFactionID: "sol", Resource: "materials", Delta: 7}}},
	}
	s1, e1, err := Step(s, cfg)
	if err != nil {
		t.Fatal(err)
	}
	// high executes first (priority 1), making technology 13; low sees the
	// resulting state of that tick in the same single pass.
	if len(e1) != 2 || e1[0].EventID != "high" || e1[1].EventID != "low" {
		t.Fatalf("unexpected conditional rule order: %v", e1)
	}
	if s1.Factions[0].Technology != 13 || s1.Factions[0].Materials != 117 {
		t.Fatalf("unexpected state: %+v", s1.Factions[0])
	}
}

func TestLogicalPredicates(t *testing.T) {
	s := InitialState(1, []Faction{referenceFaction()}, nil)
	and := Predicate{Op: OpAnd, Conditions: []Predicate{
		{Comparator: CmpGT, Field: "food", Value: 50},
		{Comparator: CmpLTE, Field: "stability", Value: 500},
	}}
	ok, err := EvalPredicate(and, s)
	if err != nil || !ok {
		t.Fatalf("AND should be true: %v %v", ok, err)
	}
	or := Predicate{Op: OpOr, Conditions: []Predicate{
		{Comparator: CmpLT, Field: "food", Value: 0},
		{Comparator: CmpNE, Field: "technology", Value: 10},
	}}
	ok, err = EvalPredicate(or, s)
	if err != nil || ok {
		t.Fatalf("OR should be false: %v %v", ok, err)
	}
}

func TestEventEffectRelationshipAndClamping(t *testing.T) {
	f1 := referenceFaction()
	f2 := Faction{ID: " other", Name: "Other", Population: 10, Food: 10, Energy: 10, Materials: 10}
	f2.ID = "other"
	s := InitialState(1, []Faction{f1, f2}, []Relationship{
		{SourceFactionID: "sol", TargetFactionID: "other", Score: 90, Status: StatusCooperation},
	})
	cfg := referenceConfig()
	cfg.Events = []Event{{
		ID: "diplo", Name: "War", Status: EventStatusPending,
		Trigger: EventTrigger{Type: TriggerScheduled, Tick: 1},
		Effects: []Effect{
			{SourceFactionID: "sol", DestinationFactionID: "other", Resource: "relationship", Delta: -500},
			{TargetFactionID: "sol", Resource: "technology", Delta: 5000},
		},
	}}
	s1, _, err := Step(s, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if s1.Relationships[0].Score != -100 || s1.Relationships[0].Status != StatusHostility {
		t.Fatalf("relationship not clamped/flipped: %+v", s1.Relationships[0])
	}
	if s1.Factions[1].Technology != 1000 {
		t.Fatalf("technology not clamped: %d", s1.Factions[1].Technology)
	}
}

func TestHashExcludesOperationalMetadata(t *testing.T) {
	s := referenceFaction()
	st := InitialState(42, []Faction{s}, nil)
	h1, err := Hash(st)
	if err != nil {
		t.Fatal(err)
	}
	// Operational seed does not affect canonical state hash (only RNGState does).
	st2 := InitialState(999, []Faction{referenceFaction()}, nil)
	st2.RNGState = st.RNGState
	h2, err := Hash(st2)
	if err != nil {
		t.Fatal(err)
	}
	if h1 != h2 {
		t.Fatalf("hash depends on seed field only via rng_state: %s vs %s", h1, h2)
	}
}
