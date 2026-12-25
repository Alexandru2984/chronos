package sim

import (
	"fmt"
	"sort"
)

func CloneState(s State) State {
	out := State{
		Tick:               s.Tick,
		Seed:               s.Seed,
		RNGState:           s.RNGState,
		Config:             s.Config,
		Factions:           make([]Faction, len(s.Factions)),
		Relationships:      make([]Relationship, len(s.Relationships)),
		Rules:              make([]Rule, len(s.Rules)),
		ScheduledEvents:    make([]ScheduledEvent, len(s.ScheduledEvents)),
		ConditionalEvents:  make([]ConditionalEvent, len(s.ConditionalEvents)),
		FiredOneTimeEvents: make([]string, len(s.FiredOneTimeEvents)),
	}
	copy(out.Factions, s.Factions)
	copy(out.Relationships, s.Relationships)
	for i := range s.Rules {
		out.Rules[i] = s.Rules[i]
		if s.Rules[i].Condition != nil {
			c := cloneCondition(*s.Rules[i].Condition)
			out.Rules[i].Condition = &c
		}
	}
	for i := range s.ScheduledEvents {
		out.ScheduledEvents[i] = s.ScheduledEvents[i]
		if s.ScheduledEvents[i].ExecutionTick != nil {
			t := *s.ScheduledEvents[i].ExecutionTick
			out.ScheduledEvents[i].ExecutionTick = &t
		}
		if len(s.ScheduledEvents[i].Effects.RelationshipChanges) > 0 {
			rc := make([]RelationshipEffect, len(s.ScheduledEvents[i].Effects.RelationshipChanges))
			copy(rc, s.ScheduledEvents[i].Effects.RelationshipChanges)
			out.ScheduledEvents[i].Effects.RelationshipChanges = rc
		}
	}
	for i := range s.ConditionalEvents {
		out.ConditionalEvents[i] = s.ConditionalEvents[i]
		out.ConditionalEvents[i].Condition = cloneCondition(s.ConditionalEvents[i].Condition)
		if s.ConditionalEvents[i].ExecutionTick != nil {
			t := *s.ConditionalEvents[i].ExecutionTick
			out.ConditionalEvents[i].ExecutionTick = &t
		}
		if len(s.ConditionalEvents[i].Effects.RelationshipChanges) > 0 {
			rc := make([]RelationshipEffect, len(s.ConditionalEvents[i].Effects.RelationshipChanges))
			copy(rc, s.ConditionalEvents[i].Effects.RelationshipChanges)
			out.ConditionalEvents[i].Effects.RelationshipChanges = rc
		}
	}
	copy(out.FiredOneTimeEvents, s.FiredOneTimeEvents)
	return out
}

func cloneCondition(c Condition) Condition {
	out := c
	if len(c.Children) > 0 {
		out.Children = make([]Condition, len(c.Children))
		for i := range c.Children {
			out.Children[i] = cloneCondition(c.Children[i])
		}
	}
	return out
}

func SortStateDeterministically(s *State) {
	sort.Slice(s.Factions, func(i, j int) bool {
		return s.Factions[i].StableKey < s.Factions[j].StableKey
	})
	sort.Slice(s.Relationships, func(i, j int) bool {
		if s.Relationships[i].SourceFactionKey != s.Relationships[j].SourceFactionKey {
			return s.Relationships[i].SourceFactionKey < s.Relationships[j].SourceFactionKey
		}
		return s.Relationships[i].TargetFactionKey < s.Relationships[j].TargetFactionKey
	})
	sort.Slice(s.Rules, func(i, j int) bool {
		if s.Rules[i].Priority != s.Rules[j].Priority {
			return s.Rules[i].Priority < s.Rules[j].Priority
		}
		return s.Rules[i].StableKey < s.Rules[j].StableKey
	})
	sort.Slice(s.ScheduledEvents, func(i, j int) bool {
		if s.ScheduledEvents[i].TriggerTick != s.ScheduledEvents[j].TriggerTick {
			return s.ScheduledEvents[i].TriggerTick < s.ScheduledEvents[j].TriggerTick
		}
		return s.ScheduledEvents[i].StableKey < s.ScheduledEvents[j].StableKey
	})
	sort.Slice(s.ConditionalEvents, func(i, j int) bool {
		return s.ConditionalEvents[i].StableKey < s.ConditionalEvents[j].StableKey
	})
	sort.Strings(s.FiredOneTimeEvents)
}

