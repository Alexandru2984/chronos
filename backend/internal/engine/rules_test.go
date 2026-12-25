package engine

import (
	"testing"

	"github.com/chronos/backend/internal/domain"
)

func TestDeclarativeRulesAndTechModifiers(t *testing.T) {
	initial, err := BuildInitialState(10, []domain.Faction{
		{
			Key: "nova", Name: "Nova",
			Population: 100, Food: 100, Energy: 100, Materials: 100,
			Technology: 100, Stability: 700,
		},
	}, nil)
	if err != nil {
		t.Fatalf("BuildInitialState: %v", err)
	}

	cfg := domain.DefaultRuleConfig()
	cfg.TechProductionBonusBps = 10 // 100 tech * 10 bps = +1000 bps (+10% production)

	rules := []domain.SimulationRule{
		{
			Key: "golden-age", Name: "Golden Age", Priority: 10, Enabled: true,
			Condition: domain.Condition{
				Logic: "or",
				Children: []domain.Condition{
					{Field: "stability", Op: "gte", Value: 700},
					{Field: "technology", Op: "gt", Value: 500},
				},
			},
			Effect: domain.RuleEffect{
				FoodProductionBpsDelta:   1000, // another +10% food production -> total +20%
				PopulationGrowthBpsDelta: 100,  // growth becomes 200 bps (2%)
				TechnologyDelta:          5,    // +5 tech per tick
			},
		},
	}

	if err := ValidateSimulationRule(rules[0]); err != nil {
		t.Fatalf("ValidateSimulationRule: %v", err)
	}

	out, err := ExecuteTick(TickInput{PreviousState: initial, Config: cfg, Rules: rules})
	if err != nil {
		t.Fatalf("ExecuteTick: %v", err)
	}

	f := out.State.Factions[0]
	// Food prod: 100 * 2 * 12000 / 10000 = 240. Food: 100 + 240 - 100 = 240
	if f.Food != 240 {
		t.Fatalf("expected food 240, got %d", f.Food)
	}
	// Energy prod: 100 * 1 * 11000 / 10000 = 110. Energy: 100 + 110 - 100 = 110
	if f.Energy != 110 {
		t.Fatalf("expected energy 110, got %d", f.Energy)
	}
	// Pop growth: floor(100 * 200 / 10000) = 2 -> 102
	if f.Population != 102 {
		t.Fatalf("expected population 102, got %d", f.Population)
	}
	// Tech: 100 + 5 = 105
	if f.Technology != 105 {
		t.Fatalf("expected technology 105, got %d", f.Technology)
	}
}
