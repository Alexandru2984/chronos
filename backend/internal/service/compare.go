package service

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"chronos/internal/sim"
)

const (
	maxCompared       = 6
	comparisonPoints  = 300
	comparisonHistory = 200
)

// CompareInput selects the timelines; the first is the baseline.
type CompareInput struct {
	TimelineIDs []uuid.UUID `json:"timelineIds"`
	// Tick limits the compared state; each timeline uses min(tick, current).
	Tick *int64 `json:"tick"`
}

// ComparedTimeline is one column of a comparison.
type ComparedTimeline struct {
	Timeline       Timeline          `json:"timeline"`
	Tick           int64             `json:"tick"`
	Hash           string            `json:"hash"`
	Totals         sim.Totals        `json:"totals"`
	State          sim.State         `json:"state"`
	ExecutionCount int64             `json:"executionCount"`
	Executions     []sim.Execution   `json:"executions"`
	Series         []SnapshotSummary `json:"series"`
}

// MetricRow compares one metric for one faction, or for totals (faction "").
type MetricRow struct {
	Faction string `json:"faction"`
	Metric  string `json:"metric"`
	// Values, Absolute and Percent are parallel to the timelines. Entries are
	// null when the faction is missing or the ratio is undefined.
	Values   []*int64   `json:"values"`
	Absolute []*int64   `json:"absolute"`
	Percent  []*float64 `json:"percent"`
}

// ParamChange is a rule parameter that differs from the baseline.
type ParamChange struct {
	Parameter string `json:"parameter"`
	Baseline  int64  `json:"baseline"`
	Other     int64  `json:"other"`
}

// Divergence explains where and why a timeline departs from the baseline.
type Divergence struct {
	TimelineID       uuid.UUID  `json:"timelineId"`
	CommonAncestorID *uuid.UUID `json:"commonAncestorId"`
	LineageForkTick  *int64     `json:"lineageForkTick"`
	// FirstDivergentTick is null if the overlapping history is identical.
	FirstDivergentTick *int64          `json:"firstDivergentTick"`
	BaselineEvents     []sim.Execution `json:"baselineEvents"` // at the divergent tick, only in the baseline
	OtherEvents        []sim.Execution `json:"otherEvents"`    // at the divergent tick, only in this timeline
	ParamChanges       []ParamChange   `json:"paramChanges"`
	RulesOnlyBaseline  []string        `json:"rulesOnlyBaseline"`
	RulesOnlyOther     []string        `json:"rulesOnlyOther"`
	RulesChanged       []string        `json:"rulesChanged"`
	EventsOnlyBaseline []string        `json:"eventsOnlyBaseline"`
	EventsOnlyOther    []string        `json:"eventsOnlyOther"`
	SeedChanged        bool            `json:"seedChanged"`
}

// Comparison is the result of comparing timelines.
type Comparison struct {
	Timelines   []ComparedTimeline     `json:"timelines"`
	Factions    map[string]FactionMeta `json:"factions"`
	Metrics     []MetricRow            `json:"metrics"`
	Divergences []Divergence           `json:"divergences"`
}

var comparedMetrics = []string{"population", "food", "energy", "materials", "technology", "stability"}

func factionMetric(f sim.FactionState, metric string) int64 {
	return map[string]int64{
		"population": f.Population, "food": f.Food, "energy": f.Energy,
		"materials": f.Materials, "technology": f.Technology, "stability": f.Stability,
	}[metric]
}

func totalMetric(t sim.Totals, metric string) int64 {
	return map[string]int64{
		"population": t.Population, "food": t.Food, "energy": t.Energy,
		"materials": t.Materials, "technology": t.Technology, "stability": t.Stability,
	}[metric]
}

// percentDifference is nil when the baseline is zero, so the result can never
// be NaN or infinite.
func percentDifference(base, value int64) *float64 {
	if base == 0 {
		return nil
	}
	p := math.Round(float64(value-base)/math.Abs(float64(base))*10000) / 100
	return &p
}

func metricRow(faction, metric string, values []*int64) MetricRow {
	row := MetricRow{Faction: faction, Metric: metric, Values: values,
		Absolute: make([]*int64, len(values)), Percent: make([]*float64, len(values))}
	for i, v := range values {
		if v == nil || values[0] == nil {
			continue
		}
		diff := *v - *values[0]
		row.Absolute[i] = &diff
		row.Percent[i] = percentDifference(*values[0], *v)
	}
	return row
}

