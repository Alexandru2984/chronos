package postgres

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"chronos/backend/internal/domain"
	"chronos/backend/internal/engine"
	"chronos/backend/internal/store"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (s *Store) loadTimelineWithAccessTx(ctx context.Context, tx pgx.Tx, timelineID, userID string) (domain.Timeline, string, error) {
	if !isValidUUID(timelineID) {
		return domain.Timeline{}, "", store.ErrNotFound
	}
	var tl domain.Timeline
	err := tx.QueryRow(ctx, `
		SELECT
			t.id::text, t.universe_id::text, t.parent_timeline_id::text,
			t.fork_tick, t.name, t.description, t.current_tick, t.status,
			t.created_at, t.updated_at,
			COALESCE((SELECT s.state_hash FROM snapshots s WHERE s.timeline_id = t.id AND s.tick = t.current_tick), '')
		FROM timelines t
		WHERE t.id = $1
	`, timelineID).Scan(
		&tl.ID, &tl.UniverseID, &tl.ParentTimelineID,
		&tl.ForkTick, &tl.Name, &tl.Description, &tl.CurrentTick, &tl.Status,
		&tl.CreatedAt, &tl.UpdatedAt, &tl.LatestStateHash,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Timeline{}, "", store.ErrNotFound
	}
	if err != nil {
		return domain.Timeline{}, "", err
	}

	role, err := s.checkUniverseAccessTx(ctx, tx, tl.UniverseID, userID)
	if err != nil {
		return domain.Timeline{}, "", err
	}

	rs, err := loadTimelineRulesTx(ctx, tx, tl.UniverseID, tl.ID)
	if err != nil {
		return domain.Timeline{}, "", err
	}
	tl.Rules = rs
	return tl, role, nil
}

// --- Timelines & Branching ---

