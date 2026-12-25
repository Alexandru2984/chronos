package sim

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"
)

// FactionState is the per-faction simulation state at a committed tick.
type FactionState struct {
	ID                      string `json:"id"`
	Population              int64  `json:"population"`
	Food                    int64  `json:"food"`
	Energy                  int64  `json:"energy"`
	Materials               int64  `json:"materials"`
	Technology              int64  `json:"technology"`
	Stability               int64  `json:"stability"`
	ProductionModifierBps   int64  `json:"production_modifier_bps"`
	ConsumptionModifierBps  int64  `json:"consumption_modifier_bps"`
}

// Relationship is a diplomatic relationship between two factions.
type Relationship struct {
	SourceFactionID string `json:"source_faction_id"`
	TargetFactionID string `json:"target_faction_id"`
	Score           int64  `json:"score"`
	Status          string `json:"status"`
}

// StatusForScore derives the cooperation/hostility status from a score.
func StatusForScore(score int64) string {
	if score >= 25 {
		return "cooperative"
	}
	if score <= -25 {
		return "hostile"
	}
	return "neutral"
}

// State is a complete canonical simulation state at one tick.
type State struct {
	Tick          int64          `json:"tick"`
	Factions      []FactionState `json:"factions"`
	Relationships []Relationship `json:"relationships"`
}

// Rules holds the declarative simulation rules for a timeline.
type Rules struct {
	FoodProductionPerPop    int64            `json:"food_production_per_pop"`
	FoodConsumptionPerPop   int64            `json:"food_consumption_per_pop"`
	EnergyProductionPerPop  int64            `json:"energy_production_per_pop"`
	EnergyConsumptionPerPop int64            `json:"energy_consumption_per_pop"`
	MaterialsDivisor        int64            `json:"materials_divisor"`
	GrowthBps               int64            `json:"growth_bps"`
	DeclineBps              int64            `json:"decline_bps"`
	ShortageStabilityPenalty int64           `json:"shortage_stability_penalty"`
	StabilityRecovery       int64            `json:"stability_recovery"`
	TechnologyGrowth        int64            `json:"technology_growth"`
	ConditionalRules        []ConditionalRule `json:"conditional_rules,omitempty"`
}

// DefaultRules returns the specification-mandated default rules.
func DefaultRules() Rules {
	return Rules{
		FoodProductionPerPop:     2,
		FoodConsumptionPerPop:    1,
		EnergyProductionPerPop:   1,
		EnergyConsumptionPerPop:  1,
		MaterialsDivisor:         10,
		GrowthBps:                100,
		DeclineBps:               200,
		ShortageStabilityPenalty: 20,
		StabilityRecovery:        5,
		TechnologyGrowth:         0,
		ConditionalRules:         []ConditionalRule{},
	}
}

// ValidateRules checks a rule set for invalid fields/ranges.
func ValidateRules(r Rules) error {
	if r.MaterialsDivisor <= 0 {
		return fmt.Errorf("materials_divisor must be > 0")
	}
	neg := []struct {
		name string
		v    int64
	}{
		{"food_production_per_pop", r.FoodProductionPerPop},
		{"food_consumption_per_pop", r.FoodConsumptionPerPop},
		{"energy_production_per_pop", r.EnergyProductionPerPop},
		{"energy_consumption_per_pop", r.EnergyConsumptionPerPop},
		{"growth_bps", r.GrowthBps},
		{"decline_bps", r.DeclineBps},
		{"shortage_stability_penalty", r.ShortageStabilityPenalty},
		{"stability_recovery", r.StabilityRecovery},
	}
	for _, f := range neg {
		if f.v < 0 {
			return fmt.Errorf("%s must be >= 0", f.name)
		}
	}
	if r.GrowthBps > 100000 || r.DeclineBps > 100000 {
		return fmt.Errorf("growth/decline bps out of range (max 100000)")
	}
	if r.FoodProductionPerPop > 1000000 || r.FoodConsumptionPerPop > 1000000 ||
		r.EnergyProductionPerPop > 1000000 || r.EnergyConsumptionPerPop > 1000000 {
		return fmt.Errorf("resource rates out of range (max 1000000)")
	}
	if r.ShortageStabilityPenalty > 100000 || r.StabilityRecovery > 100000 {
		return fmt.Errorf("stability values out of range (max 100000)")
	}
	if r.TechnologyGrowth < -1000 || r.TechnologyGrowth > 1000 {
		return fmt.Errorf("technology_growth out of range [-1000,1000]")
	}
	seen := map[string]bool{}
	for _, cr := range r.ConditionalRules {
		if cr.ID == "" {
			return fmt.Errorf("conditional rule missing id")
		}
		if seen[cr.ID] {
			return fmt.Errorf("duplicate conditional rule id %q", cr.ID)
		}
		seen[cr.ID] = true
		if err := ValidatePredicate(cr.Predicate); err != nil {
			return fmt.Errorf("conditional rule %q: %w", cr.ID, err)
		}
		for _, e := range cr.Effects {
			if err := e.ValidateRateEffect(); err != nil {
				return fmt.Errorf("conditional rule %q: %w", cr.ID, err)
			}
		}
	}
	return nil
}

