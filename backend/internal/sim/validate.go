package sim

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// FieldError locates one invalid value.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ValidationError carries every problem found.
type ValidationError []FieldError

func (v ValidationError) Error() string {
	parts := make([]string, len(v))
	for i, e := range v {
		parts[i] = e.Field + ": " + e.Message
	}
	return "validation failed: " + strings.Join(parts, "; ")
}

// keyPattern constrains stable identifiers chosen by users.
var keyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,47}$`)

const maxProblems = 25

type validator struct {
	problems ValidationError
	factions map[string]bool
}

func (v *validator) add(field, format string, args ...any) {
	if len(v.problems) < maxProblems {
		v.problems = append(v.problems, FieldError{Field: field, Message: fmt.Sprintf(format, args...)})
	}
}

func (v *validator) err() error {
	if len(v.problems) == 0 {
		return nil
	}
	return v.problems
}

func (v *validator) between(field string, value, low, high int64) {
	if value < low || value > high {
		v.add(field, "must be between %d and %d", low, high)
	}
}

func (v *validator) key(field, value string) {
	if !keyPattern.MatchString(value) {
		v.add(field, "must be 1-48 characters of a-z, 0-9, '-' or '_', starting with a letter or digit")
	}
}

func (v *validator) text(field, value string, required bool, limit int) {
	if required && strings.TrimSpace(value) == "" {
		v.add(field, "is required")
	}
	if utf8.RuneCountInString(value) > limit {
		v.add(field, "must be at most %d characters", limit)
	}
	if strings.ContainsRune(value, 0) || !utf8.ValidString(value) {
		v.add(field, "contains invalid characters")
	}
}

func (v *validator) faction(field, key string) {
	if !v.factions[key] {
		v.add(field, "unknown faction %q", key)
	}
}

func (v *validator) modifiers(field string, m Modifiers) {
	v.between(field+".food", m.Food, 0, MaxModifierBp)
	v.between(field+".energy", m.Energy, 0, MaxModifierBp)
	v.between(field+".materials", m.Materials, 0, MaxModifierBp)
}

type paramSpec struct {
	max   int64
	value func(*Params) *int64
}

// paramSpecs lists every rule parameter with its upper bound. All are >= 0.
var paramSpecs = map[string]paramSpec{
	"foodProductionRate":             {MaxRate, func(p *Params) *int64 { return &p.FoodProductionRate }},
	"foodConsumptionRate":            {MaxRate, func(p *Params) *int64 { return &p.FoodConsumptionRate }},
	"energyProductionRate":           {MaxRate, func(p *Params) *int64 { return &p.EnergyProductionRate }},
	"energyConsumptionRate":          {MaxRate, func(p *Params) *int64 { return &p.EnergyConsumptionRate }},
	"materialsProductionRate":        {MaxRate, func(p *Params) *int64 { return &p.MaterialsProductionRate }},
	"materialsConsumptionRate":       {MaxRate, func(p *Params) *int64 { return &p.MaterialsConsumptionRate }},
	"populationGrowthBp":             {BasisPoints, func(p *Params) *int64 { return &p.PopulationGrowthBp }},
	"shortageDeclineBp":              {BasisPoints, func(p *Params) *int64 { return &p.ShortageDeclineBp }},
	"shortageStabilityPenalty":       {MaxStability, func(p *Params) *int64 { return &p.ShortageStabilityPenalty }},
	"stabilityRecovery":              {MaxStability, func(p *Params) *int64 { return &p.StabilityRecovery }},
	"technologyProductionBpPerLevel": {1000, func(p *Params) *int64 { return &p.TechnologyProductionBpPerLevel }},
	"productionVarianceBp":           {5000, func(p *Params) *int64 { return &p.ProductionVarianceBp }},
	"cooperationBonusBp":             {BasisPoints, func(p *Params) *int64 { return &p.CooperationBonusBp }},
	"hostilityStabilityPenalty":      {MaxStability, func(p *Params) *int64 { return &p.HostilityStabilityPenalty }},
}

var paramNames = []string{
	"foodProductionRate", "foodConsumptionRate", "energyProductionRate", "energyConsumptionRate",
	"materialsProductionRate", "materialsConsumptionRate", "populationGrowthBp", "shortageDeclineBp",
	"shortageStabilityPenalty", "stabilityRecovery", "technologyProductionBpPerLevel",
	"productionVarianceBp", "cooperationBonusBp", "hostilityStabilityPenalty",
}

func applyAction(p *Params, a Action) {
	spec, ok := paramSpecs[a.Parameter]
	if !ok {
		return
	}
	value := spec.value(p)
	switch a.Operation {
	case "set":
		*value = clamp(a.Value, 0, spec.max)
	case "add":
		*value = clamp(*value+clamp(a.Value, -spec.max, spec.max), 0, spec.max)
	case "multiply":
		*value = min(mulDiv(*value, a.Value, BasisPoints), spec.max)
	}
}

func (v *validator) params(field string, p Params) {
	for _, name := range paramNames {
		spec := paramSpecs[name]
		v.between(field+"."+name, *spec.value(&p), 0, spec.max)
	}
}

func (v *validator) condition(field string, c Condition, needFaction bool, depth int, nodes *int) {
	*nodes++
	if depth > MaxConditionDepth {
		v.add(field, "conditions may be nested at most %d levels", MaxConditionDepth)
		return
	}
	if *nodes > MaxConditionNodes {
		if *nodes == MaxConditionNodes+1 {
			v.add(field, "a condition may contain at most %d nodes", MaxConditionNodes)
		}
		return
	}
	isLeaf := c.Field != "" || c.Operator != ""
	kinds := 0
	for _, present := range []bool{len(c.And) > 0, len(c.Or) > 0, isLeaf} {
		if present {
			kinds++
		}
	}
	if kinds != 1 {
		v.add(field, "must be exactly one of a non-empty 'and', a non-empty 'or' or a comparison")
		return
	}
	if !isLeaf {
		if c.Faction != "" || c.Target != "" || c.Value != 0 {
			v.add(field, "groups cannot carry comparison values")
		}
		name, children := "and", c.And
		if len(c.Or) > 0 {
			name, children = "or", c.Or
		}
		for i, child := range children {
			v.condition(fmt.Sprintf("%s.%s[%d]", field, name, i), child, needFaction, depth+1, nodes)
		}
		return
	}
	switch c.Operator {
	case "gt", "gte", "lt", "lte", "eq", "ne":
	default:
		v.add(field+".operator", "invalid operator %q", c.Operator)
	}
	v.between(field+".value", c.Value, -MaxQuantity, MaxQuantity)
	switch c.Field {
	case "tick":
		if c.Faction != "" || c.Target != "" {
			v.add(field, "tick comparisons take no faction")
		}
		return
	case "population", "food", "energy", "materials", "technology", "stability":
		if c.Target != "" {
			v.add(field+".target", "only relationship comparisons take a target")
		}
	case "relationship":
		v.faction(field+".target", c.Target)
	default:
		v.add(field+".field", "invalid field %q", c.Field)
		return
	}
	if c.Faction != "" {
		v.faction(field+".faction", c.Faction)
	} else if needFaction {
		v.add(field+".faction", "is required in event conditions")
	}
}

func (v *validator) rules(rules []Rule) {
	if len(rules) > MaxRules {
		v.add("rules", "at most %d rules are allowed", MaxRules)
		return
	}
	seen := map[string]bool{}
	for i, rule := range rules {
		field := fmt.Sprintf("rules[%d]", i)
		v.key(field+".id", rule.ID)
		if seen[rule.ID] {
			v.add(field+".id", "duplicate rule id %q", rule.ID)
		}
		seen[rule.ID] = true
		v.text(field+".name", rule.Name, true, 100)
		v.between(field+".priority", rule.Priority, -1000, 1000)
		if rule.AppliesTo != "" {
			v.faction(field+".appliesTo", rule.AppliesTo)
		}
		if rule.Condition != nil {
			nodes := 0
			v.condition(field+".condition", *rule.Condition, false, 1, &nodes)
		}
		if len(rule.Actions) == 0 || len(rule.Actions) > MaxActionsPerRule {
			v.add(field+".actions", "must contain 1 to %d actions", MaxActionsPerRule)
		}
		for j, action := range rule.Actions {
			actionField := fmt.Sprintf("%s.actions[%d]", field, j)
			spec, ok := paramSpecs[action.Parameter]
			if !ok {
				v.add(actionField+".parameter", "invalid parameter %q", action.Parameter)
				continue
			}
			switch action.Operation {
			case "set":
				v.between(actionField+".value", action.Value, 0, spec.max)
			case "add":
				v.between(actionField+".value", action.Value, -spec.max, spec.max)
			case "multiply":
				v.between(actionField+".value", action.Value, 0, MaxModifierBp)
			default:
				v.add(actionField+".operation", "must be set, add or multiply")
			}
		}
	}
}

func (v *validator) event(field string, e Event) {
	v.key(field+".id", e.ID)
	v.text(field+".name", e.Name, true, 100)
	v.text(field+".description", e.Description, false, 2000)
	v.between(field+".chanceBp", e.ChanceBp, 1, BasisPoints)
	switch e.Trigger.Type {
	case TriggerScheduled:
		v.between(field+".trigger.tick", e.Trigger.Tick, 1, MaxQuantity)
		if e.Trigger.Condition != nil {
			v.add(field+".trigger.condition", "scheduled events take no condition")
		}
	case TriggerConditional:
		if e.Trigger.Tick != 0 {
			v.add(field+".trigger.tick", "conditional events take no tick")
		}
		if e.Trigger.Condition == nil {
			v.add(field+".trigger.condition", "is required")
		} else {
			nodes := 0
			v.condition(field+".trigger.condition", *e.Trigger.Condition, true, 1, &nodes)
		}
	default:
		v.add(field+".trigger.type", "must be scheduled or conditional")
	}
	if len(e.Effects) == 0 || len(e.Effects) > MaxEffects {
		v.add(field+".effects", "must contain 1 to %d effects", MaxEffects)
	}
	for i, effect := range e.Effects {
		effectField := fmt.Sprintf("%s.effects[%d]", field, i)
		switch effect.Type {
		case "population", "food", "energy", "materials", "technology", "stability":
			if effect.Faction != "*" {
				v.faction(effectField+".faction", effect.Faction)
			}
			if effect.Source != "" || effect.Target != "" {
				v.add(effectField, "source and target are only valid for relationship effects")
			}
			v.between(effectField+".delta", effect.Delta, -MaxQuantity, MaxQuantity)
		case "relationship":
			v.faction(effectField+".source", effect.Source)
			v.faction(effectField+".target", effect.Target)
			if effect.Source == effect.Target {
				v.add(effectField+".target", "must differ from the source")
			}
			if effect.Faction != "" {
				v.add(effectField+".faction", "is not used by relationship effects")
			}
			v.between(effectField+".delta", effect.Delta, -200, 200)
		default:
			v.add(effectField+".type", "invalid effect type %q", effect.Type)
		}
	}
}

// ValidateDefinition checks a complete universe definition.
func ValidateDefinition(def Definition) error {
	v := &validator{factions: map[string]bool{}}
	if len(def.Factions) > MaxFactions {
		v.add("factions", "at most %d factions are allowed", MaxFactions)
		return v.err()
	}
	for i, f := range def.Factions {
		field := fmt.Sprintf("factions[%d]", i)
		v.key(field+".key", f.Key)
		if v.factions[f.Key] {
			v.add(field+".key", "duplicate faction key %q", f.Key)
		}
		v.factions[f.Key] = true
		v.text(field+".name", f.Name, true, 100)
		v.text(field+".description", f.Description, false, 2000)
		v.between(field+".population", f.Population, 0, MaxQuantity)
		v.between(field+".food", f.Food, 0, MaxQuantity)
		v.between(field+".energy", f.Energy, 0, MaxQuantity)
		v.between(field+".materials", f.Materials, 0, MaxQuantity)
		v.between(field+".technology", f.Technology, 0, MaxTechnology)
		v.between(field+".stability", f.Stability, 0, MaxStability)
		v.modifiers(field+".productionModifiers", f.ProductionModifiers)
		v.modifiers(field+".consumptionModifiers", f.ConsumptionModifiers)
	}
	v.relationships(def.Relationships)
	v.params("params", def.Params)
	v.rules(def.Rules)
	if len(def.Events) > MaxEvents {
		v.add("events", "at most %d events are allowed", MaxEvents)
		return v.err()
	}
	seen := map[string]bool{}
	for i, e := range def.Events {
		field := fmt.Sprintf("events[%d]", i)
		if seen[e.ID] {
			v.add(field+".id", "duplicate event id %q", e.ID)
		}
		seen[e.ID] = true
		v.event(field, e)
	}
	return v.err()
}

func (v *validator) relationships(list []Relationship) {
	if len(list) > MaxFactions*MaxFactions {
		v.add("relationships", "too many relationships")
		return
	}
	pairs := map[[2]string]bool{}
	for i, r := range list {
		field := fmt.Sprintf("relationships[%d]", i)
		v.faction(field+".source", r.Source)
		v.faction(field+".target", r.Target)
		if r.Source == r.Target {
			v.add(field+".target", "must differ from the source")
		}
		if pairs[[2]string{r.Source, r.Target}] {
			v.add(field, "duplicate relationship %s -> %s", r.Source, r.Target)
		}
		pairs[[2]string{r.Source, r.Target}] = true
		v.between(field+".score", r.Score, MinScore, MaxScore)
		switch r.Status {
		case "", StatusCooperative, StatusNeutral, StatusHostile:
		default:
			v.add(field+".status", "must be cooperative, neutral or hostile")
		}
	}
}

func factionSet(keys []string) map[string]bool {
	set := make(map[string]bool, len(keys))
	for _, k := range keys {
		set[k] = true
	}
	return set
}

// ValidateRules checks timeline parameters and rules against its factions.
func ValidateRules(params Params, rules []Rule, factions []string) error {
	v := &validator{factions: factionSet(factions)}
	v.params("params", params)
	v.rules(rules)
	return v.err()
}

// ValidateEvent checks one event against a timeline's factions.
func ValidateEvent(event Event, factions []string) error {
	v := &validator{factions: factionSet(factions)}
	v.event("event", event)
	return v.err()
}

// ValidateState checks a state loaded from an untrusted document.
func ValidateState(s State) error {
	v := &validator{factions: map[string]bool{}}
	if s.Version != CanonicalVersion {
		v.add("v", "unsupported canonical version")
	}
	if len(s.Factions) > MaxFactions || len(s.Fired) > MaxEvents || len(s.Latched) > MaxEvents {
		v.add("state", "too many entries")
		return v.err()
	}
	v.between("tick", s.Tick, 0, MaxQuantity)
	previous := ""
	for i, f := range s.Factions {
		field := fmt.Sprintf("factions[%d]", i)
		v.key(field+".key", f.Key)
		if i > 0 && f.Key <= previous {
			v.add(field+".key", "factions must be unique and sorted")
		}
		previous = f.Key
		v.factions[f.Key] = true
		v.between(field+".population", f.Population, 0, MaxQuantity)
		v.between(field+".food", f.Food, 0, MaxQuantity)
		v.between(field+".energy", f.Energy, 0, MaxQuantity)
		v.between(field+".materials", f.Materials, 0, MaxQuantity)
		v.between(field+".technology", f.Technology, 0, MaxTechnology)
		v.between(field+".stability", f.Stability, 0, MaxStability)
		v.modifiers(field+".productionModifiers", f.ProductionModifiers)
		v.modifiers(field+".consumptionModifiers", f.ConsumptionModifiers)
	}
	v.relationships(s.Relationships)
	for _, list := range [][]string{s.Fired, s.Latched} {
		for _, id := range list {
			v.key("eventId", id)
		}
	}
	return v.err()
}

// ValidKey reports whether s is a valid stable identifier.
func ValidKey(s string) bool { return keyPattern.MatchString(s) }
