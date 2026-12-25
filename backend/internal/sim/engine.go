package sim

import (
	"fmt"
	"sort"
)

// Execution records that an event fired at a given tick.
type Execution struct {
	EventID string `json:"event_id"`
	Tick    int64  `json:"tick"`
}

// pendingEvent is an event definition eligible to fire. The store filters out
// already-executed one-time events before calling Step.
type pendingEvent struct {
	def   EventDefinition
	order int
}

// Step advances the simulation by exactly one tick.
//
// The order of operations follows the specification:
//  1. clone the previous committed state
//  2. apply due scheduled events in stable identifier order
//  3. calculate resource production from the population at the start of the
//     production phase
//  4. calculate resource consumption
//  5. detect shortages
//  6. apply population changes
//  7. update stability and technology
//  8. evaluate conditional rules and conditional events exactly once
//
// Step is deterministic and free of wall-clock, map-order and goroutine
// dependencies.
func Step(tick int64, cfg *SimulationConfig, prev *State, events []EventDefinition) (*State, []Execution, error) {
	if tick <= prev.Tick {
		return nil, nil, fmt.Errorf("tick %d must be greater than current tick %d", tick, prev.Tick)
	}
	if err := ValidateConfig(cfg); err != nil {
		return nil, nil, err
	}
	st := prev.Clone()
	st.Tick = tick

	// Stable ordering by event identifier.
	ordered := append([]EventDefinition(nil), events...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].ID < ordered[j].ID })

	var executions []Execution

	// 2. Scheduled events due at this tick.
	for _, ev := range ordered {
		if !ev.Enabled || ev.Trigger.Kind != TriggerScheduled || ev.Trigger.AtTick != tick {
			continue
		}
		if err := ApplyEffects(st, ev.Effects); err != nil {
			return nil, nil, fmt.Errorf("event %q: %w", ev.ID, err)
		}
		executions = append(executions, Execution{EventID: ev.ID, Tick: tick})
	}

	// Population at the beginning of the production phase.
	popAtStart := make(map[string]int64, len(st.Factions))
	for _, f := range st.Factions {
		popAtStart[f.ID] = f.State.Population
	}

	shortages := make(map[string]bool, len(st.Factions))
	rules := cfg.Rules

	// 3-5. Production, consumption and shortage detection per faction.
	for i := range st.Factions {
		f := &st.Factions[i]
		pop := popAtStart[f.ID]
		fc := factionConfigByID(cfg, f.ID)

		foodProd := adjustedRate(rules.FoodProductionPerPopulation, pop, productionModifier(fc, "food"))
		foodCons := adjustedRate(rules.FoodConsumptionPerPopulation, pop, consumptionModifier(fc, "food"))
		energyProd := adjustedRate(rules.EnergyProductionPerPopulation, pop, productionModifier(fc, "energy"))
		energyCons := adjustedRate(rules.EnergyConsumptionPerPopulation, pop, consumptionModifier(fc, "energy"))
		materialsProd := applyBasisPoints(floorDiv(pop, rules.MaterialsProductionDivisor), productionModifier(fc, "materials"))

		f.State.Food = clamp(satAdd(f.State.Food, foodProd), 0, MaxResourceValue)
		f.State.Energy = clamp(satAdd(f.State.Energy, energyProd), 0, MaxResourceValue)
		f.State.Materials = clamp(satAdd(f.State.Materials, materialsProd), 0, MaxResourceValue)

		shortage := false
		if f.State.Food >= foodCons {
			f.State.Food -= foodCons
		} else {
			f.State.Food = 0
			shortage = true
		}
		if f.State.Energy >= energyCons {
			f.State.Energy -= energyCons
		} else {
			f.State.Energy = 0
			shortage = true
		}
		shortages[f.ID] = shortage
	}

	// 6. Population changes.
	for i := range st.Factions {
		f := &st.Factions[i]
		bp := rules.PopulationGrowthBp
		if shortages[f.ID] {
			bp = rules.PopulationDeclineBp
		}
		delta := floorMulDiv(f.State.Population, bp, 10000)
		if shortages[f.ID] {
			f.State.Population = clamp(f.State.Population-delta, 0, MaxResourceValue)
		} else {
			f.State.Population = clamp(f.State.Population+delta, 0, MaxResourceValue)
		}
	}

	// 7. Stability and technology.
	for i := range st.Factions {
		f := &st.Factions[i]
		if shortages[f.ID] {
			f.State.Stability = clamp(f.State.Stability-rules.ShortageStabilityPenalty, 0, MaxTechnologyStability)
		} else {
			f.State.Stability = clamp(f.State.Stability+rules.StabilityRecovery, 0, MaxTechnologyStability)
		}
		f.State.Technology = clamp(f.State.Technology+floorMulDiv(f.State.Technology, rules.TechnologyGrowthBp, 10000), 0, MaxTechnologyStability)
	}

	// 8a. Conditional rules, descending priority then stable id.
	crs := append([]ConditionalRule(nil), rules.Conditional...)
	sort.SliceStable(crs, func(i, j int) bool {
		if crs[i].Priority != crs[j].Priority {
			return crs[i].Priority > crs[j].Priority
		}
		return crs[i].ID < crs[j].ID
	})
	for _, cr := range crs {
		ok, err := EvaluateConditions(cr.Conditions, cr.MatchAny, st)
		if err != nil {
			return nil, nil, fmt.Errorf("conditional rule %q: %w", cr.ID, err)
		}
		if !ok {
			continue
		}
		if err := ApplyEffects(st, cr.Effects); err != nil {
			return nil, nil, fmt.Errorf("conditional rule %q: %w", cr.ID, err)
		}
	}

	// 8b. Conditional events. One-time events are filtered out by the caller
	// once they have executed, so every matching event here fires exactly once
	// per evaluation.
	for _, ev := range ordered {
		if !ev.Enabled || ev.Trigger.Kind != TriggerConditional {
			continue
		}
		ok, err := EvaluateConditions(ev.Trigger.Conditions, ev.Trigger.MatchAny, st)
		if err != nil {
			return nil, nil, fmt.Errorf("event %q: %w", ev.ID, err)
		}
		if !ok {
			continue
		}
		if err := ApplyEffects(st, ev.Effects); err != nil {
			return nil, nil, fmt.Errorf("event %q: %w", ev.ID, err)
		}
		executions = append(executions, Execution{EventID: ev.ID, Tick: tick})
	}

	return st, executions, nil
}

