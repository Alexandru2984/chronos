// Package compare computes deterministic, NaN-free comparisons between timelines.
package compare

import (
	"sort"

	"chronos/backend/internal/sim"
)

type StatePoint struct {
	Tick      int64  `json:"tick"`
	StateHash string `json:"state_hash"`
	State     sim.State `json:"state"`
}

type EventRecord struct {
	EventID   string `json:"event_id"`
	EventName string `json:"event_name"`
	Tick      int64  `json:"tick"`
	Source    string `json:"source"`
}

type TimelineData struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	CurrentTick int64       `json:"current_tick"`
	Snapshots []StatePoint  `json:"snapshots"`
	Events    []EventRecord `json:"events"`
}

type MetricDiff struct {
	FactionID string   `json:"faction_id"`
	FactionName string `json:"faction_name"`
	Metric    string   `json:"metric"`
	Base      int64    `json:"base"`
	Other     int64    `json:"other"`
	Absolute  int64    `json:"absolute"`
	Percent   *float64 `json:"percent"` // nil when base == 0 (undefined)
}

type EventDifference struct {
	EventID   string `json:"event_id"`
	EventName string `json:"event_name"`
	BaseTick  *int64 `json:"base_tick"`
	OtherTick *int64 `json:"other_tick"`
}

type Pairwise struct {
	BaseTimelineID  string           `json:"base_timeline_id"`
	OtherTimelineID string           `json:"other_timeline_id"`
	ComparedTick    int64            `json:"compared_tick"`
	DivergenceTick  *int64           `json:"divergence_tick"`
	Metrics         []MetricDiff     `json:"metrics"`
	Events          []EventDifference `json:"events"`
}

type SeriesPoint struct {
	Tick       int64  `json:"tick"`
	TimelineID string `json:"timeline_id"`
	Population int64  `json:"population"`
	Food       int64  `json:"food"`
	Energy     int64  `json:"energy"`
	Materials  int64  `json:"materials"`
	Technology int64  `json:"technology"`
	Stability  int64  `json:"stability"`
}

type Result struct {
	ComparedTick int64         `json:"compared_tick"`
	Timelines    []TimelineData `json:"timelines"`
	Pairs        []Pairwise    `json:"pairs"`
	Series       []SeriesPoint `json:"series"`
}

var metricFields = []string{"population", "food", "energy", "materials", "technology", "stability"}

