package compare

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"

	"chronos/backend/internal/domain"
	"chronos/backend/internal/engine"
	"chronos/backend/internal/store"
)

// Request defines the input to CompareTimelines.
type Request struct {
	TimelineIDs []string `json:"timeline_ids"`
	AtTick      *int64   `json:"at_tick,omitempty"`
}

// ComputeDelta calculates absolute and mathematically safe percentage differences without ever producing NaN or Inf.
func ComputeDelta(baseline, value int64) domain.MetricDelta {
	diff := engine.SafeSub(value, baseline)
	if baseline == 0 {
		return domain.MetricDelta{
			Baseline:          baseline,
			Value:             value,
			AbsoluteDiff:      diff,
			PercentageDiff:    nil,
			PercentageDefined: false,
		}
	}
	pct := (float64(diff) / math.Abs(float64(baseline))) * 100.0
	if math.IsNaN(pct) || math.IsInf(pct, 0) {
		return domain.MetricDelta{
			Baseline:          baseline,
			Value:             value,
			AbsoluteDiff:      diff,
			PercentageDiff:    nil,
			PercentageDefined: false,
		}
	}
	rounded := math.Round(pct*100) / 100
	return domain.MetricDelta{
		Baseline:          baseline,
		Value:             value,
		AbsoluteDiff:      diff,
		PercentageDiff:    &rounded,
		PercentageDefined: true,
	}
}

