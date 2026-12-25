package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/chronos-sim/chronos/internal/sim"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (s *Store) CreateSimulationJob(ctx context.Context, timelineID, userID uuid.UUID, ticks, maxJobTicks int64) (SimulationJob, error) {
	role, tl, _, err := s.CheckTimelineAccess(ctx, timelineID, userID)
	if err != nil {
		return SimulationJob{}, err
	}
	if role != "owner" {
		return SimulationJob{}, ErrForbidden
	}
	if tl.Status == "archived" {
		return SimulationJob{}, fmt.Errorf("%w: cannot simulate an archived timeline", ErrConflict)
	}
	if ticks <= 0 || ticks > maxJobTicks {
		return SimulationJob{}, fmt.Errorf("%w: ticks must be between 1 and %d", ErrValidation, maxJobTicks)
	}

	var job SimulationJob
	err = s.pool.QueryRow(ctx, `
		INSERT INTO simulation_jobs (timeline_id, requested_by, start_tick, target_ticks, completed_ticks, status)
		VALUES ($1, $2, $3, $4, 0, 'queued')
		RETURNING id, timeline_id, requested_by, start_tick, target_ticks, completed_ticks, status, error_message, cancel_requested, created_at, updated_at, completed_at
	`, timelineID, userID, tl.CurrentTick, ticks).Scan(
		&job.ID, &job.TimelineID, &job.RequestedBy, &job.StartTick, &job.TargetTicks,
		&job.CompletedTicks, &job.Status, &job.ErrorMessage, &job.CancelRequested,
		&job.CreatedAt, &job.UpdatedAt, &job.CompletedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return SimulationJob{}, ErrJobActive
		}
		return SimulationJob{}, err
	}
	return job, nil
}

func (s *Store) GetJob(ctx context.Context, jobID, userID uuid.UUID) (SimulationJob, error) {
	var job SimulationJob
	var role string
	err := s.pool.QueryRow(ctx, `
		SELECT j.id, j.timeline_id, j.requested_by, j.start_tick, j.target_ticks, j.completed_ticks,
		       j.status, j.error_message, j.cancel_requested, j.created_at, j.updated_at, j.completed_at,
		       CASE
		           WHEN u.owner_id = $2 THEN 'owner'
		           WHEN EXISTS (SELECT 1 FROM universe_shares sh WHERE sh.universe_id = u.id AND sh.shared_with_user_id = $2) THEN 'read'
		           ELSE 'none'
		       END AS access_role
		FROM simulation_jobs j
		JOIN timelines t ON t.id = j.timeline_id
		JOIN universes u ON u.id = t.universe_id
		WHERE j.id = $1
	`, jobID, userID).Scan(
		&job.ID, &job.TimelineID, &job.RequestedBy, &job.StartTick, &job.TargetTicks,
		&job.CompletedTicks, &job.Status, &job.ErrorMessage, &job.CancelRequested,
		&job.CreatedAt, &job.UpdatedAt, &job.CompletedAt, &role,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return SimulationJob{}, ErrNotFound
	}
	if err != nil {
		return SimulationJob{}, err
	}
	if role == "none" {
		return SimulationJob{}, ErrForbidden
	}
	return job, nil
}

