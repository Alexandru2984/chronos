package simulation

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
)

// Basis points: 1 bp = 0.01%
const BasisPointDenom int64 = 10000

type Faction struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Population  int64  `json:"population"`
	Food        int64  `json:"food"`
	Energy      int64  `json:"energy"`
	Materials   int64  `json:"materials"`
	Technology  int64  `json:"technology"` // 0-1000
	Stability   int64  `json:"stability"`  // 0-1000
	// Per-faction modifiers as multipliers in basis points (10000 = 100%).
	FoodProdBp      int64 `json:"food_prod_bp"`
	FoodConsBp      int64 `json:"food_cons_bp"`
	EnergyProdBp    int64 `json:"energy_prod_bp"`
	EnergyConsBp    int64 `json:"energy_cons_bp"`
	MaterialsProdBp int64 `json:"materials_prod_bp"`
}

type Relationship struct {
	SourceFactionID string `json:"source_faction_id"`
	TargetFactionID string `json:"target_faction_id"`
	Score           int64  `json:"score"` // -100..100
}

type State struct {
	Tick          int64          `json:"tick"`
	Factions      []Faction      `json:"factions"`
	Relationships []Relationship `json:"relationships"`
}

type Rules struct {
	FoodProdPerPop        int64 `json:"food_prod_per_pop"`        // default 2
	FoodConsPerPop        int64 `json:"food_cons_per_pop"`        // default 1
	EnergyProdPerPop      int64 `json:"energy_prod_per_pop"`      // default 1
	EnergyConsPerPop      int64 `json:"energy_cons_per_pop"`      // default 1
	MaterialsProdDivPop   int64 `json:"materials_prod_div_pop"`   // default 10 (floor(pop/div))
	PopGrowthBp           int64 `json:"pop_growth_bp"`            // default 100
	PopDeclineBp          int64 `json:"pop_decline_bp"`           // default 200
	ShortageStabilityPen  int64 `json:"shortage_stability_pen"`   // default 20
	NormalStabilityRecov  int64 `json:"normal_stability_recovery"`// default 5
	TechnologyModifierBp  int64 `json:"technology_modifier_bp"`   // default 10000 (100%), applied to production
}

func DefaultRules() Rules {
	return Rules{
		FoodProdPerPop:       2,
		FoodConsPerPop:       1,
		EnergyProdPerPop:     1,
		EnergyConsPerPop:     1,
		MaterialsProdDivPop:  10,
		PopGrowthBp:          100,
		PopDeclineBp:         200,
		ShortageStabilityPen: 20,
		NormalStabilityRecov: 5,
		TechnologyModifierBp: 10000,
	}
}

func (r Rules) Validate() error {
	if r.FoodProdPerPop < 0 || r.FoodConsPerPop < 0 || r.EnergyProdPerPop < 0 || r.EnergyConsPerPop < 0 {
		return fmt.Errorf("production/consumption rates must be non-negative")
	}
	if r.MaterialsProdDivPop <= 0 {
		return fmt.Errorf("materials_prod_div_pop must be positive")
	}
	if r.PopGrowthBp < 0 || r.PopDeclineBp < 0 {
		return fmt.Errorf("population rate basis points must be non-negative")
	}
	if r.ShortageStabilityPen < 0 || r.NormalStabilityRecov < 0 {
		return fmt.Errorf("stability adjustments must be non-negative")
	}
	if r.TechnologyModifierBp < 0 {
		return fmt.Errorf("technology_modifier_bp must be non-negative")
	}
	// sanity upper bounds to prevent overflow abuse
	limits := []struct {
		name string
		v    int64
		max  int64
	}{
		{"food_prod_per_pop", r.FoodProdPerPop, 1_000_000},
		{"food_cons_per_pop", r.FoodConsPerPop, 1_000_000},
		{"energy_prod_per_pop", r.EnergyProdPerPop, 1_000_000},
		{"energy_cons_per_pop", r.EnergyConsPerPop, 1_000_000},
		{"materials_prod_div_pop", r.MaterialsProdDivPop, 1_000_000},
		{"pop_growth_bp", r.PopGrowthBp, 100_000},
		{"pop_decline_bp", r.PopDeclineBp, 100_000},
		{"shortage_stability_pen", r.ShortageStabilityPen, 1000},
		{"normal_stability_recovery", r.NormalStabilityRecov, 1000},
		{"technology_modifier_bp", r.TechnologyModifierBp, 1_000_000},
	}
	for _, l := range limits {
		if l.v > l.max {
			return fmt.Errorf("%s exceeds maximum %d", l.name, l.max)
		}
	}
	return nil
}

type EventKind string

const (
	EventScheduled  EventKind = "scheduled"
	EventConditional EventKind = "conditional"
)

type EventStatus string

const (
	EventPending  EventStatus = "pending"
	EventExecuted EventStatus = "executed"
)

type Effect struct {
	TargetFactionID string `json:"target_faction_id,omitempty"`
	SourceFactionID string `json:"source_faction_id,omitempty"` // for relationship effects
	Target2FactionID string `json:"target2_faction_id,omitempty"`
	Op              string `json:"op"`   // add, sub, set
	Field           string `json:"field"` // food, energy, materials, population, technology, stability, relationship_score
	Amount          int64  `json:"amount"`
}

type Condition struct {
	Op    string      `json:"op,omitempty"`    // and, or, gt,gte,lt,lte,eq,neq
	Field string      `json:"field,omitempty"` // faction field or relationship_score
	TargetFactionID string `json:"target_faction_id,omitempty"`
	SourceFactionID string `json:"source_faction_id,omitempty"`
	Target2FactionID string `json:"target2_faction_id,omitempty"`
	Value int64       `json:"value,omitempty"`
	Children []Condition `json:"children,omitempty"`
}

type Event struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Description string      `json:"description,omitempty"`
	Kind        EventKind   `json:"kind"`
	Tick        int64       `json:"tick,omitempty"` // for scheduled
	Condition   *Condition  `json:"condition,omitempty"`
	Effects     []Effect    `json:"effects"`
	Status      EventStatus `json:"status"`
	Priority    int64       `json:"priority"`
	OneTime     bool        `json:"one_time"`
}

type TickResult struct {
	State          State    `json:"state"`
	ExecutedEvents []string `json:"executed_events"`
}

// CanonicalState is the deterministic subset used for hashing/replay.
type CanonicalState struct {
	Tick          int64          `json:"tick"`
	Factions      []Faction      `json:"factions"`
	Relationships []Relationship `json:"relationships"`
}

func (s State) Canonical() CanonicalState {
	c := CanonicalState{Tick: s.Tick}
	c.Factions = append([]Faction(nil), s.Factions...)
	sort.Slice(c.Factions, func(i, j int) bool { return c.Factions[i].ID < c.Factions[j].ID })
	c.Relationships = append([]Relationship(nil), s.Relationships...)
	sort.Slice(c.Relationships, func(i, j int) bool {
		if c.Relationships[i].SourceFactionID != c.Relationships[j].SourceFactionID {
			return c.Relationships[i].SourceFactionID < c.Relationships[j].SourceFactionID
		}
		return c.Relationships[i].TargetFactionID < c.Relationships[j].TargetFactionID
	})
	return c
}

func (s State) Hash() (string, error) {
	b, err := json.Marshal(s.Canonical())
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

func (s State) Clone() State {
	b, _ := json.Marshal(s)
	var out State
	_ = json.Unmarshal(b, &out)
	return out
}

func Clamp(v, lo, hi int64) int64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
