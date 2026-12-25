package sim

import (
	"math"
	"sort"
)

type MetricDelta struct {
	BaselineValue  int64    `json:"baseline_value"`
	CompareValue   int64    `json:"compare_value"`
	AbsoluteDiff   int64    `json:"absolute_diff"`
	PercentageDiff *float64 `json:"percentage_diff"` // nil when baseline_value == 0 (never NaN/Inf)
}

type TimelineSnapshotSeries struct {
	Tick       int64           `json:"tick"`
	StateHash  string          `json:"state_hash"`
	Summary    SnapshotSummary `json:"summary"`
	EventCount int             `json:"event_count"`
}

type TimelineInput struct {
	TimelineID       string                   `json:"timeline_id"`
	Name             string                   `json:"name"`
	ParentTimelineID *string                  `json:"parent_timeline_id,omitempty"`
	ForkTick         int64                    `json:"fork_tick"`
	CurrentTick      int64                    `json:"current_tick"`
	LatestState      State                    `json:"latest_state"`
	LatestHash       string                   `json:"latest_hash"`
	LatestSummary    SnapshotSummary          `json:"latest_summary"`
	ExecutedEvents   []ExecutionRecord        `json:"executed_events"`
	Series           []TimelineSnapshotSeries `json:"series"`
}

type FactionComparisonRow struct {
	StableKey  string                 `json:"stable_key"`
	Name       string                 `json:"name"`
	ByTimeline map[string]*Faction    `json:"by_timeline"`
	Deltas     map[string]FactionDiff `json:"deltas"` // keyed by timeline_id compared to baseline
}

type FactionDiff struct {
	Population MetricDelta `json:"population"`
	Food       MetricDelta `json:"food"`
	Energy     MetricDelta `json:"energy"`
	Materials  MetricDelta `json:"materials"`
	Technology MetricDelta `json:"technology"`
	Stability  MetricDelta `json:"stability"`
}

type TimelineSummaryDiff struct {
	TimelineID     string      `json:"timeline_id"`
	Name           string      `json:"name"`
	CurrentTick    MetricDelta `json:"current_tick"`
	ExecutedEvents MetricDelta `json:"executed_events"`
	Population     MetricDelta `json:"population"`
	Food           MetricDelta `json:"food"`
	Energy         MetricDelta `json:"energy"`
	Materials      MetricDelta `json:"materials"`
	AvgTechnology  MetricDelta `json:"avg_technology"`
	AvgStability   MetricDelta `json:"avg_stability"`
}

type DivergencePoint struct {
	TimelineA          string `json:"timeline_a"`
	TimelineB          string `json:"timeline_b"`
	StructuralForkTick *int64 `json:"structural_fork_tick,omitempty"`
	FirstStateDiffTick *int64 `json:"first_state_diff_tick,omitempty"`
	Reason             string `json:"reason"`
}

type ChartPoint struct {
	Tick   int64                      `json:"tick"`
	Values map[string]SnapshotSummary `json:"values"`
}

type ComparisonResult struct {
	BaselineTimelineID string                 `json:"baseline_timeline_id"`
	Timelines          []TimelineOverview     `json:"timelines"`
	SummaryDiffs       []TimelineSummaryDiff  `json:"summary_diffs"`
	FactionComparisons []FactionComparisonRow `json:"faction_comparisons"`
	DivergencePoints   []DivergencePoint      `json:"divergence_points"`
	ChartSeries        []ChartPoint           `json:"chart_series"`
}

type TimelineOverview struct {
	TimelineID       string            `json:"timeline_id"`
	Name             string            `json:"name"`
	ParentTimelineID *string           `json:"parent_timeline_id,omitempty"`
	ForkTick         int64             `json:"fork_tick"`
	CurrentTick      int64             `json:"current_tick"`
	LatestHash       string            `json:"latest_hash"`
	LatestSummary    SnapshotSummary   `json:"latest_summary"`
	ExecutedEvents   []ExecutionRecord `json:"executed_events"`
}

