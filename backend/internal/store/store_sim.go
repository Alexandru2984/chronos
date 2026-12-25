package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"chronos/internal/simulation"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type FactionInput struct {
	Key         string
	Name        string
	Description string
	Population  int64
	Food        int64
	Energy      int64
	Materials   int64
	Technology  int
	Stability   int
}

func (s *Store) ReplaceFactions(ctx context.Context, universeID uuid.UUID, factions []FactionInput) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil { return err }
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM factions WHERE universe_id=$1`, universeID); err != nil { return err }
	for _, f := range factions {
		_, err := tx.Exec(ctx, `INSERT INTO factions (universe_id,key,name,description,population,food,energy,materials,technology,stability)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
			universeID, f.Key, f.Name, f.Description, f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability)
		if err != nil { return err }
	}
	return tx.Commit(ctx)
}

func (s *Store) ListFactions(ctx context.Context, universeID uuid.UUID) ([]Faction, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,universe_id,key,name,description,population,food,energy,materials,technology,stability,production_modifiers,consumption_modifiers,created_at,updated_at
		FROM factions WHERE universe_id=$1 ORDER BY key`, universeID)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []Faction
	for rows.Next() {
		var f Faction
		if err := rows.Scan(&f.ID,&f.UniverseID,&f.Key,&f.Name,&f.Description,&f.Population,&f.Food,&f.Energy,&f.Materials,&f.Technology,&f.Stability,&f.ProductionModifiers,&f.ConsumptionModifiers,&f.CreatedAt,&f.UpdatedAt); err != nil { return nil, err }
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Store) CreateTimeline(ctx context.Context, t Timeline) (Timeline, error) {
	if t.Config == nil { t.Config = json.RawMessage(`{}`) }
	if t.Status == "" { t.Status = "active" }
	err := s.pool.QueryRow(ctx, `INSERT INTO timelines (universe_id,parent_timeline_id,fork_tick,name,description,current_tick,status,config)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		RETURNING id,universe_id,parent_timeline_id,fork_tick,name,description,current_tick,status,config,created_at,updated_at`,
		t.UniverseID, t.ParentTimelineID, t.ForkTick, t.Name, t.Description, t.CurrentTick, t.Status, t.Config).
		Scan(&t.ID,&t.UniverseID,&t.ParentTimelineID,&t.ForkTick,&t.Name,&t.Description,&t.CurrentTick,&t.Status,&t.Config,&t.CreatedAt,&t.UpdatedAt)
	return t, err
}

func (s *Store) ListTimelinesByUniverse(ctx context.Context, universeID uuid.UUID) ([]Timeline, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,universe_id,parent_timeline_id,fork_tick,name,description,current_tick,status,config,created_at,updated_at
		FROM timelines WHERE universe_id=$1 ORDER BY created_at ASC`, universeID)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []Timeline
	for rows.Next() {
		var t Timeline
		if err := rows.Scan(&t.ID,&t.UniverseID,&t.ParentTimelineID,&t.ForkTick,&t.Name,&t.Description,&t.CurrentTick,&t.Status,&t.Config,&t.CreatedAt,&t.UpdatedAt); err != nil { return nil, err }
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) GetTimeline(ctx context.Context, id uuid.UUID) (Timeline, error) {
	var t Timeline
	err := s.pool.QueryRow(ctx, `SELECT id,universe_id,parent_timeline_id,fork_tick,name,description,current_tick,status,config,created_at,updated_at FROM timelines WHERE id=$1`, id).
		Scan(&t.ID,&t.UniverseID,&t.ParentTimelineID,&t.ForkTick,&t.Name,&t.Description,&t.CurrentTick,&t.Status,&t.Config,&t.CreatedAt,&t.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) { return Timeline{}, ErrNotFound }
	return t, err
}

func (s *Store) UpdateTimeline(ctx context.Context, t Timeline) (Timeline, error) {
	if t.Config == nil { t.Config = json.RawMessage(`{}`) }
	err := s.pool.QueryRow(ctx, `UPDATE timelines SET name=$2,description=$3,status=$4,config=$5,updated_at=now() WHERE id=$1
		RETURNING id,universe_id,parent_timeline_id,fork_tick,name,description,current_tick,status,config,created_at,updated_at`,
		t.ID, t.Name, t.Description, t.Status, t.Config).
		Scan(&t.ID,&t.UniverseID,&t.ParentTimelineID,&t.ForkTick,&t.Name,&t.Description,&t.CurrentTick,&t.Status,&t.Config,&t.CreatedAt,&t.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) { return Timeline{}, ErrNotFound }
	return t, err
}

