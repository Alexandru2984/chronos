package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"chronos/internal/engine"
	"chronos/internal/store"
)

const maxCompareHistoryTicks int64 = 5000

var (
	errCompareInvalid  = errors.New("invalid comparison request")
	errCompareNotFound = errors.New("timeline not found")
)

type compareRequest struct {
	TimelineIDs []uuid.UUID `json:"timeline_ids"`
	Tick        *int64      `json:"tick"`
}

type compareExecution struct {
	EventID string `json:"event_id"`
	Tick    int64  `json:"tick"`
}

type comparePoint struct {
	Tick           int64           `json:"tick"`
	Metrics        engine.Metrics  `json:"metrics"`
	ExecutedEvents int             `json:"executed_events"`
}

type compareFaction struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Population int64  `json:"population"`
	Food       int64  `json:"food"`
	Energy     int64  `json:"energy"`
	Materials  int64  `json:"materials"`
	Technology int64  `json:"technology"`
	Stability  int64  `json:"stability"`
}

type compareTimelineSummary struct {
	TimelineID       uuid.UUID        `json:"timeline_id"`
	UniverseID       uuid.UUID        `json:"universe_id"`
	Name             string           `json:"name"`
	ParentTimelineID *uuid.UUID       `json:"parent_timeline_id"`
	ForkTick         int64            `json:"fork_tick"`
	CurrentTick      int64            `json:"current_tick"`
	CompareTick      int64            `json:"compare_tick"`
	AtCompareTick    comparePoint     `json:"at_compare_tick"`
	Current          comparePoint     `json:"current"`
	Factions         []compareFaction `json:"factions"`
}

type comparePointDiff struct {
	BaselineTick   int64                         `json:"baseline_tick"`
	OtherTick      int64                         `json:"other_tick"`
	Metrics        map[string]engine.MetricDelta `json:"metrics"`
	CommonEvents   int                           `json:"common_events"`
}

type entityMetricDiff struct {
	Baseline             *int64   `json:"baseline"`
	Other                *int64   `json:"other"`
	AbsoluteDifference   *int64   `json:"absolute_difference"`
	PercentageDifference *float64 `json:"percentage_difference"`
}

type entityDiff struct {
	FactionID    string                      `json:"faction_id"`
	NameBaseline *string                     `json:"name_baseline"`
	NameOther    *string                     `json:"name_other"`
	Metrics      map[string]entityMetricDiff `json:"metrics"`
}

type comparePair struct {
	BaselineTimelineID        uuid.UUID         `json:"baseline_timeline_id"`
	TimelineID                uuid.UUID         `json:"timeline_id"`
	AtCompareTick             comparePointDiff  `json:"at_compare_tick"`
	Current                   comparePointDiff  `json:"current"`
	DivergenceTick            *int64            `json:"divergence_tick"`
	ExecutionsOnlyInBaseline  []compareExecution `json:"executions_only_in_baseline"`
	ExecutionsOnlyInOther     []compareExecution `json:"executions_only_in_other"`
	EntityDifferences         []entityDiff      `json:"entity_differences"`
}

type compareSeriesPoint struct {
	Tick     int64                     `json:"tick"`
	Metrics  map[string]engine.Metrics `json:"metrics"`
}

type divergencePoint struct {
	BaselineTimelineID uuid.UUID `json:"baseline_timeline_id"`
	TimelineID         uuid.UUID `json:"timeline_id"`
	Tick               int64     `json:"tick"`
}

type compareResponse struct {
	CompareTick     int64                    `json:"compare_tick"`
	Timelines       []compareTimelineSummary `json:"timelines"`
	Comparisons     []comparePair            `json:"comparisons"`
	DivergencePoints []divergencePoint       `json:"divergence_points"`
	Series          []compareSeriesPoint     `json:"series"`
}

type timelineSnapshotSet struct {
	timeline  store.Timeline
	snapshots []store.Snapshot // ticks 0..compareTick
	byTick    map[int64]*engine.State
	hashByTick map[int64]string
	current   store.Snapshot
	execs     []store.EventExecution
	currentExecs int
}

func buildPointDiff(baselineTick, otherTick int64, baseMetrics, otherMetrics engine.Metrics, baseEvents, otherEvents int) comparePointDiff {
	return comparePointDiff{
		BaselineTick: baselineTick,
		OtherTick:    otherTick,
		Metrics: map[string]engine.MetricDelta{
			"population":      engine.Delta(baseMetrics.Population, otherMetrics.Population),
			"food":            engine.Delta(baseMetrics.Food, otherMetrics.Food),
			"energy":          engine.Delta(baseMetrics.Energy, otherMetrics.Energy),
			"materials":       engine.Delta(baseMetrics.Materials, otherMetrics.Materials),
			"technology":      engine.Delta(baseMetrics.Technology, otherMetrics.Technology),
			"stability":       engine.Delta(baseMetrics.Stability, otherMetrics.Stability),
			"executed_events": engine.Delta(int64(baseEvents), int64(otherEvents)),
			"current_tick":    engine.Delta(baselineTick, otherTick),
		},
	}
}

