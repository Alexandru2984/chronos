package engine

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/chronos/backend/internal/domain"
)

var validKeyRegex = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

var validFields = map[string]bool{
	"population":         true,
	"food":               true,
	"energy":             true,
	"materials":          true,
	"technology":         true,
	"stability":          true,
	"tick":               true,
	"shortage":           true,
	"relationship_score": true,
	"total_population":   true,
	"faction_count":      true,
}

var validOperators = map[string]bool{
	"gt":  true,
	"gte": true,
	"lt":  true,
	"lte": true,
	"eq":  true,
	"neq": true,
}

var validEventEffectTypes = map[string]bool{
	"food_delta":         true,
	"energy_delta":       true,
	"materials_delta":    true,
	"population_delta":   true,
	"technology_delta":   true,
	"stability_delta":    true,
	"relationship_delta": true,
}

var validRelationshipStatuses = map[string]bool{
	"allied":      true,
	"cooperative": true,
	"neutral":     true,
	"tense":       true,
	"hostile":     true,
}

const (
	MaxConditionDepth = 8
	MaxConditionNodes = 64
	MinModifierBps    = -10000
	MaxModifierBps    = 100000
)

func ValidateKey(key string) error {
	if !validKeyRegex.MatchString(key) {
		return fmt.Errorf("key %q must be 1-64 chars matching [a-zA-Z0-9][a-zA-Z0-9_-]*", key)
	}
	return nil
}

func ValidateRuleConfig(cfg domain.RuleConfig) error {
	if cfg.FoodProductionPerPop < 0 || cfg.FoodProductionPerPop > 10000 {
		return fmt.Errorf("food_production_per_pop must be between 0 and 10000")
	}
	if cfg.FoodConsumptionPerPop < 0 || cfg.FoodConsumptionPerPop > 10000 {
		return fmt.Errorf("food_consumption_per_pop must be between 0 and 10000")
	}
	if cfg.EnergyProductionPerPop < 0 || cfg.EnergyProductionPerPop > 10000 {
		return fmt.Errorf("energy_production_per_pop must be between 0 and 10000")
	}
	if cfg.EnergyConsumptionPerPop < 0 || cfg.EnergyConsumptionPerPop > 10000 {
		return fmt.Errorf("energy_consumption_per_pop must be between 0 and 10000")
	}
	if cfg.MaterialsProductionNum < 0 || cfg.MaterialsProductionNum > 10000 {
		return fmt.Errorf("materials_production_num must be between 0 and 10000")
	}
	if cfg.MaterialsProductionDen < 1 || cfg.MaterialsProductionDen > 10000 {
		return fmt.Errorf("materials_production_den must be between 1 and 10000")
	}
	if cfg.PopulationGrowthBps < 0 || cfg.PopulationGrowthBps > 50000 {
		return fmt.Errorf("population_growth_bps must be between 0 and 50000")
	}
	if cfg.ShortagePopulationDeclineBps < 0 || cfg.ShortagePopulationDeclineBps > 10000 {
		return fmt.Errorf("shortage_population_decline_bps must be between 0 and 10000")
	}
	if cfg.ShortageStabilityPenalty < 0 || cfg.ShortageStabilityPenalty > 1000 {
		return fmt.Errorf("shortage_stability_penalty must be between 0 and 1000")
	}
	if cfg.NormalStabilityRecovery < 0 || cfg.NormalStabilityRecovery > 1000 {
		return fmt.Errorf("normal_stability_recovery must be between 0 and 1000")
	}
	if cfg.TechProductionBonusBps < -1000 || cfg.TechProductionBonusBps > 1000 {
		return fmt.Errorf("tech_production_bonus_bps must be between -1000 and 1000")
	}
	if cfg.TechConsumptionModifierBps < -1000 || cfg.TechConsumptionModifierBps > 1000 {
		return fmt.Errorf("tech_consumption_modifier_bps must be between -1000 and 1000")
	}
	return nil
}

