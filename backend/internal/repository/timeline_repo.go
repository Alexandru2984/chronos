package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/chronos/backend/internal/domain"
	"github.com/chronos/backend/internal/engine"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type TimelineRepository struct {
	pool *pgxpool.Pool
}

func NewTimelineRepository(pool *pgxpool.Pool) *TimelineRepository {
	return &TimelineRepository{pool: pool}
}

func (r *TimelineRepository) ListTimelinesByUniverse(ctx context.Context, universeID uuid.UUID) ([]domain.Timeline, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, universe_id, parent_timeline_id, fork_tick, name, description, current_tick, config, status, is_root, created_at, updated_at
		FROM timelines
		WHERE universe_id = $1
		ORDER BY is_root DESC, fork_tick ASC, created_at ASC
	`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.Timeline, 0)
	for rows.Next() {
		var tl domain.Timeline
		var cfgRaw []byte
		if err := rows.Scan(&tl.ID, &tl.UniverseID, &tl.ParentTimelineID, &tl.ForkTick, &tl.Name, &tl.Description, &tl.CurrentTick, &cfgRaw, &tl.Status, &tl.IsRoot, &tl.CreatedAt, &tl.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(cfgRaw, &tl.Config)
		out = append(out, tl)
	}
	return out, rows.Err()
}

func (r *TimelineRepository) GetTimelineByID(ctx context.Context, id uuid.UUID) (domain.Timeline, error) {
	var tl domain.Timeline
	var cfgRaw []byte
	err := r.pool.QueryRow(ctx, `
		SELECT id, universe_id, parent_timeline_id, fork_tick, name, description, current_tick, config, status, is_root, created_at, updated_at
		FROM timelines
		WHERE id = $1
	`, id).Scan(&tl.ID, &tl.UniverseID, &tl.ParentTimelineID, &tl.ForkTick, &tl.Name, &tl.Description, &tl.CurrentTick, &cfgRaw, &tl.Status, &tl.IsRoot, &tl.CreatedAt, &tl.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Timeline{}, ErrNotFound
		}
		return domain.Timeline{}, err
	}
	_ = json.Unmarshal(cfgRaw, &tl.Config)
	return tl, nil
}

type ForkTimelineParams struct {
	ParentID    uuid.UUID
	ForkTick    int64
	Name        string
	Description string
	Config      *domain.RuleConfig // Optional override; defaults to parent config
}

// ForkTimeline transactionally creates a child timeline inheriting the exact
// committed historical snapshot, rules, events, and event execution history
// of the parent up to ForkTick. Mutations to the child never affect the parent.
func (r *TimelineRepository) ForkTimeline(ctx context.Context, p ForkTimelineParams) (domain.Timeline, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return domain.Timeline{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var parent domain.Timeline
	var parentCfgRaw []byte
	err = tx.QueryRow(ctx, `
		SELECT id, universe_id, parent_timeline_id, fork_tick, name, description, current_tick, config, status, is_root, created_at, updated_at
		FROM timelines
		WHERE id = $1
		FOR SHARE
	`, p.ParentID).Scan(&parent.ID, &parent.UniverseID, &parent.ParentTimelineID, &parent.ForkTick, &parent.Name, &parent.Description, &parent.CurrentTick, &parentCfgRaw, &parent.Status, &parent.IsRoot, &parent.CreatedAt, &parent.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Timeline{}, ErrNotFound
		}
		return domain.Timeline{}, err
	}
	_ = json.Unmarshal(parentCfgRaw, &parent.Config)

	if p.ForkTick < 0 || p.ForkTick > parent.CurrentTick {
		return domain.Timeline{}, fmt.Errorf("invalid fork_tick %d: parent timeline is at tick %d", p.ForkTick, parent.CurrentTick)
	}

	// Verify parent snapshot at fork_tick exists.
	var snapStateRaw, snapSummaryRaw []byte
	var snapHash string
	err = tx.QueryRow(ctx, `
		SELECT state_json, state_hash, summary
		FROM snapshots
		WHERE timeline_id = $1 AND tick = $2
	`, parent.ID, p.ForkTick).Scan(&snapStateRaw, &snapHash, &snapSummaryRaw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Timeline{}, fmt.Errorf("no committed snapshot found on parent at tick %d", p.ForkTick)
		}
		return domain.Timeline{}, err
	}

	childCfg := parent.Config
	if p.Config != nil {
		if err := engine.ValidateRuleConfig(*p.Config); err != nil {
			return domain.Timeline{}, err
		}
		childCfg = *p.Config
	}
	childCfgJSON, err := json.Marshal(childCfg)
	if err != nil {
		return domain.Timeline{}, err
	}

	childID := uuid.New()
	var child domain.Timeline
	var childCfgOut []byte
	err = tx.QueryRow(ctx, `
		INSERT INTO timelines (id, universe_id, parent_timeline_id, fork_tick, name, description, current_tick, config, status, is_root)
		VALUES ($1, $2, $3, $4, $5, $6, $4, $7, 'active', FALSE)
		RETURNING id, universe_id, parent_timeline_id, fork_tick, name, description, current_tick, config, status, is_root, created_at, updated_at
	`, childID, parent.UniverseID, parent.ID, p.ForkTick, p.Name, p.Description, childCfgJSON).Scan(
		&child.ID, &child.UniverseID, &child.ParentTimelineID, &child.ForkTick, &child.Name, &child.Description, &child.CurrentTick, &childCfgOut, &child.Status, &child.IsRoot, &child.CreatedAt, &child.UpdatedAt,
	)
	if err != nil {
		return domain.Timeline{}, fmt.Errorf("insert child timeline: %w", err)
	}
	_ = json.Unmarshal(childCfgOut, &child.Config)

	// Copy all historical snapshots from parent up to and including ForkTick so the child
	// is self-contained for snapshot inspection, comparison, and independent evolution.
	_, err = tx.Exec(ctx, `
		INSERT INTO snapshots (id, timeline_id, tick, state_json, state_hash, summary)
		SELECT gen_random_uuid(), $2, tick, state_json, state_hash, summary
		FROM snapshots
		WHERE timeline_id = $1 AND tick <= $3
		ORDER BY tick ASC
	`, parent.ID, child.ID, p.ForkTick)
	if err != nil {
		// Fallback if pgcrypto gen_random_uuid isn't available (though PG 13+ has built-in gen_random_uuid()).
		return domain.Timeline{}, fmt.Errorf("copy parent snapshots: %w", err)
	}

	// Copy parent's simulation rules to child for full isolation.
	_, err = tx.Exec(ctx, `
		INSERT INTO simulation_rules (id, universe_id, timeline_id, key, name, description, priority, enabled, condition, effect)
		SELECT gen_random_uuid(), universe_id, $2, key, name, description, priority, enabled, condition, effect
		FROM simulation_rules
		WHERE timeline_id = $1
	`, parent.ID, child.ID)
	if err != nil {
		return domain.Timeline{}, fmt.Errorf("copy parent rules: %w", err)
	}

	// Copy parent's events to child, resetting status/executed_tick for any event that executed AFTER ForkTick!
	eventRows, err := tx.Query(ctx, `
		SELECT id, key, name, description, event_type, scheduled_tick, condition, one_time, priority, effects, status, executed_tick
		FROM timeline_events
		WHERE timeline_id = $1
		ORDER BY key ASC
	`, parent.ID)
	if err != nil {
		return domain.Timeline{}, fmt.Errorf("load parent events: %w", err)
	}
	type parentEventCopy struct {
		oldID         uuid.UUID
		newID         uuid.UUID
		key           string
		name          string
		description   string
		eventType     string
		scheduledTick *int64
		conditionRaw  []byte
		oneTime       bool
		priority      int
		effectsRaw    []byte
		status        string
		executedTick  *int64
	}
	var toCopy []parentEventCopy
	oldToNewEventID := make(map[uuid.UUID]uuid.UUID)
	for eventRows.Next() {
		var e parentEventCopy
		if err := eventRows.Scan(&e.oldID, &e.key, &e.name, &e.description, &e.eventType, &e.scheduledTick, &e.conditionRaw, &e.oneTime, &e.priority, &e.effectsRaw, &e.status, &e.executedTick); err != nil {
			eventRows.Close()
			return domain.Timeline{}, err
		}
		e.newID = uuid.New()
		if e.executedTick != nil && *e.executedTick > p.ForkTick {
			// On the parent it executed after the fork tick; on the child it has not executed yet.
			e.executedTick = nil
			if e.status == "executed" {
				e.status = "pending"
			}
		}
		oldToNewEventID[e.oldID] = e.newID
		toCopy = append(toCopy, e)
	}
	eventRows.Close()
	if err := eventRows.Err(); err != nil {
		return domain.Timeline{}, err
	}

	for _, e := range toCopy {
		_, err = tx.Exec(ctx, `
			INSERT INTO timeline_events (id, timeline_id, key, name, description, event_type, scheduled_tick, condition, one_time, priority, effects, status, executed_tick)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		`, e.newID, child.ID, e.key, e.name, e.description, e.eventType, e.scheduledTick, e.conditionRaw, e.oneTime, e.priority, e.effectsRaw, e.status, e.executedTick)
		if err != nil {
			return domain.Timeline{}, fmt.Errorf("copy event %q: %w", e.key, err)
		}
	}

	// Copy historical event executions up to ForkTick.
	execRows, err := tx.Query(ctx, `
		SELECT event_id, event_key, event_name, event_type, tick, effects_applied
		FROM event_executions
		WHERE timeline_id = $1 AND tick <= $2
		ORDER BY tick ASC, event_key ASC
	`, parent.ID, p.ForkTick)
	if err != nil {
		return domain.Timeline{}, fmt.Errorf("load parent event executions: %w", err)
	}
	type execCopy struct {
		oldEventID uuid.UUID
		eventKey   string
		eventName  string
		eventType  string
		tick       int64
		effectsRaw []byte
	}
	var execsToCopy []execCopy
	for execRows.Next() {
		var ex execCopy
		if err := execRows.Scan(&ex.oldEventID, &ex.eventKey, &ex.eventName, &ex.eventType, &ex.tick, &ex.effectsRaw); err != nil {
			execRows.Close()
			return domain.Timeline{}, err
		}
		execsToCopy = append(execsToCopy, ex)
	}
	execRows.Close()
	if err := execRows.Err(); err != nil {
		return domain.Timeline{}, err
	}

	for _, ex := range execsToCopy {
		newEvID, ok := oldToNewEventID[ex.oldEventID]
		if !ok {
			continue
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO event_executions (id, timeline_id, event_id, event_key, event_name, event_type, tick, effects_applied)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		`, uuid.New(), child.ID, newEvID, ex.eventKey, ex.eventName, ex.eventType, ex.tick, ex.effectsRaw)
		if err != nil {
			return domain.Timeline{}, fmt.Errorf("copy event execution: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Timeline{}, err
	}
	return child, nil
}

