package sim

import (
	"fmt"
	"sort"
	"strings"
)

// Supported comparison operators for declarative conditions.
const (
	OpGT  = "gt"
	OpGTE = "gte"
	OpLT  = "lt"
	OpLTE = "lte"
	OpEQ  = "eq"
	OpNEQ = "neq"
)

// Supported condition fields.
const (
	FieldPopulation        = "population"
	FieldFood              = "food"
	FieldEnergy            = "energy"
	FieldMaterials         = "materials"
	FieldTechnology        = "technology"
	FieldStability         = "stability"
	FieldTick              = "tick"
	FieldRelationshipScore = "relationship_score"
)

// Supported trigger kinds.
const (
	TriggerScheduled   = "scheduled"
	TriggerConditional = "conditional"
)

// Supported effect kinds.
const (
	EffectResource     = "resource"
	EffectPopulation   = "population"
	EffectTechnology   = "technology"
	EffectStability    = "stability"
	EffectRelationship = "relationship"
)

// Condition is one comparison in a declarative predicate. Fields other than
// "tick" require FactionID. The relationship_score field additionally
// requires TargetFactionID.
type Condition struct {
	FactionID       string `json:"faction_id,omitempty"`
	TargetFactionID string `json:"target_faction_id,omitempty"`
	Field           string `json:"field"`
	Operator        string `json:"operator"`
	Value           int64  `json:"value"`
}

// Trigger describes when an event or conditional rule fires.
type Trigger struct {
	Kind       string      `json:"kind"`
	AtTick     int64       `json:"at_tick,omitempty"`
	Once       bool        `json:"once,omitempty"`
	MatchAny   bool        `json:"match_any,omitempty"`
	Conditions []Condition `json:"conditions,omitempty"`
}

// Effect describes one deterministic state mutation. Negative amounts are
// allowed where the field is signed; all resources are clamped to be
// non-negative after the effect is applied.
type Effect struct {
	Kind            string `json:"kind"`
	Resource        string `json:"resource,omitempty"`
	Amount          int64  `json:"amount,omitempty"`
	SourceFactionID string `json:"source_faction_id,omitempty"`
	TargetFactionID string `json:"target_faction_id,omitempty"`
	ScoreDelta      int64  `json:"score_delta,omitempty"`
}

// EventDefinition is a user-authored scheduled or conditional event.
type EventDefinition struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Trigger     Trigger  `json:"trigger"`
	Effects     []Effect `json:"effects"`
	Enabled     bool     `json:"enabled"`
}

// ConditionalRule is a declarative rule whose effects apply when its
// predicate holds. Rules are evaluated in descending priority order and then
// by stable identifier.
type ConditionalRule struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Priority    int64       `json:"priority"`
	MatchAny    bool        `json:"match_any,omitempty"`
	Conditions  []Condition `json:"conditions"`
	Effects     []Effect    `json:"effects"`
}

var validOperators = map[string]bool{
	OpGT: true, OpGTE: true, OpLT: true, OpLTE: true, OpEQ: true, OpNEQ: true,
}

var validFields = map[string]bool{
	FieldPopulation: true, FieldFood: true, FieldEnergy: true, FieldMaterials: true,
	FieldTechnology: true, FieldStability: true, FieldTick: true, FieldRelationshipScore: true,
}

var validResources = map[string]bool{"food": true, "energy": true, "materials": true}

func validID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			r == '-' || r == '_' || r == '.' {
			continue
		}
		return false
	}
	return true
}

func validName(name string) bool {
	return strings.TrimSpace(name) != "" && len(name) <= 200
}

