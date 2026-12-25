package simulation

import (
	"fmt"
	"sort"
)

type Engine struct{}

func NewEngine() *Engine { return &Engine{} }

func (e *Engine) Step(state State, rules Rules, events []Event) (TickResult, []Event, error) {
	return e.StepWithConditionalRules(state, rules, nil, events)
}

func (e *Engine) StepWithConditionalRules(state State, rules Rules, condRules []ConditionalRule, events []Event) (TickResult, []Event, error) {
	if err := rules.Validate(); err != nil {
		return TickResult{}, nil, err
	}
	for _, cr := range condRules {
		if err := cr.Validate(); err != nil {
			return TickResult{}, nil, err
		}
	}
	s := state.Clone()
	s.Tick = state.Tick + 1
	// Normalize ordering for determinism.
	sort.Slice(s.Factions, func(i, j int) bool { return s.Factions[i].ID < s.Factions[j].ID })
	sort.Slice(s.Relationships, func(i, j int) bool {
		if s.Relationships[i].SourceFactionID != s.Relationships[j].SourceFactionID {
			return s.Relationships[i].SourceFactionID < s.Relationships[j].SourceFactionID
		}
		return s.Relationships[i].TargetFactionID < s.Relationships[j].TargetFactionID
	})

	// Copy events so we can update statuses without mutating caller slice elements unexpectedly.
	evs := make([]Event, len(events))
	copy(evs, events)
	sort.Slice(evs, func(i, j int) bool {
		if evs[i].Priority != evs[j].Priority {
			return evs[i].Priority < evs[j].Priority
		}
		return evs[i].ID < evs[j].ID
	})

	executed := []string{}

	// 2. Apply scheduled events in stable identifier order.
	for i := range evs {
		ev := &evs[i]
		if ev.Status == EventExecuted {
			continue
		}
		if ev.Kind == EventScheduled && ev.Tick == s.Tick { // execute at the specified tick
			if err := applyEffects(&s, ev.Effects); err != nil {
				return TickResult{}, nil, fmt.Errorf("event %s: %w", ev.ID, err)
			}
			markExecuted(ev, s.Tick)
			executed = append(executed, ev.ID)
		}
	}

	// Evaluate conditional rules after scheduled events to derive effective rules for this tick.
	effRules, err := EffectiveRules(rules, condRules, s)
	if err != nil {
		return TickResult{}, nil, err
	}

	// 3-7 per faction
	for i := range s.Factions {
		f := &s.Factions[i]
		normalizeFaction(f)
		popStart := f.Population
		if popStart < 0 {
			popStart = 0
		}

		foodProd := mulRate(popStart, effRules.FoodProdPerPop, factionBp(f.FoodProdBp), effRules.TechnologyModifierBp)
		energyProd := mulRate(popStart, effRules.EnergyProdPerPop, factionBp(f.EnergyProdBp), effRules.TechnologyModifierBp)
		materialsProd := mulDiv(popStart, effRules.MaterialsProdDivPop, factionBp(f.MaterialsProdBp), effRules.TechnologyModifierBp)

		foodCons := mulRate(popStart, effRules.FoodConsPerPop, factionBp(f.FoodConsBp), 10000)
		energyCons := mulRate(popStart, effRules.EnergyConsPerPop, factionBp(f.EnergyConsBp), 10000)

		availableFood := f.Food + foodProd
		availableEnergy := f.Energy + energyProd

		foodShortage := availableFood < foodCons
		energyShortage := availableEnergy < energyCons
		shortage := foodShortage || energyShortage

		// apply production then consumption
		f.Food = clampNonNeg(availableFood - foodCons)
		f.Energy = clampNonNeg(availableEnergy - energyCons)
		f.Materials = clampNonNeg(f.Materials + materialsProd)

		// 6. population changes
		if shortage {
			decline := floorMul(popStart, effRules.PopDeclineBp, BasisPointDenom)
			f.Population = clampNonNeg(popStart - decline)
		} else {
			growth := floorMul(popStart, effRules.PopGrowthBp, BasisPointDenom)
			f.Population = clampNonNeg(popStart + growth)
		}

		// 7. stability
		if shortage {
			f.Stability = Clamp(f.Stability-effRules.ShortageStabilityPen, 0, 1000)
		} else {
			f.Stability = Clamp(f.Stability+effRules.NormalStabilityRecov, 0, 1000)
		}

		// clamp resources/tech
		f.Technology = Clamp(f.Technology, 0, 1000)
		f.Food = clampNonNeg(f.Food)
		f.Energy = clampNonNeg(f.Energy)
		f.Materials = clampNonNeg(f.Materials)
		f.Population = clampNonNeg(f.Population)
	}

	// 8. Evaluate conditional events once after stability updates.
	for i := range evs {
		ev := &evs[i]
		if ev.Status == EventExecuted {
			continue
		}
		if ev.Kind != EventConditional {
			continue
		}
		if ev.Condition == nil {
			continue
		}
		ok, err := evalCondition(s, *ev.Condition)
		if err != nil {
			return TickResult{}, nil, fmt.Errorf("event %s condition: %w", ev.ID, err)
		}
		if ok {
			if err := applyEffects(&s, ev.Effects); err != nil {
				return TickResult{}, nil, fmt.Errorf("event %s: %w", ev.ID, err)
			}
			markExecuted(ev, s.Tick)
			executed = append(executed, ev.ID)
		}
	}

	// Final normalization/clamp after event effects.
	for i := range s.Factions {
		normalizeFaction(&s.Factions[i])
		s.Factions[i].Food = clampNonNeg(s.Factions[i].Food)
		s.Factions[i].Energy = clampNonNeg(s.Factions[i].Energy)
		s.Factions[i].Materials = clampNonNeg(s.Factions[i].Materials)
		s.Factions[i].Population = clampNonNeg(s.Factions[i].Population)
		s.Factions[i].Technology = Clamp(s.Factions[i].Technology, 0, 1000)
		s.Factions[i].Stability = Clamp(s.Factions[i].Stability, 0, 1000)
	}
	for i := range s.Relationships {
		s.Relationships[i].Score = Clamp(s.Relationships[i].Score, -100, 100)
	}
	sort.Slice(s.Factions, func(i, j int) bool { return s.Factions[i].ID < s.Factions[j].ID })
	sort.Slice(s.Relationships, func(i, j int) bool {
		if s.Relationships[i].SourceFactionID != s.Relationships[j].SourceFactionID {
			return s.Relationships[i].SourceFactionID < s.Relationships[j].SourceFactionID
		}
		return s.Relationships[i].TargetFactionID < s.Relationships[j].TargetFactionID
	})

	return TickResult{State: s, ExecutedEvents: executed}, evs, nil
}

