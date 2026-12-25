package sim

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
)

// Step executes exactly one deterministic tick from state using cfg.
// It never mutates its input. The returned slice lists effects applied in this tick.
func Step(state State, cfg Config) (State, []Execution, error) {
	if err := ValidateState(state); err != nil {
		return State{}, nil, fmt.Errorf("invalid state: %w", err)
	}
	if err := ValidateConfig(cfg, state); err != nil {
		return State{}, nil, fmt.Errorf("invalid config: %w", err)
	}
	next := cloneState(state)
	next.Tick = state.Tick + 1
	if next.Tick > MaxTick {
		return State{}, nil, fmt.Errorf("tick limit exceeded")
	}
	executed := make(map[string]bool, len(next.ExecutedEventIDs))
	for _, id := range next.ExecutedEventIDs {
		executed[id] = true
	}
	var records []Execution

	// 2. Scheduled events in stable identifier order.
	scheduled := make([]Event, 0, len(cfg.Events))
	for _, e := range cfg.Events {
		if e.Trigger.Type == TriggerScheduled && e.Trigger.Tick == next.Tick && !executed[e.ID] {
			scheduled = append(scheduled, e)
		}
	}
	sort.Slice(scheduled, func(i, j int) bool { return scheduled[i].ID < scheduled[j].ID })
	for _, e := range scheduled {
		if err := applyEffects(&next, e.Effects); err != nil {
			return State{}, nil, fmt.Errorf("scheduled event %q: %w", e.ID, err)
		}
		markExecuted(&next, executed, e.ID)
		records = append(records, Execution{
			EventID: e.ID, EventName: e.Name, Source: TriggerScheduled, Effects: cloneEffects(e.Effects),
		})
	}

	// 3-7. Production, consumption, shortage, population and stability.
	// The population at the start of the production phase is captured once and
	// used for both production and consumption for every faction.
	for i := range next.Factions {
		f := &next.Factions[i]
		pop := f.Population
		techBonusBP := clamp64(f.Technology*cfg.Rules.TechnologyProductionBonusPerPointBPS, -10000, 10000)

		foodProd := applyModifier(safeMul(pop, cfg.Rules.FoodProductionPerPopulation),
			safeBP(f.ProductionModifiers.Food+techBonusBP))
		energyProd := applyModifier(safeMul(pop, cfg.Rules.EnergyProductionPerPopulation),
			safeBP(f.ProductionModifiers.Energy+techBonusBP))
		materialsProd := applyModifier(safeMul(floorDiv10(pop), cfg.Rules.MaterialsProductionPerTenPopulation),
			safeBP(f.ProductionModifiers.Materials+techBonusBP))

		foodCons := applyModifier(safeMul(pop, cfg.Rules.FoodConsumptionPerPopulation),
			safeBP(f.ConsumptionModifiers.Food))
		energyCons := applyModifier(safeMul(pop, cfg.Rules.EnergyConsumptionPerPopulation),
			safeBP(f.ConsumptionModifiers.Energy))

		availableFood := clamp64(safeAdd(f.Food, foodProd), 0, MaxResource)
		availableEnergy := clamp64(safeAdd(f.Energy, energyProd), 0, MaxResource)
		f.Food = clamp64(safeSub(availableFood, foodCons), 0, MaxResource)
		f.Energy = clamp64(safeSub(availableEnergy, energyCons), 0, MaxResource)
		f.Materials = clamp64(safeAdd(f.Materials, materialsProd), 0, MaxResource)

		// Step 6. Population change uses the production-phase population.
		if availableFood < foodCons || availableEnergy < energyCons {
			decline := floorBasisPoints(pop, cfg.Rules.ShortagePopulationDeclineBasisPoints)
			f.Population = clamp64(safeSub(pop, decline), 0, MaxResource)
		} else {
			growth := floorBasisPoints(pop, cfg.Rules.PopulationGrowthBasisPoints)
			f.Population = clamp64(safeAdd(pop, growth), 0, MaxResource)
		}

		// Step 7. Stability update.
		if availableFood < foodCons || availableEnergy < energyCons {
			f.Stability = clamp64(safeSub(f.Stability, cfg.Rules.ShortageStabilityPenalty), 0, 1000)
		} else {
			recovery := safeAdd(cfg.Rules.NormalStabilityRecovery,
				clamp64(safeMul(f.Technology, cfg.Rules.TechnologyStabilityBonusPerPointBPS), 0, 1000))
			f.Stability = clamp64(safeAdd(f.Stability, recovery), 0, 1000)
		}
	}
	// 8. Evaluate conditional events once, then conditional rules once in
	// (priority ASC, id ASC) order. No recursive re-evaluation occurs.
	type candidate struct {
		id      string
		name    string
		source  string
		once    bool
		onceKey string
		pred    Predicate
		effects []Effect
		prio    int64
	}
	var eventCandidates, ruleCandidates []candidate
	for _, e := range cfg.Events {
		if e.Trigger.Type == TriggerConditional && e.Trigger.Predicate != nil && !executed[e.ID] {
			eventCandidates = append(eventCandidates, candidate{
				id: e.ID, name: e.Name, source: TriggerConditional,
				once: e.Trigger.Once, onceKey: e.ID,
				pred: *e.Trigger.Predicate, effects: e.Effects,
			})
		}
	}
	sort.Slice(eventCandidates, func(i, j int) bool { return eventCandidates[i].id < eventCandidates[j].id })
	for _, cr := range cfg.Rules.ConditionalRules {
		key := "rule:" + cr.ID
		if cr.Once && executed[key] {
			continue
		}
		ruleCandidates = append(ruleCandidates, candidate{
			id: cr.ID, name: cr.Name, source: "conditional_rule",
			once: cr.Once, onceKey: key,
			pred: cr.Predicate, effects: cr.Effects, prio: cr.Priority,
		})
	}
	sort.Slice(ruleCandidates, func(i, j int) bool {
		if ruleCandidates[i].prio != ruleCandidates[j].prio {
			return ruleCandidates[i].prio < ruleCandidates[j].prio
		}
		return ruleCandidates[i].id < ruleCandidates[j].id
	})

	for _, c := range append(eventCandidates, ruleCandidates...) {
		ok, err := EvalPredicate(c.pred, next)
		if err != nil {
			return State{}, nil, fmt.Errorf("predicate %q: %w", c.id, err)
		}
		if !ok {
			continue
		}
		if err := applyEffects(&next, c.effects); err != nil {
			return State{}, nil, fmt.Errorf("conditional %q: %w", c.id, err)
		}
		if c.once {
			markExecuted(&next, executed, c.onceKey)
		}
		records = append(records, Execution{
			EventID: c.id, EventName: c.name, Source: c.source, Effects: cloneEffects(c.effects),
		})
	}

	// Explicit deterministic PRNG state advancement (SplitMix64).
	next.RNGState = Uint64(splitMix64(uint64(next.RNGState)))
	SortFactions(next.Factions)
	SortRelationships(next.Relationships)
	sort.Strings(next.ExecutedEventIDs)
	if err := ValidateState(next); err != nil {
		return State{}, nil, fmt.Errorf("produced invalid state at tick %d: %w", next.Tick, err)
	}
	return next, records, nil
}