// ValidateConfig validates every field and cross-reference of a simulation
// configuration.
func ValidateConfig(cfg *SimulationConfig) error {
	if cfg == nil {
		return fmt.Errorf("config is required")
	}
	if cfg.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported schema_version %d (expected %d)", cfg.SchemaVersion, SchemaVersion)
	}
	ids := make(map[string]bool, len(cfg.Factions))
	for i := range cfg.Factions {
		f := &cfg.Factions[i]
		if !validID(f.ID) {
			return fmt.Errorf("faction[%d]: invalid id", i)
		}
		if ids[f.ID] {
			return fmt.Errorf("duplicate faction id %q", f.ID)
		}
		ids[f.ID] = true
		if !validName(f.Name) {
			return fmt.Errorf("faction %q: name must be 1..200 characters", f.ID)
		}
		if len(f.Description) > 5000 {
			return fmt.Errorf("faction %q: description too long", f.ID)
		}
		if err := validateStateRange(f.InitialState); err != nil {
			return fmt.Errorf("faction %q: %w", f.ID, err)
		}
		if err := validateModifiers(f.ProductionModifiers, f.ID+" production"); err != nil {
			return err
		}
		if err := validateModifiers(f.ConsumptionModifiers, f.ID+" consumption"); err != nil {
			return err
		}
	}
	relSeen := make(map[string]bool, len(cfg.Relationships))
	for i := range cfg.Relationships {
		r := &cfg.Relationships[i]
		if !validID(r.ID) {
			return fmt.Errorf("relationship[%d]: invalid id", i)
		}
		key := r.SourceID + "\x00" + r.TargetID
		if relSeen[key] {
			return fmt.Errorf("duplicate relationship %q -> %q", r.SourceID, r.TargetID)
		}
		relSeen[key] = true
		if !ids[r.SourceID] || !ids[r.TargetID] {
			return fmt.Errorf("relationship %q references unknown faction", r.ID)
		}
		if r.SourceID == r.TargetID {
			return fmt.Errorf("relationship %q must connect two different factions", r.ID)
		}
		if r.Score < -MaxRelationshipScore || r.Score > MaxRelationshipScore {
			return fmt.Errorf("relationship %q score out of range", r.ID)
		}
	}
	if err := validateRules(&cfg.Rules); err != nil {
		return err
	}
	if cfg.Settings.MaxTicksPerJob < 1 || cfg.Settings.MaxTicksPerJob > MaxTicksPerJobLimit {
		return fmt.Errorf("settings.max_ticks_per_job must be between 1 and %d", MaxTicksPerJobLimit)
	}
	return nil
}

func validateStateRange(s FactionState) error {
	if s.Population < 0 || s.Population > MaxResourceValue {
		return fmt.Errorf("population out of range")
	}
	if s.Food < 0 || s.Food > MaxResourceValue {
		return fmt.Errorf("food out of range")
	}
	if s.Energy < 0 || s.Energy > MaxResourceValue {
		return fmt.Errorf("energy out of range")
	}
	if s.Materials < 0 || s.Materials > MaxResourceValue {
		return fmt.Errorf("materials out of range")
	}
	if s.Technology < 0 || s.Technology > MaxTechnologyStability {
		return fmt.Errorf("technology out of range")
	}
	if s.Stability < 0 || s.Stability > MaxTechnologyStability {
		return fmt.Errorf("stability out of range")
	}
	return nil
}

func validateModifiers(m map[string]int64, label string) error {
	for k, v := range m {
		if !validResources[k] {
			return fmt.Errorf("%s modifiers: unknown resource %q", label, k)
		}
		if v < 0 || v > 1_000_000 {
			return fmt.Errorf("%s modifiers: basis points for %q out of range", label, k)
		}
	}
	return nil
}