func (s *Store) ListTimelinesByUniverse(ctx context.Context, universeID, userID string) ([]domain.Timeline, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := s.checkUniverseAccessTx(ctx, tx, universeID, userID); err != nil {
		return nil, err
	}

	rows, err := tx.Query(ctx, `
		SELECT
			t.id::text, t.universe_id::text, t.parent_timeline_id::text,
			t.fork_tick, t.name, t.description, t.current_tick, t.status,
			t.created_at, t.updated_at,
			COALESCE((SELECT s.state_hash FROM snapshots s WHERE s.timeline_id = t.id AND s.tick = t.current_tick), '')
		FROM timelines t
		WHERE t.universe_id = $1
		ORDER BY t.created_at ASC, t.id ASC
	`, universeID)
	if err != nil {
		return nil, err
	}
	var timelines []domain.Timeline
	for rows.Next() {
		var tl domain.Timeline
		if err := rows.Scan(
			&tl.ID, &tl.UniverseID, &tl.ParentTimelineID,
			&tl.ForkTick, &tl.Name, &tl.Description, &tl.CurrentTick, &tl.Status,
			&tl.CreatedAt, &tl.UpdatedAt, &tl.LatestStateHash,
		); err != nil {
			rows.Close()
			return nil, err
		}
		timelines = append(timelines, tl)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range timelines {
		rs, err := loadTimelineRulesTx(ctx, tx, universeID, timelines[i].ID)
		if err != nil {
			return nil, err
		}
		timelines[i].Rules = rs
	}
	if timelines == nil {
		timelines = []domain.Timeline{}
	}
	return timelines, nil
}

func (s *Store) CreateRootTimeline(ctx context.Context, universeID, userID, name, description string, rules *domain.RuleSet) (domain.Timeline, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.Timeline{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	role, err := s.checkUniverseAccessTx(ctx, tx, universeID, userID)
	if err != nil {
		return domain.Timeline{}, err
	}
	if role != "owner" {
		return domain.Timeline{}, store.ErrForbidden
	}

	var seed int64
	if err := tx.QueryRow(ctx, `SELECT seed FROM universes WHERE id = $1`, universeID).Scan(&seed); err != nil {
		return domain.Timeline{}, err
	}
	cfg, err := loadInitialConfigTx(ctx, tx, universeID)
	if err != nil {
		return domain.Timeline{}, err
	}
	if rules != nil {
		cfg.Rules = *rules
	}

	tl, err := insertRootTimelineTx(ctx, tx, universeID, seed, name, description, cfg)
	if err != nil {
		return domain.Timeline{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE universes SET updated_at = NOW() WHERE id = $1`, universeID); err != nil {
		return domain.Timeline{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Timeline{}, err
	}
	return tl, nil
}

func (s *Store) GetTimelineForUser(ctx context.Context, timelineID, userID string) (domain.Timeline, string, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return domain.Timeline{}, "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	return s.loadTimelineWithAccessTx(ctx, tx, timelineID, userID)
}

func (s *Store) UpdateTimeline(ctx context.Context, timelineID, userID string, upd store.TimelineUpdate) (domain.Timeline, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.Timeline{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tl, role, err := s.loadTimelineWithAccessTx(ctx, tx, timelineID, userID)
	if err != nil {
		return domain.Timeline{}, err
	}
	if role != "owner" {
		return domain.Timeline{}, store.ErrForbidden
	}

	if upd.Name != nil {
		tl.Name = *upd.Name
	}
	if upd.Description != nil {
		tl.Description = *upd.Description
	}
	if upd.Status != nil {
		tl.Status = *upd.Status
	}

	err = tx.QueryRow(ctx, `
		UPDATE timelines
		SET name = $2, description = $3, status = $4, updated_at = NOW()
		WHERE id = $1
		RETURNING updated_at
	`, tl.ID, tl.Name, tl.Description, tl.Status).Scan(&tl.UpdatedAt)
	if err != nil {
		return domain.Timeline{}, err
	}

	if upd.Rules != nil {
		var hasActive bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS(SELECT 1 FROM simulation_jobs WHERE timeline_id = $1 AND status IN ('queued', 'running'))
		`, tl.ID).Scan(&hasActive); err != nil {
			return domain.Timeline{}, err
		}
		if hasActive {
			return domain.Timeline{}, store.ErrActiveJobExists
		}
		if err := upsertTimelineRulesTx(ctx, tx, tl.UniverseID, tl.ID, *upd.Rules); err != nil {
			return domain.Timeline{}, err
		}
		tl.Rules = *upd.Rules
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Timeline{}, err
	}
	return tl, nil
}

func (s *Store) DeleteTimeline(ctx context.Context, timelineID, userID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tl, role, err := s.loadTimelineWithAccessTx(ctx, tx, timelineID, userID)
	if err != nil {
		return err
	}
	if role != "owner" {
		return store.ErrForbidden
	}

	var hasActive bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM simulation_jobs WHERE timeline_id = $1 AND status IN ('queued', 'running'))
	`, tl.ID).Scan(&hasActive); err != nil {
		return err
	}
	if hasActive {
		return store.ErrActiveJobExists
	}

	var hasChildren bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM timelines WHERE parent_timeline_id = $1)
	`, tl.ID).Scan(&hasChildren); err != nil {
		return err
	}
	if hasChildren {
		return store.ErrTimelineHasChildren
	}

	var totalInUniverse int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM timelines WHERE universe_id = $1`, tl.UniverseID).Scan(&totalInUniverse); err != nil {
		return err
	}
	if totalInUniverse <= 1 {
		return fmt.Errorf("%w: cannot delete the last remaining timeline of a universe", store.ErrValidation)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM timelines WHERE id = $1`, tl.ID); err != nil {
		if isPgForeignKeyViolation(err) {
			return store.ErrTimelineHasChildren
		}
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) ForkTimeline(ctx context.Context, parentTimelineID, userID string, req store.ForkRequest) (domain.Timeline, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.Timeline{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	parent, role, err := s.loadTimelineWithAccessTx(ctx, tx, parentTimelineID, userID)
	if err != nil {
		return domain.Timeline{}, err
	}
	if role != "owner" {
		return domain.Timeline{}, store.ErrForbidden
	}

	if req.ForkTick < 0 || req.ForkTick > parent.CurrentTick {
		return domain.Timeline{}, fmt.Errorf("%w: fork_tick %d out of committed range [0, %d]", store.ErrValidation, req.ForkTick, parent.CurrentTick)
	}

	// Ensure committed snapshot exists at fork_tick.
	var forkHash string
	err = tx.QueryRow(ctx, `
		SELECT state_hash FROM snapshots WHERE timeline_id = $1 AND tick = $2
	`, parent.ID, req.ForkTick).Scan(&forkHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Timeline{}, fmt.Errorf("%w: parent snapshot missing at tick %d", store.ErrValidation, req.ForkTick)
	}
	if err != nil {
		return domain.Timeline{}, err
	}

	childRules := parent.Rules
	if req.RulesOverride != nil {
		childRules = *req.RulesOverride
	}

	parentIDCopy := parent.ID
	child := domain.Timeline{
		ID:               uuid.NewString(),
		UniverseID:       parent.UniverseID,
		ParentTimelineID: &parentIDCopy,
		ForkTick:         req.ForkTick,
		Name:             req.Name,
		Description:      req.Description,
		CurrentTick:      req.ForkTick,
		Rules:            childRules,
		Status:           "active",
		LatestStateHash:  forkHash,
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO timelines (id, universe_id, parent_timeline_id, fork_tick, name, description, current_tick, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'active')
		RETURNING created_at, updated_at
	`, child.ID, child.UniverseID, parent.ID, child.ForkTick, child.Name, child.Description, child.CurrentTick).Scan(
		&child.CreatedAt, &child.UpdatedAt,
	)
	if err != nil {
		return domain.Timeline{}, err
	}

	if err := upsertTimelineRulesTx(ctx, tx, child.UniverseID, child.ID, childRules); err != nil {
		return domain.Timeline{}, err
	}

	// Copy committed snapshots 0..fork_tick into isolated child timeline rows.
	snapRows, err := tx.Query(ctx, `
		SELECT tick, state_json, state_hash FROM snapshots
		WHERE timeline_id = $1 AND tick <= $2
		ORDER BY tick ASC
	`, parent.ID, req.ForkTick)
	if err != nil {
		return domain.Timeline{}, err
	}
	type rawSnap struct {
		tick int64
		json []byte
		hash string
	}
	var snapsToCopy []rawSnap
	for snapRows.Next() {
		var rs rawSnap
		if err := snapRows.Scan(&rs.tick, &rs.json, &rs.hash); err != nil {
			snapRows.Close()
			return domain.Timeline{}, err
		}
		snapsToCopy = append(snapsToCopy, rs)
	}
	snapRows.Close()
	if err := snapRows.Err(); err != nil {
		return domain.Timeline{}, err
	}
	for _, rs := range snapsToCopy {
		if _, err := tx.Exec(ctx, `
			INSERT INTO snapshots (id, timeline_id, tick, state_json, state_hash)
			VALUES ($1, $2, $3, $4::jsonb, $5)
		`, uuid.NewString(), child.ID, rs.tick, string(rs.json), rs.hash); err != nil {
			return domain.Timeline{}, err
		}
	}

	// Copy parent events, resetting any event executed strictly after fork_tick back to pending in the child.
	parentEvents, err := loadTimelineEventsTx(ctx, tx, parent.ID)
	if err != nil {
		return domain.Timeline{}, err
	}
	existingKeys := make(map[string]bool, len(parentEvents))
	for _, ev := range parentEvents {
		cp := ev
		cp.TimelineID = child.ID
		if cp.ExecutedTick != nil && *cp.ExecutedTick > req.ForkTick {
			cp.Status = "pending"
			cp.ExecutedTick = nil
		}
		if err := insertTimelineEventTx(ctx, tx, child.ID, cp); err != nil {
			return domain.Timeline{}, err
		}
		existingKeys[cp.ID] = true
	}

	// Insert any additional fork-specific events supplied in ForkRequest.
	for _, ev := range req.InitialEvents {
		if existingKeys[ev.ID] {
			return domain.Timeline{}, fmt.Errorf("%w: duplicate event id %q on forked timeline", store.ErrConflict, ev.ID)
		}
		ev.TimelineID = child.ID
		ev.Status = "pending"
		ev.ExecutedTick = nil
		if err := insertTimelineEventTx(ctx, tx, child.ID, ev); err != nil {
			return domain.Timeline{}, err
		}
		existingKeys[ev.ID] = true
	}

	// Copy historical event executions <= fork_tick into child timeline.
	execRows, err := tx.Query(ctx, `
		SELECT event_key, event_name, event_type, executed_tick, effects_json
		FROM event_executions
		WHERE timeline_id = $1 AND executed_tick <= $2
		ORDER BY executed_tick ASC, event_key ASC
	`, parent.ID, req.ForkTick)
	if err != nil {
		return domain.Timeline{}, err
	}
	type rawExec struct {
		key, name, etype string
		tick             int64
		effects          []byte
	}
	var execs []rawExec
	for execRows.Next() {
		var re rawExec
		if err := execRows.Scan(&re.key, &re.name, &re.etype, &re.tick, &re.effects); err != nil {
			execRows.Close()
			return domain.Timeline{}, err
		}
		execs = append(execs, re)
	}
	execRows.Close()
	if err := execRows.Err(); err != nil {
		return domain.Timeline{}, err
	}
	for _, re := range execs {
		if _, err := tx.Exec(ctx, `
			INSERT INTO event_executions (id, timeline_id, event_key, event_name, event_type, executed_tick, effects_json)
			VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb)
		`, uuid.NewString(), child.ID, re.key, re.name, re.etype, re.tick, string(re.effects)); err != nil {
			return domain.Timeline{}, err
		}
	}

	if _, err := tx.Exec(ctx, `UPDATE universes SET updated_at = NOW() WHERE id = $1`, child.UniverseID); err != nil {
		return domain.Timeline{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Timeline{}, err
	}
	return child, nil
}

// --- Snapshots ---

func (s *Store) ListSnapshotSummaries(ctx context.Context, timelineID, userID string) ([]domain.SnapshotSummary, error) {
	snaps, err := s.ListSnapshotsRange(ctx, timelineID, userID, 0, 100_000_000)
	if err != nil {
		return nil, err
	}
	summaries := make([]domain.SnapshotSummary, len(snaps))
	for i, sp := range snaps {
		summaries[i] = engine.SummarizeSnapshot(sp)
	}
	return summaries, nil
}

func (s *Store) ListSnapshotsRange(ctx context.Context, timelineID, userID string, fromTick, toTick int64) ([]domain.Snapshot, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, _, err := s.loadTimelineWithAccessTx(ctx, tx, timelineID, userID); err != nil {
		return nil, err
	}

	rows, err := tx.Query(ctx, `
		SELECT id::text, timeline_id::text, tick, state_json, state_hash, created_at
		FROM snapshots
		WHERE timeline_id = $1 AND tick >= $2 AND tick <= $3
		ORDER BY tick ASC
	`, timelineID, fromTick, toTick)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var snaps []domain.Snapshot
	for rows.Next() {
		var sp domain.Snapshot
		var raw []byte
		if err := rows.Scan(&sp.ID, &sp.TimelineID, &sp.Tick, &raw, &sp.StateHash, &sp.CreatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &sp.State); err != nil {
			return nil, err
		}
		snaps = append(snaps, sp)
	}
	if snaps == nil {
		snaps = []domain.Snapshot{}
	}
	return snaps, rows.Err()
}

func (s *Store) GetSnapshotAtTick(ctx context.Context, timelineID, userID string, tick int64) (domain.Snapshot, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return domain.Snapshot{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, _, err := s.loadTimelineWithAccessTx(ctx, tx, timelineID, userID); err != nil {
		return domain.Snapshot{}, err
	}

	var sp domain.Snapshot
	var raw []byte
	err = tx.QueryRow(ctx, `
		SELECT id::text, timeline_id::text, tick, state_json, state_hash, created_at
		FROM snapshots
		WHERE timeline_id = $1 AND tick = $2
	`, timelineID, tick).Scan(&sp.ID, &sp.TimelineID, &sp.Tick, &raw, &sp.StateHash, &sp.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Snapshot{}, store.ErrNotFound
	}
	if err != nil {
		return domain.Snapshot{}, err
	}
	if err := json.Unmarshal(raw, &sp.State); err != nil {
		return domain.Snapshot{}, err
	}
	return sp, nil
}

// --- Events ---

func insertTimelineEventTx(ctx context.Context, tx pgx.Tx, timelineID string, ev domain.TimelineEvent) error {
	if ev.Status == "" {
		ev.Status = "pending"
	}
	effBytes, err := json.Marshal(ev.Effects)
	if err != nil {
		return err
	}
	if ev.EventType == "scheduled" {
		_, err = tx.Exec(ctx, `
			INSERT INTO scheduled_events (id, timeline_id, event_key, name, description, target_tick, effects_json, status, executed_tick)
			VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8, $9)
		`, uuid.NewString(), timelineID, ev.ID, ev.Name, ev.Description, ev.Trigger.TargetTick, string(effBytes), ev.Status, ev.ExecutedTick)
		if err != nil {
			if ok, _ := isPgUniqueViolation(err); ok {
				return store.ErrConflict
			}
			return err
		}
		return nil
	}
	condBytes, err := json.Marshal(ev.Trigger.Condition)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO conditional_events (id, timeline_id, event_key, name, description, min_tick, one_time, condition_json, effects_json, status, executed_tick)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9::jsonb, $10, $11)
	`, uuid.NewString(), timelineID, ev.ID, ev.Name, ev.Description, ev.Trigger.MinTick, ev.Trigger.OneTime, string(condBytes), string(effBytes), ev.Status, ev.ExecutedTick)
	if err != nil {
		if ok, _ := isPgUniqueViolation(err); ok {
			return store.ErrConflict
		}
		return err
	}
	return nil
}

