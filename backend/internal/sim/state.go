package sim

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// CanonicalVersion identifies the canonical serialization format.
const CanonicalVersion = 1

// SchemaVersion identifies the universe definition schema.
const SchemaVersion = 1

// FactionState is the simulation-relevant state of one faction.
type FactionState struct {
	Key                  string    `json:"key"`
	Population           int64     `json:"population"`
	Food                 int64     `json:"food"`
	Energy               int64     `json:"energy"`
	Materials            int64     `json:"materials"`
	Technology           int64     `json:"technology"`
	Stability            int64     `json:"stability"`
	ProductionModifiers  Modifiers `json:"productionModifiers"`
	ConsumptionModifiers Modifiers `json:"consumptionModifiers"`
}

// State is the complete simulation state after a committed tick. Field order is
// the canonical serialization order; do not reorder.
type State struct {
	Version       int            `json:"v"`
	Tick          int64          `json:"tick"`
	Factions      []FactionState `json:"factions"`      // sorted by key
	Relationships []Relationship `json:"relationships"` // sorted by source, target
	Fired         []string       `json:"fired"`         // one-time conditional events that ran
	Latched       []string       `json:"latched"`       // repeatable events whose predicate is true
}

// InitialState builds the tick 0 state of a definition.
func InitialState(def Definition) State {
	state := State{
		Version:       CanonicalVersion,
		Factions:      make([]FactionState, 0, len(def.Factions)),
		Relationships: make([]Relationship, 0, len(def.Relationships)),
		Fired:         []string{},
		Latched:       []string{},
	}
	for _, f := range def.Factions {
		state.Factions = append(state.Factions, FactionState{
			Key: f.Key, Population: f.Population, Food: f.Food, Energy: f.Energy,
			Materials: f.Materials, Technology: f.Technology, Stability: f.Stability,
			ProductionModifiers: f.ProductionModifiers, ConsumptionModifiers: f.ConsumptionModifiers,
		})
	}
	for _, r := range def.Relationships {
		if r.Status == "" {
			r.Status = StatusForScore(r.Score)
		}
		state.Relationships = append(state.Relationships, r)
	}
	slices.SortFunc(state.Factions, func(a, b FactionState) int { return strings.Compare(a.Key, b.Key) })
	slices.SortFunc(state.Relationships, compareRelationships)
	return state
}

func compareRelationships(a, b Relationship) int {
	return cmp.Or(strings.Compare(a.Source, b.Source), strings.Compare(a.Target, b.Target))
}

// Clone returns a deep copy.
func (s State) Clone() State {
	s.Factions = append([]FactionState{}, s.Factions...)
	s.Relationships = append([]Relationship{}, s.Relationships...)
	s.Fired = append([]string{}, s.Fired...)
	s.Latched = append([]string{}, s.Latched...)
	return s
}

func (s State) factionIndex(key string) int {
	i, found := slices.BinarySearchFunc(s.Factions, key, func(f FactionState, k string) int {
		return strings.Compare(f.Key, k)
	})
	if !found {
		return -1
	}
	return i
}

func (s State) score(source, target string) int64 {
	i, found := slices.BinarySearchFunc(s.Relationships, Relationship{Source: source, Target: target}, compareRelationships)
	if !found {
		return 0
	}
	return s.Relationships[i].Score
}

// Canonical returns the canonical serialization: compact JSON with a fixed field
// order, sorted arrays, integers only and no identifiers or timestamps that
// come from the database.
func (s State) Canonical() ([]byte, error) {
	s = s.Clone()
	slices.SortFunc(s.Factions, func(a, b FactionState) int { return strings.Compare(a.Key, b.Key) })
	slices.SortFunc(s.Relationships, compareRelationships)
	slices.Sort(s.Fired)
	slices.Sort(s.Latched)
	return json.Marshal(s)
}

// HashBytes returns the hex SHA-256 of canonical bytes.
func HashBytes(canonical []byte) string {
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:])
}

// Encode returns the canonical bytes and their hash.
func (s State) Encode() ([]byte, string, error) {
	data, err := s.Canonical()
	if err != nil {
		return nil, "", fmt.Errorf("encode state: %w", err)
	}
	return data, HashBytes(data), nil
}

// DecodeState parses a serialized state.
func DecodeState(data []byte) (State, error) {
	var s State
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&s); err != nil {
		return State{}, fmt.Errorf("decode state: %w", err)
	}
	if s.Version != CanonicalVersion {
		return State{}, errors.New("decode state: unsupported canonical version")
	}
	return s, nil
}

// Totals are aggregate values used for listings and charts.
type Totals struct {
	Population int64 `json:"population"`
	Food       int64 `json:"food"`
	Energy     int64 `json:"energy"`
	Materials  int64 `json:"materials"`
	Technology int64 `json:"technology"` // mean across factions
	Stability  int64 `json:"stability"`  // mean across factions
}

// Totals sums resources (saturating) and averages technology and stability.
func (s State) Totals() Totals {
	var t Totals
	for _, f := range s.Factions {
		t.Population = satAdd(t.Population, f.Population)
		t.Food = satAdd(t.Food, f.Food)
		t.Energy = satAdd(t.Energy, f.Energy)
		t.Materials = satAdd(t.Materials, f.Materials)
		t.Technology += f.Technology
		t.Stability += f.Stability
	}
	if n := int64(len(s.Factions)); n > 0 {
		t.Technology /= n
		t.Stability /= n
	}
	return t
}