func execSetKey(ex store.EventExecution) string {
	return fmt.Sprintf("%s@%d", ex.EventStableID, ex.Tick)
}

func compareExecutions(base, other []store.EventExecution) (onlyBase, onlyOther []compareExecution, common int) {
	baseSet := map[string]bool{}
	otherSet := map[string]bool{}
	for _, ex := range base {
		baseSet[execSetKey(ex)] = true
	}
	for _, ex := range other {
		otherSet[execSetKey(ex)] = true
	}
	onlyBase = []compareExecution{}
	onlyOther = []compareExecution{}
	for _, ex := range base {
		key := execSetKey(ex)
		if otherSet[key] {
			common++
		} else if !containsExec(onlyBase, ex) {
			onlyBase = append(onlyBase, compareExecution{EventID: ex.EventStableID, Tick: ex.Tick})
		}
	}
	for _, ex := range other {
		key := execSetKey(ex)
		if !baseSet[key] && !containsExec(onlyOther, ex) {
			onlyOther = append(onlyOther, compareExecution{EventID: ex.EventStableID, Tick: ex.Tick})
		}
	}
	sort.Slice(onlyBase, func(i, j int) bool {
		if onlyBase[i].Tick != onlyBase[j].Tick {
			return onlyBase[i].Tick < onlyBase[j].Tick
		}
		return onlyBase[i].EventID < onlyBase[j].EventID
	})
	sort.Slice(onlyOther, func(i, j int) bool {
		if onlyOther[i].Tick != onlyOther[j].Tick {
			return onlyOther[i].Tick < onlyOther[j].Tick
		}
		return onlyOther[i].EventID < onlyOther[j].EventID
	})
	return onlyBase, onlyOther, common
}

func containsExec(list []compareExecution, ex store.EventExecution) bool {
	for _, e := range list {
		if e.EventID == ex.EventStableID && e.Tick == ex.Tick {
			return true
		}
	}
	return false
}

func int64Ptr(v int64) *int64 { return &v }

func buildEntityDiffs(baseState, otherState *engine.State) []entityDiff {
	baseMap := map[string]engine.FactionState{}
	otherMap := map[string]engine.FactionState{}
	idSet := map[string]bool{}
	if baseState != nil {
		for _, f := range baseState.Factions {
			baseMap[f.ID] = f
			idSet[f.ID] = true
		}
	}
	if otherState != nil {
		for _, f := range otherState.Factions {
			otherMap[f.ID] = f
			idSet[f.ID] = true
		}
	}
	ids := make([]string, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]entityDiff, 0, len(ids))
	metricValues := func(f engine.FactionState) map[string]int64 {
		return map[string]int64{
			"population": f.Population, "food": f.Food, "energy": f.Energy,
			"materials": f.Materials, "technology": f.Technology, "stability": f.Stability,
		}
	}
	metricOrder := []string{"population", "food", "energy", "materials", "technology", "stability"}
	for _, id := range ids {
		bf, bOK := baseMap[id]
		of, oOK := otherMap[id]
		ed := entityDiff{FactionID: id, Metrics: map[string]entityMetricDiff{}}
		if bOK {
			n := bf.Name
			ed.NameBaseline = &n
		}
		if oOK {
			n := of.Name
			ed.NameOther = &n
		}
		var bmVals, omVals map[string]int64
		if bOK {
			bmVals = metricValues(bf)
		}
		if oOK {
			omVals = metricValues(of)
		}
		for _, key := range metricOrder {
			var d entityMetricDiff
			if bOK {
				d.Baseline = int64Ptr(bmVals[key])
			}
			if oOK {
				d.Other = int64Ptr(omVals[key])
			}
			if d.Baseline != nil && d.Other != nil {
				abs := *d.Other - *d.Baseline
				d.AbsoluteDifference = &abs
				delta := engine.Delta(*d.Baseline, *d.Other)
				d.PercentageDifference = delta.PercentageDifference
			}
			ed.Metrics[key] = d
		}
		out = append(out, ed)
	}
	return out
}

