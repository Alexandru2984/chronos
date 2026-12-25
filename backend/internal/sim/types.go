// Package sim contains the authoritative deterministic Chronos simulation
// engine. It is pure Go: it has no HTTP, database or clock dependencies.
package sim

// SchemaVersion is the canonical version of the simulation configuration and
// state serialization format implemented by this build.
const SchemaVersion = 1

// MaxResourceValue is the inclusive upper bound for population, food, energy
// and materials. It is well below math.MaxInt64 so that intermediate products
// remain safely representable.
const MaxResourceValue = int64(1) << 62

// MaxTechnologyStability is the inclusive upper bound for technology and
// stability.
const MaxTechnologyStability = int64(1000)

// MaxRelationshipScore is the inclusive absolute bound for relationship
// scores.
const MaxRelationshipScore = int64(100)

// FactionState holds the six core numeric values of one faction at one tick.
// All values are signed 64-bit integers.
type FactionState struct {
	Population int64 `json:"population"`
	Food       int64 `json:"food"`
	Energy     int64 `json:"energy"`
	Materials  int64 `json:"materials"`
	Technology int64 `json:"technology"`
	Stability  int64 `json:"stability"`
}

// Clamp validates and clamps a faction state to the legal numerical range.
// It returns an error when a value cannot be represented safely.
func (s FactionState) Clamp() FactionState {
	s.Population = clamp(s.Population, 0, MaxResourceValue)
	s.Food = clamp(s.Food, 0, MaxResourceValue)
	s.Energy = clamp(s.Energy, 0, MaxResourceValue)
	s.Materials = clamp(s.Materials, 0, MaxResourceValue)
	s.Technology = clamp(s.Technology, 0, MaxTechnologyStability)
	s.Stability = clamp(s.Stability, 0, MaxTechnologyStability)
	return s
}

// FactionRuntime pairs a stable faction identifier with its numeric state.
type FactionRuntime struct {
	ID    string       `json:"id"`
	State FactionState `json:"state"`
}

// RelationshipState is one directed diplomatic relationship score.
type RelationshipState struct {
	SourceID string `json:"source_id"`
	TargetID string `json:"target_id"`
	Score    int64  `json:"score"`
}

// State is the complete canonical simulation state at a single tick. Slice
// ordering is part of the canonical format and is always sorted by stable
// identifier.
type State struct {
	Tick          int64               `json:"tick"`
	Factions      []FactionRuntime    `json:"factions"`
	Relationships []RelationshipState `json:"relationships"`
}

// Clone performs a deep copy of the state.
func (s *State) Clone() *State {
	if s == nil {
		return &State{}
	}
	out := &State{Tick: s.Tick, Factions: make([]FactionRuntime, len(s.Factions)), Relationships: make([]RelationshipState, len(s.Relationships))}
	for i, f := range s.Factions {
		out.Factions[i] = FactionRuntime{ID: f.ID, State: f.State}
	}
	out.Relationships = append(out.Relationships, s.Relationships...)
	return out
}

// Faction returns the state of the named faction.
func (s *State) Faction(id string) (FactionState, bool) {
	for _, f := range s.Factions {
		if f.ID == id {
			return f.State, true
		}
	}
	return FactionState{}, false
}

// SetFaction replaces the state of the named faction. The faction slice is
// kept sorted by identifier.
func (s *State) SetFaction(id string, st FactionState) {
	st = st.Clamp()
	for i, f := range s.Factions {
		if f.ID == id {
			s.Factions[i].State = st
			return
		}
	}
	s.Factions = append(s.Factions, FactionRuntime{ID: id, State: st})
	sortFactions(s.Factions)
}

// Relationship returns the score for a directed relationship.
func (s *State) Relationship(source, target string) (int64, bool) {
	for _, r := range s.Relationships {
		if r.SourceID == source && r.TargetID == target {
			return r.Score, true
		}
	}
	return 0, false
}

// SetRelationship replaces a directed relationship score.
func (s *State) SetRelationship(source, target string, score int64) {
	score = clamp(score, -MaxRelationshipScore, MaxRelationshipScore)
	for i, r := range s.Relationships {
		if r.SourceID == source && r.TargetID == target {
			s.Relationships[i].Score = score
			return
		}
	}
	s.Relationships = append(s.Relationships, RelationshipState{SourceID: source, TargetID: target, Score: score})
	sortRelationships(s.Relationships)
}

// FactionConfig describes a faction definition together with its initial
// numeric state and per-resource production/consumption modifiers expressed
// in basis points (10000 == 1.0).
type FactionConfig struct {
	ID                   string           `json:"id"`
	Name                 string           `json:"name"`
	Description          string           `json:"description"`
	InitialState         FactionState     `json:"initial_state"`
	ProductionModifiers  map[string]int64 `json:"production_modifiers"`
	ConsumptionModifiers map[string]int64 `json:"consumption_modifiers"`
}