// Replay recomputes a sequence of ticks from a starting state without
// persisting anything. It returns the final state and every execution in
// order.
func Replay(fromTick int64, toTick int64, cfg *SimulationConfig, start *State, events []EventDefinition) (*State, []Execution, error) {
	if toTick < fromTick {
		return nil, nil, fmt.Errorf("to_tick must be >= from_tick")
	}
	executedOnce := map[string]bool{}
	current := start.Clone()
	var all []Execution
	for t := fromTick + 1; t <= toTick; t++ {
		pending := make([]EventDefinition, 0, len(events))
		for _, ev := range events {
			if ev.Trigger.Kind == TriggerConditional && ev.Trigger.Once && executedOnce[ev.ID] {
				continue
			}
			pending = append(pending, ev)
		}
		next, execs, err := Step(t, cfg, current, pending)
		if err != nil {
			return nil, nil, err
		}
		for _, ex := range execs {
			executedOnce[ex.EventID] = true
		}
		all = append(all, execs...)
		current = next
	}
	return current, all, nil
}

func adjustedRate(rate, population, modifierBp int64) int64 {
	base := floorMulDiv(population, rate, 1)
	if base > MaxResourceValue {
		base = MaxResourceValue
	}
	return applyBasisPoints(base, modifierBp)
}

func productionModifier(fc *FactionConfig, resource string) int64 {
	if fc == nil || fc.ProductionModifiers == nil {
		return 10000
	}
	v, ok := fc.ProductionModifiers[resource]
	if !ok {
		return 10000
	}
	return v
}

func consumptionModifier(fc *FactionConfig, resource string) int64 {
	if fc == nil || fc.ConsumptionModifiers == nil {
		return 10000
	}
	v, ok := fc.ConsumptionModifiers[resource]
	if !ok {
		return 10000
	}
	return v
}

func factionConfigByID(cfg *SimulationConfig, id string) *FactionConfig {
	for i := range cfg.Factions {
		if cfg.Factions[i].ID == id {
			return &cfg.Factions[i]
		}
	}
	return nil
}