func validateRules(r *Rules) error {
	limits := []struct {
		name string
		v    int64
		max  int64
	}{
		{"food_production_per_population", r.FoodProductionPerPopulation, 1_000_000},
		{"food_consumption_per_population", r.FoodConsumptionPerPopulation, 1_000_000},
		{"energy_production_per_population", r.EnergyProductionPerPopulation, 1_000_000},
		{"energy_consumption_per_population", r.EnergyConsumptionPerPopulation, 1_000_000},
		{"population_growth_basis_points", r.PopulationGrowthBp, 10_000_000},
		{"population_decline_basis_points", r.PopulationDeclineBp, 10_000_000},
		{"shortage_stability_penalty", r.ShortageStabilityPenalty, 10_000_000},
		{"stability_recovery", r.StabilityRecovery, 10_000_000},
		{"technology_growth_basis_points", r.TechnologyGrowthBp, 10_000_000},
	}
	for _, l := range limits {
		if l.v < 0 || l.v > l.max {
			return fmt.Errorf("rules.%s out of range", l.name)
		}
	}
	if r.MaterialsProductionDivisor < 1 || r.MaterialsProductionDivisor > 1_000_000_000 {
		return fmt.Errorf("rules.materials_production_divisor out of range")
	}
	seen := map[string]bool{}
	for i := range r.Conditional {
		cr := &r.Conditional[i]
		if !validID(cr.ID) {
			return fmt.Errorf("conditional rule[%d]: invalid id", i)
		}
		if seen[cr.ID] {
			return fmt.Errorf("duplicate conditional rule id %q", cr.ID)
		}
		seen[cr.ID] = true
		if !validName(cr.Name) {
			return fmt.Errorf("conditional rule %q: invalid name", cr.ID)
		}
		if len(cr.Description) > 5000 {
			return fmt.Errorf("conditional rule %q: description too long", cr.ID)
		}
		if cr.Priority < -1_000_000 || cr.Priority > 1_000_000 {
			return fmt.Errorf("conditional rule %q: priority out of range", cr.ID)
		}
		if err := validateConditions(cr.Conditions); err != nil {
			return fmt.Errorf("conditional rule %q: %w", cr.ID, err)
		}
		if err := validateEffects(cr.Effects); err != nil {
			return fmt.Errorf("conditional rule %q: %w", cr.ID, err)
		}
	}
	return nil
}

// ValidateEvent validates an event definition against a configuration.
func ValidateEvent(ev *EventDefinition, cfg *SimulationConfig) error {
	if ev == nil {
		return fmt.Errorf("event is required")
	}
	if !validID(ev.ID) {
		return fmt.Errorf("event: invalid id")
	}
	if !validName(ev.Name) {
		return fmt.Errorf("event %q: name must be 1..200 characters", ev.ID)
	}
	if len(ev.Description) > 5000 {
		return fmt.Errorf("event %q: description too long", ev.ID)
	}
	switch ev.Trigger.Kind {
	case TriggerScheduled:
		if ev.Trigger.AtTick < 1 {
			return fmt.Errorf("event %q: scheduled events require at_tick >= 1", ev.ID)
		}
		if ev.Trigger.AtTick > MaxTicksPerJobLimit*1_000_000 {
			return fmt.Errorf("event %q: at_tick out of range", ev.ID)
		}
	case TriggerConditional:
		if ev.Trigger.AtTick != 0 {
			return fmt.Errorf("event %q: conditional events must not set at_tick", ev.ID)
		}
		if err := validateConditions(ev.Trigger.Conditions); err != nil {
			return fmt.Errorf("event %q: %w", ev.ID, err)
		}
	default:
		return fmt.Errorf("event %q: invalid trigger kind %q", ev.ID, ev.Trigger.Kind)
	}
	if len(ev.Effects) == 0 {
		return fmt.Errorf("event %q: at least one effect is required", ev.ID)
	}
	if err := validateEffects(ev.Effects); err != nil {
		return fmt.Errorf("event %q: %w", ev.ID, err)
	}
	return nil
}

func validateConditions(conds []Condition) error {
	if len(conds) == 0 {
		return fmt.Errorf("at least one condition is required")
	}
	for i, c := range conds {
		if !validFields[c.Field] {
			return fmt.Errorf("condition[%d]: invalid field %q", i, c.Field)
		}
		if !validOperators[c.Operator] {
			return fmt.Errorf("condition[%d]: invalid operator %q", i, c.Operator)
		}
		if c.Field == FieldTick {
			if c.FactionID != "" || c.TargetFactionID != "" {
				return fmt.Errorf("condition[%d]: tick conditions take no faction", i)
			}
			continue
		}
		if c.FactionID == "" {
			return fmt.Errorf("condition[%d]: faction_id is required for field %q", i, c.Field)
		}
		if c.Field == FieldRelationshipScore {
			if c.TargetFactionID == "" {
				return fmt.Errorf("condition[%d]: relationship_score requires target_faction_id", i)
			}
		}
	}
	return nil
}

