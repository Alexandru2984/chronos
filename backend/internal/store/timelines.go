package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
)

func (s *Store) CreateTimeline(ctx context.Context, universeID string, parentID *string, forkTick int64, name, description string, seed int64, rules json.RawMessage) (Timeline, error) {
	var t Timeline
	err := s.Pool.QueryRow(ctx,
		`INSERT INTO timelines (universe_id,parent_timeline_id,fork_tick,name,description,current_tick,seed,rules)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		 RETURNING id,universe_id,parent_timeline_id,fork_tick,name,description,current_tick,status,seed,rules,created_at,updated_at`,
		universeID, parentID, forkTick, name, description, forkTick, seed, rules,
	).Scan(&t.ID,&t.UniverseID,&t.ParentTimelineID,&t.ForkTick,&t.Name,&t.Description,&t.CurrentTick,&t.Status,&t.Seed,&t.Rules,&t.CreatedAt,&t.UpdatedAt)
	return t, err
}

func (s *Store) ListTimelines(ctx context.Context, universeID string) ([]Timeline, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT id,universe_id,parent_timeline_id,fork_tick,name,description,current_tick,status,seed,rules,created_at,updated_at
		 FROM timelines WHERE universe_id=$1 ORDER BY created_at ASC`, universeID)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []Timeline
	for rows.Next() {
		var t Timeline
		if err := rows.Scan(&t.ID,&t.UniverseID,&t.ParentTimelineID,&t.ForkTick,&t.Name,&t.Description,&t.CurrentTick,&t.Status,&t.Seed,&t.Rules,&t.CreatedAt,&t.UpdatedAt); err != nil { return nil, err }
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) GetTimeline(ctx context.Context, id string) (Timeline, error) {
	var t Timeline
	err := s.Pool.QueryRow(ctx,
		`SELECT id,universe_id,parent_timeline_id,fork_tick,name,description,current_tick,status,seed,rules,created_at,updated_at
		 FROM timelines WHERE id=$1`, id,
	).Scan(&t.ID,&t.UniverseID,&t.ParentTimelineID,&t.ForkTick,&t.Name,&t.Description,&t.CurrentTick,&t.Status,&t.Seed,&t.Rules,&t.CreatedAt,&t.UpdatedAt)
	if isNoRows(err) { return Timeline{}, ErrNotFound }
	return t, err
}

func (s *Store) UpdateTimeline(ctx context.Context, id string, name, description, status *string, rules json.RawMessage) (Timeline, error) {
	// fetch existing
	cur, err := s.GetTimeline(ctx, id)
	if err != nil { return Timeline{}, err }
	if name != nil { cur.Name = *name }
	if description != nil { cur.Description = *description }
	if status != nil { cur.Status = *status }
	if rules != nil { cur.Rules = rules }
	var t Timeline
	err = s.Pool.QueryRow(ctx,
		`UPDATE timelines SET name=$2,description=$3,status=$4,rules=$5,updated_at=now() WHERE id=$1
		 RETURNING id,universe_id,parent_timeline_id,fork_tick,name,description,current_tick,status,seed,rules,created_at,updated_at`,
		id, cur.Name, cur.Description, cur.Status, cur.Rules,
	).Scan(&t.ID,&t.UniverseID,&t.ParentTimelineID,&t.ForkTick,&t.Name,&t.Description,&t.CurrentTick,&t.Status,&t.Seed,&t.Rules,&t.CreatedAt,&t.UpdatedAt)
	if isNoRows(err) { return Timeline{}, ErrNotFound }
	return t, err
}

func (s *Store) DeleteTimeline(ctx context.Context, id string) error {
	// prevent deleting if children exist
	var cnt int
	if err := s.Pool.QueryRow(ctx, `SELECT COUNT(1) FROM timelines WHERE parent_timeline_id=$1`, id).Scan(&cnt); err != nil { return err }
	if cnt > 0 { return fmt.Errorf("cannot delete timeline with child timelines: %w", ErrConflict) }
	ct, err := s.Pool.Exec(ctx, `DELETE FROM timelines WHERE id=$1`, id)
	if err != nil { return err }
	if ct.RowsAffected() == 0 { return ErrNotFound }
	return nil
}

func (s *Store) CreateSnapshot(ctx context.Context, timelineID string, tick int64, state json.RawMessage, hash string) (Snapshot, error) {
	var snap Snapshot
	err := s.Pool.QueryRow(ctx,
		`INSERT INTO snapshots (timeline_id,tick,state,state_hash) VALUES ($1,$2,$3,$4)
		 ON CONFLICT (timeline_id,tick) DO UPDATE SET state=EXCLUDED.state, state_hash=EXCLUDED.state_hash
		 RETURNING id,timeline_id,tick,state,state_hash,created_at`,
		timelineID, tick, state, hash,
	).Scan(&snap.ID,&snap.TimelineID,&snap.Tick,&snap.State,&snap.StateHash,&snap.CreatedAt)
	return snap, err
}

func (s *Store) GetSnapshot(ctx context.Context, timelineID string, tick int64) (Snapshot, error) {
	var snap Snapshot
	err := s.Pool.QueryRow(ctx,
		`SELECT id,timeline_id,tick,state,state_hash,created_at FROM snapshots WHERE timeline_id=$1 AND tick=$2`, timelineID, tick,
	).Scan(&snap.ID,&snap.TimelineID,&snap.Tick,&snap.State,&snap.StateHash,&snap.CreatedAt)
	if isNoRows(err) { return Snapshot{}, ErrNotFound }
	return snap, err
}

func (s *Store) GetLatestSnapshot(ctx context.Context, timelineID string) (Snapshot, error) {
	var snap Snapshot
	err := s.Pool.QueryRow(ctx,
		`SELECT id,timeline_id,tick,state,state_hash,created_at FROM snapshots WHERE timeline_id=$1 ORDER BY tick DESC LIMIT 1`, timelineID,
	).Scan(&snap.ID,&snap.TimelineID,&snap.Tick,&snap.State,&snap.StateHash,&snap.CreatedAt)
	if isNoRows(err) { return Snapshot{}, ErrNotFound }
	return snap, err
}

func (s *Store) ListSnapshots(ctx context.Context, timelineID string, from, to *int64, limit int) ([]Snapshot, error) {
	if limit <= 0 || limit > 5000 { limit = 1000 }
	q := `SELECT id,timeline_id,tick,state,state_hash,created_at FROM snapshots WHERE timeline_id=$1`
	args := []any{timelineID}
	n := 2
	if from != nil { q += fmt.Sprintf(" AND tick >= $%d", n); args = append(args, *from); n++ }
	if to != nil { q += fmt.Sprintf(" AND tick <= $%d", n); args = append(args, *to); n++ }
	q += fmt.Sprintf(" ORDER BY tick ASC LIMIT $%d", n); args = append(args, limit)
	rows, err := s.Pool.Query(ctx, q, args...)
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

func (s *Store) ListEvents(ctx context.Context, timelineID string) ([]Event, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT id,timeline_id,name,description,kind,trigger_tick,condition,effects,status,priority,one_time,executed_at_tick,created_at
		 FROM events WHERE timeline_id=$1 ORDER BY priority ASC, id ASC`, timelineID)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID,&e.TimelineID,&e.Name,&e.Description,&e.Kind,&e.TriggerTick,&e.Condition,&e.Effects,&e.Status,&e.Priority,&e.OneTime,&e.ExecutedAtTick,&e.CreatedAt); err != nil { return nil, err }
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) CreateEvent(ctx context.Context, e Event) (Event, error) {
	var out Event
	err := s.Pool.QueryRow(ctx,
		`INSERT INTO events (timeline_id,name,description,kind,trigger_tick,condition,effects,status,priority,one_time)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,'pending',$8,$9)
		 RETURNING id,timeline_id,name,description,kind,trigger_tick,condition,effects,status,priority,one_time,executed_at_tick,created_at`,
		e.TimelineID,e.Name,e.Description,e.Kind,e.TriggerTick,e.Condition,e.Effects,e.Priority,e.OneTime,
	).Scan(&out.ID,&out.TimelineID,&out.Name,&out.Description,&out.Kind,&out.TriggerTick,&out.Condition,&out.Effects,&out.Status,&out.Priority,&out.OneTime,&out.ExecutedAtTick,&out.CreatedAt)
	return out, err
}