// Step advances the simulation by exactly one discrete tick in deterministic order:
// 1. Start from previous committed state (cloned & sorted deterministically).
// 2. Apply scheduled events for the new tick in stable identifier order.
// 3. Evaluate rules per faction and compute production using pre-production population.
// 4. Compute consumption using pre-production population.
// 5. Detect shortages and subtract consumption (clamping resources >= 0).
// 6. Apply population growth or shortage decline (clamping >= 0).
// 7. Update stability (clamping [0, 1000]) and rule tech deltas.
// 8. Evaluate conditional events once against post-stability state (non-recursive).
// 9. Compute deterministic state hash and summary.
func Step(prev State) (TickResult, error) {
	if err := ValidateConfig(prev.Config); err != nil {
		return TickResult{}, fmt.Errorf("invalid config: %w", err)
	}

	next := CloneState(prev)
	nextTick, err := SafeAdd(prev.Tick, 1)
	if err != nil {
		return TickResult{}, err
	}
	next.Tick = nextTick
	if next.RNGState == 0 {
		next.RNGState = InitRNG(next.Seed)
	}
	SortStateDeterministically(&next)

	firedSet := make(map[string]bool, len(next.FiredOneTimeEvents))
	for _, k := range next.FiredOneTimeEvents {
		firedSet[k] = true
	}

	executions := make([]ExecutionRecord, 0)

	// Step 2: Apply scheduled events for nextTick in stable_key order.
	// Re-sort by StableKey specifically for deterministic execution order on the same tick.
	schedIdx := make([]int, 0)
	for i := range next.ScheduledEvents {
		ev := &next.ScheduledEvents[i]
		if !ev.Cancelled && !ev.Executed && ev.TriggerTick == nextTick {
			schedIdx = append(schedIdx, i)
		}
	}
	sort.Slice(schedIdx, func(a, b int) bool {
		return next.ScheduledEvents[schedIdx[a]].StableKey < next.ScheduledEvents[schedIdx[b]].StableKey
	})
	for _, idx := range schedIdx {
		ev := &next.ScheduledEvents[idx]
		if err := applyEventEffects(&next, ev.Effects); err != nil {
			return TickResult{}, fmt.Errorf("apply scheduled event %s: %w", ev.StableKey, err)
		}
		ev.Executed = true
		t := nextTick
		ev.ExecutionTick = &t
		executions = append(executions, ExecutionRecord{
			EventKind:      "scheduled",
			EventStableKey: ev.StableKey,
			EventName:      ev.Name,
			ExecutionTick:  nextTick,
			AppliedEffects: ev.Effects,
		})
	}

	// Capture population at the beginning of the production phase.
	prodPop := make([]int64, len(next.Factions))
	for i := range next.Factions {
		prodPop[i] = next.Factions[i].Population
	}

	// Snapshot pre-production state for deterministic rule condition evaluation across factions.
	ruleEvalState := CloneState(next)
	shortageCount := 0

	// Steps 3-7: Production, consumption, shortages, population, stability per faction.
	for i := range next.Factions {
		f := &next.Factions[i]
		pPop := prodPop[i]

		effCfg, techDelta, err := resolveEffectiveConfig(next.Config, next.Rules, ruleEvalState, &ruleEvalState.Factions[i])
		if err != nil {
			return TickResult{}, fmt.Errorf("evaluate rules for faction %s: %w", f.StableKey, err)
		}

		// Tech multiplier in basis points: 10000 + technology * effCfg.TechModifierBP
		techBonusBP, err := SafeMul(f.Technology, effCfg.TechModifierBP)
		if err != nil {
			return TickResult{}, err
		}
		techScaleBP, err := SafeAdd(DefaultModifierBP, techBonusBP)
		if err != nil {
			return TickResult{}, err
		}
		if techScaleBP < 0 {
			techScaleBP = 0
		}

		// Food production
		baseFoodProd, err := SafeMul(pPop, effCfg.FoodProdPerPop)
		if err != nil {
			return TickResult{}, err
		}
		foodProd, err := scaleByBP(baseFoodProd, f.ProductionModifiers.FoodBP, techScaleBP)
		if err != nil {
			return TickResult{}, err
		}

		// Energy production
		baseEnergyProd, err := SafeMul(pPop, effCfg.EnergyProdPerPop)
		if err != nil {
			return TickResult{}, err
		}
		energyProd, err := scaleByBP(baseEnergyProd, f.ProductionModifiers.EnergyBP, techScaleBP)
		if err != nil {
			return TickResult{}, err
		}

		// Materials production: floor(pPop * MaterialsProdBP / 10000), scaled by modifiers
		baseMatProd, err := MulDivFloor(pPop, effCfg.MaterialsProdBP, DefaultModifierBP)
		if err != nil {
			return TickResult{}, err
		}
		matProd, err := scaleByBP(baseMatProd, f.ProductionModifiers.MaterialsBP, techScaleBP)
		if err != nil {
			return TickResult{}, err
		}

		f.Food, err = SafeAdd(f.Food, foodProd)
		if err != nil {
			return TickResult{}, err
		}
		f.Energy, err = SafeAdd(f.Energy, energyProd)
		if err != nil {
			return TickResult{}, err
		}
		f.Materials, err = SafeAdd(f.Materials, matProd)
		if err != nil {
			return TickResult{}, err
		}

		// Step 4: Consumption using population at beginning of production phase
		baseFoodCons, err := SafeMul(pPop, effCfg.FoodConsPerPop)
		if err != nil {
			return TickResult{}, err
		}
		foodCons, err := MulDivFloor(baseFoodCons, f.ConsumptionModifiers.FoodBP, DefaultModifierBP)
		if err != nil {
			return TickResult{}, err
		}

		baseEnergyCons, err := SafeMul(pPop, effCfg.EnergyConsPerPop)
		if err != nil {
			return TickResult{}, err
		}
		energyCons, err := MulDivFloor(baseEnergyCons, f.ConsumptionModifiers.EnergyBP, DefaultModifierBP)
		if err != nil {
			return TickResult{}, err
		}

		// Step 5: Detect shortages and consume
		foodShortage := f.Food < foodCons
		energyShortage := f.Energy < energyCons
		hasShortage := foodShortage || energyShortage
		if hasShortage {
			shortageCount++
		}

		if foodShortage {
			f.Food = 0
		} else {
			f.Food -= foodCons
		}
		if energyShortage {
			f.Energy = 0
		} else {
			f.Energy -= energyCons
		}

		// Step 6: Population changes
		if !hasShortage {
			growth, err := MulDivFloor(f.Population, effCfg.PopGrowthBP, DefaultModifierBP)
			if err != nil {
				return TickResult{}, err
			}
			f.Population, err = SafeAdd(f.Population, growth)
			if err != nil {
				return TickResult{}, err
			}
		} else {
			decline, err := MulDivFloor(f.Population, effCfg.PopDeclineBP, DefaultModifierBP)
			if err != nil {
				return TickResult{}, err
			}
			if decline >= f.Population {
				f.Population = 0
			} else {
				f.Population -= decline
			}
		}

		// Step 7: Stability updates & rule tech deltas
		if hasShortage {
			f.Stability, err = AddClampRange(f.Stability, -effCfg.ShortageStabilityPenalty, MinStability, MaxStability)
			if err != nil {
				return TickResult{}, err
			}
		} else {
			f.Stability, err = AddClampRange(f.Stability, effCfg.NormalStabilityRecovery, MinStability, MaxStability)
			if err != nil {
				return TickResult{}, err
			}
		}
		if techDelta != 0 {
			f.Technology, err = AddClampRange(f.Technology, techDelta, MinTechnology, MaxTechnology)
			if err != nil {
				return TickResult{}, err
			}
		}
	}

	// Advance deterministic PRNG once per tick
	next.RNGState = NextRNG(next.RNGState)

	// Step 8: Evaluate conditional events once against post-stability state (non-recursive).
	condSnapshot := CloneState(next)
	toTrigger := make([]int, 0)
	for i := range next.ConditionalEvents {
		ev := &next.ConditionalEvents[i]
		if ev.Cancelled {
			continue
		}
		if ev.OneTime && (ev.Executed || firedSet[ev.StableKey]) {
			continue
		}
		matched, err := EvaluateCondition(&ev.Condition, condSnapshot, nil)
		if err != nil {
			return TickResult{}, fmt.Errorf("evaluate conditional event %s: %w", ev.StableKey, err)
		}
		if matched {
			toTrigger = append(toTrigger, i)
		}
	}
	for _, idx := range toTrigger {
		ev := &next.ConditionalEvents[idx]
		if err := applyEventEffects(&next, ev.Effects); err != nil {
			return TickResult{}, fmt.Errorf("apply conditional event %s: %w", ev.StableKey, err)
		}
		ev.Executed = true
		t := nextTick
		ev.ExecutionTick = &t
		if ev.OneTime && !firedSet[ev.StableKey] {
			firedSet[ev.StableKey] = true
			next.FiredOneTimeEvents = append(next.FiredOneTimeEvents, ev.StableKey)
		}
		executions = append(executions, ExecutionRecord{
			EventKind:      "conditional",
			EventStableKey: ev.StableKey,
			EventName:      ev.Name,
			ExecutionTick:  nextTick,
			AppliedEffects: ev.Effects,
		})
	}

	SortStateDeterministically(&next)
	stateHash, err := ComputeStateHash(next)
	if err != nil {
		return TickResult{}, fmt.Errorf("compute state hash: %w", err)
	}

	return TickResult{
		State:      next,
		StateHash:  stateHash,
		Summary:    ComputeSummary(next, shortageCount),
		Executions: executions,
	}, nil
}

