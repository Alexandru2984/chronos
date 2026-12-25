// Package sim implements the authoritative, deterministic Chronos simulation engine.
// It has no dependency on HTTP, databases, wall-clock time or global random sources.
package sim

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Uint64 serializes as a decimal string to avoid precision loss in JSON
// consumers that represent all numbers as IEEE-754 doubles.
type Uint64 uint64

func (u Uint64) MarshalJSON() ([]byte, error) {
	return []byte(`"` + strconv.FormatUint(uint64(u), 10) + `"`), nil
}

func (u *Uint64) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return err
	}
	*u = Uint64(v)
	return nil
}

const SchemaVersion = 1

// Bounds shared by validation and execution.
const (
	MaxFactions       = 32
	MaxRelationships  = 256
	MaxEvents         = 256
	MaxConditional    = 64
	MaxEffectsPerItem = 32
	MaxConditionDepth = 4
	MaxTick           = math.MaxInt64 / 4
	MaxResource       = math.MaxInt64 / 4
)

// Faction is the state of a civilization at a committed tick.
type Faction struct {
	ID                   string   `json:"id"`
	Name                 string   `json:"name"`
	Description          string   `json:"description,omitempty"`
	Population           int64    `json:"population"`
	Food                 int64    `json:"food"`
	Energy               int64    `json:"energy"`
	Materials            int64    `json:"materials"`
	Technology           int64    `json:"technology"`
	Stability            int64    `json:"stability"`
	ProductionModifiers  Modifiers `json:"production_modifiers"`
	ConsumptionModifiers Modifiers `json:"consumption_modifiers"`
}

// Modifiers are basis points (1/100th of a percent) applied to production or
// consumption. 100 = +1%, -100 = -1%, 10000 = +100%, -10000 = -100%.
type Modifiers struct {
	Food      int64 `json:"food"`
	Energy    int64 `json:"energy"`
	Materials int64 `json:"materials"`
}

// Relationship is a directed diplomatic relation between two factions.
type Relationship struct {
	SourceFactionID string `json:"source_faction_id"`
	TargetFactionID string `json:"target_faction_id"`
	Score           int64  `json:"score"`
	Status          string `json:"status"`
}

const (
	StatusCooperation = "cooperation"
	StatusHostility   = "hostility"
	StatusNeutral     = "neutral"
)

func StatusForScore(score int64) string {
	switch {
	case score > 0:
		return StatusCooperation
	case score < 0:
		return StatusHostility
	default:
		return StatusNeutral
	}
}

// Rules holds the validated declarative simulation rules.
type Rules struct {
	FoodProductionPerPopulation           int64             `json:"food_production_per_population"`
	FoodConsumptionPerPopulation          int64             `json:"food_consumption_per_population"`
	EnergyProductionPerPopulation         int64             `json:"energy_production_per_population"`
	EnergyConsumptionPerPopulation        int64             `json:"energy_consumption_per_population"`
	MaterialsProductionPerTenPopulation   int64             `json:"materials_production_per_ten_population"`
	PopulationGrowthBasisPoints           int64             `json:"population_growth_basis_points"`
	ShortagePopulationDeclineBasisPoints  int64             `json:"shortage_population_decline_basis_points"`
	ShortageStabilityPenalty              int64             `json:"shortage_stability_penalty"`
	NormalStabilityRecovery               int64             `json:"normal_stability_recovery"`
	TechnologyProductionBonusPerPointBPS  int64             `json:"technology_production_bonus_per_point_bps"`
	TechnologyStabilityBonusPerPointBPS   int64             `json:"technology_stability_bonus_per_point_bps"`
	ConditionalRules                      []ConditionalRule `json:"conditional_rules"`
}

// DefaultRules returns the rules specified by the Chronos reference scenario.
func DefaultRules() Rules {
	return Rules{
		FoodProductionPerPopulation:          2,
		FoodConsumptionPerPopulation:         1,
		EnergyProductionPerPopulation:        1,
		EnergyConsumptionPerPopulation:       1,
		MaterialsProductionPerTenPopulation:  1,
		PopulationGrowthBasisPoints:          100,
		ShortagePopulationDeclineBasisPoints: 200,
		ShortageStabilityPenalty:             20,
		NormalStabilityRecovery:              5,
		ConditionalRules:                     []ConditionalRule{},
	}
}

// Predicate is a strictly declarative boolean expression tree.
// Exactly one of Op ("AND"/"OR") or Comparator must be set.
type Predicate struct {
	Op         string      `json:"op,omitempty"`
	Comparator string      `json:"comparator,omitempty"`
	Field      string      `json:"field,omitempty"`
	Value      int64       `json:"value,omitempty"`
	Conditions []Predicate `json:"conditions,omitempty"`
}

