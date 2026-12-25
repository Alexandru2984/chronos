package api

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"sort"

	"chronos/internal/sim"
	"chronos/internal/store"

	"github.com/gin-gonic/gin"
)

type compareRequest struct {
	TimelineIDs []string `json:"timeline_ids"`
	Tick        *int64   `json:"tick"`
}

type compareItem struct {
	timeline *store.Timeline
	snapshot *store.Snapshot
	state    *sim.State
}

type factionValues struct {
	Population int64 `json:"population"`
	Food       int64 `json:"food"`
	Energy     int64 `json:"energy"`
	Materials  int64 `json:"materials"`
	Technology int64 `json:"technology"`
	Stability  int64 `json:"stability"`
}

func (s *Server) registerCompareRoutes(rg *gin.RouterGroup) {
	rg.POST("/compare", s.compareTimelines)
}

var errCompareCount = errors.New("timeline_ids must contain between 2 and 8 distinct identifiers")
var errCompareTick = errors.New("comparison tick precedes a timeline's fork point")

func (s *Server) compareTimelines(c *gin.Context) {
	if _, ok := requireUser(c); !ok {
		return
	}
	var req compareRequest
	if err := decodeJSON(c, &req); err != nil {
		respondError(c, err)
		return
	}
	if len(req.TimelineIDs) < 2 || len(req.TimelineIDs) > 8 {
		respondError(c, validation(errCompareCount))
		return
	}
	seen := map[string]bool{}
	for _, id := range req.TimelineIDs {
		if id == "" || seen[id] {
			respondError(c, validation(errCompareCount))
			return
		}
		seen[id] = true
	}

	items := make([]compareItem, 0, len(req.TimelineIDs))
	for _, id := range req.TimelineIDs {
		t, err := s.store.GetTimeline(c.Request.Context(), id)
		if err != nil {
			respondError(c, errNotFound("timeline not found"))
			return
		}
		access, err := s.store.UniverseAccess(c.Request.Context(), t.UniverseID, mustUserID(c))
		if err != nil || access == "" {
			respondError(c, errNotFound("timeline not found"))
			return
		}
		items = append(items, compareItem{timeline: t})
	}

	commonTick := items[0].timeline.CurrentTick
	if req.Tick != nil {
		commonTick = *req.Tick
	}
	for i := range items {
		if commonTick > items[i].timeline.CurrentTick {
			commonTick = items[i].timeline.CurrentTick
		}
	}
	for i := range items {
		if commonTick < items[i].timeline.ForkTick {
			respondError(c, validation(errCompareTick))
			return
		}
		sn, err := s.store.GetSnapshot(c.Request.Context(), items[i].timeline.ID, commonTick)
		if err != nil {
			respondError(c, errNotFound("snapshot not found for comparison tick"))
			return
		}
		st, err := simDecodeState(sn.State)
		if err != nil {
			respondError(c, err)
			return
		}
		items[i].snapshot = sn
		items[i].state = st
	}

	entityIDs := map[string]bool{}
	names := map[string]string{}
	for _, it := range items {
		cfg := decodeTimelineConfigLocal(it.timeline)
		for _, f := range it.state.Factions {
			entityIDs[f.ID] = true
			if _, ok := names[f.ID]; !ok {
				names[f.ID] = f.ID
				if cfg != nil {
					for _, fc := range cfg.Factions {
						if fc.ID == f.ID {
							names[f.ID] = fc.Name
							break
						}
					}
				}
			}
		}
	}
	ids := make([]string, 0, len(entityIDs))
	for id := range entityIDs {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	entities := make([]gin.H, 0, len(ids))
	for _, fid := range ids {
		values := gin.H{}
		diffs := gin.H{}
		var baseState sim.FactionState
		hasBase := false
		for i, it := range items {
			fs, ok := it.state.Faction(fid)
			values[it.timeline.ID] = nil
			if ok {
				values[it.timeline.ID] = factionValues(fs)
			}
			if i == 0 && ok {
				baseState = fs
				hasBase = true
			}
		}
		for i, it := range items {
			if i == 0 {
				continue
			}
			fs, ok := it.state.Faction(fid)
			if !hasBase || !ok {
				diffs[it.timeline.ID] = nil
				continue
			}
			diffs[it.timeline.ID] = diffBlock(baseState, fs)
		}
		entities = append(entities, gin.H{
			"faction_id": fid, "name": names[fid],
			"values": values, "diffs_from_first": diffs,
		})
	}

	events := make([]gin.H, 0, len(items))
	for _, it := range items {
		execs, err := s.store.ListExecutions(c.Request.Context(), it.timeline.ID, commonTick)
		if err != nil {
			respondError(c, err)
			return
		}
		defs, _ := s.store.ListEvents(c.Request.Context(), it.timeline.ID)
		nameByID := map[string]string{}
		for _, d := range defs {
			nameByID[d.EventID] = d.Name
		}
		rows := make([]gin.H, 0, len(execs))
		for _, x := range execs {
			rows = append(rows, gin.H{"event_id": x.EventID, "name": nameByID[x.EventID], "tick": x.Tick})
		}
		events = append(events, gin.H{"timeline_id": it.timeline.ID, "events": rows})
	}

	timelineSummaries := make([]gin.H, 0, len(items))
	for _, it := range items {
		timelineSummaries = append(timelineSummaries, gin.H{
			"id": it.timeline.ID, "name": it.timeline.Name,
			"universe_id": it.timeline.UniverseID, "current_tick": it.timeline.CurrentTick,
			"state_hash": it.snapshot.StateHash, "status": it.timeline.Status,
			"relationships": it.state.Relationships,
		})
	}

	series := s.comparisonSeries(c, items, commonTick)
	divergence, err := s.divergenceTick(c, items, commonTick)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"tick":            commonTick,
		"timelines":       timelineSummaries,
		"entities":        entities,
		"events":          events,
		"series":          series,
		"divergence_tick": divergence,
	})
}

