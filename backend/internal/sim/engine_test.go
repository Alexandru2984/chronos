package sim

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
)

func referenceFaction(key string) Faction {
	return Faction{
		Key: key, Name: key, Population: 100, Food: 100, Energy: 100, Materials: 100,
		Technology: 10, Stability: 500,
		ProductionModifiers: NeutralModifiers(), ConsumptionModifiers: NeutralModifiers(),
	}
}

func referenceDefinition() Definition {
	return Definition{Factions: []Faction{referenceFaction("alpha")}, Params: DefaultParams()}
}

func run(t *testing.T, cfg Config, state State, ticks int) (State, []Execution) {
	t.Helper()
	engine := NewEngine(cfg)
	var all []Execution
	for range ticks {
		next, executions, err := engine.Step(state)
		if err != nil {
			t.Fatal(err)
		}
		state, all = next, append(all, executions...)
	}
	return state, all
}

func active(events ...Event) []TimelineEvent {
	out := make([]TimelineEvent, len(events))
	for i, e := range events {
		if e.ChanceBp == 0 {
			e.ChanceBp = BasisPoints
		}
		out[i] = TimelineEvent{Event: e, ActiveFrom: 1}
	}
	return out
}

func checkFaction(t *testing.T, f FactionState, population, food, energy, materials, technology, stability int64) {
	t.Helper()
	got := [6]int64{f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability}
	want := [6]int64{population, food, energy, materials, technology, stability}
	if got != want {
		t.Fatalf("population/food/energy/materials/technology/stability = %v, want %v", got, want)
	}
}

// The reference scenario from the specification must match exactly.
func TestReferenceScenario(t *testing.T) {
	cfg := Config{Params: DefaultParams()}
	state := InitialState(referenceDefinition())

	one, _ := run(t, cfg, state, 1)
	checkFaction(t, one.Factions[0], 101, 200, 100, 110, 10, 505)
	two, _ := run(t, cfg, one, 1)
	checkFaction(t, two.Factions[0], 102, 301, 100, 120, 10, 510)
	if two.Tick != 2 {
		t.Fatalf("tick = %d", two.Tick)
	}
}

func TestStepDoesNotMutatePreviousState(t *testing.T) {
	state := InitialState(referenceDefinition())
	before, _, _ := state.Encode()
	run(t, Config{Params: DefaultParams()}, state, 5)
	after, _, _ := state.Encode()
	if string(before) != string(after) {
		t.Fatal("previous state was modified")
	}
}

func complexConfig() (Definition, Config) {
	def := Definition{
		Factions: []Faction{referenceFaction("zulu"), referenceFaction("alpha"), referenceFaction("mike")},
		Relationships: []Relationship{
			{Source: "zulu", Target: "alpha", Score: 60}, {Source: "alpha", Target: "mike", Score: -40},
		},
		Params: DefaultParams(),
	}
	def.Params.ProductionVarianceBp = 2000
	def.Params.CooperationBonusBp = 500
	def.Params.HostilityStabilityPenalty = 2
	cfg := Config{Seed: 42, Params: def.Params, Events: active(
		Event{ID: "b-storm", Name: "Storm", ChanceBp: 5000, Trigger: Trigger{Type: TriggerScheduled, Tick: 3},
			Effects: []Effect{{Type: "food", Faction: "*", Delta: -500}}},
		Event{ID: "a-boom", Name: "Boom", Trigger: Trigger{Type: TriggerConditional, Once: false,
			Condition: &Condition{Field: "materials", Faction: "alpha", Operator: "gt", Value: 130}},
			Effects: []Effect{{Type: "materials", Faction: "alpha", Delta: -30}}},
	)}
	return def, cfg
}