// ConditionalRule modifies effective rates for a tick when its predicate holds.
type ConditionalRule struct {
	ID        string    `json:"id"`
	Priority  int64     `json:"priority"`
	Predicate Predicate `json:"predicate"`
	Effects   []RateEffect `json:"effects"`
}

// RateEffect carries a delta applied to one effective rate field.
type RateEffect struct {
	Field string `json:"field"` // food_production_per_pop, etc. (see rateFields)
	Delta int64  `json:"delta"`
}

var rateFields = map[string]bool{
	"food_production_per_pop": true, "food_consumption_per_pop": true,
	"energy_production_per_pop": true, "energy_consumption_per_pop": true,
	"growth_bps": true, "decline_bps": true,
	"shortage_stability_penalty": true, "stability_recovery": true,
	"technology_growth": true,
}

func (e RateEffect) ValidateRateEffect() error {
	if !rateFields[e.Field] {
		return fmt.Errorf("invalid rate effect field %q", e.Field)
	}
	if e.Delta < -1000000 || e.Delta > 1000000 {
		return fmt.Errorf("rate effect delta out of range")
	}
	return nil
}

// Predicate is a flat AND/OR combination of conditions.
type Predicate struct {
	Logic      string      `json:"logic"` // AND | OR
	Conditions []Condition `json:"conditions"`
}

// Condition compares one state field against a value.
type Condition struct {
	Field         string `json:"field"`
	FactionID     string `json:"faction_id,omitempty"`
	TargetFactionID string `json:"target_faction_id,omitempty"`
	Op            string `json:"op"`
	Value         int64  `json:"value"`
}

var predicateFields = map[string]bool{
	"population": true, "food": true, "energy": true, "materials": true,
	"technology": true, "stability": true, "tick": true, "relationship": true,
}
var predicateOps = map[string]bool{
	"gt": true, "gte": true, "lt": true, "lte": true, "eq": true, "neq": true,
}

// ValidatePredicate checks fields, operators and required references.
func ValidatePredicate(p Predicate) error {
	logic := p.Logic
	if logic == "" {
		logic = "AND"
	}
	if logic != "AND" && logic != "OR" {
		return fmt.Errorf("predicate logic must be AND or OR")
	}
	if len(p.Conditions) == 0 {
		return fmt.Errorf("predicate needs at least one condition")
	}
	if len(p.Conditions) > 64 {
		return fmt.Errorf("predicate too complex (max 64 conditions)")
	}
	for _, c := range p.Conditions {
		if !predicateFields[c.Field] {
			return fmt.Errorf("invalid predicate field %q", c.Field)
		}
		if !predicateOps[c.Op] {
			return fmt.Errorf("invalid predicate operator %q", c.Op)
		}
		if c.Field != "tick" && c.FactionID == "" {
			return fmt.Errorf("predicate field %q requires faction_id", c.Field)
		}
		if c.Field == "relationship" && c.TargetFactionID == "" {
			return fmt.Errorf("relationship predicate requires target_faction_id")
		}
	}
	return nil
}

// Event kinds.
const (
	EventScheduled   = "scheduled"
	EventConditional = "conditional"
)

// EventTrigger is the trigger configuration of an event.
type EventTrigger struct {
	Tick      int64     `json:"tick,omitempty"`      // scheduled events
	Predicate Predicate `json:"predicate,omitempty"` // conditional events
}

