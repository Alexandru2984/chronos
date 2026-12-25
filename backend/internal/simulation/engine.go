package simulation

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
)

type FactionState struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Population    int64          `json:"population"`
	Food          int64          `json:"food"`
	Energy        int64          `json:"energy"`
	Materials     int64          `json:"materials"`
	Technology    int            `json:"technology"`
	Stability     int            `json:"stability"`
	ProdModifiers map[string]any `json:"prod_modifiers,omitempty"`
	ConsModifiers map[string]any `json:"cons_modifiers,omitempty"`
}

type RelationshipState struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Score  int    `json:"score"`
	Status string `json:"status"`
}

type State struct {
	Tick          int                 `json:"tick"`
	Factions      []FactionState      `json:"factions"`
	Relationships []RelationshipState `json:"relationships"`
}

type Rules struct {
	FoodProdPerPop           int64            `json:"food_prod_per_pop"`
	FoodConsPerPop           int64            `json:"food_cons_per_pop"`
	EnergyProdPerPop         int64            `json:"energy_prod_per_pop"`
	EnergyConsPerPop         int64            `json:"energy_cons_per_pop"`
	MaterialsProdDiv         int64            `json:"materials_prod_div"`
	GrowthBasisPoints        int64            `json:"growth_basis_points"`
	DeclineBasisPoints       int64            `json:"decline_basis_points"`
	ShortageStabilityPenalty int              `json:"shortage_stability_penalty"`
	NormalStabilityRecovery  int              `json:"normal_stability_recovery"`
	ConditionalRules         []map[string]any `json:"conditional_rules,omitempty"`
}

func DefaultRules() Rules {
	return Rules{
		FoodProdPerPop:           2,
		FoodConsPerPop:           1,
		EnergyProdPerPop:         1,
		EnergyConsPerPop:         1,
		MaterialsProdDiv:         10,
		GrowthBasisPoints:        100,
		DeclineBasisPoints:       200,
		ShortageStabilityPenalty: 20,
		NormalStabilityRecovery:  5,
	}
}

func (r *Rules) Validate() error {
	if r.FoodProdPerPop < 0 || r.FoodProdPerPop > 100000 {
		return fmt.Errorf("food_prod_per_pop out of range")
	}
	if r.FoodConsPerPop < 0 || r.FoodConsPerPop > 100000 {
		return fmt.Errorf("food_cons_per_pop out of range")
	}
	if r.EnergyProdPerPop < 0 || r.EnergyProdPerPop > 100000 {
		return fmt.Errorf("energy_prod_per_pop out of range")
	}
	if r.EnergyConsPerPop < 0 || r.EnergyConsPerPop > 100000 {
		return fmt.Errorf("energy_cons_per_pop out of range")
	}
	if r.MaterialsProdDiv < 1 || r.MaterialsProdDiv > 100000 {
		return fmt.Errorf("materials_prod_div out of range")
	}
	if r.GrowthBasisPoints < 0 || r.GrowthBasisPoints > 100000 {
		return fmt.Errorf("growth_basis_points out of range")
	}
	if r.DeclineBasisPoints < 0 || r.DeclineBasisPoints > 100000 {
		return fmt.Errorf("decline_basis_points out of range")
	}
	if r.ShortageStabilityPenalty < 0 || r.ShortageStabilityPenalty > 1000 {
		return fmt.Errorf("shortage_stability_penalty out of range")
	}
	if r.NormalStabilityRecovery < 0 || r.NormalStabilityRecovery > 1000 {
		return fmt.Errorf("normal_stability_recovery out of range")
	}
	for _, cr := range r.ConditionalRules {
		if err := validateConditionalRule(cr); err != nil {
			return err
		}
	}
	return nil
}

func validateConditionalRule(cr map[string]any) error {
	if _, ok := cr["condition"]; !ok {
		return fmt.Errorf("conditional rule missing condition")
	}
	if _, ok := cr["effect"]; !ok {
		return fmt.Errorf("conditional rule missing effect")
	}
	if err := validatePredicate(cr["condition"]); err != nil {
		return err
	}
	return nil
}