func TestDeterministicExecution(t *testing.T) {
	def, cfg := complexConfig()
	first, firstLog := run(t, cfg, InitialState(def), 60)
	// Reordered inputs must not change the outcome.
	slices.Reverse(def.Factions)
	slices.Reverse(def.Relationships)
	slices.Reverse(cfg.Events)
	second, secondLog := run(t, cfg, InitialState(def), 60)

	a, hashA, _ := first.Encode()
	b, hashB, _ := second.Encode()
	if string(a) != string(b) || hashA != hashB {
		t.Fatalf("states differ:\n%s\n%s", a, b)
	}
	x, _ := json.Marshal(firstLog)
	y, _ := json.Marshal(secondLog)
	if string(x) != string(y) {
		t.Fatal("event logs differ")
	}
	cfg.Seed = 43
	other, _ := run(t, cfg, InitialState(def), 60)
	if _, hash, _ := other.Encode(); hash == hashA {
		t.Fatal("seed has no influence although variance is enabled")
	}
}

func TestReplayFromIntermediateStateIsConsistent(t *testing.T) {
	def, cfg := complexConfig()
	full, _ := run(t, cfg, InitialState(def), 40)
	half, _ := run(t, cfg, InitialState(def), 20)
	data, _, _ := half.Encode()
	decoded, err := DecodeState(data)
	if err != nil {
		t.Fatal(err)
	}
	resumed, _ := run(t, cfg, decoded, 20)
	_, a, _ := full.Encode()
	_, b, _ := resumed.Encode()
	if a != b {
		t.Fatal("resuming from a serialized snapshot diverged")
	}
}

