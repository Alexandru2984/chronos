package engine

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var stableIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// FieldError describes a validation failure for a specific field.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ValidationError aggregates one or more field validation failures.
type ValidationError struct {
	Errors []FieldError `json:"errors"`
}

func (v *ValidationError) Error() string {
	if len(v.Errors) == 0 {
		return "validation failed"
	}
	parts := make([]string, 0, len(v.Errors))
	for _, e := range v.Errors {
		parts = append(parts, e.Field+": "+e.Message)
	}
	return "validation failed: " + strings.Join(parts, "; ")
}

func (v *ValidationError) add(field, format string, args ...any) {
	v.Errors = append(v.Errors, FieldError{Field: field, Message: fmt.Sprintf(format, args...)})
}

// ValidStableID reports whether id is a valid stable identifier.
func ValidStableID(id string) bool {
	return stableIDPattern.MatchString(id)
}

// ValidateState validates all ranges and referential integrity of a state.
func ValidateState(s *State) error {
	ve := &ValidationError{}
	validateStateInto(s, ve)
	if len(ve.Errors) > 0 {
		return ve
	}
	return nil
}

func validateStateInto(s *State, ve *ValidationError) {
	if s == nil {
		ve.add("state", "must not be null")
		return
	}
	if s.Tick < 0 {
		ve.add("tick", "must be >= 0")
	}
	seen := make(map[string]bool, len(s.Factions))
	for i, f := range s.Factions {
		prefix := fmt.Sprintf("factions[%d]", i)
		if !ValidStableID(f.ID) {
			ve.add(prefix+".id", "must match %s", stableIDPattern.String())
		}
		if seen[f.ID] {
			ve.add(prefix+".id", "duplicate faction id %q", f.ID)
		}
		seen[f.ID] = true
		if strings.TrimSpace(f.Name) == "" {
			ve.add(prefix+".name", "must not be empty")
		}
		if len(f.Name) > 120 {
			ve.add(prefix+".name", "must be at most 120 characters")
		}
		if len(f.Description) > 4000 {
			ve.add(prefix+".description", "must be at most 4000 characters")
		}
		if f.Population < 0 || f.Population > MaxPopulation {
			ve.add(prefix+".population", "must be between 0 and %d", MaxPopulation)
		}
		if f.Food < 0 || f.Food > MaxResource {
			ve.add(prefix+".food", "must be between 0 and %d", MaxResource)
		}
		if f.Energy < 0 || f.Energy > MaxResource {
			ve.add(prefix+".energy", "must be between 0 and %d", MaxResource)
		}
		if f.Materials < 0 || f.Materials > MaxResource {
			ve.add(prefix+".materials", "must be between 0 and %d", MaxResource)
		}
		if f.Technology < 0 || f.Technology > MaxTechnology {
			ve.add(prefix+".technology", "must be between 0 and %d", MaxTechnology)
		}
		if f.Stability < 0 || f.Stability > MaxStability {
			ve.add(prefix+".stability", "must be between 0 and %d", MaxStability)
		}
		validateModifiers(prefix+".production_modifiers", f.ProductionModifiers, ve)
		validateModifiers(prefix+".consumption_modifiers", f.ConsumptionModifiers, ve)
	}
	relSeen := make(map[string]bool, len(s.Relationships))
	for i, r := range s.Relationships {
		prefix := fmt.Sprintf("relationships[%d]", i)
		if !seen[r.Source] {
			ve.add(prefix+".source", "unknown faction %q", r.Source)
		}
		if !seen[r.Target] {
			ve.add(prefix+".target", "unknown faction %q", r.Target)
		}
		if r.Source == r.Target {
			ve.add(prefix+".target", "source and target must differ")
		}
		key := r.Source + "\x00" + r.Target
		if relSeen[key] {
			ve.add(prefix, "duplicate relationship %s -> %s", r.Source, r.Target)
		}
		relSeen[key] = true
		if r.Score < MinScore || r.Score > MaxScore {
			ve.add(prefix+".score", "must be between %d and %d", MinScore, MaxScore)
		}
		if r.Status != "" && r.Status != StatusForScore(r.Score) {
			ve.add(prefix+".status", "must be %q for score %d", StatusForScore(r.Score), r.Score)
		}
	}
}