// Compute builds a complete comparison from loaded timeline histories.
func Compute(inputs []TimelineData, requestedTick *int64) Result {
	result := Result{Timelines: inputs, Pairs: []Pairwise{}, Series: []SeriesPoint{}}
	if len(inputs) < 2 {
		return result
	}
	minTick := inputs[0].CurrentTick
	for _, in := range inputs[1:] {
		if in.CurrentTick < minTick {
			minTick = in.CurrentTick
		}
	}
	if requestedTick != nil && *requestedTick >= 0 && *requestedTick < minTick {
		minTick = *requestedTick
	}
	result.ComparedTick = minTick

	byTick := make([]map[int64]StatePoint, len(inputs))
	for i, in := range inputs {
		m := make(map[int64]StatePoint, len(in.Snapshots))
		for _, sp := range in.Snapshots {
			m[sp.Tick] = sp
		}
		byTick[i] = m
		for _, sp := range in.Snapshots {
			pop, food, energy, materials, tech, stab := totals(sp.State)
			result.Series = append(result.Series, SeriesPoint{
				Tick: sp.Tick, TimelineID: in.ID, Population: pop, Food: food,
				Energy: energy, Materials: materials, Technology: tech, Stability: stab,
			})
		}
	}
	sort.Slice(result.Series, func(i, j int) bool {
		if result.Series[i].Tick != result.Series[j].Tick {
			return result.Series[i].Tick < result.Series[j].Tick
		}
		return result.Series[i].TimelineID < result.Series[j].TimelineID
	})

	base := inputs[0]
	baseEvents := eventIndex(base.Events)
	for j := 1; j < len(inputs); j++ {
		other := inputs[j]
		pair := Pairwise{
			BaseTimelineID: base.ID, OtherTimelineID: other.ID, ComparedTick: minTick,
			Metrics: []MetricDiff{}, Events: []EventDifference{},
		}
		// First tick where canonical state hashes differ.
		for tick := int64(0); tick <= minTick; tick++ {
			b, okB := byTick[0][tick]
			o, okO := byTick[j][tick]
			if okB && okO && b.StateHash != o.StateHash {
				t := tick
				pair.DivergenceTick = &t
				break
			}
		}
		if bs, ok := byTick[0][minTick]; ok {
			if os, ok := byTick[j][minTick]; ok {
				baseFac := factionIndex(bs.State.Factions)
				otherFac := factionIndex(os.State.Factions)
				ids := make([]string, 0, len(baseFac))
				for id := range baseFac {
					ids = append(ids, id)
				}
				for id := range otherFac {
					if _, ok := baseFac[id]; !ok {
						ids = append(ids, id)
					}
				}
				sort.Strings(ids)
				for _, id := range ids {
					b, hasB := baseFac[id]
					o, hasO := otherFac[id]
					name := ""
					if hasB {
						name = b.Name
					} else if hasO {
						name = o.Name
					}
					for _, metric := range metricFields {
						bv, ov := fieldValue(b, metric, hasB), fieldValue(o, metric, hasO)
						diff := safeDiff(ov, bv)
						var pct *float64
						if bv != 0 {
							p := float64(diff) / float64(abs64(bv)) * 100.0
							pct = &p
						}
						pair.Metrics = append(pair.Metrics, MetricDiff{
							FactionID: id, FactionName: name, Metric: metric,
							Base: bv, Other: ov, Absolute: diff, Percent: pct,
						})
					}
				}
			}
		}
		otherEvents := eventIndex(other.Events)
		ids := make([]string, 0, len(baseEvents)+len(otherEvents))
		seen := map[string]bool{}
		for id := range baseEvents {
			ids, seen[id] = append(ids, id), true
		}
		for id := range otherEvents {
			if !seen[id] {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		for _, id := range ids {
			b, okB := baseEvents[id]
			o, okO := otherEvents[id]
			if okB && okO && b.Tick == o.Tick && b.EventName == o.EventName {
				continue
			}
			var bt, ot *int64
			name := ""
			if okB {
				t := b.Tick
				bt, name = &t, b.EventName
			}
			if okO {
				t := o.Tick
				ot, name = &t, o.EventName
			}
			pair.Events = append(pair.Events, EventDifference{
				EventID: id, EventName: name, BaseTick: bt, OtherTick: ot,
			})
		}
		result.Pairs = append(result.Pairs, pair)
	}
	return result
}

func totals(s sim.State) (int64, int64, int64, int64, int64, int64) {
	var pop, food, energy, materials, tech, stab int64
	for _, f := range s.Factions {
		pop = safeAdd(pop, f.Population)
		food = safeAdd(food, f.Food)
		energy = safeAdd(energy, f.Energy)
		materials = safeAdd(materials, f.Materials)
		tech = safeAdd(tech, f.Technology)
		stab = safeAdd(stab, f.Stability)
	}
	return pop, food, energy, materials, tech, stab
}

func factionIndex(fs []sim.Faction) map[string]sim.Faction {
	m := make(map[string]sim.Faction, len(fs))
	for _, f := range fs {
		m[f.ID] = f
	}
	return m
}

func eventIndex(es []EventRecord) map[string]EventRecord {
	m := make(map[string]EventRecord, len(es))
	for _, e := range es {
		m[e.EventID] = e
	}
	return m
}

func fieldValue(f sim.Faction, field string, present bool) int64 {
	if !present {
		return 0
	}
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

func safeAdd(a, b int64) int64 {
	if a > (1<<62)-b {
		return 1 << 62
	}
	return a + b
}

func safeDiff(a, b int64) int64 {
	return safeAdd(a, -b)
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