func TestCanonicalSerializationIsStable(t *testing.T) {
	data, hash, err := InitialState(referenceDefinition()).Encode()
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"v":1,"tick":0,"factions":[{"key":"alpha","population":100,"food":100,"energy":100,"materials":100,"technology":10,"stability":500,"productionModifiers":{"food":10000,"energy":10000,"materials":10000},"consumptionModifiers":{"food":10000,"energy":10000,"materials":10000}}],"relationships":[],"fired":[],"latched":[]}`
	if string(data) != want {
		t.Fatalf("canonical form changed:\n%s", data)
	}
	if hash != HashBytes([]byte(want)) || len(hash) != 64 {
		t.Fatalf("unexpected hash %s", hash)
	}
}

func TestShortageBehaviour(t *testing.T) {
	def := referenceDefinition()
	def.Factions[0].Population = 1000
	def.Factions[0].Energy = 0
	def.Params.EnergyProductionRate = 500
	state, _ := run(t, Config{Params: def.Params}, InitialState(def), 1)
	// Energy: 0 + 500 < 1000, so population falls 2 % and stability drops 20.
	checkFaction(t, state.Factions[0], 980, 1100, 0, 200, 10, 480)
}

func TestShortageBoundaryIsNotAShortage(t *testing.T) {
	def := referenceDefinition()
	def.Factions[0].Food = 0
	def.Params.FoodProductionRate = 1000
	state, _ := run(t, Config{Params: def.Params}, InitialState(def), 1)
	checkFaction(t, state.Factions[0], 101, 0, 100, 110, 10, 505)
}

func TestPopulationRounding(t *testing.T) {
	for _, tc := range []struct{ population, want int64 }{{99, 99}, {100, 101}, {199, 200}, {0, 0}} {
		def := referenceDefinition()
		def.Factions[0].Population = tc.population
		state, _ := run(t, Config{Params: def.Params}, InitialState(def), 1)
		if got := state.Factions[0].Population; got != tc.want {
			t.Errorf("population %d -> %d, want %d", tc.population, got, tc.want)
		}
	}
}

func TestNumericalBoundaries(t *testing.T) {
	def := referenceDefinition()
	f := &def.Factions[0]
	f.Population, f.Food, f.Energy, f.Materials, f.Stability = MaxQuantity, MaxQuantity, MaxQuantity, MaxQuantity, 1000
	f.ProductionModifiers = Modifiers{MaxModifierBp, MaxModifierBp, MaxModifierBp}
	def.Params.FoodProductionRate = MaxRate
	def.Params.PopulationGrowthBp = BasisPoints
	def.Params.TechnologyProductionBpPerLevel = 1000
	if err := ValidateDefinition(def); err != nil {
		t.Fatal(err)
	}
	state, _ := run(t, Config{Params: def.Params}, InitialState(def), 5)
	got := state.Factions[0]
	for _, value := range []int64{got.Population, got.Food, got.Energy, got.Materials} {
		if value < 0 || value > MaxQuantity {
			t.Fatalf("value out of range: %d", value)
		}
	}
	if got.Population != MaxQuantity || got.Stability != 1000 {
		t.Fatalf("expected saturation, got %+v", got)
	}
}

func TestCollapseNeverGoesNegative(t *testing.T) {
	def := referenceDefinition()
	def.Factions[0].Food = 0
	def.Factions[0].Stability = 30
	def.Params.FoodProductionRate = 0
	def.Params.ShortageDeclineBp = BasisPoints
	state, _ := run(t, Config{Params: def.Params}, InitialState(def), 3)
	got := state.Factions[0]
	if got.Population != 0 || got.Food != 0 || got.Stability < 0 {
		t.Fatalf("unexpected %+v", got)
	}
}

func TestScheduledEventsRunOnceInIDOrder(t *testing.T) {
	cfg := Config{Params: DefaultParams(), Events: active(
		Event{ID: "b", Name: "B", Trigger: Trigger{Type: TriggerScheduled, Tick: 2},
			Effects: []Effect{{Type: "technology", Faction: "alpha", Delta: -15}}},
		Event{ID: "a", Name: "A", Trigger: Trigger{Type: TriggerScheduled, Tick: 2},
			Effects: []Effect{{Type: "technology", Faction: "alpha", Delta: 5}}},
	)}
	state, log := run(t, cfg, InitialState(referenceDefinition()), 6)
	if len(log) != 2 || log[0].EventID != "a" || log[1].EventID != "b" || log[0].Tick != 2 {
		t.Fatalf("log = %+v", log)
	}
	// a: 10+5 = 15, then b: 15-15 = 0. The reverse order would give 5.
	if state.Factions[0].Technology != 0 {
		t.Fatalf("technology = %d", state.Factions[0].Technology)
	}
}

func TestScheduledEffectsApplyBeforeProduction(t *testing.T) {
	cfg := Config{Params: DefaultParams(), Events: active(
		Event{ID: "settlers", Name: "Settlers", Trigger: Trigger{Type: TriggerScheduled, Tick: 1},
			Effects: []Effect{{Type: "population", Faction: "*", Delta: 100}}},
	)}
	state, _ := run(t, cfg, InitialState(referenceDefinition()), 1)
	checkFaction(t, state.Factions[0], 202, 300, 100, 120, 10, 505)
}

func TestConditionalEventFiresOnceAndDoesNotRecurse(t *testing.T) {
	food := func(operator string, value int64) *Condition {
		return &Condition{Field: "food", Faction: "alpha", Operator: operator, Value: value}
	}
	cfg := Config{Params: DefaultParams(), Events: active(
		Event{ID: "a-gift", Name: "Gift", Trigger: Trigger{Type: TriggerConditional, Once: true, Condition: food("gte", 200)},
			Effects: []Effect{{Type: "food", Faction: "alpha", Delta: 10000}}},
		Event{ID: "b-feast", Name: "Feast", Trigger: Trigger{Type: TriggerConditional, Once: true, Condition: food("gt", 5000)},
			Effects: []Effect{{Type: "stability", Faction: "alpha", Delta: 100}}},
	)}
	one, log := run(t, cfg, InitialState(referenceDefinition()), 1)
	if len(log) != 1 || log[0].EventID != "a-gift" || one.Factions[0].Food != 10200 {
		t.Fatalf("tick 1: log=%+v food=%d", log, one.Factions[0].Food)
	}
	later, log := run(t, cfg, one, 5)
	if len(log) != 1 || log[0].EventID != "b-feast" || log[0].Tick != 2 {
		t.Fatalf("later log = %+v", log)
	}
	if !slices.Equal(later.Fired, []string{"a-gift", "b-feast"}) {
		t.Fatalf("fired = %v", later.Fired)
	}
}

func TestRepeatableEventFiresOnRisingEdge(t *testing.T) {
	cfg := Config{Params: DefaultParams(), Events: active(
		Event{ID: "drain", Name: "Drain", Trigger: Trigger{Type: TriggerConditional, Once: false,
			Condition: &Condition{Field: "materials", Faction: "alpha", Operator: "gte", Value: 130}},
			Effects: []Effect{{Type: "materials", Faction: "alpha", Delta: -30}}},
	)}
	_, log := run(t, cfg, InitialState(referenceDefinition()), 12)
	if len(log) < 2 {
		t.Fatalf("expected repeated executions, got %+v", log)
	}
	for i := 1; i < len(log); i++ {
		if log[i].Tick-log[i-1].Tick < 2 {
			t.Fatalf("fired on consecutive ticks: %+v", log)
		}
	}
}

func TestEventActivationWindow(t *testing.T) {
	event := active(Event{ID: "e", Name: "E", Trigger: Trigger{Type: TriggerScheduled, Tick: 2},
		Effects: []Effect{{Type: "technology", Faction: "alpha", Delta: 1}}})[0]
	retired := int64(1)
	for _, tc := range []struct {
		from int64
		to   *int64
		want int
	}{{1, nil, 1}, {3, nil, 0}, {1, &retired, 0}} {
		e := event
		e.ActiveFrom, e.RetiredAfter = tc.from, tc.to
		_, log := run(t, Config{Params: DefaultParams(), Events: []TimelineEvent{e}}, InitialState(referenceDefinition()), 3)
		if len(log) != tc.want {
			t.Errorf("from=%d: %d executions, want %d", tc.from, len(log), tc.want)
		}
	}
}

func TestRelationshipEffect(t *testing.T) {
	def := referenceDefinition()
	def.Factions = append(def.Factions, referenceFaction("beta"))
	cfg := Config{Params: def.Params, Events: active(Event{ID: "war", Name: "War",
		Trigger: Trigger{Type: TriggerScheduled, Tick: 1},
		Effects: []Effect{{Type: "relationship", Source: "beta", Target: "alpha", Delta: -150}}})}
	state, _ := run(t, cfg, InitialState(def), 1)
	want := Relationship{Source: "beta", Target: "alpha", Score: -100, Status: StatusHostile}
	if len(state.Relationships) != 1 || state.Relationships[0] != want {
		t.Fatalf("relationships = %+v", state.Relationships)
	}
}

func TestRulesApplyByPriorityAndCondition(t *testing.T) {
	rules := []Rule{
		{ID: "second", Name: "double", Priority: 10, Actions: []Action{{"materialsProductionRate", "multiply", 20000}}},
		{ID: "first", Name: "set", Priority: 1, Actions: []Action{{"materialsProductionRate", "set", 500}}},
		{ID: "never", Name: "never", Priority: 20,
			Condition: &Condition{And: []Condition{
				{Field: "population", Operator: "gt", Value: 1},
				{Or: []Condition{{Field: "tick", Operator: "eq", Value: 99}, {Field: "food", Operator: "ne", Value: 100}}},
			}},
			Actions: []Action{{"materialsProductionRate", "set", 0}}},
	}
	state, _ := run(t, Config{Params: DefaultParams(), Rules: rules}, InitialState(referenceDefinition()), 1)
	if got := state.Factions[0].Materials; got != 200 { // 100 + floor(100*1000/1000)
		t.Fatalf("materials = %d", got)
	}
}

func TestValidationRejectsInvalidInput(t *testing.T) {
	leaf := Condition{Field: "food", Operator: "gt", Value: 1}
	rule := func(mutate func(*Rule)) Definition {
		d := referenceDefinition()
		r := Rule{ID: "r", Name: "R", Actions: []Action{{"stabilityRecovery", "set", 1}}}
		mutate(&r)
		d.Rules = []Rule{r}
		return d
	}
	with := func(mutate func(*Definition)) Definition {
		d := referenceDefinition()
		mutate(&d)
		return d
	}
	cases := map[string]Definition{
		"bad operator":   rule(func(r *Rule) { c := leaf; c.Operator = "~="; r.Condition = &c }),
		"bad field":      rule(func(r *Rule) { c := leaf; c.Field = "gold"; r.Condition = &c }),
		"mixed group":    rule(func(r *Rule) { c := leaf; c.And = []Condition{leaf}; r.Condition = &c }),
		"bad parameter":  rule(func(r *Rule) { r.Actions[0].Parameter = "os.exit" }),
		"bad operation":  rule(func(r *Rule) { r.Actions[0].Operation = "eval" }),
		"value range":    rule(func(r *Rule) { r.Actions[0].Value = 5000 }),
		"no actions":     rule(func(r *Rule) { r.Actions = nil }),
		"unknown target": rule(func(r *Rule) { r.AppliesTo = "ghost" }),
		"negative pop":   with(func(d *Definition) { d.Factions[0].Population = -1 }),
		"technology":     with(func(d *Definition) { d.Factions[0].Technology = 1001 }),
		"stability":      with(func(d *Definition) { d.Factions[0].Stability = 1001 }),
		"duplicate key":  with(func(d *Definition) { d.Factions = append(d.Factions, d.Factions[0]) }),
		"score": with(func(d *Definition) {
			d.Factions = append(d.Factions, referenceFaction("beta"))
			d.Relationships = []Relationship{{Source: "alpha", Target: "beta", Score: 101}}
		}),
		"self relation": with(func(d *Definition) { d.Relationships = []Relationship{{Source: "alpha", Target: "alpha"}} }),
		"param range":   with(func(d *Definition) { d.Params.PopulationGrowthBp = 10001 }),
		"event effect": with(func(d *Definition) {
			d.Events = []Event{{ID: "e", Name: "E", ChanceBp: 10000, Trigger: Trigger{Type: TriggerScheduled, Tick: 1},
				Effects: []Effect{{Type: "gold", Faction: "alpha"}}}}
		}),
		"event without faction": with(func(d *Definition) {
			c := leaf
			d.Events = []Event{{ID: "e", Name: "E", ChanceBp: 10000, Trigger: Trigger{Type: TriggerConditional, Condition: &c},
				Effects: []Effect{{Type: "food", Faction: "alpha", Delta: 1}}}}
		}),
	}
	for name, def := range cases {
		var invalid ValidationError
		if err := ValidateDefinition(def); !errors.As(err, &invalid) {
			t.Errorf("%s: expected a validation error, got %v", name, err)
		}
	}
	if err := ValidateDefinition(referenceDefinition()); err != nil {
		t.Fatal(err)
	}
}

func TestDecodingRejectsUnknownFieldsAndAppliesDefaults(t *testing.T) {
	var def Definition
	if err := json.Unmarshal([]byte(`{"factions":[{"key":"a","name":"A","script":"rm"}]}`), &def); err == nil {
		t.Fatal("unknown field accepted")
	}
	def = Definition{}
	input := `{"factions":[{"key":"a","name":"A","productionModifiers":{"food":0}}],"params":{"stabilityRecovery":7}}`
	if err := json.Unmarshal([]byte(input), &def); err != nil {
		t.Fatal(err)
	}
	if def.Params.FoodProductionRate != 2000 || def.Params.StabilityRecovery != 7 {
		t.Fatalf("params = %+v", def.Params)
	}
	f := def.Factions[0]
	if f.ProductionModifiers != (Modifiers{Food: 0, Energy: 10000, Materials: 10000}) || f.ConsumptionModifiers != NeutralModifiers() {
		t.Fatalf("modifiers = %+v %+v", f.ProductionModifiers, f.ConsumptionModifiers)
	}
}