func validateModifiers(field string, m Modifiers, ve *ValidationError) {
	for _, f := range []struct {
		name string
		v    int64
	}{{"food", m.Food}, {"energy", m.Energy}, {"materials", m.Materials}} {
		if f.v < -100 || f.v > 1000 {
			ve.add(field+"."+f.name, "must be between -100 and 1000")
		}
	}
}

// StatusForScore derives the diplomatic status from the relationship score.
func StatusForScore(score int64) string {
	switch {
	case score > 0:
		return "cooperation"
	case score < 0:
		return "hostility"
	default:
		return "neutral"
	}
}

// NormalizeState sorts factions and relationships and canonicalizes statuses.
func NormalizeState(s *State) {
	sort.SliceStable(s.Factions, func(i, j int) bool { return s.Factions[i].ID < s.Factions[j].ID })
	for i := range s.Factions {
		if s.Factions[i].Description == "" {
			s.Factions[i].Description = ""
		}
	}
	sort.SliceStable(s.Relationships, func(i, j int) bool {
		if s.Relationships[i].Source != s.Relationships[j].Source {
			return s.Relationships[i].Source < s.Relationships[j].Source
		}
		return s.Relationships[i].Target < s.Relationships[j].Target
	})
	for i := range s.Relationships {
		s.Relationships[i].Status = StatusForScore(s.Relationships[i].Score)
	}
}

// ValidateRules checks ranges, identifiers, priorities and conditions of a rule set.
func ValidateRules(r Rules) error {
	ve := &ValidationError{}
	validateRulesInto(r, ve)
	if len(ve.Errors) > 0 {
		return ve
	}
	return nil
}

func validateRulesInto(r Rules, ve *ValidationError) {
	rateFields := []struct {
		name string
		v    int64
		max  int64
	}{
		{"food_production_per_pop", r.FoodProductionPerPop, 1000},
		{"food_consumption_per_pop", r.FoodConsumptionPerPop, 1000},
		{"energy_production_per_pop", r.EnergyProductionPerPop, 1000},
		{"energy_consumption_per_pop", r.EnergyConsumptionPerPop, 1000},
		{"materials_per_ten_pop", r.MaterialsPerTenPop, 1000},
		{"growth_basis_points", r.GrowthBasisPoints, 10000},
		{"decline_basis_points", r.DeclineBasisPoints, 10000},
		{"shortage_stability_penalty", r.ShortageStabilityPenalty, 1000},
		{"normal_stability_recovery", r.NormalStabilityRecovery, 1000},
		{"tech_growth_basis_points", r.TechGrowthBasisPoints, 10000},
	}
	for _, f := range rateFields {
		if f.v < 0 || f.v > f.max {
			ve.add("rules."+f.name, "must be between 0 and %d", f.max)
		}
	}
	seen := map[string]bool{}
	for i, cr := range r.ConditionalRules {
		prefix := fmt.Sprintf("rules.conditional_rules[%d]", i)
		if !ValidStableID(cr.ID) {
			ve.add(prefix+".id", "must match %s", stableIDPattern.String())
		}
		if seen[cr.ID] {
			ve.add(prefix+".id", "duplicate rule id %q", cr.ID)
		}
		seen[cr.ID] = true
		if strings.TrimSpace(cr.Name) == "" {
			ve.add(prefix+".name", "must not be empty")
		}
		if len(cr.Name) > 120 {
			ve.add(prefix+".name", "must be at most 120 characters")
		}
		if cr.Priority < -1000 || cr.Priority > 1000 {
			ve.add(prefix+".priority", "must be between -1000 and 1000")
		}
		validateCondition(prefix+".condition", cr.Condition, 0, ve)
		validateRuleEffects(prefix+".effects", cr.Effects, ve)
	}
}