// CompareTimelines compares two or more timelines, computing deltas, divergence points,
// historical chart series, and side-by-side faction states.
func CompareTimelines(ctx context.Context, st store.Store, userID string, req Request) (domain.ComparisonResult, error) {
	if len(req.TimelineIDs) < 2 {
		return domain.ComparisonResult{}, fmt.Errorf("%w: at least two timeline_ids are required for comparison", store.ErrValidation)
	}
	if len(req.TimelineIDs) > 8 {
		return domain.ComparisonResult{}, fmt.Errorf("%w: maximum 8 timelines can be compared simultaneously", store.ErrValidation)
	}
	if req.AtTick != nil && *req.AtTick < 0 {
		return domain.ComparisonResult{}, fmt.Errorf("%w: at_tick must be >= 0", store.ErrValidation)
	}

	seen := make(map[string]bool, len(req.TimelineIDs))
	for _, id := range req.TimelineIDs {
		if id == "" {
			return domain.ComparisonResult{}, fmt.Errorf("%w: timeline_id cannot be empty", store.ErrValidation)
		}
		if seen[id] {
			return domain.ComparisonResult{}, fmt.Errorf("%w: duplicate timeline_id %q in comparison", store.ErrValidation, id)
		}
		seen[id] = true
	}

	type loadedTimeline struct {
		timeline      domain.Timeline
		snapshots     []domain.Snapshot
		snapByTick    map[int64]domain.Snapshot
		inspectedSnap domain.Snapshot
		executions    []domain.EventExecutionRecord
	}

	loaded := make([]loadedTimeline, len(req.TimelineIDs))
	var maxInspectedTick int64

	for i, tid := range req.TimelineIDs {
		tl, _, err := st.GetTimelineForUser(ctx, tid, userID)
		if err != nil {
			return domain.ComparisonResult{}, err
		}
		targetTick := tl.CurrentTick
		if req.AtTick != nil && *req.AtTick < targetTick {
			targetTick = *req.AtTick
		}
		snaps, err := st.ListSnapshotsRange(ctx, tid, userID, 0, targetTick)
		if err != nil {
			return domain.ComparisonResult{}, err
		}
		if len(snaps) == 0 {
			return domain.ComparisonResult{}, fmt.Errorf("timeline %s has no committed snapshots", tid)
		}
		byTick := make(map[int64]domain.Snapshot, len(snaps))
		for _, sp := range snaps {
			byTick[sp.Tick] = sp
		}
		inspected := snaps[len(snaps)-1]
		if sp, ok := byTick[targetTick]; ok {
			inspected = sp
		}
		if inspected.Tick > maxInspectedTick {
			maxInspectedTick = inspected.Tick
		}

		execs, err := st.ListEventExecutions(ctx, tid, userID)
		if err != nil {
			return domain.ComparisonResult{}, err
		}
		var filteredExecs []domain.EventExecutionRecord
		for _, ex := range execs {
			if ex.ExecutedTick <= inspected.Tick {
				filteredExecs = append(filteredExecs, ex)
			}
		}
		if filteredExecs == nil {
			filteredExecs = []domain.EventExecutionRecord{}
		}

		loaded[i] = loadedTimeline{
			timeline:      tl,
			snapshots:     snaps,
			snapByTick:    byTick,
			inspectedSnap: inspected,
			executions:    filteredExecs,
		}
	}

	base := loaded[0]
	baseSum := engine.SummarizeSnapshot(base.inspectedSnap)

	allFactionIDsMap := make(map[string]string) // id -> name
	entries := make([]domain.TimelineComparisonEntry, len(loaded))

	for i, item := range loaded {
		sum := engine.SummarizeSnapshot(item.inspectedSnap)
		factionMap := make(map[string]domain.CanonicalFaction, len(item.inspectedSnap.State.Factions))
		for _, f := range item.inspectedSnap.State.Factions {
			factionMap[f.ID] = f
			if _, exists := allFactionIDsMap[f.ID]; !exists {
				allFactionIDsMap[f.ID] = f.Name
			}
		}

		var divTick *int64
		var divReason string
		if i > 0 {
			divTick, divReason = detectDivergence(base.timeline, base.snapByTick, base.executions, item.timeline, item.snapByTick, item.executions)
		}

		entries[i] = domain.TimelineComparisonEntry{
			TimelineID:       item.timeline.ID,
			TimelineName:     item.timeline.Name,
			ParentTimelineID: item.timeline.ParentTimelineID,
			ForkTick:         item.timeline.ForkTick,
			CurrentTick:      item.timeline.CurrentTick,
			InspectedTick:    item.inspectedSnap.Tick,
			StateHash:        item.inspectedSnap.StateHash,
			DivergenceTick:   divTick,
			DivergenceReason: divReason,
			Population:       ComputeDelta(baseSum.TotalPopulation, sum.TotalPopulation),
			Food:             ComputeDelta(baseSum.TotalFood, sum.TotalFood),
			Energy:           ComputeDelta(baseSum.TotalEnergy, sum.TotalEnergy),
			Materials:        ComputeDelta(baseSum.TotalMaterials, sum.TotalMaterials),
			Technology:       ComputeDelta(baseSum.AverageTech, sum.AverageTech),
			Stability:        ComputeDelta(baseSum.AverageStability, sum.AverageStability),
			ExecutedEvents:   ComputeDelta(int64(len(base.executions)), int64(len(item.executions))),
			CurrentTickDelta: ComputeDelta(base.timeline.CurrentTick, item.timeline.CurrentTick),
			RecentExecutions: item.executions,
			Factions:         factionMap,
		}
	}

	// Build deterministic side-by-side faction comparison table.
	factionIDs := make([]string, 0, len(allFactionIDsMap))
	for id := range allFactionIDsMap {
		factionIDs = append(factionIDs, id)
	}
	slices.Sort(factionIDs)

	factionComparisons := make([]domain.FactionSideBySide, len(factionIDs))
	for idx, fid := range factionIDs {
		baseFaction := entries[0].Factions[fid]
		perTL := make([]domain.FactionTimelineComparison, len(entries))
		for j, ent := range entries {
			f, ok := ent.Factions[fid]
			perTL[j] = domain.FactionTimelineComparison{
				TimelineID: ent.TimelineID,
				Present:    ok,
				Shortage:   f.Shortage,
				Population: ComputeDelta(baseFaction.Population, f.Population),
				Food:       ComputeDelta(baseFaction.Food, f.Food),
				Energy:     ComputeDelta(baseFaction.Energy, f.Energy),
				Materials:  ComputeDelta(baseFaction.Materials, f.Materials),
				Technology: ComputeDelta(baseFaction.Technology, f.Technology),
				Stability:  ComputeDelta(baseFaction.Stability, f.Stability),
			}
		}
		factionComparisons[idx] = domain.FactionSideBySide{
			FactionID:   fid,
			FactionName: allFactionIDsMap[fid],
			PerTimeline: perTL,
		}
	}

	// Build historical time-series from tick 0..maxInspectedTick.
	series := make([]domain.ComparisonTimeSeriesPoint, 0, maxInspectedTick+1)
	for t := int64(0); t <= maxInspectedTick; t++ {
		pt := domain.ComparisonTimeSeriesPoint{
			Tick:       t,
			Population: make(map[string]int64),
			Food:       make(map[string]int64),
			Energy:     make(map[string]int64),
			Materials:  make(map[string]int64),
			Technology: make(map[string]int64),
			Stability:  make(map[string]int64),
		}
		anyPresent := false
		for _, item := range loaded {
			sp, ok := item.snapByTick[t]
			if !ok {
				continue
			}
			anyPresent = true
			sm := engine.SummarizeSnapshot(sp)
			tid := item.timeline.ID
			pt.Population[tid] = sm.TotalPopulation
			pt.Food[tid] = sm.TotalFood
			pt.Energy[tid] = sm.TotalEnergy
			pt.Materials[tid] = sm.TotalMaterials
			pt.Technology[tid] = sm.AverageTech
			pt.Stability[tid] = sm.AverageStability
		}
		if anyPresent {
			series = append(series, pt)
		}
	}
	slices.SortFunc(series, func(a, b domain.ComparisonTimeSeriesPoint) int {
		return cmp.Compare(a.Tick, b.Tick)
	})

	return domain.ComparisonResult{
		BaselineTimelineID: base.timeline.ID,
		RequestedTick:      req.AtTick,
		Timelines:          entries,
		FactionComparisons: factionComparisons,
		Series:             series,
	}, nil
}

