package simulation

import "testing"

func TestReferenceScenario(t *testing.T) {
	st := State{Tick: 0, Factions: []FactionState{{ID: "f1", Name: "F", Population: 100, Food: 100, Energy: 100, Materials: 100, Technology: 10, Stability: 500}}, Relationships: []RelationshipState{}}
	rules := DefaultRules()
	ns, _, err := Tick(st, rules, nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	f := ns.Factions[0]
	if f.Population != 101 || f.Food != 200 || f.Energy != 100 || f.Materials != 110 || f.Technology != 10 || f.Stability != 505 {
		t.Fatalf("tick1: %+v", f)
	}
	ns2, _, _ := Tick(ns, rules, nil, 2)
	f2 := ns2.Factions[0]
	if f2.Population != 102 || f2.Food != 301 || f2.Energy != 100 || f2.Materials != 120 || f2.Technology != 10 || f2.Stability != 510 {
		t.Fatalf("tick2: %+v", f2)
	}
}

func TestDeterminism(t *testing.T) {
	st := State{Tick: 0, Factions: []FactionState{{ID: "f1", Population: 100, Food: 100, Energy: 100, Materials: 100, Technology: 10, Stability: 500}}}
	rules := DefaultRules()
	a, _, _ := Tick(st, rules, nil, 1)
	b, _, _ := Tick(st, rules, nil, 1)
	ha, _ := StateHash(a)
	hb, _ := StateHash(b)
	if ha != hb {
		t.Fatal("non-deterministic")
	}
}

func TestShortage(t *testing.T) {
	st := State{Tick: 0, Factions: []FactionState{{ID: "f1", Population: 100, Food: 0, Energy: 0, Materials: 0, Technology: 0, Stability: 500}}}
	rules := DefaultRules()
	rules.FoodProdPerPop = 0
	rules.EnergyProdPerPop = 0
	ns, _, _ := Tick(st, rules, nil, 1)
	f := ns.Factions[0]
	if f.Population >= 100 {
		t.Fatalf("expected decline, got %d", f.Population)
	}
	if f.Food != 0 {
		t.Fatalf("food neg? %d", f.Food)
	}
}

func TestRuleValidation(t *testing.T) {
	r := DefaultRules()
	r.MaterialsProdDiv = 0
	if err := r.Validate(); err == nil {
		t.Fatal("expected error")
	}
	r2 := DefaultRules()
	r2.GrowthBasisPoints = -1
	if err := r2.Validate(); err == nil {
		t.Fatal("expected error")
	}
}

func TestScheduledEvent(t *testing.T) {
	st := State{Tick: 0, Factions: []FactionState{{ID: "f1", Population: 100, Food: 100, Energy: 100, Materials: 100, Technology: 10, Stability: 500}}}
	rules := DefaultRules()
	ev := SimEvent{ID: "e1", TriggerType: "scheduled", TriggerConfig: map[string]any{"tick": float64(1)}, EffectConfig: map[string]any{"food_delta": float64(50)}, OneTime: true}
	ns, exec, err := Tick(st, rules, []SimEvent{ev}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(exec) != 1 {
		t.Fatalf("expected 1 exec, got %d", len(exec))
	}
	if ns.Factions[0].Food <= 100 {
		t.Fatalf("food not increased: %d", ns.Factions[0].Food)
	}
	// idempotency: second tick should not re-execute
	ev.Executed = true
	ns2, exec2, _ := Tick(ns, rules, []SimEvent{ev}, 2)
	_ = ns2
	if len(exec2) != 0 {
		t.Fatalf("expected 0 exec, got %d", len(exec2))
	}
}

func TestConditionalEvent(t *testing.T) {
	st := State{Tick: 0, Factions: []FactionState{{ID: "f1", Population: 100, Food: 100, Energy: 100, Materials: 100, Technology: 10, Stability: 500}}}
	rules := DefaultRules()
	ev := SimEvent{ID: "c1", TriggerType: "conditional", TriggerConfig: map[string]any{"predicate": map[string]any{"field": "population", "operator": ">=", "value": float64(100)}}, EffectConfig: map[string]any{"stability_delta": float64(10)}, OneTime: true}
	ns, exec, err := Tick(st, rules, []SimEvent{ev}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(exec) != 1 {
		t.Fatalf("expected exec, got %d", len(exec))
	}
	if ns.Factions[0].Stability <= 505 {
		t.Fatalf("stability not boosted: %d", ns.Factions[0].Stability)
	}
}

func TestCanonicalNoNaN(t *testing.T) {
	// comparison zero denom handled in frontend; here just hash
	st := State{Tick: 0, Factions: []FactionState{{ID: "f1", Population: 0, Food: 0, Energy: 0, Materials: 0, Technology: 0, Stability: 0}}}
	h, _ := StateHash(st)
	if h == "" {
		t.Fatal("empty hash")
	}
}
