package sim

import (
	"fmt"
	"strings"
)

type evalContext struct {
	state          State
	currentFaction *Faction
	summary        SnapshotSummary
}

func newEvalContext(state State, currentFaction *Faction) evalContext {
	return evalContext{
		state:          state,
		currentFaction: currentFaction,
		summary:        ComputeSummary(state, 0),
	}
}

func EvaluateCondition(c *Condition, state State, currentFaction *Faction) (bool, error) {
	if c == nil {
		return true, nil
	}
	ctx := newEvalContext(state, currentFaction)
	return evalNode(c, ctx)
}

func evalNode(c *Condition, ctx evalContext) (bool, error) {
	comb := strings.ToUpper(strings.TrimSpace(c.Combinator))
	switch comb {
	case "AND":
		for i := range c.Children {
			ok, err := evalNode(&c.Children[i], ctx)
			if err != nil {
				return false, err
			}
			if !ok {
				return false, nil
			}
		}
		return true, nil
	case "OR":
		for i := range c.Children {
			ok, err := evalNode(&c.Children[i], ctx)
			if err != nil {
				return false, err
			}
			if ok {
				return true, nil
			}
		}
		return false, nil
	case "":
		lhs, found, err := resolveConditionLHS(c, ctx)
		if err != nil {
			return false, err
		}
		if !found {
			return false, nil
		}
		op, err := NormalizeOperator(c.Operator)
		if err != nil {
			return false, err
		}
		return compareInt64(lhs, op, c.Value), nil
	default:
		return false, fmt.Errorf("unsupported combinator %q", c.Combinator)
	}
}

func resolveConditionLHS(c *Condition, ctx evalContext) (int64, bool, error) {
	scope := strings.ToLower(strings.TrimSpace(c.Scope))
	if scope == "" {
		scope = "faction"
	}
	switch scope {
	case "faction":
		var f *Faction
		if c.TargetKey == "" || c.TargetKey == "self" {
			if ctx.currentFaction != nil {
				f = ctx.currentFaction
			} else if len(ctx.state.Factions) > 0 {
				f = &ctx.state.Factions[0]
			}
		} else {
			for i := range ctx.state.Factions {
				if ctx.state.Factions[i].StableKey == c.TargetKey {
					f = &ctx.state.Factions[i]
					break
				}
			}
		}
		if f == nil {
			return 0, false, nil
		}
		switch c.Field {
		case "population":
			return f.Population, true, nil
		case "food":
			return f.Food, true, nil
		case "energy":
			return f.Energy, true, nil
		case "materials":
			return f.Materials, true, nil
		case "technology":
			return f.Technology, true, nil
		case "stability":
			return f.Stability, true, nil
		default:
			return 0, false, fmt.Errorf("unknown faction field %q", c.Field)
		}

	case "relationship":
		parts := strings.SplitN(c.TargetKey, "->", 2)
		if len(parts) != 2 {
			return 0, false, fmt.Errorf("invalid relationship target_key %q", c.TargetKey)
		}
		src, dst := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
		for _, r := range ctx.state.Relationships {
			if r.SourceFactionKey == src && r.TargetFactionKey == dst {
				if c.Field == "score" {
					return r.Score, true, nil
				}
				return 0, false, fmt.Errorf("unknown relationship field %q", c.Field)
			}
		}
		return 0, false, nil

	case "global":
		switch c.Field {
		case "tick":
			return ctx.state.Tick, true, nil
		case "total_population":
			return ctx.summary.TotalPopulation, true, nil
		case "total_food":
			return ctx.summary.TotalFood, true, nil
		case "total_energy":
			return ctx.summary.TotalEnergy, true, nil
		case "total_materials":
			return ctx.summary.TotalMaterials, true, nil
		case "avg_technology":
			return ctx.summary.AvgTechnology, true, nil
		case "avg_stability":
			return ctx.summary.AvgStability, true, nil
		default:
			return 0, false, fmt.Errorf("unknown global field %q", c.Field)
		}

	default:
		return 0, false, fmt.Errorf("unknown condition scope %q", c.Scope)
	}
}

func compareInt64(lhs int64, op string, rhs int64) bool {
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