func detectDivergence(
	baseTL domain.Timeline,
	baseSnaps map[int64]domain.Snapshot,
	baseExecs []domain.EventExecutionRecord,
	otherTL domain.Timeline,
	otherSnaps map[int64]domain.Snapshot,
	otherExecs []domain.EventExecutionRecord,
) (*int64, string) {
	maxCommon := baseTL.CurrentTick
	if otherTL.CurrentTick < maxCommon {
		maxCommon = otherTL.CurrentTick
	}

	var lastMatching *int64
	var firstDiffTick *int64
	for t := int64(0); t <= maxCommon; t++ {
		bSp, bOK := baseSnaps[t]
		oSp, oOK := otherSnaps[t]
		if !bOK || !oOK {
			break
		}
		if bSp.StateHash == oSp.StateHash {
			tCopy := t
			lastMatching = &tCopy
		} else {
			dCopy := t
			firstDiffTick = &dCopy
			break
		}
	}

	if firstDiffTick == nil {
		if baseTL.CurrentTick != otherTL.CurrentTick {
			return lastMatching, fmt.Sprintf("Identical through tick %d; different simulation lengths (%d vs %d)", maxCommon, baseTL.CurrentTick, otherTL.CurrentTick)
		}
		return lastMatching, "Identical canonical state across all compared ticks"
	}

	if lastMatching == nil {
		zero := int64(0)
		return &zero, "Diverged at initial tick 0 configuration"
	}

	diffTick := *firstDiffTick
	for _, ex := range otherExecs {
		if ex.ExecutedTick == diffTick {
			return lastMatching, fmt.Sprintf("Diverged after tick %d due to event %q (%s) at tick %d", *lastMatching, ex.EventName, ex.EventID, diffTick)
		}
	}
	for _, ex := range baseExecs {
		if ex.ExecutedTick == diffTick {
			return lastMatching, fmt.Sprintf("Diverged after tick %d (baseline executed event %q at tick %d)", *lastMatching, ex.EventName, diffTick)
		}
	}
	return lastMatching, fmt.Sprintf("Diverged after tick %d due to modified simulation rules at tick %d", *lastMatching, diffTick)
}