// Effect describes a signed change applied to a faction resource or a relationship.
type Effect struct {
	TargetFactionID       string `json:"target_faction_id,omitempty"`
	SourceFactionID       string `json:"source_faction_id,omitempty"`
	DestinationFactionID  string `json:"destination_faction_id,omitempty"`
	Resource              string `json:"resource"`
	Delta                 int64  `json:"delta"`
}

// ConditionalRule is a declarative rule evaluated once after stability updates.
type ConditionalRule struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Priority   int64      `json:"priority"`
	Once       bool       `json:"once"`
	Predicate  Predicate  `json:"predicate"`
	Effects    []Effect   `json:"effects"`
}

// TriggerType identifies an event trigger.
const (
	TriggerScheduled   = "scheduled"
	TriggerConditional = "conditional"
)

// EventTrigger configures when an event fires.
type EventTrigger struct {
	Type      string    `json:"type"`
	Tick      int64     `json:"tick,omitempty"`
	Predicate *Predicate `json:"predicate,omitempty"`
	Once      bool      `json:"once,omitempty"`
}

// Event is a scheduled or conditional event belonging to a timeline.
type Event struct {
	ID            string       `json:"id"`
	Name          string       `json:"name"`
	Description   string       `json:"description,omitempty"`
	Trigger       EventTrigger `json:"trigger"`
	Effects       []Effect     `json:"effects"`
	Status        string       `json:"status"`
	ExecutionTick *int64       `json:"execution_tick,omitempty"`
}

const (
	EventStatusPending  = "pending"
	EventStatusExecuted = "executed"
)

// State is the deterministic simulation state of a timeline at a committed tick.
type State struct {
	SchemaVersion    int64          `json:"schema_version"`
	Tick             int64          `json:"tick"`
	RNGState         Uint64         `json:"rng_state"`
	Factions         []Faction      `json:"factions"`
	Relationships    []Relationship `json:"relationships"`
	ExecutedEventIDs []string       `json:"executed_event_ids"`
}

// Config is the immutable simulation configuration used by Step.
type Config struct {
	Seed   int64     `json:"seed"`
	Rules  Rules     `json:"rules"`
	Events []Event   `json:"events"`
}

// Execution records an event or conditional rule fired during a tick.
type Execution struct {
	EventID   string   `json:"event_id"`
	EventName string   `json:"event_name"`
	Source    string   `json:"source"`
	Effects   []Effect `json:"effects"`
}

// InitialState builds tick-zero state from configured factions and relationships.
func InitialState(seed int64, factions []Faction, relationships []Relationship) State {
	fs := make([]Faction, len(factions))
	copy(fs, factions)
	SortFactions(fs)
	rs := make([]Relationship, len(relationships))
	copy(rs, relationships)
	SortRelationships(rs)
	return State{
		SchemaVersion:    SchemaVersion,
		Tick:             0,
		RNGState:         seedToRNG(seed),
		Factions:         fs,
		Relationships:    rs,
		ExecutedEventIDs: []string{},
	}
}

func SortFactions(fs []Faction) {
	sort.Slice(fs, func(i, j int) bool { return fs[i].ID < fs[j].ID })
}

func SortRelationships(rs []Relationship) {
	sort.Slice(rs, func(i, j int) bool {
		if rs[i].SourceFactionID != rs[j].SourceFactionID {
			return rs[i].SourceFactionID < rs[j].SourceFactionID
		}
		return rs[i].TargetFactionID < rs[j].TargetFactionID
	})
}

