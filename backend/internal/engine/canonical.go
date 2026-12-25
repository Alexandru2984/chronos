package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/chronos/backend/internal/domain"
)

// NormalizeState returns a deep copy of SimulationState with all slices
// deterministically sorted and deduplicated.
func NormalizeState(in domain.SimulationState) domain.SimulationState {
	out := domain.SimulationState{
		SchemaVersion:     in.SchemaVersion,
		Tick:              in.Tick,
		Seed:              in.Seed,
		RNGState:          in.RNGState,
		Factions:          make([]domain.FactionState, len(in.Factions)),
		Relationships:     make([]domain.RelationshipState, len(in.Relationships)),
		ExecutedEventKeys: make([]string, 0, len(in.ExecutedEventKeys)),
	}
	if out.SchemaVersion == 0 {
		out.SchemaVersion = domain.CurrentSchemaVersion
	}

	copy(out.Factions, in.Factions)
	sort.Slice(out.Factions, func(i, j int) bool {
		return out.Factions[i].Key < out.Factions[j].Key
	})

	copy(out.Relationships, in.Relationships)
	sort.Slice(out.Relationships, func(i, j int) bool {
		if out.Relationships[i].SourceFactionKey != out.Relationships[j].SourceFactionKey {
			return out.Relationships[i].SourceFactionKey < out.Relationships[j].SourceFactionKey
		}
		return out.Relationships[i].TargetFactionKey < out.Relationships[j].TargetFactionKey
	})

	if len(in.ExecutedEventKeys) > 0 {
		sortedKeys := make([]string, len(in.ExecutedEventKeys))
		copy(sortedKeys, in.ExecutedEventKeys)
		sort.Strings(sortedKeys)
		for i, k := range sortedKeys {
			if i == 0 || k != sortedKeys[i-1] {
				out.ExecutedEventKeys = append(out.ExecutedEventKeys, k)
			}
		}
	}

	return out
}

// CanonicalJSON serializes the normalized deterministic simulation state into
// compact UTF-8 JSON with fixed struct field ordering and sorted collections.
// Database UUIDs, timestamps, and operational metadata are strictly excluded.
func CanonicalJSON(state domain.SimulationState) ([]byte, error) {
	norm := NormalizeState(state)
	b, err := json.Marshal(norm)
	if err != nil {
		return nil, fmt.Errorf("marshal canonical state: %w", err)
	}
	return b, nil
}

// ComputeStateHash returns the lowercase hex SHA-256 hash of CanonicalJSON(state).
func ComputeStateHash(state domain.SimulationState) (string, []byte, error) {
	raw, err := CanonicalJSON(state)
	if err != nil {
		return "", nil, err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), raw, nil
}

// BuildInitialState constructs the deterministic tick-0 SimulationState from
// universe seed, factions, and relationships.
func BuildInitialState(seed int64, factions []domain.Faction, relationships []domain.Relationship) (domain.SimulationState, error) {
	rng := NewDeterministicRNG(seed)
	fs := make([]domain.FactionState, 0, len(factions))
	seenFactions := make(map[string]bool, len(factions))
	for _, f := range factions {
		if err := ValidateFactionValues(f.Key, f.Name, f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability, f.ProductionModifiers, f.ConsumptionModifiers); err != nil {
			return domain.SimulationState{}, err
		}
		if seenFactions[f.Key] {
			return domain.SimulationState{}, fmt.Errorf("duplicate faction key %q", f.Key)
		}
		seenFactions[f.Key] = true
		fs = append(fs, domain.FactionState{
			Key:                  f.Key,
			Name:                 f.Name,
			Population:           f.Population,
			Food:                 f.Food,
			Energy:               f.Energy,
			Materials:            f.Materials,
			Technology:           f.Technology,
			Stability:            f.Stability,
			ProductionModifiers:  f.ProductionModifiers,
			ConsumptionModifiers: f.ConsumptionModifiers,
		})
	}

	rs := make([]domain.RelationshipState, 0, len(relationships))
	seenRel := make(map[string]bool, len(relationships))
	for _, r := range relationships {
		if err := ValidateRelationshipValues(r.SourceFactionKey, r.TargetFactionKey, r.Score, r.Status); err != nil {
			return domain.SimulationState{}, err
		}
		if !seenFactions[r.SourceFactionKey] || !seenFactions[r.TargetFactionKey] {
			return domain.SimulationState{}, fmt.Errorf("relationship references unknown faction (%q -> %q)", r.SourceFactionKey, r.TargetFactionKey)
		}
		pair := r.SourceFactionKey + "\x00" + r.TargetFactionKey
		if seenRel[pair] {
			return domain.SimulationState{}, fmt.Errorf("duplicate relationship (%q -> %q)", r.SourceFactionKey, r.TargetFactionKey)
		}
		seenRel[pair] = true
		status := r.Status
		if status == "" {
			status = domain.RelationshipStatusFromScore(r.Score)
		}
		rs = append(rs, domain.RelationshipState{
			SourceFactionKey: r.SourceFactionKey,
			TargetFactionKey: r.TargetFactionKey,
			Score:            r.Score,
			Status:           status,
		})
	}

	state := domain.SimulationState{
		SchemaVersion:     domain.CurrentSchemaVersion,
		Tick:              0,
		Seed:              seed,
		RNGState:          rng.State(),
		Factions:          fs,
		Relationships:     rs,
		ExecutedEventKeys: []string{},
	}
	return NormalizeState(state), nil
}

// ComputeSummary calculates deterministic aggregate statistics for a snapshot.
func ComputeSummary(state domain.SimulationState, shortageCount int64, eventsExecuted int64) domain.SnapshotSummary {
	var sum domain.SnapshotSummary
	sum.FactionCount = int64(len(state.Factions))
	sum.ShortageCount = shortageCount
	sum.EventsExecuted = eventsExecuted
	if len(state.Factions) == 0 {
		return sum
	}
	var totalTech, totalStab int64
	for _, f := range state.Factions {
		sum.TotalPopulation = SafeAddClamped(sum.TotalPopulation, f.Population, 0, MaxSimValue)
		sum.TotalFood = SafeAddClamped(sum.TotalFood, f.Food, 0, MaxSimValue)
		sum.TotalEnergy = SafeAddClamped(sum.TotalEnergy, f.Energy, 0, MaxSimValue)
		sum.TotalMaterials = SafeAddClamped(sum.TotalMaterials, f.Materials, 0, MaxSimValue)
		totalTech += f.Technology
		totalStab += f.Stability
	}
	sum.AvgTechnology = totalTech / int64(len(state.Factions))
	sum.AvgStability = totalStab / int64(len(state.Factions))
	return sum
}
