package engine

import (
	"cmp"
	"fmt"
	"math"
	"math/big"
	"slices"

	"chronos/backend/internal/domain"
)

// StepResult encapsulates the deterministic output of advancing a world state by one tick.
type StepResult struct {
	State          domain.CanonicalWorldState
	CanonicalBytes []byte
	StateHash      string
	Executions     []domain.EventExecutionRecord
}

// StepTick executes a single discrete tick in the exact 8-step simulation order defined by Section 8.2:
//  1. Load/normalize previous committed state and advance tick counter.
//  2. Apply scheduled events for this tick in stable identifier order.
//  3. Calculate resource production using population at beginning of production phase.
//  4. Calculate resource consumption using population at beginning of production phase.
//  5. Detect shortages (available food or energy < consumption requirement) and clamp resources >= 0.
//  6. Apply population growth (no shortage) or decline (shortage), clamped >= 0.
//  7. Update stability (+recovery or -penalty), clamped to [0, 1000].
//  8. Evaluate conditional events once against post-stability state (non-recursively) in stable ID order.
func StepTick(prev domain.CanonicalWorldState, rules domain.RuleSet, events []domain.TimelineEvent) (StepResult, error) {
	state := NormalizeWorldState(prev)
	state.Tick = SafeAdd(state.Tick, 1)
	currentTick := state.Tick

	executedSet := make(map[string]bool, len(state.ExecutedEventIDs))
	for _, id := range state.ExecutedEventIDs {
		executedSet[id] = true
	}

	var executions []domain.EventExecutionRecord

	// Step 2: Apply scheduled events for currentTick in stable identifier order.
	var scheduled []domain.TimelineEvent
	for _, ev := range events {
		if ev.EventType == "scheduled" && ev.Status != "cancelled" && ev.Trigger.TargetTick == currentTick {
			if !executedSet[ev.ID] {
				scheduled = append(scheduled, ev)
			}
		}
	}
	slices.SortFunc(scheduled, func(a, b domain.TimelineEvent) int {
		return cmp.Compare(a.ID, b.ID)
	})
	for _, ev := range scheduled {
		appliedEffects := applyEventEffects(&state, ev, currentTick)
		executedSet[ev.ID] = true
		state.ExecutedEventIDs = append(state.ExecutedEventIDs, ev.ID)
		executions = append(executions, domain.EventExecutionRecord{
			EventID:      ev.ID,
			EventName:    ev.Name,
			EventType:    ev.EventType,
			ExecutedTick: currentTick,
			Effects:      appliedEffects,
		})
	}

	// Sort conditional rules deterministically by (Priority ASC, ID ASC).
	sortedRules := make([]domain.ConditionalRule, 0, len(rules.ConditionalRules))
	for _, cr := range rules.ConditionalRules {
		if cr.Enabled {
			sortedRules = append(sortedRules, cr)
		}
	}
	slices.SortFunc(sortedRules, func(a, b domain.ConditionalRule) int {
		if c := cmp.Compare(a.Priority, b.Priority); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})

	// Pre-production snapshot for rule evaluation and beginning-of-production-phase population.
	preProdWorld := NormalizeWorldState(state)
	basePopByIndex := make([]int64, len(state.Factions))
	for i := range state.Factions {
		basePopByIndex[i] = state.Factions[i].Population
	}

	// Steps 3, 4, 5, 6, 7 across factions in stable canonical ID order.
	for i := range state.Factions {
		f := &state.Factions[i]
		basePop := basePopByIndex[i]

		effRules := computeEffectiveRulesForFaction(rules.BaseRules, sortedRules, preProdWorld, &preProdWorld.Factions[i])

		// Step 3: Calculate resource production using basePop.
		techProdBonus := MulDivFloor(f.Technology, effRules.TechProductionModifierBps, 1)
		foodProdMult := ClampInt64(SafeAdd(SafeAdd(10000, f.ProductionModifiers.FoodBps), techProdBonus), 0, 1_000_000)
		energyProdMult := ClampInt64(SafeAdd(SafeAdd(10000, f.ProductionModifiers.EnergyBps), techProdBonus), 0, 1_000_000)
		matProdMult := ClampInt64(SafeAdd(SafeAdd(10000, f.ProductionModifiers.MaterialsBps), techProdBonus), 0, 1_000_000)

		foodProduced := Mul3DivFloor(basePop, effRules.FoodProductionBps, foodProdMult, 100_000_000)
		energyProduced := Mul3DivFloor(basePop, effRules.EnergyProductionBps, energyProdMult, 100_000_000)
		matProduced := Mul3DivFloor(basePop, effRules.MaterialsProductionBps, matProdMult, 100_000_000)

		// Step 4: Calculate resource consumption using basePop.
		techConsReduction := MulDivFloor(f.Technology, effRules.TechConsumptionReductionBps, 1)
		foodConsMult := ClampInt64(SafeSub(SafeAdd(10000, f.ConsumptionModifiers.FoodBps), techConsReduction), 0, 1_000_000)
		energyConsMult := ClampInt64(SafeSub(SafeAdd(10000, f.ConsumptionModifiers.EnergyBps), techConsReduction), 0, 1_000_000)
		matConsMult := ClampInt64(SafeSub(SafeAdd(10000, f.ConsumptionModifiers.MaterialsBps), techConsReduction), 0, 1_000_000)

		foodRequired := Mul3DivFloor(basePop, effRules.FoodConsumptionBps, foodConsMult, 100_000_000)
		energyRequired := Mul3DivFloor(basePop, effRules.EnergyConsumptionBps, energyConsMult, 100_000_000)
		matRequired := Mul3DivFloor(basePop, effRules.MaterialsConsumptionBps, matConsMult, 100_000_000)

		// Step 5: Detect shortages (food or energy) using arbitrary-precision totals so production
		// is never lost to int64 saturation before deducting same-tick consumption, and clamp >= 0.
		var hasFoodShortage, hasEnergyShortage bool
		f.Food, hasFoodShortage = produceAndConsume(f.Food, foodProduced, foodRequired)
		f.Energy, hasEnergyShortage = produceAndConsume(f.Energy, energyProduced, energyRequired)
		f.Materials, _ = produceAndConsume(f.Materials, matProduced, matRequired)
		hasShortage := hasFoodShortage || hasEnergyShortage
		f.Shortage = hasShortage

		// Step 6: Apply population changes and clamp >= 0.
		if !hasShortage {
			growth := MulDivFloor(f.Population, effRules.PopulationGrowthBps, 10000)
			f.Population = ClampInt64(SafeAdd(f.Population, growth), 0, math.MaxInt64)
		} else {
			decline := MulDivFloor(f.Population, effRules.ShortagePopulationDeclineBps, 10000)
			f.Population = ClampInt64(SafeSub(f.Population, decline), 0, math.MaxInt64)
		}

		// Step 7: Update stability and clamp to [0, 1000].
		if !hasShortage {
			f.Stability = ClampInt64(SafeAdd(f.Stability, effRules.NormalStabilityRecovery), 0, 1000)
		} else {
			f.Stability = ClampInt64(SafeSub(f.Stability, effRules.ShortageStabilityPenalty), 0, 1000)
		}
	}

	// Step 8: Evaluate conditional events ONCE against post-stability state (never recursively).
	postStabilitySnapshot := NormalizeWorldState(state)
	var eligibleConditional []domain.TimelineEvent
	for _, ev := range events {
		if ev.EventType != "conditional" || ev.Status == "cancelled" || ev.Trigger.Condition == nil {
			continue
		}
		if currentTick < ev.Trigger.MinTick {
			continue
		}
		// One-time conditional events (or already executed status) must never re-fire.
		if ev.Trigger.OneTime && executedSet[ev.ID] {
			continue
		}
		if ev.Status == "executed" && ev.Trigger.OneTime {
			continue
		}
		eligibleConditional = append(eligibleConditional, ev)
	}
	slices.SortFunc(eligibleConditional, func(a, b domain.TimelineEvent) int {
		return cmp.Compare(a.ID, b.ID)
	})

	var triggeredConditional []domain.TimelineEvent
	for _, ev := range eligibleConditional {
		if EvalCondition(*ev.Trigger.Condition, EvalContext{World: postStabilitySnapshot}) {
			triggeredConditional = append(triggeredConditional, ev)
		}
	}
	for _, ev := range triggeredConditional {
		appliedEffects := applyEventEffects(&state, ev, currentTick)
		executedSet[ev.ID] = true
		state.ExecutedEventIDs = append(state.ExecutedEventIDs, ev.ID)
		executions = append(executions, domain.EventExecutionRecord{
			EventID:      ev.ID,
			EventName:    ev.Name,
			EventType:    ev.EventType,
			ExecutedTick: currentTick,
			Effects:      appliedEffects,
		})
	}

	state = NormalizeWorldState(state)
	canonicalBytes, stateHash, err := SerializeCanonical(state)
	if err != nil {
		return StepResult{}, fmt.Errorf("serialize canonical state at tick %d: %w", currentTick, err)
	}

	return StepResult{
		State:          state,
		CanonicalBytes: canonicalBytes,
		StateHash:      stateHash,
		Executions:     executions,
	}, nil
}