func validateEffects(effects []Effect) error {
	for i, e := range effects {
		switch e.Kind {
		case EffectResource:
			if !validResources[e.Resource] {
				return fmt.Errorf("effect[%d]: invalid resource %q", i, e.Resource)
			}
			if e.SourceFactionID == "" {
				return fmt.Errorf("effect[%d]: resource effects require source_faction_id", i)
			}
		case EffectPopulation, EffectTechnology, EffectStability:
			if e.SourceFactionID == "" {
				return fmt.Errorf("effect[%d]: %s effects require source_faction_id", i, e.Kind)
			}
		case EffectRelationship:
			if e.SourceFactionID == "" || e.TargetFactionID == "" {
				return fmt.Errorf("effect[%d]: relationship effects require source and target faction", i)
			}
			if e.ScoreDelta < -1000 || e.ScoreDelta > 1000 {
				return fmt.Errorf("effect[%d]: score_delta out of range", i)
			}
			return nil
		default:
			return fmt.Errorf("effect[%d]: invalid kind %q", i, e.Kind)
		}
		if e.Amount < -MaxResourceValue || e.Amount > MaxResourceValue {
			return fmt.Errorf("effect[%d]: amount out of range", i)
		}
	}
	return nil
}

// ValidateReferences checks that all faction identifiers referenced by
// conditions and effects exist in the configuration.
func ValidateReferences(cfg *SimulationConfig, conds []Condition, effects []Effect) error {
	exists := func(id string) bool {
		for _, f := range cfg.Factions {
			if f.ID == id {
				return true
			}
		}
		return false
	}
	for _, c := range conds {
		if c.FactionID != "" && !exists(c.FactionID) {
			return fmt.Errorf("unknown faction %q in condition", c.FactionID)
		}
		if c.TargetFactionID != "" && !exists(c.TargetFactionID) {
			return fmt.Errorf("unknown faction %q in condition", c.TargetFactionID)
		}
	}
	for _, e := range effects {
		if e.SourceFactionID != "" && !exists(e.SourceFactionID) {
			return fmt.Errorf("unknown faction %q in effect", e.SourceFactionID)
		}
		if e.TargetFactionID != "" && !exists(e.TargetFactionID) {
			return fmt.Errorf("unknown faction %q in effect", e.TargetFactionID)
		}
	}
	return nil
}

// EvaluateConditions evaluates a condition set. When matchAny is true the
// logical OR of the conditions is used; otherwise AND is used.
func EvaluateConditions(conds []Condition, matchAny bool, st *State) (bool, error) {
	if len(conds) == 0 {
		return false, fmt.Errorf("empty condition set")
	}
	results := make([]bool, len(conds))
	for i, c := range conds {
		ok, err := evaluateCondition(c, st)
		if err != nil {
			return false, err
		}
		results[i] = ok
	}
	if matchAny {
		for _, r := range results {
			if r {
				return true, nil
			}
		}
		return false, nil
	}
	for _, r := range results {
		if !r {
			return false, nil
		}
	}
	return true, nil
}