func Run(initial State, ticks int64) ([]TickResult, error) {
	if ticks < 0 {
		return nil, fmt.Errorf("ticks must be >= 0")
	}
	results := make([]TickResult, 0, ticks)
	cur := CloneState(initial)
	for i := int64(0); i < ticks; i++ {
		res, err := Step(cur)
		if err != nil {
			return nil, fmt.Errorf("tick %d: %w", cur.Tick+1, err)
		}
		results = append(results, res)
		cur = res.State
	}
	return results, nil
}

func scaleByBP(base, factionBP, techScaleBP int64) (int64, error) {
	if base == 0 || factionBP == 0 || techScaleBP == 0 {
		return 0, nil
	}
	if factionBP == DefaultModifierBP && techScaleBP == DefaultModifierBP {
		return base, nil
	}
	step1, err := MulDivFloor(base, factionBP, DefaultModifierBP)
	if err != nil {
		return 0, err
	}
	return MulDivFloor(step1, techScaleBP, DefaultModifierBP)
}

func resolveEffectiveConfig(base Config, rules []Rule, evalState State, faction *Faction) (Config, int64, error) {
	eff := base
	var techDelta int64
	for i := range rules {
		r := &rules[i]
		if !r.Enabled {
			continue
		}
		ok, err := EvaluateCondition(r.Condition, evalState, faction)
		if err != nil {
			return Config{}, 0, err
		}
		if !ok {
			continue
		}
		e := r.Effects
		eff.FoodProdPerPop = clampNonNegAdd(eff.FoodProdPerPop, e.FoodProdPerPopDelta, 10000)
		eff.FoodConsPerPop = clampNonNegAdd(eff.FoodConsPerPop, e.FoodConsPerPopDelta, 10000)
		eff.EnergyProdPerPop = clampNonNegAdd(eff.EnergyProdPerPop, e.EnergyProdPerPopDelta, 10000)
		eff.EnergyConsPerPop = clampNonNegAdd(eff.EnergyConsPerPop, e.EnergyConsPerPopDelta, 10000)
		eff.MaterialsProdBP = clampNonNegAdd(eff.MaterialsProdBP, e.MaterialsProdBPDelta, MaxModifierBP)
		eff.PopGrowthBP = clampNonNegAdd(eff.PopGrowthBP, e.PopGrowthBPDelta, 100000)
		eff.PopDeclineBP = clampNonNegAdd(eff.PopDeclineBP, e.PopDeclineBPDelta, 10000)
		eff.ShortageStabilityPenalty = clampNonNegAdd(eff.ShortageStabilityPenalty, e.ShortageStabilityPenaltyDelta, 1000)
		eff.NormalStabilityRecovery = clampNonNegAdd(eff.NormalStabilityRecovery, e.NormalStabilityRecoveryDelta, 1000)
		eff.TechModifierBP = clampNonNegAdd(eff.TechModifierBP, e.TechModifierBPDelta, 10000)
		techDelta += e.TechDelta
	}
	return eff, techDelta, nil
}