// EventEffect is one state mutation performed by an event.
type EventEffect struct {
	Field           string `json:"field"` // food|energy|materials|population|technology|stability|relationship
	FactionID       string `json:"faction_id"`
	TargetFactionID string `json:"target_faction_id,omitempty"`
	Delta           int64  `json:"delta"`
}

var effectFields = map[string]bool{
	"food": true, "energy": true, "materials": true, "population": true,
	"technology": true, "stability": true, "relationship": true,
}

func (e EventEffect) Validate() error {
	if !effectFields[e.Field] {
		return fmt.Errorf("invalid effect field %q", e.Field)
	}
	if e.FactionID == "" {
		return fmt.Errorf("effect requires faction_id")
	}
	if e.Field == "relationship" && e.TargetFactionID == "" {
		return fmt.Errorf("relationship effect requires target_faction_id")
	}
	if e.Delta > math.MaxInt32 || e.Delta < math.MinInt32 {
		return fmt.Errorf("effect delta out of range")
	}
	return nil
}

// Event is a scheduled or conditional event definition.
type Event struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description,omitempty"`
	Kind        string       `json:"kind"`
	Priority    int64        `json:"priority"`
	Enabled     bool         `json:"enabled"`
	Trigger     EventTrigger `json:"trigger"`
	Effects     []EventEffect `json:"effects"`
}

// ValidateEvent checks an event definition. factionIDs may be nil to skip
// referential checks.
func ValidateEvent(ev Event, factionIDs map[string]bool) error {
	if ev.Name == "" || len(ev.Name) > 200 {
		return fmt.Errorf("event name must be 1..200 chars")
	}
	if ev.Kind != EventScheduled && ev.Kind != EventConditional {
		return fmt.Errorf("event kind must be scheduled or conditional")
	}
	if len(ev.Effects) == 0 {
		return fmt.Errorf("event needs at least one effect")
	}
	if len(ev.Effects) > 64 {
		return fmt.Errorf("event has too many effects (max 64)")
	}
	if ev.Kind == EventScheduled && ev.Trigger.Tick <= 0 {
		return fmt.Errorf("scheduled event trigger tick must be > 0")
	}
	if ev.Kind == EventConditional {
		if err := ValidatePredicate(ev.Trigger.Predicate); err != nil {
			return err
		}
	}
	for _, e := range ev.Effects {
		if err := e.Validate(); err != nil {
			return err
		}
		if factionIDs != nil && !factionIDs[e.FactionID] {
			return fmt.Errorf("effect references unknown faction %q", e.FactionID)
		}
	}
	return nil
}

// ValidateFactionState checks faction bounds.
func ValidateFactionState(f FactionState) error {
	if f.ID == "" {
		return fmt.Errorf("faction id required")
	}
	if f.Population < 0 || f.Food < 0 || f.Energy < 0 || f.Materials < 0 {
		return fmt.Errorf("faction %s: resources/population must be >= 0", f.ID)
	}
	if f.Technology < 0 || f.Technology > 1000 {
		return fmt.Errorf("faction %s: technology out of range [0,1000]", f.ID)
	}
	if f.Stability < 0 || f.Stability > 1000 {
		return fmt.Errorf("faction %s: stability out of range [0,1000]", f.ID)
	}
	if f.ProductionModifierBps < 0 || f.ProductionModifierBps > 1000000 {
		return fmt.Errorf("faction %s: production_modifier_bps out of range", f.ID)
	}
	if f.ConsumptionModifierBps < 0 || f.ConsumptionModifierBps > 1000000 {
		return fmt.Errorf("faction %s: consumption_modifier_bps out of range", f.ID)
	}
	return nil
}

// ValidateState checks a full state.
func ValidateState(s State) error {
	seen := map[string]bool{}
	for _, f := range s.Factions {
		if seen[f.ID] {
			return fmt.Errorf("duplicate faction %q", f.ID)
		}
		seen[f.ID] = true
		if err := ValidateFactionState(f); err != nil {
			return err
		}
	}
	for _, r := range s.Relationships {
		if r.Score < -100 || r.Score > 100 {
			return fmt.Errorf("relationship score out of range [-100,100]")
		}
		if !seen[r.SourceFactionID] || !seen[r.TargetFactionID] {
			return fmt.Errorf("relationship references unknown faction")
		}
		if r.SourceFactionID == r.TargetFactionID {
			return fmt.Errorf("relationship source and target must differ")
		}
	}
	return nil
}

