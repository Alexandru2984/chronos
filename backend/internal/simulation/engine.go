package simulation

import (
	"fmt"
	"sort"
)

type TickResult struct {
	State           State
	ExecutedEvents  []Event
	AppliedRules    []string
}

type Engine struct {
	rules Rules
}

func NewEngine(rules Rules) (*Engine, error) {
	if err := rules.Validate(); err != nil {
		return nil, err
	}
	return &Engine{rules: rules}, nil
}

func (e *Engine) Rules() Rules { return e.rules }

// ApplyTick applies a single tick to state. The input state is not mutated.
// Scheduled/conditional events are provided as pending events; returned executed events are copies.
func (e *Engine) ApplyTick(state State, events []Event) (TickResult, error) {
	s := state.Canonical()
	if err := s.Validate(); err != nil {
		return TickResult{}, err
	}
	// Validate and filter pending events.
	pending := make([]Event, 0, len(events))
	for _, ev := range events {
		if err := ev.Validate(); err != nil {
			return TickResult{}, err
		}
		if ev.Status == "" {
			ev.Status = EventPending
		}
		if ev.Status == EventPending {
			pending = append(pending, ev)
		}
	}
	sort.Slice(pending, func(i, j int) bool {
		if pending[i].Kind != pending[j].Kind {
			return pending[i].Kind < pending[j].Kind // conditional < scheduled? no - keep stable; we'll handle separately
		}
		if pending[i].Key != pending[j].Key {
			return pending[i].Key < pending[j].Key
		}
		return pending[i].ID < pending[j].ID
	})

	executed := []Event{}

	// 1. Apply scheduled events for next tick (current tick + 1 target) in stable order.
	scheduled := filterEvents(pending, func(ev Event) bool {
		return ev.Kind == EventScheduled && ev.TriggerTick == s.Tick+1
	})
	sort.Slice(scheduled, func(i, j int) bool { return eventLess(scheduled[i], scheduled[j]) })
	for _, ev := range scheduled {
		if err := applyEffects(&s, ev.Effects); err != nil {
			return TickResult{}, fmt.Errorf("apply scheduled event %s: %w", ev.Key, err)
		}
		ev.Status = EventExecuted
		executed = append(executed, ev)
	}

	// 2-7. Production, consumption, shortages, population, stability.
	if err := e.applyEconomyAndPopulation(&s); err != nil {
		return TickResult{}, err
	}

	// 8. Evaluate conditional events once after stability updates.
	conditional := filterEvents(pending, func(ev Event) bool { return ev.Kind == EventConditional })
	sort.Slice(conditional, func(i, j int) bool { return eventLess(conditional[i], conditional[j]) })
	for _, ev := range conditional {
		// don't re-run events already executed in this tick (scheduled list can't contain conditional)
		ok, err := evalCondition(s, ev.Condition)
		if err != nil {
			return TickResult{}, fmt.Errorf("eval condition %s: %w", ev.Key, err)
		}
		if !ok {
			continue
		}
		if err := applyEffects(&s, ev.Effects); err != nil {
			return TickResult{}, fmt.Errorf("apply conditional event %s: %w", ev.Key, err)
		}
		ev.Status = EventExecuted
		executed = append(executed, ev)
	}

	// 9. increment tick and normalize.
	s.Tick++
	if err := normalizeState(&s); err != nil {
		return TickResult{}, err
	}
	if err := s.Validate(); err != nil {
		return TickResult{}, err
	}
	return TickResult{State: s.Canonical(), ExecutedEvents: executed}, nil
}

func eventLess(a, b Event) bool {
	if a.Key != b.Key {
		return a.Key < b.Key
	}
	return a.ID < b.ID
}

func filterEvents(events []Event, fn func(Event) bool) []Event {
	out := make([]Event, 0, len(events))
	for _, ev := range events {
		if fn(ev) {
			out = append(out, ev)
		}
	}
	return out
}