func clampNonNegAdd(base, delta, maxVal int64) int64 {
	v, err := AddClampRange(base, delta, 0, maxVal)
	if err != nil {
		return maxVal
	}
	return v
}

func applyEventEffects(s *State, e EventEffects) error {
	for i := range s.Factions {
		f := &s.Factions[i]
		if e.TargetFactionKey != "" && e.TargetFactionKey != "*" && f.StableKey != e.TargetFactionKey {
			continue
		}
		var err error
		if e.PopulationDelta != 0 {
			f.Population, err = AddClampZero(f.Population, e.PopulationDelta)
			if err != nil {
				return err
			}
		}
		if e.FoodDelta != 0 {
			f.Food, err = AddClampZero(f.Food, e.FoodDelta)
			if err != nil {
				return err
			}
		}
		if e.EnergyDelta != 0 {
			f.Energy, err = AddClampZero(f.Energy, e.EnergyDelta)
			if err != nil {
				return err
			}
		}
		if e.MaterialsDelta != 0 {
			f.Materials, err = AddClampZero(f.Materials, e.MaterialsDelta)
			if err != nil {
				return err
			}
		}
		if e.TechnologyDelta != 0 {
			f.Technology, err = AddClampRange(f.Technology, e.TechnologyDelta, MinTechnology, MaxTechnology)
			if err != nil {
				return err
			}
		}
		if e.StabilityDelta != 0 {
			f.Stability, err = AddClampRange(f.Stability, e.StabilityDelta, MinStability, MaxStability)
			if err != nil {
				return err
			}
		}
	}

	for _, rc := range e.RelationshipChanges {
		found := false
		for i := range s.Relationships {
			r := &s.Relationships[i]
			if r.SourceFactionKey == rc.SourceFactionKey && r.TargetFactionKey == rc.TargetFactionKey {
				newScore, err := AddClampRange(r.Score, rc.ScoreDelta, MinRelScore, MaxRelScore)
				if err != nil {
					return err
				}
				r.Score = newScore
				if rc.NewStatus != "" {
					r.Status = rc.NewStatus
				} else {
					r.Status = DeriveRelationshipStatus(newScore)
				}
				found = true
				break
			}
		}
		if !found {
			score := ClampInt64(rc.ScoreDelta, MinRelScore, MaxRelScore)
			status := rc.NewStatus
			if status == "" {
				status = DeriveRelationshipStatus(score)
			}
			s.Relationships = append(s.Relationships, Relationship{
				SourceFactionKey: rc.SourceFactionKey,
				TargetFactionKey: rc.TargetFactionKey,
				Score:            score,
				Status:           status,
			})
		}
	}
	return nil
}
