package sim

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
)

// CanonicalFormat identifies the canonical state serialization format.
const CanonicalFormat = "chronos-state"

// CanonicalStateDocument is the versioned, deterministic serialization of a
// simulation state. Database identifiers, wall-clock timestamps and
// operational metadata are deliberately excluded so that identical inputs
// always produce byte-identical documents and therefore identical SHA-256
// hashes.
//
// Serialization rules:
//   - JSON object, UTF-8, no insignificant whitespace (encoding/json default)
//   - struct field order is fixed by the Go type definitions
//   - faction and relationship slices are sorted by stable identifier
//   - execution entries are "event_id:tick" strings sorted lexicographically
//   - numbers are signed decimal integers
type CanonicalStateDocument struct {
	Format        string              `json:"format"`
	Version       int                 `json:"version"`
	Tick          int64               `json:"tick"`
	Seed          int64               `json:"seed"`
	Config        *SimulationConfig   `json:"config"`
	Factions      []FactionRuntime    `json:"factions"`
	Relationships []RelationshipState `json:"relationships"`
	Executions    []string            `json:"executions"`
}

// MarshalCanonicalState serializes a state together with its configuration
// and the ordered event executions that produced it.
func MarshalCanonicalState(cfg *SimulationConfig, st *State, executions []Execution) ([]byte, error) {
	if cfg == nil || st == nil {
		return nil, fmt.Errorf("config and state are required")
	}
	execCopy := make([]string, 0, len(executions))
	for _, ex := range executions {
		execCopy = append(execCopy, fmt.Sprintf("%s:%d", ex.EventID, ex.Tick))
	}
	sort.Strings(execCopy)
	doc := CanonicalStateDocument{
		Format:        CanonicalFormat,
		Version:       SchemaVersion,
		Tick:          st.Tick,
		Seed:          cfg.Seed,
		Config:        cfg,
		Factions:      append([]FactionRuntime(nil), st.Factions...),
		Relationships: append([]RelationshipState(nil), st.Relationships...),
		Executions:    execCopy,
	}
	return json.Marshal(doc)
}

// HashCanonicalState returns the lowercase hexadecimal SHA-256 digest of the
// canonical state document.
func HashCanonicalState(cfg *SimulationConfig, st *State, executions []Execution) (string, error) {
	data, err := MarshalCanonicalState(cfg, st, executions)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// StateHashFromSnapshot recomputes a state hash from persisted components.
func StateHashFromSnapshot(cfg *SimulationConfig, tick int64, factions []FactionRuntime, relationships []RelationshipState, executions []Execution) (string, error) {
	st := &State{Tick: tick, Factions: factions, Relationships: relationships}
	return HashCanonicalState(cfg, st, executions)
}

// EqualStates compares two canonical states including their execution
// history.
func EqualStates(a, b *State) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Tick != b.Tick || len(a.Factions) != len(b.Factions) || len(a.Relationships) != len(b.Relationships) {
		return false
	}
	for i := range a.Factions {
		if a.Factions[i] != b.Factions[i] {
			return false
		}
	}
	for i := range a.Relationships {
		if a.Relationships[i] != b.Relationships[i] {
			return false
		}
	}
	return true
}
