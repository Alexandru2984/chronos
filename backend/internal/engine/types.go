// Package engine implements the deterministic, tick-based Chronos simulation core.
// It has no dependencies on HTTP, database or wall-clock time.
package engine

// Numerical bounds used for validation and overflow protection.
const (
	MaxPopulation int64 = 1_000_000_000_000   // 1e12
	MaxResource   int64 = 1_000_000_000_000_000 // 1e15
	MaxTechnology int64 = 1000
	MaxStability  int64 = 1000
	MinScore      int64 = -100
	MaxScore      int64 = 100
	SchemaVersion int   = 1
)

// Modifiers are integer percentage adjustments applied to a faction's
// production or consumption. Valid range for each field is -100..1000.
type Modifiers struct {
	Food      int64 `json:"food"`
	Energy    int64 `json:"energy"`
	Materials int64 `json:"materials"`
}

// FactionState is the deterministic state of a single civilization or faction.
type FactionState struct {
	ID                    string    `json:"id"`
	Name                  string    `json:"name"`
	Description           string    `json:"description"`
	Population            int64     `json:"population"`
	Food                  int64     `json:"food"`
	Energy                int64     `json:"energy"`
	Materials             int64     `json:"materials"`
	Technology            int64     `json:"technology"`
	Stability             int64     `json:"stability"`
	ProductionModifiers   Modifiers `json:"production_modifiers"`
	ConsumptionModifiers  Modifiers `json:"consumption_modifiers"`
}

// RelationshipState is a directed diplomatic relationship between two factions.
// Status is always kept consistent with the sign of Score:
// positive -> cooperation, negative -> hostility, zero -> neutral.
type RelationshipState struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Score  int64  `json:"score"`
	Status string `json:"status"`
}

// State is the complete canonical simulation state at a committed tick.
// Factions are sorted by ID and relationships by (Source, Target).
type State struct {
	Tick          int64               `json:"tick"`
	RNGState      uint64              `json:"rng_state,string"`
	Factions      []FactionState      `json:"factions"`
	Relationships []RelationshipState `json:"relationships"`
}

// Rules holds the base simulation rates. Defaults match the Chronos reference rules.
type Rules struct {
	FoodProductionPerPop     int64             `json:"food_production_per_pop"`
	FoodConsumptionPerPop    int64             `json:"food_consumption_per_pop"`
	EnergyProductionPerPop   int64             `json:"energy_production_per_pop"`
	EnergyConsumptionPerPop  int64             `json:"energy_consumption_per_pop"`
	MaterialsPerTenPop       int64             `json:"materials_per_ten_pop"`
	GrowthBasisPoints        int64             `json:"growth_basis_points"`
	DeclineBasisPoints       int64             `json:"decline_basis_points"`
	ShortageStabilityPenalty int64             `json:"shortage_stability_penalty"`
	NormalStabilityRecovery  int64             `json:"normal_stability_recovery"`
	TechGrowthBasisPoints    int64             `json:"tech_growth_basis_points"`
	ConditionalRules         []ConditionalRule `json:"conditional_rules,omitempty"`
}

// DefaultRules returns the reference rule set from the specification.
func DefaultRules() Rules {
	return Rules{
		FoodProductionPerPop:     2,
		FoodConsumptionPerPop:    1,
		EnergyProductionPerPop:   1,
		EnergyConsumptionPerPop:  1,
		MaterialsPerTenPop:       1,
		GrowthBasisPoints:        100,
		DeclineBasisPoints:       200,
		ShortageStabilityPenalty: 20,
		NormalStabilityRecovery:  5,
		TechGrowthBasisPoints:    0,
		ConditionalRules:         nil,
	}
}

// RuleEffects describes the per-tick effects applied while a conditional rule holds.
type RuleEffects struct {
	FoodProductionBonus     int64 `json:"food_production_bonus,omitempty"`
	EnergyProductionBonus   int64 `json:"energy_production_bonus,omitempty"`
	MaterialsProductionBonus int64 `json:"materials_production_bonus,omitempty"`
	FoodConsumptionDelta    int64 `json:"food_consumption_delta,omitempty"`
	EnergyConsumptionDelta  int64 `json:"energy_consumption_delta,omitempty"`
	TechnologyDelta         int64 `json:"technology_delta,omitempty"`
	StabilityDelta          int64 `json:"stability_delta,omitempty"`
	GrowthBasisPointsDelta  int64 `json:"growth_basis_points_delta,omitempty"`
	DeclineBasisPointsDelta int64 `json:"decline_basis_points_delta,omitempty"`
}