func markExecuted(ev *Event, tick int64) {
	if ev.OneTime || ev.Kind == EventConditional {
		ev.Status = EventExecuted
	}
	// scheduled events also mark executed so they don't re-run
	if ev.Kind == EventScheduled {
		ev.Status = EventExecuted
	}
	_ = tick
}

func factionBp(v int64) int64 {
	if v <= 0 {
		return 10000
	}
	return v
}

func mulRate(pop, rate, factionModBp, techModBp int64) int64 {
	// pop * rate * factionModBp/10000 * techModBp/10000
	// Use int64 math in order; watch overflow by using big-like steps.
	// Values are bounded by validation, so int64 is safe.
	x := pop * rate
	x = floorMul(x, factionModBp, BasisPointDenom)
	x = floorMul(x, techModBp, BasisPointDenom)
	return x
}

func mulDiv(pop, div, factionModBp, techModBp int64) int64 {
	if div <= 0 {
		return 0
	}
	base := pop / div // floor for non-negative
	base = floorMul(base, factionModBp, BasisPointDenom)
	base = floorMul(base, techModBp, BasisPointDenom)
	return base
}

func floorMul(v, num, den int64) int64 {
	if den == 0 {
		return 0
	}
	// handle negative safely
	r := v * num
	if r >= 0 {
		return r / den
	}
	// floor for negative
	return -((-r + den - 1) / den)
}

func clampNonNeg(v int64) int64 {
	if v < 0 {
		return 0
	}
	return v
}

func normalizeFaction(f *Faction) {
	if f.FoodProdBp == 0 {
		f.FoodProdBp = 10000
	}
	if f.FoodConsBp == 0 {
		f.FoodConsBp = 10000
	}
	if f.EnergyProdBp == 0 {
		f.EnergyProdBp = 10000
	}
	if f.EnergyConsBp == 0 {
		f.EnergyConsBp = 10000
	}
	if f.MaterialsProdBp == 0 {
		f.MaterialsProdBp = 10000
	}
}
