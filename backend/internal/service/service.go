package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"chronos/internal/config"
	"chronos/internal/simulation"
	"chronos/internal/store"

	"github.com/google/uuid"
)

type Service struct {
	store *store.Store
	cfg   config.Config

	mu       sync.Mutex
	timelineLocks map[uuid.UUID]bool
	jobCancels map[uuid.UUID]context.CancelFunc
}

func New(st *store.Store, cfg config.Config) *Service {
	return &Service{store: st, cfg: cfg, timelineLocks: map[uuid.UUID]bool{}, jobCancels: map[uuid.UUID]context.CancelFunc{}}
}

func (s *Service) Store() *store.Store { return s.store }
func (s *Service) Config() config.Config { return s.cfg }

func (s *Service) lockTimeline(id uuid.UUID) bool {
	s.mu.Lock(); defer s.mu.Unlock()
	if s.timelineLocks[id] { return false }
	s.timelineLocks[id] = true
	return true
}
func (s *Service) unlockTimeline(id uuid.UUID) {
	s.mu.Lock(); defer s.mu.Unlock()
	delete(s.timelineLocks, id)
}
func (s *Service) setJobCancel(id uuid.UUID, fn context.CancelFunc) {
	s.mu.Lock(); defer s.mu.Unlock(); s.jobCancels[id] = fn
}
func (s *Service) popJobCancel(id uuid.UUID) (context.CancelFunc, bool) {
	s.mu.Lock(); defer s.mu.Unlock(); fn, ok := s.jobCancels[id]; if ok { delete(s.jobCancels, id) }; return fn, ok
}

type CreateUniverseInput struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Seed        int64           `json:"seed"`
	Config      json.RawMessage `json:"config"`
	Factions    []store.FactionInput `json:"factions"`
}

func (s *Service) CreateUniverse(ctx context.Context, ownerID uuid.UUID, in CreateUniverseInput) (store.Universe, store.Timeline, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" { return store.Universe{}, store.Timeline{}, fmt.Errorf("%w: name is required", store.ErrInvalidInput) }
	if in.Seed == 0 { in.Seed = time.Now().UnixNano() }
	u, err := s.store.CreateUniverse(ctx, store.Universe{OwnerID: ownerID, Name: in.Name, Description: strings.TrimSpace(in.Description), Seed: in.Seed, Config: in.Config})
	if err != nil { return store.Universe{}, store.Timeline{}, err }
	if len(in.Factions) == 0 {
		in.Factions = []store.FactionInput{{Key:"alpha", Name:"Alpha", Description:"Default faction", Population:100, Food:100, Energy:100, Materials:100, Technology:10, Stability:500}}
	}
	// validate
	seen := map[string]bool{}
	for _, f := range in.Factions {
		f.Key = strings.TrimSpace(f.Key)
		f.Name = strings.TrimSpace(f.Name)
		if f.Key == "" || f.Name == "" { return store.Universe{}, store.Timeline{}, fmt.Errorf("%w: faction key and name required", store.ErrInvalidInput) }
		if seen[f.Key] { return store.Universe{}, store.Timeline{}, fmt.Errorf("%w: duplicate faction key", store.ErrInvalidInput) }
		seen[f.Key] = true
		sf := simulation.Faction{Key:f.Key, Name:f.Name, Population:f.Population, Food:f.Food, Energy:f.Energy, Materials:f.Materials, Technology:int64(f.Technology), Stability:int64(f.Stability)}
		if err := sf.Validate(); err != nil { return store.Universe{}, store.Timeline{}, fmt.Errorf("%w: %v", store.ErrInvalidInput, err) }
	}
	if err := s.store.ReplaceFactions(ctx, u.ID, in.Factions); err != nil { return store.Universe{}, store.Timeline{}, err }
	tl, err := s.store.CreateTimeline(ctx, store.Timeline{UniverseID: u.ID, Name: "Root Timeline", Description:"Initial timeline", CurrentTick:0, Status:"active", Config: json.RawMessage(`{"rules":{}}`)})
	if err != nil { return store.Universe{}, store.Timeline{}, err }
	// initial snapshot
	state := simulation.State{Tick:0}
	for _, f := range in.Factions {
		state.Factions = append(state.Factions, simulation.Faction{Key:f.Key, Name:f.Name, Population:f.Population, Food:f.Food, Energy:f.Energy, Materials:f.Materials, Technology:int64(f.Technology), Stability:int64(f.Stability)})
	}
	state = state.Canonical()
	if err := state.Validate(); err != nil { return store.Universe{}, store.Timeline{}, err }
	if _, err := s.store.CreateSnapshot(ctx, tl.ID, state); err != nil { return store.Universe{}, store.Timeline{}, err }
	return u, tl, nil
}

func (s *Service) GetUniverseStateAtTick(ctx context.Context, timelineID uuid.UUID, tick int64) (simulation.State, string, error) {
	snap, err := s.store.GetSnapshot(ctx, timelineID, tick)
	if err != nil { return simulation.State{}, "", err }
	var st simulation.State
	if err := json.Unmarshal(snap.State, &st); err != nil { return simulation.State{}, "", err }
	return st.Canonical(), snap.StateHash, nil
}

