package sim

import (
	"fmt"
	"regexp"
	"strings"
)

var validStableKeyRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

var validRelStatuses = map[string]bool{
	"allied":      true,
	"cooperative": true,
	"neutral":     true,
	"tense":       true,
	"hostile":     true,
}

var validFactionFields = map[string]bool{
	"population": true,
	"food":       true,
	"energy":     true,
	"materials":  true,
	"technology": true,
	"stability":  true,
}

var validGlobalFields = map[string]bool{
	"tick":             true,
	"total_population": true,
	"total_food":       true,
	"total_energy":     true,
	"total_materials":  true,
	"avg_technology":   true,
	"avg_stability":    true,
}

func ValidateStableKey(key string) error {
	if !validStableKeyRe.MatchString(key) {
		return fmt.Errorf("invalid stable_key %q: must be 1-64 alphanumeric, hyphen, or underscore characters", key)
	}
	return nil
}

func ValidateConfig(c Config) error {
	if c.FoodProdPerPop < 0 || c.FoodProdPerPop > 10000 {
		return fmt.Errorf("food_prod_per_pop out of range [0, 10000]: %d", c.FoodProdPerPop)
	}
	if c.FoodConsPerPop < 0 || c.FoodConsPerPop > 10000 {
		return fmt.Errorf("food_cons_per_pop out of range [0, 10000]: %d", c.FoodConsPerPop)
	}
	if c.EnergyProdPerPop < 0 || c.EnergyProdPerPop > 10000 {
		return fmt.Errorf("energy_prod_per_pop out of range [0, 10000]: %d", c.EnergyProdPerPop)
	}
	if c.EnergyConsPerPop < 0 || c.EnergyConsPerPop > 10000 {
		return fmt.Errorf("energy_cons_per_pop out of range [0, 10000]: %d", c.EnergyConsPerPop)
	}
	if c.MaterialsProdBP < 0 || c.MaterialsProdBP > MaxModifierBP {
		return fmt.Errorf("materials_prod_bp out of range [0, %d]: %d", MaxModifierBP, c.MaterialsProdBP)
	}
	if c.PopGrowthBP < 0 || c.PopGrowthBP > 100000 {
		return fmt.Errorf("pop_growth_bp out of range [0, 100000]: %d", c.PopGrowthBP)
	}
	if c.PopDeclineBP < 0 || c.PopDeclineBP > 10000 {
		return fmt.Errorf("pop_decline_bp out of range [0, 10000]: %d", c.PopDeclineBP)
	}
	if c.ShortageStabilityPenalty < 0 || c.ShortageStabilityPenalty > 1000 {
		return fmt.Errorf("shortage_stability_penalty out of range [0, 1000]: %d", c.ShortageStabilityPenalty)
	}
	if c.NormalStabilityRecovery < 0 || c.NormalStabilityRecovery > 1000 {
		return fmt.Errorf("normal_stability_recovery out of range [0, 1000]: %d", c.NormalStabilityRecovery)
	}
	if c.TechModifierBP < 0 || c.TechModifierBP > 10000 {
		return fmt.Errorf("tech_modifier_bp out of range [0, 10000]: %d", c.TechModifierBP)
	}
	return nil
}

func ValidateFaction(f Faction) error {
	if err := ValidateStableKey(f.StableKey); err != nil {
		return err
	}
	if strings.TrimSpace(f.Name) == "" {
		return fmt.Errorf("faction name is required")
	}
	if f.Population < 0 {
		return fmt.Errorf("population must be >= 0")
	}
	if f.Food < 0 {
		return fmt.Errorf("food must be >= 0")
	}
	if f.Energy < 0 {
		return fmt.Errorf("energy must be >= 0")
	}
	if f.Materials < 0 {
		return fmt.Errorf("materials must be >= 0")
	}
	if f.Technology < MinTechnology || f.Technology > MaxTechnology {
		return fmt.Errorf("technology must be between %d and %d", MinTechnology, MaxTechnology)
	}
	if f.Stability < MinStability || f.Stability > MaxStability {
		return fmt.Errorf("stability must be between %d and %d", MinStability, MaxStability)
	}
	if err := validateBP("production_modifiers.food_bp", f.ProductionModifiers.FoodBP); err != nil {
		return err
	}
	if err := validateBP("production_modifiers.energy_bp", f.ProductionModifiers.EnergyBP); err != nil {
		return err
	}
	if err := validateBP("production_modifiers.materials_bp", f.ProductionModifiers.MaterialsBP); err != nil {
		return err
	}
	if err := validateBP("consumption_modifiers.food_bp", f.ConsumptionModifiers.FoodBP); err != nil {
		return err
	}
	if err := validateBP("consumption_modifiers.energy_bp", f.ConsumptionModifiers.EnergyBP); err != nil {
		return err
	}
	return nil
}

