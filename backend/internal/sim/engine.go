package sim

import (
	"cmp"
	"errors"
	"slices"
	"strings"
)

// Config is everything besides the previous state that determines a tick.
type Config struct {
	Seed   int64
	Params Params
	Rules  []Rule
	Events []TimelineEvent
}

// Change records one value modified by an event.
type Change struct {
	Faction string `json:"faction,omitempty"`
	Source  string `json:"source,omitempty"`
	Target  string `json:"target,omitempty"`
	Field   string `json:"field"`
	Before  int64  `json:"before"`
	After   int64  `json:"after"`
}

// Execution records that an event ran at a tick.
type Execution struct {
	Tick    int64    `json:"tick"`
	EventID string   `json:"eventId"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Changes []Change `json:"changes"`
}

// Engine advances states for one configuration.
type Engine struct {
	seed        int64
	params      Params
	rules       []Rule
	scheduled   []TimelineEvent
	conditional []TimelineEvent
}

// NewEngine copies and orders the configuration. Rules run by ascending
// priority then ID; events run by ID.
func NewEngine(cfg Config) *Engine {
	e := &Engine{seed: cfg.Seed, params: cfg.Params, rules: slices.Clone(cfg.Rules)}
	slices.SortFunc(e.rules, func(a, b Rule) int {
		return cmp.Or(cmp.Compare(a.Priority, b.Priority), strings.Compare(a.ID, b.ID))
	})
	for _, event := range cfg.Events {
		if event.Trigger.Type == TriggerScheduled {
			e.scheduled = append(e.scheduled, event)
		} else {
			e.conditional = append(e.conditional, event)
		}
	}
	byID := func(a, b TimelineEvent) int { return strings.Compare(a.ID, b.ID) }
	slices.SortFunc(e.scheduled, byID)
	slices.SortFunc(e.conditional, byID)
	return e
}

// ErrTickOverflow is returned if the tick counter cannot advance.
var ErrTickOverflow = errors.New("tick limit reached")

// Step computes the state following prev. prev is not modified.
func (e *Engine) Step(prev State) (State, []Execution, error) {
	if prev.Tick >= MaxQuantity {
		return State{}, nil, ErrTickOverflow
	}
	next := prev.Clone()
	next.Tick++
	executions := []Execution{}

	// Scheduled events.
	for _, event := range e.scheduled {
		if event.Trigger.Tick == next.Tick && event.ActiveAt(next.Tick) && e.roll(next.Tick, event) {
			executions = append(executions, execute(&next, event))
		}
	}

	// Production, consumption, shortages, population and stability. Every
	// faction is computed from the same snapshot, so order cannot matter.
	snapshot := next.Clone()
	for i := range next.Factions {
		e.advanceFaction(&next.Factions[i], snapshot)
	}

	// Conditional events. All predicates are evaluated against the state after
	// stability updates, before any conditional effect is applied, so events
	// cannot trigger one another within a tick.
	var due []TimelineEvent
	evaluated := next.Clone()
	for _, event := range e.conditional {
		if !event.ActiveAt(next.Tick) || event.Trigger.Condition == nil {
			continue
		}
		matched := evaluate(*event.Trigger.Condition, evaluated, "")
		if event.Trigger.Once {
			if !contains(next.Fired, event.ID) && matched && e.roll(next.Tick, event) {
				next.Fired = insert(next.Fired, event.ID)
				due = append(due, event)
			}
			continue
		}
		// Repeatable events run when their predicate becomes true.
		switch {
		case !matched:
			next.Latched = remove(next.Latched, event.ID)
		case !contains(next.Latched, event.ID):
			next.Latched = insert(next.Latched, event.ID)
			if e.roll(next.Tick, event) {
				due = append(due, event)
			}
		}
	}
	for _, event := range due {
		executions = append(executions, execute(&next, event))
	}
	return next, executions, nil
}

func (e *Engine) roll(tick int64, event TimelineEvent) bool {
	if event.ChanceBp >= BasisPoints {
		return true
	}
	return random(e.seed, tick, "event", event.ID)%uint64(BasisPoints) < uint64(max(event.ChanceBp, 0))
}

// EffectiveParams applies matching rules to the base parameters for a faction.
func (e *Engine) EffectiveParams(faction string, snapshot State) Params {
	params := e.params
	for _, rule := range e.rules {
		if rule.AppliesTo != "" && rule.AppliesTo != faction {
			continue
		}
		if rule.Condition != nil && !evaluate(*rule.Condition, snapshot, faction) {
			continue
		}
		for _, action := range rule.Actions {
			applyAction(&params, action)
		}
	}
	return params
}

func (e *Engine) advanceFaction(f *FactionState, snapshot State) {
	p := e.EffectiveParams(f.Key, snapshot)
	population := f.Population

	var cooperative, hostile int64
	for _, r := range snapshot.Relationships {
		if r.Source != f.Key {
			continue
		}
		switch r.Status {
		case StatusCooperative:
			cooperative++
		case StatusHostile:
			hostile++
		}
	}
	bonus := BasisPoints + f.Technology*p.TechnologyProductionBpPerLevel + cooperative*p.CooperationBonusBp

	produce := func(rate, modifier int64, resource string) int64 {
		amount := mulDiv(population, rate, 1000)
		amount = mulDiv(amount, modifier, BasisPoints)
		amount = mulDiv(amount, bonus, BasisPoints)
		if v := p.ProductionVarianceBp; v > 0 {
			draw := random(e.seed, snapshot.Tick, "production", f.Key, resource)
			offset := int64(draw%uint64(2*v+1)) - v
			amount = mulDiv(amount, BasisPoints+offset, BasisPoints)
		}
		return amount
	}
	consume := func(rate, modifier int64) int64 {
		return mulDiv(mulDiv(population, rate, 1000), modifier, BasisPoints)
	}

	foodProduced := produce(p.FoodProductionRate, f.ProductionModifiers.Food, "food")
	energyProduced := produce(p.EnergyProductionRate, f.ProductionModifiers.Energy, "energy")
	materialsProduced := produce(p.MaterialsProductionRate, f.ProductionModifiers.Materials, "materials")

	foodNeeded := consume(p.FoodConsumptionRate, f.ConsumptionModifiers.Food)
	energyNeeded := consume(p.EnergyConsumptionRate, f.ConsumptionModifiers.Energy)
	materialsNeeded := consume(p.MaterialsConsumptionRate, f.ConsumptionModifiers.Materials)

	// Availability is compared before capping so a full store is not a shortage.
	foodAvailable := f.Food + foodProduced
	energyAvailable := f.Energy + energyProduced
	shortage := foodAvailable < foodNeeded || energyAvailable < energyNeeded

	f.Food = clamp(foodAvailable-foodNeeded, 0, MaxQuantity)
	f.Energy = clamp(energyAvailable-energyNeeded, 0, MaxQuantity)
	f.Materials = clamp(f.Materials+materialsProduced-materialsNeeded, 0, MaxQuantity)

	stability := f.Stability
	if shortage {
		f.Population = satAdd(population, -mulDiv(population, p.ShortageDeclineBp, BasisPoints))
		stability -= p.ShortageStabilityPenalty
	} else {
		f.Population = satAdd(population, mulDiv(population, p.PopulationGrowthBp, BasisPoints))
		stability += p.StabilityRecovery
	}
	stability -= hostile * p.HostilityStabilityPenalty
	f.Stability = clamp(stability, 0, MaxStability)
}

func execute(state *State, event TimelineEvent) Execution {
	record := Execution{
		Tick: state.Tick, EventID: event.ID, Name: event.Name,
		Kind: event.Trigger.Type, Changes: []Change{},
	}
	for _, effect := range event.Effects {
		if effect.Type == "relationship" {
			record.Changes = append(record.Changes, changeScore(state, effect))
			continue
		}
		for i := range state.Factions {
			f := &state.Factions[i]
			if effect.Faction != "*" && effect.Faction != f.Key {
				continue
			}
			value, limit := factionValue(f, effect.Type)
			if value == nil {
				continue
			}
			before := *value
			*value = clamp(before+effect.Delta, 0, limit)
			record.Changes = append(record.Changes, Change{Faction: f.Key, Field: effect.Type, Before: before, After: *value})
		}
	}
	return record
}

func factionValue(f *FactionState, field string) (*int64, int64) {
	switch field {
	case "population":
		return &f.Population, MaxQuantity
	case "food":
		return &f.Food, MaxQuantity
	case "energy":
		return &f.Energy, MaxQuantity
	case "materials":
		return &f.Materials, MaxQuantity
	case "technology":
		return &f.Technology, MaxTechnology
	case "stability":
		return &f.Stability, MaxStability
	}
	return nil, 0
}

func changeScore(state *State, effect Effect) Change {
	key := Relationship{Source: effect.Source, Target: effect.Target}
	i, found := slices.BinarySearchFunc(state.Relationships, key, compareRelationships)
	if !found {
		key.Status = StatusNeutral
		state.Relationships = slices.Insert(state.Relationships, i, key)
	}
	r := &state.Relationships[i]
	before := r.Score
	r.Score = clamp(before+effect.Delta, MinScore, MaxScore)
	r.Status = StatusForScore(r.Score)
	return Change{Source: r.Source, Target: r.Target, Field: "relationship", Before: before, After: r.Score}
}

// evaluate resolves a predicate. subject is the faction a rule is being applied
// to and is used by leaves that name no faction.
func evaluate(c Condition, state State, subject string) bool {
	switch {
	case len(c.And) > 0:
		for _, child := range c.And {
			if !evaluate(child, state, subject) {
				return false
			}
		}
		return true
	case len(c.Or) > 0:
		for _, child := range c.Or {
			if evaluate(child, state, subject) {
				return true
			}
		}
		return false
	}
	faction := c.Faction
	if faction == "" {
		faction = subject
	}
	var actual int64
	switch c.Field {
	case "tick":
		actual = state.Tick
	case "relationship":
		actual = state.score(faction, c.Target)
	default:
		i := state.factionIndex(faction)
		if i < 0 {
			return false
		}
		value, _ := factionValue(&state.Factions[i], c.Field)
		if value == nil {
			return false
		}
		actual = *value
	}
	switch c.Operator {
	case "gt":
		return actual > c.Value
	case "gte":
		return actual >= c.Value
	case "lt":
		return actual < c.Value
	case "lte":
		return actual <= c.Value
	case "eq":
		return actual == c.Value
	case "ne":
		return actual != c.Value
	}
	return false
}

func contains(sorted []string, value string) bool {
	_, found := slices.BinarySearch(sorted, value)
	return found
}

func insert(sorted []string, value string) []string {
	i, found := slices.BinarySearch(sorted, value)
	if found {
		return sorted
	}
	return slices.Insert(sorted, i, value)
}

func remove(sorted []string, value string) []string {
	i, found := slices.BinarySearch(sorted, value)
	if !found {
		return sorted
	}
	return slices.Delete(sorted, i, i+1)
}
