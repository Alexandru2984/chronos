package engine

import (
	"chronos/backend/internal/domain"
)

// EvalContext provides deterministic world and optional target-faction context for predicate evaluation.
type EvalContext struct {
	World          domain.CanonicalWorldState
	CurrentFaction *domain.CanonicalFaction
}

// EvalCondition evaluates a validated declarative ConditionNode deterministically.
func EvalCondition(node domain.ConditionNode, ctx EvalContext) bool {
	if node.LogicalOp == "AND" {
		for _, child := range node.Conditions {
			if !EvalCondition(child, ctx) {
				return false
			}
		}
		return len(node.Conditions) > 0
	}
	if node.LogicalOp == "OR" {
		for _, child := range node.Conditions {
			if EvalCondition(child, ctx) {
				return true
			}
		}
		return false
	}

	val, ok := resolveFieldValue(node.Field, node.FactionID, ctx)
	if !ok {
		return false
	}
	return compareValues(val, node.Operator, node.Value)
}

func compareValues(lhs int64, op string, rhs int64) bool {
	switch op {
	case "gt":
		return lhs > rhs
	case "gte":
		return lhs >= rhs
	case "lt":
		return lhs < rhs
	case "lte":
		return lhs <= rhs
	case "eq":
		return lhs == rhs
	case "neq":
		return lhs != rhs
	default:
		return false
	}
}

func resolveFieldValue(field, explicitFactionID string, ctx EvalContext) (int64, bool) {
	// Global fields do not require a specific faction.
	switch field {
	case "tick":
		return ctx.World.Tick, true
	case "faction_count":
		return int64(len(ctx.World.Factions)), true
	case "total_population":
		var sum int64
		for _, f := range ctx.World.Factions {
			sum = SafeAdd(sum, f.Population)
		}
		return sum, true
	case "total_food":
		var sum int64
		for _, f := range ctx.World.Factions {
			sum = SafeAdd(sum, f.Food)
		}
		return sum, true
	case "total_energy":
		var sum int64
		for _, f := range ctx.World.Factions {
			sum = SafeAdd(sum, f.Energy)
		}
		return sum, true
	case "total_materials":
		var sum int64
		for _, f := range ctx.World.Factions {
			sum = SafeAdd(sum, f.Materials)
		}
		return sum, true
	case "average_stability":
		if len(ctx.World.Factions) == 0 {
			return 0, true
		}
		var sum int64
		for _, f := range ctx.World.Factions {
			sum = SafeAdd(sum, f.Stability)
		}
		return sum / int64(len(ctx.World.Factions)), true
	case "average_technology":
		if len(ctx.World.Factions) == 0 {
			return 0, true
		}
		var sum int64
		for _, f := range ctx.World.Factions {
			sum = SafeAdd(sum, f.Technology)
		}
		return sum / int64(len(ctx.World.Factions)), true
	}

	// Faction-scoped fields: resolve target faction(s).
	var target *domain.CanonicalFaction
	if explicitFactionID != "" {
		for i := range ctx.World.Factions {
			if ctx.World.Factions[i].ID == explicitFactionID {
				target = &ctx.World.Factions[i]
				break
			}
		}
		if target == nil {
			return 0, false
		}
	} else if ctx.CurrentFaction != nil {
		target = ctx.CurrentFaction
	} else if len(ctx.World.Factions) > 0 {
		// When a conditional event omits faction_id, default deterministically to the first faction in canonical ID order.
		target = &ctx.World.Factions[0]
	} else {
		return 0, false
	}

	switch field {
	case "population":
		return target.Population, true
	case "food":
		return target.Food, true
	case "energy":
		return target.Energy, true
	case "materials":
		return target.Materials, true
	case "technology":
		return target.Technology, true
	case "stability":
		return target.Stability, true
	case "allies_count":
		var count int64
		for _, r := range ctx.World.Relationships {
			if r.SourceFactionID == target.ID && (r.Status == "cooperative" || r.Score >= 25) {
				count++
			}
		}
		return count, true
	case "hostiles_count":
		var count int64
		for _, r := range ctx.World.Relationships {
			if r.SourceFactionID == target.ID && (r.Status == "hostile" || r.Score <= -25) {
				count++
			}
		}
		return count, true
	default:
		return 0, false
	}
}
