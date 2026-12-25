package simulation

import "testing"

func TestReferenceScenario(t *testing.T) {
	rules := DefaultRules()
	eng, err := NewEngine(rules)
	if err != nil { t.Fatal(err) }
	state := State{
		Tick: 0,
		Factions: []Faction{{Key: "alpha", Name: "Alpha", Population: 100, Food: 100, Energy: 100, Materials: 100, Technology: 10, Stability: 500}},
	}
	r1, err := eng.ApplyTick(state, nil)
	if err != nil { t.Fatal(err) }
	f1 := r1.State.Factions[0]
	if r1.State.Tick != 1 || f1.Population != 101 || f1.Food != 200 || f1.Energy != 100 || f1.Materials != 110 || f1.Technology != 10 || f1.Stability != 505 {
		t.Fatalf("tick1 mismatch: %+v", r1.State)
	}
	r2, err := eng.ApplyTick(r1.State, nil)
	if err != nil { t.Fatal(err) }
	f2 := r2.State.Factions[0]
	if r2.State.Tick != 2 || f2.Population != 102 || f2.Food != 301 || f2.Energy != 100 || f2.Materials != 120 || f2.Technology != 10 || f2.Stability != 510 {
		t.Fatalf("tick2 mismatch: %+v", r2.State)
	}
}

func TestDeterminismAndHash(t *testing.T) {
	rules := DefaultRules()
	eng, _ := NewEngine(rules)
	state := State{Tick: 0, Factions: []Faction{{Key: "a", Name: "A", Population: 100, Food: 100, Energy: 100, Materials: 0, Technology: 0, Stability: 500}, {Key: "b", Name: "B", Population: 50, Food: 80, Energy: 80, Materials: 10, Technology: 5, Stability: 400}}}
	var s1, s2 State = state, state
	for i := 0; i < 25; i++ {
		r, err := eng.ApplyTick(s1, nil)
		if err != nil { t.Fatal(err) }
		s1 = r.State
	}
	for i := 0; i < 25; i++ {
		r, err := eng.ApplyTick(s2, nil)
		if err != nil { t.Fatal(err) }
		s2 = r.State
	}
	h1, _ := s1.Hash()
	h2, _ := s2.Hash()
	if h1 != h2 { t.Fatalf("hash mismatch %s %s", h1, h2) }
}

func TestShortage(t *testing.T) {
	rules := DefaultRules()
	// Make production zero so available cannot satisfy consumption.
	rules.FoodProductionPerPop = 0
	rules.EnergyProductionPerPop = 0
	eng, _ := NewEngine(rules)
	state := State{Tick: 0, Factions: []Faction{{Key: "a", Name: "A", Population: 100, Food: 0, Energy: 0, Materials: 0, Technology: 0, Stability: 100}}}
	r, err := eng.ApplyTick(state, nil)
	if err != nil { t.Fatal(err) }
	f := r.State.Factions[0]
	if f.Population != 98 { t.Fatalf("expected pop 98 got %d", f.Population) }
	if f.Stability != 80 { t.Fatalf("expected stability 80 got %d", f.Stability) }
	if f.Food != 0 || f.Energy != 0 { t.Fatalf("resources should clamp to zero: %+v", f) }
}

func TestScheduledEvent(t *testing.T) {
	rules := DefaultRules()
	eng, _ := NewEngine(rules)
	state := State{Tick: 0, Factions: []Faction{{Key: "a", Name: "A", Population: 100, Food: 100, Energy: 100, Materials: 0, Technology: 0, Stability: 500}}}
	ev := Event{ID: "e1", Key: "grant", Name: "Grant", Kind: EventScheduled, TriggerTick: 1, Status: EventPending, Effects: []EffectOp{{TargetFaction: "a", FoodDelta: 50}}}
	r, err := eng.ApplyTick(state, []Event{ev})
	if err != nil { t.Fatal(err) }
	f := r.State.Factions[0]
	// food: 100 + 50 (event) + 200 production - 100 consumption = 250
	if f.Food != 250 { t.Fatalf("expected food 250 got %d", f.Food) }
	if len(r.ExecutedEvents) != 1 { t.Fatalf("expected 1 executed event") }
}

func TestConditionalEvent(t *testing.T) {
	rules := DefaultRules()
	eng, _ := NewEngine(rules)
	state := State{Tick: 0, Factions: []Faction{{Key: "a", Name: "A", Population: 100, Food: 100, Energy: 100, Materials: 0, Technology: 0, Stability: 10}}}
	// after tick stability becomes 15 (recovery) so condition < 20 true
	ev := Event{ID: "e2", Key: "aid", Name: "Aid", Kind: EventConditional, Status: EventPending, Condition: Condition{Op: "lt", Key: "a", Field: "stability", Value: 20}, Effects: []EffectOp{{TargetFaction: "a", FoodDelta: 10}}}
	r, err := eng.ApplyTick(state, []Event{ev})
	if err != nil { t.Fatal(err) }
	if len(r.ExecutedEvents) != 1 { t.Fatalf("expected conditional execution") }
	if r.State.Factions[0].Food != 210 { t.Fatalf("expected food 210 got %d", r.State.Factions[0].Food) }
}

func TestInvalidRuleRejected(t *testing.T) {
	rules := DefaultRules()
	rules.PopulationGrowthBP = -1
	if _, err := NewEngine(rules); err == nil {
		t.Fatalf("expected error")
	}
}
