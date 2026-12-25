package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

// ErrOverflow is returned when a simulation value would exceed its safe maximum.
var ErrOverflow = errors.New("simulation numerical overflow")

// Tracker records which events have already executed. It makes event execution
// idempotent across retries, restarts and replays.
type Tracker struct {
	once map[string]bool
	at   map[execKey]bool
}

type execKey struct {
	tick    int64
	eventID string
}

// NewTracker creates an empty execution tracker.
func NewTracker() *Tracker {
	return &Tracker{once: make(map[string]bool), at: make(map[execKey]bool)}
}

// HasOnce reports whether a one-time event already executed.
func (t *Tracker) HasOnce(eventID string) bool {
	if t == nil {
		return false
	}
	return t.once[eventID]
}

// HasTick reports whether a repeatable event already executed at tick.
func (t *Tracker) HasTick(eventID string, tick int64) bool {
	if t == nil {
		return false
	}
	return t.at[execKey{tick: tick, eventID: eventID}]
}

// Mark records an execution.
func (t *Tracker) Mark(eventID string, tick int64, oneTime bool) {
	if oneTime {
		t.once[eventID] = true
	}
	t.at[execKey{tick: tick, eventID: eventID}] = true
}

// SeedToRNG derives the explicit deterministic PRNG state from a seed.
func SeedToRNG(seed int64) uint64 {
	x := uint64(seed) ^ 0x9e3779b97f4a7c15
	x = splitmix64(x)
	return splitmix64(x)
}

func splitmix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	z := x
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// nextRandom advances the PRNG state and returns a new state and value in [0, 10000).
func nextRandom(state uint64) (uint64, int64) {
	state += 0x9e3779b97f4a7c15
	z := state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z = z ^ (z >> 31)
	return state, int64(z % 10000)
}

// InitialState builds a normalized tick-zero state from factions and relationships.
func InitialState(factions []FactionState, relationships []RelationshipState, seed int64) State {
	fc := make([]FactionState, len(factions))
	copy(fc, factions)
	rel := make([]RelationshipState, len(relationships))
	copy(rel, relationships)
	s := State{
		Tick:          0,
		RNGState:      SeedToRNG(seed),
		Factions:      fc,
		Relationships: rel,
	}
	NormalizeState(&s)
	return s
}

// CloneState returns a deep copy of a state.
func CloneState(s State) State {
	out := s
	out.Factions = make([]FactionState, len(s.Factions))
	copy(out.Factions, s.Factions)
	out.Relationships = make([]RelationshipState, len(s.Relationships))
	copy(out.Relationships, s.Relationships)
	return out
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && a < 0 {
		q--
	}
	return q
}

func clamp(v, lo, hi int64) int64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampAdd(v, delta, lo, hi int64) int64 {
	if delta > 0 {
		if v > hi-delta {
			return hi
		}
		return v + delta
	}
	if delta < 0 {
		if v < lo-delta {
			return lo
		}
		return v + delta
	}
	return v
}

type effectiveRuleEffects struct {
	RuleEffects
}

func (e *effectiveRuleEffects) add(f RuleEffects) error {
	fields := []struct {
		dst *int64
		src int64
		name string
	}{
		{&e.FoodProductionBonus, f.FoodProductionBonus, "food_production_bonus"},
		{&e.EnergyProductionBonus, f.EnergyProductionBonus, "energy_production_bonus"},
		{&e.MaterialsProductionBonus, f.MaterialsProductionBonus, "materials_production_bonus"},
		{&e.FoodConsumptionDelta, f.FoodConsumptionDelta, "food_consumption_delta"},
		{&e.EnergyConsumptionDelta, f.EnergyConsumptionDelta, "energy_consumption_delta"},
		{&e.TechnologyDelta, f.TechnologyDelta, "technology_delta"},
		{&e.StabilityDelta, f.StabilityDelta, "stability_delta"},
		{&e.GrowthBasisPointsDelta, f.GrowthBasisPointsDelta, "growth_basis_points_delta"},
		{&e.DeclineBasisPointsDelta, f.DeclineBasisPointsDelta, "decline_basis_points_delta"},
	}
	for _, fld := range fields {
		if (fld.src > 0 && *fld.dst > (1<<62)-fld.src) || (fld.src < 0 && *fld.dst < -(1<<62)-fld.src) {
			return fmt.Errorf("%w: rule effect %s", ErrOverflow, fld.name)
		}
		*fld.dst += fld.src
	}
	return nil
}