func validatePredicate(p any) error {
	m, ok := p.(map[string]any)
	if !ok {
		return fmt.Errorf("predicate must be object")
	}
	if field, ok := m["field"].(string); ok {
		op, _ := m["operator"].(string)
		if op == "" {
			op, _ = m["op"].(string)
		}
		if !validOp(op) {
			return fmt.Errorf("invalid operator %s", op)
		}
		if _, ok := m["value"]; !ok {
			return fmt.Errorf("missing value")
		}
		if !validField(field) {
			return fmt.Errorf("invalid field %s", field)
		}
		return nil
	}
	for _, key := range []string{"and", "or", "all", "any"} {
		if v, ok := m[key]; ok {
			arr, ok := v.([]any)
			if !ok {
				return fmt.Errorf("%s must be array", key)
			}
			for _, x := range arr {
				if err := validatePredicate(x); err != nil {
					return err
				}
			}
			return nil
		}
	}
	return fmt.Errorf("invalid predicate")
}

func validOp(op string) bool {
	switch op {
	case ">", ">=", "<", "<=", "==", "=", "!=", "ne", "gt", "gte", "lt", "lte", "eq", "neq":
		return true
	}
	return false
}

func validField(f string) bool {
	switch f {
	case "population", "food", "energy", "materials", "technology", "stability", "tick":
		return true
	}
	return false
}

func normalizeOp(op string) string {
	switch op {
	case "gt", ">":
		return ">"
	case "gte", ">=":
		return ">="
	case "lt", "<":
		return "<"
	case "lte", "<=":
		return "<="
	case "eq", "==", "=":
		return "=="
	case "ne", "neq", "!=":
		return "!="
	}
	return op
}

func RulesFromMap(m map[string]any) Rules {
	r := DefaultRules()
	if v, ok := toInt64(m["food_prod_per_pop"]); ok {
		r.FoodProdPerPop = v
	}
	if v, ok := toInt64(m["food_cons_per_pop"]); ok {
		r.FoodConsPerPop = v
	}
	if v, ok := toInt64(m["energy_prod_per_pop"]); ok {
		r.EnergyProdPerPop = v
	}
	if v, ok := toInt64(m["energy_cons_per_pop"]); ok {
		r.EnergyConsPerPop = v
	}
	if v, ok := toInt64(m["materials_prod_div"]); ok {
		r.MaterialsProdDiv = v
	}
	if v, ok := toInt64(m["growth_basis_points"]); ok {
		r.GrowthBasisPoints = v
	}
	if v, ok := toInt64(m["decline_basis_points"]); ok {
		r.DeclineBasisPoints = v
	}
	if v, ok := toInt64(m["shortage_stability_penalty"]); ok {
		r.ShortageStabilityPenalty = int(v)
	}
	if v, ok := toInt64(m["normal_stability_recovery"]); ok {
		r.NormalStabilityRecovery = int(v)
	}
	if v, ok := m["conditional_rules"]; ok {
		if arr, ok := v.([]any); ok {
			for _, x := range arr {
				if mm, ok := x.(map[string]any); ok {
					r.ConditionalRules = append(r.ConditionalRules, mm)
				}
			}
		}
	}
	return r
}

func toInt64(v any) (int64, bool) {
	switch t := v.(type) {
	case float64:
		return int64(t), true
	case float32:
		return int64(t), true
	case int:
		return int64(t), true
	case int64:
		return t, true
	case json.Number:
		i, err := t.Int64()
		if err == nil {
			return i, true
		}
	}
	return 0, false
}

func RulesToMap(r Rules) map[string]any {
	m := map[string]any{
		"food_prod_per_pop":          r.FoodProdPerPop,
		"food_cons_per_pop":          r.FoodConsPerPop,
		"energy_prod_per_pop":        r.EnergyProdPerPop,
		"energy_cons_per_pop":        r.EnergyConsPerPop,
		"materials_prod_div":         r.MaterialsProdDiv,
		"growth_basis_points":        r.GrowthBasisPoints,
		"decline_basis_points":       r.DeclineBasisPoints,
		"shortage_stability_penalty": r.ShortageStabilityPenalty,
		"normal_stability_recovery":  r.NormalStabilityRecovery,
	}
	if len(r.ConditionalRules) > 0 {
		m["conditional_rules"] = r.ConditionalRules
	}
	return m
}

