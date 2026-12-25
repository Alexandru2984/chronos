package sim

import (
	"testing"
)

func refFaction() FactionState {
	return FactionState{ID: "f1", Population: 100, Food: 100, Energy: 100, Materials: 100,
		Technology: 10, Stability: 500, ProductionModifierBps: 10000, ConsumptionModifierBps: 10000}
}

func TestReferenceScenario(t *testing.T) {
	s0 := State{Tick: 0, Factions: []FactionState{refFaction()}}
	s1, _, err := Step(s0, DefaultRules(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	f := s1.Factions[0]
	if s1.Tick != 1 || f.Population != 101 || f.Food != 200 || f.Energy != 100 || f.Materials != 110 || f.Technology != 10 || f.Stability != 505 {
		t.Fatalf("tick1 mismatch: %+v tick=%d", f, s1.Tick)
	}
	s2, _, err := Step(s1, DefaultRules(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	f = s2.Factions[0]
	if s2.Tick != 2 || f.Population != 102 || f.Food != 301 || f.Energy != 100 || f.Materials != 120 || f.Technology != 10 || f.Stability != 510 {
		t.Fatalf("tick2 mismatch: %+v tick=%d", f, s2.Tick)
	}
}

func TestDeterminismAndHash(t *testing.T) {
	s0 := State{Tick: 0, Factions: []FactionState{refFaction(),
		{ID: "f2", Population: 50, Food: 10, Energy: 10, Materials: 5, Technology: 0, Stability: 100, ProductionModifierBps: 10000, ConsumptionModifierBps: 10000}},
		Relationships: []Relationship{{SourceFactionID: "f1", TargetFactionID: "f2", Score: 10}}}
	a, _ := Simulate(s0, DefaultRules(), nil, 50, nil)
	b, _ := Simulate(s0, DefaultRules(), nil, 50, nil)
	ha, _ := Hash(a)
	hb, _ := Hash(b)
	if ha != hb {
		t.Fatalf("nondeterministic hash %s vs %s", ha, hb)
	}
	// Faction order in input must not matter.
	shuffled := Clone(s0)
	shuffled.Factions[0], shuffled.Factions[1] = shuffled.Factions[1], shuffled.Factions[0]
	c, _ := Simulate(shuffled, DefaultRules(), nil, 50, nil)
	hc, _ := Hash(c)
	if hc != ha {
		t.Fatalf("input order affected hash %s vs %s", hc, ha)
	}
}

func TestShortage(t *testing.T) {
	f := refFaction()
	f.Food = 0
	f.Energy = 0
	s0 := State{Tick: 0, Factions: []FactionState{f}}
	s1, _, err := Step(s0, DefaultRules(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := s1.Factions[0]
	// prod food 200 cons 100 avail 200 no shortage on food (0+200>=100); energy prod100 cons100 avail100 no shortage.
	// Force real shortage: pop large, food prod < cons not possible with defaults; use custom rules.
	r := DefaultRules()
	r.FoodProductionPerPop = 0
	s2, _, err := Step(s0, r, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	got = s2.Factions[0]
	if got.Population != 98 { // 100 - floor(100*200/10000)=98
		t.Fatalf("expected decline to 98 got %d", got.Population)
	}
	if got.Stability != 480 {
		t.Fatalf("expected stability 480 got %d", got.Stability)
	}
	if got.Food != 0 {
		t.Fatalf("food must clamp at 0 got %d", got.Food)
	}
	_ = got
}

func TestBoundaries(t *testing.T) {
	f := refFaction()
	f.Population = 0
	f.Stability = 999
	s1, _, _ := Step(State{Tick: 0, Factions: []FactionState{f}}, DefaultRules(), nil, nil)
	if s1.Factions[0].Stability != 1000 {
		t.Fatalf("stability clamp failed: %d", s1.Factions[0].Stability)
	}
	f2 := refFaction()
	f2.Food = 50
	f2.Stability = 10
	r := DefaultRules()
	r.FoodProductionPerPop = 0
	s2, _, _ := Step(State{Tick: 0, Factions: []FactionState{f2}}, r, nil, nil)
	if s2.Factions[0].Stability != 0 {
		t.Fatalf("stability floor failed: %d", s2.Factions[0].Stability)
	}
	// Overflow saturation: huge population.
	big := refFaction()
	big.Population = 1 << 62
	big.Food = 1 << 62
	s3, _, err := Step(State{Tick: 0, Factions: []FactionState{big}}, DefaultRules(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s3.Factions[0].Food < 0 || s3.Factions[0].Population < 0 {
		t.Fatalf("overflow wrapped negative: %+v", s3.Factions[0])
	}
}

func TestInvalidRules(t *testing.T) {
	r := DefaultRules()
	r.MaterialsDivisor = 0
	if err := ValidateRules(r); err == nil {
		t.Fatal("expected error for divisor 0")
	}
	r = DefaultRules()
	r.ConditionalRules = []ConditionalRule{{ID: "x", Priority: 1,
		Predicate: Predicate{Logic: "XOR", Conditions: []Condition{{Field: "food", FactionID: "f1", Op: "gt", Value: 1}}}}}
	if err := ValidateRules(r); err == nil {
		t.Fatal("expected error for bad logic")
	}
	r = DefaultRules()
	r.ConditionalRules = []ConditionalRule{{ID: "x", Priority: 1,
		Predicate: Predicate{Logic: "AND", Conditions: []Condition{{Field: "bogus", FactionID: "f1", Op: "gt", Value: 1}}}}}
	if err := ValidateRules(r); err == nil {
		t.Fatal("expected error for bad field")
	}
	if err := ValidateEvent(Event{Name: "e", Kind: "bogus"}, nil); err == nil {
		t.Fatal("expected error for bad event kind")
	}
}

func TestScheduledEvent(t *testing.T) {
	s0 := State{Tick: 0, Factions: []FactionState{refFaction()}}
	ev := Event{ID: "e1", Name: "harvest", Kind: EventScheduled, Enabled: true,
		Trigger: EventTrigger{Tick: 1},
		Effects: []EventEffect{{Field: "food", FactionID: "f1", Delta: 50}}}
	s1, executed, err := Step(s0, DefaultRules(), []Event{ev}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(executed) != 1 || s1.Factions[0].Food != 250 { // 100+50 event, +200 prod, -100 cons
		t.Fatalf("scheduled event failed: executed=%v food=%d", executed, s1.Factions[0].Food)
	}
	// Idempotency: already executed set prevents refire on replay of same tick step.
	_, executed2, _ := Step(s0, DefaultRules(), []Event{ev}, map[string]bool{"e1": true})
	if len(executed2) != 0 {
		t.Fatalf("event refired despite alreadyExecuted")
	}
}

func TestConditionalEventOneTime(t *testing.T) {
	s0 := State{Tick: 0, Factions: []FactionState{refFaction()}}
	ev := Event{ID: "c1", Name: "crisis", Kind: EventConditional, Enabled: true,
		Trigger: EventTrigger{Predicate: Predicate{Logic: "AND", Conditions: []Condition{{Field: "food", FactionID: "f1", Op: "gte", Value: 150}}}},
		Effects: []EventEffect{{Field: "stability", FactionID: "f1", Delta: -100}}}
	done := map[string]bool{}
	s := s0
	for i := 0; i < 5; i++ {
		next, ex, err := Step(s, DefaultRules(), []Event{ev}, done)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range ex {
			done[id] = true
		}
		s = next
	}
	// Stability: +5/tick normally, -100 once when fired (tick1: food=200>=150 after prod; stab 505-100=405; then +5*4=425)
	if s.Factions[0].Stability != 425 {
		t.Fatalf("conditional one-time failed stability=%d", s.Factions[0].Stability)
	}
}

func TestConditionalRuleModifier(t *testing.T) {
	s0 := State{Tick: 0, Factions: []FactionState{refFaction()}}
	r := DefaultRules()
	r.ConditionalRules = []ConditionalRule{{ID: "r1", Priority: 1,
		Predicate: Predicate{Logic: "AND", Conditions: []Condition{{Field: "population", FactionID: "f1", Op: "gte", Value: 100}}},
		Effects:   []RateEffect{{Field: "food_production_per_pop", Delta: 1}}}}
	s1, _, err := Step(s0, r, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// food prod = 100*3=300; 100+300-100=300
	if s1.Factions[0].Food != 300 {
		t.Fatalf("conditional rule failed food=%d", s1.Factions[0].Food)
	}
}

func TestRelationshipEffect(t *testing.T) {
	s0 := State{Tick: 0, Factions: []FactionState{refFaction(),
		{ID: "f2", Population: 10, Food: 10, Energy: 10, Materials: 0, Technology: 0, Stability: 10, ProductionModifierBps: 10000, ConsumptionModifierBps: 10000}},
		Relationships: []Relationship{{SourceFactionID: "f1", TargetFactionID: "f2", Score: 90}}}
	ev := Event{ID: "e1", Name: "war", Kind: EventScheduled, Enabled: true, Trigger: EventTrigger{Tick: 1},
		Effects: []EventEffect{{Field: "relationship", FactionID: "f1", TargetFactionID: "f2", Delta: -200}}}
	s1, _, err := Step(s0, DefaultRules(), []Event{ev}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s1.Relationships[0].Score != -100 || s1.Relationships[0].Status != "hostile" {
		t.Fatalf("relationship clamp failed: %+v", s1.Relationships[0])
	}
}