type SimulateRequest struct {
	Ticks int64 `json:"ticks"`
}

type SimulateResult struct {
	Job store.SimulationJob `json:"job"`
}

func (s *Service) Simulate(ctx context.Context, timelineID, userID uuid.UUID, ticks int64) (store.SimulationJob, error) {
	if ticks <= 0 { return store.SimulationJob{}, fmt.Errorf("%w: ticks must be > 0", store.ErrInvalidInput) }
	if ticks > int64(s.cfg.MaxSimTicks) { return store.SimulationJob{}, fmt.Errorf("%w: ticks exceeds max %d", store.ErrInvalidInput, s.cfg.MaxSimTicks) }
	tl, err := s.store.GetTimeline(ctx, timelineID)
	if err != nil { return store.SimulationJob{}, err }
	if tl.Status != "active" { return store.SimulationJob{}, fmt.Errorf("%w: timeline is not active", store.ErrConflict) }
	busy, err := s.store.HasActiveJobForTimeline(ctx, timelineID)
	if err != nil { return store.SimulationJob{}, err }
	if busy { return store.SimulationJob{}, fmt.Errorf("%w: timeline already has an active simulation job", store.ErrConflict) }
	if !s.lockTimeline(timelineID) {
		return store.SimulationJob{}, fmt.Errorf("%w: timeline simulation already running", store.ErrConflict)
	}
	job, err := s.store.CreateJob(ctx, timelineID, userID, ticks, tl.CurrentTick)
	if err != nil { s.unlockTimeline(timelineID); return store.SimulationJob{}, err }
	// run async
	runCtx, cancel := context.WithCancel(context.Background())
	s.setJobCancel(job.ID, cancel)
	go s.runJob(runCtx, job.ID, timelineID, ticks)
	return job, nil
}

func (s *Service) runJob(ctx context.Context, jobID, timelineID uuid.UUID, ticks int64) {
	defer s.unlockTimeline(timelineID)
	defer func() { s.popJobCancel(jobID) }()
	_ = s.store.UpdateJobStatus(context.Background(), jobID, "running", nil, nil, nil)
	var completed int64
	for i := int64(0); i < ticks; i++ {
		select {
		case <-ctx.Done():
			final := completedTickFromCount(ctx, timelineID, s)
			msg := "cancelled"
			_ = s.store.UpdateJobStatus(context.Background(), jobID, "cancelled", &completed, final, &msg)
			return
		default:
		}
		if err := s.stepOnce(context.Background(), timelineID); err != nil {
			msg := err.Error()
			final := completedTickFromCount(context.Background(), timelineID, s)
			_ = s.store.UpdateJobStatus(context.Background(), jobID, "failed", &completed, final, &msg)
			return
		}
		completed++
		_ = s.store.UpdateJobStatus(context.Background(), jobID, "running", &completed, nil, nil)
	}
	// final
	tl, err := s.store.GetTimeline(context.Background(), timelineID)
	if err == nil {
		final := tl.CurrentTick
		_ = s.store.UpdateJobStatus(context.Background(), jobID, "completed", &completed, &final, nil)
	} else {
		_ = s.store.UpdateJobStatus(context.Background(), jobID, "completed", &completed, nil, nil)
	}
}

func completedTickFromCount(ctx context.Context, timelineID uuid.UUID, s *Service) *int64 {
	tl, err := s.store.GetTimeline(ctx, timelineID)
	if err != nil { return nil }
	v := tl.CurrentTick
	return &v
}

func (s *Service) stepOnce(ctx context.Context, timelineID uuid.UUID) error {
	tl, err := s.store.GetTimeline(ctx, timelineID)
	if err != nil { return err }
	snap, err := s.store.GetLatestSnapshot(ctx, timelineID)
	if err != nil { return err }
	var state simulation.State
	if err := json.Unmarshal(snap.State, &state); err != nil { return err }
	// load rules from timeline config (simple embedded defaults)
	rules := simulation.DefaultRules()
	var cfg struct { Rules simulation.Rules `json:"rules"` }
	if len(tl.Config) > 0 { _ = json.Unmarshal(tl.Config, &cfg); if cfg.Rules != (simulation.Rules{}) { rules = cfg.Rules } }
	eng, err := simulation.NewEngine(rules)
	if err != nil { return err }
	// load pending events
	dbEvents, err := s.store.GetPendingEvents(ctx, timelineID)
	if err != nil { return err }
	events, err := toSimEvents(dbEvents)
	if err != nil { return err }
	res, err := eng.ApplyTick(state, events)
	if err != nil { return err }
	if err := s.store.SaveTick(ctx, timelineID, res.State, res.ExecutedEvents); err != nil { return err }
	_ = tl
	return nil
}