func computeComparison(ctx context.Context, st *store.Store, timelines []store.Timeline, universeMap map[uuid.UUID]store.Universe, requestedTick *int64) (compareResponse, error) {
	if len(timelines) < 2 || len(timelines) > 8 {
		return compareResponse{}, fmt.Errorf("%w: timeline_ids must contain between 2 and 8 unique timelines", errCompareInvalid)
	}
	minTick := timelines[0].CurrentTick
	for _, t := range timelines[1:] {
		if t.CurrentTick < minTick {
			minTick = t.CurrentTick
		}
	}
	compareTick := minTick
	if requestedTick != nil {
		if *requestedTick < 0 || *requestedTick > minTick {
			return compareResponse{}, fmt.Errorf("%w: tick must be between 0 and the minimum current tick %d", errCompareInvalid, minTick)
		}
		compareTick = *requestedTick
	}
	if compareTick > maxCompareHistoryTicks {
		return compareResponse{}, fmt.Errorf("%w: comparison history is limited to %d ticks; specify an earlier tick", errCompareInvalid, maxCompareHistoryTicks)
	}

	sets := make([]timelineSnapshotSet, 0, len(timelines))
	for _, t := range timelines {
		snaps, err := st.ListSnapshots(ctx, t.ID, 0, compareTick, 0, true)
		if err != nil {
			return compareResponse{}, err
		}
		set := timelineSnapshotSet{timeline: t, snapshots: snaps, byTick: map[int64]*engine.State{}, hashByTick: map[int64]string{}}
		for i := range snaps {
			if snaps[i].State == nil {
				continue
			}
			set.byTick[snaps[i].Tick] = snaps[i].State
			set.hashByTick[snaps[i].Tick] = snaps[i].StateHash
		}
		cur, err := st.GetSnapshot(ctx, t.ID, t.CurrentTick)
		if err != nil || cur.State == nil {
			return compareResponse{}, fmt.Errorf("load current snapshot for timeline %s: %v", t.ID, err)
		}
		set.current = cur
		execs, err := st.ListExecutions(ctx, t.ID)
		if err != nil {
			return compareResponse{}, err
		}
		set.execs = execs
		for _, ex := range execs {
			if ex.Tick <= compareTick {
				set.currentExecs++
			}
		}
		sets = append(sets, set)
	}

	resp := compareResponse{
		CompareTick: compareTick,
		Timelines:   make([]compareTimelineSummary, 0, len(sets)),
		Comparisons: make([]comparePair, 0, len(sets)-1),
		Series:      make([]compareSeriesPoint, 0, compareTick+1),
		DivergencePoints: []divergencePoint{},
	}
	universeName := func(id uuid.UUID) string {
		if u, ok := universeMap[id]; ok {
			return u.Name
		}
		return ""
	}
	_ = universeName

	for i := range sets {
		set := &sets[i]
		stateAt := set.byTick[compareTick]
		if stateAt == nil {
			return compareResponse{}, fmt.Errorf("snapshot at tick %d missing for timeline %s", compareTick, set.timeline.ID)
		}
		execAt := 0
		for _, ex := range set.execs {
			if ex.Tick <= compareTick {
				execAt++
			}
		}
		curState := set.current.State
		summary := compareTimelineSummary{
			TimelineID: set.timeline.ID, UniverseID: set.timeline.UniverseID,
			Name: set.timeline.Name, ParentTimelineID: set.timeline.ParentTimelineID,
			ForkTick: set.timeline.ForkTick, CurrentTick: set.timeline.CurrentTick,
			CompareTick: compareTick,
			AtCompareTick: comparePoint{Tick: compareTick, Metrics: engine.StateMetrics(*stateAt), ExecutedEvents: execAt},
			Current: comparePoint{Tick: set.timeline.CurrentTick, Metrics: engine.StateMetrics(*curState), ExecutedEvents: len(set.execs)},
			Factions: make([]compareFaction, 0, len(stateAt.Factions)),
		}
		for _, f := range stateAt.Factions {
			summary.Factions = append(summary.Factions, compareFaction{
				ID: f.ID, Name: f.Name, Population: f.Population, Food: f.Food, Energy: f.Energy,
				Materials: f.Materials, Technology: f.Technology, Stability: f.Stability,
			})
		}
		resp.Timelines = append(resp.Timelines, summary)
	}

	// Historical series at 0..compareTick.
	for tick := int64(0); tick <= compareTick; tick++ {
		pt := compareSeriesPoint{Tick: tick, Metrics: map[string]engine.Metrics{}}
		for i := range sets {
			stateAt := sets[i].byTick[tick]
			if stateAt == nil {
				continue
			}
			pt.Metrics[sets[i].timeline.ID.String()] = engine.StateMetrics(*stateAt)
		}
		resp.Series = append(resp.Series, pt)
	}

	base := &sets[0]
	baseSummary := resp.Timelines[0]
	baseAtState := base.byTick[compareTick]
	baseCurState := base.current.State
	for i := 1; i < len(sets); i++ {
		other := &sets[i]
		otherSummary := resp.Timelines[i]
		pair := comparePair{
			BaselineTimelineID: baseSummary.TimelineID,
			TimelineID:         otherSummary.TimelineID,
			AtCompareTick: buildPointDiff(compareTick, compareTick,
				baseSummary.AtCompareTick.Metrics, otherSummary.AtCompareTick.Metrics,
				baseSummary.AtCompareTick.ExecutedEvents, otherSummary.AtCompareTick.ExecutedEvents),
			Current: buildPointDiff(baseSummary.CurrentTick, otherSummary.CurrentTick,
				baseSummary.Current.Metrics, otherSummary.Current.Metrics,
				baseSummary.Current.ExecutedEvents, otherSummary.Current.ExecutedEvents),
			EntityDifferences: buildEntityDiffs(baseAtState, other.byTick[compareTick]),
		}
		pair.ExecutionsOnlyInBaseline, pair.ExecutionsOnlyInOther, pair.AtCompareTick.CommonEvents =
			compareExecutions(filterExecutionsUpTo(base.execs, compareTick), filterExecutionsUpTo(other.execs, compareTick))
		// Divergence tick: first tick where canonical state hashes differ.
		for tick := int64(0); tick <= compareTick; tick++ {
			bh, bok := base.hashByTick[tick]
			oh, ook := other.hashByTick[tick]
			if bok && ook && bh != oh {
				v := tick
				pair.DivergenceTick = &v
				resp.DivergencePoints = append(resp.DivergencePoints, divergencePoint{
					BaselineTimelineID: baseSummary.TimelineID, TimelineID: otherSummary.TimelineID, Tick: tick,
				})
				break
			}
		}
		resp.Comparisons = append(resp.Comparisons, pair)
	}
	_ = baseAtState
	_ = baseCurState
	return resp, nil
}