func (s *Store) DeleteTimeline(ctx context.Context, id uuid.UUID) error {
	// prevent deleting root? allow if no children.
	var childCount int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(1) FROM timelines WHERE parent_timeline_id=$1`, id).Scan(&childCount); err != nil { return err }
	if childCount > 0 { return fmt.Errorf("%w: timeline has child timelines", ErrConflict) }
	ct, err := s.pool.Exec(ctx, `DELETE FROM timelines WHERE id=$1`, id)
	if err != nil { return err }
	if ct.RowsAffected() == 0 { return ErrNotFound }
	return nil
}

func (s *Store) CreateSnapshot(ctx context.Context, timelineID uuid.UUID, state simulation.State) (Snapshot, error) {
	state = state.Canonical()
	b, err := json.Marshal(state)
	if err != nil { return Snapshot{}, err }
	h, err := state.Hash()
	if err != nil { return Snapshot{}, err }
	var snap Snapshot
	err = s.pool.QueryRow(ctx, `INSERT INTO snapshots (timeline_id,tick,state,state_hash) VALUES ($1,$2,$3,$4)
		ON CONFLICT (timeline_id,tick) DO UPDATE SET state=EXCLUDED.state, state_hash=EXCLUDED.state_hash
		RETURNING id,timeline_id,tick,state,state_hash,created_at`, timelineID, state.Tick, b, h).
		Scan(&snap.ID,&snap.TimelineID,&snap.Tick,&snap.State,&snap.StateHash,&snap.CreatedAt)
	return snap, err
}

func (s *Store) GetSnapshot(ctx context.Context, timelineID uuid.UUID, tick int64) (Snapshot, error) {
	var snap Snapshot
	err := s.pool.QueryRow(ctx, `SELECT id,timeline_id,tick,state,state_hash,created_at FROM snapshots WHERE timeline_id=$1 AND tick=$2`, timelineID, tick).
		Scan(&snap.ID,&snap.TimelineID,&snap.Tick,&snap.State,&snap.StateHash,&snap.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) { return Snapshot{}, ErrNotFound }
	return snap, err
}

func (s *Store) GetLatestSnapshot(ctx context.Context, timelineID uuid.UUID) (Snapshot, error) {
	var snap Snapshot
	err := s.pool.QueryRow(ctx, `SELECT id,timeline_id,tick,state,state_hash,created_at FROM snapshots WHERE timeline_id=$1 ORDER BY tick DESC LIMIT 1`, timelineID).
		Scan(&snap.ID,&snap.TimelineID,&snap.Tick,&snap.State,&snap.StateHash,&snap.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) { return Snapshot{}, ErrNotFound }
	return snap, err
}

func (s *Store) ListSnapshots(ctx context.Context, timelineID uuid.UUID, from, to *int64, limit int) ([]Snapshot, error) {
	if limit <= 0 || limit > 5000 { limit = 1000 }
	q := `SELECT id,timeline_id,tick,state,state_hash,created_at FROM snapshots WHERE timeline_id=$1`
	args := []any{timelineID}
	n := 2
	if from != nil { q += fmt.Sprintf(" AND tick >= $%d", n); args = append(args, *from); n++ }
	if to != nil { q += fmt.Sprintf(" AND tick <= $%d", n); args = append(args, *to); n++ }
	q += fmt.Sprintf(" ORDER BY tick ASC LIMIT $%d", n)
	args = append(args, limit)
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []Snapshot
	for rows.Next() {
		var snap Snapshot
		if err := rows.Scan(&snap.ID,&snap.TimelineID,&snap.Tick,&snap.State,&snap.StateHash,&snap.CreatedAt); err != nil { return nil, err }
		out = append(out, snap)
	}
	return out, rows.Err()
}

func (s *Store) CreateEvent(ctx context.Context, e Event) (Event, error) {
	err := s.pool.QueryRow(ctx, `INSERT INTO events (timeline_id,key,name,description,kind,trigger,effect,status,scheduled_tick)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING id,timeline_id,key,name,description,kind,trigger,effect,status,scheduled_tick,executed_tick,created_at,updated_at`,
		e.TimelineID,e.Key,e.Name,e.Description,e.Kind,e.Trigger,e.Effect,e.Status,e.ScheduledTick).
		Scan(&e.ID,&e.TimelineID,&e.Key,&e.Name,&e.Description,&e.Kind,&e.Trigger,&e.Effect,&e.Status,&e.ScheduledTick,&e.ExecutedTick,&e.CreatedAt,&e.UpdatedAt)
	return e, err
}

func (s *Store) ListEvents(ctx context.Context, timelineID uuid.UUID) ([]Event, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,timeline_id,key,name,description,kind,trigger,effect,status,scheduled_tick,executed_tick,created_at,updated_at FROM events WHERE timeline_id=$1 ORDER BY created_at ASC`, timelineID)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID,&e.TimelineID,&e.Key,&e.Name,&e.Description,&e.Kind,&e.Trigger,&e.Effect,&e.Status,&e.ScheduledTick,&e.ExecutedTick,&e.CreatedAt,&e.UpdatedAt); err != nil { return nil, err }
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) GetPendingEvents(ctx context.Context, timelineID uuid.UUID) ([]Event, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,timeline_id,key,name,description,kind,trigger,effect,status,scheduled_tick,executed_tick,created_at,updated_at FROM events WHERE timeline_id=$1 AND status='pending' ORDER BY key`, timelineID)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID,&e.TimelineID,&e.Key,&e.Name,&e.Description,&e.Kind,&e.Trigger,&e.Effect,&e.Status,&e.ScheduledTick,&e.ExecutedTick,&e.CreatedAt,&e.UpdatedAt); err != nil { return nil, err }
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) MarkEventExecuted(ctx context.Context, eventID uuid.UUID, tick int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE events SET status='executed', executed_tick=$2, updated_at=now() WHERE id=$1 AND status='pending'`, eventID, tick)
	return err
}

