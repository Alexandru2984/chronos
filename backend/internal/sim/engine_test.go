package sim

import (
	"math"
	"testing"
)

func referenceState() State {
	return State{
		Tick:     0,
		Seed:     42,
		RNGState: InitRNG(42),
		Config:   DefaultConfig(),
		Factions: []Faction{
			{
				StableKey:            "solaris",
				Name:                 "Solaris Republic",
				Population:           100,
				Food:                 100,
				Energy:               100,
				Materials:            100,
				Technology:           10,
				Stability:            500,
				ProductionModifiers:  DefaultProductionModifiers(),
				ConsumptionModifiers: DefaultConsumptionModifiers(),
			},
		},
	}
}

func TestReferenceScenario(t *testing.T) {
	initial := referenceState()
	results, err := Run(initial, 2)
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}

	// Expected state after tick 1:
	// pop=101, food=200, energy=100, materials=110, tech=10, stability=505
	f1 := results[0].State.Factions[0]
	if results[0].State.Tick != 1 {
		t.Fatalf("expected tick 1, got %d", results[0].State.Tick)
	}
	if f1.Population != 101 || f1.Food != 200 || f1.Energy != 100 || f1.Materials != 110 || f1.Technology != 10 || f1.Stability != 505 {
		t.Fatalf("tick 1 mismatch: got pop=%d food=%d energy=%d mat=%d tech=%d stab=%d",
			f1.Population, f1.Food, f1.Energy, f1.Materials, f1.Technology, f1.Stability)
	}

	// Expected state after tick 2:
	// pop=102, food=301, energy=100, materials=120, tech=10, stability=510
	f2 := results[1].State.Factions[0]
	if results[1].State.Tick != 2 {
		t.Fatalf("expected tick 2, got %d", results[1].State.Tick)
	}
	if f2.Population != 102 || f2.Food != 301 || f2.Energy != 100 || f2.Materials != 120 || f2.Technology != 10 || f2.Stability != 510 {
		t.Fatalf("tick 2 mismatch: got pop=%d food=%d energy=%d mat=%d tech=%d stab=%d",
			f2.Population, f2.Food, f2.Energy, f2.Materials, f2.Technology, f2.Stability)
	}
}

func TestDeterminismAndReplayConsistency(t *testing.T) {
	s1 := referenceState()
	s1.Factions = append(s1.Factions, Faction{
		StableKey:            "aurora",
		Name:                 "Aurora Collective",
		Population:           250,
		Food:                 300,
		Energy:               200,
		Materials:            50,
		Technology:           40,
		Stability:            600,
		ProductionModifiers:  DefaultProductionModifiers(),
		ConsumptionModifiers: DefaultConsumptionModifiers(),
	})
	// Intentionally insert in reverse order for s2 to verify stable ordering
	s2 := CloneState(s1)
	s2.Factions = []Faction{s1.Factions[1], s1.Factions[0]}

	r1, err := Run(s1, 25)
	if err != nil {
		t.Fatalf("Run 1 failed: %v", err)
	}
	r2, err := Run(s2, 25)
	if err != nil {
		t.Fatalf("Run 2 failed: %v", err)
	}

	for i := range r1 {
		if r1[i].StateHash != r2[i].StateHash {
			t.Fatalf("tick %d hash mismatch: %s vs %s", i+1, r1[i].StateHash, r2[i].StateHash)
		}
	}
}

func TestResourceShortageBehavior(t *testing.T) {
	s := referenceState()
	s.Config.FoodProdPerPop = 0
	s.Factions[0].Food = 20 // Needs 100, so shortage occurs
	s.Factions[0].Stability = 10

	res, err := Step(s)
	if err != nil {
		t.Fatalf("Step failed: %v", err)
	}
	f := res.State.Factions[0]
	if f.Food != 0 {
		t.Fatalf("expected food clamped to 0, got %d", f.Food)
	}
	// Decline = floor(100 * 200 / 10000) = 2 -> 98
	if f.Population != 98 {
		t.Fatalf("expected population 98 after 2%% decline, got %d", f.Population)
	}
	// Stability = 10 - 20 clamped to 0
	if f.Stability != 0 {
		t.Fatalf("expected stability clamped to 0, got %d", f.Stability)
	}
	if res.Summary.ShortageCount != 1 {
		t.Fatalf("expected shortage count 1, got %d", res.Summary.ShortageCount)
	}
}

func TestNumericalBoundariesAndOverflowPrevention(t *testing.T) {
	// Test clamping at upper bounds (stability/technology 1000)
	s := referenceState()
	s.Factions[0].Stability = 998
	res, err := Step(s)
	if err != nil {
		t.Fatalf("Step failed: %v", err)
	}
	if res.State.Factions[0].Stability != 1000 {
		t.Fatalf("expected stability clamped to 1000, got %d", res.State.Factions[0].Stability)
	}

	// Test overflow prevention
	sOverflow := referenceState()
	sOverflow.Factions[0].Population = math.MaxInt64 - 10
	sOverflow.Factions[0].Food = math.MaxInt64 - 10
	if _, err := Step(sOverflow); err == nil {
		t.Fatalf("expected overflow error, got nil")
	}
}

