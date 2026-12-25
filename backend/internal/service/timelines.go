package service

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"chronos/internal/sim"
)

// FactionMeta holds descriptive, non-simulation data about a faction.
type FactionMeta struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Timeline is the API view of a timeline.
type Timeline struct {
	ID          uuid.UUID              `json:"id"`
	UniverseID  uuid.UUID              `json:"universeId"`
	ParentID    *uuid.UUID             `json:"parentId"`
	ForkTick    int64                  `json:"forkTick"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	CurrentTick int64                  `json:"currentTick"`
	Status      string                 `json:"status"`
	Seed        int64                  `json:"seed"`
	Params      sim.Params             `json:"params"`
	CreatedAt   time.Time              `json:"createdAt"`
	UpdatedAt   time.Time              `json:"updatedAt"`
	Hash        string                 `json:"hash"`
	Totals      sim.Totals             `json:"totals"`
	ActiveJobID *uuid.UUID             `json:"activeJobId"`
	Factions    map[string]FactionMeta `json:"factions,omitempty"`
	Rules       []sim.Rule             `json:"rules,omitempty"`
	Role        string                 `json:"role,omitempty"`
}

const timelineSelect = `SELECT t.id, t.universe_id, t.parent_id, t.fork_tick, t.name, t.description, t.current_tick,
	t.status, t.seed, t.rule_params, t.faction_meta, t.created_at, t.updated_at,
	s.hash, s.population, s.food, s.energy, s.materials, s.technology, s.stability,
	(SELECT j.id FROM jobs j WHERE j.timeline_id = t.id AND j.status IN ('queued','running'))
	FROM timelines t JOIN snapshots s ON s.timeline_id = t.id AND s.tick = t.current_tick `

func scanTimeline(row pgx.Row) (Timeline, error) {
	var t Timeline
	var params, meta []byte
	err := row.Scan(&t.ID, &t.UniverseID, &t.ParentID, &t.ForkTick, &t.Name, &t.Description, &t.CurrentTick,
		&t.Status, &t.Seed, &params, &meta, &t.CreatedAt, &t.UpdatedAt,
		&t.Hash, &t.Totals.Population, &t.Totals.Food, &t.Totals.Energy, &t.Totals.Materials,
		&t.Totals.Technology, &t.Totals.Stability, &t.ActiveJobID)
	if err != nil {
		return t, err
	}
	if err := json.Unmarshal(params, &t.Params); err != nil {
		return t, err
	}
	return t, json.Unmarshal(meta, &t.Factions)
}

func loadRules(ctx context.Context, q querier, timelineID uuid.UUID) ([]sim.Rule, error) {
	return collectJSON[sim.Rule](ctx, q,
		`SELECT definition FROM timeline_rules WHERE timeline_id = $1 ORDER BY priority, key COLLATE "C"`, timelineID)
}

func getTimeline(ctx context.Context, q querier, id uuid.UUID) (Timeline, error) {
	t, err := scanTimeline(q.QueryRow(ctx, timelineSelect+`WHERE t.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return t, errNotFound
	}
	if err != nil {
		return t, err
	}
	t.Rules, err = loadRules(ctx, q, id)
	return t, err
}

// GetTimeline returns a timeline with its configuration.
func (s *Service) GetTimeline(ctx context.Context, userID, id uuid.UUID) (t Timeline, err error) {
	err = s.readTx(ctx, func(tx pgx.Tx) error {
		a, err := timelineAccess(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if t, err = getTimeline(ctx, tx, id); err != nil {
			return err
		}
		t.Role = a.Role
		return nil
	})
	return t, err
}

// ListTimelines returns every timeline of a universe, parents before children.
func (s *Service) ListTimelines(ctx context.Context, userID, universeID uuid.UUID) ([]Timeline, error) {
	if _, err := universeAccess(ctx, s.pool, userID, universeID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, timelineSelect+`WHERE t.universe_id = $1 ORDER BY t.created_at, t.id`, universeID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Timeline, error) {
		t, err := scanTimeline(row)
		t.Factions = nil
		return t, err
	})
}