func computeEffectiveRulesForFaction(
	base domain.BaseRules,
	sortedRules []domain.ConditionalRule,
	world domain.CanonicalWorldState,
	faction *domain.CanonicalFaction,
) domain.BaseRules {
	eff := base
	ctx := EvalContext{
		World:          world,
		CurrentFaction: faction,
	}
	for _, cr := range sortedRules {
		if !EvalCondition(cr.Condition, ctx) {
			continue
		}
		for _, act := range cr.Actions {
			applyRuleAction(&eff, act)
		}
	}
	return eff
}

func applyRuleAction(b *domain.BaseRules, act domain.RuleModifierAction) {
	bounds, ok := validRuleParameters[act.Parameter]
	if !ok {
		return
	}
	update := func(cur int64) int64 {
		if act.Operation == "set" {
			return ClampInt64(act.Value, bounds.min, bounds.max)
		}
		return ClampInt64(SafeAdd(cur, act.Value), bounds.min, bounds.max)
	}

	switch act.Parameter {
	case "food_production_bps":
		b.FoodProductionBps = update(b.FoodProductionBps)
	case "food_consumption_bps":
		b.FoodConsumptionBps = update(b.FoodConsumptionBps)
	case "energy_production_bps":
		b.EnergyProductionBps = update(b.EnergyProductionBps)
	case "energy_consumption_bps":
		b.EnergyConsumptionBps = update(b.EnergyConsumptionBps)
	case "materials_production_bps":
		b.MaterialsProductionBps = update(b.MaterialsProductionBps)
	case "materials_consumption_bps":
		b.MaterialsConsumptionBps = update(b.MaterialsConsumptionBps)
	case "population_growth_bps":
		b.PopulationGrowthBps = update(b.PopulationGrowthBps)
	case "shortage_population_decline_bps":
		b.ShortagePopulationDeclineBps = update(b.ShortagePopulationDeclineBps)
	case "shortage_stability_penalty":
		b.ShortageStabilityPenalty = update(b.ShortageStabilityPenalty)
	case "normal_stability_recovery":
		b.NormalStabilityRecovery = update(b.NormalStabilityRecovery)
	case "tech_production_modifier_bps":
		b.TechProductionModifierBps = update(b.TechProductionModifierBps)
	case "tech_consumption_reduction_bps":
		b.TechConsumptionReductionBps = update(b.TechConsumptionReductionBps)
	}
}