type SimEvent struct {
	ID            string
	TriggerType   string
	TriggerConfig map[string]any
	EffectConfig  map[string]any
	OneTime       bool
	Executed      bool
}

func Tick(state State, rules Rules, events []SimEvent, tick int) (State, []string, error) {
	ns := cloneState(state)
	ns.Tick = tick

	sorted := append([]SimEvent(nil), events...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })

	executedThis := []string{}

	// scheduled events
	for _, ev := range sorted {
		if ev.TriggerType != "scheduled" {
			continue
		}
		if ev.OneTime && ev.Executed {
			continue
		}
		et := intFromAny(ev.TriggerConfig["tick"])
		if et == tick {
			applyEffect(&ns, ev.EffectConfig)
			executedThis = append(executedThis, ev.ID)
		}
	}

	beginPop := map[string]int64{}
	for _, f := range ns.Factions {
		beginPop[f.ID] = f.Population
	}

	// production
	for i := range ns.Factions {
		f := &ns.Factions[i]
		pop := beginPop[f.ID]
		f.Food += rules.FoodProdPerPop * pop
		f.Energy += rules.EnergyProdPerPop * pop
		f.Materials += pop / rules.MaterialsProdDiv
	}

	// consumption + shortage
	shortage := map[string]bool{}
	for i := range ns.Factions {
		f := &ns.Factions[i]
		pop := beginPop[f.ID]
		foodReq := rules.FoodConsPerPop * pop
		energyReq := rules.EnergyConsPerPop * pop
		fs := f.Food < foodReq
		es := f.Energy < energyReq
		shortage[f.ID] = fs || es
		f.Food -= foodReq
		if f.Food < 0 {
			f.Food = 0
		}
		f.Energy -= energyReq
		if f.Energy < 0 {
			f.Energy = 0
		}
	}

	// population
	for i := range ns.Factions {
		f := &ns.Factions[i]
		pop := beginPop[f.ID]
		if shortage[f.ID] {
			dec := pop * rules.DeclineBasisPoints / 10000
			f.Population -= dec
		} else {
			inc := pop * rules.GrowthBasisPoints / 10000
			f.Population += inc
		}
		if f.Population < 0 {
			f.Population = 0
		}
	}

	// stability
	for i := range ns.Factions {
		f := &ns.Factions[i]
		if shortage[f.ID] {
			f.Stability -= rules.ShortageStabilityPenalty
		} else {
			f.Stability += rules.NormalStabilityRecovery
		}
		if f.Stability < 0 {
			f.Stability = 0
		}
		if f.Stability > 1000 {
			f.Stability = 1000
		}
	}

	// conditional rules
	for _, cr := range rules.ConditionalRules {
		for i := range ns.Factions {
			f := &ns.Factions[i]
			ctx := map[string]any{
				"population": f.Population,
				"food":       f.Food,
				"energy":     f.Energy,
				"materials":  f.Materials,
				"technology": f.Technology,
				"stability":  f.Stability,
				"tick":       tick,
			}
			pred := cr["condition"]
			if evalPredicate(pred, ctx) {
				if eff, ok := cr["effect"].(map[string]any); ok {
					applyEffectToFaction(f, eff)
				}
			}
		}
	}

	// conditional events
	for _, ev := range sorted {
		if ev.TriggerType != "conditional" {
			continue
		}
		if ev.OneTime && ev.Executed {
			continue
		}
		var predicate any
		if v, ok := ev.TriggerConfig["predicate"]; ok {
			predicate = v
		} else {
			predicate = ev.TriggerConfig
		}
		should := false
		for _, f := range ns.Factions {
			ctx := map[string]any{
				"population": f.Population,
				"food":       f.Food,
				"energy":     f.Energy,
				"materials":  f.Materials,
				"technology": f.Technology,
				"stability":  f.Stability,
				"tick":       tick,
			}
			if evalPredicate(predicate, ctx) {
				should = true
				break
			}
		}
		if should {
			applyEffect(&ns, ev.EffectConfig)
			executedThis = append(executedThis, ev.ID)
		}
	}

	sort.Slice(ns.Factions, func(i, j int) bool { return ns.Factions[i].ID < ns.Factions[j].ID })
	sort.Slice(ns.Relationships, func(i, j int) bool {
		if ns.Relationships[i].Source != ns.Relationships[j].Source {
			return ns.Relationships[i].Source < ns.Relationships[j].Source
		}
		return ns.Relationships[i].Target < ns.Relationships[j].Target
	})

	return ns, executedThis, nil
}