// Replay reproduces a sequence of ticks from the initial state.
func Replay(initial State, cfg Config, ticks int) (State, error) {
	if ticks < 0 || ticks > MaxTick {
		return State{}, fmt.Errorf("invalid replay tick count")
	}
	state := cloneState(initial)
	for i := 0; i < ticks; i++ {
		next, _, err := Step(state, cfg)
		if err != nil {
			return State{}, err
		}
		state = next
	}
	return state, nil
}

// CanonicalBytes returns the canonical JSON serialization of a state.
// Format: compact JSON of the CanonicalState struct (fixed field order),
// with factions sorted by id, relationships sorted by (source, target), and
// executed_event_ids sorted lexicographically. Database identifiers, timestamps
// and operational metadata are excluded.
func CanonicalBytes(s State) ([]byte, error) {
	c := cloneState(s)
	SortFactions(c.Factions)
	SortRelationships(c.Relationships)
	sort.Strings(c.ExecutedEventIDs)
	return json.Marshal(c)
}

// Hash returns the lowercase hex SHA-256 digest of CanonicalBytes(s).
func Hash(s State) (string, error) {
	b, err := CanonicalBytes(s)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

func applyEffects(s *State, effects []Effect) error {
	for _, e := range effects {
		switch e.Resource {
		case "food", "energy", "materials", "population", "technology", "stability":
			idx := -1
			for i := range s.Factions {
				if s.Factions[i].ID == e.TargetFactionID {
					idx = i
					break
				}
			}
			if idx < 0 {
				return fmt.Errorf("unknown faction %q", e.TargetFactionID)
			}
			f := &s.Factions[idx]
			switch e.Resource {
			case "food":
				f.Food = clamp64(safeAdd(f.Food, e.Delta), 0, MaxResource)
			case "energy":
				f.Energy = clamp64(safeAdd(f.Energy, e.Delta), 0, MaxResource)
			case "materials":
				f.Materials = clamp64(safeAdd(f.Materials, e.Delta), 0, MaxResource)
			case "population":
				f.Population = clamp64(safeAdd(f.Population, e.Delta), 0, MaxResource)
			case "technology":
				f.Technology = clamp64(safeAdd(f.Technology, e.Delta), 0, 1000)
			case "stability":
				f.Stability = clamp64(safeAdd(f.Stability, e.Delta), 0, 1000)
			}
		case "relationship":
			idx := -1
			for i := range s.Relationships {
				if s.Relationships[i].SourceFactionID == e.SourceFactionID &&
					s.Relationships[i].TargetFactionID == e.DestinationFactionID {
					idx = i
					break
				}
			}
			if idx < 0 {
				return fmt.Errorf("unknown relationship %q -> %q", e.SourceFactionID, e.DestinationFactionID)
			}
			r := &s.Relationships[idx]
			r.Score = clamp64(safeAdd(r.Score, e.Delta), -100, 100)
			r.Status = StatusForScore(r.Score)
		default:
			return fmt.Errorf("unknown effect resource %q", e.Resource)
		}
	}
	return nil
}

func markExecuted(s *State, seen map[string]bool, id string) {
	if !seen[id] {
		seen[id] = true
		s.ExecutedEventIDs = append(s.ExecutedEventIDs, id)
	}
}

func cloneState(s State) State {
	out := s
	if s.Factions != nil {
		out.Factions = append([]Faction{}, s.Factions...)
	}
	if s.Relationships != nil {
		out.Relationships = append([]Relationship{}, s.Relationships...)
	}
	if s.ExecutedEventIDs != nil {
		out.ExecutedEventIDs = append([]string{}, s.ExecutedEventIDs...)
	}
	return out
}

func cloneEffects(effects []Effect) []Effect {
	if effects == nil {
		return []Effect{}
	}
	return append([]Effect(nil), effects...)
}

func clamp64(v, lo, hi int64) int64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func safeBP(v int64) int64 { return clamp64(v, -10000, 10000) }

func safeAdd(a, b int64) int64 {
	bi := new(big.Int).Add(big.NewInt(a), big.NewInt(b))
	max := big.NewInt(MaxResource)
	min := big.NewInt(-MaxResource)
	if bi.Cmp(max) > 0 {
		return MaxResource
	}
	if bi.Cmp(min) < 0 {
		return -MaxResource
	}
	return bi.Int64()
}

func safeSub(a, b int64) int64 { return safeAdd(a, -b) }

func safeMul(a, b int64) int64 {
	bi := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
	max := big.NewInt(MaxResource)
	min := big.NewInt(-MaxResource)
	if bi.Cmp(max) > 0 {
		return MaxResource
	}
	if bi.Cmp(min) < 0 {
		return -MaxResource
	}
	return bi.Int64()
}

func floorDiv10(v int64) int64 {
	if v < 0 {
		return -((-v + 9) / 10)
	}
	return v / 10
}

func floorBasisPoints(value, bp int64) int64 {
	bi := new(big.Int).Mul(big.NewInt(value), big.NewInt(bp))
	bi.Div(bi, big.NewInt(10000))
	if bi.Cmp(big.NewInt(MaxResource)) > 0 {
		return MaxResource
	}
	if bi.Cmp(big.NewInt(-MaxResource)) < 0 {
		return -MaxResource
	}
	return bi.Int64()
}

// applyModifier computes base + floor(base * bp / 10000) without overflow.
func applyModifier(base, bp int64) int64 {
	delta := new(big.Int).Mul(big.NewInt(base), big.NewInt(bp))
	delta.Div(delta, big.NewInt(10000))
	total := new(big.Int).Add(big.NewInt(base), delta)
	if total.Sign() <= 0 {
		return 0
	}
	if total.Cmp(big.NewInt(MaxResource)) > 0 {
		return MaxResource
	}
	return total.Int64()
}

func seedToRNG(seed int64) Uint64 {
	// SplitMix64 mixing of the seed with a fixed constant.
	return Uint64(splitMix64(uint64(seed) ^ 0x9e3779b97f4a7c15))
}

func splitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	z := x
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}
