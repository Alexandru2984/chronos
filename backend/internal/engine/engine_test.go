package engine

import (
	"math"
	"testing"

	"chronos/backend/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReferenceScenarioSection8_3(t *testing.T) {
	initial := BuildInitialWorldState(1, []domain.FactionState{
		{
			ID:         "civ-alpha",
			Name:       "Alpha",
			Population: 100,
			Food:       100,
			Energy:     100,
			Materials:  100,
			Technology: 10,
			Stability:  500,
		},
	}, nil)

	rules := DefaultRuleSet()

	// Tick 1
	tick1, err := StepTick(initial, rules, nil)
	require.NoError(t, err)
	require.Len(t, tick1.State.Factions, 1)
	f1 := tick1.State.Factions[0]
	assert.Equal(t, int64(1), tick1.State.Tick)
	assert.Equal(t, int64(101), f1.Population)
	assert.Equal(t, int64(200), f1.Food)
	assert.Equal(t, int64(100), f1.Energy)
	assert.Equal(t, int64(110), f1.Materials)
	assert.Equal(t, int64(10), f1.Technology)
	assert.Equal(t, int64(505), f1.Stability)
	assert.False(t, f1.Shortage)

	// Tick 2
	tick2, err := StepTick(tick1.State, rules, nil)
	require.NoError(t, err)
	require.Len(t, tick2.State.Factions, 1)
	f2 := tick2.State.Factions[0]
	assert.Equal(t, int64(2), tick2.State.Tick)
	assert.Equal(t, int64(102), f2.Population)
	assert.Equal(t, int64(301), f2.Food)
	assert.Equal(t, int64(100), f2.Energy)
	assert.Equal(t, int64(120), f2.Materials)
	assert.Equal(t, int64(10), f2.Technology)
	assert.Equal(t, int64(510), f2.Stability)
	assert.False(t, f2.Shortage)
}

func TestDeterministicExecutionIndependentOfInputOrder(t *testing.T) {
	fA := domain.FactionState{ID: "f-a", Name: "A", Population: 250, Food: 400, Energy: 300, Materials: 50, Technology: 50, Stability: 600}
	fB := domain.FactionState{ID: "f-b", Name: "B", Population: 180, Food: 200, Energy: 150, Materials: 80, Technology: 90, Stability: 700}
	fC := domain.FactionState{ID: "f-c", Name: "C", Population: 400, Food: 100, Energy: 90, Materials: 20, Technology: 20, Stability: 450}

	r1 := domain.RelationshipState{SourceFactionID: "f-a", TargetFactionID: "f-b", Score: 60, Status: "cooperative"}
	r2 := domain.RelationshipState{SourceFactionID: "f-c", TargetFactionID: "f-a", Score: -70, Status: "hostile"}

	e1 := domain.TimelineEvent{
		ID:        "evt-01",
		Name:      "Aid Package",
		EventType: "scheduled",
		Trigger:   domain.EventTrigger{TargetTick: 5},
		Effects:   []domain.EventEffect{{Type: "food_delta", TargetFactionID: "f-c", Delta: 300, RandomVariance: 25}},
	}
	e2 := domain.TimelineEvent{
		ID:        "evt-02",
		Name:      "Solar Storm",
		EventType: "scheduled",
		Trigger:   domain.EventTrigger{TargetTick: 5},
		Effects:   []domain.EventEffect{{Type: "energy_delta", TargetFactionID: "*", Delta: -120}},
	}

	rules := DefaultRuleSet()

	ws1 := BuildInitialWorldState(987654321, []domain.FactionState{fA, fB, fC}, []domain.RelationshipState{r1, r2})
	ws2 := BuildInitialWorldState(987654321, []domain.FactionState{fC, fA, fB}, []domain.RelationshipState{r2, r1})

	res1, err := SimulateTicks(ws1, rules, []domain.TimelineEvent{e1, e2}, 25)
	require.NoError(t, err)
	res2, err := SimulateTicks(ws2, rules, []domain.TimelineEvent{e2, e1}, 25)
	require.NoError(t, err)

	require.Len(t, res1, 25)
	require.Len(t, res2, 25)
	for i := range res1 {
		assert.Equal(t, res1[i].StateHash, res2[i].StateHash, "hash mismatch at tick %d", i+1)
		assert.Equal(t, string(res1[i].CanonicalBytes), string(res2[i].CanonicalBytes))
	}
}