// ConditionalRule is a declarative rule with a stable identifier and priority.
// Lower Priority values are applied first; ties are broken by ID.
type ConditionalRule struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Description string      `json:"description,omitempty"`
	Priority    int         `json:"priority"`
	Enabled     bool        `json:"enabled"`
	Condition   Condition   `json:"condition"`
	Effects     RuleEffects `json:"effects"`
}

// Condition is a declarative predicate tree. It never contains executable code.
type Condition struct {
	Type       string      `json:"type"`                 // "comparison" or "group"
	Operator   string      `json:"operator,omitempty"`   // comparison: gt,gte,lt,lte,eq,neq; group: and,or
	Metric     string      `json:"metric,omitempty"`     // comparison metric
	FactionID  string      `json:"faction_id,omitempty"` // stable id or "*" (default)
	Source     string      `json:"source,omitempty"`     // relationship_score source
	Target     string      `json:"target,omitempty"`     // relationship_score target
	Quantifier string      `json:"quantifier,omitempty"` // "any" (default) or "all" for wildcard faction metrics
	Value      int64       `json:"value,omitempty"`
	Conditions []Condition `json:"conditions,omitempty"`
}

// Valid condition comparison operators.
const (
	OpGT  = "gt"
	OpGTE = "gte"
	OpLT  = "lt"
	OpLTE = "lte"
	OpEQ  = "eq"
	OpNEQ = "neq"
)

// Event trigger types.
const (
	TriggerScheduled   = "scheduled"
	TriggerConditional = "conditional"
)

// EventEffect describes the effects of an event on the resulting state of a tick.
type EventEffect struct {
	FoodDelta         int64               `json:"food_delta,omitempty"`
	EnergyDelta       int64               `json:"energy_delta,omitempty"`
	MaterialsDelta    int64               `json:"materials_delta,omitempty"`
	PopulationDelta   int64               `json:"population_delta,omitempty"`
	TechnologyDelta   int64               `json:"technology_delta,omitempty"`
	StabilityDelta    int64               `json:"stability_delta,omitempty"`
	RelationshipDeltas []RelationshipDelta `json:"relationship_deltas,omitempty"`
}

// RelationshipDelta modifies a directed relationship score.
type RelationshipDelta struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Delta  int64  `json:"delta"`
}

// Event is a scheduled or conditional event belonging to a timeline.
type Event struct {
	ID              string      `json:"id"` // stable identifier within a timeline
	Name            string      `json:"name"`
	Description     string      `json:"description,omitempty"`
	TargetFactionID string      `json:"target_faction_id,omitempty"` // "" or "*" = all factions
	TriggerType     string      `json:"trigger_type"`                // scheduled | conditional
	ScheduledTick   int64       `json:"scheduled_tick,omitempty"`
	RepeatEvery     int64       `json:"repeat_every,omitempty"` // 0 = one-time
	OneTime         *bool       `json:"one_time,omitempty"`     // conditional default true
	Condition       *Condition  `json:"condition,omitempty"`
	ChanceBasisPoints int64     `json:"chance_basis_points,omitempty"` // 0 or 10000 = always/never? 0 means default 10000 when omitted; see EffectiveChance
	Effects         EventEffect `json:"effects"`
	CreatedAtTick   int64       `json:"created_at_tick,omitempty"` // event is effective for ticks > CreatedAtTick
	Enabled         bool        `json:"enabled"`
}

// EffectiveChance returns the probability basis points of an event firing.
// ChanceBasisPoints == 0 is treated as 10000 (always) unless ExplicitChance is used.
func (e Event) EffectiveChance() int64 {
	if e.ChanceBasisPoints <= 0 || e.ChanceBasisPoints >= 10000 {
		return 10000
	}
	return e.ChanceBasisPoints
}

// IsOneTime reports whether the event may execute at most once per timeline.
// Conditional events are one-time unless explicitly marked otherwise.
// Scheduled events are one-time unless a positive RepeatEvery is configured.
func (e Event) IsOneTime() bool {
	if e.TriggerType == TriggerConditional {
		if e.OneTime == nil {
			return true
		}
		return *e.OneTime
	}
	return e.RepeatEvery == 0
}

// EventExecution records that an event fired at a tick.
type EventExecution struct {
	EventID string
	Tick    int64
}

// Config is the complete deterministic input required to advance a timeline.
type Config struct {
	Rules  Rules   `json:"rules"`
	Events []Event `json:"events,omitempty"`
}

// DefaultConfig returns default rules and no events.
func DefaultConfig() Config {
	return Config{Rules: DefaultRules()}
}
