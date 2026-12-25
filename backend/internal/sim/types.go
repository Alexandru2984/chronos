package sim

import (
	"fmt"
	"strings"
)

const (
	SchemaVersion int = 1

	MinTechnology int64 = 0
	MaxTechnology int64 = 1000
	MinStability  int64 = 0
	MaxStability  int64 = 1000
	MinRelScore   int64 = -100
	MaxRelScore   int64 = 100

	DefaultModifierBP int64 = 10000
	MaxModifierBP     int64 = 1000000 // 100x cap to prevent pathological overflow
	MaxConditionDepth int   = 10
)

type Config struct {
	FoodProdPerPop           int64 `json:"food_prod_per_pop"`
	FoodConsPerPop           int64 `json:"food_cons_per_pop"`
	EnergyProdPerPop         int64 `json:"energy_prod_per_pop"`
	EnergyConsPerPop         int64 `json:"energy_cons_per_pop"`
	MaterialsProdBP          int64 `json:"materials_prod_bp"`
	PopGrowthBP              int64 `json:"pop_growth_bp"`
	PopDeclineBP             int64 `json:"pop_decline_bp"`
	ShortageStabilityPenalty int64 `json:"shortage_stability_penalty"`
	NormalStabilityRecovery  int64 `json:"normal_stability_recovery"`
	TechModifierBP           int64 `json:"tech_modifier_bp"`
}

func DefaultConfig() Config {
	return Config{
		FoodProdPerPop:           2,
		FoodConsPerPop:           1,
		EnergyProdPerPop:         1,
		EnergyConsPerPop:         1,
		MaterialsProdBP:          1000, // floor(population * 1000 / 10000) == floor(population / 10)
		PopGrowthBP:              100,  // 100 basis points = 1%
		PopDeclineBP:             200,  // 200 basis points = 2%
		ShortageStabilityPenalty: 20,
		NormalStabilityRecovery:  5,
		TechModifierBP:           0,
	}
}

type ProductionModifiers struct {
	FoodBP      int64 `json:"food_bp"`
	EnergyBP    int64 `json:"energy_bp"`
	MaterialsBP int64 `json:"materials_bp"`
}

func DefaultProductionModifiers() ProductionModifiers {
	return ProductionModifiers{
		FoodBP:      DefaultModifierBP,
		EnergyBP:    DefaultModifierBP,
		MaterialsBP: DefaultModifierBP,
	}
}

type ConsumptionModifiers struct {
	FoodBP   int64 `json:"food_bp"`
	EnergyBP int64 `json:"energy_bp"`
}

func DefaultConsumptionModifiers() ConsumptionModifiers {
	return ConsumptionModifiers{
		FoodBP:   DefaultModifierBP,
		EnergyBP: DefaultModifierBP,
	}
}

type Faction struct {
	StableKey            string               `json:"stable_key"`
	Name                 string               `json:"name"`
	Description          string               `json:"description,omitempty"`
	Population           int64                `json:"population"`
	Food                 int64                `json:"food"`
	Energy               int64                `json:"energy"`
	Materials            int64                `json:"materials"`
	Technology           int64                `json:"technology"`
	Stability            int64                `json:"stability"`
	ProductionModifiers  ProductionModifiers  `json:"production_modifiers"`
	ConsumptionModifiers ConsumptionModifiers `json:"consumption_modifiers"`
}

type Relationship struct {
	SourceFactionKey string `json:"source_faction_key"`
	TargetFactionKey string `json:"target_faction_key"`
	Score            int64  `json:"score"`
	Status           string `json:"status"`
}

func DeriveRelationshipStatus(score int64) string {
	switch {
	case score >= 60:
		return "allied"
	case score >= 20:
		return "cooperative"
	case score > -20:
		return "neutral"
	case score > -60:
		return "tense"
	default:
		return "hostile"
	}
}

type Condition struct {
	Combinator string      `json:"combinator,omitempty"` // "AND", "OR", or "" for leaf
	Children   []Condition `json:"children,omitempty"`
	Scope      string      `json:"scope,omitempty"`      // "faction", "relationship", "global"
	TargetKey  string      `json:"target_key,omitempty"` // faction stable_key, "self", or "src->dst"
	Field      string      `json:"field,omitempty"`
	Operator   string      `json:"operator,omitempty"` // gt, gte, lt, lte, eq, neq
	Value      int64       `json:"value"`
}