// SortState orders factions and relationships deterministically (in place).
func SortState(s *State) {
	sort.Slice(s.Factions, func(i, j int) bool { return s.Factions[i].ID < s.Factions[j].ID })
	sort.Slice(s.Relationships, func(i, j int) bool {
		if s.Relationships[i].SourceFactionID != s.Relationships[j].SourceFactionID {
			return s.Relationships[i].SourceFactionID < s.Relationships[j].SourceFactionID
		}
		return s.Relationships[i].TargetFactionID < s.Relationships[j].TargetFactionID
	})
	for i := range s.Relationships {
		s.Relationships[i].Status = StatusForScore(s.Relationships[i].Score)
	}
}

// CanonicalBytes returns the deterministic canonical serialization of a state.
// Format (documented in docs/simulation-engine.md): compact JSON with fixed
// field order; factions sorted by stable faction id and relationships sorted
// by (source,target), but database identifiers are excluded — relationships
// reference factions by their sorted position index. No timestamps, timeline
// ids or universe ids are included, so the hash is invariant across
// export/import id remapping.
type canonicalFaction struct {
	Population             int64 `json:"population"`
	Food                   int64 `json:"food"`
	Energy                 int64 `json:"energy"`
	Materials              int64 `json:"materials"`
	Technology             int64 `json:"technology"`
	Stability              int64 `json:"stability"`
	ProductionModifierBps  int64 `json:"production_modifier_bps"`
	ConsumptionModifierBps int64 `json:"consumption_modifier_bps"`
}

type canonicalRelationship struct {
	SourceIndex int `json:"source_index"`
	TargetIndex int `json:"target_index"`
	Score       int64 `json:"score"`
	Status      string `json:"status"`
}

type canonicalState struct {
	Tick          int64                   `json:"tick"`
	Factions      []canonicalFaction      `json:"factions"`
	Relationships []canonicalRelationship `json:"relationships"`
}

func CanonicalBytes(s State) ([]byte, error) {
	c := Clone(s)
	SortState(&c)
	idx := map[string]int{}
	cs := canonicalState{Tick: c.Tick, Factions: []canonicalFaction{}, Relationships: []canonicalRelationship{}}
	for i, f := range c.Factions {
		idx[f.ID] = i
		cs.Factions = append(cs.Factions, canonicalFaction{
			Population: f.Population, Food: f.Food, Energy: f.Energy, Materials: f.Materials,
			Technology: f.Technology, Stability: f.Stability,
			ProductionModifierBps: f.ProductionModifierBps, ConsumptionModifierBps: f.ConsumptionModifierBps,
		})
	}
	for _, r := range c.Relationships {
		si, ok1 := idx[r.SourceFactionID]
		ti, ok2 := idx[r.TargetFactionID]
		if !ok1 || !ok2 {
			continue
		}
		cs.Relationships = append(cs.Relationships, canonicalRelationship{
			SourceIndex: si, TargetIndex: ti, Score: r.Score, Status: StatusForScore(r.Score),
		})
	}
	sortCanonicalRels(cs.Relationships)
	return json.Marshal(cs)
}

func sortCanonicalRels(rels []canonicalRelationship) {
	for i := 1; i < len(rels); i++ {
		for j := i; j > 0 && (rels[j].SourceIndex < rels[j-1].SourceIndex ||
			(rels[j].SourceIndex == rels[j-1].SourceIndex && rels[j].TargetIndex < rels[j-1].TargetIndex)); j-- {
			rels[j], rels[j-1] = rels[j-1], rels[j]
		}
	}
}

// Hash returns the SHA-256 hex hash of the canonical state.
func Hash(s State) (string, error) {
	b, err := CanonicalBytes(s)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// Clone returns a deep copy of a state.
func Clone(s State) State {
	out := State{Tick: s.Tick}
	out.Factions = append([]FactionState(nil), s.Factions...)
	out.Relationships = append([]Relationship(nil), s.Relationships...)
	return out
}
