// Package sim is the authoritative, deterministic Chronos simulation engine.
//
// It is pure: no I/O, no clocks, no global randomness and no dependency on map
// iteration order. Everything that influences a result is part of Config and
// State.
package sim

import (
	"bytes"
	"encoding/json"
)

// Numeric limits. MaxQuantity is below 2^53 so every value is also exact in
// JavaScript clients.
const (
	MaxQuantity   int64 = 1_000_000_000_000_000
	MaxTechnology int64 = 1000
	MaxStability  int64 = 1000
	MaxRate       int64 = 1_000_000 // units per 1000 population per tick
	MaxModifierBp int64 = 100_000   // 1000 %
	BasisPoints   int64 = 10_000
	MinScore      int64 = -100
	MaxScore      int64 = 100
)

// Definition limits.
const (
	MaxFactions       = 50
	MaxRules          = 100
	MaxEvents         = 500
	MaxActionsPerRule = 20
	MaxEffects        = 20
	MaxConditionNodes = 50
	MaxConditionDepth = 5
)

// Relationship statuses.
const (
	StatusCooperative = "cooperative"
	StatusNeutral     = "neutral"
	StatusHostile     = "hostile"
)

// Trigger types.
const (
	TriggerScheduled   = "scheduled"
	TriggerConditional = "conditional"
)

// Modifiers are per-resource multipliers in basis points (10000 = 100 %).
type Modifiers struct {
	Food      int64 `json:"food"`
	Energy    int64 `json:"energy"`
	Materials int64 `json:"materials"`
}

// NeutralModifiers leaves every value unchanged.
func NeutralModifiers() Modifiers {
	return Modifiers{Food: BasisPoints, Energy: BasisPoints, Materials: BasisPoints}
}

// UnmarshalJSON defaults omitted resources to 100 %.
func (m *Modifiers) UnmarshalJSON(data []byte) error {
	type alias Modifiers
	value := alias(NeutralModifiers())
	if err := strictUnmarshal(data, &value); err != nil {
		return err
	}
	*m = Modifiers(value)
	return nil
}

// Faction is the initial definition of a civilization.
type Faction struct {
	Key                  string    `json:"key"`
	Name                 string    `json:"name"`
	Description          string    `json:"description"`
	Population           int64     `json:"population"`
	Food                 int64     `json:"food"`
	Energy               int64     `json:"energy"`
	Materials            int64     `json:"materials"`
	Technology           int64     `json:"technology"`
	Stability            int64     `json:"stability"`
	ProductionModifiers  Modifiers `json:"productionModifiers"`
	ConsumptionModifiers Modifiers `json:"consumptionModifiers"`
}

// UnmarshalJSON defaults omitted modifiers to 100 %.
func (f *Faction) UnmarshalJSON(data []byte) error {
	type alias Faction
	value := alias{ProductionModifiers: NeutralModifiers(), ConsumptionModifiers: NeutralModifiers()}
	if err := strictUnmarshal(data, &value); err != nil {
		return err
	}
	*f = Faction(value)
	return nil
}

// Relationship is a directed diplomatic relationship.
type Relationship struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Score  int64  `json:"score"`
	Status string `json:"status"`
}

// StatusForScore derives a status from a relationship score.
func StatusForScore(score int64) string {
	switch {
	case score >= 25:
		return StatusCooperative
	case score <= -25:
		return StatusHostile
	default:
		return StatusNeutral
	}
}

// Params are the base simulation rules. Rates are whole units per 1000
// population per tick, so the default food production of 2000 means 2 units per
// population unit.
type Params struct {
	FoodProductionRate             int64 `json:"foodProductionRate"`
	FoodConsumptionRate            int64 `json:"foodConsumptionRate"`
	EnergyProductionRate           int64 `json:"energyProductionRate"`
	EnergyConsumptionRate          int64 `json:"energyConsumptionRate"`
	MaterialsProductionRate        int64 `json:"materialsProductionRate"`
	MaterialsConsumptionRate       int64 `json:"materialsConsumptionRate"`
	PopulationGrowthBp             int64 `json:"populationGrowthBp"`
	ShortageDeclineBp              int64 `json:"shortageDeclineBp"`
	ShortageStabilityPenalty       int64 `json:"shortageStabilityPenalty"`
	StabilityRecovery              int64 `json:"stabilityRecovery"`
	TechnologyProductionBpPerLevel int64 `json:"technologyProductionBpPerLevel"`
	ProductionVarianceBp           int64 `json:"productionVarianceBp"`
	CooperationBonusBp             int64 `json:"cooperationBonusBp"`
	HostilityStabilityPenalty      int64 `json:"hostilityStabilityPenalty"`
}

// DefaultParams returns the default simulation rules.
func DefaultParams() Params {
	return Params{
		FoodProductionRate:       2000,
		FoodConsumptionRate:      1000,
		EnergyProductionRate:     1000,
		EnergyConsumptionRate:    1000,
		MaterialsProductionRate:  100,
		PopulationGrowthBp:       100,
		ShortageDeclineBp:        200,
		ShortageStabilityPenalty: 20,
		StabilityRecovery:        5,
	}
}

