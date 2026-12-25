package service

import (
	"context"
	"fmt"
	"sort"

	"github.com/chronos/chronos/internal/models"
	"github.com/chronos/chronos/internal/simulation"
	"github.com/chronos/chronos/internal/store"
)

type SimService struct {
	Store *store.Store
}

func NewSimService(s *store.Store) *SimService { return &SimService{Store: s} }

// BuildStateFromUniverseInitial creates simulation.State from universe factions/relationships
func (sv *SimService) BuildStateFromUniverse(ctx context.Context, universeID string) (simulation.State, error) {
	factions, err := sv.Store.ListFactions(ctx, universeID)
	if err != nil {
		return simulation.State{}, err
	}
	rels, err := sv.Store.ListRelationships(ctx, universeID)
	if err != nil {
		return simulation.State{}, err
	}
	st := simulation.State{Tick: 0}
	for _, f := range factions {
		st.Factions = append(st.Factions, simulation.FactionState{
			ID: f.ID, Name: f.Name, Population: f.Population, Food: f.Food,
			Energy: f.Energy, Materials: f.Materials, Technology: f.Technology,
			Stability: f.Stability, ProdModifiers: f.ProdModifiers, ConsModifiers: f.ConsModifiers,
		})
	}
	for _, r := range rels {
		st.Relationships = append(st.Relationships, simulation.RelationshipState{
			Source: r.SourceFactionID, Target: r.TargetFactionID, Score: r.Score, Status: r.Status,
		})
	}
	sort.Slice(st.Factions, func(i, j int) bool { return st.Factions[i].ID < st.Factions[j].ID })
	sort.Slice(st.Relationships, func(i, j int) bool {
		if st.Relationships[i].Source != st.Relationships[j].Source {
			return st.Relationships[i].Source < st.Relationships[j].Source
		}
		return st.Relationships[i].Target < st.Relationships[j].Target
	})
	return st, nil
}

func (sv *SimService) RulesFromTimeline(t *models.Timeline, u *models.Universe) simulation.Rules {
	rulesMap := map[string]any{}
	if u != nil && u.InitialRules != nil {
		for k, v := range u.InitialRules {
			rulesMap[k] = v
		}
	}
	if t != nil && t.Rules != nil {
		for k, v := range t.Rules {
			rulesMap[k] = v
		}
	}
	r := simulation.RulesFromMap(rulesMap)
	if len(rulesMap) == 0 {
		r = simulation.DefaultRules()
	}
	// if rules map present but missing keys, DefaultRules already filled defaults then overwritten? RulesFromMap starts defaults. Good.
	return r
}

func (sv *SimService) RulesFromUniverse(u *models.Universe) simulation.Rules {
	rulesMap := map[string]any{}
	if u != nil && u.InitialRules != nil {
		for k, v := range u.InitialRules {
			rulesMap[k] = v
		}
	}
	r := simulation.RulesFromMap(rulesMap)
	if len(rulesMap) == 0 {
		r = simulation.DefaultRules()
	}
	return r
}

// EnsureRootTimeline creates root timeline + snapshot tick0 if none
func (sv *SimService) EnsureRootTimeline(ctx context.Context, universeID string) (*models.Timeline, error) {
	tls, err := sv.Store.ListTimelines(ctx, universeID)
	if err != nil {
		return nil, err
	}
	for _, t := range tls {
		if t.ParentID == nil {
			return t, nil
		}
	}
	u, err := sv.Store.GetUniverse(ctx, universeID)
	if err != nil {
		return nil, err
	}
	st, err := sv.BuildStateFromUniverse(ctx, universeID)
	if err != nil {
		return nil, err
	}
	rules := sv.RulesFromUniverse(u)
	tl := &models.Timeline{
		UniverseID: universeID, ForkTick: 0, Name: "Root", Description: "Root timeline",
		CurrentTick: 0, Rules: simulation.RulesToMap(rules), Status: "active",
	}
	if err := sv.Store.CreateTimeline(ctx, tl); err != nil {
		return nil, err
	}
	snap := &models.Snapshot{TimelineID: tl.ID, Tick: 0, State: simulation.StateToMap(st)}
	h, _ := simulation.StateHash(st)
	snap.StateHash = h
	if err := sv.Store.CreateSnapshot(ctx, snap); err != nil {
		return nil, err
	}
	return tl, nil
}

// ForkTimeline
func (sv *SimService) ForkTimeline(ctx context.Context, parentID string, forkTick int, name string) (*models.Timeline, error) {
	parent, err := sv.Store.GetTimeline(ctx, parentID)
	if err != nil {
		return nil, err
	}
	if forkTick < 0 || forkTick > parent.CurrentTick {
		return nil, fmt.Errorf("invalid fork tick")
	}
	// get snapshot at forkTick
	snap, err := sv.Store.GetSnapshot(ctx, parentID, forkTick)
	if err != nil {
		// if not found, maybe reconstruct? require snapshot
		return nil, fmt.Errorf("snapshot not found at tick %d: %w", forkTick, err)
	}
	st := simulation.StateFromMap(snap.State)
	u, _ := sv.Store.GetUniverse(ctx, parent.UniverseID)
	rules := sv.RulesFromTimeline(parent, u)
	child := &models.Timeline{
		UniverseID: parent.UniverseID, ParentID: &parentID, ForkTick: forkTick,
		Name: name, Description: "Branched timeline", CurrentTick: forkTick,
		Rules: simulation.RulesToMap(rules), Status: "active",
	}
	if err := sv.Store.CreateTimeline(ctx, child); err != nil {
		return nil, err
	}
	// create snapshot at forkTick for child (inherited state)
	csnap := &models.Snapshot{TimelineID: child.ID, Tick: forkTick, State: simulation.StateToMap(st)}
	h, _ := simulation.StateHash(st)
	csnap.StateHash = h
	if err := sv.Store.CreateSnapshot(ctx, csnap); err != nil {
		return nil, err
	}
	// copy events? Spec: child inherits state, not necessarily events. We'll not copy events. But maybe copy scheduled future events? Keep simple: no events copied. Actually for comparison maybe. Fine.
	return child, nil
}