func filterExecutionsUpTo(execs []store.EventExecution, tick int64) []store.EventExecution {
	out := make([]store.EventExecution, 0, len(execs))
	for _, ex := range execs {
		if ex.Tick <= tick {
			out = append(out, ex)
		}
	}
	return out
}

func (s *Server) parseCompareRequest(c *gin.Context) (compareRequest, bool) {
	var req compareRequest
	if err := decodeJSON(c, &req); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return req, false
	}
	if len(req.TimelineIDs) < 2 || len(req.TimelineIDs) > 8 {
		writeError(c, http.StatusBadRequest, "validation_error", "timeline_ids must contain between 2 and 8 unique timelines")
		return req, false
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range req.TimelineIDs {
		if seen[id] {
			writeError(c, http.StatusBadRequest, "validation_error", "timeline_ids must be unique")
			return req, false
		}
		seen[id] = true
	}
	return req, true
}

func (s *Server) handleCompare(c *gin.Context) {
	req, ok := s.parseCompareRequest(c)
	if !ok {
		return
	}
	user := currentUser(c)
	timelines := make([]store.Timeline, 0, len(req.TimelineIDs))
	universeMap := map[uuid.UUID]store.Universe{}
	for _, id := range req.TimelineIDs {
		t, err := s.store.GetTimeline(c.Request.Context(), id)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(c, http.StatusNotFound, "not_found", "timeline not found")
			} else {
				s.internalError(c, err)
			}
			return
		}
		u, err := s.store.GetUniverse(c.Request.Context(), t.UniverseID)
		if err != nil {
			s.handleStoreError(c, err)
			return
		}
		if u.OwnerID != user.ID {
			writeError(c, http.StatusNotFound, "not_found", "timeline not found")
			return
		}
		universeMap[u.ID] = u
		timelines = append(timelines, t)
	}
	resp, err := computeComparison(c.Request.Context(), s.store, timelines, universeMap, req.Tick)
	if err != nil {
		if errors.Is(err, errCompareInvalid) {
			writeError(c, http.StatusBadRequest, "validation_error", err.Error())
			return
		}
		if errors.Is(err, store.ErrNotFound) {
			writeError(c, http.StatusNotFound, "not_found", "timeline not found")
			return
		}
		s.internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (s *Server) handleSharedCompare(c *gin.Context) {
	u, err := s.store.GetUniverseByShareToken(c.Request.Context(), c.Param("token"))
	if err != nil {
		writeError(c, http.StatusNotFound, "not_found", "shared universe not found")
		return
	}
	req, ok := s.parseCompareRequest(c)
	if !ok {
		return
	}
	timelines := make([]store.Timeline, 0, len(req.TimelineIDs))
	for _, id := range req.TimelineIDs {
		t, err := s.store.GetTimeline(c.Request.Context(), id)
		if err != nil || t.UniverseID != u.ID {
			writeError(c, http.StatusNotFound, "not_found", "timeline not found")
			return
		}
		timelines = append(timelines, t)
	}
	resp, err := computeComparison(c.Request.Context(), s.store, timelines, map[uuid.UUID]store.Universe{u.ID: u}, req.Tick)
	if err != nil {
		if errors.Is(err, errCompareInvalid) {
			writeError(c, http.StatusBadRequest, "validation_error", err.Error())
			return
		}
		s.internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, resp)
}