func (s *Store) RecordEventExecution(ctx context.Context, eventID, timelineID uuid.UUID, tick int64, stateHash string, result any) error {
	b, _ := json.Marshal(result)
	_, err := s.pool.Exec(ctx, `INSERT INTO event_executions (event_id,timeline_id,tick,state_hash,result) VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (event_id,tick) DO NOTHING`, eventID, timelineID, tick, stateHash, b)
	return err
}

func (s *Store) CreateJob(ctx context.Context, timelineID, userID uuid.UUID, targetTicks, startTick int64) (SimulationJob, error) {
	var j SimulationJob
	err := s.pool.QueryRow(ctx, `INSERT INTO simulation_jobs (timeline_id,requested_by,status,target_ticks,completed_ticks,start_tick)
		VALUES ($1,$2,'queued',$3,0,$4)
		RETURNING id,timeline_id,requested_by,status,target_ticks,completed_ticks,start_tick,final_tick,error,created_at,started_at,finished_at,updated_at`,
		timelineID, userID, targetTicks, startTick).
		Scan(&j.ID,&j.TimelineID,&j.RequestedBy,&j.Status,&j.TargetTicks,&j.CompletedTicks,&j.StartTick,&j.FinalTick,&j.Error,&j.CreatedAt,&j.StartedAt,&j.FinishedAt,&j.UpdatedAt)
	return j, err
}

func (s *Store) GetJob(ctx context.Context, id uuid.UUID) (SimulationJob, error) {
	var j SimulationJob
	err := s.pool.QueryRow(ctx, `SELECT id,timeline_id,requested_by,status,target_ticks,completed_ticks,start_tick,final_tick,error,created_at,started_at,finished_at,updated_at FROM simulation_jobs WHERE id=$1`, id).
		Scan(&j.ID,&j.TimelineID,&j.RequestedBy,&j.Status,&j.TargetTicks,&j.CompletedTicks,&j.StartTick,&j.FinalTick,&j.Error,&j.CreatedAt,&j.StartedAt,&j.FinishedAt,&j.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) { return SimulationJob{}, ErrNotFound }
	return j, err
}

func (s *Store) UpdateJobStatus(ctx context.Context, id uuid.UUID, status string, completed, finalTick *int64, errMsg *string) error {
	_, err := s.pool.Exec(ctx, `UPDATE simulation_jobs SET status=$2, completed_ticks=COALESCE($3,completed_ticks), final_tick=COALESCE($4,final_tick), error=$5,
		started_at=CASE WHEN $2='running' AND started_at IS NULL THEN now() ELSE started_at END,
		finished_at=CASE WHEN $2 IN ('completed','failed','cancelled') THEN now() ELSE finished_at END,
		updated_at=now() WHERE id=$1`, id, status, completed, finalTick, errMsg)
	return err
}