func loadTimelineEventsTx(ctx context.Context, tx pgx.Tx, timelineID string) ([]domain.TimelineEvent, error) {
	var events []domain.TimelineEvent

	sRows, err := tx.Query(ctx, `
		SELECT id::text, event_key, name, description, target_tick, effects_json, status, executed_tick, created_at
		FROM scheduled_events
		WHERE timeline_id = $1
		ORDER BY event_key ASC
	`, timelineID)
	if err != nil {
		return nil, err
	}
	for sRows.Next() {
		var ev domain.TimelineEvent
		var effRaw []byte
		if err := sRows.Scan(&ev.RecordID, &ev.ID, &ev.Name, &ev.Description, &ev.Trigger.TargetTick, &effRaw, &ev.Status, &ev.ExecutedTick, &ev.CreatedAt); err != nil {
			sRows.Close()
			return nil, err
		}
		ev.TimelineID = timelineID
		ev.EventType = "scheduled"
		if err := json.Unmarshal(effRaw, &ev.Effects); err != nil {
			sRows.Close()
			return nil, err
		}
		events = append(events, ev)
	}
	sRows.Close()
	if err := sRows.Err(); err != nil {
		return nil, err
	}

	cRows, err := tx.Query(ctx, `
		SELECT id::text, event_key, name, description, min_tick, one_time, condition_json, effects_json, status, executed_tick, created_at
		FROM conditional_events
		WHERE timeline_id = $1
		ORDER BY event_key ASC
	`, timelineID)
	if err != nil {
		return nil, err
	}
	for cRows.Next() {
		var ev domain.TimelineEvent
		var condRaw, effRaw []byte
		if err := cRows.Scan(&ev.RecordID, &ev.ID, &ev.Name, &ev.Description, &ev.Trigger.MinTick, &ev.Trigger.OneTime, &condRaw, &effRaw, &ev.Status, &ev.ExecutedTick, &ev.CreatedAt); err != nil {
			cRows.Close()
			return nil, err
		}
		ev.TimelineID = timelineID
		ev.EventType = "conditional"
		var cond domain.ConditionNode
		if err := json.Unmarshal(condRaw, &cond); err != nil {
			cRows.Close()
			return nil, err
		}
		ev.Trigger.Condition = &cond
		if err := json.Unmarshal(effRaw, &ev.Effects); err != nil {
			cRows.Close()
			return nil, err
		}
		events = append(events, ev)
	}
	cRows.Close()
	if err := cRows.Err(); err != nil {
		return nil, err
	}

	slices.SortFunc(events, func(a, b domain.TimelineEvent) int {
		return cmp.Compare(a.ID, b.ID)
	})
	if events == nil {
		events = []domain.TimelineEvent{}
	}
	return events, nil
}