func ValidateFactionValues(key, name string, pop, food, energy, materials, tech, stab int64, prod domain.ProductionModifiers, cons domain.ConsumptionModifiers) error {
	if err := ValidateKey(key); err != nil {
		return fmt.Errorf("invalid faction key: %w", err)
	}
	if strings.TrimSpace(name) == "" || len(name) > 120 {
		return fmt.Errorf("faction name must be 1-120 characters")
	}
	if pop < 0 || pop > MaxSimValue {
		return fmt.Errorf("population must be between 0 and %d", MaxSimValue)
	}
	if food < 0 || food > MaxSimValue {
		return fmt.Errorf("food must be between 0 and %d", MaxSimValue)
	}
	if energy < 0 || energy > MaxSimValue {
		return fmt.Errorf("energy must be between 0 and %d", MaxSimValue)
	}
	if materials < 0 || materials > MaxSimValue {
		return fmt.Errorf("materials must be between 0 and %d", MaxSimValue)
	}
	if tech < MinTechValue || tech > MaxTechValue {
		return fmt.Errorf("technology must be between %d and %d", MinTechValue, MaxTechValue)
	}
	if stab < MinStabilityValue || stab > MaxStabilityValue {
		return fmt.Errorf("stability must be between %d and %d", MinStabilityValue, MaxStabilityValue)
	}
	for _, m := range []struct {
		name string
		val  int64
	}{
		{"production_modifiers.food_bps", prod.FoodBps},
		{"production_modifiers.energy_bps", prod.EnergyBps},
		{"production_modifiers.materials_bps", prod.MaterialsBps},
		{"consumption_modifiers.food_bps", cons.FoodBps},
		{"consumption_modifiers.energy_bps", cons.EnergyBps},
	} {
		if m.val < MinModifierBps || m.val > MaxModifierBps {
			return fmt.Errorf("%s must be between %d and %d", m.name, MinModifierBps, MaxModifierBps)
		}
	}
	return nil
}

func ValidateRelationshipValues(sourceKey, targetKey string, score int64, status string) error {
	if err := ValidateKey(sourceKey); err != nil {
		return fmt.Errorf("invalid source_faction_key: %w", err)
	}
	if err := ValidateKey(targetKey); err != nil {
		return fmt.Errorf("invalid target_faction_key: %w", err)
	}
	if sourceKey == targetKey {
		return fmt.Errorf("relationship source and target factions must be distinct")
	}
	if score < MinRelScore || score > MaxRelScore {
		return fmt.Errorf("relationship score must be between %d and %d", MinRelScore, MaxRelScore)
	}
	if status != "" && !validRelationshipStatuses[status] {
		return fmt.Errorf("invalid relationship status %q", status)
	}
	return nil
}

func ValidateCondition(c domain.Condition) error {
	nodes := 0
	return validateConditionNode(c, 0, &nodes)
}

func validateConditionNode(c domain.Condition, depth int, nodes *int) error {
	if depth > MaxConditionDepth {
		return fmt.Errorf("condition nesting depth exceeds maximum (%d)", MaxConditionDepth)
	}
	*nodes++
	if *nodes > MaxConditionNodes {
		return fmt.Errorf("condition node count exceeds maximum (%d)", MaxConditionNodes)
	}

	if c.Logic != "" {
		logic := strings.ToLower(c.Logic)
		if logic != "and" && logic != "or" {
			return fmt.Errorf("invalid logical operator %q (allowed: and, or)", c.Logic)
		}
		if len(c.Children) == 0 {
			return fmt.Errorf("logical %q condition must have at least one child", logic)
		}
		if c.Field != "" || c.Op != "" {
			return fmt.Errorf("logical condition must not also specify field or op")
		}
		for i, child := range c.Children {
			if err := validateConditionNode(child, depth+1, nodes); err != nil {
				return fmt.Errorf("child[%d]: %w", i, err)
			}
		}
		return nil
	}

	if !validFields[c.Field] {
		return fmt.Errorf("invalid condition field %q", c.Field)
	}
	if !validOperators[c.Op] {
		return fmt.Errorf("invalid condition operator %q", c.Op)
	}
	if c.Value < -MaxSimValue || c.Value > MaxSimValue {
		return fmt.Errorf("condition value %d is out of allowed range", c.Value)
	}
	if c.Field == "technology" && (c.Value < 0 || c.Value > 1000) {
		return fmt.Errorf("technology condition value must be between 0 and 1000")
	}
	if c.Field == "stability" && (c.Value < 0 || c.Value > 1000) {
		return fmt.Errorf("stability condition value must be between 0 and 1000")
	}
	if c.Field == "shortage" && (c.Value != 0 && c.Value != 1) {
		return fmt.Errorf("shortage condition value must be 0 or 1")
	}
	if c.Field == "relationship_score" {
		if c.Value < -100 || c.Value > 100 {
			return fmt.Errorf("relationship_score condition value must be between -100 and 100")
		}
		if c.FactionKey == "" || c.TargetFactionKey == "" {
			return fmt.Errorf("relationship_score condition requires faction_key and target_faction_key")
		}
	}
	if c.FactionKey != "" && c.FactionKey != "any" && c.FactionKey != "all" {
		if err := ValidateKey(c.FactionKey); err != nil {
			return fmt.Errorf("invalid condition faction_key: %w", err)
		}
	}
	if c.TargetFactionKey != "" {
		if err := ValidateKey(c.TargetFactionKey); err != nil {
			return fmt.Errorf("invalid condition target_faction_key: %w", err)
		}
	}
	return nil
}