// ValidateState validates ranges, stable identifiers, uniqueness and ordering invariants.
func ValidateState(s State) error {
	if s.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported state schema version %d", s.SchemaVersion)
	}
	if s.Tick < 0 || s.Tick > MaxTick {
		return fmt.Errorf("tick out of range")
	}
	if len(s.Factions) > MaxFactions {
		return fmt.Errorf("too many factions (max %d)", MaxFactions)
	}
	if len(s.Relationships) > MaxRelationships {
		return fmt.Errorf("too many relationships (max %d)", MaxRelationships)
	}
	ids := make(map[string]struct{}, len(s.Factions))
	for _, f := range s.Factions {
		if err := validateID(f.ID); err != nil {
			return fmt.Errorf("faction id: %w", err)
		}
		if _, ok := ids[f.ID]; ok {
			return fmt.Errorf("duplicate faction id %q", f.ID)
		}
		ids[f.ID] = struct{}{}
		if f.Name == "" || len(f.Name) > 120 {
			return fmt.Errorf("faction %q has invalid name", f.ID)
		}
		if len(f.Description) > 1000 {
			return fmt.Errorf("faction %q description too long", f.ID)
		}
		for _, v := range []int64{f.Population, f.Food, f.Energy, f.Materials} {
			if v < 0 || v > MaxResource {
				return fmt.Errorf("faction %q resource out of range", f.ID)
			}
		}
		if f.Technology < 0 || f.Technology > 1000 {
			return fmt.Errorf("faction %q technology must be 0..1000", f.ID)
		}
		if f.Stability < 0 || f.Stability > 1000 {
			return fmt.Errorf("faction %q stability must be 0..1000", f.ID)
		}
		for _, m := range []Modifiers{f.ProductionModifiers, f.ConsumptionModifiers} {
			for _, bp := range []int64{m.Food, m.Energy, m.Materials} {
				if bp < -10000 || bp > 10000 {
					return fmt.Errorf("faction %q modifier out of range -10000..10000", f.ID)
				}
			}
		}
	}
	seenRel := make(map[[2]string]struct{}, len(s.Relationships))
	for _, r := range s.Relationships {
		if _, ok := ids[r.SourceFactionID]; !ok {
			return fmt.Errorf("relationship source %q unknown", r.SourceFactionID)
		}
		if _, ok := ids[r.TargetFactionID]; !ok {
			return fmt.Errorf("relationship target %q unknown", r.TargetFactionID)
		}
		if r.SourceFactionID == r.TargetFactionID {
			return fmt.Errorf("relationship cannot reference the same faction")
		}
		if r.Score < -100 || r.Score > 100 {
			return fmt.Errorf("relationship score must be -100..100")
		}
		if r.Status != StatusForScore(r.Score) {
			return fmt.Errorf("relationship status %q does not match score %d", r.Status, r.Score)
		}
		key := [2]string{r.SourceFactionID, r.TargetFactionID}
		if _, ok := seenRel[key]; ok {
			return fmt.Errorf("duplicate relationship %q -> %q", key[0], key[1])
		}
		seenRel[key] = struct{}{}
	}
	seenExec := make(map[string]struct{}, len(s.ExecutedEventIDs))
	for _, id := range s.ExecutedEventIDs {
		if err := validateID(id); err != nil {
			return fmt.Errorf("executed event id: %w", err)
		}
		if _, ok := seenExec[id]; ok {
			return fmt.Errorf("duplicate executed event id %q", id)
		}
		seenExec[id] = struct{}{}
	}
	return nil
}

func validateID(id string) error {
	if len(id) < 1 || len(id) > 80 {
		return fmt.Errorf("must be 1..80 characters")
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == ':' || r == '.' {
			continue
		}
		return fmt.Errorf("contains invalid character %q", r)
	}
	return nil
}