func evaluateCondition(c Condition, st *State) (bool, error) {
	var value int64
	switch c.Field {
	case FieldTick:
		value = st.Tick
	case FieldRelationshipScore:
		score, ok := st.Relationship(c.FactionID, c.TargetFactionID)
		if !ok {
			return false, fmt.Errorf("unknown relationship %q -> %q", c.FactionID, c.TargetFactionID)
		}
		value = score
	default:
		fs, ok := st.Faction(c.FactionID)
		if !ok {
			return false, fmt.Errorf("unknown faction %q", c.FactionID)
		}
		switch c.Field {
		case FieldPopulation:
			value = fs.Population
		case FieldFood:
			value = fs.Food
		case FieldEnergy:
			value = fs.Energy
		case FieldMaterials:
			value = fs.Materials
		case FieldTechnology:
			value = fs.Technology
		case FieldStability:
			value = fs.Stability
		default:
			return false, fmt.Errorf("invalid field %q", c.Field)
		}
	}
	switch c.Operator {
	case OpGT:
		return value > c.Value, nil
	case OpGTE:
		return value >= c.Value, nil
	case OpLT:
		return value < c.Value, nil
	case OpLTE:
		return value <= c.Value, nil
	case OpEQ:
		return value == c.Value, nil
	case OpNEQ:
		return value != c.Value, nil
	default:
		return false, fmt.Errorf("invalid operator %q", c.Operator)
	}
}

// ApplyEffects applies effects sequentially to a state. Callers must have
// validated the effects against the same configuration beforehand.
func ApplyEffects(st *State, effects []Effect) error {
	for _, e := range effects {
		if err := applyEffect(st, e); err != nil {
			return err
		}
	}
	return nil
}

func applyEffect(st *State, e Effect) error {
	switch e.Kind {
	case EffectResource:
		fs, ok := st.Faction(e.SourceFactionID)
		if !ok {
			return fmt.Errorf("unknown faction %q", e.SourceFactionID)
		}
		switch e.Resource {
		case "food":
			fs.Food = clamp(satAdd(fs.Food, e.Amount), 0, MaxResourceValue)
		case "energy":
			fs.Energy = clamp(satAdd(fs.Energy, e.Amount), 0, MaxResourceValue)
		case "materials":
			fs.Materials = clamp(satAdd(fs.Materials, e.Amount), 0, MaxResourceValue)
		}
		st.SetFaction(e.SourceFactionID, fs)
	case EffectPopulation:
		fs, ok := st.Faction(e.SourceFactionID)
		if !ok {
			return fmt.Errorf("unknown faction %q", e.SourceFactionID)
		}
		fs.Population = clamp(satAdd(fs.Population, e.Amount), 0, MaxResourceValue)
		st.SetFaction(e.SourceFactionID, fs)
	case EffectTechnology:
		fs, ok := st.Faction(e.SourceFactionID)
		if !ok {
			return fmt.Errorf("unknown faction %q", e.SourceFactionID)
		}
		fs.Technology = clamp(satAdd(fs.Technology, e.Amount), 0, MaxTechnologyStability)
		st.SetFaction(e.SourceFactionID, fs)
	case EffectStability:
		fs, ok := st.Faction(e.SourceFactionID)
		if !ok {
			return fmt.Errorf("unknown faction %q", e.SourceFactionID)
		}
		fs.Stability = clamp(satAdd(fs.Stability, e.Amount), 0, MaxTechnologyStability)
		st.SetFaction(e.SourceFactionID, fs)
	case EffectRelationship:
		score, _ := st.Relationship(e.SourceFactionID, e.TargetFactionID)
		st.SetRelationship(e.SourceFactionID, e.TargetFactionID, satAdd(score, e.ScoreDelta))
	default:
		return fmt.Errorf("invalid effect kind %q", e.Kind)
	}
	return nil
}

func sortFactions(f []FactionRuntime) {
	sort.Slice(f, func(i, j int) bool { return f[i].ID < f[j].ID })
}

func sortRelationships(r []RelationshipState) {
	sort.Slice(r, func(i, j int) bool {
		if r[i].SourceID != r[j].SourceID {
			return r[i].SourceID < r[j].SourceID
		}
		return r[i].TargetID < r[j].TargetID
	})
}

func copyInt64Map(in map[string]int64) map[string]int64 {
	if in == nil {
		return nil
	}
	out := make(map[string]int64, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// RelationshipStatus derives the cooperation status from a score.
func RelationshipStatus(score int64) string {
	switch {
	case score <= -34:
		return "hostile"
	case score >= 34:
		return "cooperative"
	default:
		return "neutral"
	}
}