func validateBP(label string, bp int64) error {
	if bp < 0 || bp > MaxModifierBP {
		return fmt.Errorf("%s out of range [0, %d]: %d", label, MaxModifierBP, bp)
	}
	return nil
}

func ValidateRelationship(r Relationship) error {
	if err := ValidateStableKey(r.SourceFactionKey); err != nil {
		return fmt.Errorf("invalid source_faction_key: %w", err)
	}
	if err := ValidateStableKey(r.TargetFactionKey); err != nil {
		return fmt.Errorf("invalid target_faction_key: %w", err)
	}
	if r.SourceFactionKey == r.TargetFactionKey {
		return fmt.Errorf("relationship source and target cannot be the same faction")
	}
	if r.Score < MinRelScore || r.Score > MaxRelScore {
		return fmt.Errorf("relationship score out of range [%d, %d]: %d", MinRelScore, MaxRelScore, r.Score)
	}
	if r.Status != "" && !validRelStatuses[r.Status] {
		return fmt.Errorf("invalid relationship status %q", r.Status)
	}
	return nil
}

func ValidateCondition(c *Condition) error {
	if c == nil {
		return nil
	}
	return validateConditionDepth(c, 0)
}

func validateConditionDepth(c *Condition, depth int) error {
	if depth > MaxConditionDepth {
		return fmt.Errorf("condition nesting exceeds max depth %d", MaxConditionDepth)
	}
	comb := strings.ToUpper(strings.TrimSpace(c.Combinator))
	if comb != "" {
		if comb != "AND" && comb != "OR" {
			return fmt.Errorf("invalid condition combinator %q: must be AND or OR", c.Combinator)
		}
		if len(c.Children) == 0 {
			return fmt.Errorf("combinator %s must have at least one child condition", comb)
		}
		for i := range c.Children {
			if err := validateConditionDepth(&c.Children[i], depth+1); err != nil {
				return err
			}
		}
		return nil
	}

	if len(c.Children) > 0 {
		return fmt.Errorf("leaf condition cannot have children without combinator")
	}

	scope := strings.ToLower(strings.TrimSpace(c.Scope))
	if scope == "" {
		scope = "faction"
	}
	switch scope {
	case "faction":
		if !validFactionFields[c.Field] {
			return fmt.Errorf("invalid faction condition field %q", c.Field)
		}
	case "relationship":
		if c.Field != "score" {
			return fmt.Errorf("invalid relationship condition field %q: must be score", c.Field)
		}
		if !strings.Contains(c.TargetKey, "->") {
			return fmt.Errorf("relationship condition target_key must be formatted as source->target")
		}
	case "global":
		if !validGlobalFields[c.Field] {
			return fmt.Errorf("invalid global condition field %q", c.Field)
		}
	default:
		return fmt.Errorf("invalid condition scope %q", c.Scope)
	}

	if _, err := NormalizeOperator(c.Operator); err != nil {
		return err
	}

	// Range sanity checks per field
	switch c.Field {
	case "technology":
		if c.Value < -10000 || c.Value > 10000 {
			return fmt.Errorf("condition value out of range for technology: %d", c.Value)
		}
	case "stability":
		if c.Value < -10000 || c.Value > 10000 {
			return fmt.Errorf("condition value out of range for stability: %d", c.Value)
		}
	case "score":
		if c.Value < -1000 || c.Value > 1000 {
			return fmt.Errorf("condition value out of range for relationship score: %d", c.Value)
		}
	case "tick":
		if c.Value < 0 {
			return fmt.Errorf("condition value for tick must be >= 0")
		}
	}

	return nil
}