// timelineRow is the data needed to create a timeline.
type timelineRow struct {
	ID          uuid.UUID
	UniverseID  uuid.UUID
	ParentID    *uuid.UUID
	ForkTick    int64
	Name        string
	Description string
	Seed        int64
	Params      sim.Params
	Factions    map[string]FactionMeta
	CurrentTick int64
	Status      string
	Customized  bool
}

func insertTimelineRow(ctx context.Context, tx pgx.Tx, t timelineRow) error {
	params, err := toJSON(t.Params)
	if err != nil {
		return err
	}
	meta, err := toJSON(t.Factions)
	if err != nil {
		return err
	}
	if t.Status == "" {
		t.Status = "active"
	}
	_, err = tx.Exec(ctx, `INSERT INTO timelines (id, universe_id, parent_id, fork_tick, name, description, seed,
		rule_params, faction_meta, current_tick, status, customized) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		t.ID, t.UniverseID, t.ParentID, t.ForkTick, t.Name, t.Description, t.Seed, params, meta,
		t.CurrentTick, t.Status, t.Customized)
	return err
}

func queueRules(batch *pgx.Batch, timelineID uuid.UUID, rules []sim.Rule) error {
	for _, r := range rules {
		data, err := toJSON(r)
		if err != nil {
			return err
		}
		batch.Queue(`INSERT INTO timeline_rules (timeline_id, key, priority, definition) VALUES ($1,$2,$3,$4)`,
			timelineID, r.ID, r.Priority, data)
	}
	return nil
}

func queueEvent(batch *pgx.Batch, timelineID uuid.UUID, e sim.TimelineEvent) error {
	data, err := toJSON(e.Event)
	if err != nil {
		return err
	}
	batch.Queue(`INSERT INTO timeline_events (timeline_id, key, kind, definition, active_from, retired_after)
		VALUES ($1,$2,$3,$4,$5,$6)`, timelineID, e.ID, e.Trigger.Type, data, e.ActiveFrom, e.RetiredAfter)
	return nil
}

func queueSnapshot(batch *pgx.Batch, timelineID uuid.UUID, state sim.State) error {
	data, hash, err := state.Encode()
	if err != nil {
		return err
	}
	t := state.Totals()
	batch.Queue(`INSERT INTO snapshots (timeline_id, tick, state, hash, population, food, energy, materials, technology, stability)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		timelineID, state.Tick, string(data), hash, t.Population, t.Food, t.Energy, t.Materials, t.Technology, t.Stability)
	return nil
}

func queueExecutions(batch *pgx.Batch, timelineID uuid.UUID, executions []sim.Execution) error {
	for _, x := range executions {
		changes, err := toJSON(x.Changes)
		if err != nil {
			return err
		}
		batch.Queue(`INSERT INTO event_executions (timeline_id, tick, event_key, name, kind, changes) VALUES ($1,$2,$3,$4,$5,$6)`,
			timelineID, x.Tick, x.EventID, x.Name, x.Kind, changes)
	}
	return nil
}

func factionMeta(def sim.Definition) map[string]FactionMeta {
	meta := map[string]FactionMeta{}
	for _, f := range def.Factions {
		meta[f.Key] = FactionMeta{Name: f.Name, Description: f.Description}
	}
	return meta
}

// queueConfiguration stores a root timeline's rules, events and tick 0 state.
func queueConfiguration(batch *pgx.Batch, timelineID uuid.UUID, def sim.Definition) error {
	if err := queueRules(batch, timelineID, def.Rules); err != nil {
		return err
	}
	for _, e := range def.Events {
		if err := queueEvent(batch, timelineID, sim.TimelineEvent{Event: e, ActiveFrom: 1}); err != nil {
			return err
		}
	}
	return queueSnapshot(batch, timelineID, sim.InitialState(def))
}