func (e *Engine) applyEconomyAndPopulation(s *State) error {
	for i := range s.Factions {
		f := &s.Factions[i]
		pop := f.Population
		// Production/consumption based on population at beginning of production phase.
		foodProd, err := mulChecked(pop, e.rules.FoodProductionPerPop)
		if err != nil { return err }
		foodCons, err := mulChecked(pop, e.rules.FoodConsumptionPerPop)
		if err != nil { return err }
		energyProd, err := mulChecked(pop, e.rules.EnergyProductionPerPop)
		if err != nil { return err }
		energyCons, err := mulChecked(pop, e.rules.EnergyConsumptionPerPop)
		if err != nil { return err }

		materialsProd := int64(0)
		if e.rules.MaterialsProdDivisor > 0 {
			materialsProd = pop / e.rules.MaterialsProdDivisor
		}

		f.Food, err = addChecked(f.Food, foodProd)
		if err != nil { return err }
		f.Energy, err = addChecked(f.Energy, energyProd)
		if err != nil { return err }
		f.Materials, err = addChecked(f.Materials, materialsProd)
		if err != nil { return err }

		foodShortage := f.Food < foodCons
		energyShortage := f.Energy < energyCons
		shortage := foodShortage || energyShortage

		// consume (clamp to zero after detection - but spec says "when available ... cannot satisfy... shortage exists; Resources must never become negative")
		if foodCons > f.Food {
			f.Food = 0
		} else {
			f.Food -= foodCons
		}
		if energyCons > f.Energy {
			f.Energy = 0
		} else {
			f.Energy -= energyCons
		}

		// Population change
		if shortage {
			decline := (pop * e.rules.ShortageDeclineBP) / 10000
			f.Population = pop - decline
			if f.Population < 0 {
				f.Population = 0
			}
			f.Stability -= e.rules.ShortageStabilityPenalty
		} else {
			growth := (pop * e.rules.PopulationGrowthBP) / 10000
			f.Population = pop + growth
			if f.Population < 0 { // shouldn't happen
				f.Population = 0
			}
			f.Stability += e.rules.StabilityRecovery
		}
		if f.Stability < 0 {
			f.Stability = 0
		}
		if f.Stability > MaxStability {
			f.Stability = MaxStability
		}
		if f.Technology < 0 {
			f.Technology = 0
		}
		if f.Technology > MaxTechnology {
			f.Technology = MaxTechnology
		}
	}
	return nil
}

func applyEffects(s *State, effects []EffectOp) error {
	for _, ef := range effects {
		if err := ef.Validate(); err != nil {
			return err
		}
		// Relationship effect
		if ef.Source != "" && ef.Target != "" {
			idx := s.RelationshipIndex(ef.Source, ef.Target)
			if idx < 0 {
				// create neutral relationship if missing? better to be strict; but create makes events usable
				s.Relationships = append(s.Relationships, Relationship{Source: ef.Source, Target: ef.Target, Score: 0, Status: "neutral"})
				idx = len(s.Relationships) - 1
			}
			r := &s.Relationships[idx]
			r.Score += ef.RelationshipDelta
			if r.Score > 100 { r.Score = 100 }
			if r.Score < -100 { r.Score = -100 }
			if ef.SetRelationshipStatus != "" {
				r.Status = ef.SetRelationshipStatus
			} else {
				// derive status
				switch {
				case r.Score > 0:
					r.Status = "cooperation"
				case r.Score < 0:
					r.Status = "hostility"
				default:
					r.Status = "neutral"
				}
			}
			continue
		}
		// Faction effect
		targets := []int{}
		if ef.TargetFaction == "" {
			for i := range s.Factions { targets = append(targets, i) }
		} else {
			idx := s.FactionIndex(ef.TargetFaction)
			if idx < 0 {
				return fmt.Errorf("effect target faction not found: %s", ef.TargetFaction)
			}
			targets = append(targets, idx)
		}
		for _, idx := range targets {
			f := &s.Factions[idx]
			var err error
			f.Food, err = addChecked(f.Food, ef.FoodDelta)
			if err != nil { return err }
			f.Energy, err = addChecked(f.Energy, ef.EnergyDelta)
			if err != nil { return err }
			f.Materials, err = addChecked(f.Materials, ef.MaterialsDelta)
			if err != nil { return err }
			f.Population, err = addChecked(f.Population, ef.PopulationDelta)
			if err != nil { return err }
			f.Technology, err = addChecked(f.Technology, ef.TechnologyDelta)
			if err != nil { return err }
			f.Stability, err = addChecked(f.Stability, ef.StabilityDelta)
			if err != nil { return err }
		}
	}
	return normalizeState(s)
}

