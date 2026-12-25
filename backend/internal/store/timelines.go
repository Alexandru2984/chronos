package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"chronos/backend/internal/sim"

	"github.com/jackc/pgx/v5"
)

func (s *Store) ListTimelines(ctx context.Context, universeID string) ([]Timeline, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT t.id, t.universe_id, t.parent_timeline_id, t.fork_tick, t.name, t.description,
		        t.current_tick, t.status, t.rules, t.created_at, t.updated_at,
		        (SELECT s.state_hash FROM snapshots s WHERE s.timeline_id = t.id AND s.tick = t.current_tick) AS head_hash
		 FROM timelines t WHERE t.universe_id = $1 ORDER BY t.created_at, t.id`, universeID)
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

// ListAccessibleTimelines returns every timeline in universes owned by or
// shared with the user, including the owning universe's name.
func (s *Store) ListAccessibleTimelines(ctx context.Context, userID string) ([]Timeline, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT t.id, t.universe_id, t.parent_timeline_id, t.fork_tick, t.name, t.description,
		        t.current_tick, t.status, t.rules, t.created_at, t.updated_at, u.name,
		        (SELECT s.state_hash FROM snapshots s WHERE s.timeline_id = t.id AND s.tick = t.current_tick)
		 FROM timelines t
		 JOIN universes u ON u.id = t.universe_id
		 LEFT JOIN universe_shares sh ON sh.universe_id = u.id AND sh.user_id = $1
		 WHERE u.owner_id = $1 OR sh.user_id = $1
		 ORDER BY u.name, t.created_at, t.id LIMIT 500`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Timeline{}
	for rows.Next() {
		var t Timeline
		var rulesJSON []byte
		if err := rows.Scan(&t.ID, &t.UniverseID, &t.ParentTimelineID, &t.ForkTick, &t.Name, &t.Description,
			&t.CurrentTick, &t.Status, &rulesJSON, &t.CreatedAt, &t.UpdatedAt, &t.UniverseName, &t.HeadHash); err != nil {
			return nil, err
		}
		t.Rules = sim.DefaultRules()
		if err := json.Unmarshal(rulesJSON, &t.Rules); err != nil {
			return nil, err
		}
		t.Events = []sim.Event{}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) GetTimeline(ctx context.Context, timelineID string) (Timeline, error) {
	t, err := scanTimeline(s.pool.QueryRow(ctx,
		`SELECT t.id, t.universe_id, t.parent_timeline_id, t.fork_tick, t.name, t.description,
		        t.current_tick, t.status, t.rules, t.created_at, t.updated_at,
		        (SELECT s.state_hash FROM snapshots s WHERE s.timeline_id = t.id AND s.tick = t.current_tick) AS head_hash
		 FROM timelines t WHERE t.id = $1`, timelineID))
	if err != nil {
		return Timeline{}, mapErr(err)
	}
	events, err := readEvents(ctx, s.pool, timelineID, "")
	if err != nil {
		return Timeline{}, err
	}
	t.Events = events
	return t, nil
}

type scanner interface{ Scan(...any) error }

func scanTimeline(row scanner) (Timeline, error) {
	var t Timeline
	var rulesJSON []byte
	err := row.Scan(&t.ID, &t.UniverseID, &t.ParentTimelineID, &t.ForkTick, &t.Name, &t.Description,
		&t.CurrentTick, &t.Status, &rulesJSON, &t.CreatedAt, &t.UpdatedAt, &t.HeadHash)
	if err != nil {
		return Timeline{}, err
	}
	t.Rules = sim.DefaultRules()
	if err := json.Unmarshal(rulesJSON, &t.Rules); err != nil {
		return Timeline{}, err
	}
	t.Events = []sim.Event{}
	return t, nil
}

func (s *Store) CreateRootTimeline(ctx context.Context, universeID, name, description string) (Timeline, error) {
	var def UniverseDefinition
	var initialJSON []byte
	err := s.pool.QueryRow(ctx, `SELECT initial_config FROM universes WHERE id = $1`, universeID).Scan(&initialJSON)
	if err != nil {
		return Timeline{}, mapErr(err)
	}
	if err := json.Unmarshal(initialJSON, &def); err != nil {
		return Timeline{}, err
	}
	state := sim.InitialState(def.Seed, def.Factions, def.Relationships)
	hash, err := sim.Hash(state)
	if err != nil {
		return Timeline{}, err
	}
	stateJSON, err := json.Marshal(state)
	if err != nil {
		return Timeline{}, err
	}
	rulesJSON, err := json.Marshal(def.Rules)
	if err != nil {
		return Timeline{}, err
	}
	id, err := NewUUID()
	if err != nil {
		return Timeline{}, err
	}
	if name == "" {
		name = "Root Timeline"
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Timeline{}, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx,
		`INSERT INTO timelines(id, universe_id, parent_timeline_id, fork_tick, name, description, current_tick, status, rules)
		 VALUES ($1,$2,NULL,0,$3,$4,0,'active',$5)`, id, universeID, name, description, rulesJSON); err != nil {
		return Timeline{}, err
	}
	events := make([]sim.Event, len(def.Events))
	for i, e := range def.Events {
		e.Status = sim.EventStatusPending
		e.ExecutionTick = nil
		events[i] = e
	}
	if err := insertEvents(ctx, tx, id, events); err != nil {
		return Timeline{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO snapshots(timeline_id, tick, state, state_hash) VALUES ($1,0,$2,$3)`, id, stateJSON, hash); err != nil {
		return Timeline{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Timeline{}, err
	}
	return s.GetTimeline(ctx, id)
}

// ForkTimeline creates an independent child timeline from an exact committed
// snapshot of its parent at forkTick.
func (s *Store) ForkTimeline(ctx context.Context, parentID string, forkTick int64, name, description string) (Timeline, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Timeline{}, err
	}
	defer tx.Rollback(ctx)

	var universeID string
	var parentCurrent int64
	var rulesJSON []byte
	err = tx.QueryRow(ctx,
		`SELECT universe_id, current_tick, rules FROM timelines WHERE id = $1 FOR UPDATE`, parentID,
	).Scan(&universeID, &parentCurrent, &rulesJSON)
	if err != nil {
		return Timeline{}, mapErr(err)
	}
	if forkTick < 0 || forkTick > parentCurrent {
		return Timeline{}, fmt.Errorf("%w: fork tick must be between 0 and parent current tick %d", ErrInvalid, parentCurrent)
	}
	var stateJSON, hash []byte
	if err := tx.QueryRow(ctx,
		`SELECT state, state_hash FROM snapshots WHERE timeline_id = $1 AND tick = $2`, parentID, forkTick,
	).Scan(&stateJSON, &hash); err != nil {
		return Timeline{}, fmt.Errorf("%w: snapshot at fork tick %d not found", ErrNotFound, forkTick)
	}
	var state sim.State
	if err := json.Unmarshal(stateJSON, &state); err != nil {
		return Timeline{}, err
	}
	// Cycle guard (parent pointer is immutable, but defense in depth).
	var cycle int
	if err := tx.QueryRow(ctx,
		`WITH RECURSIVE ancestors(id) AS (
			SELECT parent_timeline_id FROM timelines WHERE id = $1 AND parent_timeline_id IS NOT NULL
			UNION ALL
			SELECT t.parent_timeline_id FROM timelines t JOIN ancestors a ON t.id = a.id WHERE t.parent_timeline_id IS NOT NULL
		 ) SELECT count(*) FROM ancestors WHERE id = $1`, parentID,
	).Scan(&cycle); err != nil {
		return Timeline{}, err
	}
	if cycle > 0 {
		return Timeline{}, fmt.Errorf("%w: cyclic timeline ancestry", ErrInvalid)
	}

	newID, err := NewUUID()
	if err != nil {
		return Timeline{}, err
	}
	if name == "" {
		name = fmt.Sprintf("Branch at tick %d", forkTick)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO timelines(id, universe_id, parent_timeline_id, fork_tick, name, description,
		 current_tick, status, rules)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,'active',$8)`,
		newID, universeID, parentID, forkTick, name, description, forkTick, rulesJSON); err != nil {
		return Timeline{}, err
	}
	executed := make(map[string]bool, len(state.ExecutedEventIDs))
	for _, id := range state.ExecutedEventIDs {
		executed[id] = true
	}
	parentEvents, err := readEvents(ctx, tx, parentID, "")
	if err != nil {
		return Timeline{}, err
	}
	childEvents := make([]sim.Event, 0, len(parentEvents))
	for _, e := range parentEvents {
		if executed[e.ID] {
			e.Status = sim.EventStatusExecuted
			if e.ExecutionTick == nil {
				t := forkTick
				e.ExecutionTick = &t
			}
		} else {
			e.Status = sim.EventStatusPending
			e.ExecutionTick = nil
		}
		childEvents = append(childEvents, e)
	}
	if err := insertEvents(ctx, tx, newID, childEvents); err != nil {
		return Timeline{}, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO snapshots(timeline_id, tick, state, state_hash) VALUES ($1,$2,$3,$4)`,
		newID, forkTick, stateJSON, string(hash)); err != nil {
		return Timeline{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Timeline{}, err
	}
	return s.GetTimeline(ctx, newID)
}

func (s *Store) UpdateTimeline(ctx context.Context, timelineID string, name, description, status string) (Timeline, error) {
	if name != "" && (len(name) > 160) {
		return Timeline{}, fmt.Errorf("%w: invalid name", ErrInvalid)
	}
	if description != "" && len(description) > 2000 {
		return Timeline{}, fmt.Errorf("%w: description too long", ErrInvalid)
	}
	if status != "" && status != "active" && status != "archived" {
		return Timeline{}, fmt.Errorf("%w: invalid status", ErrInvalid)
	}
	var id string
	err := s.pool.QueryRow(ctx,
		`UPDATE timelines SET name = COALESCE($2, name), description = COALESCE($3, description),
		 status = COALESCE($4, status), updated_at = now()
		 WHERE id = $1 RETURNING id`,
		timelineID, nullableString(name), nullableString(description), nullableString(status)).Scan(&id)
	if err != nil {
		return Timeline{}, mapErr(err)
	}
	return s.GetTimeline(ctx, id)
}

func (s *Store) DeleteTimeline(ctx context.Context, timelineID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var parent *string
	var isRoot bool
	err = tx.QueryRow(ctx,
		`SELECT parent_timeline_id FROM timelines WHERE id = $1 FOR UPDATE`, timelineID).Scan(&parent)
	if err != nil {
		return mapErr(err)
	}
	isRoot = parent == nil
	var children int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM timelines WHERE parent_timeline_id = $1`, timelineID).Scan(&children); err != nil {
		return err
	}
	if children > 0 {
		return fmt.Errorf("%w: delete child timelines first", ErrConflict)
	}
	var active int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM simulation_jobs WHERE timeline_id = $1 AND status IN ('queued','running')`, timelineID,
	).Scan(&active); err != nil {
		return err
	}
	if active > 0 {
		return ErrJobActive
	}
	if isRoot {
		var roots int
		if err := tx.QueryRow(ctx,
			`SELECT count(*) FROM timelines WHERE universe_id = (SELECT universe_id FROM timelines WHERE id = $1)
			 AND parent_timeline_id IS NULL`, timelineID).Scan(&roots); err != nil {
			return err
		}
		if roots <= 1 {
			return fmt.Errorf("%w: cannot delete the last root timeline of a universe", ErrConflict)
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM timelines WHERE id = $1`, timelineID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) GetSnapshot(ctx context.Context, timelineID string, tick int64) (Snapshot, error) {
	var snap Snapshot
	var stateJSON []byte
	err := s.pool.QueryRow(ctx,
		`SELECT timeline_id, tick, state, state_hash, created_at
		 FROM snapshots WHERE timeline_id = $1 AND tick = $2`, timelineID, tick,
	).Scan(&snap.TimelineID, &snap.Tick, &stateJSON, &snap.StateHash, &snap.CreatedAt)
	if err != nil {
		return Snapshot{}, mapErr(err)
	}
	if err := json.Unmarshal(stateJSON, &snap.State); err != nil {
		return Snapshot{}, err
	}
	return snap, nil
}

func (s *Store) ListSnapshots(ctx context.Context, timelineID string, limit, offset int) ([]Snapshot, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.pool.Query(ctx,
		`SELECT timeline_id, tick, state, state_hash, created_at
		 FROM snapshots WHERE timeline_id = $1 ORDER BY tick ASC LIMIT $2 OFFSET $3`, timelineID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Snapshot{}
	for rows.Next() {
		var snap Snapshot
		var stateJSON []byte
		if err := rows.Scan(&snap.TimelineID, &snap.Tick, &stateJSON, &snap.StateHash, &snap.CreatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(stateJSON, &snap.State); err != nil {
			return nil, err
		}
		out = append(out, snap)
	}
	return out, rows.Err()
}

func (s *Store) ListEventExecutions(ctx context.Context, timelineID string, limit int) ([]EventExecution, error) {
	if limit <= 0 || limit > 5000 {
		limit = 500
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, timeline_id, tick, event_id, event_name, source, effects, created_at
		 FROM event_executions WHERE timeline_id = $1 ORDER BY tick ASC, event_id ASC LIMIT $2`, timelineID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EventExecution{}
	for rows.Next() {
		var ee EventExecution
		var effects []byte
		if err := rows.Scan(&ee.ID, &ee.TimelineID, &ee.Tick, &ee.EventID, &ee.EventName, &ee.Source, &effects, &ee.CreatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(effects, &ee.Effects); err != nil {
			return nil, err
		}
		out = append(out, ee)
	}
	return out, rows.Err()
}

func (s *Store) ListEvents(ctx context.Context, timelineID string) ([]sim.Event, error) {
	return readEvents(ctx, s.pool, timelineID, "")
}

func (s *Store) AddEvent(ctx context.Context, timelineID string, e sim.Event) (sim.Event, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return sim.Event{}, err
	}
	defer tx.Rollback(ctx)
	if err := validateNewEvent(ctx, tx, timelineID, e); err != nil {
		return sim.Event{}, err
	}
	e.Status = sim.EventStatusPending
	e.ExecutionTick = nil
	tb, err := json.Marshal(e.Trigger)
	if err != nil {
		return sim.Event{}, err
	}
	eb, err := json.Marshal(e.Effects)
	if err != nil {
		return sim.Event{}, err
	}
	_, err = tx.Exec(ctx,
		`INSERT INTO timeline_events(timeline_id, id, name, description, trigger, effects, status)
		 VALUES ($1,$2,$3,$4,$5,$6,'pending')`,
		timelineID, e.ID, e.Name, e.Description, tb, eb)
	if isUniqueViolation(err) {
		return sim.Event{}, fmt.Errorf("%w: event id %q already exists", ErrConflict, e.ID)
	}
	if err != nil {
		return sim.Event{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return sim.Event{}, err
	}
	return e, nil
}

func (s *Store) UpdateEvent(ctx context.Context, timelineID, eventID string, e sim.Event) (sim.Event, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return sim.Event{}, err
	}
	defer tx.Rollback(ctx)
	var status string
	var execTick *int64
	err = tx.QueryRow(ctx, `SELECT status, execution_tick FROM timeline_events WHERE timeline_id = $1 AND id = $2 FOR UPDATE`,
		timelineID, eventID).Scan(&status, &execTick)
	if err != nil {
		return sim.Event{}, mapErr(err)
	}
	if status != sim.EventStatusPending {
		return sim.Event{}, fmt.Errorf("%w: executed events cannot be modified", ErrConflict)
	}
	e.ID = eventID
	if err := validateNewEvent(ctx, tx, timelineID, e); err != nil {
		return sim.Event{}, err
	}
	e.Status = sim.EventStatusPending
	e.ExecutionTick = nil
	tb, err := json.Marshal(e.Trigger)
	if err != nil {
		return sim.Event{}, err
	}
	eb, err := json.Marshal(e.Effects)
	if err != nil {
		return sim.Event{}, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE timeline_events SET name=$3, description=$4, trigger=$5, effects=$6
		 WHERE timeline_id=$1 AND id=$2`, timelineID, eventID, e.Name, e.Description, tb, eb); err != nil {
		return sim.Event{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return sim.Event{}, err
	}
	return e, nil
}

func (s *Store) DeleteEvent(ctx context.Context, timelineID, eventID string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM timeline_events WHERE timeline_id = $1 AND id = $2 AND status = 'pending'`, timelineID, eventID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: event not found or already executed", ErrNotFound)
	}
	return nil
}

// UpdateTimelineRules replaces the rules of a timeline after validating them
// against its head state. Active jobs must not be running.
func (s *Store) UpdateTimelineRules(ctx context.Context, timelineID string, rules sim.Rules) (Timeline, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Timeline{}, err
	}
	defer tx.Rollback(ctx)
	var stateJSON []byte
	if err := tx.QueryRow(ctx,
		`SELECT state FROM snapshots WHERE timeline_id = $1 ORDER BY tick DESC LIMIT 1`, timelineID).Scan(&stateJSON); err != nil {
		return Timeline{}, mapErr(err)
	}
	var state sim.State
	if err := json.Unmarshal(stateJSON, &state); err != nil {
		return Timeline{}, err
	}
	events, err := readEvents(ctx, tx, timelineID, "")
	if err != nil {
		return Timeline{}, err
	}
	if err := sim.ValidateConfig(sim.Config{Seed: 1, Rules: rules, Events: events}, state); err != nil {
		return Timeline{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	var active int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM simulation_jobs WHERE timeline_id = $1 AND status IN ('queued','running')`, timelineID,
	).Scan(&active); err != nil {
		return Timeline{}, err
	}
	if active > 0 {
		return Timeline{}, ErrJobActive
	}
	rb, err := json.Marshal(rules)
	if err != nil {
		return Timeline{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE timelines SET rules = $2, updated_at = now() WHERE id = $1`, timelineID, rb); err != nil {
		return Timeline{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Timeline{}, err
	}
	return s.GetTimeline(ctx, timelineID)
}

type querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func validateNewEvent(ctx context.Context, q querier, timelineID string, e sim.Event) error {
	if e.ID == "" || len(e.ID) > 80 || strings.ContainsAny(e.ID, " \t\n'\"") {
		return fmt.Errorf("%w: invalid event id", ErrInvalid)
	}
	if e.Status == "" {
		e.Status = sim.EventStatusPending
	}
	if e.Status != sim.EventStatusPending {
		return fmt.Errorf("%w: new events must have pending status", ErrInvalid)
	}
	if e.Name == "" || len(e.Name) > 160 {
		return fmt.Errorf("%w: invalid event name", ErrInvalid)
	}
	var stateJSON []byte
	if err := q.QueryRow(ctx,
		`SELECT state FROM snapshots WHERE timeline_id = $1 ORDER BY tick DESC LIMIT 1`, timelineID).Scan(&stateJSON); err != nil {
		return mapErr(err)
	}
	var state sim.State
	if err := json.Unmarshal(stateJSON, &state); err != nil {
		return err
	}
	// Reject effect references to unknown factions/relationships and invalid triggers.
	cfg := sim.Config{Rules: sim.DefaultRules(), Events: []sim.Event{e}}
	if err := sim.ValidateConfig(cfg, state); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return nil
}

// CommitTick transactionally persists one deterministic tick and its event records.
func (s *Store) CommitTick(ctx context.Context, timelineID, jobID string, expectedTick int64,
	state sim.State, executions []sim.Execution) (string, error) {
	hash, err := sim.Hash(state)
	if err != nil {
		return "", err
	}
	stateJSON, err := json.Marshal(state)
	if err != nil {
		return "", err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var current int64
	if err := tx.QueryRow(ctx, `SELECT current_tick FROM timelines WHERE id = $1 FOR UPDATE`, timelineID).Scan(&current); err != nil {
		return "", mapErr(err)
	}
	if current != expectedTick || state.Tick != expectedTick+1 {
		return "", fmt.Errorf("%w: timeline tick changed from %d", ErrConflict, expectedTick)
	}
	var existingHash string
	err = tx.QueryRow(ctx, `SELECT state_hash FROM snapshots WHERE timeline_id = $1 AND tick = $2`,
		timelineID, state.Tick).Scan(&existingHash)
	if err == nil {
		if existingHash != hash {
			return "", fmt.Errorf("%w: snapshot hash mismatch", ErrConflict)
		}
	} else if err != pgx.ErrNoRows {
		return "", err
	} else {
		if _, err := tx.Exec(ctx,
			`INSERT INTO snapshots(timeline_id, tick, state, state_hash) VALUES ($1,$2,$3,$4)`,
			timelineID, state.Tick, stateJSON, hash); err != nil {
			return "", err
		}
	}
	firedIDs := make([]string, 0, len(executions))
	for _, ex := range executions {
		firedIDs = append(firedIDs, ex.EventID)
		eff, err := json.Marshal(ex.Effects)
		if err != nil {
			return "", err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO event_executions(timeline_id, tick, event_id, event_name, source, effects)
			 VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT (timeline_id, tick, event_id) DO NOTHING`,
			timelineID, state.Tick, ex.EventID, ex.EventName, ex.Source, eff); err != nil {
			return "", err
		}
	}
	if len(firedIDs) > 0 {
		if _, err := tx.Exec(ctx,
			`UPDATE timeline_events SET status = 'executed', execution_tick = $3
			 WHERE timeline_id = $1 AND id = ANY($2::text[]) AND status = 'pending'`,
			timelineID, firedIDs, state.Tick); err != nil {
			return "", err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE timelines SET current_tick = $2, updated_at = now() WHERE id = $1`,
		timelineID, state.Tick); err != nil {
		return "", err
	}
	if jobID != "" {
		if _, err := tx.Exec(ctx,
			`UPDATE simulation_jobs SET progressed_ticks = progressed_ticks + 1, last_hash = $2 WHERE id = $1`,
			jobID, hash); err != nil {
			return "", err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return hash, nil
}