func comparisonMetrics(timelines []ComparedTimeline, factions []string) []MetricRow {
	rows := []MetricRow{}
	for _, metric := range comparedMetrics {
		values := make([]*int64, len(timelines))
		for i, t := range timelines {
			v := totalMetric(t.Totals, metric)
			values[i] = &v
		}
		rows = append(rows, metricRow("", metric, values))
	}
	values := make([]*int64, len(timelines))
	for i, t := range timelines {
		v := t.ExecutionCount
		values[i] = &v
	}
	rows = append(rows, metricRow("", "executedEvents", values))
	values = make([]*int64, len(timelines))
	for i, t := range timelines {
		v := t.Timeline.CurrentTick
		values[i] = &v
	}
	rows = append(rows, metricRow("", "currentTick", values))
	for _, faction := range factions {
		for _, metric := range comparedMetrics {
			values := make([]*int64, len(timelines))
			for i, t := range timelines {
				for _, f := range t.State.Factions {
					if f.Key == faction {
						v := factionMetric(f, metric)
						values[i] = &v
					}
				}
			}
			rows = append(rows, metricRow(faction, metric, values))
		}
	}
	return rows
}

// commonAncestor returns the deepest timeline shared by two lineages and the
// tick up to which both inherited it.
func commonAncestor(a, b []segment) (*uuid.UUID, *int64) {
	shared := -1
	for i := 0; i < min(len(a), len(b)) && a[i].id == b[i].id; i++ {
		shared = i
	}
	if shared < 0 {
		return nil, nil
	}
	// The branches leave the ancestor where the earlier of them forked.
	var tick *int64
	for _, lineage := range [][]segment{a, b} {
		if shared+1 >= len(lineage) {
			continue
		}
		fork := lineage[shared+1].forkTick
		for _, s := range lineage[shared+1:] {
			fork = min(fork, s.forkTick)
		}
		if tick == nil || fork < *tick {
			tick = &fork
		}
	}
	id := a[shared].id
	return &id, tick
}

func differences(base, other sim.Config, d *Divergence) {
	d.ParamChanges, d.RulesOnlyBaseline, d.RulesOnlyOther, d.RulesChanged = []ParamChange{}, []string{}, []string{}, []string{}
	d.EventsOnlyBaseline, d.EventsOnlyOther = []string{}, []string{}
	d.SeedChanged = base.Seed != other.Seed

	var x, y map[string]int64
	bx, _ := json.Marshal(base.Params)
	by, _ := json.Marshal(other.Params)
	_ = json.Unmarshal(bx, &x)
	_ = json.Unmarshal(by, &y)
	for name, value := range x {
		if y[name] != value {
			d.ParamChanges = append(d.ParamChanges, ParamChange{Parameter: name, Baseline: value, Other: y[name]})
		}
	}
	slices.SortFunc(d.ParamChanges, func(a, b ParamChange) int { return strings.Compare(a.Parameter, b.Parameter) })

	rules := map[string]string{}
	for _, r := range base.Rules {
		data, _ := json.Marshal(r)
		rules[r.ID] = string(data)
	}
	for _, r := range other.Rules {
		data, _ := json.Marshal(r)
		before, ok := rules[r.ID]
		switch {
		case !ok:
			d.RulesOnlyOther = append(d.RulesOnlyOther, r.ID)
		case before != string(data):
			d.RulesChanged = append(d.RulesChanged, r.ID)
		}
		delete(rules, r.ID)
	}
	for id := range rules {
		d.RulesOnlyBaseline = append(d.RulesOnlyBaseline, id)
	}

	events := map[string]bool{}
	for _, e := range base.Events {
		events[e.ID] = true
	}
	for _, e := range other.Events {
		if !events[e.ID] {
			d.EventsOnlyOther = append(d.EventsOnlyOther, e.ID)
		}
		delete(events, e.ID)
	}
	for id := range events {
		d.EventsOnlyBaseline = append(d.EventsOnlyBaseline, id)
	}
	for _, list := range [][]string{d.RulesOnlyBaseline, d.RulesOnlyOther, d.RulesChanged, d.EventsOnlyBaseline, d.EventsOnlyOther} {
		slices.Sort(list)
	}
}

