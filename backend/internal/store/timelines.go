package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"chronos/internal/engine"
)

const timelineCols = `id, universe_id, parent_timeline_id, fork_tick, base_tick, name, description, current_tick, config, status, archived_at, created_at, updated_at`

func scanTimeline(row pgx.Row) (Timeline, error) {
	var t Timeline
	var cfg []byte
	err := row.Scan(&t.ID, &t.UniverseID, &t.ParentTimelineID, &t.ForkTick, &t.BaseTick, &t.Name, &t.Description, &t.CurrentTick, &cfg, &t.Status, &t.ArchivedAt, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return Timeline{}, err
	}
	if len(cfg) > 0 {
		if err := json.Unmarshal(cfg, &t.Config); err != nil {
			return Timeline{}, fmt.Errorf("decode timeline config: %w", err)
		}
	}
	return t, nil
}

// ListTimelines returns timelines for a universe ordered by creation.
func (s *Store) ListTimelines(ctx context.Context, universeID uuid.UUID) ([]Timeline, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+timelineCols+` FROM timelines WHERE universe_id = $1 ORDER BY created_at ASC, id ASC`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Timeline{}
	for rows.Next() {
		t, err := scanTimeline(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetTimeline loads a timeline by ID.
func (s *Store) GetTimeline(ctx context.Context, id uuid.UUID) (Timeline, error) {
	t, err := scanTimeline(s.Pool.QueryRow(ctx, `SELECT `+timelineCols+` FROM timelines WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Timeline{}, ErrNotFound
	}
	return t, err
}

// GetRootTimeline returns the root timeline of a universe.
func (s *Store) GetRootTimeline(ctx context.Context, universeID uuid.UUID) (Timeline, error) {
	t, err := scanTimeline(s.Pool.QueryRow(ctx, `SELECT `+timelineCols+` FROM timelines WHERE universe_id = $1 AND parent_timeline_id IS NULL`, universeID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Timeline{}, ErrNotFound
	}
	return t, err
}

// ForkInput describes a timeline fork request.
type ForkInput struct {
	ParentTimelineID uuid.UUID
	ForkTick         *int64
	Name             string
	Description      string
}

// ForkTimeline creates a child timeline inheriting the exact committed parent state at forkTick.
func (s *Store) ForkTimeline(ctx context.Context, in ForkInput) (Timeline, error) {
	if len(in.Name) < 1 || len(in.Name) > 120 {
		return Timeline{}, fmt.Errorf("%w: name must be between 1 and 120 characters", ErrInvalid)
	}
	var out Timeline
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		parent, err := scanTimeline(tx.QueryRow(ctx, `SELECT `+timelineCols+` FROM timelines WHERE id = $1 FOR UPDATE`, in.ParentTimelineID))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		u, err := lockUniverseTx(ctx, tx, parent.UniverseID)
		if err != nil {
			return err
		}
		if u.ArchivedAt != nil {
			return fmt.Errorf("%w: universe is archived", ErrConflict)
		}
		if parent.Status != "active" {
			return fmt.Errorf("%w: parent timeline is archived", ErrConflict)
		}
		forkTick := parent.CurrentTick
		if in.ForkTick != nil {
			forkTick = *in.ForkTick
		}
		if forkTick < 0 || forkTick > parent.CurrentTick {
			return fmt.Errorf("%w: fork_tick must be between 0 and parent current tick %d", ErrInvalid, parent.CurrentTick)
		}
		// Verify the fork snapshot exists.
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM snapshots WHERE timeline_id=$1 AND tick=$2)`, parent.ID, forkTick).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("%w: snapshot at tick %d does not exist", ErrInvalid, forkTick)
		}

		newID := uuid.New()
		cfgJSON, err := json.Marshal(parent.Config)
		if err != nil {
			return err
		}
		row := tx.QueryRow(ctx, `
			INSERT INTO timelines (id, universe_id, parent_timeline_id, fork_tick, base_tick, name, description, current_tick, config)
			VALUES ($1,$2,$3,$4,$4,$5,$6,$4,$7)
			RETURNING `+timelineCols,
			newID, parent.UniverseID, parent.ID, forkTick, in.Name, in.Description, cfgJSON)
		out, err = scanTimeline(row)
		if err != nil {
			return err
		}

		// Copy inherited snapshots 0..forkTick.
		rows, err := tx.Query(ctx, `SELECT tick, state, state_hash, created_at FROM snapshots WHERE timeline_id=$1 AND tick <= $2 ORDER BY tick ASC`, parent.ID, forkTick)
		if err != nil {
			return err
		}
		type snap struct {
			tick  int64
			state []byte
			hash  string
			at    time.Time
		}
		var snaps []snap
		for rows.Next() {
			var sn snap
			if err := rows.Scan(&sn.tick, &sn.state, &sn.hash, &sn.at); err != nil {
				rows.Close()
				return err
			}
			snaps = append(snaps, sn)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, sn := range snaps {
			if _, err := tx.Exec(ctx, `
				INSERT INTO snapshots (id, timeline_id, tick, state, state_hash, created_at)
				VALUES ($1,$2,$3,$4,$5,$6)`,
				uuid.New(), newID, sn.tick, sn.state, sn.hash, sn.at); err != nil {
				return err
			}
		}

		// Copy events that existed at the fork tick, and their executions up to that tick.
		evRows, err := tx.Query(ctx, `
			SELECT id, stable_id, name, description, target_faction_id, trigger_type, scheduled_tick, repeat_every, one_time, condition, chance_basis_points, effects, enabled, created_at_tick, created_at, updated_at
			FROM events WHERE timeline_id=$1 AND created_at_tick <= $2 ORDER BY stable_id ASC`, parent.ID, forkTick)
		if err != nil {
			return err
		}
		type evRow struct {
			id        uuid.UUID
			stableID  string
			name      string
			desc      string
			target    string
			trigger   string
			schedTick int64
			repeat    int64
			oneTime   bool
			condition []byte
			chance    int
			effects   []byte
			enabled   bool
			createdAt int64
			created   time.Time
			updated   time.Time
		}
		var evs []evRow
		for evRows.Next() {
			var e evRow
			if err := evRows.Scan(&e.id, &e.stableID, &e.name, &e.desc, &e.target, &e.trigger, &e.schedTick, &e.repeat, &e.oneTime, &e.condition, &e.chance, &e.effects, &e.enabled, &e.createdAt, &e.created, &e.updated); err != nil {
				evRows.Close()
				return err
			}
			evs = append(evs, e)
		}
		evRows.Close()
		if err := evRows.Err(); err != nil {
			return err
		}
		eventMap := make(map[uuid.UUID]uuid.UUID, len(evs))
		for _, e := range evs {
			nid := uuid.New()
			eventMap[e.id] = nid
			if _, err := tx.Exec(ctx, `
				INSERT INTO events (id, timeline_id, stable_id, name, description, target_faction_id, trigger_type, scheduled_tick, repeat_every, one_time, condition, chance_basis_points, effects, enabled, created_at_tick, created_at, updated_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`,
				nid, newID, e.stableID, e.name, e.desc, e.target, e.trigger, e.schedTick, e.repeat, e.oneTime, e.condition, e.chance, e.effects, e.enabled, e.createdAt, e.created, e.updated); err != nil {
				return err
			}
		}
		execRows, err := tx.Query(ctx, `SELECT event_id, event_stable_id, tick, executed_at FROM event_executions WHERE timeline_id=$1 AND tick <= $2`, parent.ID, forkTick)
		if err != nil {
			return err
		}
		type execRow struct {
			eventID uuid.UUID
			stable  string
			tick    int64
			at      time.Time
		}
		var execs []execRow
		for execRows.Next() {
			var e execRow
			if err := execRows.Scan(&e.eventID, &e.stable, &e.tick, &e.at); err != nil {
				execRows.Close()
				return err
			}
			execs = append(execs, e)
		}
		execRows.Close()
		if err := execRows.Err(); err != nil {
			return err
		}
		for _, e := range execs {
			newEvID, ok := eventMap[e.eventID]
			if !ok {
				continue
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO event_executions (id, timeline_id, event_id, event_stable_id, tick, executed_at)
				VALUES ($1,$2,$3,$4,$5,$6)`,
				uuid.New(), newID, newEvID, e.stable, e.tick, e.at); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE universes SET updated_at = now() WHERE id = $1`, parent.UniverseID)
		return err
	})
	return out, err
}

// TimelinePatch describes optional timeline changes.
type TimelinePatch struct {
	Name        *string
	Description *string
	Archived    *bool
	Config      *engine.Rules
}

// PatchTimeline applies name, description, archive status and simulation rule changes.
func (s *Store) PatchTimeline(ctx context.Context, id uuid.UUID, p TimelinePatch) (Timeline, error) {
	var out Timeline
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		t, err := scanTimeline(tx.QueryRow(ctx, `SELECT `+timelineCols+` FROM timelines WHERE id = $1 FOR UPDATE`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		u, err := lockUniverseTx(ctx, tx, t.UniverseID)
		if err != nil {
			return err
		}
		if p.Name != nil {
			if len(*p.Name) < 1 || len(*p.Name) > 120 {
				return fmt.Errorf("%w: name must be between 1 and 120 characters", ErrInvalid)
			}
			t.Name = *p.Name
		}
		if p.Description != nil {
			t.Description = *p.Description
		}
		if p.Archived != nil {
			if *p.Archived && t.Status != "archived" {
				if t.ParentTimelineID == nil && t.CurrentTick > 0 {
					// Allowing root archive is fine; it only blocks mutation.
				}
				t.Status = "archived"
				now := time.Now().UTC()
				t.ArchivedAt = &now
			} else if !*p.Archived && t.Status == "archived" {
				if u.ArchivedAt != nil {
					return fmt.Errorf("%w: restore the universe before restoring a timeline", ErrConflict)
				}
				t.Status = "active"
				t.ArchivedAt = nil
			}
		}
		if p.Config != nil {
			if u.ArchivedAt != nil {
				return fmt.Errorf("%w: universe is archived", ErrConflict)
			}
			if t.Status != "active" {
				return fmt.Errorf("%w: timeline is archived", ErrConflict)
			}
			active, err := hasActiveJobTx(ctx, tx, id)
			if err != nil {
				return err
			}
			if active {
				return fmt.Errorf("%w: timeline has an active simulation job", ErrConflict)
			}
			if t.CurrentTick != t.BaseTick {
				return fmt.Errorf("%w: rules can only be changed before advancing beyond the timeline base tick %d", ErrConflict, t.BaseTick)
			}
			t.Config = *p.Config
		}
		cfgJSON, err := json.Marshal(t.Config)
		if err != nil {
			return err
		}
		row := tx.QueryRow(ctx, `
			UPDATE timelines SET name=$2, description=$3, status=$4, archived_at=$5, config=$6, updated_at=now()
			WHERE id=$1 RETURNING `+timelineCols,
			id, t.Name, t.Description, t.Status, t.ArchivedAt, cfgJSON)
		out, err = scanTimeline(row)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE universes SET updated_at = now() WHERE id = $1`, t.UniverseID)
		return err
	})
	return out, err
}

// DeleteTimeline deletes a non-root, leaf timeline without an active job.
func (s *Store) DeleteTimeline(ctx context.Context, id uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		t, err := scanTimeline(tx.QueryRow(ctx, `SELECT `+timelineCols+` FROM timelines WHERE id = $1 FOR UPDATE`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if t.ParentTimelineID == nil {
			return fmt.Errorf("%w: the root timeline cannot be deleted; delete the universe instead", ErrConflict)
		}
		var children int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM timelines WHERE parent_timeline_id = $1`, id).Scan(&children); err != nil {
			return err
		}
		if children > 0 {
			return fmt.Errorf("%w: timeline has child timelines; delete or reparent them first", ErrConflict)
		}
		active, err := hasActiveJobTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if active {
			return fmt.Errorf("%w: timeline has an active simulation job", ErrConflict)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM timelines WHERE id = $1`, id); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE universes SET updated_at = now() WHERE id = $1`, t.UniverseID)
		return err
	})
}

func hasActiveJobTx(ctx context.Context, tx pgx.Tx, timelineID uuid.UUID) (bool, error) {
	var active bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM simulation_jobs WHERE timeline_id=$1 AND status IN ('queued','running'))`, timelineID).Scan(&active)
	return active, err
}

// ListSnapshotMetas lists snapshot metadata ordered by tick.
func (s *Store) ListSnapshotMetas(ctx context.Context, timelineID uuid.UUID, from, to int64, limit int) ([]SnapshotMeta, error) {
	q := `SELECT tick, state_hash, created_at FROM snapshots WHERE timeline_id = $1 AND tick >= $2 AND tick <= $3 ORDER BY tick ASC`
	args := []any{timelineID, from, to}
	if limit > 0 {
		q += ` LIMIT $4`
		args = append(args, limit)
	}
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SnapshotMeta{}
	for rows.Next() {
		var m SnapshotMeta
		if err := rows.Scan(&m.Tick, &m.StateHash, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ListSnapshots lists snapshots; when includeState is true full states are returned.
func (s *Store) ListSnapshots(ctx context.Context, timelineID uuid.UUID, from, to int64, limit int, includeState bool) ([]Snapshot, error) {
	cols := `tick, state_hash, created_at`
	if includeState {
		cols = `tick, state, state_hash, created_at`
	}
	q := `SELECT ` + cols + ` FROM snapshots WHERE timeline_id = $1 AND tick >= $2 AND tick <= $3 ORDER BY tick ASC`
	args := []any{timelineID, from, to}
	if limit > 0 {
		q += ` LIMIT $4`
		args = append(args, limit)
	}
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Snapshot{}
	for rows.Next() {
		var sn Snapshot
		if includeState {
			var stateJSON []byte
			if err := rows.Scan(&sn.Tick, &stateJSON, &sn.StateHash, &sn.CreatedAt); err != nil {
				return nil, err
			}
			var st engine.State
			if err := json.Unmarshal(stateJSON, &st); err != nil {
				return nil, fmt.Errorf("decode snapshot %d: %w", sn.Tick, err)
			}
			sn.State = &st
		} else {
			if err := rows.Scan(&sn.Tick, &sn.StateHash, &sn.CreatedAt); err != nil {
				return nil, err
			}
		}
		out = append(out, sn)
	}
	return out, rows.Err()
}

// GetSnapshot loads a single snapshot with full state.
func (s *Store) GetSnapshot(ctx context.Context, timelineID uuid.UUID, tick int64) (Snapshot, error) {
	var sn Snapshot
	var stateJSON []byte
	err := s.Pool.QueryRow(ctx, `
		SELECT tick, state, state_hash, created_at FROM snapshots WHERE timeline_id=$1 AND tick=$2`, timelineID, tick,
	).Scan(&sn.Tick, &stateJSON, &sn.StateHash, &sn.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Snapshot{}, ErrNotFound
	}
	if err != nil {
		return Snapshot{}, err
	}
	var st engine.State
	if err := json.Unmarshal(stateJSON, &st); err != nil {
		return Snapshot{}, err
	}
	sn.State = &st
	return sn, nil
}

// ListEvents returns timeline events with operational metadata.
func (s *Store) ListEvents(ctx context.Context, timelineID uuid.UUID) ([]TimelineEvent, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, timeline_id, stable_id, name, description, target_faction_id, trigger_type, scheduled_tick, repeat_every, one_time, condition, chance_basis_points, effects, enabled, created_at_tick, created_at, updated_at
		FROM events WHERE timeline_id=$1 ORDER BY stable_id ASC`, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TimelineEvent{}
	for rows.Next() {
		ev, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

func scanEvent(row pgx.Row) (TimelineEvent, error) {
	var e TimelineEvent
	var cond []byte
	var effects []byte
	var chance int64
	var oneTime bool
	err := row.Scan(&e.ID, &e.TimelineID, &e.Event.ID, &e.Event.Name, &e.Event.Description, &e.Event.TargetFactionID,
		&e.Event.TriggerType, &e.Event.ScheduledTick, &e.Event.RepeatEvery, &oneTime, &cond,
		&chance, &effects, &e.Event.Enabled, &e.Event.CreatedAtTick, &e.CreatedAt, &e.UpdatedAt)
	if err != nil {
		return TimelineEvent{}, err
	}
	e.Event.OneTime = &oneTime
	e.Event.ChanceBasisPoints = chance
	if len(cond) > 0 {
		var c engine.Condition
		if err := json.Unmarshal(cond, &c); err != nil {
			return TimelineEvent{}, err
		}
		e.Event.Condition = &c
	}
	if len(effects) > 0 {
		if err := json.Unmarshal(effects, &e.Event.Effects); err != nil {
			return TimelineEvent{}, err
		}
	}
	return e, nil
}

// GetEvent loads one event by ID.
func (s *Store) GetEvent(ctx context.Context, id uuid.UUID) (TimelineEvent, error) {
	e, err := scanEvent(s.Pool.QueryRow(ctx, `
		SELECT id, timeline_id, stable_id, name, description, target_faction_id, trigger_type, scheduled_tick, repeat_every, one_time, condition, chance_basis_points, effects, enabled, created_at_tick, created_at, updated_at
		FROM events WHERE id=$1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return TimelineEvent{}, ErrNotFound
	}
	return e, err
}

// GetEventByStableID loads one event by timeline and stable identifier.
func (s *Store) GetEventByStableID(ctx context.Context, timelineID uuid.UUID, stableID string) (TimelineEvent, error) {
	e, err := scanEvent(s.Pool.QueryRow(ctx, `
		SELECT id, timeline_id, stable_id, name, description, target_faction_id, trigger_type, scheduled_tick, repeat_every, one_time, condition, chance_basis_points, effects, enabled, created_at_tick, created_at, updated_at
		FROM events WHERE timeline_id=$1 AND stable_id=$2`, timelineID, stableID))
	if errors.Is(err, pgx.ErrNoRows) {
		return TimelineEvent{}, ErrNotFound
	}
	return e, err
}

// CreateEvent adds an event to a timeline. Scheduled events must target future ticks.
func (s *Store) CreateEvent(ctx context.Context, timelineID uuid.UUID, ev engine.Event) (TimelineEvent, error) {
	if err := engine.ValidateEvent(ev, 0); err != nil {
		return TimelineEvent{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	var out TimelineEvent
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		t, err := scanTimeline(tx.QueryRow(ctx, `SELECT `+timelineCols+` FROM timelines WHERE id=$1 FOR UPDATE`, timelineID))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		u, err := lockUniverseTx(ctx, tx, t.UniverseID)
		if err != nil {
			return err
		}
		if u.ArchivedAt != nil {
			return fmt.Errorf("%w: universe is archived", ErrConflict)
		}
		if t.Status != "active" {
			return fmt.Errorf("%w: timeline is archived", ErrConflict)
		}
		active, err := hasActiveJobTx(ctx, tx, timelineID)
		if err != nil {
			return err
		}
		if active {
			return fmt.Errorf("%w: timeline has an active simulation job", ErrConflict)
		}
		ev.CreatedAtTick = t.CurrentTick
		if t.Config.ConditionalRules != nil {
			_ = t.Config
		}
		if err := engine.ValidateEvent(ev, t.CurrentTick); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		if err := insertEventTx(ctx, tx, timelineID, ev); err != nil {
			if IsUniqueViolation(err) {
				return fmt.Errorf("%w: event id %q already exists on this timeline", ErrConflict, ev.ID)
			}
			return err
		}
		row := tx.QueryRow(ctx, `
			SELECT id, timeline_id, stable_id, name, description, target_faction_id, trigger_type, scheduled_tick, repeat_every, one_time, condition, chance_basis_points, effects, enabled, created_at_tick, created_at, updated_at
			FROM events WHERE timeline_id=$1 AND stable_id=$2`, timelineID, ev.ID)
		out, err = scanEvent(row)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE universes SET updated_at = now() WHERE id = $1`, t.UniverseID)
		return err
	})
	return out, err
}

// UpdateEvent patches event metadata / enabled state when no executions exist or it is still pending.
func (s *Store) UpdateEvent(ctx context.Context, eventID uuid.UUID, name, description *string, enabled *bool) (TimelineEvent, error) {
	var out TimelineEvent
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		ev, err := scanEvent(tx.QueryRow(ctx, `
			SELECT id, timeline_id, stable_id, name, description, target_faction_id, trigger_type, scheduled_tick, repeat_every, one_time, condition, chance_basis_points, effects, enabled, created_at_tick, created_at, updated_at
			FROM events WHERE id=$1 FOR UPDATE`, eventID))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		t, err := scanTimeline(tx.QueryRow(ctx, `SELECT `+timelineCols+` FROM timelines WHERE id=$1 FOR UPDATE`, ev.TimelineID))
		if err != nil {
			return err
		}
		u, err := lockUniverseTx(ctx, tx, t.UniverseID)
		if err != nil {
			return err
		}
		if u.ArchivedAt != nil {
			return fmt.Errorf("%w: universe is archived", ErrConflict)
		}
		active, err := hasActiveJobTx(ctx, tx, ev.TimelineID)
		if err != nil {
			return err
		}
		if active {
			return fmt.Errorf("%w: timeline has an active simulation job", ErrConflict)
		}
		if name != nil {
			if len(*name) < 1 || len(*name) > 120 {
				return fmt.Errorf("%w: name must be between 1 and 120 characters", ErrInvalid)
			}
			ev.Event.Name = *name
		}
		if description != nil {
			ev.Event.Description = *description
		}
		if enabled != nil && *enabled != ev.Event.Enabled {
			var execCount int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM event_executions WHERE event_id=$1`, eventID).Scan(&execCount); err != nil {
				return err
			}
			if execCount > 0 {
				return fmt.Errorf("%w: cannot change enabled state after the event has executed", ErrConflict)
			}
			ev.Event.Enabled = *enabled
		}
		row := tx.QueryRow(ctx, `
			UPDATE events SET name=$2, description=$3, enabled=$4, updated_at=now() WHERE id=$1
			RETURNING id, timeline_id, stable_id, name, description, target_faction_id, trigger_type, scheduled_tick, repeat_every, one_time, condition, chance_basis_points, effects, enabled, created_at_tick, created_at, updated_at`,
			eventID, ev.Event.Name, ev.Event.Description, ev.Event.Enabled)
		out, err = scanEvent(row)
		return err
	})
	return out, err
}

// DeleteEvent removes an event that has never executed.
func (s *Store) DeleteEvent(ctx context.Context, eventID uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		ev, err := scanEvent(tx.QueryRow(ctx, `
			SELECT id, timeline_id, stable_id, name, description, target_faction_id, trigger_type, scheduled_tick, repeat_every, one_time, condition, chance_basis_points, effects, enabled, created_at_tick, created_at, updated_at
			FROM events WHERE id=$1 FOR UPDATE`, eventID))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		t, err := scanTimeline(tx.QueryRow(ctx, `SELECT `+timelineCols+` FROM timelines WHERE id=$1 FOR UPDATE`, ev.TimelineID))
		if err != nil {
			return err
		}
		u, err := lockUniverseTx(ctx, tx, t.UniverseID)
		if err != nil {
			return err
		}
		if u.ArchivedAt != nil {
			return fmt.Errorf("%w: universe is archived", ErrConflict)
		}
		active, err := hasActiveJobTx(ctx, tx, ev.TimelineID)
		if err != nil {
			return err
		}
		if active {
			return fmt.Errorf("%w: timeline has an active simulation job", ErrConflict)
		}
		var execCount int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM event_executions WHERE event_id=$1`, eventID).Scan(&execCount); err != nil {
			return err
		}
		if execCount > 0 {
			return fmt.Errorf("%w: event already executed; execution history would be lost", ErrConflict)
		}
		_, err = tx.Exec(ctx, `DELETE FROM events WHERE id=$1`, eventID)
		return err
	})
}

// ListExecutions returns event execution history ordered by tick and stable id.
func (s *Store) ListExecutions(ctx context.Context, timelineID uuid.UUID) ([]EventExecution, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT event_stable_id, tick, executed_at FROM event_executions
		WHERE timeline_id=$1 ORDER BY tick ASC, event_stable_id ASC`, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EventExecution{}
	for rows.Next() {
		var e EventExecution
		if err := rows.Scan(&e.EventStableID, &e.Tick, &e.ExecutedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
