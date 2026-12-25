package sim

import (
	"fmt"
	"math"
	"math/big"
	"sort"
)

// saturatingMulBps computes floor(a * b * bps / 10000) with overflow
// saturation at math.MaxInt64. Uses big integers for correctness.
func saturatingMulBps(a, b, bps int64) int64 {
	r := new(big.Int).SetInt64(a)
	r.Mul(r, big.NewInt(b))
	r.Mul(r, big.NewInt(bps))
	r.Div(r, big.NewInt(10000))
	if !r.IsInt64() {
		if r.Sign() < 0 {
			return math.MinInt64
		}
		return math.MaxInt64
	}
	return r.Int64()
}

func saturatingAdd(a, b int64) int64 {
	if b > 0 && a > math.MaxInt64-b {
		return math.MaxInt64
	}
	if b < 0 && a < math.MinInt64-b {
		return math.MinInt64
	}
	return a + b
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

func cmpOp(op string, v, against int64) bool {
	switch op {
	case "gt":
		return v > against
	case "gte":
		return v >= against
	case "lt":
		return v < against
	case "lte":
		return v <= against
	case "eq":
		return v == against
	case "neq":
		return v != against
	}
	return false
}

func factionIndex(s *State, id string) int {
	for i := range s.Factions {
		if s.Factions[i].ID == id {
			return i
		}
	}
	return -1
}

// EvalPredicate evaluates a predicate against a state. Unknown factions make
// a condition false (events were validated at write time).
func EvalPredicate(p Predicate, s State) bool {
	logic := p.Logic
	if logic == "" {
		logic = "AND"
	}
	result := logic == "AND"
	for _, c := range p.Conditions {
		var v int64
		if c.Field == "tick" {
			v = s.Tick
		} else if c.Field == "relationship" {
			found := false
			for _, r := range s.Relationships {
				if r.SourceFactionID == c.FactionID && r.TargetFactionID == c.TargetFactionID {
					v, found = r.Score, true
					break
				}
			}
			if !found {
				v = 0
			}
		} else {
			idx := factionIndex(&s, c.FactionID)
			if idx < 0 {
				if logic == "AND" {
					return false
				}
				continue
			}
			switch c.Field {
			case "population":
				v = s.Factions[idx].Population
			case "food":
				v = s.Factions[idx].Food
			case "energy":
				v = s.Factions[idx].Energy
			case "materials":
				v = s.Factions[idx].Materials
			case "technology":
				v = s.Factions[idx].Technology
			case "stability":
				v = s.Factions[idx].Stability
			}
		}
		ok := cmpOp(c.Op, v, c.Value)
		if logic == "AND" && !ok {
			return false
		}
		if logic == "OR" && ok {
			result = true
		}
	}
	return result
}

// ApplyEffect applies one event effect to the state (clamped).
func ApplyEffect(s *State, e EventEffect) error {
	if e.Field == "relationship" {
		for i := range s.Relationships {
			r := &s.Relationships[i]
			if r.SourceFactionID == e.FactionID && r.TargetFactionID == e.TargetFactionID {
				r.Score = clamp(saturatingAdd(r.Score, e.Delta), -100, 100)
				r.Status = StatusForScore(r.Score)
				return nil
			}
		}
		// No existing relationship record: create one deterministically.
		score := clamp(e.Delta, -100, 100)
		s.Relationships = append(s.Relationships, Relationship{
			SourceFactionID: e.FactionID, TargetFactionID: e.TargetFactionID,
			Score: score, Status: StatusForScore(score),
		})
		return nil
	}
	idx := factionIndex(s, e.FactionID)
	if idx < 0 {
		return fmt.Errorf("effect references unknown faction %q", e.FactionID)
	}
	f := &s.Factions[idx]
	switch e.Field {
	case "food":
		f.Food = max64(0, saturatingAdd(f.Food, e.Delta))
	case "energy":
		f.Energy = max64(0, saturatingAdd(f.Energy, e.Delta))
	case "materials":
		f.Materials = max64(0, saturatingAdd(f.Materials, e.Delta))
	case "population":
		f.Population = max64(0, saturatingAdd(f.Population, e.Delta))
	case "technology":
		f.Technology = clamp(saturatingAdd(f.Technology, e.Delta), 0, 1000)
	case "stability":
		f.Stability = clamp(saturatingAdd(f.Stability, e.Delta), 0, 1000)
	default:
		return fmt.Errorf("invalid effect field %q", e.Field)
	}
	return nil
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// effectiveRules applies conditional rules whose predicates hold on the
// (post-scheduled-event) state. Rules apply in (priority, id) order.
func effectiveRules(base Rules, s State) Rules {
	eff := base
	crs := append([]ConditionalRule(nil), base.ConditionalRules...)
	sort.Slice(crs, func(i, j int) bool {
		if crs[i].Priority != crs[j].Priority {
			return crs[i].Priority < crs[j].Priority
		}
		return crs[i].ID < crs[j].ID
	})
	for _, cr := range crs {
		if !EvalPredicate(cr.Predicate, s) {
			continue
		}
		for _, e := range cr.Effects {
			switch e.Field {
			case "food_production_per_pop":
				eff.FoodProductionPerPop = saturatingAdd(eff.FoodProductionPerPop, e.Delta)
			case "food_consumption_per_pop":
				eff.FoodConsumptionPerPop = saturatingAdd(eff.FoodConsumptionPerPop, e.Delta)
			case "energy_production_per_pop":
				eff.EnergyProductionPerPop = saturatingAdd(eff.EnergyProductionPerPop, e.Delta)
			case "energy_consumption_per_pop":
				eff.EnergyConsumptionPerPop = saturatingAdd(eff.EnergyConsumptionPerPop, e.Delta)
			case "growth_bps":
				eff.GrowthBps = saturatingAdd(eff.GrowthBps, e.Delta)
			case "decline_bps":
				eff.DeclineBps = saturatingAdd(eff.DeclineBps, e.Delta)
			case "shortage_stability_penalty":
				eff.ShortageStabilityPenalty = saturatingAdd(eff.ShortageStabilityPenalty, e.Delta)
			case "stability_recovery":
				eff.StabilityRecovery = saturatingAdd(eff.StabilityRecovery, e.Delta)
			case "technology_growth":
				eff.TechnologyGrowth = saturatingAdd(eff.TechnologyGrowth, e.Delta)
			}
		}
	}
	// Effective rates must stay non-negative.
	eff.FoodProductionPerPop = max64(0, eff.FoodProductionPerPop)
	eff.FoodConsumptionPerPop = max64(0, eff.FoodConsumptionPerPop)
	eff.EnergyProductionPerPop = max64(0, eff.EnergyProductionPerPop)
	eff.EnergyConsumptionPerPop = max64(0, eff.EnergyConsumptionPerPop)
	eff.GrowthBps = max64(0, eff.GrowthBps)
	eff.DeclineBps = max64(0, eff.DeclineBps)
	eff.ShortageStabilityPenalty = max64(0, eff.ShortageStabilityPenalty)
	eff.StabilityRecovery = max64(0, eff.StabilityRecovery)
	if eff.MaterialsDivisor <= 0 {
		eff.MaterialsDivisor = base.MaterialsDivisor
	}
	return eff
}

// Step advances the state by exactly one tick following the specification
// order. executedNow lists event IDs that fired during this tick.
// alreadyExecuted prevents conditional one-time events from refiring.
func Step(prev State, rules Rules, events []Event, alreadyExecuted map[string]bool) (State, []string, error) {
	if err := ValidateRules(rules); err != nil {
		return State{}, nil, err
	}
	s := Clone(prev)
	newTick := prev.Tick + 1
	s.Tick = newTick

	// Partition enabled events deterministically.
	scheduled := []Event{}
	conditional := []Event{}
	for _, ev := range events {
		if !ev.Enabled {
			continue
		}
		if ev.Kind == EventScheduled {
			scheduled = append(scheduled, ev)
		} else if ev.Kind == EventConditional {
			conditional = append(conditional, ev)
		}
	}
	sortEvents(scheduled)
	sortEvents(conditional)

	var executed []string
	fired := map[string]bool{}
	for id := range alreadyExecuted {
		fired[id] = true
	}

	// 2. Scheduled events for this tick, stable order.
	for _, ev := range scheduled {
		if ev.Trigger.Tick != newTick {
			continue
		}
		if fired[ev.ID] {
			continue
		}
		for _, e := range ev.Effects {
			if err := ApplyEffect(&s, e); err != nil {
				return State{}, nil, err
			}
		}
		fired[ev.ID] = true
		executed = append(executed, ev.ID)
	}

	// Conditional rule modifiers for this tick.
	eff := effectiveRules(rules, s)

	// 3-5. Production, consumption, shortages, population, stability.
	// Production uses population at the beginning of the production phase.
	popAtProd := make([]int64, len(s.Factions))
	for i := range s.Factions {
		popAtProd[i] = s.Factions[i].Population
	}
	for i := range s.Factions {
		f := &s.Factions[i]
		pop := popAtProd[i]
		foodProd := saturatingMulBps(pop, eff.FoodProductionPerPop, f.ProductionModifierBps)
		foodCons := saturatingMulBps(pop, eff.FoodConsumptionPerPop, f.ConsumptionModifierBps)
		energyProd := saturatingMulBps(pop, eff.EnergyProductionPerPop, f.ProductionModifierBps)
		energyCons := saturatingMulBps(pop, eff.EnergyConsumptionPerPop, f.ConsumptionModifierBps)
		var materialsProd int64
		if eff.MaterialsDivisor > 0 {
			materialsProd = saturatingMulBps(pop/eff.MaterialsDivisor, 1, f.ProductionModifierBps)
		}
		foodAvail := saturatingAdd(f.Food, foodProd)
		energyAvail := saturatingAdd(f.Energy, energyProd)
		foodShort := foodAvail < foodCons
		energyShort := energyAvail < energyCons
		f.Food = max64(0, saturatingAdd(foodAvail, -foodCons))
		f.Energy = max64(0, saturatingAdd(energyAvail, -energyCons))
		f.Materials = max64(0, saturatingAdd(f.Materials, materialsProd))

		shortage := foodShort || energyShort
		if shortage {
			decline := saturatingMulBps(pop, eff.DeclineBps, 1)
			f.Population = max64(0, pop-decline)
			f.Stability = clamp(saturatingAdd(f.Stability, -eff.ShortageStabilityPenalty), 0, 1000)
		} else {
			growth := saturatingMulBps(pop, eff.GrowthBps, 1)
			f.Population = saturatingAdd(pop, growth)
			f.Stability = clamp(saturatingAdd(f.Stability, eff.StabilityRecovery), 0, 1000)
		}
		f.Technology = clamp(saturatingAdd(f.Technology, eff.TechnologyGrowth), 0, 1000)
	}

	// 8. Conditional events, evaluated once, no recursion.
	for _, ev := range conditional {
		if fired[ev.ID] {
			continue
		}
		if !EvalPredicate(ev.Trigger.Predicate, s) {
			continue
		}
		for _, e := range ev.Effects {
			if err := ApplyEffect(&s, e); err != nil {
				return State{}, nil, err
			}
		}
		fired[ev.ID] = true
		executed = append(executed, ev.ID)
	}

	SortState(&s)
	if err := ValidateState(s); err != nil {
		return State{}, nil, err
	}
	return s, executed, nil
}

func sortEvents(evs []Event) {
	sort.Slice(evs, func(i, j int) bool {
		if evs[i].Priority != evs[j].Priority {
			return evs[i].Priority < evs[j].Priority
		}
		return evs[i].ID < evs[j].ID
	})
}

// Simulate advances a state by n ticks purely (used for replay/tests).
// alreadyExecuted is updated in place.
func Simulate(initial State, rules Rules, events []Event, n int64, alreadyExecuted map[string]bool) (State, error) {
	s := initial
	if alreadyExecuted == nil {
		alreadyExecuted = map[string]bool{}
	}
	for i := int64(0); i < n; i++ {
		next, executed, err := Step(s, rules, events, alreadyExecuted)
		if err != nil {
			return State{}, err
		}
		for _, id := range executed {
			alreadyExecuted[id] = true
		}
		s = next
	}
	return s, nil
}