func onlyIn(a, b []sim.Execution) []sim.Execution {
	seen := map[string]bool{}
	for _, x := range b {
		seen[executionFingerprint(x)] = true
	}
	out := []sim.Execution{}
	for _, x := range a {
		if !seen[executionFingerprint(x)] {
			out = append(out, x)
		}
	}
	return out
}

// Compare contrasts two or more timelines of one universe.
func (s *Service) Compare(ctx context.Context, userID uuid.UUID, in CompareInput) (result Comparison, err error) {
	ids := in.TimelineIDs
	if len(ids) < 2 || len(ids) > maxCompared {
		return result, invalidField("timelineIds", "select between 2 and 6 timelines")
	}
	for i, id := range ids {
		if slices.Contains(ids[:i], id) {
			return result, invalidField("timelineIds", "timelines must be distinct")
		}
	}
	if in.Tick != nil && *in.Tick < 0 {
		return result, invalidField("tick", "must not be negative")
	}
	err = s.readTx(ctx, func(tx pgx.Tx) error {
		result = Comparison{Factions: map[string]FactionMeta{}, Divergences: []Divergence{}}
		var universe uuid.UUID
		lineages := make([][]segment, len(ids))
		for i, id := range ids {
			a, err := timelineAccess(ctx, tx, userID, id)
			if err != nil {
				return err
			}
			if i > 0 && a.UniverseID != universe {
				return invalidField("timelineIds", "timelines must belong to the same universe")
			}
			universe = a.UniverseID

			t, err := getTimeline(ctx, tx, id)
			if err != nil {
				return err
			}
			for key, meta := range t.Factions {
				if _, ok := result.Factions[key]; !ok {
					result.Factions[key] = meta
				}
			}
			c := ComparedTimeline{Timeline: t, Tick: t.CurrentTick}
			if in.Tick != nil {
				c.Tick = min(*in.Tick, t.CurrentTick)
			}
			if c.State, c.Hash, err = loadState(ctx, tx, id, c.Tick); err != nil {
				return err
			}
			c.Totals = c.State.Totals()
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM event_executions WHERE timeline_id = $1 AND tick <= $2`, id, c.Tick).
				Scan(&c.ExecutionCount); err != nil {
				return err
			}
			if c.Executions, err = loadExecutions(ctx, tx, id, 0, c.Tick, comparisonHistory); err != nil {
				return err
			}
			if c.Series, _, err = snapshotSeries(ctx, tx, id, 0, c.Tick, comparisonPoints, false); err != nil {
				return err
			}
			result.Timelines = append(result.Timelines, c)
			if lineages[i], err = loadLineage(ctx, tx, id); err != nil {
				return err
			}
		}

		factions := make([]string, 0, len(result.Factions))
		for key := range result.Factions {
			factions = append(factions, key)
		}
		slices.Sort(factions)
		result.Metrics = comparisonMetrics(result.Timelines, factions)

		base := lineages[0][len(lineages[0])-1]
		for i := 1; i < len(ids); i++ {
			d := Divergence{TimelineID: ids[i], BaselineEvents: []sim.Execution{}, OtherEvents: []sim.Execution{}}
			d.CommonAncestorID, d.LineageForkTick = commonAncestor(lineages[0], lineages[i])
			if err := tx.QueryRow(ctx, `SELECT min(a.tick) FROM snapshots a JOIN snapshots b ON b.timeline_id = $2 AND b.tick = a.tick
				WHERE a.timeline_id = $1 AND a.hash <> b.hash`, ids[0], ids[i]).Scan(&d.FirstDivergentTick); err != nil {
				return err
			}
			if tick := d.FirstDivergentTick; tick != nil {
				mine, err := loadExecutions(ctx, tx, ids[0], *tick, *tick, sim.MaxEvents)
				if err != nil {
					return err
				}
				theirs, err := loadExecutions(ctx, tx, ids[i], *tick, *tick, sim.MaxEvents)
				if err != nil {
					return err
				}
				d.BaselineEvents, d.OtherEvents = onlyIn(mine, theirs), onlyIn(theirs, mine)
			}
			differences(base.config, lineages[i][len(lineages[i])-1].config, &d)
			result.Divergences = append(result.Divergences, d)
		}
		return nil
	})
	return result, err
}
