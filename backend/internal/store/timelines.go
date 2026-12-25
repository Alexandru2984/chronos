package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"chronos/internal/sim"

	"github.com/jackc/pgx/v5"
)

func (s *Store) GetTimeline(ctx context.Context, id string) (*Timeline, error) {
	const q = `SELECT id::text, universe_id::text, parent_id::text, fork_tick, name, description, seed,
                      config, current_tick, state_hash, status, created_at, updated_at
               FROM timelines WHERE id=$1::uuid`
	return s.scanTimeline(s.pool.QueryRow(ctx, q, id))
}

func (s *Store) scanTimeline(row pgx.Row) (*Timeline, error) {
	var t Timeline
	var parentID, stateHash *string
	var config []byte
	err := row.Scan(&t.ID, &t.UniverseID, &parentID, &t.ForkTick, &t.Name, &t.Description, &t.Seed,
		&config, &t.CurrentTick, &stateHash, &t.Status, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	t.ParentID = parentID
	t.StateHash = stateHash
	t.Config = config
	return &t, nil
}

// RootTimelineID returns the identifier of a universe's root timeline.
func (s *Store) RootTimelineID(ctx context.Context, universeID string) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `SELECT id::text FROM timelines WHERE universe_id=$1::uuid AND parent_id IS NULL ORDER BY created_at LIMIT 1`, universeID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

func (s *Store) ListTimelines(ctx context.Context, universeID string) ([]Timeline, error) {
	const q = `SELECT id::text, universe_id::text, parent_id::text, fork_tick, name, description, seed,
                      config, current_tick, state_hash, status, created_at, updated_at
               FROM timelines WHERE universe_id=$1::uuid ORDER BY created_at ASC, id`
	rows, err := s.pool.Query(ctx, q, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Timeline{}
	for rows.Next() {
		var t Timeline
		var parentID, stateHash *string
		var config []byte
		if err := rows.Scan(&t.ID, &t.UniverseID, &parentID, &t.ForkTick, &t.Name, &t.Description, &t.Seed,
			&config, &t.CurrentTick, &stateHash, &t.Status, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		t.ParentID = parentID
		t.StateHash = stateHash
		t.Config = config
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetSnapshot returns a committed snapshot at an exact tick.
func (s *Store) GetSnapshot(ctx context.Context, timelineID string, tick int64) (*Snapshot, error) {
	const q = `SELECT id::text, timeline_id::text, tick, state, state_hash, created_at
               FROM snapshots WHERE timeline_id=$1::uuid AND tick=$2`
	var sn Snapshot
	var state []byte
	err := s.pool.QueryRow(ctx, q, timelineID, tick).Scan(&sn.ID, &sn.TimelineID, &sn.Tick, &state, &sn.StateHash, &sn.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	sn.State = state
	return &sn, nil
}

type SnapshotInfo struct {
	Tick      int64     `json:"tick"`
	StateHash string    `json:"state_hash"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Store) ListSnapshots(ctx context.Context, timelineID string) ([]SnapshotInfo, error) {
	const q = `SELECT tick, state_hash, created_at FROM snapshots WHERE timeline_id=$1::uuid ORDER BY tick ASC`
	rows, err := s.pool.Query(ctx, q, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SnapshotInfo{}
	for rows.Next() {
		var si SnapshotInfo
		if err := rows.Scan(&si.Tick, &si.StateHash, &si.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, si)
	}
	return out, rows.Err()
}

// ForkTimeline creates a child timeline inheriting the exact committed state
// of its parent at forkTick. The operation is transactional and copies the
// parent's rules, events and execution history up to the fork point.
func (s *Store) ForkTimeline(ctx context.Context, parentID, name, description string, forkTick int64) (*Timeline, error) {
	parent, err := s.GetTimeline(ctx, parentID)
	if err != nil {
		return nil, err
	}
	if forkTick < 0 || forkTick > parent.CurrentTick {
		return nil, fmt.Errorf("invalid fork tick %d (valid range 0..%d)", forkTick, parent.CurrentTick)
	}
	parentCfg, err := decodeConfig(parent.Config)
	if err != nil {
		return nil, err
	}
	snap, err := s.GetSnapshot(ctx, parentID, forkTick)
	if err != nil {
		return nil, fmt.Errorf("fork snapshot unavailable: %w", err)
	}
	childCfg := parentCfg.Clone()
	childCfg.Seed = sim.DeriveChildSeed(parent.Seed, forkTick)
	forkState, err := decodeState(snap.State)
	if err != nil {
		return nil, err
	}
	inheritedExecs, err := s.ListExecutions(ctx, parentID, forkTick)
	if err != nil {
		return nil, err
	}
	history := make([]sim.Execution, 0, len(inheritedExecs))
	for _, x := range inheritedExecs {
		history = append(history, sim.Execution{EventID: x.EventID, Tick: x.Tick})
	}
	hash, err := sim.HashCanonicalState(childCfg, forkState, history)
	if err != nil {
		return nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	configJSON, err := encodeConfig(childCfg)
	if err != nil {
		return nil, err
	}
	t := &Timeline{
		UniverseID: parent.UniverseID, ParentID: &parent.ID, ForkTick: forkTick,
		Name: name, Description: description, Seed: childCfg.Seed, Config: configJSON,
		CurrentTick: forkTick, Status: "active",
	}
	t.StateHash = &hash
	const tq = `INSERT INTO timelines (id, universe_id, parent_id, fork_tick, name, description, seed, config, current_tick, state_hash, status)
                VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8::jsonb, $9, $10, 'active')
                RETURNING id::text, created_at, updated_at`
	if err := tx.QueryRow(ctx, tq, newUUID(), t.UniverseID, parent.ID, forkTick, name, description, t.Seed, string(configJSON), forkTick, hash).
		Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return nil, fmt.Errorf("insert child timeline: %w", err)
	}
	const sq = `INSERT INTO snapshots (id, timeline_id, tick, state, state_hash)
                VALUES ($1::uuid, $2::uuid, $3, $4::jsonb, $5)`
	if _, err := tx.Exec(ctx, sq, newUUID(), t.ID, forkTick, string(snap.State), hash); err != nil {
		return nil, fmt.Errorf("copy fork snapshot: %w", err)
	}
	// Copy event definitions. Events that already fired keep their executed
	// status; scheduled events at or before the fork tick become
	// skipped_before_fork because their effect is already part of the
	// inherited state.
	const eq = `INSERT INTO events (id, timeline_id, event_id, name, description, trigger, effects, enabled, status, execution_tick)
                SELECT $2::uuid, $2::uuid, e.event_id, e.name, e.description, e.trigger, e.effects, e.enabled,
                       CASE WHEN e.execution_tick IS NOT NULL THEN 'executed'
                            WHEN e.trigger->>'kind' = 'scheduled' AND (e.trigger->>'at_tick')::bigint <= $3 THEN 'skipped_before_fork'
                            ELSE e.status END,
                       e.execution_tick
                FROM events e WHERE e.timeline_id=$1::uuid`
	if _, err := tx.Exec(ctx, eq, parentID, t.ID, forkTick); err != nil {
		return nil, fmt.Errorf("copy events: %w", err)
	}
	const xq = `INSERT INTO event_executions (id, timeline_id, event_id, tick)
                SELECT $2::uuid, $2::uuid, x.event_id, x.tick
                FROM event_executions x WHERE x.timeline_id=$1::uuid AND x.tick <= $3`
	if _, err := tx.Exec(ctx, xq, parentID, t.ID, forkTick); err != nil {
		return nil, fmt.Errorf("copy executions: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return t, nil
}

type TimelinePatch struct {
	Name        *string
	Description *string
	Status      *string
}

func (s *Store) UpdateTimeline(ctx context.Context, id string, patch TimelinePatch) (*Timeline, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var name, description, status string
	if err := tx.QueryRow(ctx, `SELECT name, description, status FROM timelines WHERE id=$1::uuid`, id).
		Scan(&name, &description, &status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if patch.Name != nil {
		name = *patch.Name
	}
	if patch.Description != nil {
		description = *patch.Description
	}
	if patch.Status != nil {
		status = *patch.Status
	}
	const q = `UPDATE timelines SET name=$2, description=$3, status=$4, updated_at=now() WHERE id=$1::uuid
               RETURNING id::text, universe_id::text, parent_id::text, fork_tick, name, description, seed,
                         config, current_tick, state_hash, status, created_at, updated_at`
	t, err := s.scanTimeline(tx.QueryRow(ctx, q, id, name, description, status))
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return t, nil
}

var ErrTimelineDelete = errors.New("timeline cannot be deleted")

func (s *Store) DeleteTimeline(ctx context.Context, id string) error {
	var parentID *string
	var childCount int
	if err := s.pool.QueryRow(ctx, `SELECT parent_id::text FROM timelines WHERE id=$1::uuid`, id).Scan(&parentID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if parentID == nil {
		return fmt.Errorf("%w: root timeline is permanent", ErrTimelineDelete)
	}
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM timelines WHERE parent_id=$1::uuid`, id).Scan(&childCount); err != nil {
		return err
	}
	if childCount > 0 {
		return fmt.Errorf("%w: delete descendant timelines first", ErrTimelineDelete)
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM timelines WHERE id=$1::uuid`, id)
	return err
}

// CommitTick atomically persists a snapshot, event executions and the new
// timeline head inside an existing transaction.
func (s *Store) CommitTick(ctx context.Context, tx pgx.Tx, timelineID string, tick int64, cfg *sim.SimulationConfig, state *sim.State, executions []sim.Execution, jobID string) error {
	hash, err := sim.HashCanonicalState(cfg, state, executionsAtOrBefore(executions, tick))
	if err != nil {
		return err
	}
	stateJSON, err := encodeState(state)
	if err != nil {
		return err
	}
	var existing string
	err = tx.QueryRow(ctx, `SELECT state_hash FROM snapshots WHERE timeline_id=$1::uuid AND tick=$2`, timelineID, tick).Scan(&existing)
	if err == nil {
		if existing != hash {
			return fmt.Errorf("snapshot integrity violation at tick %d", tick)
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	} else {
		const sq = `INSERT INTO snapshots (id, timeline_id, tick, state, state_hash)
                    VALUES ($1::uuid, $2::uuid, $3, $4::jsonb, $5)`
		if _, err := tx.Exec(ctx, sq, newUUID(), timelineID, tick, string(stateJSON), hash); err != nil {
			return fmt.Errorf("insert snapshot: %w", err)
		}
	}
	for _, ex := range executions {
		if ex.Tick != tick {
			continue
		}
		ct, err := tx.Exec(ctx, `INSERT INTO event_executions (id, timeline_id, event_id, tick)
                                 VALUES ($1::uuid, $2::uuid, $3, $4)
                                 ON CONFLICT (timeline_id, event_id, tick) DO NOTHING`, newUUID(), timelineID, ex.EventID, ex.Tick)
		if err != nil {
			return fmt.Errorf("record execution: %w", err)
		}
		if ct.RowsAffected() == 0 {
			return fmt.Errorf("event %q executed twice at tick %d", ex.EventID, ex.Tick)
		}
		if _, err := tx.Exec(ctx, `UPDATE events SET status='executed', execution_tick=$3, updated_at=now()
                                 WHERE timeline_id=$1::uuid AND event_id=$2`, timelineID, ex.EventID, ex.Tick); err != nil {
			return err
		}
	}
	const tq = `UPDATE timelines SET current_tick=$2, state_hash=$3, updated_at=now()
                WHERE id=$1::uuid AND current_tick < $2`
	if _, err := tx.Exec(ctx, tq, timelineID, tick, hash); err != nil {
		return err
	}
	if jobID != "" {
		if _, err := tx.Exec(ctx, `UPDATE simulation_jobs SET current_tick=$2 WHERE id=$1::uuid`, jobID, tick); err != nil {
			return err
		}
	}
	return nil
}

func executionsAtOrBefore(execs []sim.Execution, tick int64) []sim.Execution {
	out := make([]sim.Execution, 0, len(execs))
	for _, e := range execs {
		if e.Tick <= tick {
			out = append(out, e)
		}
	}
	return out
}

// --- events -------------------------------------------------------------

func decodeTrigger(raw []byte) (sim.Trigger, error) {
	var t sim.Trigger
	if err := json.Unmarshal(raw, &t); err != nil {
		return t, err
	}
	return t, nil
}

func (s *Store) timelineConfig(ctx context.Context, tx pgx.Tx, timelineID string) (*sim.SimulationConfig, error) {
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT config FROM timelines WHERE id=$1::uuid`, timelineID).Scan(&raw); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return decodeConfig(raw)
}

func (s *Store) validateEvent(txCtx context.Context, tx pgx.Tx, timelineID string, ev *sim.EventDefinition) error {
	cfg, err := s.timelineConfig(txCtx, tx, timelineID)
	if err != nil {
		return err
	}
	if err := sim.ValidateEvent(ev, cfg); err != nil {
		return err
	}
	var conds []sim.Condition
	if ev.Trigger.Kind == sim.TriggerConditional {
		conds = ev.Trigger.Conditions
	}
	return sim.ValidateReferences(cfg, conds, ev.Effects)
}

func (s *Store) CreateEvent(ctx context.Context, timelineID string, ev *sim.EventDefinition) (*EventRecord, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var currentTick int64
	if err := tx.QueryRow(ctx, `SELECT current_tick FROM timelines WHERE id=$1::uuid`, timelineID).Scan(&currentTick); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if ev.Trigger.Kind == sim.TriggerScheduled && ev.Trigger.AtTick <= currentTick {
		return nil, fmt.Errorf("scheduled event tick must be greater than the current tick %d", currentTick)
	}
	if err := s.validateEvent(ctx, tx, timelineID, ev); err != nil {
		return nil, err
	}
	status := "pending"
	if ev.Trigger.Kind == sim.TriggerScheduled && ev.Trigger.AtTick <= currentTick {
		status = "skipped_before_fork"
	}
	triggerJSON, _ := json.Marshal(ev.Trigger)
	effectsJSON, _ := json.Marshal(ev.Effects)
	rec := &EventRecord{TimelineID: timelineID, EventID: ev.ID, Name: ev.Name, Description: ev.Description, Enabled: ev.Enabled, Status: status}
	const q = `INSERT INTO events (id, timeline_id, event_id, name, description, trigger, effects, enabled, status)
               VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6::jsonb, $7::jsonb, $8, $9)
               RETURNING id::text, created_at, updated_at`
	if err := tx.QueryRow(ctx, q, newUUID(), timelineID, ev.ID, ev.Name, ev.Description, string(triggerJSON), string(effectsJSON), ev.Enabled, status).
		Scan(&rec.ID, &rec.CreatedAt, &rec.UpdatedAt); err != nil {
		return nil, err
	}
	rec.Trigger = triggerJSON
	rec.Effects = effectsJSON
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return rec, nil
}

func (s *Store) UpdateEvent(ctx context.Context, timelineID, eventID string, ev *sim.EventDefinition) (*EventRecord, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var executed bool
	if err := tx.QueryRow(ctx, `SELECT execution_tick IS NOT NULL FROM events WHERE timeline_id=$1::uuid AND event_id=$2`, timelineID, eventID).Scan(&executed); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if executed {
		return nil, fmt.Errorf("cannot modify an event that has already executed")
	}
	var currentTick int64
	if err := tx.QueryRow(ctx, `SELECT current_tick FROM timelines WHERE id=$1::uuid`, timelineID).Scan(&currentTick); err != nil {
		return nil, err
	}
	if ev.Trigger.Kind == sim.TriggerScheduled && ev.Trigger.AtTick <= currentTick {
		return nil, fmt.Errorf("scheduled event tick must be greater than the current tick %d", currentTick)
	}
	if err := s.validateEvent(ctx, tx, timelineID, ev); err != nil {
		return nil, err
	}
	triggerJSON, _ := json.Marshal(ev.Trigger)
	effectsJSON, _ := json.Marshal(ev.Effects)
	const q = `UPDATE events SET name=$3, description=$4, trigger=$5::jsonb, effects=$6::jsonb, enabled=$7, status='pending', updated_at=now()
               WHERE timeline_id=$1::uuid AND event_id=$2
               RETURNING id::text, created_at, updated_at`
	rec := &EventRecord{TimelineID: timelineID, EventID: eventID, Name: ev.Name, Description: ev.Description, Enabled: ev.Enabled, Status: "pending"}
	if err := tx.QueryRow(ctx, q, timelineID, eventID, ev.Name, ev.Description, string(triggerJSON), string(effectsJSON), ev.Enabled).
		Scan(&rec.ID, &rec.CreatedAt, &rec.UpdatedAt); err != nil {
		return nil, err
	}
	rec.Trigger = triggerJSON
	rec.Effects = effectsJSON
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return rec, nil
}

func (s *Store) DeleteEvent(ctx context.Context, timelineID, eventID string) error {
	var executed bool
	err := s.pool.QueryRow(ctx, `SELECT execution_tick IS NOT NULL OR EXISTS (
        SELECT 1 FROM event_executions x WHERE x.timeline_id=events.timeline_id AND x.event_id=events.event_id)
        FROM events WHERE timeline_id=$1::uuid AND event_id=$2`, timelineID, eventID).Scan(&executed)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if executed {
		return fmt.Errorf("cannot delete an event that has already executed")
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM events WHERE timeline_id=$1::uuid AND event_id=$2`, timelineID, eventID)
	return err
}

func (s *Store) ListEvents(ctx context.Context, timelineID string) ([]EventRecord, error) {
	const q = `SELECT id::text, timeline_id::text, event_id, name, description, trigger, effects, enabled, status, execution_tick, created_at, updated_at
               FROM events WHERE timeline_id=$1::uuid ORDER BY event_id`
	rows, err := s.pool.Query(ctx, q, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EventRecord{}
	for rows.Next() {
		var r EventRecord
		var trigger, effects []byte
		if err := rows.Scan(&r.ID, &r.TimelineID, &r.EventID, &r.Name, &r.Description, &trigger, &effects, &r.Enabled, &r.Status, &r.ExecutionTick, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		r.Trigger = trigger
		r.Effects = effects
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) ListExecutions(ctx context.Context, timelineID string, upToTick int64) ([]ExecutionRecord, error) {
	const q = `SELECT id::text, timeline_id::text, event_id, tick, created_at
               FROM event_executions WHERE timeline_id=$1::uuid AND tick<=$2 ORDER BY tick, event_id`
	rows, err := s.pool.Query(ctx, q, timelineID, upToTick)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ExecutionRecord{}
	for rows.Next() {
		var r ExecutionRecord
		if err := rows.Scan(&r.ID, &r.TimelineID, &r.EventID, &r.Tick, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// AllEvents returns every enabled event definition for a timeline in stable
// identifier order, regardless of execution state. It is used by deterministic
// replay, which must reconstruct the exact event set that existed over an
// interval.
func (s *Store) AllEvents(ctx context.Context, timelineID string) ([]sim.EventDefinition, error) {
	const q = `SELECT event_id, name, description, trigger, effects FROM events
               WHERE timeline_id=$1::uuid AND enabled ORDER BY event_id`
	rows, err := s.pool.Query(ctx, q, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []sim.EventDefinition{}
	for rows.Next() {
		var id, name, description string
		var trigger, effects []byte
		if err := rows.Scan(&id, &name, &description, &trigger, &effects); err != nil {
			return nil, err
		}
		var tr sim.Trigger
		if err := json.Unmarshal(trigger, &tr); err != nil {
			return nil, err
		}
		var effs []sim.Effect
		if err := json.Unmarshal(effects, &effs); err != nil {
			return nil, err
		}
		out = append(out, sim.EventDefinition{ID: id, Name: name, Description: description, Trigger: tr, Effects: effs, Enabled: true})
	}
	return out, rows.Err()
}

// PendingEvents loads events eligible to fire on future ticks. Scheduled and
// one-time conditional events that already have an execution record are
// excluded; repeatable conditional events remain eligible.
func (s *Store) PendingEvents(ctx context.Context, timelineID string) ([]sim.EventDefinition, error) {
	const eq = `SELECT event_id, name, description, trigger, effects, enabled
                FROM events WHERE timeline_id=$1::uuid AND enabled ORDER BY event_id`
	rows, err := s.pool.Query(ctx, eq, timelineID)
	if err != nil {
		return nil, err
	}
	type rowData struct {
		id, name, description string
		trigger, effects      []byte
		enabled               bool
	}
	var defs []rowData
	for rows.Next() {
		var r rowData
		if err := rows.Scan(&r.id, &r.name, &r.description, &r.trigger, &r.effects, &r.enabled); err != nil {
			rows.Close()
			return nil, err
		}
		defs = append(defs, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	const xq = `SELECT event_id, tick FROM event_executions WHERE timeline_id=$1::uuid`
	xrows, err := s.pool.Query(ctx, xq, timelineID)
	if err != nil {
		return nil, err
	}
	defer xrows.Close()
	executed := map[string]map[int64]bool{}
	for xrows.Next() {
		var eid string
		var tick int64
		if err := xrows.Scan(&eid, &tick); err != nil {
			return nil, err
		}
		if executed[eid] == nil {
			executed[eid] = map[int64]bool{}
		}
		executed[eid][tick] = true
	}
	if err := xrows.Err(); err != nil {
		return nil, err
	}

	out := []sim.EventDefinition{}
	for _, r := range defs {
		var tr sim.Trigger
		if err := json.Unmarshal(r.trigger, &tr); err != nil {
			return nil, err
		}
		var effs []sim.Effect
		if err := json.Unmarshal(r.effects, &effs); err != nil {
			return nil, err
		}
		if len(executed[r.id]) > 0 {
			if tr.Kind == sim.TriggerScheduled || (tr.Kind == sim.TriggerConditional && tr.Once) {
				continue
			}
		}
		out = append(out, sim.EventDefinition{
			ID: r.id, Name: r.name, Description: r.description,
			Trigger: tr, Effects: effs, Enabled: r.enabled,
		})
	}
	return out, nil
}