// EventsForTimeline converts store events to sim events
func (sv *SimService) LoadSimEvents(ctx context.Context, timelineID string) ([]simulation.SimEvent, error) {
	evs, err := sv.Store.ListEvents(ctx, timelineID)
	if err != nil {
		return nil, err
	}
	out := []simulation.SimEvent{}
	for _, e := range evs {
		out = append(out, simulation.SimEvent{
			ID: e.ID, TriggerType: e.TriggerType, TriggerConfig: e.TriggerConfig,
			EffectConfig: e.EffectConfig, OneTime: e.OneTime, Executed: e.Executed,
		})
	}
	return out, nil
}

// AdvanceOneTick advances timeline by one tick, persists
func (sv *SimService) AdvanceOneTick(ctx context.Context, timelineID string, jobID string) (int, error) {
	tl, err := sv.Store.GetTimeline(ctx, timelineID)
	if err != nil {
		return tl.CurrentTick, err
	}
	u, _ := sv.Store.GetUniverse(ctx, tl.UniverseID)
	// load latest snapshot
	snap, err := sv.Store.GetLatestSnapshot(ctx, timelineID)
	if err != nil {
		return tl.CurrentTick, err
	}
	st := simulation.StateFromMap(snap.State)
	// if snap tick != current tick, use snap tick
	if snap.Tick > st.Tick {
		st.Tick = snap.Tick
	}
	nextTick := st.Tick + 1
	rules := sv.RulesFromTimeline(tl, u)
	evs, err := sv.LoadSimEvents(ctx, timelineID)
	if err != nil {
		return tl.CurrentTick, err
	}
	newState, executed, err := simulation.Tick(st, rules, evs, nextTick)
	if err != nil {
		return tl.CurrentTick, err
	}
	// update event executed status
	for _, id := range executed {
		for _, e := range evs {
			if e.ID == id {
				// mark in db
				ev, err := sv.Store.GetEvent(ctx, id)
				if err == nil {
					ev.Executed = true
					tk := nextTick
					ev.ExecutionTick = &tk
					sv.Store.UpdateEvent(ctx, ev)
					sv.Store.RecordEventExecution(ctx, id, timelineID, nextTick, map[string]any{"executed": true})
				}
				break
			}
		}
	}
	// persist snapshot
	h, _ := simulation.StateHash(newState)
	nsnap := &models.Snapshot{TimelineID: timelineID, Tick: nextTick, State: simulation.StateToMap(newState), StateHash: h}
	if err := sv.Store.CreateSnapshot(ctx, nsnap); err != nil {
		return tl.CurrentTick, err
	}
	tl.CurrentTick = nextTick
	if err := sv.Store.UpdateTimeline(ctx, tl); err != nil {
		return tl.CurrentTick, err
	}
	return nextTick, nil
}

// RunJob advances target number of ticks
func (sv *SimService) RunJob(ctx context.Context, jobID string, maxTicks int) error {
	job, err := sv.Store.GetJob(ctx, jobID)
	if err != nil {
		return err
	}
	job.Status = "running"
	sv.Store.UpdateJob(ctx, job)
	timelineID := job.TimelineID
	remaining := job.TargetTicks
	current := job.CurrentTick
	start := job.StartTick
	if current == 0 && start > 0 {
		current = start
	}
	for i := 0; i < remaining; i++ {
		select {
		case <-ctx.Done():
			job.Status = "cancelled"
			job.CurrentTick = current
			sv.Store.UpdateJob(ctx, job)
			return ctx.Err()
		default:
		}
		// check cancel flag in db
		j2, _ := sv.Store.GetJob(ctx, jobID)
		if j2 != nil && j2.Cancelled {
			job.Status = "cancelled"
			job.CurrentTick = current
			sv.Store.UpdateJob(ctx, job)
			return fmt.Errorf("cancelled")
		}
		next, err := sv.AdvanceOneTick(ctx, timelineID, jobID)
		if err != nil {
			job.Status = "failed"
			es := err.Error()
			job.Error = &es
			job.CurrentTick = current
			sv.Store.UpdateJob(ctx, job)
			return err
		}
		current = next
		job.CurrentTick = current
		sv.Store.UpdateJob(ctx, job)
		if current-start >= maxTicks {
			// safety
		}
	}
	job.Status = "completed"
	job.CurrentTick = current
	sv.Store.UpdateJob(ctx, job)
	return nil
}
