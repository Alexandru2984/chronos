package sim

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
)

type canonicalState struct {
	SchemaVersion           int            `json:"schema_version"`
	Tick                    int64          `json:"tick"`
	Seed                    int64          `json:"seed"`
	RNGState                uint64         `json:"rng_state"`
	Config                  Config         `json:"config"`
	Factions                []Faction      `json:"factions"`
	Relationships           []Relationship `json:"relationships"`
	Rules                   []Rule         `json:"rules"`
	FiredOneTimeEvents      []string       `json:"fired_one_time_events"`
	ExecutedScheduledEvents []string       `json:"executed_scheduled_events"`
}

func CanonicalSerialize(s State) ([]byte, error) {
	norm := CloneState(s)
	SortStateDeterministically(&norm)

	fired := make([]string, len(norm.FiredOneTimeEvents))
	copy(fired, norm.FiredOneTimeEvents)
	sort.Strings(fired)

	var execSched []string
	for _, ev := range norm.ScheduledEvents {
		if ev.Executed {
			execSched = append(execSched, ev.StableKey)
		}
	}
	sort.Strings(execSched)
	if execSched == nil {
		execSched = []string{}
	}

	cs := canonicalState{
		SchemaVersion:           SchemaVersion,
		Tick:                    norm.Tick,
		Seed:                    norm.Seed,
		RNGState:                norm.RNGState,
		Config:                  norm.Config,
		Factions:                norm.Factions,
		Relationships:           norm.Relationships,
		Rules:                   norm.Rules,
		FiredOneTimeEvents:      fired,
		ExecutedScheduledEvents: execSched,
	}
	return json.Marshal(cs)
}

func ComputeStateHash(s State) (string, error) {
	raw, err := CanonicalSerialize(s)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func ComputeSummary(s State, shortageCount int) SnapshotSummary {
	var totalPop, totalFood, totalEnergy, totalMat int64
	var sumTech, sumStab int64
	for _, f := range s.Factions {
		totalPop += f.Population
		totalFood += f.Food
		totalEnergy += f.Energy
		totalMat += f.Materials
		sumTech += f.Technology
		sumStab += f.Stability
	}
	n := int64(len(s.Factions))
	var avgTech, avgStab int64
	if n > 0 {
		avgTech = sumTech / n
		avgStab = sumStab / n
	}
	return SnapshotSummary{
		TotalPopulation: totalPop,
		TotalFood:       totalFood,
		TotalEnergy:     totalEnergy,
		TotalMaterials:  totalMat,
		AvgTechnology:   avgTech,
		AvgStability:    avgStab,
		FactionCount:    len(s.Factions),
		ShortageCount:   shortageCount,
	}
}