func ComputeMetricDelta(base, target int64) MetricDelta {
	diff := target - base
	var pct *float64
	if base != 0 {
		val := (float64(diff) / float64(base)) * 100.0
		if !math.IsNaN(val) && !math.IsInf(val, 0) {
			rounded := math.Round(val*100) / 100
			pct = &rounded
		}
	}
	return MetricDelta{
		BaselineValue:  base,
		CompareValue:   target,
		AbsoluteDiff:   diff,
		PercentageDiff: pct,
	}
}

func CompareTimelines(inputs []TimelineInput) ComparisonResult {
	if len(inputs) == 0 {
		return ComparisonResult{}
	}
	base := inputs[0]
	overviews := make([]TimelineOverview, 0, len(inputs))
	for _, in := range inputs {
		overviews = append(overviews, TimelineOverview{
			TimelineID:       in.TimelineID,
			Name:             in.Name,
			ParentTimelineID: in.ParentTimelineID,
			ForkTick:         in.ForkTick,
			CurrentTick:      in.CurrentTick,
			LatestHash:       in.LatestHash,
			LatestSummary:    in.LatestSummary,
			ExecutedEvents:   in.ExecutedEvents,
		})
	}

	summaryDiffs := make([]TimelineSummaryDiff, 0, len(inputs))
	for _, in := range inputs {
		summaryDiffs = append(summaryDiffs, TimelineSummaryDiff{
			TimelineID:     in.TimelineID,
			Name:           in.Name,
			CurrentTick:    ComputeMetricDelta(base.CurrentTick, in.CurrentTick),
			ExecutedEvents: ComputeMetricDelta(int64(len(base.ExecutedEvents)), int64(len(in.ExecutedEvents))),
			Population:     ComputeMetricDelta(base.LatestSummary.TotalPopulation, in.LatestSummary.TotalPopulation),
			Food:           ComputeMetricDelta(base.LatestSummary.TotalFood, in.LatestSummary.TotalFood),
			Energy:         ComputeMetricDelta(base.LatestSummary.TotalEnergy, in.LatestSummary.TotalEnergy),
			Materials:      ComputeMetricDelta(base.LatestSummary.TotalMaterials, in.LatestSummary.TotalMaterials),
			AvgTechnology:  ComputeMetricDelta(base.LatestSummary.AvgTechnology, in.LatestSummary.AvgTechnology),
			AvgStability:   ComputeMetricDelta(base.LatestSummary.AvgStability, in.LatestSummary.AvgStability),
		})
	}

	// Collect all faction keys across timelines
	factionKeyMap := make(map[string]string)
	byTimelineFaction := make(map[string]map[string]Faction)
	for _, in := range inputs {
		m := make(map[string]Faction, len(in.LatestState.Factions))
		for _, f := range in.LatestState.Factions {
			factionKeyMap[f.StableKey] = f.Name
			m[f.StableKey] = f
		}
		byTimelineFaction[in.TimelineID] = m
	}
	keys := make([]string, 0, len(factionKeyMap))
	for k := range factionKeyMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	factionRows := make([]FactionComparisonRow, 0, len(keys))
	for _, key := range keys {
		row := FactionComparisonRow{
			StableKey:  key,
			Name:       factionKeyMap[key],
			ByTimeline: make(map[string]*Faction, len(inputs)),
			Deltas:     make(map[string]FactionDiff, len(inputs)),
		}
		baseF, hasBase := byTimelineFaction[base.TimelineID][key]
		for _, in := range inputs {
			if f, ok := byTimelineFaction[in.TimelineID][key]; ok {
				fCopy := f
				row.ByTimeline[in.TimelineID] = &fCopy
				if hasBase {
					row.Deltas[in.TimelineID] = FactionDiff{
						Population: ComputeMetricDelta(baseF.Population, f.Population),
						Food:       ComputeMetricDelta(baseF.Food, f.Food),
						Energy:     ComputeMetricDelta(baseF.Energy, f.Energy),
						Materials:  ComputeMetricDelta(baseF.Materials, f.Materials),
						Technology: ComputeMetricDelta(baseF.Technology, f.Technology),
						Stability:  ComputeMetricDelta(baseF.Stability, f.Stability),
					}
				}
			}
		}
		factionRows = append(factionRows, row)
	}

	// Divergence points vs baseline
	divergences := make([]DivergencePoint, 0, len(inputs)-1)
	baseSeries := indexSeries(base.Series)
	for i := 1; i < len(inputs); i++ {
		other := inputs[i]
		otherSeries := indexSeries(other.Series)
		dp := DivergencePoint{
			TimelineA: base.TimelineID,
			TimelineB: other.TimelineID,
		}
		if other.ParentTimelineID != nil && *other.ParentTimelineID == base.TimelineID {
			ft := other.ForkTick
			dp.StructuralForkTick = &ft
		} else if base.ParentTimelineID != nil && *base.ParentTimelineID == other.TimelineID {
			ft := base.ForkTick
			dp.StructuralForkTick = &ft
		} else if base.ParentTimelineID != nil && other.ParentTimelineID != nil && *base.ParentTimelineID == *other.ParentTimelineID {
			ft := minInt64(base.ForkTick, other.ForkTick)
			dp.StructuralForkTick = &ft
		}

		// Find earliest tick present in both series where state_hash differs, or earliest tick where one ended
		ticks := unionSortedTicks(baseSeries, otherSeries)
		var firstDiff *int64
		reason := "States remain identical across shared ticks"
		for _, t := range ticks {
			sA, okA := baseSeries[t]
			sB, okB := otherSeries[t]
			if okA && okB {
				if sA.StateHash != sB.StateHash {
					tt := t
					firstDiff = &tt
					reason = "Canonical state hash diverged"
					break
				}
			} else {
				tt := t
				firstDiff = &tt
				reason = "Timeline tick lengths differ"
				break
			}
		}
		dp.FirstStateDiffTick = firstDiff
		dp.Reason = reason
		divergences = append(divergences, dp)
	}

	// Build unified chart series
	allTicksMap := make(map[int64]bool)
	seriesLookup := make(map[string]map[int64]TimelineSnapshotSeries, len(inputs))
	for _, in := range inputs {
		m := indexSeries(in.Series)
		seriesLookup[in.TimelineID] = m
		for t := range m {
			allTicksMap[t] = true
		}
	}
	allTicks := make([]int64, 0, len(allTicksMap))
	for t := range allTicksMap {
		allTicks = append(allTicks, t)
	}
	sort.Slice(allTicks, func(i, j int) bool { return allTicks[i] < allTicks[j] })

	chartSeries := make([]ChartPoint, 0, len(allTicks))
	for _, t := range allTicks {
		pt := ChartPoint{
			Tick:   t,
			Values: make(map[string]SnapshotSummary),
		}
		for _, in := range inputs {
			if s, ok := seriesLookup[in.TimelineID][t]; ok {
				pt.Values[in.TimelineID] = s.Summary
			}
		}
		chartSeries = append(chartSeries, pt)
	}

	return ComparisonResult{
		BaselineTimelineID: base.TimelineID,
		Timelines:          overviews,
		SummaryDiffs:       summaryDiffs,
		FactionComparisons: factionRows,
		DivergencePoints:   divergences,
		ChartSeries:        chartSeries,
	}
}

func indexSeries(s []TimelineSnapshotSeries) map[int64]TimelineSnapshotSeries {
	m := make(map[int64]TimelineSnapshotSeries, len(s))
	for _, item := range s {
		m[item.Tick] = item
	}
	return m
}

func unionSortedTicks(a, b map[int64]TimelineSnapshotSeries) []int64 {
	m := make(map[int64]bool, len(a)+len(b))
	for t := range a {
		m[t] = true
	}
	for t := range b {
		m[t] = true
	}
	out := make([]int64, 0, len(m))
	for t := range m {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}