func mustUserID(c *gin.Context) string {
	v, _ := c.Get(ctxUserID)
	s, _ := v.(string)
	return s
}

func decodeTimelineConfigLocal(t *store.Timeline) *sim.SimulationConfig {
	if t == nil || len(t.Config) == 0 {
		return nil
	}
	var cfg sim.SimulationConfig
	if err := json.Unmarshal(t.Config, &cfg); err != nil {
		return nil
	}
	return &cfg
}

func simDecodeState(raw []byte) (*sim.State, error) {
	var st sim.State
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

func factionValuesOf(fs sim.FactionState) factionValues {
	return factionValues{Population: fs.Population, Food: fs.Food, Energy: fs.Energy, Materials: fs.Materials, Technology: fs.Technology, Stability: fs.Stability}
}

func diffValues(base, other sim.FactionState) factionValues {
	return factionValues{
		Population: other.Population - base.Population,
		Food:       other.Food - base.Food,
		Energy:     other.Energy - base.Energy,
		Materials:  other.Materials - base.Materials,
		Technology: other.Technology - base.Technology,
		Stability:  other.Stability - base.Stability,
	}
}

func diffBlock(base, other sim.FactionState) gin.H {
	pct := gin.H{
		"population": percentDiff(base.Population, other.Population),
		"food":       percentDiff(base.Food, other.Food),
		"energy":     percentDiff(base.Energy, other.Energy),
		"materials":  percentDiff(base.Materials, other.Materials),
		"technology": percentDiff(base.Technology, other.Technology),
		"stability":  percentDiff(base.Stability, other.Stability),
	}
	return gin.H{
		"absolute":   diffValues(base, other),
		"percentage": pct,
	}
}

// percentDiff returns nil when the denominator is zero so responses never
// contain NaN or Infinity.
func percentDiff(base, val int64) *float64 {
	if base == 0 {
		return nil
	}
	p := float64(val-base) / float64(base) * 100
	p = math.Round(p*10000) / 10000
	return &p
}

// comparisonSeries builds compact historical aggregates for charting, capped
// at 200 samples per timeline to keep responses bounded.
func (s *Server) comparisonSeries(c *gin.Context, items []compareItem, maxTick int64) []gin.H {
	out := []gin.H{}
	const capPoints = 200
	for _, it := range items {
		lo := it.timeline.ForkTick
		hi := maxTick
		if hi < lo {
			continue
		}
		step := (hi - lo) / capPoints
		if step < 1 {
			step = 1
		}
		points := []gin.H{}
		for tick := lo; tick <= hi; tick += step {
			sn, err := s.store.GetSnapshot(c.Request.Context(), it.timeline.ID, tick)
			if err != nil {
				continue
			}
			st, err := simDecodeState(sn.State)
			if err != nil {
				continue
			}
			var totalPop, totalFood, stabilitySum int64
			n := int64(len(st.Factions))
			for _, f := range st.Factions {
				totalPop += f.State.Population
				totalFood += f.State.Food
				stabilitySum += f.State.Stability
			}
			avgStability := int64(0)
			if n > 0 {
				avgStability = stabilitySum / n
			}
			points = append(points, gin.H{
				"tick": tick, "total_population": totalPop,
				"total_food": totalFood, "average_stability": avgStability,
			})
		}
		out = append(out, gin.H{"timeline_id": it.timeline.ID, "points": points})
	}
	return out
}

// divergenceTick returns the first tick at which any compared timeline's
// canonical state differs within the comparable window.
func (s *Server) divergenceTick(c *gin.Context, items []compareItem, maxTick int64) (*int64, error) {
	lo := items[0].timeline.ForkTick
	for _, it := range items {
		if it.timeline.ForkTick > lo {
			lo = it.timeline.ForkTick
		}
	}
	hi := maxTick
	if hi > lo+5000 {
		hi = lo + 5000
	}
	states := make([]map[int64]*sim.State, len(items))
	for i, it := range items {
		m := map[int64]*sim.State{}
		for tick := lo; tick <= hi; tick++ {
			sn, err := s.store.GetSnapshot(c.Request.Context(), it.timeline.ID, tick)
			if err != nil {
				continue
			}
			st, err := simDecodeState(sn.State)
			if err != nil {
				continue
			}
			m[tick] = st
		}
		states[i] = m
	}
	for tick := lo; tick <= hi; tick++ {
		ref, ok := states[0][tick]
		if !ok {
			continue
		}
		differs := false
		for i := 1; i < len(states); i++ {
			other, ok := states[i][tick]
			if !ok {
				continue
			}
			if !sim.EqualStates(ref, other) {
				differs = true
				break
			}
		}
		if differs {
			t := tick
			return &t, nil
		}
	}
	return nil, nil
}