func TestResourceShortagePopulationDeclineAndClamping(t *testing.T) {
	initial := BuildInitialWorldState(42, []domain.FactionState{
		{
			ID:         "starving",
			Name:       "Outpost",
			Population: 100,
			Food:       10,
			Energy:     0,
			Materials:  0,
			Technology: 0,
			Stability:  15, // Less than 20 penalty to verify clamping to 0
		},
	}, nil)

	rules := DefaultRuleSet()
	rules.BaseRules.FoodProductionBps = 0 // 0 food produced, 100 food required -> shortage!

	res, err := StepTick(initial, rules, nil)
	require.NoError(t, err)
	f := res.State.Factions[0]
	assert.True(t, f.Shortage)
	assert.Equal(t, int64(0), f.Food, "food must clamp to 0 and never go negative")
	assert.Equal(t, int64(0), f.Energy)
	// Shortage decline: 100 - floor(100 * 200 / 10000) = 98
	assert.Equal(t, int64(98), f.Population)
	// Stability: 15 - 20 -> clamped to 0
	assert.Equal(t, int64(0), f.Stability)
}

func TestNumericalBoundariesAndOverflowPrevention(t *testing.T) {
	assert.Equal(t, int64(math.MaxInt64), SafeAdd(math.MaxInt64-5, 10))
	assert.Equal(t, int64(math.MinInt64), SafeAdd(math.MinInt64+5, -10))
	// Big intermediate product without overflow: floor((10^15 * 20000) / 10000) = 2 * 10^15
	got := MulDivFloor(domain.MaxSimulationValue, 20000, 10000)
	assert.Equal(t, int64(2_000_000_000_000_000), got)

	// Stability upper bound clamping at 1000 and int64 saturation right at math.MaxInt64
	initial := BuildInitialWorldState(1, []domain.FactionState{
		{
			ID:         "utopia",
			Name:       "Utopia",
			Population: math.MaxInt64 - 10,
			Food:       math.MaxInt64 - 10,
			Energy:     math.MaxInt64 - 10,
			Materials:  math.MaxInt64 - 10,
			Technology: 1000,
			Stability:  998,
		},
	}, nil)
	res, err := StepTick(initial, DefaultRuleSet(), nil)
	require.NoError(t, err)
	f := res.State.Factions[0]
	assert.False(t, f.Shortage)
	assert.Equal(t, int64(1000), f.Stability)
	assert.Equal(t, int64(math.MaxInt64), f.Population)
	assert.Equal(t, int64(math.MaxInt64), f.Food)
}

func TestRuleValidationRejectsInvalidRules(t *testing.T) {
	valid := DefaultRuleSet()
	valid.ConditionalRules = []domain.ConditionalRule{
		{
			ID:       "rule-golden-age",
			Name:     "Golden Age Bonus",
			Priority: 10,
			Enabled:  true,
			Condition: domain.ConditionNode{
				LogicalOp: "AND",
				Conditions: []domain.ConditionNode{
					{Field: "stability", Operator: "gte", Value: 800},
					{Field: "technology", Operator: "gt", Value: 50},
				},
			},
			Actions: []domain.RuleModifierAction{
				{Parameter: "population_growth_bps", Operation: "add", Value: 50},
			},
		},
	}
	require.NoError(t, ValidateRuleSet(valid))

	// Invalid field
	badField := valid
	badField.ConditionalRules = []domain.ConditionalRule{
		{
			ID:        "bad-1",
			Name:      "Bad Field",
			Priority:  1,
			Condition: domain.ConditionNode{Field: "sql_injection; DROP TABLE", Operator: "eq", Value: 1},
			Actions:   []domain.RuleModifierAction{{Parameter: "food_production_bps", Operation: "add", Value: 100}},
		},
	}
	assert.ErrorContains(t, ValidateRuleSet(badField), "invalid condition field")

	// Invalid operator
	badOp := valid
	badOp.ConditionalRules = []domain.ConditionalRule{
		{
			ID:        "bad-2",
			Name:      "Bad Op",
			Priority:  1,
			Condition: domain.ConditionNode{Field: "stability", Operator: "eval", Value: 1},
			Actions:   []domain.RuleModifierAction{{Parameter: "food_production_bps", Operation: "add", Value: 100}},
		},
	}
	assert.ErrorContains(t, ValidateRuleSet(badOp), "invalid comparison operator")

	// Out-of-range base rate
	badRange := DefaultRuleSet()
	badRange.BaseRules.FoodConsumptionBps = -50
	assert.ErrorContains(t, ValidateRuleSet(badRange), "out of range")
}