func ValidateSimulationRule(r domain.SimulationRule) error {
	if err := ValidateKey(r.Key); err != nil {
		return fmt.Errorf("invalid rule key: %w", err)
	}
	if strings.TrimSpace(r.Name) == "" || len(r.Name) > 120 {
		return fmt.Errorf("rule name must be 1-120 characters")
	}
	if r.Priority < 0 || r.Priority > 100000 {
		return fmt.Errorf("rule priority must be between 0 and 100000")
	}
	if err := ValidateCondition(r.Condition); err != nil {
		return fmt.Errorf("invalid rule condition: %w", err)
	}
	e := r.Effect
	if e.TargetFactionKey != "" && e.TargetFactionKey != "all" {
		if err := ValidateKey(e.TargetFactionKey); err != nil {
			return fmt.Errorf("invalid rule target_faction_key: %w", err)
		}
	}
	for _, b := range []struct {
		name     string
		val, min, max int64
	}{
		{"food_production_bps_delta", e.FoodProductionBpsDelta, -10000, 100000},
		{"energy_production_bps_delta", e.EnergyProductionBpsDelta, -10000, 100000},
		{"materials_production_bps_delta", e.MaterialsProductionBpsDelta, -10000, 100000},
		{"food_consumption_bps_delta", e.FoodConsumptionBpsDelta, -10000, 100000},
		{"energy_consumption_bps_delta", e.EnergyConsumptionBpsDelta, -10000, 100000},
		{"population_growth_bps_delta", e.PopulationGrowthBpsDelta, -10000, 50000},
		{"shortage_decline_bps_delta", e.ShortageDeclineBpsDelta, -10000, 10000},
		{"stability_penalty_delta", e.StabilityPenaltyDelta, -1000, 1000},
		{"stability_recovery_delta", e.StabilityRecoveryDelta, -1000, 1000},
		{"technology_delta", e.TechnologyDelta, -1000, 1000},
	} {
		if b.val < b.min || b.val > b.max {
			return fmt.Errorf("rule effect %s (%d) out of range [%d, %d]", b.name, b.val, b.min, b.max)
		}
	}
	return nil
}

func ValidateTimelineEvent(ev domain.TimelineEvent) error {
	if err := ValidateKey(ev.Key); err != nil {
		return fmt.Errorf("invalid event key: %w", err)
	}
	if strings.TrimSpace(ev.Name) == "" || len(ev.Name) > 120 {
		return fmt.Errorf("event name must be 1-120 characters")
	}
	if ev.Priority < 0 || ev.Priority > 100000 {
		return fmt.Errorf("event priority must be between 0 and 100000")
	}
	switch ev.EventType {
	case "scheduled":
		if ev.ScheduledTick == nil || *ev.ScheduledTick < 1 {
			return fmt.Errorf("scheduled event requires scheduled_tick >= 1")
		}
	case "conditional":
		if ev.Condition == nil {
			return fmt.Errorf("conditional event requires a condition")
		}
		if err := ValidateCondition(*ev.Condition); err != nil {
			return fmt.Errorf("invalid event condition: %w", err)
		}
	default:
		return fmt.Errorf("invalid event_type %q (allowed: scheduled, conditional)", ev.EventType)
	}
	if len(ev.Effects) == 0 || len(ev.Effects) > 32 {
		return fmt.Errorf("event must have between 1 and 32 effects")
	}
	for i, eff := range ev.Effects {
		if !validEventEffectTypes[eff.Type] {
			return fmt.Errorf("effect[%d]: invalid effect type %q", i, eff.Type)
		}
		if eff.Type == "relationship_delta" {
			if err := ValidateKey(eff.SourceFactionKey); err != nil {
				return fmt.Errorf("effect[%d]: relationship_delta requires valid source_faction_key: %w", i, err)
			}
			if err := ValidateKey(eff.TargetFactionKey); err != nil {
				return fmt.Errorf("effect[%d]: relationship_delta requires valid target_faction_key: %w", i, err)
			}
			if eff.SourceFactionKey == eff.TargetFactionKey {
				return fmt.Errorf("effect[%d]: relationship_delta source and target must differ", i)
			}
			if eff.Value < -200 || eff.Value > 200 {
				return fmt.Errorf("effect[%d]: relationship_delta value must be between -200 and 200", i)
			}
		} else {
			if eff.TargetFactionKey != "all" {
				if err := ValidateKey(eff.TargetFactionKey); err != nil {
					return fmt.Errorf("effect[%d]: invalid target_faction_key: %w", i, err)
				}
			}
			if eff.Type == "technology_delta" || eff.Type == "stability_delta" {
				if eff.Value < -1000 || eff.Value > 1000 {
					return fmt.Errorf("effect[%d]: %s value must be between -1000 and 1000", i, eff.Type)
				}
			} else if eff.Value < -MaxSimValue || eff.Value > MaxSimValue {
				return fmt.Errorf("effect[%d]: value out of allowed range", i)
			}
		}
	}
	return nil
}

