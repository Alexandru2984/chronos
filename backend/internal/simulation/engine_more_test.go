package simulation

import (
	"encoding/json"
	"testing"
)

func TestInvalidRuleRejection(t *testing.T) {
	r := DefaultRules()
	r.MaterialsProdDivPop = 0
	if err := r.Validate(); err == nil {
		t.Fatal("expected error for zero materials_prod_div_pop")
	}
	r2 := DefaultRules()
	r2.PopGrowthBp = -1
	if err := r2.Validate(); err == nil {
		t.Fatal("expected error for negative growth")
	}
}

func TestScheduledEventExecution(t *testing.T) {
	eng := NewEngine()
	state := State{Tick: 0, Factions: []Faction{{ID:"f1",Name:"A",Population:100,Food:100,Energy:100,Materials:100,Technology:10,Stability:500}}}
	rules := DefaultRules()
	events := []Event{{ID:"e1", Name:"grant food", Kind:EventScheduled, Tick:1, Effects: []Effect{{TargetFactionID:"f1", Op:"add", Field:"food", Amount:50}}, Status:EventPending, OneTime:true}}
	res, next, err := eng.Step(state, rules, events)
	if err != nil { t.Fatal(err) }
	if res.State.Factions[0].Food != 250 { // 100 + 50 (event) + 200 prod - 100 cons = 250
		t.Fatalf("expected food 250 got %d", res.State.Factions[0].Food)
	}
	if len(res.ExecutedEvents) != 1 || res.ExecutedEvents[0] != "e1" { t.Fatalf("expected e1 executed: %+v", res.ExecutedEvents) }
	if next[0].Status != EventExecuted { t.Fatalf("event should be executed") }
	// next tick should not re-execute
	res2, _, err := eng.Step(res.State, rules, next)
	if err != nil { t.Fatal(err) }
	// tick 2 baseline from tick1 state would be: food 250 + 202 prod - 101 cons = 351
	if res2.State.Factions[0].Food != 351 { t.Fatalf("scheduled event re-executed? food=%d", res2.State.Factions[0].Food) }
}

func TestConditionalEventExecution(t *testing.T) {
	eng := NewEngine()
	state := State{Tick: 0, Factions: []Faction{{ID:"f1",Name:"A",Population:100,Food:100,Energy:100,Materials:100,Technology:10,Stability:500}}}
	rules := DefaultRules()
	events := []Event{{ID:"c1", Name:"low stability bonus", Kind:EventConditional, Condition:&Condition{Op:"lt", Field:"stability", TargetFactionID:"f1", Value:600}, Effects: []Effect{{TargetFactionID:"f1", Op:"add", Field:"technology", Amount:5}}, Status:EventPending, OneTime:true}}
	res, next, err := eng.Step(state, rules, events)
	if err != nil { t.Fatal(err) }
	// stability becomes 505 after tick, condition evaluated after stability update => 505 < 600 true
	if res.State.Factions[0].Technology != 15 { t.Fatalf("expected tech 15 got %d", res.State.Factions[0].Technology) }
	if next[0].Status != EventExecuted { t.Fatal("conditional event should be executed") }
	// should not execute again
	res2, _, err := eng.Step(res.State, rules, next)
	if err != nil { t.Fatal(err) }
	if res2.State.Factions[0].Technology != 15 { t.Fatalf("conditional event executed twice, tech=%d", res2.State.Factions[0].Technology) }
}

func TestEventIdempotency(t *testing.T) {
	eng := NewEngine()
	state := State{Tick: 0, Factions: []Faction{{ID:"f1",Name:"A",Population:100,Food:100,Energy:100,Materials:100,Technology:10,Stability:500}}}
	rules := DefaultRules()
	events := []Event{{ID:"e1", Name:"once", Kind:EventScheduled, Tick:1, Effects: []Effect{{TargetFactionID:"f1", Op:"add", Field:"materials", Amount:1000}}, Status:EventPending, OneTime:true}}
	res1, evs1, _ := eng.Step(state, rules, events)
	res2, _, _ := eng.Step(res1.State, rules, evs1)
	// second step should not add 1000 again
	if res2.State.Factions[0].Materials != res1.State.Factions[0].Materials+10 { // +10 from production (pop 101/10=floor 10)
		// wait tick2: pop was 101, materials after tick1 = 100+1000+10=1110, then tick2 adds floor(101/10)=10 => 1120
	}
	// easier: ensure materials difference is only production
	expected := res1.State.Factions[0].Materials + (res1.State.Factions[0].Population / 10)
	if res2.State.Factions[0].Materials != expected {
		t.Fatalf("idempotency failed: got %d expected %d", res2.State.Factions[0].Materials, expected)
	}
}