func normalizeState(s *State) error {
	for i := range s.Factions {
		f := &s.Factions[i]
		if f.Food < 0 { f.Food = 0 }
		if f.Energy < 0 { f.Energy = 0 }
		if f.Materials < 0 { f.Materials = 0 }
		if f.Population < 0 { f.Population = 0 }
		if f.Technology < 0 { f.Technology = 0 }
		if f.Technology > MaxTechnology { f.Technology = MaxTechnology }
		if f.Stability < 0 { f.Stability = 0 }
		if f.Stability > MaxStability { f.Stability = MaxStability }
	}
	for i := range s.Relationships {
		r := &s.Relationships[i]
		if r.Score > 100 { r.Score = 100 }
		if r.Score < -100 { r.Score = -100 }
		switch r.Status {
		case "cooperation", "hostility", "neutral":
		default:
			r.Status = "neutral"
		}
	}
	// canonical ordering
	*s = s.Canonical()
	return s.Validate()
}

func evalCondition(s State, c Condition) (bool, error) {
	switch c.Op {
	case "", "and":
		if len(c.Args) == 0 {
			// empty condition: treat as true for conditional events? No, unsafe. But allow explicit.
			return true, nil
		}
		for _, a := range c.Args {
			ok, err := evalCondition(s, a)
			if err != nil { return false, err }
			if !ok { return false, nil }
		}
		return true, nil
	case "or":
		for _, a := range c.Args {
			ok, err := evalCondition(s, a)
			if err != nil { return false, err }
			if ok { return true, nil }
		}
		return false, nil
	case "gt", "gte", "lt", "lte", "eq", "neq":
		left, err := resolveField(s, c)
		if err != nil { return false, err }
		return compare(left, c.Value, c.Op), nil
	default:
		return false, fmt.Errorf("unsupported op %s", c.Op)
	}
}

func resolveField(s State, c Condition) (int64, error) {
	if c.Field == "tick" {
		return s.Tick, nil
	}
	// support field format: <factionKey>.<metric> or key+field
	key := c.Key
	field := c.Field
	if key == "" {
		// parse "alpha.stability"
		// split on first dot
		for i := 0; i < len(c.Field); i++ {
			if c.Field[i] == '.' {
				key = c.Field[:i]
				field = c.Field[i+1:]
				break
			}
		}
	}
	idx := s.FactionIndex(key)
	if idx < 0 {
		return 0, fmt.Errorf("condition references unknown faction %q", key)
	}
	f := s.Factions[idx]
	switch field {
	case "population":
		return f.Population, nil
	case "food":
		return f.Food, nil
	case "energy":
		return f.Energy, nil
	case "materials":
		return f.Materials, nil
	case "technology":
		return f.Technology, nil
	case "stability":
		return f.Stability, nil
	default:
		return 0, fmt.Errorf("unknown field %q", c.Field)
	}
}

func compare(left, right int64, op string) bool {
	switch op {
	case "gt":
		return left > right
	case "gte":
		return left >= right
	case "lt":
		return left < right
	case "lte":
		return left <= right
	case "eq":
		return left == right
	case "neq":
		return left != right
	default:
		return false
	}
}

func addChecked(a, b int64) (int64, error) {
	// simple overflow guard for int64 range
	if (b > 0 && a > (1<<63-1)-b) || (b < 0 && a < (-1<<63)-b) {
		return 0, fmt.Errorf("integer overflow")
	}
	return a + b, nil
}

func mulChecked(a, b int64) (int64, error) {
	if a == 0 || b == 0 {
		return 0, nil
	}
	res := a * b
	if res/b != a {
		return 0, fmt.Errorf("integer overflow")
	}
	return res, nil
}