func validateRuleEffects(field string, e RuleEffects, ve *ValidationError) {
	checks := []struct {
		name string
		v    int64
		min  int64
		max  int64
	}{
		{"food_production_bonus", e.FoodProductionBonus, -MaxResource, MaxResource},
		{"energy_production_bonus", e.EnergyProductionBonus, -MaxResource, MaxResource},
		{"materials_production_bonus", e.MaterialsProductionBonus, -MaxResource, MaxResource},
		{"food_consumption_delta", e.FoodConsumptionDelta, -MaxResource, MaxResource},
		{"energy_consumption_delta", e.EnergyConsumptionDelta, -MaxResource, MaxResource},
		{"technology_delta", e.TechnologyDelta, -1000, 1000},
		{"stability_delta", e.StabilityDelta, -1000, 1000},
		{"growth_basis_points_delta", e.GrowthBasisPointsDelta, -10000, 10000},
		{"decline_basis_points_delta", e.DeclineBasisPointsDelta, -10000, 10000},
	}
	for _, c := range checks {
		if c.v < c.min || c.v > c.max {
			ve.add(field+"."+c.name, "must be between %d and %d", c.min, c.max)
		}
	}
}

// MaxConditionDepth bounds nesting of declarative conditions.
const MaxConditionDepth = 4

var comparisonMetrics = map[string]bool{
	"population": true, "food": true, "energy": true, "materials": true,
	"technology": true, "stability": true,
	"total_population": true, "total_food": true, "total_energy": true,
	"total_materials": true, "avg_stability": true, "min_stability": true, "max_stability": true,
	"relationship_score": true,
}

var comparisonOps = map[string]bool{OpGT: true, OpGTE: true, OpLT: true, OpLTE: true, OpEQ: true, OpNEQ: true}

func validateCondition(field string, c Condition, depth int, ve *ValidationError) {
	if depth > MaxConditionDepth {
		ve.add(field, "maximum nesting depth %d exceeded", MaxConditionDepth)
		return
	}
	switch c.Type {
	case "comparison":
		if !comparisonOps[c.Operator] {
			ve.add(field+".operator", "must be one of gt, gte, lt, lte, eq, neq")
		}
		if !comparisonMetrics[c.Metric] {
			ve.add(field+".metric", "unsupported metric %q", c.Metric)
		}
		if c.Metric == "relationship_score" {
			if c.Source == "" || c.Target == "" {
				ve.add(field, "relationship_score requires source and target")
			}
		} else {
			if c.Quantifier != "" && c.Quantifier != "any" && c.Quantifier != "all" {
				ve.add(field+".quantifier", "must be \"any\" or \"all\"")
			}
		}
		if c.FactionID != "" && c.FactionID != "*" && !ValidStableID(c.FactionID) {
			ve.add(field+".faction_id", "must be a stable id or \"*\"")
		}
		for _, child := range c.Conditions {
			_ = child
			ve.add(field+".conditions", "not allowed on a comparison")
			break
		}
	case "group":
		if c.Operator != "and" && c.Operator != "or" {
			ve.add(field+".operator", "must be \"and\" or \"or\"")
		}
		if len(c.Conditions) == 0 {
			ve.add(field+".conditions", "must contain at least one condition")
		}
		if len(c.Conditions) > 32 {
			ve.add(field+".conditions", "must contain at most 32 conditions")
		}
		for i, child := range c.Conditions {
			validateCondition(fmt.Sprintf("%s.conditions[%d]", field, i), child, depth+1, ve)
		}
	default:
		ve.add(field+".type", "must be \"comparison\" or \"group\"")
	}
}

// ValidateEvent validates an event definition. currentTick is used to reject
// scheduled events that can no longer fire.
func ValidateEvent(e Event, currentTick int64) error {
	ve := &ValidationError{}
	validateEventInto(e, currentTick, ve)
	if len(ve.Errors) > 0 {
		return ve
	}
	return nil
}