func (s *Store) ListTimelineEvents(ctx context.Context, timelineID, userID string) ([]domain.TimelineEvent, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, _, err := s.loadTimelineWithAccessTx(ctx, tx, timelineID, userID); err != nil {
		return nil, err
	}
	return loadTimelineEventsTx(ctx, tx, timelineID)
}

func (s *Store) CreateTimelineEvent(ctx context.Context, timelineID, userID string, ev domain.TimelineEvent) (domain.TimelineEvent, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.TimelineEvent{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tl, role, err := s.loadTimelineWithAccessTx(ctx, tx, timelineID, userID)
	if err != nil {
		return domain.TimelineEvent{}, err
	}
	if role != "owner" {
		return domain.TimelineEvent{}, store.ErrForbidden
	}

	var hasActive bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM simulation_jobs WHERE timeline_id = $1 AND status IN ('queued', 'running'))
	`, tl.ID).Scan(&hasActive); err != nil {
		return domain.TimelineEvent{}, err
	}
	if hasActive {
		return domain.TimelineEvent{}, store.ErrActiveJobExists
	}

	if ev.EventType == "scheduled" && ev.Trigger.TargetTick <= tl.CurrentTick {
		return domain.TimelineEvent{}, fmt.Errorf("%w: scheduled event target_tick %d must be > timeline current_tick %d", store.ErrValidation, ev.Trigger.TargetTick, tl.CurrentTick)
	}

	// Ensure event_key is unique across both scheduled_events and conditional_events for this timeline.
	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM scheduled_events WHERE timeline_id = $1 AND event_key = $2
			UNION ALL
			SELECT 1 FROM conditional_events WHERE timeline_id = $1 AND event_key = $2
		)
	`, tl.ID, ev.ID).Scan(&exists); err != nil {
		return domain.TimelineEvent{}, err
	}
	if exists {
		return domain.TimelineEvent{}, store.ErrConflict
	}

	ev.TimelineID = tl.ID
	ev.Status = "pending"
	ev.ExecutedTick = nil
	if err := insertTimelineEventTx(ctx, tx, tl.ID, ev); err != nil {
		return domain.TimelineEvent{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.TimelineEvent{}, err
	}
	return ev, nil
}

func (s *Store) DeleteTimelineEvent(ctx context.Context, timelineID, userID, eventID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tl, role, err := s.loadTimelineWithAccessTx(ctx, tx, timelineID, userID)
	if err != nil {
		return err
	}
	if role != "owner" {
		return store.ErrForbidden
	}

	tag1, err := tx.Exec(ctx, `
		DELETE FROM scheduled_events WHERE timeline_id = $1 AND event_key = $2 AND status <> 'executed'
	`, tl.ID, eventID)
	if err != nil {
		return err
	}
	tag2, err := tx.Exec(ctx, `
		DELETE FROM conditional_events WHERE timeline_id = $1 AND event_key = $2 AND status <> 'executed'
	`, tl.ID, eventID)
	if err != nil {
		return err
	}
	if tag1.RowsAffected()+tag2.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return tx.Commit(ctx)
}

func (s *Store) ListEventExecutions(ctx context.Context, timelineID, userID string) ([]domain.EventExecutionRecord, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, _, err := s.loadTimelineWithAccessTx(ctx, tx, timelineID, userID); err != nil {
		return nil, err
	}
	return loadEventExecutionsTx(ctx, tx, timelineID)
}