type RuleEffects struct {
	FoodProdPerPopDelta           int64 `json:"food_prod_per_pop_delta,omitempty"`
	FoodConsPerPopDelta           int64 `json:"food_cons_per_pop_delta,omitempty"`
	EnergyProdPerPopDelta         int64 `json:"energy_prod_per_pop_delta,omitempty"`
	EnergyConsPerPopDelta         int64 `json:"energy_cons_per_pop_delta,omitempty"`
	MaterialsProdBPDelta          int64 `json:"materials_prod_bp_delta,omitempty"`
	PopGrowthBPDelta              int64 `json:"pop_growth_bp_delta,omitempty"`
	PopDeclineBPDelta             int64 `json:"pop_decline_bp_delta,omitempty"`
	ShortageStabilityPenaltyDelta int64 `json:"shortage_stability_penalty_delta,omitempty"`
	NormalStabilityRecoveryDelta  int64 `json:"normal_stability_recovery_delta,omitempty"`
	TechModifierBPDelta           int64 `json:"tech_modifier_bp_delta,omitempty"`
	TechDelta                     int64 `json:"tech_delta,omitempty"`
}

type Rule struct {
	StableKey   string      `json:"stable_key"`
	Name        string      `json:"name"`
	Description string      `json:"description,omitempty"`
	Priority    int         `json:"priority"`
	Enabled     bool        `json:"enabled"`
	Condition   *Condition  `json:"condition,omitempty"`
	Effects     RuleEffects `json:"effects"`
}

type RelationshipEffect struct {
	SourceFactionKey string `json:"source_faction_key"`
	TargetFactionKey string `json:"target_faction_key"`
	ScoreDelta       int64  `json:"score_delta"`
	NewStatus        string `json:"new_status,omitempty"`
}

type EventEffects struct {
	TargetFactionKey    string               `json:"target_faction_key,omitempty"` // "" or "*" applies to all factions
	PopulationDelta     int64                `json:"population_delta,omitempty"`
	FoodDelta           int64                `json:"food_delta,omitempty"`
	EnergyDelta         int64                `json:"energy_delta,omitempty"`
	MaterialsDelta      int64                `json:"materials_delta,omitempty"`
	TechnologyDelta     int64                `json:"technology_delta,omitempty"`
	StabilityDelta      int64                `json:"stability_delta,omitempty"`
	RelationshipChanges []RelationshipEffect `json:"relationship_changes,omitempty"`
}

type ScheduledEvent struct {
	StableKey     string       `json:"stable_key"`
	Name          string       `json:"name"`
	Description   string       `json:"description,omitempty"`
	TriggerTick   int64        `json:"trigger_tick"`
	Effects       EventEffects `json:"effects"`
	Executed      bool         `json:"executed"`
	ExecutionTick *int64       `json:"execution_tick,omitempty"`
	Cancelled     bool         `json:"cancelled"`
}

type ConditionalEvent struct {
	StableKey     string       `json:"stable_key"`
	Name          string       `json:"name"`
	Description   string       `json:"description,omitempty"`
	Condition     Condition    `json:"condition"`
	Effects       EventEffects `json:"effects"`
	OneTime       bool         `json:"one_time"`
	Executed      bool         `json:"executed"`
	ExecutionTick *int64       `json:"execution_tick,omitempty"`
	Cancelled     bool         `json:"cancelled"`
}

type State struct {
	Tick               int64              `json:"tick"`
	Seed               int64              `json:"seed"`
	RNGState           uint64             `json:"rng_state"`
	Config             Config             `json:"config"`
	Factions           []Faction          `json:"factions"`
	Relationships      []Relationship     `json:"relationships"`
	Rules              []Rule             `json:"rules"`
	ScheduledEvents    []ScheduledEvent   `json:"scheduled_events"`
	ConditionalEvents  []ConditionalEvent `json:"conditional_events"`
	FiredOneTimeEvents []string           `json:"fired_one_time_events"`
}

type ExecutionRecord struct {
	EventKind      string       `json:"event_kind"` // "scheduled" or "conditional"
	EventStableKey string       `json:"event_stable_key"`
	EventName      string       `json:"event_name"`
	ExecutionTick  int64        `json:"execution_tick"`
	AppliedEffects EventEffects `json:"applied_effects"`
}

type SnapshotSummary struct {
	TotalPopulation int64 `json:"total_population"`
	TotalFood       int64 `json:"total_food"`
	TotalEnergy     int64 `json:"total_energy"`
	TotalMaterials  int64 `json:"total_materials"`
	AvgTechnology   int64 `json:"avg_technology"`
	AvgStability    int64 `json:"avg_stability"`
	FactionCount    int   `json:"faction_count"`
	ShortageCount   int   `json:"shortage_count"`
}

type TickResult struct {
	State      State             `json:"state"`
	StateHash  string            `json:"state_hash"`
	Summary    SnapshotSummary   `json:"summary"`
	Executions []ExecutionRecord `json:"executions"`
}

func NormalizeOperator(op string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(op)) {
	case "gt", ">":
		return "gt", nil
	case "gte", ">=":
		return "gte", nil
	case "lt", "<":
		return "lt", nil
	case "lte", "<=":
		return "lte", nil
	case "eq", "==", "=":
		return "eq", nil
	case "neq", "!=":
		return "neq", nil
	default:
		return "", fmt.Errorf("invalid operator %q", op)
	}
}
