package engine

import (
	"fmt"
	"sort"

	"github.com/chronos/backend/internal/domain"
)

type ExecutedEventRecord struct {
	EventID        string
	EventKey       string
	EventName      string
	EventType      string
	Tick           int64
	EffectsApplied []domain.EventEffect
	OneTime        bool
}

type TickInput struct {
	PreviousState domain.SimulationState
	Config        domain.RuleConfig
	Rules         []domain.SimulationRule
	Events        []domain.TimelineEvent
}

type TickOutput struct {
	State          domain.SimulationState
	StateHash      string
	CanonicalBytes []byte
	Summary        domain.SnapshotSummary
	ExecutedEvents []ExecutedEventRecord
	ShortageByKey  map[string]bool
}

// ExecuteTick performs one deterministic simulation tick strictly following
// Section 8.2 execution order:
//  1. Load previous committed state (cloned & normalized).
//  2. Apply scheduled events in stable identifier order.
//  3. Calculate resource production (using population at start of production phase).
//  4. Calculate resource consumption (using population at start of production phase).
//  5. Detect shortages and subtract consumption without going negative.
//  6. Apply population changes.
//  7. Update stability (and deterministic rule tech modifiers).
//  8. Evaluate conditional events once against post-stability state (no recursion).
//  9. Compute canonical state, SHA-256 hash, and summary metrics.
func ExecuteTick(in TickInput) (TickOutput, error) {
	if err := ValidateRuleConfig(in.Config); err != nil {
		return TickOutput{}, fmt.Errorf("invalid rule config: %w", err)
	}

	// Step 1: Clone and normalize previous committed state.
	state := NormalizeState(in.PreviousState)
	nextTick := state.Tick + 1
	state.Tick = nextTick

	rng := RestoreDeterministicRNG(state.RNGState)
	rng.AdvanceTick(nextTick)
	state.RNGState = rng.State()

	executedSet := make(map[string]bool, len(state.ExecutedEventKeys))
	for _, k := range state.ExecutedEventKeys {
		executedSet[k] = true
	}

	var executedRecords []ExecutedEventRecord

	// Step 2: Apply scheduled events in stable identifier (key) order.
	scheduled := make([]domain.TimelineEvent, 0)
	for _, ev := range in.Events {
		if ev.EventType != "scheduled" || ev.Status == "disabled" {
			continue
		}
		if ev.ScheduledTick == nil || *ev.ScheduledTick != nextTick {
			continue
		}
		if executedSet[ev.Key] {
			continue
		}
		scheduled = append(scheduled, ev)
	}
	sort.Slice(scheduled, func(i, j int) bool {
		return scheduled[i].Key < scheduled[j].Key
	})

	for _, ev := range scheduled {
		applyEventEffects(&state, ev.Effects)
		executedSet[ev.Key] = true
		state.ExecutedEventKeys = append(state.ExecutedEventKeys, ev.Key)
		executedRecords = append(executedRecords, ExecutedEventRecord{
			EventID:        ev.ID.String(),
			EventKey:       ev.Key,
			EventName:      ev.Name,
			EventType:      ev.EventType,
			Tick:           nextTick,
			EffectsApplied: ev.Effects,
			OneTime:        true,
		})
	}

	// Sort enabled declarative rules deterministically by (priority ASC, key ASC).
	activeRules := make([]domain.SimulationRule, 0, len(in.Rules))
	for _, r := range in.Rules {
		if r.Enabled {
			activeRules = append(activeRules, r)
		}
	}
	sort.Slice(activeRules, func(i, j int) bool {
		if activeRules[i].Priority != activeRules[j].Priority {
			return activeRules[i].Priority < activeRules[j].Priority
		}
		return activeRules[i].Key < activeRules[j].Key
	})

	// Pre-production total population for global rule predicates.
	var totalPopStart int64
	for _, f := range state.Factions {
		totalPopStart = SafeAddClamped(totalPopStart, f.Population, 0, MaxSimValue)
	}

	// Snapshot of pre-production state for consistent rule evaluation.
	preProdState := NormalizeState(state)

	shortageByKey := make(map[string]bool, len(state.Factions))
	var shortageCount int64

	// Steps 3-7: Execute production, consumption, shortage detection, population,
	// and stability updates in stable faction key order.
	for i := range state.Factions {
		f := &state.Factions[i]
		startPop := f.Population

		// Accumulate matching declarative rule effects for this faction.
		var ruleMod domain.RuleEffect
		evalCtx := EvalContext{
			State:          preProdState,
			CurrentFaction: &preProdState.Factions[i],
			TotalPop:       totalPopStart,
		}
		for _, r := range activeRules {
			if r.Effect.TargetFactionKey != "" && r.Effect.TargetFactionKey != "all" && r.Effect.TargetFactionKey != f.Key {
				continue
			}
			if EvaluateCondition(r.Condition, evalCtx) {
				ruleMod.FoodProductionBpsDelta += r.Effect.FoodProductionBpsDelta
				ruleMod.EnergyProductionBpsDelta += r.Effect.EnergyProductionBpsDelta
				ruleMod.MaterialsProductionBpsDelta += r.Effect.MaterialsProductionBpsDelta
				ruleMod.FoodConsumptionBpsDelta += r.Effect.FoodConsumptionBpsDelta
				ruleMod.EnergyConsumptionBpsDelta += r.Effect.EnergyConsumptionBpsDelta
				ruleMod.PopulationGrowthBpsDelta += r.Effect.PopulationGrowthBpsDelta
				ruleMod.ShortageDeclineBpsDelta += r.Effect.ShortageDeclineBpsDelta
				ruleMod.StabilityPenaltyDelta += r.Effect.StabilityPenaltyDelta
				ruleMod.StabilityRecoveryDelta += r.Effect.StabilityRecoveryDelta
				ruleMod.TechnologyDelta += r.Effect.TechnologyDelta
			}
		}

		// Step 3: Calculate resource production using startPop.
		techProdBonus := f.Technology * in.Config.TechProductionBonusBps

		foodProdFactor := ClampInt64(10000+f.ProductionModifiers.FoodBps+techProdBonus+ruleMod.FoodProductionBpsDelta, 0, 200000)
		energyProdFactor := ClampInt64(10000+f.ProductionModifiers.EnergyBps+techProdBonus+ruleMod.EnergyProductionBpsDelta, 0, 200000)
		matProdFactor := ClampInt64(10000+f.ProductionModifiers.MaterialsBps+techProdBonus+ruleMod.MaterialsProductionBpsDelta, 0, 200000)

		foodProd := MulDivFloor(MulSafeClamped(startPop, in.Config.FoodProductionPerPop), foodProdFactor, 10000)
		energyProd := MulDivFloor(MulSafeClamped(startPop, in.Config.EnergyProductionPerPop), energyProdFactor, 10000)
		matBase := MulDivFloor(startPop, in.Config.MaterialsProductionNum, in.Config.MaterialsProductionDen)
		matProd := MulDivFloor(matBase, matProdFactor, 10000)

		f.Food = SafeAddClamped(f.Food, foodProd, 0, MaxSimValue)
		f.Energy = SafeAddClamped(f.Energy, energyProd, 0, MaxSimValue)
		f.Materials = SafeAddClamped(f.Materials, matProd, 0, MaxSimValue)

		// Step 4: Calculate resource consumption using startPop.
		techConsMod := f.Technology * in.Config.TechConsumptionModifierBps

		foodConsFactor := ClampInt64(10000+f.ConsumptionModifiers.FoodBps+techConsMod+ruleMod.FoodConsumptionBpsDelta, 0, 200000)
		energyConsFactor := ClampInt64(10000+f.ConsumptionModifiers.EnergyBps+techConsMod+ruleMod.EnergyConsumptionBpsDelta, 0, 200000)

		foodCons := MulDivFloor(MulSafeClamped(startPop, in.Config.FoodConsumptionPerPop), foodConsFactor, 10000)
		energyCons := MulDivFloor(MulSafeClamped(startPop, in.Config.EnergyConsumptionPerPop), energyConsFactor, 10000)

		// Step 5: Detect shortages & consume resources without negative values.
		foodShortage := f.Food < foodCons
		energyShortage := f.Energy < energyCons
		hasShortage := foodShortage || energyShortage
		shortageByKey[f.Key] = hasShortage
		if hasShortage {
			shortageCount++
		}

		f.Food = SafeSubClamped(f.Food, foodCons, 0, MaxSimValue)
		f.Energy = SafeSubClamped(f.Energy, energyCons, 0, MaxSimValue)

		// Step 6: Apply population changes.
		if !hasShortage {
			effGrowthBps := ClampInt64(in.Config.PopulationGrowthBps+ruleMod.PopulationGrowthBpsDelta, 0, 50000)
			popGrowth := MulDivFloor(startPop, effGrowthBps, 10000)
			f.Population = SafeAddClamped(startPop, popGrowth, 0, MaxSimValue)
		} else {
			effDeclineBps := ClampInt64(in.Config.ShortagePopulationDeclineBps+ruleMod.ShortageDeclineBpsDelta, 0, 10000)
			popDecline := MulDivFloor(startPop, effDeclineBps, 10000)
			f.Population = SafeSubClamped(startPop, popDecline, 0, MaxSimValue)
		}

		// Step 7: Update stability (and optional rule technology delta).
		if hasShortage {
			effPenalty := ClampInt64(in.Config.ShortageStabilityPenalty+ruleMod.StabilityPenaltyDelta, 0, MaxStabilityValue)
			f.Stability = SafeSubClamped(f.Stability, effPenalty, MinStabilityValue, MaxStabilityValue)
		} else {
			effRecovery := ClampInt64(in.Config.NormalStabilityRecovery+ruleMod.StabilityRecoveryDelta, 0, MaxStabilityValue)
			f.Stability = SafeAddClamped(f.Stability, effRecovery, MinStabilityValue, MaxStabilityValue)
		}

		if ruleMod.TechnologyDelta != 0 {
			f.Technology = SafeAddClamped(f.Technology, ruleMod.TechnologyDelta, MinTechValue, MaxTechValue)
		}
	}

	// Step 8: Evaluate conditional events ONCE after stability updates (non-recursive).
	conditional := make([]domain.TimelineEvent, 0)
	for _, ev := range in.Events {
		if ev.EventType != "conditional" || ev.Status == "disabled" || ev.Condition == nil {
			continue
		}
		if ev.OneTime && executedSet[ev.Key] {
			continue
		}
		conditional = append(conditional, ev)
	}
	sort.Slice(conditional, func(i, j int) bool {
		if conditional[i].Priority != conditional[j].Priority {
			return conditional[i].Priority < conditional[j].Priority
		}
		return conditional[i].Key < conditional[j].Key
	})

	if len(conditional) > 0 {
		// Freeze post-stability state snapshot so conditional events cannot recursively trigger each other.
		postStabilityState := NormalizeState(state)
		var totalPopPost int64
		for _, f := range postStabilityState.Factions {
			totalPopPost = SafeAddClamped(totalPopPost, f.Population, 0, MaxSimValue)
		}
		condCtx := EvalContext{
			State:         postStabilityState,
			ShortageByKey: shortageByKey,
			TotalPop:      totalPopPost,
		}

		triggered := make([]domain.TimelineEvent, 0)
		for _, ev := range conditional {
			if EvaluateCondition(*ev.Condition, condCtx) {
				triggered = append(triggered, ev)
			}
		}

		for _, ev := range triggered {
			applyEventEffects(&state, ev.Effects)
			if ev.OneTime {
				executedSet[ev.Key] = true
				state.ExecutedEventKeys = append(state.ExecutedEventKeys, ev.Key)
			}
			executedRecords = append(executedRecords, ExecutedEventRecord{
				EventID:        ev.ID.String(),
				EventKey:       ev.Key,
				EventName:      ev.Name,
				EventType:      ev.EventType,
				Tick:           nextTick,
				EffectsApplied: ev.Effects,
				OneTime:        ev.OneTime,
			})
		}
	}

	// Step 9: Normalize canonical state, hash, and summary.
	finalState := NormalizeState(state)
	hash, canonicalBytes, err := ComputeStateHash(finalState)
	if err != nil {
		return TickOutput{}, err
	}
	summary := ComputeSummary(finalState, shortageCount, int64(len(executedRecords)))

	return TickOutput{
		State:          finalState,
		StateHash:      hash,
		CanonicalBytes: canonicalBytes,
		Summary:        summary,
		ExecutedEvents: executedRecords,
		ShortageByKey:  shortageByKey,
	}, nil
}

