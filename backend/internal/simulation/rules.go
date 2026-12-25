package simulation

import (
	"fmt"
	"sort"
	"strings"
)

type RuleOverride struct {
	FoodProdPerPop       *int64 `json:"food_prod_per_pop,omitempty"`
	FoodConsPerPop       *int64 `json:"food_cons_per_pop,omitempty"`
	EnergyProdPerPop     *int64 `json:"energy_prod_per_pop,omitempty"`
	EnergyConsPerPop     *int64 `json:"energy_cons_per_pop,omitempty"`
	MaterialsProdDivPop  *int64 `json:"materials_prod_div_pop,omitempty"`
	PopGrowthBp          *int64 `json:"pop_growth_bp,omitempty"`
	PopDeclineBp         *int64 `json:"pop_decline_bp,omitempty"`
	ShortageStabilityPen *int64 `json:"shortage_stability_pen,omitempty"`
	NormalStabilityRecov *int64 `json:"normal_stability_recovery,omitempty"`
	TechnologyModifierBp *int64 `json:"technology_modifier_bp,omitempty"`
}

type ConditionalRule struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Priority  int64       `json:"priority"`
	Condition Condition   `json:"condition"`
	Overrides RuleOverride `json:"overrides"`
	Enabled   bool        `json:"enabled"`
}

func (r ConditionalRule) Validate() error {
	if strings.TrimSpace(r.ID) == "" {
		return fmt.Errorf("rule id is required")
	}
	if strings.TrimSpace(r.Name) == "" {
		return fmt.Errorf("rule name is required")
	}
	if err := validateCondition(r.Condition); err != nil {
		return fmt.Errorf("rule %s: %w", r.ID, err)
	}
	// validate override values by applying to defaults
	base := DefaultRules()
	applyOverride(&base, r.Overrides)
	if err := base.Validate(); err != nil {
		return fmt.Errorf("rule %s override: %w", r.ID, err)
	}
	return nil
}

func applyOverride(r *Rules, o RuleOverride) {
	if o.FoodProdPerPop != nil { r.FoodProdPerPop = *o.FoodProdPerPop }
	if o.FoodConsPerPop != nil { r.FoodConsPerPop = *o.FoodConsPerPop }
	if o.EnergyProdPerPop != nil { r.EnergyProdPerPop = *o.EnergyProdPerPop }
	if o.EnergyConsPerPop != nil { r.EnergyConsPerPop = *o.EnergyConsPerPop }
	if o.MaterialsProdDivPop != nil { r.MaterialsProdDivPop = *o.MaterialsProdDivPop }
	if o.PopGrowthBp != nil { r.PopGrowthBp = *o.PopGrowthBp }
	if o.PopDeclineBp != nil { r.PopDeclineBp = *o.PopDeclineBp }
	if o.ShortageStabilityPen != nil { r.ShortageStabilityPen = *o.ShortageStabilityPen }
	if o.NormalStabilityRecov != nil { r.NormalStabilityRecov = *o.NormalStabilityRecov }
	if o.TechnologyModifierBp != nil { r.TechnologyModifierBp = *o.TechnologyModifierBp }
}

func EffectiveRules(base Rules, cond []ConditionalRule, s State) (Rules, error) {
	out := base
	// stable order
	rules := append([]ConditionalRule(nil), cond...)
	sort.Slice(rules, func(i, j int) bool {
		if rules[i].Priority != rules[j].Priority { return rules[i].Priority < rules[j].Priority }
		return rules[i].ID < rules[j].ID
	})
	for _, r := range rules {
		if !r.Enabled { continue }
		ok, err := evalCondition(s, r.Condition)
		if err != nil { return out, err }
		if ok {
			applyOverride(&out, r.Overrides)
		}
	}
	if err := out.Validate(); err != nil { return out, err }
	return out, nil
}

func validateCondition(c Condition) error {
	op := strings.ToLower(strings.TrimSpace(c.Op))
	switch op {
	case "and", "or":
		if len(c.Children) == 0 { return fmt.Errorf("logical condition requires children") }
		for _, ch := range c.Children {
			if err := validateCondition(ch); err != nil { return err }
		}
		return nil
	case "gt","gte","lt","lte","eq","neq":
		field := strings.ToLower(strings.TrimSpace(c.Field))
		switch field {
		case "food","energy","materials","population","technology","stability":
			if strings.TrimSpace(c.TargetFactionID) == "" { return fmt.Errorf("condition on %s requires target_faction_id", field) }
		case "relationship_score":
			if c.SourceFactionID == "" || c.Target2FactionID == "" { return fmt.Errorf("relationship_score condition requires source_faction_id and target2_faction_id") }
		default:
			return fmt.Errorf("unknown condition field: %s", c.Field)
		}
		return nil
	default:
		return fmt.Errorf("unknown condition op: %s", c.Op)
	}
}

func ValidateEvent(e Event) error {
	if strings.TrimSpace(e.ID) == "" { return fmt.Errorf("event id is required") }
	if strings.TrimSpace(e.Name) == "" { return fmt.Errorf("event name is required") }
	switch e.Kind {
	case EventScheduled:
		if e.Tick < 0 { return fmt.Errorf("scheduled event tick must be >= 0") }
	case EventConditional:
		if e.Condition == nil { return fmt.Errorf("conditional event requires condition") }
		if err := validateCondition(*e.Condition); err != nil { return err }
	default:
		return fmt.Errorf("unknown event kind: %s", e.Kind)
	}
	for _, eff := range e.Effects {
		if err := validateEffect(eff); err != nil { return err }
	}
	return nil
}

func validateEffect(eff Effect) error {
	field := strings.ToLower(strings.TrimSpace(eff.Field))
	op := strings.ToLower(strings.TrimSpace(eff.Op))
	if op == "" { op = "add" }
	switch op {
	case "add","sub","subtract","set":
	default:
		return fmt.Errorf("unknown effect op: %s", eff.Op)
	}
	switch field {
	case "food","energy","materials","population","technology","stability":
		if strings.TrimSpace(eff.TargetFactionID) == "" { return fmt.Errorf("effect %s requires target_faction_id", field) }
	case "relationship_score":
		if eff.SourceFactionID == "" || eff.Target2FactionID == "" { return fmt.Errorf("relationship_score effect requires source and target2 faction ids") }
	default:
		return fmt.Errorf("unknown effect field: %s", eff.Field)
	}
	return nil
}