func applyEventEffects(state *domain.CanonicalWorldState, ev domain.TimelineEvent, tick int64) []domain.EventEffect {
	applied := make([]domain.EventEffect, 0, len(ev.Effects))
	for idx, eff := range ev.Effects {
		actualDelta := eff.Delta
		if eff.RandomVariance > 0 {
			salt := fmt.Sprintf("%s:%d", ev.ID, idx)
			jitter := DeterministicJitter(state.Seed, tick, salt, eff.RandomVariance)
			actualDelta = SafeAdd(actualDelta, jitter)
		}

		resolvedEffect := eff
		resolvedEffect.Delta = actualDelta
		resolvedEffect.RandomVariance = 0
		applied = append(applied, resolvedEffect)

		if eff.Type == "relationship_delta" {
			found := false
			for i := range state.Relationships {
				r := &state.Relationships[i]
				if r.SourceFactionID == eff.SourceFactionID && r.TargetFactionID == eff.TargetFactionID {
					r.Score = ClampInt64(SafeAdd(r.Score, actualDelta), -100, 100)
					r.Status = DeriveRelationshipStatus(r.Score)
					found = true
					break
				}
			}
			if !found && eff.SourceFactionID != eff.TargetFactionID {
				// Create relationship entry if both factions exist.
				srcOK, dstOK := false, false
				for _, f := range state.Factions {
					if f.ID == eff.SourceFactionID {
						srcOK = true
					}
					if f.ID == eff.TargetFactionID {
						dstOK = true
					}
				}
				if srcOK && dstOK {
					score := ClampInt64(actualDelta, -100, 100)
					state.Relationships = append(state.Relationships, domain.RelationshipState{
						SourceFactionID: eff.SourceFactionID,
						TargetFactionID: eff.TargetFactionID,
						Score:           score,
						Status:          DeriveRelationshipStatus(score),
					})
				}
			}
			continue
		}

		for i := range state.Factions {
			f := &state.Factions[i]
			if eff.TargetFactionID != "*" && f.ID != eff.TargetFactionID {
				continue
			}
			switch eff.Type {
			case "food_delta":
				f.Food = ClampInt64(SafeAdd(f.Food, actualDelta), 0, math.MaxInt64)
			case "energy_delta":
				f.Energy = ClampInt64(SafeAdd(f.Energy, actualDelta), 0, math.MaxInt64)
			case "materials_delta":
				f.Materials = ClampInt64(SafeAdd(f.Materials, actualDelta), 0, math.MaxInt64)
			case "population_delta":
				f.Population = ClampInt64(SafeAdd(f.Population, actualDelta), 0, math.MaxInt64)
			case "technology_delta":
				f.Technology = ClampInt64(SafeAdd(f.Technology, actualDelta), 0, 1000)
			case "stability_delta":
				f.Stability = ClampInt64(SafeAdd(f.Stability, actualDelta), 0, 1000)
			}
		}
	}
	return applied
}

func produceAndConsume(initial, produced, required int64) (remaining int64, shortage bool) {
	avail := new(big.Int).Add(big.NewInt(initial), big.NewInt(produced))
	req := big.NewInt(required)
	if avail.Cmp(req) < 0 {
		return 0, true
	}
	rem := new(big.Int).Sub(avail, req)
	if rem.Sign() <= 0 {
		return 0, false
	}
	if rem.Cmp(bigMaxInt64) > 0 {
		return math.MaxInt64, false
	}
	return rem.Int64(), false
}