// AdvanceTick executes one deterministic tick according to the specified order:
// 1. previous committed state, 2. scheduled events, 3-4. production and consumption,
// 5. shortage detection, 6. population changes, 7. stability/technology updates,
// 8. conditional events (evaluated once, non-recursively), 9. caller persists state.
func AdvanceTick(prev State, cfg Config, tracker *Tracker) (State, []EventExecution, error) {
	if tracker == nil {
		tracker = NewTracker()
	}
	if err := ValidateRules(cfg.Rules); err != nil {
		return State{}, nil, err
	}
	if prev.Tick < 0 {
		return State{}, nil, errors.New("invalid previous tick")
	}
	tick := prev.Tick + 1
	st := CloneState(prev)
	st.Tick = tick

	events := make([]Event, len(cfg.Events))
	copy(events, cfg.Events)
	sort.SliceStable(events, func(i, j int) bool { return events[i].ID < events[j].ID })

	var executions []EventExecution
	record := func(ev Event) {
		tracker.Mark(ev.ID, tick, ev.IsOneTime())
		executions = append(executions, EventExecution{EventID: ev.ID, Tick: tick})
	}

	// Phase 2: scheduled events due at this tick, in stable identifier order.
	for _, ev := range events {
		if !ev.Enabled || ev.TriggerType != TriggerScheduled {
			continue
		}
		if tick <= ev.CreatedAtTick {
			continue
		}
		due := tick == ev.ScheduledTick ||
			(ev.RepeatEvery > 0 && tick > ev.ScheduledTick && (tick-ev.ScheduledTick)%ev.RepeatEvery == 0)
		if !due {
			continue
		}
		if ev.IsOneTime() {
			if tracker.HasOnce(ev.ID) {
				continue
			}
		} else if tracker.HasTick(ev.ID, tick) {
			continue
		}
		if ev.EffectiveChance() < 10000 {
			var roll int64
			st.RNGState, roll = nextRandom(st.RNGState)
			if roll >= ev.EffectiveChance() {
				continue
			}
		}
		applyEventEffects(&st, ev)
		record(ev)
	}

	// Evaluate conditional rules against the state after scheduled events.
	eff := effectiveRuleEffects{}
	rules := make([]ConditionalRule, 0, len(cfg.Rules.ConditionalRules))
	for _, cr := range cfg.Rules.ConditionalRules {
		if cr.Enabled {
			rules = append(rules, cr)
		}
	}
	sort.SliceStable(rules, func(i, j int) bool {
		if rules[i].Priority != rules[j].Priority {
			return rules[i].Priority < rules[j].Priority
		}
		return rules[i].ID < rules[j].ID
	})
	for _, cr := range rules {
		if EvalCondition(cr.Condition, &st) {
			if err := eff.add(cr.Effects); err != nil {
				return State{}, nil, err
			}
		}
	}

	// Phases 3-7 per faction, in stable identifier order.
	for i := range st.Factions {
		f := &st.Factions[i]
		popAtProduction := f.Population

		// Production.
		foodBase, err := mulAdd(popAtProduction, cfg.Rules.FoodProductionPerPop, eff.FoodProductionBonus)
		if err != nil {
			return State{}, nil, err
		}
		foodBase = maxInt64(foodBase, 0)
		foodProd := applyModifier(foodBase, f.ProductionModifiers.Food)

		energyBase, err := mulAdd(popAtProduction, cfg.Rules.EnergyProductionPerPop, eff.EnergyProductionBonus)
		if err != nil {
			return State{}, nil, err
		}
		energyBase = maxInt64(energyBase, 0)
		energyProd := applyModifier(energyBase, f.ProductionModifiers.Energy)

		materialsBase, err := mulAdd(popAtProduction/10, cfg.Rules.MaterialsPerTenPop, eff.MaterialsProductionBonus)
		if err != nil {
			return State{}, nil, err
		}
		materialsBase = maxInt64(materialsBase, 0)
		materialsProd := applyModifier(materialsBase, f.ProductionModifiers.Materials)

		// Add production to available resources (must stay within bounds).
		if f.Food > MaxResource-foodProd || foodProd < 0 || foodProd > MaxResource {
			return State{}, nil, fmt.Errorf("%w: food for faction %s", ErrOverflow, f.ID)
		}
		if f.Energy > MaxResource-energyProd || energyProd < 0 || energyProd > MaxResource {
			return State{}, nil, fmt.Errorf("%w: energy for faction %s", ErrOverflow, f.ID)
		}
		if f.Materials > MaxResource-materialsProd || materialsProd < 0 || materialsProd > MaxResource {
			return State{}, nil, fmt.Errorf("%w: materials for faction %s", ErrOverflow, f.ID)
		}
		f.Food += foodProd
		f.Energy += energyProd
		f.Materials += materialsProd

		// Consumption requirement.
		foodNeedBase, err := mulAdd(popAtProduction, cfg.Rules.FoodConsumptionPerPop, eff.FoodConsumptionDelta)
		if err != nil {
			return State{}, nil, err
		}
		foodNeedBase = maxInt64(foodNeedBase, 0)
		foodNeed := applyModifier(foodNeedBase, f.ConsumptionModifiers.Food)
		energyNeedBase, err := mulAdd(popAtProduction, cfg.Rules.EnergyConsumptionPerPop, eff.EnergyConsumptionDelta)
		if err != nil {
			return State{}, nil, err
		}
		energyNeedBase = maxInt64(energyNeedBase, 0)
		energyNeed := applyModifier(energyNeedBase, f.ConsumptionModifiers.Energy)

		// Phase 5: shortage detection.
		shortage := f.Food < foodNeed || f.Energy < energyNeed

		// Consume resources; resources never become negative.
		if f.Food >= foodNeed {
			f.Food -= foodNeed
		} else {
			f.Food = 0
		}
		if f.Energy >= energyNeed {
			f.Energy -= energyNeed
		} else {
			f.Energy = 0
		}

		// Phase 6: population changes based on population at start of production.
		if shortage {
			bp := clamp(cfg.Rules.DeclineBasisPoints+eff.DeclineBasisPointsDelta, 0, 10000)
			drop := mulDiv(popAtProduction, bp, 10000)
			f.Population = maxInt64(popAtProduction-drop, 0)
		} else {
			bp := clamp(cfg.Rules.GrowthBasisPoints+eff.GrowthBasisPointsDelta, 0, 10000)
			growth := mulDiv(popAtProduction, bp, 10000)
			if popAtProduction > MaxPopulation-growth {
				return State{}, nil, fmt.Errorf("%w: population for faction %s", ErrOverflow, f.ID)
			}
			f.Population = popAtProduction + growth
		}

		// Phase 7: stability and technology.
		if shortage {
			f.Stability = clampAdd(f.Stability, -cfg.Rules.ShortageStabilityPenalty+eff.StabilityDelta, 0, MaxStability)
		} else {
			f.Stability = clampAdd(f.Stability, cfg.Rules.NormalStabilityRecovery+eff.StabilityDelta, 0, MaxStability)
		}
		techGrowth := mulDiv(f.Technology, cfg.Rules.TechGrowthBasisPoints, 10000)
		f.Technology = clampAdd(f.Technology, techGrowth+eff.TechnologyDelta, 0, MaxTechnology)
	}

	// Phase 8: conditional events evaluated once against the post-stability state.
	// Effects are applied in stable identifier order without recursive evaluation.
	postStability := CloneState(st)
	for _, ev := range events {
		if !ev.Enabled || ev.TriggerType != TriggerConditional {
			continue
		}
		if tick <= ev.CreatedAtTick {
			continue
		}
		if ev.IsOneTime() {
			if tracker.HasOnce(ev.ID) {
				continue
			}
		} else if tracker.HasTick(ev.ID, tick) {
			continue
		}
		if ev.Condition == nil || !EvalCondition(*ev.Condition, &postStability) {
			continue
		}
		if ev.EffectiveChance() < 10000 {
			var roll int64
			st.RNGState, roll = nextRandom(st.RNGState)
			if roll >= ev.EffectiveChance() {
				continue
			}
		}
		applyEventEffects(&st, ev)
		record(ev)
	}

	NormalizeState(&st)
	return st, executions, nil
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func mulAdd(a, b, c int64) (int64, error) {
	if a != 0 && b != 0 {
		if (a > 0 && b > 0 && a > (1<<62)/b) || (a < 0 && b < 0 && a < (1<<62)/b) ||
			(a > 0 && b < 0 && b < (1<<62)/a) || (a < 0 && b > 0 && a < (1<<62)/b) {
			return 0, ErrOverflow
		}
	}
	prod := a * b
	if (c > 0 && prod > (1<<62)-c) || (c < 0 && prod < -(1<<62)-c) {
		return 0, ErrOverflow
	}
	return prod + c, nil
}

func mulDiv(a, b, div int64) int64 {
	if a == 0 || b == 0 {
		return 0
	}
	// Bounds in this engine keep the product well within int64, but guard anyway.
	if a > (1<<62)/b {
		// Split to remain deterministic without overflow.
		q := a / div
		r := a % div
		return q*b + (r*b)/div
	}
	return a * b / div
}

func applyModifier(base, pct int64) int64 {
	if base == 0 || pct == 0 {
		return base
	}
	delta := floorDiv(base*pct, 100)
	return maxInt64(base+delta, 0)
}

func applyEventEffects(st *State, ev Event) {
	applies := func(factionID string) bool {
		return ev.TargetFactionID == "" || ev.TargetFactionID == "*" || ev.TargetFactionID == factionID
	}
	for i := range st.Factions {
		f := &st.Factions[i]
		if !applies(f.ID) {
			continue
		}
		if ev.Effects.FoodDelta != 0 {
			f.Food = clampAdd(f.Food, ev.Effects.FoodDelta, 0, MaxResource)
		}
		if ev.Effects.EnergyDelta != 0 {
			f.Energy = clampAdd(f.Energy, ev.Effects.EnergyDelta, 0, MaxResource)
		}
		if ev.Effects.MaterialsDelta != 0 {
			f.Materials = clampAdd(f.Materials, ev.Effects.MaterialsDelta, 0, MaxResource)
		}
		if ev.Effects.PopulationDelta != 0 {
			f.Population = clampAdd(f.Population, ev.Effects.PopulationDelta, 0, MaxPopulation)
		}
		if ev.Effects.TechnologyDelta != 0 {
			f.Technology = clampAdd(f.Technology, ev.Effects.TechnologyDelta, 0, MaxTechnology)
		}
		if ev.Effects.StabilityDelta != 0 {
			f.Stability = clampAdd(f.Stability, ev.Effects.StabilityDelta, 0, MaxStability)
		}
	}
	if len(ev.Effects.RelationshipDeltas) > 0 {
		deltas := make([]RelationshipDelta, len(ev.Effects.RelationshipDeltas))
		copy(deltas, ev.Effects.RelationshipDeltas)
		sort.SliceStable(deltas, func(i, j int) bool {
			if deltas[i].Source != deltas[j].Source {
				return deltas[i].Source < deltas[j].Source
			}
			return deltas[i].Target < deltas[j].Target
		})
		for _, rd := range deltas {
			for i := range st.Relationships {
				r := &st.Relationships[i]
				if r.Source == rd.Source && r.Target == rd.Target {
					r.Score = clampAdd(r.Score, rd.Delta, MinScore, MaxScore)
					r.Status = StatusForScore(r.Score)
				}
			}
		}
	}
}

// CompareOp evaluates a comparison operator.
func CompareOp(op string, left, right int64) bool {
	switch op {
	case OpGT:
		return left > right
	case OpGTE:
		return left >= right
	case OpLT:
		return left < right
	case OpLTE:
		return left <= right
	case OpEQ:
		return left == right
	case OpNEQ:
		return left != right
	default:
		return false
	}
}

// EvalCondition evaluates a declarative condition tree against a state.
func EvalCondition(c Condition, st *State) bool {
	switch c.Type {
	case "group":
		if len(c.Conditions) == 0 {
			return false
		}
		if c.Operator == "and" {
			for _, child := range c.Conditions {
				if !EvalCondition(child, st) {
					return false
				}
			}
			return true
		}
		if c.Operator == "or" {
			for _, child := range c.Conditions {
				if EvalCondition(child, st) {
					return true
				}
			}
			return false
		}
		return false
	case "comparison":
		return evalComparison(c, st)
	default:
		return false
	}
}

func evalComparison(c Condition, st *State) bool {
	metric := c.Metric
	if metric == "relationship_score" {
		for _, r := range st.Relationships {
			if r.Source == c.Source && r.Target == c.Target {
				return CompareOp(c.Operator, r.Score, c.Value)
			}
		}
		return false
	}
	switch metric {
	case "total_population", "total_food", "total_energy", "total_materials", "avg_stability", "min_stability", "max_stability":
		v := aggregateMetric(metric, st)
		return CompareOp(c.Operator, v, c.Value)
	}
	// Faction-level metrics.
	factionID := c.FactionID
	if factionID == "" {
		factionID = "*"
	}
	if factionID != "*" {
		for i := range st.Factions {
			if st.Factions[i].ID == factionID {
				v, ok := factionMetric(&st.Factions[i], metric)
				if !ok {
					return false
				}
				return CompareOp(c.Operator, v, c.Value)
			}
		}
		return false
	}
	if len(st.Factions) == 0 {
		return false
	}
	all := c.Quantifier == "all"
	for i := range st.Factions {
		v, ok := factionMetric(&st.Factions[i], metric)
		if !ok {
			return false
		}
		satisfied := CompareOp(c.Operator, v, c.Value)
		if all && !satisfied {
			return false
		}
		if !all && satisfied {
			return true
		}
	}
	return all
}

func factionMetric(f *FactionState, metric string) (int64, bool) {
	switch metric {
	case "population":
		return f.Population, true
	case "food":
		return f.Food, true
	case "energy":
		return f.Energy, true
	case "materials":
		return f.Materials, true
	case "technology":
		return f.Technology, true
	case "stability":
		return f.Stability, true
	default:
		return 0, false
	}
}

func aggregateMetric(metric string, st *State) int64 {
	var total, sum, minV, maxV int64
	if len(st.Factions) == 0 {
		return 0
	}
	for i := range st.Factions {
		f := &st.Factions[i]
		switch metric {
		case "total_population":
			total += f.Population
		case "total_food":
			total += f.Food
		case "total_energy":
			total += f.Energy
		case "total_materials":
			total += f.Materials
		case "avg_stability", "min_stability", "max_stability":
			sum += f.Stability
			if i == 0 || f.Stability < minV {
				minV = f.Stability
			}
			if i == 0 || f.Stability > maxV {
				maxV = f.Stability
			}
		}
	}
	switch metric {
	case "avg_stability":
		return sum / int64(len(st.Factions))
	case "min_stability":
		return minV
	case "max_stability":
		return maxV
	default:
		return total
	}
}

type canonicalState struct {
	SchemaVersion int                 `json:"schema_version"`
	Tick          int64               `json:"tick"`
	RNGState      string              `json:"rng_state"`
	Factions      []FactionState      `json:"factions"`
	Relationships []RelationshipState `json:"relationships"`
}

// CanonicalBytes returns the canonical serialization of a state:
// compact, UTF-8 JSON with fixed key order, factions sorted by stable ID,
// relationships sorted by (source, target), rng_state as a decimal string,
// and no database identifiers or timestamps.
func CanonicalBytes(s State) ([]byte, error) {
	c := CloneState(s)
	NormalizeState(&c)
	if c.Factions == nil {
		c.Factions = []FactionState{}
	}
	if c.Relationships == nil {
		c.Relationships = []RelationshipState{}
	}
	out := canonicalState{
		SchemaVersion: SchemaVersion,
		Tick:          c.Tick,
		RNGState:      fmt.Sprintf("%d", c.RNGState),
		Factions:      c.Factions,
		Relationships: c.Relationships,
	}
	return json.Marshal(out)
}

// HashState returns the SHA-256 hex digest of the canonical state serialization.
func HashState(s State) (string, error) {
	b, err := CanonicalBytes(s)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// MustHashState returns HashState or panics; useful in tests and deterministic code.
func MustHashState(s State) string {
	h, err := HashState(s)
	if err != nil {
		panic(err)
	}
	return h
}