// RelationshipConfig describes a directed relationship between two factions.
type RelationshipConfig struct {
	ID       string `json:"id"`
	SourceID string `json:"source_faction_id"`
	TargetID string `json:"target_faction_id"`
	Score    int64  `json:"score"`
}

// Settings contains execution limits and other operational parameters that do
// not alter per-tick mathematics.
type Settings struct {
	MaxTicksPerJob int64 `json:"max_ticks_per_job"`
}

// Rules is the declarative simulation rule set. Base rules always apply;
// Conditional rules apply only when their predicates hold.
type Rules struct {
	FoodProductionPerPopulation    int64             `json:"food_production_per_population"`
	FoodConsumptionPerPopulation   int64             `json:"food_consumption_per_population"`
	EnergyProductionPerPopulation  int64             `json:"energy_production_per_population"`
	EnergyConsumptionPerPopulation int64             `json:"energy_consumption_per_population"`
	MaterialsProductionDivisor     int64             `json:"materials_production_divisor"`
	PopulationGrowthBp             int64             `json:"population_growth_basis_points"`
	PopulationDeclineBp            int64             `json:"population_decline_basis_points"`
	ShortageStabilityPenalty       int64             `json:"shortage_stability_penalty"`
	StabilityRecovery              int64             `json:"stability_recovery"`
	TechnologyGrowthBp             int64             `json:"technology_growth_basis_points"`
	Conditional                    []ConditionalRule `json:"conditional_rules,omitempty"`
}

// DefaultRules returns the specification default rule set.
func DefaultRules() Rules {
	return Rules{
		FoodProductionPerPopulation:    2,
		FoodConsumptionPerPopulation:   1,
		EnergyProductionPerPopulation:  1,
		EnergyConsumptionPerPopulation: 1,
		MaterialsProductionDivisor:     10,
		PopulationGrowthBp:             100,
		PopulationDeclineBp:            200,
		ShortageStabilityPenalty:       20,
		StabilityRecovery:              5,
		TechnologyGrowthBp:             0,
	}
}

// DefaultSettings returns the default operational settings.
func DefaultSettings() Settings {
	return Settings{MaxTicksPerJob: MaxTicksPerJobLimit}
}

// MaxTicksPerJobLimit is the hard upper bound for a single simulation job.
const MaxTicksPerJobLimit = int64(1000)

// SimulationConfig is a self-contained, serializable description of one
// simulation template. A universe stores an initial template; every timeline
// stores an immutable snapshot of the template it was created from.
type SimulationConfig struct {
	SchemaVersion int                  `json:"schema_version"`
	Seed          int64                `json:"seed"`
	Factions      []FactionConfig      `json:"factions"`
	Relationships []RelationshipConfig `json:"relationships"`
	Rules         Rules                `json:"rules"`
	Settings      Settings             `json:"settings"`
}

// DefaultSimulationConfig returns a valid empty configuration.
func DefaultSimulationConfig(seed int64) SimulationConfig {
	return SimulationConfig{
		SchemaVersion: SchemaVersion,
		Seed:          seed,
		Rules:         DefaultRules(),
		Settings:      DefaultSettings(),
	}
}

// Clone deep-copies a simulation configuration.
func (c *SimulationConfig) Clone() *SimulationConfig {
	if c == nil {
		return nil
	}
	out := *c
	out.Factions = make([]FactionConfig, len(c.Factions))
	for i, f := range c.Factions {
		fc := f
		fc.ProductionModifiers = copyInt64Map(f.ProductionModifiers)
		fc.ConsumptionModifiers = copyInt64Map(f.ConsumptionModifiers)
		out.Factions[i] = fc
	}
	out.Relationships = append([]RelationshipConfig(nil), c.Relationships...)
	out.Rules.Conditional = append([]ConditionalRule(nil), c.Rules.Conditional...)
	return &out
}

// NewState builds the tick-zero state described by a configuration.
func NewState(cfg *SimulationConfig) (*State, error) {
	if err := ValidateConfig(cfg); err != nil {
		return nil, err
	}
	st := &State{Tick: 0, Factions: []FactionRuntime{}, Relationships: []RelationshipState{}}
	for _, f := range cfg.Factions {
		st.SetFaction(f.ID, f.InitialState)
	}
	for _, r := range cfg.Relationships {
		st.SetRelationship(r.SourceID, r.TargetID, r.Score)
	}
	return st, nil
}