func toSimEvents(events []store.Event) ([]simulation.Event, error) {
	out := make([]simulation.Event, 0, len(events))
	for _, e := range events {
		ev := simulation.Event{ID: e.ID.String(), Key: e.Key, Name: e.Name, Description: e.Description, Kind: simulation.EventKind(e.Kind), Status: simulation.EventStatus(e.Status)}
		var trig struct {
			Tick int64 `json:"tick"`
			Condition simulation.Condition `json:"condition"`
		}
		if len(e.Trigger) > 0 { _ = json.Unmarshal(e.Trigger, &trig) }
		ev.TriggerTick = trig.Tick
		if e.ScheduledTick != nil { ev.TriggerTick = *e.ScheduledTick }
		ev.Condition = trig.Condition
		var eff struct { Effects []simulation.EffectOp `json:"effects"` }
		if len(e.Effect) > 0 {
			if err := json.Unmarshal(e.Effect, &eff); err != nil {
				// maybe it's a single effect or direct list
				var list []simulation.EffectOp
				if err2 := json.Unmarshal(e.Effect, &list); err2 == nil {
					eff.Effects = list
				} else {
					var single simulation.EffectOp
					if err3 := json.Unmarshal(e.Effect, &single); err3 == nil {
						eff.Effects = []simulation.EffectOp{single}
					} else {
						return nil, fmt.Errorf("invalid event effect for %s: %w", e.Key, err)
					}
				}
			}
		}
		ev.Effects = eff.Effects
		out = append(out, ev)
	}
	return out, nil
}

func (s *Service) CancelJob(ctx context.Context, jobID uuid.UUID) error {
	if cancel, ok := s.popJobCancel(jobID); ok { cancel() }
	return s.store.CancelJob(ctx, jobID)
}

type ForkInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	ForkTick    int64  `json:"forkTick"`
}

func (s *Service) ForkTimeline(ctx context.Context, parentID uuid.UUID, in ForkInput) (store.Timeline, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" { return store.Timeline{}, fmt.Errorf("%w: name is required", store.ErrInvalidInput) }
	parent, err := s.store.GetTimeline(ctx, parentID)
	if err != nil { return store.Timeline{}, err }
	if in.ForkTick < 0 || in.ForkTick > parent.CurrentTick {
		return store.Timeline{}, fmt.Errorf("%w: invalid fork tick", store.ErrInvalidInput)
	}
	// ensure snapshot exists
	if _, err := s.store.GetSnapshot(ctx, parentID, in.ForkTick); err != nil {
		return store.Timeline{}, fmt.Errorf("%w: snapshot not found for fork tick", store.ErrInvalidInput)
	}
	forkTick := in.ForkTick
	tl, err := s.store.CreateTimeline(ctx, store.Timeline{UniverseID: parent.UniverseID, ParentTimelineID: &parent.ID, ForkTick: &forkTick, Name: in.Name, Description: strings.TrimSpace(in.Description), CurrentTick: in.ForkTick, Status: "active", Config: parent.Config})
	if err != nil { return store.Timeline{}, err }
	if err := s.store.CopyTimelineStateForFork(ctx, parentID, tl.ID, in.ForkTick); err != nil { return store.Timeline{}, err }
	return tl, nil
}

func (s *Service) Compare(ctx context.Context, leftTimelineID, rightTimelineID uuid.UUID, tick int64) (map[string]any, error) {
	left, _, err := s.GetUniverseStateAtTick(ctx, leftTimelineID, tick)
	if err != nil { return nil, err }
	right, _, err := s.GetUniverseStateAtTick(ctx, rightTimelineID, tick)
	if err != nil { return nil, err }
	type FDiff struct {
		Key string `json:"key"`
		PopulationDiff int64 `json:"populationDiff"`
		FoodDiff int64 `json:"foodDiff"`
		EnergyDiff int64 `json:"energyDiff"`
		MaterialsDiff int64 `json:"materialsDiff"`
		TechnologyDiff int64 `json:"technologyDiff"`
		StabilityDiff int64 `json:"stabilityDiff"`
	}
	// index by key
	rm := map[string]simulation.Faction{}
	for _, f := range right.Factions { rm[f.Key] = f }
	diffs := []FDiff{}
	keys := map[string]bool{}
	for _, f := range left.Factions { keys[f.Key] = true }
	for _, f := range right.Factions { keys[f.Key] = true }
	var allKeys []string
	for k := range keys { allKeys = append(allKeys, k) }
	sort.Strings(allKeys)
	for _, k := range allKeys {
		lf, lok := left.Factions[findFaction(left.Factions, k)], false
		if findFaction(left.Factions,k) >=0 { lf = left.Factions[findFaction(left.Factions,k)]; lok=true } else { lf = simulation.Faction{Key:k} }
		rf, rok := rm[k]
		if !rok { rf = simulation.Faction{Key:k} }
		_ = lok
		diffs = append(diffs, FDiff{Key:k, PopulationDiff: lf.Population-rf.Population, FoodDiff: lf.Food-rf.Food, EnergyDiff: lf.Energy-rf.Energy, MaterialsDiff: lf.Materials-rf.Materials, TechnologyDiff: lf.Technology-rf.Technology, StabilityDiff: lf.Stability-rf.Stability})
	}
	return map[string]any{"tick": tick, "left": left, "right": right, "diffs": diffs}, nil
}

func findFaction(fs []simulation.Faction, key string) int {
	for i := range fs { if fs[i].Key == key { return i } }
	return -1
}