func TestConditionalEventsNonRecursiveAndIdempotent(t *testing.T) {
	initial := BuildInitialWorldState(7, []domain.FactionState{
		{
			ID:         "sol",
			Name:       "Sol",
			Population: 100,
			Food:       100,
			Energy:     100,
			Materials:  100,
			Technology: 10,
			Stability:  500,
		},
	}, nil)

	// Event A triggers when stability >= 505 (happens at end of Tick 1!) and raises technology by +100.
	// Event B triggers when technology >= 50. Because conditional events must NOT recursively trigger
	// within the same tick, Event B must NOT fire on Tick 1; it must fire on Tick 2!
	// Also Event A is one_time=true, so it must NOT fire again on Tick 2 or during replay.
	condA := domain.ConditionNode{Field: "stability", Operator: "gte", Value: 505, FactionID: "sol"}
	condB := domain.ConditionNode{Field: "technology", Operator: "gte", Value: 50, FactionID: "sol"}
	events := []domain.TimelineEvent{
		{
			ID:        "evt-a",
			Name:      "Breakthrough",
			EventType: "conditional",
			Trigger:   domain.EventTrigger{OneTime: true, Condition: &condA},
			Effects:   []domain.EventEffect{{Type: "technology_delta", TargetFactionID: "sol", Delta: 100}},
		},
		{
			ID:        "evt-b",
			Name:      "Industrial Boom",
			EventType: "conditional",
			Trigger:   domain.EventTrigger{OneTime: true, Condition: &condB},
			Effects:   []domain.EventEffect{{Type: "materials_delta", TargetFactionID: "sol", Delta: 500}},
		},
	}

	steps, err := SimulateTicks(initial, DefaultRuleSet(), events, 3)
	require.NoError(t, err)

	// Tick 1: Only evt-a fires; technology becomes 110, materials is 110 (evt-b did NOT recursively fire).
	require.Len(t, steps[0].Executions, 1)
	assert.Equal(t, "evt-a", steps[0].Executions[0].EventID)
	assert.Equal(t, int64(110), steps[0].State.Factions[0].Technology)
	assert.Equal(t, int64(110), steps[0].State.Factions[0].Materials)

	// Tick 2: Only evt-b fires; evt-a does NOT fire a second time!
	require.Len(t, steps[1].Executions, 1)
	assert.Equal(t, "evt-b", steps[1].Executions[0].EventID)
	assert.Equal(t, int64(110), steps[1].State.Factions[0].Technology)
	assert.Equal(t, int64(620), steps[1].State.Factions[0].Materials)

	// Tick 3: Neither fires again.
	assert.Empty(t, steps[2].Executions)

	// Replay verification from tick 0 through tick 3 must match every SHA-256 hash.
	initHash, err := ComputeStateHash(initial)
	require.NoError(t, err)
	snaps := []domain.Snapshot{
		{Tick: 0, State: initial, StateHash: initHash},
		{Tick: 1, State: steps[0].State, StateHash: steps[0].StateHash},
		{Tick: 2, State: steps[1].State, StateHash: steps[1].StateHash},
		{Tick: 3, State: steps[2].State, StateHash: steps[2].StateHash},
	}
	verification, err := VerifyReplay("tl-1", DefaultRuleSet(), events, snaps)
	require.NoError(t, err)
	assert.True(t, verification.Deterministic)
	assert.Equal(t, int64(3), verification.VerifiedTicks)
	assert.Equal(t, steps[2].StateHash, verification.FinalStateHash)
}