func cloneState(s State) State {
	ns := State{Tick: s.Tick}
	ns.Factions = make([]FactionState, len(s.Factions))
	copy(ns.Factions, s.Factions)
	for i := range ns.Factions {
		if ns.Factions[i].ProdModifiers != nil {
			m := map[string]any{}
			for k, v := range ns.Factions[i].ProdModifiers {
				m[k] = v
			}
			ns.Factions[i].ProdModifiers = m
		}
		if ns.Factions[i].ConsModifiers != nil {
			m := map[string]any{}
			for k, v := range ns.Factions[i].ConsModifiers {
				m[k] = v
			}
			ns.Factions[i].ConsModifiers = m
		}
	}
	ns.Relationships = make([]RelationshipState, len(s.Relationships))
	copy(ns.Relationships, s.Relationships)
	return ns
}

func applyEffect(st *State, eff map[string]any) {
	targetFaction, _ := eff["faction_id"].(string)
	for i := range st.Factions {
		if targetFaction != "" && st.Factions[i].ID != targetFaction {
			continue
		}
		if v, ok := toInt64(eff["food_delta"]); ok {
			st.Factions[i].Food += v
			if st.Factions[i].Food < 0 {
				st.Factions[i].Food = 0
			}
		}
		if v, ok := toInt64(eff["energy_delta"]); ok {
			st.Factions[i].Energy += v
			if st.Factions[i].Energy < 0 {
				st.Factions[i].Energy = 0
			}
		}
		if v, ok := toInt64(eff["materials_delta"]); ok {
			st.Factions[i].Materials += v
			if st.Factions[i].Materials < 0 {
				st.Factions[i].Materials = 0
			}
		}
		if v, ok := toInt64(eff["population_delta"]); ok {
			st.Factions[i].Population += v
			if st.Factions[i].Population < 0 {
				st.Factions[i].Population = 0
			}
		}
		if v, ok := toInt64(eff["technology_delta"]); ok {
			st.Factions[i].Technology += int(v)
			if st.Factions[i].Technology < 0 {
				st.Factions[i].Technology = 0
			}
			if st.Factions[i].Technology > 1000 {
				st.Factions[i].Technology = 1000
			}
		}
		if v, ok := toInt64(eff["stability_delta"]); ok {
			st.Factions[i].Stability += int(v)
			if st.Factions[i].Stability < 0 {
				st.Factions[i].Stability = 0
			}
			if st.Factions[i].Stability > 1000 {
				st.Factions[i].Stability = 1000
			}
		}
	}
	if rd, ok := eff["relationship_deltas"].([]any); ok {
		for _, x := range rd {
			rm, _ := x.(map[string]any)
			src, _ := rm["source"].(string)
			tgt, _ := rm["target"].(string)
			delta := int(toInt64Default(rm["delta"]))
			for i := range st.Relationships {
				if st.Relationships[i].Source == src && st.Relationships[i].Target == tgt {
					st.Relationships[i].Score += delta
					if st.Relationships[i].Score < -100 {
						st.Relationships[i].Score = -100
					}
					if st.Relationships[i].Score > 100 {
						st.Relationships[i].Score = 100
					}
					if st.Relationships[i].Score >= 0 {
						st.Relationships[i].Status = "cooperation"
					} else {
						st.Relationships[i].Status = "hostility"
					}
				}
			}
		}
	}
	if src, ok := eff["relationship_source"].(string); ok {
		tgt, _ := eff["relationship_target"].(string)
		delta := int(toInt64Default(eff["relationship_delta"]))
		for i := range st.Relationships {
			if st.Relationships[i].Source == src && st.Relationships[i].Target == tgt {
				st.Relationships[i].Score += delta
				if st.Relationships[i].Score < -100 {
					st.Relationships[i].Score = -100
				}
				if st.Relationships[i].Score > 100 {
					st.Relationships[i].Score = 100
				}
			}
		}
	}
}