func applyEventEffects(state *domain.SimulationState, effects []domain.EventEffect) {
	for _, eff := range effects {
		if eff.Type == "relationship_delta" {
			found := false
			for i := range state.Relationships {
				r := &state.Relationships[i]
				if r.SourceFactionKey == eff.SourceFactionKey && r.TargetFactionKey == eff.TargetFactionKey {
					r.Score = SafeAddClamped(r.Score, eff.Value, MinRelScore, MaxRelScore)
					r.Status = domain.RelationshipStatusFromScore(r.Score)
					found = true
					break
				}
			}
			if !found {
				// Only create relationship if both factions exist in state.
				if hasFaction(state.Factions, eff.SourceFactionKey) && hasFaction(state.Factions, eff.TargetFactionKey) {
					score := ClampInt64(eff.Value, MinRelScore, MaxRelScore)
					state.Relationships = append(state.Relationships, domain.RelationshipState{
						SourceFactionKey: eff.SourceFactionKey,
						TargetFactionKey: eff.TargetFactionKey,
						Score:            score,
						Status:           domain.RelationshipStatusFromScore(score),
					})
				}
			}
			continue
		}

		for i := range state.Factions {
			f := &state.Factions[i]
			if eff.TargetFactionKey != "all" && f.Key != eff.TargetFactionKey {
				continue
			}
			switch eff.Type {
			case "food_delta":
				f.Food = SafeAddClamped(f.Food, eff.Value, 0, MaxSimValue)
			case "energy_delta":
				f.Energy = SafeAddClamped(f.Energy, eff.Value, 0, MaxSimValue)
			case "materials_delta":
				f.Materials = SafeAddClamped(f.Materials, eff.Value, 0, MaxSimValue)
			case "population_delta":
				f.Population = SafeAddClamped(f.Population, eff.Value, 0, MaxSimValue)
			case "technology_delta":
				f.Technology = SafeAddClamped(f.Technology, eff.Value, MinTechValue, MaxTechValue)
			case "stability_delta":
				f.Stability = SafeAddClamped(f.Stability, eff.Value, MinStabilityValue, MaxStabilityValue)
			}
		}
	}
}

func hasFaction(factions []domain.FactionState, key string) bool {
	for _, f := range factions {
		if f.Key == key {
			return true
		}
	}
	return false
}