func ValidateRule(r Rule) error {
	if err := ValidateStableKey(r.StableKey); err != nil {
		return err
	}
	if strings.TrimSpace(r.Name) == "" {
		return fmt.Errorf("rule name is required")
	}
	if r.Priority < -100000 || r.Priority > 100000 {
		return fmt.Errorf("rule priority out of range [-100000, 100000]")
	}
	if err := ValidateCondition(r.Condition); err != nil {
		return fmt.Errorf("invalid rule condition: %w", err)
	}
	e := r.Effects
	if e.FoodProdPerPopDelta < -10000 || e.FoodProdPerPopDelta > 10000 ||
		e.FoodConsPerPopDelta < -10000 || e.FoodConsPerPopDelta > 10000 ||
		e.EnergyProdPerPopDelta < -10000 || e.EnergyProdPerPopDelta > 10000 ||
		e.EnergyConsPerPopDelta < -10000 || e.EnergyConsPerPopDelta > 10000 ||
		e.MaterialsProdBPDelta < -MaxModifierBP || e.MaterialsProdBPDelta > MaxModifierBP ||
		e.PopGrowthBPDelta < -100000 || e.PopGrowthBPDelta > 100000 ||
		e.PopDeclineBPDelta < -10000 || e.PopDeclineBPDelta > 10000 ||
		e.ShortageStabilityPenaltyDelta < -1000 || e.ShortageStabilityPenaltyDelta > 1000 ||
		e.NormalStabilityRecoveryDelta < -1000 || e.NormalStabilityRecoveryDelta > 1000 ||
		e.TechModifierBPDelta < -10000 || e.TechModifierBPDelta > 10000 ||
		e.TechDelta < -1000 || e.TechDelta > 1000 {
		return fmt.Errorf("rule effect delta out of allowed bounds")
	}
	return nil
}

func ValidateEventEffects(e EventEffects) error {
	if e.TargetFactionKey != "" && e.TargetFactionKey != "*" {
		if err := ValidateStableKey(e.TargetFactionKey); err != nil {
			return fmt.Errorf("invalid target_faction_key: %w", err)
		}
	}
	if e.TechnologyDelta < -1000 || e.TechnologyDelta > 1000 {
		return fmt.Errorf("technology_delta out of range [-1000, 1000]")
	}
	if e.StabilityDelta < -1000 || e.StabilityDelta > 1000 {
		return fmt.Errorf("stability_delta out of range [-1000, 1000]")
	}
	for _, rc := range e.RelationshipChanges {
		if err := ValidateStableKey(rc.SourceFactionKey); err != nil {
			return fmt.Errorf("invalid relationship effect source_faction_key: %w", err)
		}
		if err := ValidateStableKey(rc.TargetFactionKey); err != nil {
			return fmt.Errorf("invalid relationship effect target_faction_key: %w", err)
		}
		if rc.SourceFactionKey == rc.TargetFactionKey {
			return fmt.Errorf("relationship effect cannot target same faction")
		}
		if rc.ScoreDelta < -200 || rc.ScoreDelta > 200 {
			return fmt.Errorf("relationship score_delta out of range [-200, 200]")
		}
		if rc.NewStatus != "" && !validRelStatuses[rc.NewStatus] {
			return fmt.Errorf("invalid relationship status %q", rc.NewStatus)
		}
	}
	return nil
}

func ValidateScheduledEvent(ev ScheduledEvent) error {
	if err := ValidateStableKey(ev.StableKey); err != nil {
		return err
	}
	if strings.TrimSpace(ev.Name) == "" {
		return fmt.Errorf("event name is required")
	}
	if ev.TriggerTick < 0 {
		return fmt.Errorf("trigger_tick must be >= 0")
	}
	return ValidateEventEffects(ev.Effects)
}

func ValidateConditionalEvent(ev ConditionalEvent) error {
	if err := ValidateStableKey(ev.StableKey); err != nil {
		return err
	}
	if strings.TrimSpace(ev.Name) == "" {
		return fmt.Errorf("event name is required")
	}
	if err := ValidateCondition(&ev.Condition); err != nil {
		return fmt.Errorf("invalid event condition: %w", err)
	}
	return ValidateEventEffects(ev.Effects)
}