func insertRootTimeline(ctx context.Context, tx pgx.Tx, universeID uuid.UUID, name, description string, seed int64, def sim.Definition) (uuid.UUID, error) {
	id := uuid.New()
	err := insertTimelineRow(ctx, tx, timelineRow{
		ID: id, UniverseID: universeID, Name: name, Description: description,
		Seed: seed, Params: def.Params, Factions: factionMeta(def),
	})
	if err != nil {
		return id, err
	}
	batch := &pgx.Batch{}
	if err := queueConfiguration(batch, id, def); err != nil {
		return id, err
	}
	return id, tx.SendBatch(ctx, batch).Close()
}

// resyncPristineRoots re-seeds roots that carry no history of their own.
func resyncPristineRoots(ctx context.Context, tx pgx.Tx, universeID uuid.UUID, seed int64, def sim.Definition) error {
	rows, err := tx.Query(ctx, `SELECT id FROM timelines t WHERE universe_id = $1 AND parent_id IS NULL
		AND current_tick = 0 AND NOT customized AND status = 'active'
		AND NOT EXISTS(SELECT 1 FROM timelines c WHERE c.parent_id = t.id)
		AND NOT EXISTS(SELECT 1 FROM jobs j WHERE j.timeline_id = t.id AND j.status IN ('queued','running'))
		ORDER BY id FOR UPDATE`, universeID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	params, err := toJSON(def.Params)
	if err != nil {
		return err
	}
	meta, err := toJSON(factionMeta(def))
	if err != nil {
		return err
	}
	for _, id := range ids {
		batch := &pgx.Batch{}
		batch.Queue(`UPDATE timelines SET seed = $2, rule_params = $3, faction_meta = $4, updated_at = now() WHERE id = $1`,
			id, seed, params, meta)
		batch.Queue(`DELETE FROM timeline_rules WHERE timeline_id = $1`, id)
		batch.Queue(`DELETE FROM timeline_events WHERE timeline_id = $1`, id)
		batch.Queue(`DELETE FROM snapshots WHERE timeline_id = $1`, id)
		if err := queueConfiguration(batch, id, def); err != nil {
			return err
		}
		if err := tx.SendBatch(ctx, batch).Close(); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) checkTimelineQuota(ctx context.Context, q querier, universeID uuid.UUID) error {
	var count int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM timelines WHERE universe_id = $1`, universeID).Scan(&count); err != nil {
		return err
	}
	if count >= s.Limits.MaxTimelinesPerUniverse {
		return fail(KindLimit, "timeline_limit", "a universe can hold at most %d timelines", s.Limits.MaxTimelinesPerUniverse)
	}
	return nil
}

func touchUniverse(ctx context.Context, q querier, universeID uuid.UUID) error {
	_, err := q.Exec(ctx, `UPDATE universes SET updated_at = now() WHERE id = $1`, universeID)
	return err
}

// CreateRootTimeline starts a new history from the current universe definition.
func (s *Service) CreateRootTimeline(ctx context.Context, userID, universeID uuid.UUID, name, description string) (t Timeline, err error) {
	name, err = checkTitle(name, description)
	if err != nil {
		return t, err
	}
	err = s.tx(ctx, func(tx pgx.Tx) error {
		a, err := universeAccess(ctx, tx, userID, universeID)
		if err != nil {
			return err
		}
		if err := a.requireWritable(); err != nil {
			return err
		}
		if err := s.checkTimelineQuota(ctx, tx, universeID); err != nil {
			return err
		}
		var seed int64
		if err := tx.QueryRow(ctx, `SELECT seed FROM universes WHERE id = $1 FOR UPDATE`, universeID).Scan(&seed); err != nil {
			return err
		}
		def, err := loadDefinition(ctx, tx, universeID)
		if err != nil {
			return err
		}
		id, err := insertRootTimeline(ctx, tx, universeID, name, description, seed, def)
		if err != nil {
			return err
		}
		if err := touchUniverse(ctx, tx, universeID); err != nil {
			return err
		}
		t, err = getTimeline(ctx, tx, id)
		t.Role = RoleOwner
		return err
	})
	return t, err
}

// ForkInput describes a branch. Seed, Params and Rules override the inherited
// configuration for ticks after the fork; Events are added to the branch.
// Params is a partial object merged over the inherited parameters.
type ForkInput struct {
	Tick        int64           `json:"tick"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Seed        *int64          `json:"seed"`
	Params      json.RawMessage `json:"params"`
	Rules       *[]sim.Rule     `json:"rules"`
	Events      []sim.Event     `json:"events"`
}

func overlayParams(base sim.Params, patch json.RawMessage) (sim.Params, error) {
	params, err := base.Overlay(patch)
	if err != nil {
		return base, invalidField("params", "must be an object of rule parameters with integer values")
	}
	return params, nil
}

func present(raw json.RawMessage) bool { return len(raw) > 0 && string(raw) != "null" }

// configSource returns the timeline whose configuration governed tick in the
// history of timeline id: the nearest ancestor (or itself) that forked at or
// before it. Branching below a timeline's own fork point must not carry its
// later decisions back into the past.
func configSource(ctx context.Context, q querier, id uuid.UUID, tick int64) (uuid.UUID, error) {
	for {
		var parent *uuid.UUID
		var forkTick int64
		if err := q.QueryRow(ctx, `SELECT parent_id, fork_tick FROM timelines WHERE id = $1`, id).Scan(&parent, &forkTick); err != nil {
			return id, err
		}
		if parent == nil || tick >= forkTick {
			return id, nil
		}
		id = *parent
	}
}

func factionKeyList(meta map[string]FactionMeta) []string {
	keys := make([]string, 0, len(meta))
	for k := range meta {
		keys = append(keys, k)
	}
	return keys // used only as a set
}

// checkNewEvent validates an event that becomes active after tick.
func checkNewEvent(event sim.Event, factions []string, tick int64) error {
	if err := sim.ValidateEvent(event, factions); err != nil {
		return validation(err)
	}
	if event.Trigger.Type == sim.TriggerScheduled && event.Trigger.Tick <= tick {
		return invalidField("event.trigger.tick", "must be later than the current tick of the timeline")
	}
	return nil
}

// Fork creates a child that inherits the exact committed state at in.Tick.
func (s *Service) Fork(ctx context.Context, userID, parentID uuid.UUID, in ForkInput) (t Timeline, err error) {
	name, err := checkTitle(in.Name, in.Description)
	if err != nil {
		return t, err
	}
	if len(in.Events) > sim.MaxEvents {
		return t, invalidField("events", "too many events")
	}
	err = s.tx(ctx, func(tx pgx.Tx) error {
		a, err := timelineAccess(ctx, tx, userID, parentID)
		if err != nil {
			return err
		}
		if err := a.requireWritable(); err != nil {
			return err
		}
		if err := s.checkTimelineQuota(ctx, tx, a.UniverseID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT 1 FROM timelines WHERE id = $1 FOR SHARE`, parentID); err != nil {
			return err
		}
		parent, err := getTimeline(ctx, tx, parentID)
		if err != nil {
			return err
		}
		if in.Tick < 0 || in.Tick > parent.CurrentTick {
			return fail(KindUnprocessable, "invalid_fork_tick", "fork tick must be between 0 and %d", parent.CurrentTick)
		}
		sourceID, err := configSource(ctx, tx, parentID, in.Tick)
		if err != nil {
			return err
		}
		source := parent
		if sourceID != parentID {
			if source, err = getTimeline(ctx, tx, sourceID); err != nil {
				return err
			}
		}
		row := timelineRow{
			ID: uuid.New(), UniverseID: a.UniverseID, ParentID: &parentID, ForkTick: in.Tick, CurrentTick: in.Tick,
			Name: name, Description: in.Description, Seed: source.Seed, Params: source.Params, Factions: parent.Factions,
		}
		rules := source.Rules
		if in.Seed != nil {
			if err := checkSeed(*in.Seed); err != nil {
				return err
			}
			row.Seed, row.Customized = *in.Seed, true
		}
		if present(in.Params) {
			if row.Params, err = overlayParams(row.Params, in.Params); err != nil {
				return err
			}
			row.Customized = true
		}
		if in.Rules != nil {
			rules, row.Customized = *in.Rules, true
		}
		factions := factionKeyList(parent.Factions)
		if err := sim.ValidateRules(row.Params, rules, factions); err != nil {
			return validation(err)
		}
		row.Customized = row.Customized || len(in.Events) > 0
		if err := insertTimelineRow(ctx, tx, row); err != nil {
			return err
		}

		batch := &pgx.Batch{}
		batch.Queue(`INSERT INTO snapshots (timeline_id, tick, state, hash, population, food, energy, materials, technology, stability)
			SELECT $1, tick, state, hash, population, food, energy, materials, technology, stability
			FROM snapshots WHERE timeline_id = $2 AND tick <= $3`, row.ID, parentID, in.Tick)
		batch.Queue(`INSERT INTO event_executions (timeline_id, tick, event_key, name, kind, changes)
			SELECT $1, tick, event_key, name, kind, changes FROM event_executions WHERE timeline_id = $2 AND tick <= $3`,
			row.ID, parentID, in.Tick)
		// Events added to the parent after the fork point belong to the parent's
		// future only, as do cancellations made after it.
		batch.Queue(`INSERT INTO timeline_events (timeline_id, key, kind, definition, active_from, retired_after)
			SELECT $1, key, kind, definition, active_from, CASE WHEN retired_after <= $3 THEN retired_after END
			FROM timeline_events WHERE timeline_id = $2 AND active_from <= $3::bigint + 1`, row.ID, sourceID, in.Tick)
		if err := queueRules(batch, row.ID, rules); err != nil {
			return err
		}
		if err := tx.SendBatch(ctx, batch).Close(); err != nil {
			return err
		}
		for _, event := range in.Events {
			if err := checkNewEvent(event, factions, in.Tick); err != nil {
				return err
			}
			if err := insertEvent(ctx, tx, row.ID, sim.TimelineEvent{Event: event, ActiveFrom: in.Tick + 1}); err != nil {
				return err
			}
		}
		if err := touchUniverse(ctx, tx, a.UniverseID); err != nil {
			return err
		}
		t, err = getTimeline(ctx, tx, row.ID)
		t.Role = RoleOwner
		return err
	})
	return t, err
}

// TimelinePatch changes a timeline. Simulation settings can only change while
// the timeline has no ticks of its own, so its history always stays replayable.
type TimelinePatch struct {
	Name        *string         `json:"name"`
	Description *string         `json:"description"`
	Status      *string         `json:"status"`
	Seed        *int64          `json:"seed"`
	Params      json.RawMessage `json:"params"` // partial, merged over the current parameters
	Rules       *[]sim.Rule     `json:"rules"`
}

type lockedTimeline struct {
	CurrentTick int64
	ForkTick    int64
	Status      string
	ActiveJob   bool
}

func lockTimeline(ctx context.Context, tx pgx.Tx, id uuid.UUID) (lockedTimeline, error) {
	var t lockedTimeline
	err := tx.QueryRow(ctx, `SELECT current_tick, fork_tick, status FROM timelines WHERE id = $1 FOR UPDATE`, id).
		Scan(&t.CurrentTick, &t.ForkTick, &t.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, errNotFound
	}
	if err != nil {
		return t, err
	}
	// A separate statement sees jobs committed while waiting for the lock.
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM jobs WHERE timeline_id = $1 AND status IN ('queued','running'))`, id).
		Scan(&t.ActiveJob)
	return t, err
}

var errJobActive = &Error{Kind: KindConflict, Code: "job_active", Message: "a simulation job is running on this timeline"}

// UpdateTimeline renames, archives or reconfigures a timeline.
func (s *Service) UpdateTimeline(ctx context.Context, userID, id uuid.UUID, patch TimelinePatch) (t Timeline, err error) {
	err = s.tx(ctx, func(tx pgx.Tx) error {
		a, err := timelineAccess(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if err := a.requireWritable(); err != nil {
			return err
		}
		locked, err := lockTimeline(ctx, tx, id)
		if err != nil {
			return err
		}
		current, err := getTimeline(ctx, tx, id)
		if err != nil {
			return err
		}
		name, description, status := current.Name, current.Description, current.Status
		if patch.Name != nil {
			name = *patch.Name
		}
		if patch.Description != nil {
			description = *patch.Description
		}
		if name, err = checkTitle(name, description); err != nil {
			return err
		}
		if patch.Status != nil {
			if *patch.Status != "active" && *patch.Status != "archived" {
				return invalidField("status", "must be active or archived")
			}
			if *patch.Status == "archived" && locked.ActiveJob {
				return errJobActive
			}
			status = *patch.Status
		}
		seed, params, rules := current.Seed, current.Params, current.Rules
		reconfigure := patch.Seed != nil || present(patch.Params) || patch.Rules != nil
		if reconfigure {
			if locked.ActiveJob {
				return errJobActive
			}
			if locked.CurrentTick != locked.ForkTick {
				return fail(KindConflict, "timeline_has_history",
					"rules are fixed once a timeline has advanced; create a branch to change them")
			}
			if patch.Seed != nil {
				if err := checkSeed(*patch.Seed); err != nil {
					return err
				}
				seed = *patch.Seed
			}
			if present(patch.Params) {
				if params, err = overlayParams(params, patch.Params); err != nil {
					return err
				}
			}
			if patch.Rules != nil {
				rules = *patch.Rules
			}
			if err := sim.ValidateRules(params, rules, factionKeyList(current.Factions)); err != nil {
				return validation(err)
			}
		}
		paramsJSON, err := toJSON(params)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE timelines SET name=$2, description=$3, status=$4, seed=$5, rule_params=$6,
			customized = customized OR $7, updated_at=now() WHERE id=$1`,
			id, name, description, status, seed, paramsJSON, reconfigure); err != nil {
			return err
		}
		if patch.Rules != nil {
			batch := &pgx.Batch{}
			batch.Queue(`DELETE FROM timeline_rules WHERE timeline_id = $1`, id)
			if err := queueRules(batch, id, rules); err != nil {
				return err
			}
			if err := tx.SendBatch(ctx, batch).Close(); err != nil {
				return err
			}
		}
		t, err = getTimeline(ctx, tx, id)
		t.Role = RoleOwner
		return err
	})
	return t, err
}

// DeleteTimeline removes a leaf timeline that is not the universe's only root.
func (s *Service) DeleteTimeline(ctx context.Context, userID, id uuid.UUID) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		a, err := timelineAccess(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if err := a.requireWritable(); err != nil {
			return err
		}
		// Serialize deletions so two roots cannot be removed at once.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM universes WHERE id = $1 FOR UPDATE`, a.UniverseID); err != nil {
			return err
		}
		locked, err := lockTimeline(ctx, tx, id)
		if err != nil {
			return err
		}
		if locked.ActiveJob {
			return errJobActive
		}
		var children, otherRoots bool
		var isRoot bool
		if err := tx.QueryRow(ctx, `SELECT
			EXISTS(SELECT 1 FROM timelines WHERE parent_id = $1),
			EXISTS(SELECT 1 FROM timelines WHERE universe_id = $2 AND parent_id IS NULL AND id <> $1),
			(SELECT parent_id IS NULL FROM timelines WHERE id = $1)`, id, a.UniverseID).
			Scan(&children, &otherRoots, &isRoot); err != nil {
			return err
		}
		if children {
			return fail(KindConflict, "timeline_has_children", "delete the branches of this timeline first")
		}
		if isRoot && !otherRoots {
			return fail(KindConflict, "last_root_timeline", "a universe must keep at least one root timeline")
		}
		if _, err := tx.Exec(ctx, `DELETE FROM timelines WHERE id = $1`, id); err != nil {
			return err
		}
		return touchUniverse(ctx, tx, a.UniverseID)
	})
}