func TestReplayConsistency(t *testing.T) {
	eng := NewEngine()
	initial := State{Tick:0, Factions: []Faction{{ID:"f1",Name:"A",Population:100,Food:100,Energy:100,Materials:100,Technology:10,Stability:500}}}
	rules := DefaultRules()
	events := []Event{{ID:"e1",Name:"boom",Kind:EventScheduled,Tick:3,Effects:[]Effect{{TargetFactionID:"f1",Op:"sub",Field:"food",Amount:50}},Status:EventPending,OneTime:true}}
	run := func() []string {
		s := initial.Clone()
		evs := append([]Event(nil), events...)
		hashes := []string{}
		for i:=0;i<5;i++{
			res,next,err := eng.Step(s,rules,evs)
			if err!=nil { t.Fatal(err) }
			h,_ := res.State.Hash()
			hashes = append(hashes,h)
			s=res.State; evs=next
		}
		return hashes
	}
	a := run(); b := run()
	for i := range a { if a[i]!=b[i] { t.Fatalf("replay mismatch at %d: %s vs %s", i,a[i],b[i]) } }
}

func TestBranchIsolation(t *testing.T) {
	eng := NewEngine()
	parent := State{Tick:0, Factions: []Faction{{ID:"f1",Name:"A",Population:100,Food:100,Energy:100,Materials:100,Technology:10,Stability:500}}}
	rules := DefaultRules()
	// advance parent to tick 2
	r1,_,_ := eng.Step(parent, rules, nil)
	r2,_,_ := eng.Step(r1.State, rules, nil)
	// fork at tick 1 state
	child := r1.State.Clone()
	// mutate child by simulating with different rules
	childRules := rules
	childRules.FoodProdPerPop = 10
	c1,_,_ := eng.Step(child, childRules, nil)
	// parent tick 2 must remain unchanged
	if r2.State.Factions[0].Food != 301 { t.Fatalf("parent mutated: %d", r2.State.Factions[0].Food) }
	if c1.State.Factions[0].Food == r2.State.Factions[0].Food { t.Fatalf("child should diverge") }
	// ensure parent hash unchanged
	hParent, _ := r2.State.Hash()
	// recompute parent from scratch
	p1,_,_ := eng.Step(parent,rules,nil)
	p2,_,_ := eng.Step(p1.State,rules,nil)
	hParent2,_ := p2.State.Hash()
	if hParent!=hParent2 { t.Fatal("parent hash changed") }
}

func TestNumericalBounds(t *testing.T) {
	eng := NewEngine()
	state := State{Tick:0, Factions: []Faction{{ID:"f1",Name:"A",Population:0,Food:0,Energy:0,Materials:0,Technology:0,Stability:0}}}
	rules := DefaultRules()
	res,_,err := eng.Step(state,rules,nil)
	if err != nil { t.Fatal(err) }
	f := res.State.Factions[0]
	if f.Population < 0 || f.Food < 0 || f.Energy < 0 || f.Materials < 0 { t.Fatalf("negative values: %+v", f) }
	if f.Stability < 0 || f.Stability > 1000 { t.Fatalf("stability out of range: %d", f.Stability) }
}

func TestStateHashExcludesNonDeterministic(t *testing.T) {
	s := State{Tick:5, Factions: []Faction{{ID:"f1",Name:"A",Population:10,Food:20,Energy:30,Materials:40,Technology:1,Stability:2}}}
	h1,_ := s.Hash()
	// same logical state
	s2 := State{Tick:5, Factions: []Faction{{ID:"f1",Name:"A",Population:10,Food:20,Energy:30,Materials:40,Technology:1,Stability:2}}}
	h2,_ := s2.Hash()
	if h1!=h2 { t.Fatal("hash should match") }
	// different order should still match because canonical sorts
	s3 := State{Tick:5, Factions: []Faction{{ID:"b",Name:"B",Population:1,Food:1,Energy:1,Materials:1,Technology:1,Stability:1},{ID:"a",Name:"A",Population:10,Food:20,Energy:30,Materials:40,Technology:1,Stability:2}}}
	s4 := State{Tick:5, Factions: []Faction{{ID:"a",Name:"A",Population:10,Food:20,Energy:30,Materials:40,Technology:1,Stability:2},{ID:"b",Name:"B",Population:1,Food:1,Energy:1,Materials:1,Technology:1,Stability:1}}}
	h3,_ := s3.Hash(); h4,_ := s4.Hash()
	if h3!=h4 { t.Fatal("canonical hash should be order independent") }
	_ = json.RawMessage{}
}
