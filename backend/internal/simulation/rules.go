package simulation

import (
	"fmt"
	"sort"
)

type Rule struct {
	ID          string    `json:"id"`
	Key         string    `json:"key"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Priority    int       `json:"priority"`
	Enabled     bool      `json:"enabled"`
	Condition   Condition `json:"condition"`
	Effect      RuleEffect `json:"effect"`
}

type RuleEffect struct {
	// Multipliers/additions to base rules. Kept simple and explicit.
	FoodProductionPerPopDelta    int64 `json:"foodProductionPerPopDelta,omitempty"`
	FoodConsumptionPerPopDelta   int64 `json:"foodConsumptionPerPopDelta,omitempty"`
	EnergyProductionPerPopDelta  int64 `json:"energyProductionPerPopDelta,omitempty"`
	EnergyConsumptionPerPopDelta int64 `json:"energyConsumptionPerPopDelta,omitempty"`
	MaterialsProdDivisorDelta    int64 `json:"materialsProdDivisorDelta,omitempty"`
	PopulationGrowthBPDelta      int64 `json:"populationGrowthBPDelta,omitempty"`
	ShortageDeclineBPDelta       int64 `json:"shortageDeclineBPDelta,omitempty"`
	ShortageStabilityPenaltyDelta int64 `json:"shortageStabilityPenaltyDelta,omitempty"`
	StabilityRecoveryDelta       int64 `json:"stabilityRecoveryDelta,omitempty"`
}

func (r Rule) Validate() error {
	if r.Key == "" {
		return fmt.Errorf("rule key is required")
	}
	if r.Priority < 0 || r.Priority > 100000 {
		return fmt.Errorf("rule priority out of range")
	}
	if err := r.Condition.Validate(); err != nil {
		return err
	}
	// effect range sanity
	deltas := []int64{r.Effect.FoodProductionPerPopDelta, r.Effect.FoodConsumptionPerPopDelta, r.Effect.EnergyProductionPerPopDelta, r.Effect.EnergyConsumptionPerPopDelta, r.Effect.MaterialsProdDivisorDelta, r.Effect.PopulationGrowthBPDelta, r.Effect.ShortageDeclineBPDelta, r.Effect.ShortageStabilityPenaltyDelta, r.Effect.StabilityRecoveryDelta}
	for _, d := range deltas {
		if d < -1_000_000 || d > 1_000_000 {
			return fmt.Errorf("rule effect delta out of range")
		}
	}
	return nil
}

func ApplyRuleOverlay(base Rules, state State, rules []Rule) (Rules, []string, error) {
	out := base
	applied := []string{}
	// stable order by priority then key
	ordered := append([]Rule(nil), rules...)
	sortRules(ordered)
	for _, r := range ordered {
		if !r.Enabled { continue }
		if err := r.Validate(); err != nil { return Rules{}, nil, err }
		ok, err := evalCondition(state, r.Condition)
		if err != nil { return Rules{}, nil, err }
		if !ok { continue }
		out.FoodProductionPerPop += r.Effect.FoodProductionPerPopDelta
		out.FoodConsumptionPerPop += r.Effect.FoodConsumptionPerPopDelta
		out.EnergyProductionPerPop += r.Effect.EnergyProductionPerPopDelta
		out.EnergyConsumptionPerPop += r.Effect.EnergyConsumptionPerPopDelta
		out.MaterialsProdDivisor += r.Effect.MaterialsProdDivisorDelta
		out.PopulationGrowthBP += r.Effect.PopulationGrowthBPDelta
		out.ShortageDeclineBP += r.Effect.ShortageDeclineBPDelta
		out.ShortageStabilityPenalty += r.Effect.ShortageStabilityPenaltyDelta
		out.StabilityRecovery += r.Effect.StabilityRecoveryDelta
		applied = append(applied, r.Key)
	}
	// clamp negatives to zero
	if out.FoodProductionPerPop < 0 { out.FoodProductionPerPop = 0 }
	if out.FoodConsumptionPerPop < 0 { out.FoodConsumptionPerPop = 0 }
	if out.EnergyProductionPerPop < 0 { out.EnergyProductionPerPop = 0 }
	if out.EnergyConsumptionPerPop < 0 { out.EnergyConsumptionPerPop = 0 }
	if out.MaterialsProdDivisor < 0 { out.MaterialsProdDivisor = 0 }
	if out.PopulationGrowthBP < 0 { out.PopulationGrowthBP = 0 }
	if out.ShortageDeclineBP < 0 { out.ShortageDeclineBP = 0 }
	if out.ShortageStabilityPenalty < 0 { out.ShortageStabilityPenalty = 0 }
	if out.StabilityRecovery < 0 { out.StabilityRecovery = 0 }
	if err := out.Validate(); err != nil { return Rules{}, nil, err }
	return out, applied, nil
}

func sortRules(rules []Rule) {
	sort.Slice(rules, func(i, j int) bool {
		if rules[i].Priority != rules[j].Priority { return rules[i].Priority < rules[j].Priority }
		if rules[i].Key != rules[j].Key { return rules[i].Key < rules[j].Key }
		return rules[i].ID < rules[j].ID
	})
}