// ValidateConfig validates rules, events and effects before persistence or execution.
func ValidateConfig(cfg Config, state State) error {
	r := cfg.Rules
	for name, v := range map[string]int64{
		"food_production_per_population":            r.FoodProductionPerPopulation,
		"food_consumption_per_population":           r.FoodConsumptionPerPopulation,
		"energy_production_per_population":          r.EnergyProductionPerPopulation,
		"energy_consumption_per_population":         r.EnergyConsumptionPerPopulation,
		"materials_production_per_ten_population":   r.MaterialsProductionPerTenPopulation,
		"population_growth_basis_points":            r.PopulationGrowthBasisPoints,
		"shortage_population_decline_basis_points":  r.ShortagePopulationDeclineBasisPoints,
		"shortage_stability_penalty":                r.ShortageStabilityPenalty,
		"normal_stability_recovery":                 r.NormalStabilityRecovery,
		"technology_production_bonus_per_point_bps": r.TechnologyProductionBonusPerPointBPS,
		"technology_stability_bonus_per_point_bps":  r.TechnologyStabilityBonusPerPointBPS,
	} {
		if v < 0 || v > 100000 {
			return fmt.Errorf("rule %s must be 0..100000", name)
		}
	}
	if r.TechnologyProductionBonusPerPointBPS > 10 {
		return fmt.Errorf("technology_production_bonus_per_point_bps must be 0..10")
	}
	if r.TechnologyStabilityBonusPerPointBPS > 10 {
		return fmt.Errorf("technology_stability_bonus_per_point_bps must be 0..10")
	}
	if len(r.ConditionalRules) > MaxConditional {
		return fmt.Errorf("too many conditional rules (max %d)", MaxConditional)
	}
	factions := factionSet(state)
	for i, cr := range r.ConditionalRules {
		if err := validateID(cr.ID); err != nil {
			return fmt.Errorf("conditional rule[%d] id: %w", i, err)
		}
		if cr.Name == "" || len(cr.Name) > 160 {
			return fmt.Errorf("conditional rule %q invalid name", cr.ID)
		}
		if cr.Priority < -1000000 || cr.Priority > 1000000 {
			return fmt.Errorf("conditional rule %q priority out of range", cr.ID)
		}
		if err := ValidatePredicate(cr.Predicate, 0); err != nil {
			return fmt.Errorf("conditional rule %q predicate: %w", cr.ID, err)
		}
		if err := validateEffects(cr.Effects, factions); err != nil {
			return fmt.Errorf("conditional rule %q effects: %w", cr.ID, err)
		}
	}
	ruleIDs := make(map[string]struct{}, len(r.ConditionalRules))
	for _, cr := range r.ConditionalRules {
		if _, ok := ruleIDs[cr.ID]; ok {
			return fmt.Errorf("duplicate conditional rule id %q", cr.ID)
		}
		ruleIDs[cr.ID] = struct{}{}
	}
	if len(cfg.Events) > MaxEvents {
		return fmt.Errorf("too many events (max %d)", MaxEvents)
	}
	eventIDs := make(map[string]struct{}, len(cfg.Events))
	for i, e := range cfg.Events {
		if err := validateID(e.ID); err != nil {
			return fmt.Errorf("event[%d] id: %w", i, err)
		}
		if _, ok := eventIDs[e.ID]; ok {
			return fmt.Errorf("duplicate event id %q", e.ID)
		}
		eventIDs[e.ID] = struct{}{}
		if e.Name == "" || len(e.Name) > 160 {
			return fmt.Errorf("event %q invalid name", e.ID)
		}
		if len(e.Description) > 1000 {
			return fmt.Errorf("event %q description too long", e.ID)
		}
		switch e.Trigger.Type {
		case TriggerScheduled:
			if e.Trigger.Tick < 1 || e.Trigger.Tick > MaxTick {
				return fmt.Errorf("event %q scheduled tick must be >= 1", e.ID)
			}
			if e.Trigger.Predicate != nil {
				return fmt.Errorf("event %q scheduled trigger cannot have a predicate", e.ID)
			}
		case TriggerConditional:
			if e.Trigger.Predicate == nil {
				return fmt.Errorf("event %q conditional trigger requires a predicate", e.ID)
			}
			if err := ValidatePredicate(*e.Trigger.Predicate, 0); err != nil {
				return fmt.Errorf("event %q predicate: %w", e.ID, err)
			}
		default:
			return fmt.Errorf("event %q invalid trigger type %q", e.ID, e.Trigger.Type)
		}
		if err := validateEffects(e.Effects, factions); err != nil {
			return fmt.Errorf("event %q effects: %w", e.ID, err)
		}
		if e.Status != EventStatusPending && e.Status != EventStatusExecuted {
			return fmt.Errorf("event %q invalid status %q", e.ID, e.Status)
		}
	}
	return nil
}

func factionSet(s State) map[string]struct{} {
	m := make(map[string]struct{}, len(s.Factions))
	for _, f := range s.Factions {
		m[f.ID] = struct{}{}
	}
	return m
}

func validateEffects(effects []Effect, factions map[string]struct{}) error {
	if len(effects) > MaxEffectsPerItem {
		return fmt.Errorf("too many effects (max %d)", MaxEffectsPerItem)
	}
	for i, e := range effects {
		switch e.Resource {
		case "food", "energy", "materials", "population", "technology", "stability":
			if _, ok := factions[e.TargetFactionID]; !ok {
				return fmt.Errorf("effect[%d] unknown target faction %q", i, e.TargetFactionID)
			}
			if e.SourceFactionID != "" || e.DestinationFactionID != "" {
				return fmt.Errorf("effect[%d] resource effect must not set relationship endpoints", i)
			}
		case "relationship":
			if _, ok := factions[e.SourceFactionID]; !ok {
				return fmt.Errorf("effect[%d] unknown source faction %q", i, e.SourceFactionID)
			}
			if _, ok := factions[e.DestinationFactionID]; !ok {
				return fmt.Errorf("effect[%d] unknown destination faction %q", i, e.DestinationFactionID)
			}
			if e.SourceFactionID == e.DestinationFactionID {
				return fmt.Errorf("effect[%d] relationship endpoints must differ", i)
			}
			if strings.TrimSpace(e.TargetFactionID) != "" {
				return fmt.Errorf("effect[%d] relationship effect must not set target_faction_id", i)
			}
		default:
			return fmt.Errorf("effect[%d] invalid resource %q", i, e.Resource)
		}
		if e.Delta < -MaxResource || e.Delta > MaxResource {
			return fmt.Errorf("effect[%d] delta out of range", i)
		}
	}
	return nil
}