func validateEventInto(e Event, currentTick int64, ve *ValidationError) {
	if !ValidStableID(e.ID) {
		ve.add("id", "must match %s", stableIDPattern.String())
	}
	if strings.TrimSpace(e.Name) == "" {
		ve.add("name", "must not be empty")
	}
	if len(e.Name) > 120 {
		ve.add("name", "must be at most 120 characters")
	}
	if len(e.Description) > 4000 {
		ve.add("description", "must be at most 4000 characters")
	}
	if e.TargetFactionID != "" && e.TargetFactionID != "*" && !ValidStableID(e.TargetFactionID) {
		ve.add("target_faction_id", "must be a stable id, \"*\", or empty")
	}
	if e.ChanceBasisPoints < 0 || e.ChanceBasisPoints > 10000 {
		ve.add("chance_basis_points", "must be between 0 and 10000")
	}
	switch e.TriggerType {
	case TriggerScheduled:
		if e.ScheduledTick < 1 {
			ve.add("scheduled_tick", "must be >= 1")
		}
		if currentTick > 0 && e.ScheduledTick <= currentTick {
			ve.add("scheduled_tick", "must be greater than the timeline's current tick %d", currentTick)
		}
		if e.RepeatEvery < 0 {
			ve.add("repeat_every", "must be >= 0")
		}
		if e.RepeatEvery > 0 && e.RepeatEvery > 1_000_000 {
			ve.add("repeat_every", "must be <= 1000000")
		}
	case TriggerConditional:
		if e.Condition == nil {
			ve.add("condition", "is required for conditional events")
		} else {
			validateCondition("condition", *e.Condition, 0, ve)
		}
		if e.ScheduledTick != 0 {
			ve.add("scheduled_tick", "must be 0 for conditional events")
		}
		if e.RepeatEvery != 0 {
			ve.add("repeat_every", "must be 0 for conditional events; use one_time")
		}
	default:
		ve.add("trigger_type", "must be \"scheduled\" or \"conditional\"")
	}
	validateEventEffect("effects", e.Effects, ve)
	if e.CreatedAtTick < 0 {
		ve.add("created_at_tick", "must be >= 0")
	}
}

func validateEventEffect(field string, e EventEffect, ve *ValidationError) {
	checks := []struct {
		name string
		v    int64
		min  int64
		max  int64
	}{
		{"food_delta", e.FoodDelta, -MaxResource, MaxResource},
		{"energy_delta", e.EnergyDelta, -MaxResource, MaxResource},
		{"materials_delta", e.MaterialsDelta, -MaxResource, MaxResource},
		{"population_delta", e.PopulationDelta, -MaxPopulation, MaxPopulation},
		{"technology_delta", e.TechnologyDelta, -1000, 1000},
		{"stability_delta", e.StabilityDelta, -1000, 1000},
	}
	for _, c := range checks {
		if c.v < c.min || c.v > c.max {
			ve.add(field+"."+c.name, "must be between %d and %d", c.min, c.max)
		}
	}
	if len(e.RelationshipDeltas) > 100 {
		ve.add(field+".relationship_deltas", "must contain at most 100 entries")
	}
	seen := map[string]bool{}
	for i, rd := range e.RelationshipDeltas {
		prefix := fmt.Sprintf("%s.relationship_deltas[%d]", field, i)
		if !ValidStableID(rd.Source) {
			ve.add(prefix+".source", "must be a stable id")
		}
		if !ValidStableID(rd.Target) {
			ve.add(prefix+".target", "must be a stable id")
		}
		if rd.Source == rd.Target {
			ve.add(prefix+".target", "source and target must differ")
		}
		if rd.Delta < -200 || rd.Delta > 200 {
			ve.add(prefix+".delta", "must be between -200 and 200")
		}
		key := rd.Source + "\x00" + rd.Target
		if seen[key] {
			ve.add(prefix, "duplicate relationship delta for %s -> %s", rd.Source, rd.Target)
		}
		seen[key] = true
	}
}

// ValidateConfig validates rules and events, including uniqueness of event IDs.
func ValidateConfig(cfg Config) error {
	ve := &ValidationError{}
	validateRulesInto(cfg.Rules, ve)
	seen := map[string]bool{}
	for i, ev := range cfg.Events {
		prefix := fmt.Sprintf("events[%d]", i)
		evVE := &ValidationError{}
		validateEventInto(ev, 0, evVE)
		for _, fe := range evVE.Errors {
			ve.Errors = append(ve.Errors, FieldError{Field: prefix + "." + fe.Field, Message: fe.Message})
		}
		if seen[ev.ID] {
			ve.add(prefix+".id", "duplicate event id %q", ev.ID)
		}
		seen[ev.ID] = true
	}
	if len(ve.Errors) > 0 {
		return ve
	}
	return nil
}