func (s *Store) CreateJob(ctx context.Context, timelineID, userID string, totalTicks int) (Job, error) {
	var j Job
	err := s.Pool.QueryRow(ctx,
		`INSERT INTO jobs (timeline_id,requested_by,status,total_ticks) VALUES ($1,$2,'queued',$3)
		 RETURNING id,timeline_id,requested_by,status,total_ticks,completed_ticks,error,created_at,updated_at,started_at,finished_at`,
		timelineID, userID, totalTicks,
	).Scan(&j.ID,&j.TimelineID,&j.RequestedBy,&j.Status,&j.TotalTicks,&j.CompletedTicks,&j.Error,&j.CreatedAt,&j.UpdatedAt,&j.StartedAt,&j.FinishedAt)
	return j, err
}

func (s *Store) GetJob(ctx context.Context, id string) (Job, error) {
	var j Job
	err := s.Pool.QueryRow(ctx,
		`SELECT id,timeline_id,requested_by,status,total_ticks,completed_ticks,error,created_at,updated_at,started_at,finished_at
		 FROM jobs WHERE id=$1`, id,
	).Scan(&j.ID,&j.TimelineID,&j.RequestedBy,&j.Status,&j.TotalTicks,&j.CompletedTicks,&j.Error,&j.CreatedAt,&j.UpdatedAt,&j.StartedAt,&j.FinishedAt)
	if isNoRows(err) { return Job{}, ErrNotFound }
	return j, err
}