func (r *TimelineRepository) UpdateTimeline(ctx context.Context, id uuid.UUID, name, description, status string, cfg *domain.RuleConfig) (domain.Timeline, error) {
	existing, err := r.GetTimelineByID(ctx, id)
	if err != nil {
		return domain.Timeline{}, err
	}
	if name != "" {
		existing.Name = name
	}
	existing.Description = description
	if status == "active" || status == "archived" {
		existing.Status = status
	}
	if cfg != nil {
		if err := engine.ValidateRuleConfig(*cfg); err != nil {
			return domain.Timeline{}, err
		}
		existing.Config = *cfg
	}
	cfgJSON, err := json.Marshal(existing.Config)
	if err != nil {
		return domain.Timeline{}, err
	}

	var out domain.Timeline
	var cfgRaw []byte
	err = r.pool.QueryRow(ctx, `
		UPDATE timelines
		SET name = $2, description = $3, status = $4, config = $5, updated_at = NOW()
		WHERE id = $1
		RETURNING id, universe_id, parent_timeline_id, fork_tick, name, description, current_tick, config, status, is_root, created_at, updated_at
	`, id, existing.Name, existing.Description, existing.Status, cfgJSON).Scan(
		&out.ID, &out.UniverseID, &out.ParentTimelineID, &out.ForkTick, &out.Name, &out.Description, &out.CurrentTick, &cfgRaw, &out.Status, &out.IsRoot, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		return domain.Timeline{}, err
	}
	_ = json.Unmarshal(cfgRaw, &out.Config)
	return out, nil
}

