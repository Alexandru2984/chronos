package engine

import "math"

// Metrics holds aggregate universe metrics at a tick.
type Metrics struct {
	Population int64 `json:"population"`
	Food       int64 `json:"food"`
	Energy     int64 `json:"energy"`
	Materials  int64 `json:"materials"`
	Technology int64 `json:"technology"`
	Stability  int64 `json:"stability"`
}

// StateMetrics sums faction metrics of a state.
func StateMetrics(s State) Metrics {
	var m Metrics
	for _, f := range s.Factions {
		m.Population += f.Population
		m.Food += f.Food
		m.Energy += f.Energy
		m.Materials += f.Materials
		m.Technology += f.Technology
		m.Stability += f.Stability
	}
	return m
}

// MetricDelta describes the absolute and percentage difference between two values.
// PercentageDifference is nil when the baseline is zero (undefined denominator).
type MetricDelta struct {
	Baseline             int64    `json:"baseline"`
	Other                int64    `json:"other"`
	AbsoluteDifference   int64    `json:"absolute_difference"`
	PercentageDifference *float64 `json:"percentage_difference"`
}

// Delta computes a safe metric delta, never producing NaN or Infinity.
func Delta(baseline, other int64) MetricDelta {
	d := MetricDelta{Baseline: baseline, Other: other, AbsoluteDifference: other - baseline}
	if baseline != 0 {
		pct := (float64(other) - float64(baseline)) / math.Abs(float64(baseline)) * 100
		if !math.IsNaN(pct) && !math.IsInf(pct, 0) {
			d.PercentageDifference = &pct
		}
	}
	return d
}