func (s *Store) UpdateJobStatus(ctx context.Context, id, status string, completedTicks int, errMsg string) error {
	_, err := s.Pool.Exec(ctx,
		`UPDATE jobs SET status=$2, completed_ticks=$3, error=$4, updated_at=now(),
		  started_at = CASE WHEN $2='running' AND started_at IS NULL THEN now() ELSE started_at END,
		  finished_at = CASE WHEN $2 IN ('completed','failed','canceled') THEN now() ELSE finished_at END
		 WHERE id=$1`, id, status, completedTicks, errMsg)
	return err
}

func (s *Store) CancelJob(ctx context.Context, id string) (Job, error) {
	var j Job
	err := s.Pool.QueryRow(ctx,
		`UPDATE jobs SET status='canceled', updated_at=now(), finished_at=now()
		 WHERE id=$1 AND status IN ('queued','running')
		 RETURNING id,timeline_id,requested_by,status,total_ticks,completed_ticks,error,created_at,updated_at,started_at,finished_at`, id,
	).Scan(&j.ID,&j.TimelineID,&j.RequestedBy,&j.Status,&j.TotalTicks,&j.CompletedTicks,&j.Error,&j.CreatedAt,&j.UpdatedAt,&j.StartedAt,&j.FinishedAt)
	if isNoRows(err) {
		// return current job if exists
		return s.GetJob(ctx, id)
	}
	return j, err
}

func (s *Store) HasActiveJobForTimeline(ctx context.Context, timelineID string) (bool, error) {
	var cnt int
	err := s.Pool.QueryRow(ctx, `SELECT COUNT(1) FROM jobs WHERE timeline_id=$1 AND status IN ('queued','running')`, timelineID).Scan(&cnt)
	return cnt > 0, err
}

// ApplyTick persists a single committed tick and event status updates transactionally.
func (s *Store) ApplyTick(ctx context.Context, timelineID string, tick int64, stateJSON json.RawMessage, hash string, executedEventIDs []string, allEvents []Event) error {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil { return err }
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx,
		`INSERT INTO snapshots (timeline_id,tick,state,state_hash) VALUES ($1,$2,$3,$4)
		 ON CONFLICT (timeline_id,tick) DO NOTHING`, timelineID, tick, stateJSON, hash); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE timelines SET current_tick=$2, updated_at=now() WHERE id=$1 AND current_tick < $2`, timelineID, tick); err != nil {
		return err
	}
	for _, ev := range allEvents {
		if ev.Status == "executed" {
			var execTick *int64
			for _, id := range executedEventIDs {
				if id == ev.ID { t := tick; execTick = &t; break }
			}
			// mark executed; keep executed_at_tick if already set
			if _, err := tx.Exec(ctx,
				`UPDATE events SET status='executed', executed_at_tick=COALESCE(executed_at_tick,$3) WHERE id=$1 AND timeline_id=$2`,
				ev.ID, timelineID, execTick); err != nil {
				return err
			}
			if execTick != nil {
				if _, err := tx.Exec(ctx,
					`INSERT INTO event_executions (event_id,timeline_id,tick,state_hash) VALUES ($1,$2,$3,$4) ON CONFLICT (event_id,tick) DO NOTHING`,
					ev.ID, timelineID, *execTick, hash); err != nil {
					return err
				}
			}
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) CopyTimelineEvents(ctx context.Context, srcTimelineID, dstTimelineID string, upToTick int64) error {
	// copy events that are pending or were not executed after fork tick? 
	// For fork at tick T, we want events as they were at T: executed ones with executed_at_tick <= T remain executed; future ones pending.
	_, err := s.Pool.Exec(ctx,
		`INSERT INTO events (timeline_id,name,description,kind,trigger_tick,condition,effects,status,priority,one_time,executed_at_tick,created_at)
		 SELECT $2,name,description,kind,trigger_tick,condition,effects,
		        CASE WHEN status='executed' AND executed_at_tick IS NOT NULL AND executed_at_tick <= $3 THEN 'executed' ELSE 'pending' END,
		        priority,one_time,
		        CASE WHEN status='executed' AND executed_at_tick IS NOT NULL AND executed_at_tick <= $3 THEN executed_at_tick ELSE NULL END,
		        created_at
		 FROM events WHERE timeline_id=$1`, srcTimelineID, dstTimelineID, upToTick)
	return err
}

func (s *Store) ResetTimelineToTick(ctx context.Context, timelineID string, tick int64) error {
	// used not by fork; fork creates new timeline. keep for safety.
	_, err := s.Pool.Exec(ctx, `UPDATE timelines SET current_tick=$2, updated_at=now() WHERE id=$1`, timelineID, tick)
	return err
}
