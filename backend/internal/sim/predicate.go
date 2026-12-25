package sim

import (
	"fmt"
	"strings"
)

const (
	OpAnd = "AND"
	OpOr  = "OR"

	CmpGT  = "gt"
	CmpGTE = "gte"
	CmpLT  = "lt"
	CmpLTE = "lte"
	CmpEQ  = "eq"
	CmpNE  = "ne"
)

var validComparators = map[string]bool{
	CmpGT: true, CmpGTE: true, CmpLT: true, CmpLTE: true, CmpEQ: true, CmpNE: true,
}

// ValidatePredicate enforces a bounded, purely declarative predicate tree.
func ValidatePredicate(p Predicate, depth int) error {
	if depth > MaxConditionDepth {
		return fmt.Errorf("condition nesting exceeds %d levels", MaxConditionDepth)
	}
	switch p.Op {
	case "", OpAnd, OpOr:
	default:
		return fmt.Errorf("invalid logical operator %q", p.Op)
	}
	if p.Op == OpAnd || p.Op == OpOr {
		if p.Comparator != "" || p.Field != "" || p.Value != 0 {
			return fmt.Errorf("logical group must not set comparator, field or value")
		}
		if len(p.Conditions) < 2 || len(p.Conditions) > 8 {
			return fmt.Errorf("logical group must have 2..8 conditions")
		}
		for i, c := range p.Conditions {
			if err := ValidatePredicate(c, depth+1); err != nil {
				return fmt.Errorf("condition[%d]: %w", i, err)
			}
		}
		return nil
	}
	if p.Op != "" && p.Comparator == "" {
		return fmt.Errorf("logical operator requires conditions")
	}
	if !validComparators[p.Comparator] {
		return fmt.Errorf("invalid comparator %q", p.Comparator)
	}
	if len(p.Conditions) != 0 {
		return fmt.Errorf("comparison must not have nested conditions")
	}
	if err := validateField(p.Field); err != nil {
		return err
	}
	if p.Value < -MaxResource || p.Value > MaxResource {
		return fmt.Errorf("condition value out of range")
	}
	return nil
}

func validateField(field string) error {
	if field == "tick" {
		return nil
	}
	parts := strings.Split(field, ":")
	switch parts[0] {
	case "food", "energy", "materials", "population", "technology", "stability":
		if len(parts) == 1 {
			return nil
		}
		// Optional faction-scoped field: e.g. "food:solaria"
		if len(parts) == 2 && parts[1] != "" {
			return nil
		}
		return fmt.Errorf("invalid field %q", field)
	case "relationship":
		if len(parts) == 3 && parts[1] != "" && parts[2] != "" {
			return nil
		}
		return fmt.Errorf("invalid field %q", field)
	default:
		return fmt.Errorf("unknown condition field %q", field)
	}
}

// EvalPredicate evaluates the predicate against state. Unscoped faction fields
// match if ANY faction satisfies the comparison; deterministic regardless of order
// because comparison is a pure boolean OR over sorted factions.
func EvalPredicate(p Predicate, s State) (bool, error) {
	switch p.Op {
	case OpAnd:
		for _, c := range p.Conditions {
			ok, err := EvalPredicate(c, s)
			if err != nil || !ok {
				return ok, err
			}
		}
		return true, nil
	case OpOr:
		for _, c := range p.Conditions {
			ok, err := EvalPredicate(c, s)
			if err != nil {
				return false, err
			}
			if ok {
				return true, nil
			}
		}
		return false, nil
	}
	values, err := resolveField(p.Field, s)
	if err != nil {
		return false, err
	}
	for _, v := range values {
		if compare(v, p.Comparator, p.Value) {
			return true, nil
		}
	}
	return false, nil
}

func resolveField(field string, s State) ([]int64, error) {
	if field == "tick" {
		return []int64{s.Tick}, nil
	}
	parts := strings.Split(field, ":")
	switch parts[0] {
	case "food", "energy", "materials", "population", "technology", "stability":
		var out []int64
		for _, f := range s.Factions {
			if len(parts) == 1 || parts[1] == f.ID {
				out = append(out, factionField(f, parts[0]))
			}
		}
		return out, nil
	case "relationship":
		for _, r := range s.Relationships {
			if r.SourceFactionID == parts[1] && r.TargetFactionID == parts[2] {
				return []int64{r.Score}, nil
			}
		}
		return []int64{0}, nil
	default:
		return nil, fmt.Errorf("unknown condition field %q", field)
	}
}

func factionField(f Faction, field string) int64 {
	switch field {
	case "population":
		return f.Population
	case "food":
		return f.Food
	case "energy":
		return f.Energy
	case "materials":
		return f.Materials
	case "technology":
		return f.Technology
	case "stability":
		return f.Stability
	default:
		return 0
	}
}

func compare(a int64, op string, b int64) bool {
	switch op {
	case CmpGT:
		return a > b
	case CmpGTE:
		return a >= b
	case CmpLT:
		return a < b
	case CmpLTE:
		return a <= b
	case CmpEQ:
		return a == b
	case CmpNE:
		return a != b
	default:
		return false
	}
}