func (s *Store) HasActiveJobForTimeline(ctx context.Context, timelineID uuid.UUID) (bool, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT COUNT(1) FROM simulation_jobs WHERE timeline_id=$1 AND status IN ('queued','running')`, timelineID).Scan(&n)
	return n > 0, err
}

func (s *Store) CancelJob(ctx context.Context, id uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `UPDATE simulation_jobs SET status='cancelled', finished_at=now(), updated_at=now() WHERE id=$1 AND status IN ('queued','running')`, id)
	return err
}

func (s *Store) RecoverInterruptedJobs(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `UPDATE simulation_jobs SET status='failed', error='interrupted by restart', finished_at=now(), updated_at=now() WHERE status IN ('queued','running')`)
	return err
}

func (s *Store) CopyTimelineStateForFork(ctx context.Context, srcTimelineID, dstTimelineID uuid.UUID, forkTick int64) error {
	// copy snapshot at fork tick
	_, err := s.pool.Exec(ctx, `INSERT INTO snapshots (timeline_id,tick,state,state_hash)
		SELECT $2, tick, state, state_hash FROM snapshots WHERE timeline_id=$1 AND tick=$3
		ON CONFLICT (timeline_id,tick) DO NOTHING`, srcTimelineID, dstTimelineID, forkTick)
	if err != nil { return err }
	// copy rules and pending events (with new IDs/keys preserved)
	_, err = s.pool.Exec(ctx, `INSERT INTO rules (timeline_id,key,name,description,priority,enabled,condition,effect)
		SELECT $2,key,name,description,priority,enabled,condition,effect FROM rules WHERE timeline_id=$1`, srcTimelineID, dstTimelineID)
	if err != nil { return err }
	_, err = s.pool.Exec(ctx, `INSERT INTO events (timeline_id,key,name,description,kind,trigger,effect,status,scheduled_tick)
		SELECT $2,key,name,description,kind,trigger,effect,
			CASE WHEN status='executed' AND executed_tick IS NOT NULL AND executed_tick <= $3 THEN 'executed' ELSE 'pending' END,
			scheduled_tick
		FROM events WHERE timeline_id=$1
		AND NOT (kind='scheduled' AND scheduled_tick IS NOT NULL AND scheduled_tick <= $3 AND status <> 'executed')`, srcTimelineID, dstTimelineID, forkTick)
	// Above keeps history simplistically; pending/ future events copied as pending.
	_ = err
	return err
}

func (s *Store) UniverseIDForTimeline(ctx context.Context, timelineID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT universe_id FROM timelines WHERE id=$1`, timelineID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) { return uuid.Nil, ErrNotFound }
	return id, err
}

func (s *Store) BeginTx(ctx context.Context) (pgx.Tx, error) { return s.pool.Begin(ctx) }

// SaveTick persists snapshot, event executions and timeline current_tick atomically.
func (s *Store) SaveTick(ctx context.Context, timelineID uuid.UUID, state simulation.State, executed []simulation.Event) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil { return err }
	defer tx.Rollback(ctx)
	b, err := json.Marshal(state.Canonical())
	if err != nil { return err }
	hash, err := state.Hash()
	if err != nil { return err }
	if _, err := tx.Exec(ctx, `INSERT INTO snapshots (timeline_id,tick,state,state_hash) VALUES ($1,$2,$3,$4)
		ON CONFLICT (timeline_id,tick) DO NOTHING`, timelineID, state.Tick, b, hash); err != nil { return err }
	for _, ev := range executed {
		// locate event row by key
		var eventID uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM events WHERE timeline_id=$1 AND key=$2`, timelineID, ev.Key).Scan(&eventID)
		if err == nil {
			if _, err := tx.Exec(ctx, `UPDATE events SET status='executed', executed_tick=$2, updated_at=now() WHERE id=$1 AND status='pending'`, eventID, state.Tick); err != nil { return err }
			res, _ := json.Marshal(map[string]any{"key": ev.Key, "kind": ev.Kind})
			if _, err := tx.Exec(ctx, `INSERT INTO event_executions (event_id,timeline_id,tick,state_hash,result) VALUES ($1,$2,$3,$4,$5) ON CONFLICT (event_id,tick) DO NOTHING`, eventID, timelineID, state.Tick, hash, res); err != nil { return err }
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE timelines SET current_tick=$2, updated_at=now() WHERE id=$1`, timelineID, state.Tick); err != nil { return err }
	return tx.Commit(ctx)
}

func (s *Store) Log(msg string, args ...any) { fmt.Printf("[store] "+msg+"\n", args...) }
func (s *Store) Now() time.Time { return time.Now().UTC() }