func TestInvalidRuleRejection(t *testing.T) {
	cases := []Rule{
		{
			StableKey: "bad key!",
			Name:      "Bad Key",
			Effects:   RuleEffects{},
		},
		{
			StableKey: "bad_field",
			Name:      "Bad Field",
			Condition: &Condition{Scope: "faction", Field: "exec_sql", Operator: "gt", Value: 1},
		},
		{
			StableKey: "bad_op",
			Name:      "Bad Op",
			Condition: &Condition{Scope: "faction", Field: "population", Operator: "eval", Value: 1},
		},
		{
			StableKey: "bad_comb",
			Name:      "Bad Combinator",
			Condition: &Condition{Combinator: "XOR", Children: []Condition{{Scope: "faction", Field: "food", Operator: "gt", Value: 0}}},
		},
		{
			StableKey: "bad_range",
			Name:      "Out of Range",
			Effects:   RuleEffects{PopGrowthBPDelta: 9999999},
		},
	}
	for _, tc := range cases {
		if err := ValidateRule(tc); err == nil {
			t.Errorf("expected ValidateRule to reject %s", tc.StableKey)
		}
	}
}

func TestScheduledAndConditionalEventsAndIdempotency(t *testing.T) {
	s := referenceState()
	s.ScheduledEvents = []ScheduledEvent{
		{
			StableKey:   "b_grant",
			Name:        "Grant",
			TriggerTick: 1,
			Effects:     EventEffects{TargetFactionKey: "solaris", FoodDelta: 50},
		},
		{
			StableKey:   "a_boost",
			Name:        "Boost",
			TriggerTick: 1,
			Effects:     EventEffects{TargetFactionKey: "solaris", TechnologyDelta: 15},
		},
	}
	s.ConditionalEvents = []ConditionalEvent{
		{
			StableKey: "food_boom",
			Name:      "Food Boom",
			OneTime:   true,
			Condition: Condition{
				Combinator: "AND",
				Children: []Condition{
					{Scope: "faction", TargetKey: "solaris", Field: "food", Operator: "gte", Value: 200},
					{Scope: "faction", TargetKey: "solaris", Field: "stability", Operator: "gte", Value: 500},
				},
			},
			Effects: EventEffects{TargetFactionKey: "solaris", MaterialsDelta: 75, StabilityDelta: 10},
		},
		{
			// Should NOT trigger in the same tick even though food_boom sets materials += 75
			StableKey: "non_recursive_check",
			Name:      "Non Recursive",
			OneTime:   true,
			Condition: Condition{Scope: "faction", TargetKey: "solaris", Field: "materials", Operator: "gte", Value: 150},
			Effects:   EventEffects{TargetFactionKey: "solaris", EnergyDelta: 999},
		},
	}

	res1, err := Step(s)
	if err != nil {
		t.Fatalf("tick 1 failed: %v", err)
	}
	// Scheduled events ordered stable_key ASC: a_boost, b_grant, then conditional: food_boom
	if len(res1.Executions) != 3 {
		t.Fatalf("expected 3 executions on tick 1, got %d: %+v", len(res1.Executions), res1.Executions)
	}
	if res1.Executions[0].EventStableKey != "a_boost" || res1.Executions[1].EventStableKey != "b_grant" || res1.Executions[2].EventStableKey != "food_boom" {
		t.Fatalf("unexpected execution order: %+v", res1.Executions)
	}
	// Materials: 100 + 10 (prod) + 75 (food_boom) = 185, Energy must still be 100 (non_recursive_check didn't trigger on tick 1)
	if res1.State.Factions[0].Materials != 185 || res1.State.Factions[0].Energy != 100 {
		t.Fatalf("unexpected materials/energy on tick 1: mat=%d energy=%d", res1.State.Factions[0].Materials, res1.State.Factions[0].Energy)
	}

	// Tick 2: food_boom is one-time so it must NOT fire again, while non_recursive_check now sees materials >= 150!
	res2, err := Step(res1.State)
	if err != nil {
		t.Fatalf("tick 2 failed: %v", err)
	}
	if len(res2.Executions) != 1 || res2.Executions[0].EventStableKey != "non_recursive_check" {
		t.Fatalf("expected only non_recursive_check on tick 2, got %+v", res2.Executions)
	}
}

func TestCompareNoNaNOrInf(t *testing.T) {
	sA := referenceState()
	sA.Factions[0].Food = 0
	sB := referenceState()
	sB.Factions[0].Food = 100

	res := CompareTimelines([]TimelineInput{
		{
			TimelineID:    "a",
			Name:          "Baseline",
			CurrentTick:   0,
			LatestState:   sA,
			LatestSummary: ComputeSummary(sA, 0),
			Series:        []TimelineSnapshotSeries{{Tick: 0, StateHash: "h1", Summary: ComputeSummary(sA, 0)}},
		},
		{
			TimelineID:    "b",
			Name:          "Branch",
			CurrentTick:   0,
			LatestState:   sB,
			LatestSummary: ComputeSummary(sB, 0),
			Series:        []TimelineSnapshotSeries{{Tick: 0, StateHash: "h2", Summary: ComputeSummary(sB, 0)}},
		},
	})

	for _, sd := range res.SummaryDiffs {
		if sd.CurrentTick.PercentageDiff != nil {
			t.Fatalf("expected nil percentage_diff for 0 baseline tick, got %v", *sd.CurrentTick.PercentageDiff)
		}
	}
	if res.FactionComparisons[0].Deltas["b"].Food.PercentageDiff != nil {
		t.Fatalf("expected nil percentage_diff when baseline food is 0")
	}
	if res.FactionComparisons[0].Deltas["b"].Food.AbsoluteDiff != 100 {
		t.Fatalf("expected absolute food diff 100, got %d", res.FactionComparisons[0].Deltas["b"].Food.AbsoluteDiff)
	}
}
