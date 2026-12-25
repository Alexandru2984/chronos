package engine

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"

	"chronos/backend/internal/domain"
)

// BuildInitialWorldState constructs the normalized canonical tick-0 state from initial factions and relationships.
func BuildInitialWorldState(seed int64, factions []domain.FactionState, rels []domain.RelationshipState) domain.CanonicalWorldState {
	cf := make([]domain.CanonicalFaction, len(factions))
	for i, f := range factions {
		cf[i] = domain.CanonicalFaction{
			ID:                   f.ID,
			Name:                 f.Name,
			Population:           f.Population,
			Food:                 f.Food,
			Energy:               f.Energy,
			Materials:            f.Materials,
			Technology:           f.Technology,
			Stability:            f.Stability,
			Shortage:             false,
			ProductionModifiers:  f.ProductionModifiers,
			ConsumptionModifiers: f.ConsumptionModifiers,
		}
	}
	crels := make([]domain.RelationshipState, len(rels))
	copy(crels, rels)

	ws := domain.CanonicalWorldState{
		SchemaVersion:    domain.SchemaVersion,
		Tick:             0,
		Seed:             seed,
		Factions:         cf,
		Relationships:    crels,
		ExecutedEventIDs: []string{},
	}
	return NormalizeWorldState(ws)
}

// NormalizeWorldState returns a deep copy of ws with deterministic lexicographical slice ordering.
func NormalizeWorldState(ws domain.CanonicalWorldState) domain.CanonicalWorldState {
	factions := make([]domain.CanonicalFaction, len(ws.Factions))
	copy(factions, ws.Factions)
	slices.SortFunc(factions, func(a, b domain.CanonicalFaction) int {
		return cmp.Compare(a.ID, b.ID)
	})

	rels := make([]domain.RelationshipState, len(ws.Relationships))
	copy(rels, ws.Relationships)
	slices.SortFunc(rels, func(a, b domain.RelationshipState) int {
		if c := cmp.Compare(a.SourceFactionID, b.SourceFactionID); c != 0 {
			return c
		}
		return cmp.Compare(a.TargetFactionID, b.TargetFactionID)
	})

	execSet := make(map[string]struct{}, len(ws.ExecutedEventIDs))
	execIDs := make([]string, 0, len(ws.ExecutedEventIDs))
	for _, id := range ws.ExecutedEventIDs {
		if id == "" {
			continue
		}
		if _, exists := execSet[id]; !exists {
			execSet[id] = struct{}{}
			execIDs = append(execIDs, id)
		}
	}
	slices.Sort(execIDs)

	schemaVer := ws.SchemaVersion
	if schemaVer == 0 {
		schemaVer = domain.SchemaVersion
	}

	return domain.CanonicalWorldState{
		SchemaVersion:    schemaVer,
		Tick:             ws.Tick,
		Seed:             ws.Seed,
		Factions:         factions,
		Relationships:    rels,
		ExecutedEventIDs: execIDs,
	}
}

// SerializeCanonical produces deterministic UTF-8 JSON bytes and lowercase SHA-256 hex digest
// for a canonical world state, excluding all database identifiers and wall-clock metadata.
func SerializeCanonical(ws domain.CanonicalWorldState) ([]byte, string, error) {
	norm := NormalizeWorldState(ws)
	raw, err := json.Marshal(norm)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:]), nil
}

// ComputeStateHash returns the SHA-256 hex digest of the canonical state.
func ComputeStateHash(ws domain.CanonicalWorldState) (string, error) {
	_, hash, err := SerializeCanonical(ws)
	return hash, err
}

// SummarizeSnapshot extracts fast aggregate metrics from a snapshot for charts and listings.
func SummarizeSnapshot(snap domain.Snapshot) domain.SnapshotSummary {
	var pop, food, energy, mat, techSum, stabSum int64
	shortages := 0
	n := int64(len(snap.State.Factions))
	for _, f := range snap.State.Factions {
		pop = SafeAdd(pop, f.Population)
		food = SafeAdd(food, f.Food)
		energy = SafeAdd(energy, f.Energy)
		mat = SafeAdd(mat, f.Materials)
		techSum = SafeAdd(techSum, f.Technology)
		stabSum = SafeAdd(stabSum, f.Stability)
		if f.Shortage {
			shortages++
		}
	}
	var avgTech, avgStab int64
	if n > 0 {
		avgTech = techSum / n
		avgStab = stabSum / n
	}
	return domain.SnapshotSummary{
		Tick:             snap.Tick,
		StateHash:        snap.StateHash,
		TotalPopulation:  pop,
		TotalFood:        food,
		TotalEnergy:      energy,
		TotalMaterials:   mat,
		AverageTech:      avgTech,
		AverageStability: avgStab,
		ShortageCount:    shortages,
		ExecutedEvents:   len(snap.State.ExecutedEventIDs),
	}
}