func applyEffectToFaction(f *FactionState, eff map[string]any) {
	if v, ok := toInt64(eff["food_delta"]); ok {
		f.Food += v
		if f.Food < 0 {
			f.Food = 0
		}
	}
	if v, ok := toInt64(eff["energy_delta"]); ok {
		f.Energy += v
		if f.Energy < 0 {
			f.Energy = 0
		}
	}
	if v, ok := toInt64(eff["materials_delta"]); ok {
		f.Materials += v
		if f.Materials < 0 {
			f.Materials = 0
		}
	}
	if v, ok := toInt64(eff["population_delta"]); ok {
		f.Population += v
		if f.Population < 0 {
			f.Population = 0
		}
	}
	if v, ok := toInt64(eff["technology_delta"]); ok {
		f.Technology += int(v)
		if f.Technology < 0 {
			f.Technology = 0
		}
		if f.Technology > 1000 {
			f.Technology = 1000
		}
	}
	if v, ok := toInt64(eff["stability_delta"]); ok {
		f.Stability += int(v)
		if f.Stability < 0 {
			f.Stability = 0
		}
		if f.Stability > 1000 {
			f.Stability = 1000
		}
	}
}

func evalPredicate(p any, ctx map[string]any) bool {
	m, ok := p.(map[string]any)
	if !ok {
		return false
	}
	if field, ok := m["field"].(string); ok {
		op := normalizeOp(strFromAny(m["operator"]))
		if op == "" {
			op = normalizeOp(strFromAny(m["op"]))
		}
		val := m["value"]
		actual := ctx[field]
		return compareValues(actual, op, val)
	}
	for _, key := range []string{"and", "all"} {
		if v, ok := m[key]; ok {
			arr, _ := v.([]any)
			if len(arr) == 0 {
				return true
			}
			for _, x := range arr {
				if !evalPredicate(x, ctx) {
					return false
				}
			}
			return true
		}
	}
	for _, key := range []string{"or", "any"} {
		if v, ok := m[key]; ok {
			arr, _ := v.([]any)
			if len(arr) == 0 {
				return false
			}
			for _, x := range arr {
				if evalPredicate(x, ctx) {
					return true
				}
			}
			return false
		}
	}
	return false
}

func compareValues(actual any, op string, expected any) bool {
	af := toFloat(actual)
	ef := toFloat(expected)
	switch op {
	case ">":
		return af > ef
	case ">=":
		return af >= ef
	case "<":
		return af < ef
	case "<=":
		return af <= ef
	case "==", "=":
		as, aok := actual.(string)
		es, eok := expected.(string)
		if aok && eok {
			return as == es
		}
		return af == ef
	case "!=", "ne":
		as, aok := actual.(string)
		es, eok := expected.(string)
		if aok && eok {
			return as != es
		}
		return af != ef
	}
	return false
}

func toFloat(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case float32:
		return float64(t)
	case int:
		return float64(t)
	case int64:
		return float64(t)
	case json.Number:
		f, _ := t.Float64()
		return f
	case bool:
		if t {
			return 1
		}
		return 0
	case string:
		// try parse
	}
	return 0
}

func toInt64Default(v any) int64 {
	f, ok := toInt64(v)
	if !ok {
		return int64(toFloat(v))
	}
	return f
}

func intFromAny(v any) int {
	f, _ := toInt64(v)
	if f == 0 {
		return int(toFloat(v))
	}
	return int(f)
}

