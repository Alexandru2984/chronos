package simulation

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
)

const (
	MaxTechnology = 1000
	MaxStability  = 1000
)

type Rules struct {
	FoodProductionPerPop    int64 `json:"foodProductionPerPop"`
	FoodConsumptionPerPop   int64 `json:"foodConsumptionPerPop"`
	EnergyProductionPerPop  int64 `json:"energyProductionPerPop"`
	EnergyConsumptionPerPop int64 `json:"energyConsumptionPerPop"`
	MaterialsProdDivisor    int64 `json:"materialsProdDivisor"` // floor(pop/divisor), 0 disables
	PopulationGrowthBP      int64 `json:"populationGrowthBP"`
	ShortageDeclineBP       int64 `json:"shortageDeclineBP"`
	ShortageStabilityPenalty int64 `json:"shortageStabilityPenalty"`
	StabilityRecovery       int64 `json:"stabilityRecovery"`
}

func DefaultRules() Rules {
	return Rules{
		FoodProductionPerPop:     2,
		FoodConsumptionPerPop:    1,
		EnergyProductionPerPop:   1,
		EnergyConsumptionPerPop:  1,
		MaterialsProdDivisor:     10,
		PopulationGrowthBP:       100,
		ShortageDeclineBP:        200,
		ShortageStabilityPenalty: 20,
		StabilityRecovery:        5,
	}
}

func (r Rules) Validate() error {
	checks := []struct {
		name string
		v    int64
		min  int64
		max  int64
	}{
		{"foodProductionPerPop", r.FoodProductionPerPop, 0, 1_000_000},
		{"foodConsumptionPerPop", r.FoodConsumptionPerPop, 0, 1_000_000},
		{"energyProductionPerPop", r.EnergyProductionPerPop, 0, 1_000_000},
		{"energyConsumptionPerPop", r.EnergyConsumptionPerPop, 0, 1_000_000},
		{"materialsProdDivisor", r.MaterialsProdDivisor, 0, 1_000_000},
		{"populationGrowthBP", r.PopulationGrowthBP, 0, 100_000},
		{"shortageDeclineBP", r.ShortageDeclineBP, 0, 100_000},
		{"shortageStabilityPenalty", r.ShortageStabilityPenalty, 0, 1000},
		{"stabilityRecovery", r.StabilityRecovery, 0, 1000},
	}
	for _, c := range checks {
		if c.v < c.min || c.v > c.max {
			return fmt.Errorf("rule %s out of range [%d,%d]", c.name, c.min, c.max)
		}
	}
	return nil
}

type Faction struct {
	Key        string `json:"key"`
	Name       string `json:"name"`
	Population int64  `json:"population"`
	Food       int64  `json:"food"`
	Energy     int64  `json:"energy"`
	Materials  int64  `json:"materials"`
	Technology int64  `json:"technology"`
	Stability  int64  `json:"stability"`
}

func (f Faction) Validate() error {
	if f.Key == "" {
		return fmt.Errorf("faction key is required")
	}
	if f.Population < 0 || f.Food < 0 || f.Energy < 0 || f.Materials < 0 {
		return fmt.Errorf("faction %s has negative resources", f.Key)
	}
	if f.Technology < 0 || f.Technology > MaxTechnology {
		return fmt.Errorf("faction %s technology out of range", f.Key)
	}
	if f.Stability < 0 || f.Stability > MaxStability {
		return fmt.Errorf("faction %s stability out of range", f.Key)
	}
	return nil
}

type Relationship struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Score  int64  `json:"score"`
	Status string `json:"status"`
}

func (r Relationship) Validate() error {
	if r.Source == "" || r.Target == "" || r.Source == r.Target {
		return fmt.Errorf("invalid relationship endpoints")
	}
	if r.Score < -100 || r.Score > 100 {
		return fmt.Errorf("relationship score out of range")
	}
	switch r.Status {
	case "cooperation", "hostility", "neutral":
	default:
		return fmt.Errorf("invalid relationship status")
	}
	return nil
}

type State struct {
	Tick          int64          `json:"tick"`
	Factions      []Faction      `json:"factions"`
	Relationships []Relationship `json:"relationships"`
}

func (s State) Clone() State {
	out := State{Tick: s.Tick}
	out.Factions = append([]Faction(nil), s.Factions...)
	out.Relationships = append([]Relationship(nil), s.Relationships...)
	return out
}

func (s State) Validate() error {
	if s.Tick < 0 {
		return fmt.Errorf("tick must be >= 0")
	}
	seen := map[string]bool{}
	for _, f := range s.Factions {
		if err := f.Validate(); err != nil {
			return err
		}
		if seen[f.Key] {
			return fmt.Errorf("duplicate faction key %s", f.Key)
		}
		seen[f.Key] = true
	}
	for _, r := range s.Relationships {
		if err := r.Validate(); err != nil {
			return err
		}
		if !seen[r.Source] || !seen[r.Target] {
			return fmt.Errorf("relationship references unknown faction")
		}
	}
	return nil
}

func (s State) Canonical() State {
	c := s.Clone()
	sort.Slice(c.Factions, func(i, j int) bool { return c.Factions[i].Key < c.Factions[j].Key })
	sort.Slice(c.Relationships, func(i, j int) bool {
		if c.Relationships[i].Source != c.Relationships[j].Source {
			return c.Relationships[i].Source < c.Relationships[j].Source
		}
		return c.Relationships[i].Target < c.Relationships[j].Target
	})
	return c
}

func (s State) Hash() (string, error) {
	c := s.Canonical()
	b, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

func (s *State) FactionIndex(key string) int {
	for i := range s.Factions {
		if s.Factions[i].Key == key {
			return i
		}
	}
	return -1
}

func (s *State) RelationshipIndex(source, target string) int {
	for i := range s.Relationships {
		if s.Relationships[i].Source == source && s.Relationships[i].Target == target {
			return i
		}
	}
	return -1
}
