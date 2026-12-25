package simulation

import (
	"fmt"
	"strings"
)

func applyEffects(s *State, effects []Effect) error {
	for _, eff := range effects {
		if err := applyEffect(s, eff); err != nil {
			return err
		}
	}
	return nil
}

func applyEffect(s *State, eff Effect) error {
	field := strings.ToLower(strings.TrimSpace(eff.Field))
	op := strings.ToLower(strings.TrimSpace(eff.Op))
	if op == "" {
		op = "add"
	}
	switch field {
	case "relationship_score":
		return applyRelationshipEffect(s, eff, op)
	case "food", "energy", "materials", "population", "technology", "stability":
		return applyFactionEffect(s, eff, field, op)
	default:
		return fmt.Errorf("unknown effect field: %s", eff.Field)
	}
}

func applyFactionEffect(s *State, eff Effect, field, op string) error {
	idx := -1
	for i := range s.Factions {
		if s.Factions[i].ID == eff.TargetFactionID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("target faction not found: %s", eff.TargetFactionID)
	}
	f := &s.Factions[idx]
	cur := getFactionField(f, field)
	next, err := applyOp(cur, eff.Amount, op)
	if err != nil {
		return err
	}
	setFactionField(f, field, next)
	return nil
}

func applyRelationshipEffect(s *State, eff Effect, op string) error {
	idx := -1
	for i := range s.Relationships {
		if s.Relationships[i].SourceFactionID == eff.SourceFactionID && s.Relationships[i].TargetFactionID == eff.Target2FactionID {
			idx = i
			break
		}
	}
	if idx < 0 {
		// create if missing
		s.Relationships = append(s.Relationships, Relationship{SourceFactionID: eff.SourceFactionID, TargetFactionID: eff.Target2FactionID, Score: 0})
		idx = len(s.Relationships) - 1
	}
	cur := s.Relationships[idx].Score
	next, err := applyOp(cur, eff.Amount, op)
	if err != nil {
		return err
	}
	s.Relationships[idx].Score = Clamp(next, -100, 100)
	return nil
}

func applyOp(cur, amount int64, op string) (int64, error) {
	switch op {
	case "add":
		return cur + amount, nil
	case "sub", "subtract":
		return cur - amount, nil
	case "set":
		return amount, nil
	default:
		return 0, fmt.Errorf("unknown op: %s", op)
	}
}

func getFactionField(f *Faction, field string) int64 {
	switch field {
	case "food":
		return f.Food
	case "energy":
		return f.Energy
	case "materials":
		return f.Materials
	case "population":
		return f.Population
	case "technology":
		return f.Technology
	case "stability":
		return f.Stability
	default:
		return 0
	}
}

func setFactionField(f *Faction, field string, v int64) {
	switch field {
	case "food":
		f.Food = v
	case "energy":
		f.Energy = v
	case "materials":
		f.Materials = v
	case "population":
		f.Population = v
	case "technology":
		f.Technology = v
	case "stability":
		f.Stability = v
	}
}

func evalCondition(s State, c Condition) (bool, error) {
	op := strings.ToLower(strings.TrimSpace(c.Op))
	switch op {
	case "and":
		if len(c.Children) == 0 {
			return false, nil
		}
		for _, ch := range c.Children {
			ok, err := evalCondition(s, ch)
			if err != nil {
				return false, err
			}
			if !ok {
				return false, nil
			}
		}
		return true, nil
	case "or":
		if len(c.Children) == 0 {
			return false, nil
		}
		for _, ch := range c.Children {
			ok, err := evalCondition(s, ch)
			if err != nil {
				return false, err
			}
			if ok {
				return true, nil
			}
		}
		return false, nil
	case "gt", "gte", "lt", "lte", "eq", "neq":
		left, err := resolveValue(s, c)
		if err != nil {
			return false, err
		}
		return compare(left, c.Value, op), nil
	default:
		return false, fmt.Errorf("unknown condition op: %s", c.Op)
	}
}

func resolveValue(s State, c Condition) (int64, error) {
	field := strings.ToLower(strings.TrimSpace(c.Field))
	if field == "relationship_score" {
		for _, r := range s.Relationships {
			if r.SourceFactionID == c.SourceFactionID && r.TargetFactionID == c.Target2FactionID {
				return r.Score, nil
			}
		}
		return 0, nil
	}
	for i := range s.Factions {
		if s.Factions[i].ID == c.TargetFactionID {
			return getFactionField(&s.Factions[i], field), nil
		}
	}
	return 0, fmt.Errorf("condition target faction not found: %s", c.TargetFactionID)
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
