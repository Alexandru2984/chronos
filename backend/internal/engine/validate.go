package engine

import (
	"fmt"
	"regexp"
	"strings"

	"chronos/backend/internal/domain"
)

var validIdentifierRe = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

const (
	MaxConditionDepth = 5
	MaxRateBps        = 1_000_000 // 100 units per population unit
	MaxGrowthBps      = 10_000    // 100% per tick
	MaxStabilityDelta = 1_000
	MaxTechModBps     = 10_000
)

var validConditionFields = map[string]bool{
	"population":         true,
	"food":               true,
	"energy":             true,
	"materials":          true,
	"technology":         true,
	"stability":          true,
	"allies_count":       true,
	"hostiles_count":     true,
	"tick":               true,
	"total_population":   true,
	"total_food":         true,
	"total_energy":       true,
	"total_materials":    true,
	"average_stability":  true,
	"average_technology": true,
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

var validRuleParameters = map[string]struct {
	min int64
	max int64
}{
	"food_production_bps":             {0, MaxRateBps},
	"food_consumption_bps":            {0, MaxRateBps},
	"energy_production_bps":           {0, MaxRateBps},
	"energy_consumption_bps":          {0, MaxRateBps},
	"materials_production_bps":        {0, MaxRateBps},
	"materials_consumption_bps":       {0, MaxRateBps},
	"population_growth_bps":           {0, MaxGrowthBps},
	"shortage_population_decline_bps": {0, MaxGrowthBps},
	"shortage_stability_penalty":      {0, MaxStabilityDelta},
	"normal_stability_recovery":       {0, MaxStabilityDelta},
	"tech_production_modifier_bps":    {-MaxTechModBps, MaxTechModBps},
	"tech_consumption_reduction_bps":  {-MaxTechModBps, MaxTechModBps},
}

var validEffectTypes = map[string]bool{
	"food_delta":         true,
	"energy_delta":       true,
	"materials_delta":    true,
	"population_delta":   true,
	"technology_delta":   true,
	"stability_delta":    true,
	"relationship_delta": true,
}

// DefaultBaseRules returns the exact default simulation rules specified in Section 8.1.
func DefaultBaseRules() domain.BaseRules {
	return domain.BaseRules{
		FoodProductionBps:            20000, // 2 units per population unit per tick
		FoodConsumptionBps:           10000, // 1 unit per population unit per tick
		EnergyProductionBps:          10000, // 1 unit per population unit per tick
		EnergyConsumptionBps:         10000, // 1 unit per population unit per tick
		MaterialsProductionBps:       1000,  // floor(population * 1000 / 10000) == floor(population / 10)
		MaterialsConsumptionBps:      0,
		PopulationGrowthBps:          100, // 100 basis points (1.00%) per tick
		ShortagePopulationDeclineBps: 200, // 200 basis points (2.00%) per tick
		ShortageStabilityPenalty:     20,  // 20 points per tick
		NormalStabilityRecovery:      5,   // 5 points per tick
		TechProductionModifierBps:    0,
		TechConsumptionReductionBps:  0,
	}
}

// DefaultRuleSet returns a validated RuleSet with Section 8.1 defaults and no conditional rules.
func DefaultRuleSet() domain.RuleSet {
	return domain.RuleSet{
		BaseRules:        DefaultBaseRules(),
		ConditionalRules: []domain.ConditionalRule{},
	}
}

// ValidateIdentifier ensures a stable ID is non-empty and restricted to safe ASCII slug characters.
func ValidateIdentifier(id, label string) error {
	if !validIdentifierRe.MatchString(id) {
		return fmt.Errorf("invalid %s identifier %q: must match [a-zA-Z0-9_-]{1,64}", label, id)
	}
	return nil
}

// ValidateModifiers ensures resource modifiers remain within [-10000, 100000] bps.
func ValidateModifiers(m domain.ResourceModifiers, label string) error {
	if m.FoodBps < -10000 || m.FoodBps > 100000 {
		return fmt.Errorf("%s food_bps %d out of range [-10000, 100000]", label, m.FoodBps)
	}
	if m.EnergyBps < -10000 || m.EnergyBps > 100000 {
		return fmt.Errorf("%s energy_bps %d out of range [-10000, 100000]", label, m.EnergyBps)
	}
	if m.MaterialsBps < -10000 || m.MaterialsBps > 100000 {
		return fmt.Errorf("%s materials_bps %d out of range [-10000, 100000]", label, m.MaterialsBps)
	}
	return nil
}

// ValidateFaction checks all numeric boundaries and identifier rules for a faction.
func ValidateFaction(f domain.FactionState) error {
	if err := ValidateIdentifier(f.ID, "faction"); err != nil {
		return err
	}
	name := strings.TrimSpace(f.Name)
	if name == "" || len(name) > 120 {
		return fmt.Errorf("faction %q name must be 1..120 characters", f.ID)
	}
	if f.Population < 0 || f.Population > domain.MaxSimulationValue {
		return fmt.Errorf("faction %q population %d out of range [0, %d]", f.ID, f.Population, domain.MaxSimulationValue)
	}
	if f.Food < 0 || f.Food > domain.MaxSimulationValue {
		return fmt.Errorf("faction %q food %d out of range [0, %d]", f.ID, f.Food, domain.MaxSimulationValue)
	}
	if f.Energy < 0 || f.Energy > domain.MaxSimulationValue {
		return fmt.Errorf("faction %q energy %d out of range [0, %d]", f.ID, f.Energy, domain.MaxSimulationValue)
	}
	if f.Materials < 0 || f.Materials > domain.MaxSimulationValue {
		return fmt.Errorf("faction %q materials %d out of range [0, %d]", f.ID, f.Materials, domain.MaxSimulationValue)
	}
	if f.Technology < 0 || f.Technology > 1000 {
		return fmt.Errorf("faction %q technology %d out of range [0, 1000]", f.ID, f.Technology)
	}
	if f.Stability < 0 || f.Stability > 1000 {
		return fmt.Errorf("faction %q stability %d out of range [0, 1000]", f.ID, f.Stability)
	}
	if err := ValidateModifiers(f.ProductionModifiers, "production_modifiers"); err != nil {
		return err
	}
	if err := ValidateModifiers(f.ConsumptionModifiers, "consumption_modifiers"); err != nil {
		return err
	}
	return nil
}

// ValidateFactionsAndRelationships validates uniqueness of factions and integrity of relationships.
func ValidateFactionsAndRelationships(factions []domain.FactionState, rels []domain.RelationshipState) error {
	if len(factions) == 0 {
		return fmt.Errorf("at least one faction is required")
	}
	if len(factions) > 100 {
		return fmt.Errorf("maximum 100 factions per universe")
	}
	seenFactions := make(map[string]bool, len(factions))
	for _, f := range factions {
		if err := ValidateFaction(f); err != nil {
			return err
		}
		if seenFactions[f.ID] {
			return fmt.Errorf("duplicate faction identifier %q", f.ID)
		}
		seenFactions[f.ID] = true
	}

	seenPairs := make(map[string]bool, len(rels))
	for _, r := range rels {
		if !seenFactions[r.SourceFactionID] {
			return fmt.Errorf("relationship references unknown source faction %q", r.SourceFactionID)
		}
		if !seenFactions[r.TargetFactionID] {
			return fmt.Errorf("relationship references unknown target faction %q", r.TargetFactionID)
		}
		if r.SourceFactionID == r.TargetFactionID {
			return fmt.Errorf("relationship cannot link faction %q to itself", r.SourceFactionID)
		}
		if r.Score < -100 || r.Score > 100 {
			return fmt.Errorf("relationship score %d out of range [-100, 100]", r.Score)
		}
		if r.Status != "cooperative" && r.Status != "neutral" && r.Status != "hostile" {
			return fmt.Errorf("invalid relationship status %q", r.Status)
		}
		pairKey := r.SourceFactionID + "->" + r.TargetFactionID
		if seenPairs[pairKey] {
			return fmt.Errorf("duplicate relationship %s", pairKey)
		}
		seenPairs[pairKey] = true
	}
	return nil
}

// ValidateConditionNode validates a declarative condition tree (logical AND/OR and leaf predicates).
func ValidateConditionNode(node domain.ConditionNode, depth int) error {
	if depth > MaxConditionDepth {
		return fmt.Errorf("condition tree exceeds maximum nesting depth of %d", MaxConditionDepth)
	}
	if node.LogicalOp != "" {
		if node.LogicalOp != "AND" && node.LogicalOp != "OR" {
			return fmt.Errorf("invalid logical operator %q: must be AND or OR", node.LogicalOp)
		}
		if node.Field != "" || node.Operator != "" {
			return fmt.Errorf("composite condition node with logical_op %q cannot also define leaf field/operator", node.LogicalOp)
		}
		if len(node.Conditions) == 0 || len(node.Conditions) > 32 {
			return fmt.Errorf("composite condition group must contain 1..32 child conditions")
		}
		for i, child := range node.Conditions {
			if err := ValidateConditionNode(child, depth+1); err != nil {
				return fmt.Errorf("condition[%d]: %w", i, err)
			}
		}
		return nil
	}

	if len(node.Conditions) > 0 {
		return fmt.Errorf("condition group with child conditions must specify logical_op (AND or OR)")
	}
	if !validConditionFields[node.Field] {
		return fmt.Errorf("invalid condition field %q", node.Field)
	}
	if !validOperators[node.Operator] {
		return fmt.Errorf("invalid comparison operator %q", node.Operator)
	}
	if node.Value < -domain.MaxSimulationValue || node.Value > domain.MaxSimulationValue {
		return fmt.Errorf("condition value %d out of allowed bounds", node.Value)
	}
	if node.FactionID != "" {
		if err := ValidateIdentifier(node.FactionID, "condition faction"); err != nil {
			return err
		}
	}
	return nil
}

// ValidateBaseRules checks that all base simulation rates fall within valid ranges.
func ValidateBaseRules(b domain.BaseRules) error {
	checks := []struct {
		name string
		val  int64
	}{
		{"food_production_bps", b.FoodProductionBps},
		{"food_consumption_bps", b.FoodConsumptionBps},
		{"energy_production_bps", b.EnergyProductionBps},
		{"energy_consumption_bps", b.EnergyConsumptionBps},
		{"materials_production_bps", b.MaterialsProductionBps},
		{"materials_consumption_bps", b.MaterialsConsumptionBps},
		{"population_growth_bps", b.PopulationGrowthBps},
		{"shortage_population_decline_bps", b.ShortagePopulationDeclineBps},
		{"shortage_stability_penalty", b.ShortageStabilityPenalty},
		{"normal_stability_recovery", b.NormalStabilityRecovery},
		{"tech_production_modifier_bps", b.TechProductionModifierBps},
		{"tech_consumption_reduction_bps", b.TechConsumptionReductionBps},
	}
	for _, c := range checks {
		bounds := validRuleParameters[c.name]
		if c.val < bounds.min || c.val > bounds.max {
			return fmt.Errorf("base rule %s value %d out of range [%d, %d]", c.name, c.val, bounds.min, bounds.max)
		}
	}
	return nil
}

// ValidateRuleSet validates base simulation rules and all declarative conditional rules.
func ValidateRuleSet(rs domain.RuleSet) error {
	if err := ValidateBaseRules(rs.BaseRules); err != nil {
		return err
	}
	if len(rs.ConditionalRules) > 100 {
		return fmt.Errorf("maximum 100 conditional rules allowed")
	}
	seenIDs := make(map[string]bool, len(rs.ConditionalRules))
	for i, cr := range rs.ConditionalRules {
		if err := ValidateIdentifier(cr.ID, "rule"); err != nil {
			return fmt.Errorf("conditional_rules[%d]: %w", i, err)
		}
		if seenIDs[cr.ID] {
			return fmt.Errorf("duplicate conditional rule identifier %q", cr.ID)
		}
		seenIDs[cr.ID] = true
		if strings.TrimSpace(cr.Name) == "" || len(cr.Name) > 160 {
			return fmt.Errorf("rule %q name must be 1..160 characters", cr.ID)
		}
		if cr.Priority < -10000 || cr.Priority > 10000 {
			return fmt.Errorf("rule %q priority %d out of range [-10000, 10000]", cr.ID, cr.Priority)
		}
		if err := ValidateConditionNode(cr.Condition, 0); err != nil {
			return fmt.Errorf("rule %q condition: %w", cr.ID, err)
		}
		if len(cr.Actions) == 0 || len(cr.Actions) > 16 {
			return fmt.Errorf("rule %q must define 1..16 actions", cr.ID)
		}
		for j, act := range cr.Actions {
			bounds, ok := validRuleParameters[act.Parameter]
			if !ok {
				return fmt.Errorf("rule %q action[%d] references invalid parameter %q", cr.ID, j, act.Parameter)
			}
			if act.Operation != "add" && act.Operation != "set" {
				return fmt.Errorf("rule %q action[%d] has invalid operation %q (expected add or set)", cr.ID, j, act.Operation)
			}
			if act.Operation == "set" && (act.Value < bounds.min || act.Value > bounds.max) {
				return fmt.Errorf("rule %q action[%d] set value %d out of range [%d, %d]", cr.ID, j, act.Value, bounds.min, bounds.max)
			}
			if act.Operation == "add" && (act.Value < -MaxRateBps || act.Value > MaxRateBps) {
				return fmt.Errorf("rule %q action[%d] add delta %d out of range [%d, %d]", cr.ID, j, act.Value, -MaxRateBps, MaxRateBps)
			}
		}
	}
	return nil
}

// ValidateEvent validates a scheduled or conditional event definition.
func ValidateEvent(ev domain.TimelineEvent) error {
	if err := ValidateIdentifier(ev.ID, "event"); err != nil {
		return err
	}
	if strings.TrimSpace(ev.Name) == "" || len(ev.Name) > 160 {
		return fmt.Errorf("event %q name must be 1..160 characters", ev.ID)
	}
	switch ev.EventType {
	case "scheduled":
		if ev.Trigger.TargetTick < 1 || ev.Trigger.TargetTick > 10_000_000 {
			return fmt.Errorf("scheduled event %q target_tick %d must be between 1 and 10000000", ev.ID, ev.Trigger.TargetTick)
		}
		if ev.Trigger.Condition != nil {
			return fmt.Errorf("scheduled event %q cannot specify a conditional predicate", ev.ID)
		}
	case "conditional":
		if ev.Trigger.Condition == nil {
			return fmt.Errorf("conditional event %q must specify trigger.condition", ev.ID)
		}
		if ev.Trigger.MinTick < 0 || ev.Trigger.MinTick > 10_000_000 {
			return fmt.Errorf("conditional event %q min_tick %d out of range", ev.ID, ev.Trigger.MinTick)
		}
		if err := ValidateConditionNode(*ev.Trigger.Condition, 0); err != nil {
			return fmt.Errorf("conditional event %q trigger: %w", ev.ID, err)
		}
	default:
		return fmt.Errorf("event %q has invalid event_type %q (expected scheduled or conditional)", ev.ID, ev.EventType)
	}

	if len(ev.Effects) == 0 || len(ev.Effects) > 32 {
		return fmt.Errorf("event %q must define 1..32 effects", ev.ID)
	}
	for i, eff := range ev.Effects {
		if !validEffectTypes[eff.Type] {
			return fmt.Errorf("event %q effect[%d] has invalid type %q", ev.ID, i, eff.Type)
		}
		if eff.Delta < -domain.MaxSimulationValue || eff.Delta > domain.MaxSimulationValue {
			return fmt.Errorf("event %q effect[%d] delta out of range", ev.ID, i)
		}
		if eff.RandomVariance < 0 || eff.RandomVariance > domain.MaxSimulationValue {
			return fmt.Errorf("event %q effect[%d] random_variance must be >= 0", ev.ID, i)
		}
		if eff.Type == "relationship_delta" {
			if err := ValidateIdentifier(eff.SourceFactionID, "effect source_faction"); err != nil {
				return fmt.Errorf("event %q effect[%d]: %w", ev.ID, i, err)
			}
			if err := ValidateIdentifier(eff.TargetFactionID, "effect target_faction"); err != nil {
				return fmt.Errorf("event %q effect[%d]: %w", ev.ID, i, err)
			}
			if eff.SourceFactionID == eff.TargetFactionID {
				return fmt.Errorf("event %q effect[%d] relationship_delta requires distinct source and target factions", ev.ID, i)
			}
		} else {
			if eff.TargetFactionID != "*" {
				if err := ValidateIdentifier(eff.TargetFactionID, "effect target_faction"); err != nil {
					return fmt.Errorf("event %q effect[%d]: %w", ev.ID, i, err)
				}
			}
		}
	}
	return nil
}

// ValidateCanonicalWorldState verifies all bounds and structural invariants on a canonical snapshot state.
func ValidateCanonicalWorldState(ws domain.CanonicalWorldState) error {
	if ws.SchemaVersion != domain.SchemaVersion {
		return fmt.Errorf("unsupported world state schema_version %d", ws.SchemaVersion)
	}
	if ws.Tick < 0 {
		return fmt.Errorf("world state tick %d must be >= 0", ws.Tick)
	}
	factions := make([]domain.FactionState, len(ws.Factions))
	for i, cf := range ws.Factions {
		factions[i] = domain.FactionState{
			ID:                   cf.ID,
			Name:                 cf.Name,
			Population:           cf.Population,
			Food:                 cf.Food,
			Energy:               cf.Energy,
			Materials:            cf.Materials,
			Technology:           cf.Technology,
			Stability:            cf.Stability,
			Shortage:             cf.Shortage,
			ProductionModifiers:  cf.ProductionModifiers,
			ConsumptionModifiers: cf.ConsumptionModifiers,
		}
	}
	return ValidateFactionsAndRelationships(factions, ws.Relationships)
}