func loadEventExecutionsTx(ctx context.Context, tx pgx.Tx, timelineID string) ([]domain.EventExecutionRecord, error) {
	rows, err := tx.Query(ctx, `
		SELECT id::text, timeline_id::text, event_key, event_name, event_type, executed_tick, effects_json, created_at
		FROM event_executions
		WHERE timeline_id = $1
		ORDER BY executed_tick ASC, event_key ASC
	`, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []domain.EventExecutionRecord
	for rows.Next() {
		var rec domain.EventExecutionRecord
		var raw []byte
		if err := rows.Scan(&rec.ID, &rec.TimelineID, &rec.EventID, &rec.EventName, &rec.EventType, &rec.ExecutedTick, &raw, &rec.CreatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &rec.Effects); err != nil {
			return nil, err
		}
		list = append(list, rec)
	}
	if list == nil {
		list = []domain.EventExecutionRecord{}
	}
	return list, rows.Err()
}

// --- Simulation Jobs & Worker Methods ---

const selectJobColumns = `
	id::text, timeline_id::text, universe_id::text, created_by::text,
	start_tick, target_tick, current_tick, requested_ticks, completed_ticks,
	status, error_message, started_at, finished_at, created_at, updated_at
`

func scanJob(row pgx.Row) (domain.SimulationJob, error) {
	var j domain.SimulationJob
	err := row.Scan(
		&j.ID, &j.TimelineID, &j.UniverseID, &j.CreatedBy,
		&j.StartTick, &j.TargetTick, &j.CurrentTick, &j.RequestedTicks, &j.CompletedTicks,
		&j.Status, &j.ErrorMessage, &j.StartedAt, &j.FinishedAt, &j.CreatedAt, &j.UpdatedAt,
	)
	return j, err
}

func (s *Store) CreateSimulationJob(ctx context.Context, timelineID, userID string, ticks int64) (domain.SimulationJob, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.SimulationJob{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tl, role, err := s.loadTimelineWithAccessTx(ctx, tx, timelineID, userID)
	if err != nil {
		return domain.SimulationJob{}, err
	}
	if role != "owner" {
		return domain.SimulationJob{}, store.ErrForbidden
	}
	if tl.Status == "archived" {
		return domain.SimulationJob{}, fmt.Errorf("%w: archived timeline cannot be simulated", store.ErrValidation)
	}

	// Lock timeline row to serialize job creation per timeline.
	var currentTick int64
	if err := tx.QueryRow(ctx, `SELECT current_tick FROM timelines WHERE id = $1 FOR UPDATE`, tl.ID).Scan(&currentTick); err != nil {
		return domain.SimulationJob{}, err
	}

	jobID := uuid.NewString()
	targetTick := engine.SafeAdd(currentTick, ticks)
	j, err := scanJob(tx.QueryRow(ctx, `
		INSERT INTO simulation_jobs (
			id, timeline_id, universe_id, created_by,
			start_tick, target_tick, current_tick, requested_ticks, completed_ticks, status
		) VALUES ($1, $2, $3, $4, $5, $6, $5, $7, 0, 'queued')
		RETURNING `+selectJobColumns,
		jobID, tl.ID, tl.UniverseID, userID, currentTick, targetTick, ticks,
	))
	if err != nil {
		if ok, _ := isPgUniqueViolation(err); ok {
			return domain.SimulationJob{}, store.ErrActiveJobExists
		}
		return domain.SimulationJob{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.SimulationJob{}, err
	}
	return j, nil
}

func (s *Store) GetSimulationJobForUser(ctx context.Context, jobID, userID string) (domain.SimulationJob, error) {
	if !isValidUUID(jobID) {
		return domain.SimulationJob{}, store.ErrNotFound
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return domain.SimulationJob{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	j, err := scanJob(tx.QueryRow(ctx, `SELECT `+selectJobColumns+` FROM simulation_jobs WHERE id = $1`, jobID))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.SimulationJob{}, store.ErrNotFound
	}
	if err != nil {
		return domain.SimulationJob{}, err
	}

	if _, err := s.checkUniverseAccessTx(ctx, tx, j.UniverseID, userID); err != nil {
		return domain.SimulationJob{}, err
	}
	return j, nil
}

func (s *Store) GetSimulationJobInternal(ctx context.Context, jobID string) (domain.SimulationJob, error) {
	if !isValidUUID(jobID) {
		return domain.SimulationJob{}, store.ErrNotFound
	}
	j, err := scanJob(s.pool.QueryRow(ctx, `SELECT `+selectJobColumns+` FROM simulation_jobs WHERE id = $1`, jobID))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.SimulationJob{}, store.ErrNotFound
	}
	return j, err
}

func (s *Store) RequestCancelJob(ctx context.Context, jobID, userID string) (domain.SimulationJob, error) {
	if !isValidUUID(jobID) {
		return domain.SimulationJob{}, store.ErrNotFound
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.SimulationJob{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	j, err := scanJob(tx.QueryRow(ctx, `SELECT `+selectJobColumns+` FROM simulation_jobs WHERE id = $1 FOR UPDATE`, jobID))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.SimulationJob{}, store.ErrNotFound
	}
	if err != nil {
		return domain.SimulationJob{}, err
	}

	role, err := s.checkUniverseAccessTx(ctx, tx, j.UniverseID, userID)
	if err != nil {
		return domain.SimulationJob{}, err
	}
	if role != "owner" {
		return domain.SimulationJob{}, store.ErrForbidden
	}

	if j.Status == "queued" || j.Status == "running" {
		j, err = scanJob(tx.QueryRow(ctx, `
			UPDATE simulation_jobs
			SET status = 'cancelled', finished_at = NOW(), updated_at = NOW()
			WHERE id = $1
			RETURNING `+selectJobColumns, jobID))
		if err != nil {
			return domain.SimulationJob{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.SimulationJob{}, err
	}
	return j, nil
}

func (s *Store) LoadWorkerTimelineContext(ctx context.Context, timelineID string) (domain.Timeline, domain.Snapshot, []domain.TimelineEvent, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return domain.Timeline{}, domain.Snapshot{}, nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var tl domain.Timeline
	err = tx.QueryRow(ctx, `
		SELECT id::text, universe_id::text, parent_timeline_id::text, fork_tick, name, description, current_tick, status, created_at, updated_at
		FROM timelines WHERE id = $1
	`, timelineID).Scan(
		&tl.ID, &tl.UniverseID, &tl.ParentTimelineID, &tl.ForkTick, &tl.Name, &tl.Description, &tl.CurrentTick, &tl.Status, &tl.CreatedAt, &tl.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Timeline{}, domain.Snapshot{}, nil, store.ErrNotFound
	}
	if err != nil {
		return domain.Timeline{}, domain.Snapshot{}, nil, err
	}

	rs, err := loadTimelineRulesTx(ctx, tx, tl.UniverseID, tl.ID)
	if err != nil {
		return domain.Timeline{}, domain.Snapshot{}, nil, err
	}
	tl.Rules = rs

	var snap domain.Snapshot
	var raw []byte
	err = tx.QueryRow(ctx, `
		SELECT id::text, timeline_id::text, tick, state_json, state_hash, created_at
		FROM snapshots WHERE timeline_id = $1 AND tick = $2
	`, tl.ID, tl.CurrentTick).Scan(&snap.ID, &snap.TimelineID, &snap.Tick, &raw, &snap.StateHash, &snap.CreatedAt)
	if err != nil {
		return domain.Timeline{}, domain.Snapshot{}, nil, err
	}
	if err := json.Unmarshal(raw, &snap.State); err != nil {
		return domain.Timeline{}, domain.Snapshot{}, nil, err
	}

	events, err := loadTimelineEventsTx(ctx, tx, tl.ID)
	if err != nil {
		return domain.Timeline{}, domain.Snapshot{}, nil, err
	}
	return tl, snap, events, nil
}

func (s *Store) MarkJobRunning(ctx context.Context, jobID string) (domain.SimulationJob, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.SimulationJob{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	j, err := scanJob(tx.QueryRow(ctx, `SELECT `+selectJobColumns+` FROM simulation_jobs WHERE id = $1 FOR UPDATE`, jobID))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.SimulationJob{}, store.ErrNotFound
	}
	if err != nil {
		return domain.SimulationJob{}, err
	}
	if j.Status == "cancelled" {
		return j, store.ErrJobCancelled
	}
	if j.Status != "queued" && j.Status != "running" {
		return j, nil
	}

	j, err = scanJob(tx.QueryRow(ctx, `
		UPDATE simulation_jobs
		SET status = 'running', started_at = COALESCE(started_at, NOW()), updated_at = NOW()
		WHERE id = $1
		RETURNING `+selectJobColumns, jobID))
	if err != nil {
		return domain.SimulationJob{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.SimulationJob{}, err
	}
	return j, nil
}

func (s *Store) CommitSimulationTick(ctx context.Context, in store.CommitTickInput) (domain.SimulationJob, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.SimulationJob{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Lock job first; honour cancellation before persisting next tick.
	j, err := scanJob(tx.QueryRow(ctx, `SELECT `+selectJobColumns+` FROM simulation_jobs WHERE id = $1 FOR UPDATE`, in.JobID))
	if err != nil {
		return domain.SimulationJob{}, err
	}
	if j.Status == "cancelled" {
		return j, store.ErrJobCancelled
	}
	if j.Status != "running" && j.Status != "queued" {
		return j, fmt.Errorf("job %s in unexpected status %s", j.ID, j.Status)
	}

	// Lock timeline row to prevent concurrent mutation.
	var curTick int64
	if err := tx.QueryRow(ctx, `SELECT current_tick FROM timelines WHERE id = $1 FOR UPDATE`, in.TimelineID).Scan(&curTick); err != nil {
		return domain.SimulationJob{}, err
	}
	if curTick+1 != in.Tick {
		return domain.SimulationJob{}, fmt.Errorf("timeline tick conflict: expected %d, got %d", curTick+1, in.Tick)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO snapshots (id, timeline_id, tick, state_json, state_hash)
		VALUES ($1, $2, $3, $4::jsonb, $5)
	`, uuid.NewString(), in.TimelineID, in.Tick, string(in.StateJSON), in.StateHash)
	if err != nil {
		return domain.SimulationJob{}, err
	}

	for _, ex := range in.Executions {
		effBytes, err := json.Marshal(ex.Effects)
		if err != nil {
			return domain.SimulationJob{}, err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO event_executions (id, timeline_id, event_key, event_name, event_type, executed_tick, effects_json)
			VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb)
			ON CONFLICT (timeline_id, event_key, executed_tick) DO NOTHING
		`, uuid.NewString(), in.TimelineID, ex.EventID, ex.EventName, ex.EventType, ex.ExecutedTick, string(effBytes))
		if err != nil {
			return domain.SimulationJob{}, err
		}
		if ex.EventType == "scheduled" {
			_, err = tx.Exec(ctx, `
				UPDATE scheduled_events
				SET status = 'executed', executed_tick = $3
				WHERE timeline_id = $1 AND event_key = $2
			`, in.TimelineID, ex.EventID, ex.ExecutedTick)
		} else {
			_, err = tx.Exec(ctx, `
				UPDATE conditional_events
				SET status = 'executed', executed_tick = $3
				WHERE timeline_id = $1 AND event_key = $2
			`, in.TimelineID, ex.EventID, ex.ExecutedTick)
		}
		if err != nil {
			return domain.SimulationJob{}, err
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE timelines SET current_tick = $2, updated_at = NOW() WHERE id = $1
	`, in.TimelineID, in.Tick); err != nil {
		return domain.SimulationJob{}, err
	}

	completed := in.Tick - j.StartTick
	j, err = scanJob(tx.QueryRow(ctx, `
		UPDATE simulation_jobs
		SET current_tick = $2, completed_ticks = $3, updated_at = NOW()
		WHERE id = $1
		RETURNING `+selectJobColumns, in.JobID, in.Tick, completed))
	if err != nil {
		return domain.SimulationJob{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.SimulationJob{}, err
	}
	return j, nil
}

func (s *Store) MarkJobTerminal(ctx context.Context, jobID, status, errMsg string) (domain.SimulationJob, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.SimulationJob{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	j, err := scanJob(tx.QueryRow(ctx, `SELECT `+selectJobColumns+` FROM simulation_jobs WHERE id = $1 FOR UPDATE`, jobID))
	if err != nil {
		return domain.SimulationJob{}, err
	}
	if j.Status == "cancelled" && status == "completed" {
		return j, nil
	}
	j, err = scanJob(tx.QueryRow(ctx, `
		UPDATE simulation_jobs
		SET status = $2, error_message = $3, finished_at = NOW(), updated_at = NOW()
		WHERE id = $1
		RETURNING `+selectJobColumns, jobID, status, errMsg))
	if err != nil {
		return domain.SimulationJob{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.SimulationJob{}, err
	}
	return j, nil
}

func (s *Store) RecoverIncompleteJobs(ctx context.Context) ([]domain.SimulationJob, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		SELECT `+selectJobColumns+`
		FROM simulation_jobs
		WHERE status IN ('queued', 'running')
		ORDER BY created_at ASC
		FOR UPDATE
	`)
	if err != nil {
		return nil, err
	}
	var pending []domain.SimulationJob
	for rows.Next() {
		var j domain.SimulationJob
		if err := rows.Scan(
			&j.ID, &j.TimelineID, &j.UniverseID, &j.CreatedBy,
			&j.StartTick, &j.TargetTick, &j.CurrentTick, &j.RequestedTicks, &j.CompletedTicks,
			&j.Status, &j.ErrorMessage, &j.StartedAt, &j.FinishedAt, &j.CreatedAt, &j.UpdatedAt,
		); err != nil {
			rows.Close()
			return nil, err
		}
		pending = append(pending, j)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var toResume []domain.SimulationJob
	for _, j := range pending {
		var tlCurrentTick int64
		if err := tx.QueryRow(ctx, `SELECT current_tick FROM timelines WHERE id = $1`, j.TimelineID).Scan(&tlCurrentTick); err != nil {
			continue
		}
		completed := tlCurrentTick - j.StartTick
		if completed < 0 {
			completed = 0
		}
		if tlCurrentTick >= j.TargetTick {
			_, err := tx.Exec(ctx, `
				UPDATE simulation_jobs
				SET status = 'completed', current_tick = $2, completed_ticks = $3, finished_at = NOW(), updated_at = NOW()
				WHERE id = $1
			`, j.ID, tlCurrentTick, completed)
			if err != nil {
				return nil, err
			}
			continue
		}
		resumed, err := scanJob(tx.QueryRow(ctx, `
			UPDATE simulation_jobs
			SET status = 'queued', current_tick = $2, completed_ticks = $3, updated_at = NOW()
			WHERE id = $1
			RETURNING `+selectJobColumns, j.ID, tlCurrentTick, completed))
		if err != nil {
			return nil, err
		}
		toResume = append(toResume, resumed)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return toResume, nil
}

// --- Export & Transactional Import ---

func (s *Store) BuildExportDocument(ctx context.Context, universeID, userID string) (domain.UniverseExportDocument, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return domain.UniverseExportDocument{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := s.checkUniverseAccessTx(ctx, tx, universeID, userID); err != nil {
		return domain.UniverseExportDocument{}, err
	}

	var meta domain.ExportUniverseMeta
	err = tx.QueryRow(ctx, `
		SELECT name, description, seed FROM universes WHERE id = $1
	`, universeID).Scan(&meta.Name, &meta.Description, &meta.Seed)
	if err != nil {
		return domain.UniverseExportDocument{}, err
	}

	initCfg, err := loadInitialConfigTx(ctx, tx, universeID)
	if err != nil {
		return domain.UniverseExportDocument{}, err
	}

	tRows, err := tx.Query(ctx, `
		SELECT id::text, parent_timeline_id::text, fork_tick, current_tick, name, description, status
		FROM timelines
		WHERE universe_id = $1
		ORDER BY created_at ASC, id ASC
	`, universeID)
	if err != nil {
		return domain.UniverseExportDocument{}, err
	}
	var rawTimelines []domain.ExportTimeline
	for tRows.Next() {
		var et domain.ExportTimeline
		if err := tRows.Scan(&et.RefID, &et.ParentRefID, &et.ForkTick, &et.CurrentTick, &et.Name, &et.Description, &et.Status); err != nil {
			tRows.Close()
			return domain.UniverseExportDocument{}, err
		}
		rawTimelines = append(rawTimelines, et)
	}
	tRows.Close()
	if err := tRows.Err(); err != nil {
		return domain.UniverseExportDocument{}, err
	}

	for i := range rawTimelines {
		tid := rawTimelines[i].RefID
		rs, err := loadTimelineRulesTx(ctx, tx, universeID, tid)
		if err != nil {
			return domain.UniverseExportDocument{}, err
		}
		rawTimelines[i].Rules = rs

		evs, err := loadTimelineEventsTx(ctx, tx, tid)
		if err != nil {
			return domain.UniverseExportDocument{}, err
		}
		expEvents := make([]domain.ExportEvent, len(evs))
		for j, ev := range evs {
			expEvents[j] = domain.ExportEvent{
				ID:           ev.ID,
				Name:         ev.Name,
				Description:  ev.Description,
				EventType:    ev.EventType,
				Trigger:      ev.Trigger,
				Effects:      ev.Effects,
				Status:       ev.Status,
				ExecutedTick: ev.ExecutedTick,
			}
		}
		rawTimelines[i].Events = expEvents

		execs, err := loadEventExecutionsTx(ctx, tx, tid)
		if err != nil {
			return domain.UniverseExportDocument{}, err
		}
		expExecs := make([]domain.ExportEventExecution, len(execs))
		for j, ex := range execs {
			expExecs[j] = domain.ExportEventExecution{
				EventID:      ex.EventID,
				EventName:    ex.EventName,
				EventType:    ex.EventType,
				ExecutedTick: ex.ExecutedTick,
				Effects:      ex.Effects,
			}
		}
		rawTimelines[i].Executions = expExecs

		sRows, err := tx.Query(ctx, `
			SELECT tick, state_json, state_hash FROM snapshots
			WHERE timeline_id = $1 ORDER BY tick ASC
		`, tid)
		if err != nil {
			return domain.UniverseExportDocument{}, err
		}
		var snaps []domain.ExportSnapshot
		for sRows.Next() {
			var es domain.ExportSnapshot
			var raw []byte
			if err := sRows.Scan(&es.Tick, &raw, &es.StateHash); err != nil {
				sRows.Close()
				return domain.UniverseExportDocument{}, err
			}
			if err := json.Unmarshal(raw, &es.State); err != nil {
				sRows.Close()
				return domain.UniverseExportDocument{}, err
			}
			snaps = append(snaps, es)
		}
		sRows.Close()
		if err := sRows.Err(); err != nil {
			return domain.UniverseExportDocument{}, err
		}
		if snaps == nil {
			snaps = []domain.ExportSnapshot{}
		}
		rawTimelines[i].Snapshots = snaps
	}

	return domain.UniverseExportDocument{
		Format:        "chronos.universe.export",
		SchemaVersion: domain.SchemaVersion,
		Universe:      meta,
		InitialConfig: initCfg,
		Timelines:     rawTimelines,
	}, nil
}

func (s *Store) ImportUniverseDocument(ctx context.Context, userID string, doc domain.UniverseExportDocument) (domain.Universe, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.Universe{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	u := domain.Universe{
		ID:            uuid.NewString(),
		OwnerID:       userID,
		Name:          strings.TrimSpace(doc.Universe.Name),
		Description:   doc.Universe.Description,
		Seed:          doc.Universe.Seed,
		SchemaVersion: domain.SchemaVersion,
		InitialConfig: doc.InitialConfig,
		AccessRole:    "owner",
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO universes (id, owner_id, name, description, seed, schema_version, is_archived, is_shared_public)
		VALUES ($1, $2, $3, $4, $5, $6, FALSE, FALSE)
		RETURNING created_at, updated_at
	`, u.ID, u.OwnerID, u.Name, u.Description, u.Seed, u.SchemaVersion).Scan(&u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return domain.Universe{}, err
	}

	if err := persistInitialConfigTx(ctx, tx, u.ID, doc.InitialConfig); err != nil {
		return domain.Universe{}, err
	}

	// Topologically order timelines so parent timelines are always inserted before children.
	refToNewID := make(map[string]string, len(doc.Timelines))
	byRef := make(map[string]domain.ExportTimeline, len(doc.Timelines))
	for _, et := range doc.Timelines {
		refToNewID[et.RefID] = uuid.NewString()
		byRef[et.RefID] = et
	}

	inserted := make(map[string]bool, len(doc.Timelines))
	var ordered []domain.ExportTimeline
	var visit func(ref string)
	visit = func(ref string) {
		if inserted[ref] {
			return
		}
		et := byRef[ref]
		if et.ParentRefID != nil && *et.ParentRefID != "" {
			visit(*et.ParentRefID)
		}
		inserted[ref] = true
		ordered = append(ordered, et)
	}
	for _, et := range doc.Timelines {
		visit(et.RefID)
	}

	for _, et := range ordered {
		newTID := refToNewID[et.RefID]
		var parentUUID *string
		if et.ParentRefID != nil && *et.ParentRefID != "" {
			pid := refToNewID[*et.ParentRefID]
			parentUUID = &pid
		}
		status := et.Status
		if status != "active" && status != "archived" {
			status = "active"
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO timelines (id, universe_id, parent_timeline_id, fork_tick, name, description, current_tick, status)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		`, newTID, u.ID, parentUUID, et.ForkTick, et.Name, et.Description, et.CurrentTick, status)
		if err != nil {
			return domain.Universe{}, err
		}

		if err := upsertTimelineRulesTx(ctx, tx, u.ID, newTID, et.Rules); err != nil {
			return domain.Universe{}, err
		}

		for _, ev := range et.Events {
			tev := domain.TimelineEvent{
				ID:           ev.ID,
				TimelineID:   newTID,
				Name:         ev.Name,
				Description:  ev.Description,
				EventType:    ev.EventType,
				Trigger:      ev.Trigger,
				Effects:      ev.Effects,
				Status:       ev.Status,
				ExecutedTick: ev.ExecutedTick,
			}
			if err := insertTimelineEventTx(ctx, tx, newTID, tev); err != nil {
				return domain.Universe{}, err
			}
		}

		for _, ex := range et.Executions {
			effBytes, err := json.Marshal(ex.Effects)
			if err != nil {
				return domain.Universe{}, err
			}
			_, err = tx.Exec(ctx, `
				INSERT INTO event_executions (id, timeline_id, event_key, event_name, event_type, executed_tick, effects_json)
				VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb)
			`, uuid.NewString(), newTID, ex.EventID, ex.EventName, ex.EventType, ex.ExecutedTick, string(effBytes))
			if err != nil {
				return domain.Universe{}, err
			}
		}

		for _, sp := range et.Snapshots {
			rawBytes, stateHash, err := engine.SerializeCanonical(sp.State)
			if err != nil {
				return domain.Universe{}, err
			}
			_, err = tx.Exec(ctx, `
				INSERT INTO snapshots (id, timeline_id, tick, state_json, state_hash)
				VALUES ($1, $2, $3, $4::jsonb, $5)
			`, uuid.NewString(), newTID, sp.Tick, string(rawBytes), stateHash)
			if err != nil {
				return domain.Universe{}, err
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Universe{}, err
	}
	u.TimelineCount = len(ordered)
	return u, nil
}
