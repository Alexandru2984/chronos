package simulation

import "testing"

func TestReferenceScenario(t *testing.T) {
	eng := NewEngine()
	state := State{
		Tick: 0,
		Factions: []Faction{
			{
				ID:         "f1",
				Name:       "Alpha",
				Population: 100,
				Food:       100,
				Energy:     100,
				Materials:  100,
				Technology: 10,
				Stability:  500,
			},
		},
	}
	rules := DefaultRules()

	// Tick 1
	res1, _, err := eng.Step(state, rules, nil)
	if err != nil {
		t.Fatalf("step 1: %v", err)
	}
	f1 := res1.State.Factions[0]
	if f1.Population != 101 || f1.Food != 200 || f1.Energy != 100 || f1.Materials != 110 || f1.Technology != 10 || f1.Stability != 505 {
		t.Fatalf("tick 1 mismatch: %+v", f1)
	}

	// Tick 2
	res2, _, err := eng.Step(res1.State, rules, nil)
	if err != nil {
		t.Fatalf("step 2: %v", err)
	}
	f2 := res2.State.Factions[0]
	if f2.Population != 102 || f2.Food != 301 || f2.Energy != 100 || f2.Materials != 120 || f2.Technology != 10 || f2.Stability != 510 {
		t.Fatalf("tick 2 mismatch: %+v", f2)
	}
}

func TestDeterminism(t *testing.T) {
	eng := NewEngine()
	base := State{Tick: 0, Factions: []Faction{{ID: "a", Name: "A", Population: 100, Food: 100, Energy: 100, Materials: 50, Technology: 10, Stability: 500}, {ID: "b", Name: "B", Population: 50, Food: 20, Energy: 20, Materials: 10, Technology: 5, Stability: 400}}}
	rules := DefaultRules()
	run := func() (string, State) {
		s := base.Clone()
		var evs []Event
		for i := 0; i < 20; i++ {
			res, nextEvs, err := eng.Step(s, rules, evs)
			if err != nil { t.Fatal(err) }
			s = res.State
			evs = nextEvs
		}
		h, _ := s.Hash()
		return h, s
	}
	h1, s1 := run()
	h2, s2 := run()
	if h1 != h2 {
		t.Fatalf("hash mismatch %s vs %s", h1, h2)
	}
	b1,_ := s1.Hash(); b2,_ := s2.Hash()
	if b1 != b2 { t.Fatal("state hash mismatch") }
}

func TestShortage(t *testing.T) {
	eng := NewEngine()
	state := State{Tick: 0, Factions: []Faction{{ID: "f1", Name: "A", Population: 100, Food: 0, Energy: 0, Materials: 0, Technology: 0, Stability: 500}}}
	rules := DefaultRules()
	res, _, err := eng.Step(state, rules, nil)
	if err != nil { t.Fatal(err) }
	f := res.State.Factions[0]
	// food: 0 + 200 prod = 200, cons 100 => 100, no food shortage
	// energy: 0 + 100 prod = 100, cons 100 => 0, no shortage (available == cons)
	// so no shortage
	if f.Food != 100 { t.Fatalf("expected food 100 got %d", f.Food) }
	if f.Energy != 0 { t.Fatalf("expected energy 0 got %d", f.Energy) }
	if f.Population != 101 { t.Fatalf("expected pop 101 got %d", f.Population) }
	if f.Stability != 505 { t.Fatalf("expected stability 505 got %d", f.Stability) }
}

func TestActualShortageDecline(t *testing.T) {
	eng := NewEngine()
	// energy production 0, so shortage
	state := State{Tick: 0, Factions: []Faction{{ID: "f1", Name: "A", Population: 100, Food: 1000, Energy: 0, Materials: 0, Technology: 0, Stability: 500}}}
	rules := DefaultRules()
	rules.EnergyProdPerPop = 0 // no energy production
	res, _, err := eng.Step(state, rules, nil)
	if err != nil { t.Fatal(err) }
	f := res.State.Factions[0]
	if f.Population != 98 { t.Fatalf("expected pop 98 got %d", f.Population) }
	if f.Stability != 480 { t.Fatalf("expected stability 480 got %d", f.Stability) }
	if f.Energy != 0 { t.Fatalf("energy should clamp to 0 got %d", f.Energy) }
}