func strFromAny(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func CanonicalStateJSON(s State) ([]byte, error) {
	type f struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		Population int64  `json:"population"`
		Food       int64  `json:"food"`
		Energy     int64  `json:"energy"`
		Materials  int64  `json:"materials"`
		Technology int    `json:"technology"`
		Stability  int    `json:"stability"`
	}
	type r struct {
		Source string `json:"source"`
		Target string `json:"target"`
		Score  int    `json:"score"`
		Status string `json:"status"`
	}
	type canon struct {
		Tick          int `json:"tick"`
		Factions      []f `json:"factions"`
		Relationships []r `json:"relationships"`
	}
	c := canon{Tick: s.Tick}
	factions := append([]FactionState(nil), s.Factions...)
	sort.Slice(factions, func(i, j int) bool { return factions[i].ID < factions[j].ID })
	for _, fs := range factions {
		c.Factions = append(c.Factions, f{
			ID: fs.ID, Name: fs.Name, Population: fs.Population, Food: fs.Food,
			Energy: fs.Energy, Materials: fs.Materials, Technology: fs.Technology, Stability: fs.Stability,
		})
	}
	rels := append([]RelationshipState(nil), s.Relationships...)
	sort.Slice(rels, func(i, j int) bool {
		if rels[i].Source != rels[j].Source {
			return rels[i].Source < rels[j].Source
		}
		return rels[i].Target < rels[j].Target
	})
	for _, rs := range rels {
		c.Relationships = append(c.Relationships, r{Source: rs.Source, Target: rs.Target, Score: rs.Score, Status: rs.Status})
	}
	if c.Factions == nil {
		c.Factions = []f{}
	}
	if c.Relationships == nil {
		c.Relationships = []r{}
	}
	b, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	return b, nil
}

func StateHash(s State) (string, error) {
	b, err := CanonicalStateJSON(s)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}

func StateFromMap(m map[string]any) State {
	s := State{}
	if v, ok := m["tick"].(float64); ok {
		s.Tick = int(v)
	}
	if v, ok := m["tick"].(json.Number); ok {
		f, _ := v.Float64()
		s.Tick = int(f)
	}
	if arr, ok := m["factions"].([]any); ok {
		for _, x := range arr {
			fm, _ := x.(map[string]any)
			fs := FactionState{}
			fs.ID, _ = fm["id"].(string)
			fs.Name, _ = fm["name"].(string)
			fs.Population = int64(toFloat(fm["population"]))
			fs.Food = int64(toFloat(fm["food"]))
			fs.Energy = int64(toFloat(fm["energy"]))
			fs.Materials = int64(toFloat(fm["materials"]))
			fs.Technology = int(toFloat(fm["technology"]))
			fs.Stability = int(toFloat(fm["stability"]))
			if pm, ok := fm["prod_modifiers"].(map[string]any); ok {
				fs.ProdModifiers = pm
			}
			if cm, ok := fm["cons_modifiers"].(map[string]any); ok {
				fs.ConsModifiers = cm
			}
			s.Factions = append(s.Factions, fs)
		}
	}
	if arr, ok := m["relationships"].([]any); ok {
		for _, x := range arr {
			rm, _ := x.(map[string]any)
			rs := RelationshipState{}
			rs.Source, _ = rm["source"].(string)
			rs.Target, _ = rm["target"].(string)
			rs.Score = int(toFloat(rm["score"]))
			rs.Status, _ = rm["status"].(string)
			s.Relationships = append(s.Relationships, rs)
		}
	}
	return s
}

func StateToMap(s State) map[string]any {
	factions := []any{}
	for _, f := range s.Factions {
		factions = append(factions, map[string]any{
			"id": f.ID, "name": f.Name, "population": f.Population, "food": f.Food,
			"energy": f.Energy, "materials": f.Materials, "technology": f.Technology,
			"stability": f.Stability, "prod_modifiers": f.ProdModifiers, "cons_modifiers": f.ConsModifiers,
		})
	}
	rels := []any{}
	for _, r := range s.Relationships {
		rels = append(rels, map[string]any{"source": r.Source, "target": r.Target, "score": r.Score, "status": r.Status})
	}
	return map[string]any{"tick": s.Tick, "factions": factions, "relationships": rels}
}

func ValidatePredicateWrapper(p any) error {
	return validatePredicate(p)
}

// ValidateFactionValues exported helper
func ValidateFactionValues(pop, food, energy, materials int64, tech, stab int) error {
	if pop < 0 {
		return fmt.Errorf("population must be >=0")
	}
	if food < 0 {
		return fmt.Errorf("food must be >=0")
	}
	if energy < 0 {
		return fmt.Errorf("energy must be >=0")
	}
	if materials < 0 {
		return fmt.Errorf("materials must be >=0")
	}
	if tech < 0 || tech > 1000 {
		return fmt.Errorf("technology out of range")
	}
	if stab < 0 || stab > 1000 {
		return fmt.Errorf("stability out of range")
	}
	return nil
}