func (s *Store) ListTimelineJobs(ctx context.Context, timelineID, userID uuid.UUID) ([]SimulationJob, error) {
	if _, _, _, err := s.CheckTimelineAccess(ctx, timelineID, userID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, timeline_id, requested_by, start_tick, target_ticks, completed_ticks,
		       status, error_message, cancel_requested, created_at, updated_at, completed_at
		FROM simulation_jobs
		WHERE timeline_id = $1
		ORDER BY created_at DESC
		LIMIT 25
	`, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SimulationJob, 0)
	for rows.Next() {
		var j SimulationJob
		if err := rows.Scan(
			&j.ID, &j.TimelineID, &j.RequestedBy, &j.StartTick, &j.TargetTicks,
			&j.CompletedTicks, &j.Status, &j.ErrorMessage, &j.CancelRequested,
			&j.CreatedAt, &j.UpdatedAt, &j.CompletedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (s *Store) CancelJob(ctx context.Context, jobID, userID uuid.UUID) (SimulationJob, error) {
	job, err := s.GetJob(ctx, jobID, userID)
	if err != nil {
		return SimulationJob{}, err
	}
	role, _, _, err := s.CheckTimelineAccess(ctx, job.TimelineID, userID)
	if err != nil {
		return SimulationJob{}, err
	}
	if role != "owner" {
		return SimulationJob{}, ErrForbidden
	}
	if job.Status == "completed" || job.Status == "cancelled" || job.Status == "failed" {
		return job, nil
	}

	err = s.pool.QueryRow(ctx, `
		UPDATE simulation_jobs
		SET cancel_requested = TRUE,
		    status = CASE WHEN status = 'queued' THEN 'cancelled' ELSE status END,
		    completed_at = CASE WHEN status = 'queued' THEN now() ELSE completed_at END,
		    updated_at = now()
		WHERE id = $1
		RETURNING id, timeline_id, requested_by, start_tick, target_ticks, completed_ticks,
		          status, error_message, cancel_requested, created_at, updated_at, completed_at
	`, jobID).Scan(
		&job.ID, &job.TimelineID, &job.RequestedBy, &job.StartTick, &job.TargetTicks,
		&job.CompletedTicks, &job.Status, &job.ErrorMessage, &job.CancelRequested,
		&job.CreatedAt, &job.UpdatedAt, &job.CompletedAt,
	)
	return job, err
}

func (s *Store) RecoverInterruptedJobs(ctx context.Context) ([]SimulationJob, error) {
	rows, err := s.pool.Query(ctx, `
		UPDATE simulation_jobs
		SET status = 'queued', updated_at = now()
		WHERE status = 'running'
		RETURNING id, timeline_id, requested_by, start_tick, target_ticks, completed_ticks,
		          status, error_message, cancel_requested, created_at, updated_at, completed_at
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SimulationJob, 0)
	for rows.Next() {
		var j SimulationJob
		if err := rows.Scan(
			&j.ID, &j.TimelineID, &j.RequestedBy, &j.StartTick, &j.TargetTicks,
			&j.CompletedTicks, &j.Status, &j.ErrorMessage, &j.CancelRequested,
			&j.CreatedAt, &j.UpdatedAt, &j.CompletedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (s *Store) ClaimQueuedJobs(ctx context.Context, limit int) ([]SimulationJob, error) {
	rows, err := s.pool.Query(ctx, `
		WITH next_jobs AS (
			SELECT id FROM simulation_jobs
			WHERE status = 'queued' AND cancel_requested = FALSE
			ORDER BY created_at ASC
			FOR UPDATE SKIP LOCKED
			LIMIT $1
		)
		UPDATE simulation_jobs j
		SET status = 'running', updated_at = now()
		FROM next_jobs
		WHERE j.id = next_jobs.id
		RETURNING j.id, j.timeline_id, j.requested_by, j.start_tick, j.target_ticks, j.completed_ticks,
		          j.status, j.error_message, j.cancel_requested, j.created_at, j.updated_at, j.completed_at
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SimulationJob, 0)
	for rows.Next() {
		var j SimulationJob
		if err := rows.Scan(
			&j.ID, &j.TimelineID, &j.RequestedBy, &j.StartTick, &j.TargetTicks,
			&j.CompletedTicks, &j.Status, &j.ErrorMessage, &j.CancelRequested,
			&j.CreatedAt, &j.UpdatedAt, &j.CompletedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (s *Store) IsJobCancelRequested(ctx context.Context, jobID uuid.UUID) (bool, error) {
	var cancel bool
	err := s.pool.QueryRow(ctx, `SELECT cancel_requested FROM simulation_jobs WHERE id = $1`, jobID).Scan(&cancel)
	return cancel, err
}

func (s *Store) MarkJobFinished(ctx context.Context, jobID uuid.UUID, status string, errMsg *string) (SimulationJob, error) {
	var job SimulationJob
	now := time.Now().UTC()
	err := s.pool.QueryRow(ctx, `
		UPDATE simulation_jobs
		SET status = $2, error_message = $3, completed_at = $4, updated_at = now()
		WHERE id = $1
		RETURNING id, timeline_id, requested_by, start_tick, target_ticks, completed_ticks,
		          status, error_message, cancel_requested, created_at, updated_at, completed_at
	`, jobID, status, errMsg, now).Scan(
		&job.ID, &job.TimelineID, &job.RequestedBy, &job.StartTick, &job.TargetTicks,
		&job.CompletedTicks, &job.Status, &job.ErrorMessage, &job.CancelRequested,
		&job.CreatedAt, &job.UpdatedAt, &job.CompletedAt,
	)
	return job, err
}

// ExecuteSingleTickTx advances a timeline by 1 tick inside a single database transaction.
// If jobID != nil, it atomically increments simulation_jobs.completed_ticks in the same transaction.
func (s *Store) ExecuteSingleTickTx(ctx context.Context, timelineID uuid.UUID, jobID *uuid.UUID) (sim.TickResult, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return sim.TickResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var tl Timeline
	var cfgBytes []byte
	var seed int64
	err = tx.QueryRow(ctx, `
		SELECT t.id, t.universe_id, t.parent_timeline_id, t.fork_tick, t.name, t.description,
		       t.is_root, t.current_tick, t.simulation_config, t.status, u.seed
		FROM timelines t
		JOIN universes u ON u.id = t.universe_id
		WHERE t.id = $1
		FOR UPDATE OF t
	`, timelineID).Scan(
		&tl.ID, &tl.UniverseID, &tl.ParentTimelineID, &tl.ForkTick, &tl.Name, &tl.Description,
		&tl.IsRoot, &tl.CurrentTick, &cfgBytes, &tl.Status, &seed,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return sim.TickResult{}, ErrNotFound
	}
	if err != nil {
		return sim.TickResult{}, err
	}
	if tl.Status == "archived" {
		return sim.TickResult{}, fmt.Errorf("%w: timeline is archived", ErrConflict)
	}
	_ = json.Unmarshal(cfgBytes, &tl.SimulationConfig)

	var rngInt int64
	var snapBytes []byte
	err = tx.QueryRow(ctx, `
		SELECT rng_state, state_data FROM snapshots WHERE timeline_id = $1 AND tick = $2
	`, timelineID, tl.CurrentTick).Scan(&rngInt, &snapBytes)
	if err != nil {
		return sim.TickResult{}, fmt.Errorf("load snapshot tick %d: %w", tl.CurrentTick, err)
	}

	var prevSnap sim.State
	if err := json.Unmarshal(snapBytes, &prevSnap); err != nil {
		return sim.TickResult{}, err
	}

	fRecs, err := s.listFactions(ctx, tx, timelineID)
	if err != nil {
		return sim.TickResult{}, err
	}
	rRecs, err := s.listRelationships(ctx, tx, timelineID)
	if err != nil {
		return sim.TickResult{}, err
	}
	ruleRecs, err := s.listRules(ctx, tx, timelineID)
	if err != nil {
		return sim.TickResult{}, err
	}
	schedRecs, err := s.listScheduledEvents(ctx, tx, timelineID)
	if err != nil {
		return sim.TickResult{}, err
	}
	condRecs, err := s.listConditionalEvents(ctx, tx, timelineID)
	if err != nil {
		return sim.TickResult{}, err
	}

	state := sim.State{
		Tick:               tl.CurrentTick,
		Seed:               seed,
		RNGState:           uint64(rngInt),
		Config:             tl.SimulationConfig,
		Factions:           make([]sim.Faction, 0, len(fRecs)),
		Relationships:      make([]sim.Relationship, 0, len(rRecs)),
		Rules:              make([]sim.Rule, 0, len(ruleRecs)),
		ScheduledEvents:    make([]sim.ScheduledEvent, 0, len(schedRecs)),
		ConditionalEvents:  make([]sim.ConditionalEvent, 0, len(condRecs)),
		FiredOneTimeEvents: prevSnap.FiredOneTimeEvents,
	}

	factionUUIDByKey := make(map[string]uuid.UUID, len(fRecs))
	for _, f := range fRecs {
		factionUUIDByKey[f.StableKey] = f.ID
		state.Factions = append(state.Factions, sim.Faction{
			StableKey:            f.StableKey,
			Name:                 f.Name,
			Description:          f.Description,
			Population:           f.Population,
			Food:                 f.Food,
			Energy:               f.Energy,
			Materials:            f.Materials,
			Technology:           f.Technology,
			Stability:            f.Stability,
			ProductionModifiers:  f.ProductionModifiers,
			ConsumptionModifiers: f.ConsumptionModifiers,
		})
	}
	for _, r := range rRecs {
		state.Relationships = append(state.Relationships, sim.Relationship{
			SourceFactionKey: r.SourceFactionKey,
			TargetFactionKey: r.TargetFactionKey,
			Score:            r.Score,
			Status:           r.Status,
		})
	}
	for _, r := range ruleRecs {
		state.Rules = append(state.Rules, sim.Rule{
			StableKey:   r.StableKey,
			Name:        r.Name,
			Description: r.Description,
			Priority:    r.Priority,
			Enabled:     r.Enabled,
			Condition:   r.Condition,
			Effects:     r.Effects,
		})
	}
	schedUUIDByKey := make(map[string]uuid.UUID, len(schedRecs))
	for _, ev := range schedRecs {
		schedUUIDByKey[ev.StableKey] = ev.ID
		state.ScheduledEvents = append(state.ScheduledEvents, sim.ScheduledEvent{
			StableKey:     ev.StableKey,
			Name:          ev.Name,
			Description:   ev.Description,
			TriggerTick:   ev.TriggerTick,
			Effects:       ev.Effects,
			Executed:      ev.Status == "executed",
			ExecutionTick: ev.ExecutionTick,
			Cancelled:     ev.Status == "cancelled",
		})
	}
	condUUIDByKey := make(map[string]uuid.UUID, len(condRecs))
	for _, ev := range condRecs {
		condUUIDByKey[ev.StableKey] = ev.ID
		state.ConditionalEvents = append(state.ConditionalEvents, sim.ConditionalEvent{
			StableKey:     ev.StableKey,
			Name:          ev.Name,
			Description:   ev.Description,
			Condition:     ev.Condition,
			Effects:       ev.Effects,
			OneTime:       ev.OneTime,
			Executed:      ev.Status == "executed",
			ExecutionTick: ev.ExecutionTick,
			Cancelled:     ev.Status == "cancelled",
		})
	}

	res, err := sim.Step(state)
	if err != nil {
		return sim.TickResult{}, err
	}

	// Persist updated faction states
	for _, f := range res.State.Factions {
		_, err = tx.Exec(ctx, `
			UPDATE factions
			SET population = $3, food = $4, energy = $5, materials = $6, technology = $7, stability = $8, updated_at = now()
			WHERE timeline_id = $1 AND stable_key = $2
		`, timelineID, f.StableKey, f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability)
		if err != nil {
			return sim.TickResult{}, err
		}
	}

	// Persist updated relationships
	for _, r := range res.State.Relationships {
		srcID, ok1 := factionUUIDByKey[r.SourceFactionKey]
		dstID, ok2 := factionUUIDByKey[r.TargetFactionKey]
		if !ok1 || !ok2 {
			continue
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO relationships (timeline_id, source_faction_id, target_faction_id, score, status)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (timeline_id, source_faction_id, target_faction_id) DO UPDATE SET
				score = EXCLUDED.score,
				status = EXCLUDED.status,
				updated_at = now()
		`, timelineID, srcID, dstID, r.Score, r.Status)
		if err != nil {
			return sim.TickResult{}, err
		}
	}

	// Persist event execution records and update event status
	for _, exec := range res.Executions {
		effBytes, _ := json.Marshal(exec.AppliedEffects)
		var evID uuid.UUID
		if exec.EventKind == "scheduled" {
			evID = schedUUIDByKey[exec.EventStableKey]
			if _, err := tx.Exec(ctx, `
				UPDATE scheduled_events SET status = 'executed', execution_tick = $3, updated_at = now()
				WHERE timeline_id = $1 AND stable_key = $2
			`, timelineID, exec.EventStableKey, exec.ExecutionTick); err != nil {
				return sim.TickResult{}, err
			}
		} else {
			evID = condUUIDByKey[exec.EventStableKey]
			if _, err := tx.Exec(ctx, `
				UPDATE conditional_events SET status = 'executed', execution_tick = $3, updated_at = now()
				WHERE timeline_id = $1 AND stable_key = $2
			`, timelineID, exec.EventStableKey, exec.ExecutionTick); err != nil {
				return sim.TickResult{}, err
			}
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO event_executions (timeline_id, event_kind, event_id, event_stable_key, event_name, execution_tick, applied_effects)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (timeline_id, event_kind, event_stable_key, execution_tick) DO NOTHING
		`, timelineID, exec.EventKind, evID, exec.EventStableKey, exec.EventName, exec.ExecutionTick, effBytes)
		if err != nil {
			return sim.TickResult{}, err
		}
	}

	if err := insertSnapshotTx(ctx, tx, timelineID, res.State, res.Summary.ShortageCount); err != nil {
		return sim.TickResult{}, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE timelines SET current_tick = $2, updated_at = now() WHERE id = $1
	`, timelineID, res.State.Tick); err != nil {
		return sim.TickResult{}, err
	}

	if jobID != nil {
		if _, err := tx.Exec(ctx, `
			UPDATE simulation_jobs SET completed_ticks = completed_ticks + 1, updated_at = now() WHERE id = $1
		`, *jobID); err != nil {
			return sim.TickResult{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return sim.TickResult{}, err
	}
	return res, nil
}

func (s *Store) CompareTimelines(ctx context.Context, userID uuid.UUID, timelineIDs []uuid.UUID) (sim.ComparisonResult, error) {
	if len(timelineIDs) < 2 {
		return sim.ComparisonResult{}, fmt.Errorf("%w: at least two timeline IDs are required for comparison", ErrValidation)
	}
	seen := make(map[uuid.UUID]bool, len(timelineIDs))
	inputs := make([]sim.TimelineInput, 0, len(timelineIDs))

	for _, tid := range timelineIDs {
		if seen[tid] {
			return sim.ComparisonResult{}, fmt.Errorf("%w: duplicate timeline_id %s", ErrValidation, tid)
		}
		seen[tid] = true

		_, tl, _, err := s.CheckTimelineAccess(ctx, tid, userID)
		if err != nil {
			return sim.ComparisonResult{}, err
		}

		snaps, err := s.ListSnapshots(ctx, tid, userID, nil, nil)
		if err != nil {
			return sim.ComparisonResult{}, err
		}
		if len(snaps) == 0 {
			return sim.ComparisonResult{}, ErrNotFound
		}
		execs, err := s.listEventExecutions(ctx, s.pool, tid)
		if err != nil {
			return sim.ComparisonResult{}, err
		}

		execCountByTick := make(map[int64]int)
		simExecs := make([]sim.ExecutionRecord, 0, len(execs))
		for _, ex := range execs {
			execCountByTick[ex.ExecutionTick]++
			simExecs = append(simExecs, sim.ExecutionRecord{
				EventKind:      ex.EventKind,
				EventStableKey: ex.EventStableKey,
				EventName:      ex.EventName,
				ExecutionTick:  ex.ExecutionTick,
				AppliedEffects: ex.AppliedEffects,
			})
		}

		series := make([]sim.TimelineSnapshotSeries, 0, len(snaps))
		for _, sn := range snaps {
			series = append(series, sim.TimelineSnapshotSeries{
				Tick:       sn.Tick,
				StateHash:  sn.StateHash,
				Summary:    sn.Summary,
				EventCount: execCountByTick[sn.Tick],
			})
		}

		latest := snaps[len(snaps)-1]
		var parentID *string
		if tl.ParentTimelineID != nil {
			p := tl.ParentTimelineID.String()
			parentID = &p
		}

		inputs = append(inputs, sim.TimelineInput{
			TimelineID:       tl.ID.String(),
			Name:             tl.Name,
			ParentTimelineID: parentID,
			ForkTick:         tl.ForkTick,
			CurrentTick:      tl.CurrentTick,
			LatestState:      latest.StateData,
			LatestHash:       latest.StateHash,
			LatestSummary:    latest.Summary,
			ExecutedEvents:   simExecs,
			Series:           series,
		})
	}

	return sim.CompareTimelines(inputs), nil
}