// EvalContext provides deterministic read-only access to the simulation state
// during predicate evaluation.
type EvalContext struct {
	State          domain.SimulationState
	CurrentFaction *domain.FactionState
	ShortageByKey  map[string]bool
	TotalPop       int64
}

func EvaluateCondition(c domain.Condition, ctx EvalContext) bool {
	if c.Logic != "" {
		switch strings.ToLower(c.Logic) {
		case "and":
			for _, child := range c.Children {
				if !EvaluateCondition(child, ctx) {
					return false
				}
			}
			return len(c.Children) > 0
		case "or":
			for _, child := range c.Children {
				if EvaluateCondition(child, ctx) {
					return true
				}
			}
			return false
		default:
			return false
		}
	}

	switch c.Field {
	case "tick":
		return compareInt64(ctx.State.Tick, c.Op, c.Value)
	case "total_population":
		return compareInt64(ctx.TotalPop, c.Op, c.Value)
	case "faction_count":
		return compareInt64(int64(len(ctx.State.Factions)), c.Op, c.Value)
	case "relationship_score":
		for _, r := range ctx.State.Relationships {
			if r.SourceFactionKey == c.FactionKey && r.TargetFactionKey == c.TargetFactionKey {
				return compareInt64(r.Score, c.Op, c.Value)
			}
		}
		return false
	default:
		// Faction-scoped fields: population, food, energy, materials, technology, stability, shortage
		if c.FactionKey != "" && c.FactionKey != "any" && c.FactionKey != "all" {
			for i := range ctx.State.Factions {
				if ctx.State.Factions[i].Key == c.FactionKey {
					return evalFactionField(c.Field, c.Op, c.Value, &ctx.State.Factions[i], ctx.ShortageByKey)
				}
			}
			return false
		}
		if ctx.CurrentFaction != nil && c.FactionKey == "" {
			return evalFactionField(c.Field, c.Op, c.Value, ctx.CurrentFaction, ctx.ShortageByKey)
		}
		if c.FactionKey == "all" {
			if len(ctx.State.Factions) == 0 {
				return false
			}
			for i := range ctx.State.Factions {
				if !evalFactionField(c.Field, c.Op, c.Value, &ctx.State.Factions[i], ctx.ShortageByKey) {
					return false
				}
			}
			return true
		}
		// Default ("any" or global event evaluation without CurrentFaction): true if any faction matches.
		for i := range ctx.State.Factions {
			if evalFactionField(c.Field, c.Op, c.Value, &ctx.State.Factions[i], ctx.ShortageByKey) {
				return true
			}
		}
		return false
	}
}

func evalFactionField(field, op string, target int64, f *domain.FactionState, shortages map[string]bool) bool {
	var actual int64
	switch field {
	case "population":
		actual = f.Population
	case "food":
		actual = f.Food
	case "energy":
		actual = f.Energy
	case "materials":
		actual = f.Materials
	case "technology":
		actual = f.Technology
	case "stability":
		actual = f.Stability
	case "shortage":
		if shortages != nil && shortages[f.Key] {
			actual = 1
		} else {
			actual = 0
		}
	default:
		return false
	}
	return compareInt64(actual, op, target)
}

func compareInt64(a int64, op string, b int64) bool {
	switch op {
	case "gt":
		return a > b
	case "gte":
		return a >= b
	case "lt":
		return a < b
	case "lte":
		return a <= b
	case "eq":
		return a == b
	case "neq":
		return a != b
	default:
		return false
	}
}