func (r *TimelineRepository) DeleteTimeline(ctx context.Context, id uuid.UUID) error {
	tl, err := r.GetTimelineByID(ctx, id)
	if err != nil {
		return err
	}
	if tl.IsRoot {
		return ErrRootTimeline
	}
	var childCount int
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM timelines WHERE parent_timeline_id = $1`, id).Scan(&childCount); err != nil {
		return err
	}
	if childCount > 0 {
		return ErrHasChildTimelines
	}
	ct, err := r.pool.Exec(ctx, `DELETE FROM timelines WHERE id = $1`, id)
	if err != nil {
		if isForeignKeyViolation(err) {
			return ErrHasChildTimelines
		}
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Rules CRUD

func (r *TimelineRepository) ListRulesByTimeline(ctx context.Context, timelineID uuid.UUID) ([]domain.SimulationRule, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, universe_id, timeline_id, key, name, description, priority, enabled, condition, effect, created_at, updated_at
		FROM simulation_rules
		WHERE timeline_id = $1
		ORDER BY priority ASC, key ASC
	`, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRules(rows)
}

func (r *TimelineRepository) ListRulesByUniverse(ctx context.Context, universeID uuid.UUID) ([]domain.SimulationRule, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, universe_id, timeline_id, key, name, description, priority, enabled, condition, effect, created_at, updated_at
		FROM simulation_rules
		WHERE universe_id = $1 AND timeline_id IS NULL
		ORDER BY priority ASC, key ASC
	`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRules(rows)
}

func scanRules(rows pgx.Rows) ([]domain.SimulationRule, error) {
	out := make([]domain.SimulationRule, 0)
	for rows.Next() {
		var rule domain.SimulationRule
		var condRaw, effRaw []byte
		if err := rows.Scan(&rule.ID, &rule.UniverseID, &rule.TimelineID, &rule.Key, &rule.Name, &rule.Description, &rule.Priority, &rule.Enabled, &condRaw, &effRaw, &rule.CreatedAt, &rule.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(condRaw, &rule.Condition)
		_ = json.Unmarshal(effRaw, &rule.Effect)
		out = append(out, rule)
	}
	return out, rows.Err()
}

func (r *TimelineRepository) CreateRule(ctx context.Context, rule domain.SimulationRule) (domain.SimulationRule, error) {
	if rule.ID == uuid.Nil {
		rule.ID = uuid.New()
	}
	condJSON, err := json.Marshal(rule.Condition)
	if err != nil {
		return domain.SimulationRule{}, err
	}
	effJSON, err := json.Marshal(rule.Effect)
	if err != nil {
		return domain.SimulationRule{}, err
	}
	var condRaw, effRaw []byte
	err = r.pool.QueryRow(ctx, `
		INSERT INTO simulation_rules (id, universe_id, timeline_id, key, name, description, priority, enabled, condition, effect)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id, universe_id, timeline_id, key, name, description, priority, enabled, condition, effect, created_at, updated_at
	`, rule.ID, rule.UniverseID, rule.TimelineID, rule.Key, rule.Name, rule.Description, rule.Priority, rule.Enabled, condJSON, effJSON).Scan(
		&rule.ID, &rule.UniverseID, &rule.TimelineID, &rule.Key, &rule.Name, &rule.Description, &rule.Priority, &rule.Enabled, &condRaw, &effRaw, &rule.CreatedAt, &rule.UpdatedAt,
	)
	if err != nil {
		if ok, _ := isUniqueViolation(err); ok {
			return domain.SimulationRule{}, fmt.Errorf("%w: rule key %q already exists", ErrConflict, rule.Key)
		}
		return domain.SimulationRule{}, err
	}
	_ = json.Unmarshal(condRaw, &rule.Condition)
	_ = json.Unmarshal(effRaw, &rule.Effect)
	return rule, nil
}

func (r *TimelineRepository) UpdateRule(ctx context.Context, rule domain.SimulationRule) (domain.SimulationRule, error) {
	condJSON, err := json.Marshal(rule.Condition)
	if err != nil {
		return domain.SimulationRule{}, err
	}
	effJSON, err := json.Marshal(rule.Effect)
	if err != nil {
		return domain.SimulationRule{}, err
	}
	var condRaw, effRaw []byte
	err = r.pool.QueryRow(ctx, `
		UPDATE simulation_rules
		SET name = $2, description = $3, priority = $4, enabled = $5, condition = $6, effect = $7, updated_at = NOW()
		WHERE id = $1
		RETURNING id, universe_id, timeline_id, key, name, description, priority, enabled, condition, effect, created_at, updated_at
	`, rule.ID, rule.Name, rule.Description, rule.Priority, rule.Enabled, condJSON, effJSON).Scan(
		&rule.ID, &rule.UniverseID, &rule.TimelineID, &rule.Key, &rule.Name, &rule.Description, &rule.Priority, &rule.Enabled, &condRaw, &effRaw, &rule.CreatedAt, &rule.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.SimulationRule{}, ErrNotFound
		}
		return domain.SimulationRule{}, err
	}
	_ = json.Unmarshal(condRaw, &rule.Condition)
	_ = json.Unmarshal(effRaw, &rule.Effect)
	return rule, nil
}

func (r *TimelineRepository) DeleteRule(ctx context.Context, timelineID, ruleID uuid.UUID) error {
	ct, err := r.pool.Exec(ctx, `DELETE FROM simulation_rules WHERE id = $1 AND timeline_id = $2`, ruleID, timelineID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Events CRUD

func (r *TimelineRepository) ListEventsByTimeline(ctx context.Context, timelineID uuid.UUID) ([]domain.TimelineEvent, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, timeline_id, key, name, description, event_type, scheduled_tick, condition, one_time, priority, effects, status, executed_tick, created_at, updated_at
		FROM timeline_events
		WHERE timeline_id = $1
		ORDER BY event_type ASC, COALESCE(scheduled_tick, 0) ASC, priority ASC, key ASC
	`, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.TimelineEvent, 0)
	for rows.Next() {
		var ev domain.TimelineEvent
		var condRaw, effRaw []byte
		if err := rows.Scan(&ev.ID, &ev.TimelineID, &ev.Key, &ev.Name, &ev.Description, &ev.EventType, &ev.ScheduledTick, &condRaw, &ev.OneTime, &ev.Priority, &effRaw, &ev.Status, &ev.ExecutedTick, &ev.CreatedAt, &ev.UpdatedAt); err != nil {
			return nil, err
		}
		if len(condRaw) > 0 {
			var c domain.Condition
			if err := json.Unmarshal(condRaw, &c); err == nil {
				ev.Condition = &c
			}
		}
		_ = json.Unmarshal(effRaw, &ev.Effects)
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (r *TimelineRepository) CreateEvent(ctx context.Context, ev domain.TimelineEvent) (domain.TimelineEvent, error) {
	if ev.ID == uuid.Nil {
		ev.ID = uuid.New()
	}
	if ev.Status == "" {
		ev.Status = "pending"
	}
	var condJSON []byte
	var err error
	if ev.Condition != nil {
		condJSON, err = json.Marshal(ev.Condition)
		if err != nil {
			return domain.TimelineEvent{}, err
		}
	}
	effJSON, err := json.Marshal(ev.Effects)
	if err != nil {
		return domain.TimelineEvent{}, err
	}
	var condRaw, effRaw []byte
	err = r.pool.QueryRow(ctx, `
		INSERT INTO timeline_events (id, timeline_id, key, name, description, event_type, scheduled_tick, condition, one_time, priority, effects, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING id, timeline_id, key, name, description, event_type, scheduled_tick, condition, one_time, priority, effects, status, executed_tick, created_at, updated_at
	`, ev.ID, ev.TimelineID, ev.Key, ev.Name, ev.Description, ev.EventType, ev.ScheduledTick, condJSON, ev.OneTime, ev.Priority, effJSON, ev.Status).Scan(
		&ev.ID, &ev.TimelineID, &ev.Key, &ev.Name, &ev.Description, &ev.EventType, &ev.ScheduledTick, &condRaw, &ev.OneTime, &ev.Priority, &effRaw, &ev.Status, &ev.ExecutedTick, &ev.CreatedAt, &ev.UpdatedAt,
	)
	if err != nil {
		if ok, _ := isUniqueViolation(err); ok {
			return domain.TimelineEvent{}, fmt.Errorf("%w: event key %q already exists on this timeline", ErrConflict, ev.Key)
		}
		return domain.TimelineEvent{}, err
	}
	if len(condRaw) > 0 {
		var c domain.Condition
		_ = json.Unmarshal(condRaw, &c)
		ev.Condition = &c
	}
	_ = json.Unmarshal(effRaw, &ev.Effects)
	return ev, nil
}

func (r *TimelineRepository) DeleteEvent(ctx context.Context, timelineID, eventID uuid.UUID) error {
	ct, err := r.pool.Exec(ctx, `DELETE FROM timeline_events WHERE id = $1 AND timeline_id = $2`, eventID, timelineID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *TimelineRepository) ListEventExecutions(ctx context.Context, timelineID uuid.UUID) ([]domain.EventExecution, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, timeline_id, event_id, event_key, event_name, event_type, tick, effects_applied, created_at
		FROM event_executions
		WHERE timeline_id = $1
		ORDER BY tick ASC, event_key ASC
	`, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.EventExecution, 0)
	for rows.Next() {
		var ex domain.EventExecution
		var effRaw []byte
		if err := rows.Scan(&ex.ID, &ex.TimelineID, &ex.EventID, &ex.EventKey, &ex.EventName, &ex.EventType, &ex.Tick, &effRaw, &ex.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(effRaw, &ex.EffectsApplied)
		out = append(out, ex)
	}
	return out, rows.Err()
}

// Snapshots & Transactional Tick Commit

func (r *TimelineRepository) ListSnapshotMetadata(ctx context.Context, timelineID uuid.UUID) ([]domain.SnapshotMetadata, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, timeline_id, tick, state_hash, summary, created_at
		FROM snapshots
		WHERE timeline_id = $1
		ORDER BY tick ASC
	`, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.SnapshotMetadata, 0)
	for rows.Next() {
		var sm domain.SnapshotMetadata
		var sumRaw []byte
		if err := rows.Scan(&sm.ID, &sm.TimelineID, &sm.Tick, &sm.StateHash, &sumRaw, &sm.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(sumRaw, &sm.Summary)
		out = append(out, sm)
	}
	return out, rows.Err()
}

func (r *TimelineRepository) GetSnapshotByTick(ctx context.Context, timelineID uuid.UUID, tick int64) (domain.Snapshot, error) {
	var snap domain.Snapshot
	var stateRaw, sumRaw []byte
	err := r.pool.QueryRow(ctx, `
		SELECT id, timeline_id, tick, state_json, state_hash, summary, created_at
		FROM snapshots
		WHERE timeline_id = $1 AND tick = $2
	`, timelineID, tick).Scan(&snap.ID, &snap.TimelineID, &snap.Tick, &stateRaw, &snap.StateHash, &sumRaw, &snap.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Snapshot{}, ErrNotFound
		}
		return domain.Snapshot{}, err
	}
	if err := json.Unmarshal(stateRaw, &snap.State); err != nil {
		return domain.Snapshot{}, fmt.Errorf("unmarshal snapshot state: %w", err)
	}
	_ = json.Unmarshal(sumRaw, &snap.Summary)
	return snap, nil
}

// CommitTick persists a single simulation tick, its event executions, timeline
// current_tick, and optional job progress atomically inside one transaction.
func (r *TimelineRepository) CommitTick(ctx context.Context, timelineID uuid.UUID, jobID *uuid.UUID, out engine.TickOutput) (domain.Snapshot, error) {
	summaryJSON, err := json.Marshal(out.Summary)
	if err != nil {
		return domain.Snapshot{}, err
	}

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return domain.Snapshot{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Lock timeline row to prevent concurrent state divergence.
	var currentTick int64
	if err := tx.QueryRow(ctx, `SELECT current_tick FROM timelines WHERE id = $1 FOR UPDATE`, timelineID).Scan(&currentTick); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Snapshot{}, ErrNotFound
		}
		return domain.Snapshot{}, err
	}
	if out.State.Tick != currentTick+1 {
		return domain.Snapshot{}, fmt.Errorf("tick sequence mismatch: expected %d, got %d", currentTick+1, out.State.Tick)
	}

	var snap domain.Snapshot
	snap.ID = uuid.New()
	snap.TimelineID = timelineID
	snap.Tick = out.State.Tick
	snap.State = out.State
	snap.StateHash = out.StateHash
	snap.Summary = out.Summary

	err = tx.QueryRow(ctx, `
		INSERT INTO snapshots (id, timeline_id, tick, state_json, state_hash, summary)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING created_at
	`, snap.ID, timelineID, snap.Tick, out.CanonicalBytes, snap.StateHash, summaryJSON).Scan(&snap.CreatedAt)
	if err != nil {
		return domain.Snapshot{}, fmt.Errorf("insert snapshot tick %d: %w", snap.Tick, err)
	}

	for _, rec := range out.ExecutedEvents {
		evID, parseErr := uuid.Parse(rec.EventID)
		if parseErr != nil {
			continue
		}
		effJSON, err := json.Marshal(rec.EffectsApplied)
		if err != nil {
			return domain.Snapshot{}, err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO event_executions (id, timeline_id, event_id, event_key, event_name, event_type, tick, effects_applied)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (timeline_id, event_key, tick) DO NOTHING
		`, uuid.New(), timelineID, evID, rec.EventKey, rec.EventName, rec.EventType, rec.Tick, effJSON)
		if err != nil {
			return domain.Snapshot{}, fmt.Errorf("insert event execution %q: %w", rec.EventKey, err)
		}
		if rec.OneTime || rec.EventType == "scheduled" {
			_, err = tx.Exec(ctx, `
				UPDATE timeline_events
				SET status = 'executed', executed_tick = $2, updated_at = NOW()
				WHERE id = $1
			`, evID, rec.Tick)
			if err != nil {
				return domain.Snapshot{}, fmt.Errorf("mark event executed %q: %w", rec.EventKey, err)
			}
		}
	}

	_, err = tx.Exec(ctx, `
		UPDATE timelines SET current_tick = $2, updated_at = NOW() WHERE id = $1
	`, timelineID, snap.Tick)
	if err != nil {
		return domain.Snapshot{}, fmt.Errorf("update timeline tick: %w", err)
	}

	if jobID != nil {
		_, err = tx.Exec(ctx, `
			UPDATE simulation_jobs SET current_tick = $2, updated_at = NOW() WHERE id = $1
		`, *jobID, snap.Tick)
		if err != nil {
			return domain.Snapshot{}, fmt.Errorf("update job progress: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Snapshot{}, err
	}
	return snap, nil
}
