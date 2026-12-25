package engine

import (
	"math"
	"sort"

	"github.com/chronos/backend/internal/domain"
)

type MetricDiff struct {
	Base          int64    `json:"base"`
	Target        int64    `json:"target"`
	AbsoluteDiff  int64    `json:"absolute_diff"`
	PercentDiff   *float64 `json:"percent_diff"` // nil when base == 0 (never NaN or Infinity)
}

type FactionComparison struct {
	Key        string     `json:"key"`
	Name       string     `json:"name"`
	Population MetricDiff `json:"population"`
	Food       MetricDiff `json:"food"`
	Energy     MetricDiff `json:"energy"`
	Materials  MetricDiff `json:"materials"`
	Technology MetricDiff `json:"technology"`
	Stability  MetricDiff `json:"stability"`
}

type TimelineSeriesPoint struct {
	Tick            int64  `json:"tick"`
	StateHash       string `json:"state_hash"`
	TotalPopulation int64  `json:"total_population"`
	TotalFood       int64  `json:"total_food"`
	TotalEnergy     int64  `json:"total_energy"`
	TotalMaterials  int64  `json:"total_materials"`
	AvgTechnology   int64  `json:"avg_technology"`
	AvgStability    int64  `json:"avg_stability"`
}

type ComparedTimelineData struct {
	TimelineID     string                  `json:"timeline_id"`
	Name           string                  `json:"name"`
	CurrentTick    int64                   `json:"current_tick"`
	ComparedTick   int64                   `json:"compared_tick"`
	StateHash      string                  `json:"state_hash"`
	Summary        domain.SnapshotSummary  `json:"summary"`
	State          domain.SimulationState  `json:"state"`
	Series         []TimelineSeriesPoint   `json:"series"`
	ExecutedEvents []domain.EventExecution `json:"executed_events"`
}

type PairwiseComparison struct {
	BaseTimelineID   string              `json:"base_timeline_id"`
	TargetTimelineID string              `json:"target_timeline_id"`
	DivergenceTick   *int64              `json:"divergence_tick"`
	Population       MetricDiff          `json:"population"`
	Food             MetricDiff          `json:"food"`
	Energy           MetricDiff          `json:"energy"`
	Materials        MetricDiff          `json:"materials"`
	AvgTechnology    MetricDiff          `json:"avg_technology"`
	AvgStability     MetricDiff          `json:"avg_stability"`
	CurrentTick      MetricDiff          `json:"current_tick"`
	ExecutedEvents   MetricDiff          `json:"executed_events"`
	Factions         []FactionComparison `json:"factions"`
}

type ComparisonResult struct {
	Timelines   []ComparedTimelineData `json:"timelines"`
	Comparisons []PairwiseComparison   `json:"comparisons"`
}

func ComputeMetricDiff(base, target int64) MetricDiff {
	diff := target - base
	var pct *float64
	if base != 0 {
		v := (float64(diff) / float64(base)) * 100.0
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			rounded := math.Round(v*100) / 100
			pct = &rounded
		}
	}
	return MetricDiff{
		Base:         base,
		Target:       target,
		AbsoluteDiff: diff,
		PercentDiff:  pct,
	}
}

func CompareTimelines(items []ComparedTimelineData) ComparisonResult {
	res := ComparisonResult{
		Timelines:   items,
		Comparisons: make([]PairwiseComparison, 0),
	}
	if len(items) < 2 {
		return res
	}
	base := items[0]
	for i := 1; i < len(items); i++ {
		target := items[i]
		res.Comparisons = append(res.Comparisons, comparePair(base, target))
	}
	return res
}

func comparePair(base, target ComparedTimelineData) PairwiseComparison {
	pc := PairwiseComparison{
		BaseTimelineID:   base.TimelineID,
		TargetTimelineID: target.TimelineID,
		DivergenceTick:   findDivergenceTick(base.Series, target.Series),
		Population:       ComputeMetricDiff(base.Summary.TotalPopulation, target.Summary.TotalPopulation),
		Food:             ComputeMetricDiff(base.Summary.TotalFood, target.Summary.TotalFood),
		Energy:           ComputeMetricDiff(base.Summary.TotalEnergy, target.Summary.TotalEnergy),
		Materials:        ComputeMetricDiff(base.Summary.TotalMaterials, target.Summary.TotalMaterials),
		AvgTechnology:    ComputeMetricDiff(base.Summary.AvgTechnology, target.Summary.AvgTechnology),
		AvgStability:     ComputeMetricDiff(base.Summary.AvgStability, target.Summary.AvgStability),
		CurrentTick:      ComputeMetricDiff(base.CurrentTick, target.CurrentTick),
		ExecutedEvents:   ComputeMetricDiff(int64(len(base.ExecutedEvents)), int64(len(target.ExecutedEvents))),
	}

	baseFactions := make(map[string]domain.FactionState, len(base.State.Factions))
	targetFactions := make(map[string]domain.FactionState, len(target.State.Factions))
	keySet := make(map[string]bool)
	for _, f := range base.State.Factions {
		baseFactions[f.Key] = f
		keySet[f.Key] = true
	}
	for _, f := range target.State.Factions {
		targetFactions[f.Key] = f
		keySet[f.Key] = true
	}
	keys := make([]string, 0, len(keySet))
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	pc.Factions = make([]FactionComparison, 0, len(keys))
	for _, k := range keys {
		bf := baseFactions[k]
		tf := targetFactions[k]
		name := bf.Name
		if name == "" {
			name = tf.Name
		}
		pc.Factions = append(pc.Factions, FactionComparison{
			Key:        k,
			Name:       name,
			Population: ComputeMetricDiff(bf.Population, tf.Population),
			Food:       ComputeMetricDiff(bf.Food, tf.Food),
			Energy:     ComputeMetricDiff(bf.Energy, tf.Energy),
			Materials:  ComputeMetricDiff(bf.Materials, tf.Materials),
			Technology: ComputeMetricDiff(bf.Technology, tf.Technology),
			Stability:  ComputeMetricDiff(bf.Stability, tf.Stability),
		})
	}

	return pc
}

func findDivergenceTick(a, b []TimelineSeriesPoint) *int64 {
	bByTick := make(map[int64]string, len(b))
	for _, pt := range b {
		bByTick[pt.Tick] = pt.StateHash
	}
	for _, pt := range a {
		if otherHash, ok := bByTick[pt.Tick]; ok {
			if pt.StateHash != otherHash {
				t := pt.Tick
				return &t
			}
		}
	}
	return nil
}