// UnmarshalJSON starts from the defaults so partial documents are allowed.
func (p *Params) UnmarshalJSON(data []byte) error {
	type alias Params
	value := alias(DefaultParams())
	if err := strictUnmarshal(data, &value); err != nil {
		return err
	}
	*p = Params(value)
	return nil
}

// Condition is a declarative predicate: either an AND group, an OR group or a
// comparison leaf.
type Condition struct {
	And      []Condition `json:"and,omitempty"`
	Or       []Condition `json:"or,omitempty"`
	Field    string      `json:"field,omitempty"`
	Faction  string      `json:"faction,omitempty"`
	Target   string      `json:"target,omitempty"`
	Operator string      `json:"operator,omitempty"`
	Value    int64       `json:"value"`
}

// Action changes one rule parameter while its rule matches.
type Action struct {
	Parameter string `json:"parameter"`
	Operation string `json:"operation"` // set, add or multiply (basis points)
	Value     int64  `json:"value"`
}

// Rule is a conditional parameter override, evaluated per faction every tick.
type Rule struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Priority  int64      `json:"priority"`
	AppliesTo string     `json:"appliesTo,omitempty"`
	Condition *Condition `json:"condition,omitempty"`
	Actions   []Action   `json:"actions"`
}

// Trigger says when an event runs.
type Trigger struct {
	Type      string     `json:"type"`
	Tick      int64      `json:"tick,omitempty"`
	Condition *Condition `json:"condition,omitempty"`
	Once      bool       `json:"once"`
}

// UnmarshalJSON makes events one-time unless stated otherwise.
func (t *Trigger) UnmarshalJSON(data []byte) error {
	type alias Trigger
	value := alias{Once: true}
	if err := strictUnmarshal(data, &value); err != nil {
		return err
	}
	*t = Trigger(value)
	return nil
}

// Effect is one state change made by an event.
type Effect struct {
	Type    string `json:"type"`
	Faction string `json:"faction,omitempty"` // faction key or "*"
	Source  string `json:"source,omitempty"`
	Target  string `json:"target,omitempty"`
	Delta   int64  `json:"delta"`
}

// Event is a scheduled or conditional event definition.
type Event struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Trigger     Trigger  `json:"trigger"`
	Effects     []Effect `json:"effects"`
	ChanceBp    int64    `json:"chanceBp"`
}

// UnmarshalJSON defaults the execution chance to 100 %.
func (e *Event) UnmarshalJSON(data []byte) error {
	type alias Event
	value := alias{ChanceBp: BasisPoints}
	if err := strictUnmarshal(data, &value); err != nil {
		return err
	}
	*e = Event(value)
	return nil
}

// TimelineEvent is an event bound to a timeline. It takes part in ticks t with
// ActiveFrom <= t and, if retired, t <= RetiredAfter. The window makes replay
// reproduce decisions that were added or cancelled midway through history.
type TimelineEvent struct {
	Event
	ActiveFrom   int64  `json:"activeFrom"`
	RetiredAfter *int64 `json:"retiredAfter,omitempty"`
}

type timelineEventJSON struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Trigger      Trigger  `json:"trigger"`
	Effects      []Effect `json:"effects"`
	ChanceBp     int64    `json:"chanceBp"`
	ActiveFrom   int64    `json:"activeFrom"`
	RetiredAfter *int64   `json:"retiredAfter,omitempty"`
}

// UnmarshalJSON is needed because the embedded Event has its own unmarshaller.
func (e *TimelineEvent) UnmarshalJSON(data []byte) error {
	value := timelineEventJSON{ChanceBp: BasisPoints}
	if err := strictUnmarshal(data, &value); err != nil {
		return err
	}
	*e = TimelineEvent{
		Event: Event{
			ID: value.ID, Name: value.Name, Description: value.Description,
			Trigger: value.Trigger, Effects: value.Effects, ChanceBp: value.ChanceBp,
		},
		ActiveFrom:   value.ActiveFrom,
		RetiredAfter: value.RetiredAfter,
	}
	return nil
}

// ActiveAt reports whether the event participates in the given tick.
func (e TimelineEvent) ActiveAt(tick int64) bool {
	return tick >= e.ActiveFrom && (e.RetiredAfter == nil || tick <= *e.RetiredAfter)
}

// Definition is the initial configuration of a universe.
type Definition struct {
	Factions      []Faction      `json:"factions"`
	Relationships []Relationship `json:"relationships"`
	Params        Params         `json:"params"`
	Rules         []Rule         `json:"rules"`
	Events        []Event        `json:"events"`
}

// UnmarshalJSON supplies default parameters when they are omitted.
func (d *Definition) UnmarshalJSON(data []byte) error {
	type alias Definition
	value := alias{Params: DefaultParams()}
	if err := strictUnmarshal(data, &value); err != nil {
		return err
	}
	*d = Definition(value)
	return nil
}

// Overlay returns p with the parameters present in data replaced.
func (p Params) Overlay(data []byte) (Params, error) {
	type alias Params
	value := alias(p)
	err := strictUnmarshal(data, &value)
	return Params(value), err
}

func strictUnmarshal(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}
