package api

import (
	"bytes"
	"encoding/json"
	"fmt"

	"chronos/internal/sim"
)

type rulesPatch struct {
	FoodProductionPerPopulation    *int64                `json:"food_production_per_population"`
	FoodConsumptionPerPopulation   *int64                `json:"food_consumption_per_population"`
	EnergyProductionPerPopulation  *int64                `json:"energy_production_per_population"`
	EnergyConsumptionPerPopulation *int64                `json:"energy_consumption_per_population"`
	MaterialsProductionDivisor     *int64                `json:"materials_production_divisor"`
	PopulationGrowthBp             *int64                `json:"population_growth_basis_points"`
	PopulationDeclineBp            *int64                `json:"population_decline_basis_points"`
	ShortageStabilityPenalty       *int64                `json:"shortage_stability_penalty"`
	StabilityRecovery              *int64                `json:"stability_recovery"`
	TechnologyGrowthBp             *int64                `json:"technology_growth_basis_points"`
	Conditional                    []sim.ConditionalRule `json:"conditional_rules"`
}

type settingsPatch struct {
	MaxTicksPerJob *int64 `json:"max_ticks_per_job"`
}

type configPatch struct {
	SchemaVersion *int                     `json:"schema_version"`
	Seed          *int64                   `json:"seed"`
	Factions      []sim.FactionConfig      `json:"factions"`
	Relationships []sim.RelationshipConfig `json:"relationships"`
	Rules         *rulesPatch              `json:"rules"`
	Settings      *settingsPatch           `json:"settings"`
}

// buildSimulationConfig merges an optional client-supplied configuration over
// the specification defaults and validates the result. Factions and
// relationships, when present, are replaced wholesale because their nested
// definitions are not partially mergeable.
func buildSimulationConfig(seed int64, raw json.RawMessage) (*sim.SimulationConfig, error) {
	cfg := sim.DefaultSimulationConfig(seed)
	if len(raw) == 0 || string(raw) == "null" {
		return &cfg, nil
	}
	var patch configPatch
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&patch); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}
	if patch.SchemaVersion != nil && *patch.SchemaVersion != sim.SchemaVersion {
		return nil, fmt.Errorf("unsupported schema_version %d (expected %d)", *patch.SchemaVersion, sim.SchemaVersion)
	}
	if patch.Seed != nil {
		cfg.Seed = *patch.Seed
	}
	if patch.Factions != nil {
		cfg.Factions = patch.Factions
	}
	if patch.Relationships != nil {
		cfg.Relationships = patch.Relationships
	}
	if patch.Rules != nil {
		r := patch.Rules
		if r.FoodProductionPerPopulation != nil {
			cfg.Rules.FoodProductionPerPopulation = *r.FoodProductionPerPopulation
		}
		if r.FoodConsumptionPerPopulation != nil {
			cfg.Rules.FoodConsumptionPerPopulation = *r.FoodConsumptionPerPopulation
		}
		if r.EnergyProductionPerPopulation != nil {
			cfg.Rules.EnergyProductionPerPopulation = *r.EnergyProductionPerPopulation
		}
		if r.EnergyConsumptionPerPopulation != nil {
			cfg.Rules.EnergyConsumptionPerPopulation = *r.EnergyConsumptionPerPopulation
		}
		if r.MaterialsProductionDivisor != nil {
			cfg.Rules.MaterialsProductionDivisor = *r.MaterialsProductionDivisor
		}
		if r.PopulationGrowthBp != nil {
			cfg.Rules.PopulationGrowthBp = *r.PopulationGrowthBp
		}
		if r.PopulationDeclineBp != nil {
			cfg.Rules.PopulationDeclineBp = *r.PopulationDeclineBp
		}
		if r.ShortageStabilityPenalty != nil {
			cfg.Rules.ShortageStabilityPenalty = *r.ShortageStabilityPenalty
		}
		if r.StabilityRecovery != nil {
			cfg.Rules.StabilityRecovery = *r.StabilityRecovery
		}
		if r.TechnologyGrowthBp != nil {
			cfg.Rules.TechnologyGrowthBp = *r.TechnologyGrowthBp
		}
		if r.Conditional != nil {
			cfg.Rules.Conditional = r.Conditional
		}
	}
	if patch.Settings != nil && patch.Settings.MaxTicksPerJob != nil {
		cfg.Settings.MaxTicksPerJob = *patch.Settings.MaxTicksPerJob
	}
	if err := sim.ValidateConfig(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}
