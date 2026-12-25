package service

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"chronos/internal/sim"
)

// SnapshotSummary is one point of a timeline's history.
type SnapshotSummary struct {
	Tick   int64      `json:"tick"`
	Hash   string     `json:"hash"`
	Totals sim.Totals `json:"totals"`
	// Factions is filled only when per-faction detail is requested.
	Factions []sim.FactionState `json:"factions,omitempty"`
}

// SnapshotPage is a possibly down-sampled slice of history.
type SnapshotPage struct {
	CurrentTick int64             `json:"currentTick"`
	From        int64             `json:"from"`
	To          int64             `json:"to"`
	Step        int64             `json:"step"`
	Snapshots   []SnapshotSummary `json:"snapshots"`
}

const (
	defaultPoints = 500
	maxPoints     = 2000
	// maxDetailPoints bounds responses that carry every faction per point.
	maxDetailPoints = 400
)

// snapshotSeries returns ticks from..to, sampled so at most about limit points
// are returned. The last tick of the range is always included.
func snapshotSeries(ctx context.Context, q querier, timelineID uuid.UUID, from, to, limit int64, detail bool) ([]SnapshotSummary, int64, error) {
	step := int64(1)
	if span := to - from + 1; span > limit {
		step = (span + limit - 1) / limit
	}
	rows, err := q.Query(ctx, `SELECT tick, hash, population, food, energy, materials, technology, stability,
		CASE WHEN $5 THEN state END
		FROM snapshots WHERE timeline_id = $1 AND tick BETWEEN $2 AND $3 AND ((tick - $2) % $4 = 0 OR tick = $3)
		ORDER BY tick`, timelineID, from, to, step, detail)
	if err != nil {
		return nil, step, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (SnapshotSummary, error) {
		var s SnapshotSummary
		var data *string
		if err := row.Scan(&s.Tick, &s.Hash, &s.Totals.Population, &s.Totals.Food, &s.Totals.Energy,
			&s.Totals.Materials, &s.Totals.Technology, &s.Totals.Stability, &data); err != nil || data == nil {
			return s, err
		}
		state, err := sim.DecodeState([]byte(*data))
		s.Factions = state.Factions
		return s, err
	})
	return out, step, err
}

// ListSnapshots returns history summaries. Nil bounds mean the whole history.
func (s *Service) ListSnapshots(ctx context.Context, userID, timelineID uuid.UUID, from, to *int64, limit int64, detail bool) (page SnapshotPage, err error) {
	if limit <= 0 {
		limit = defaultPoints
	}
	limit = min(limit, maxPoints)
	if detail {
		limit = min(limit, maxDetailPoints)
	}
	err = s.readTx(ctx, func(tx pgx.Tx) error {
		if _, err := timelineAccess(ctx, tx, userID, timelineID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT current_tick FROM timelines WHERE id = $1`, timelineID).Scan(&page.CurrentTick); err != nil {
			return err
		}
		page.To = page.CurrentTick
		if to != nil {
			page.To = max(0, min(*to, page.CurrentTick))
		}
		if from != nil {
			page.From = max(0, *from)
		}
		if page.From > page.To {
			return invalidField("from", "must not be greater than 'to'")
		}
		page.Snapshots, page.Step, err = snapshotSeries(ctx, tx, timelineID, page.From, page.To, limit, detail)
		return err
	})
	return page, err
}

// Snapshot is the full state at one committed tick.
type Snapshot struct {
	Tick       int64                  `json:"tick"`
	Hash       string                 `json:"hash"`
	Totals     sim.Totals             `json:"totals"`
	State      sim.State              `json:"state"`
	Factions   map[string]FactionMeta `json:"factions"`
	Executions []sim.Execution        `json:"executions"`
}

func loadState(ctx context.Context, q querier, timelineID uuid.UUID, tick int64) (sim.State, string, error) {
	var data, hash string
	err := q.QueryRow(ctx, `SELECT state, hash FROM snapshots WHERE timeline_id = $1 AND tick = $2`, timelineID, tick).
		Scan(&data, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return sim.State{}, "", fail(KindNotFound, "tick_not_found", "tick %d has not been committed", tick)
	}
	if err != nil {
		return sim.State{}, "", err
	}
	state, err := sim.DecodeState([]byte(data))
	return state, hash, err
}

// loadExecutions returns executions in tick order. Within a tick scheduled
// events precede conditional ones, matching execution order.
func loadExecutions(ctx context.Context, q querier, timelineID uuid.UUID, from, to int64, limit int) ([]sim.Execution, error) {
	rows, err := q.Query(ctx, `SELECT tick, event_key, name, kind, changes FROM (
		SELECT * FROM event_executions WHERE timeline_id = $1 AND tick BETWEEN $2 AND $3
		ORDER BY tick DESC, event_key COLLATE "C" DESC LIMIT $4) recent
		ORDER BY tick, (kind = 'conditional'), event_key COLLATE "C"`, timelineID, from, to, limit)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (sim.Execution, error) {
		var x sim.Execution
		var changes []byte
		if err := row.Scan(&x.Tick, &x.EventID, &x.Name, &x.Kind, &changes); err != nil {
			return x, err
		}
		return x, json.Unmarshal(changes, &x.Changes)
	})
	if out == nil {
		out = []sim.Execution{}
	}
	return out, err
}

// GetSnapshot returns the committed state at a tick.
func (s *Service) GetSnapshot(ctx context.Context, userID, timelineID uuid.UUID, tick int64) (snap Snapshot, err error) {
	err = s.readTx(ctx, func(tx pgx.Tx) error {
		if _, err := timelineAccess(ctx, tx, userID, timelineID); err != nil {
			return err
		}
		t, err := getTimeline(ctx, tx, timelineID)
		if err != nil {
			return err
		}
		snap.Factions, snap.Tick = t.Factions, tick
		if snap.State, snap.Hash, err = loadState(ctx, tx, timelineID, tick); err != nil {
			return err
		}
		snap.Totals = snap.State.Totals()
		snap.Executions, err = loadExecutions(ctx, tx, timelineID, tick, tick, sim.MaxEvents)
		return err
	})
	return snap, err
}

// EventInfo is a timeline event with its execution status.
type EventInfo struct {
	sim.TimelineEvent
	TimelineID     uuid.UUID `json:"timelineId"`
	Status         string    `json:"status"`
	ExecutionCount int64     `json:"executionCount"`
	LastExecution  *int64    `json:"lastExecutionTick"`
}

// EventList is the event view of a timeline.
type EventList struct {
	Events  []EventInfo     `json:"events"`
	History []sim.Execution `json:"history"` // most recent executions, oldest first
}

const historyLimit = 1000

func loadTimelineEvents(ctx context.Context, q querier, timelineID uuid.UUID) ([]sim.TimelineEvent, error) {
	rows, err := q.Query(ctx, `SELECT definition, active_from, retired_after FROM timeline_events
		WHERE timeline_id = $1 ORDER BY key COLLATE "C"`, timelineID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (sim.TimelineEvent, error) {
		var e sim.TimelineEvent
		var definition []byte
		if err := row.Scan(&definition, &e.ActiveFrom, &e.RetiredAfter); err != nil {
			return e, err
		}
		return e, json.Unmarshal(definition, &e.Event)
	})
}

func eventStatus(e sim.TimelineEvent, currentTick, executions int64) string {
	switch {
	case e.RetiredAfter != nil:
		return "cancelled"
	case e.Trigger.Type == sim.TriggerScheduled && executions > 0:
		return "executed"
	case e.Trigger.Type == sim.TriggerScheduled && e.Trigger.Tick <= currentTick:
		return "skipped"
	case e.Trigger.Type == sim.TriggerScheduled:
		return "pending"
	case e.Trigger.Once && executions > 0:
		return "executed"
	default:
		return "armed"
	}
}

func listEvents(ctx context.Context, q querier, timelineID uuid.UUID) (EventList, error) {
	list := EventList{Events: []EventInfo{}}
	var currentTick int64
	if err := q.QueryRow(ctx, `SELECT current_tick FROM timelines WHERE id = $1`, timelineID).Scan(&currentTick); err != nil {
		return list, err
	}
	events, err := loadTimelineEvents(ctx, q, timelineID)
	if err != nil {
		return list, err
	}
	rows, err := q.Query(ctx, `SELECT event_key, count(*), max(tick) FROM event_executions WHERE timeline_id = $1 GROUP BY event_key`, timelineID)
	if err != nil {
		return list, err
	}
	type stat struct{ count, last int64 }
	stats := map[string]stat{}
	var key string
	var st stat
	if _, err := pgx.ForEachRow(rows, []any{&key, &st.count, &st.last}, func() error {
		stats[key] = st
		return nil
	}); err != nil {
		return list, err
	}
	for _, e := range events {
		info := EventInfo{TimelineEvent: e, TimelineID: timelineID, ExecutionCount: stats[e.ID].count}
		if info.ExecutionCount > 0 {
			last := stats[e.ID].last
			info.LastExecution = &last
		}
		info.Status = eventStatus(e, currentTick, info.ExecutionCount)
		list.Events = append(list.Events, info)
	}
	list.History, err = loadExecutions(ctx, q, timelineID, 0, currentTick, historyLimit)
	return list, err
}

// ListEvents returns event definitions with status and execution history.
func (s *Service) ListEvents(ctx context.Context, userID, timelineID uuid.UUID) (list EventList, err error) {
	err = s.readTx(ctx, func(tx pgx.Tx) error {
		if _, err := timelineAccess(ctx, tx, userID, timelineID); err != nil {
			return err
		}
		list, err = listEvents(ctx, tx, timelineID)
		return err
	})
	return list, err
}

func insertEvent(ctx context.Context, tx pgx.Tx, timelineID uuid.UUID, e sim.TimelineEvent) error {
	batch := &pgx.Batch{}
	if err := queueEvent(batch, timelineID, e); err != nil {
		return err
	}
	err := tx.SendBatch(ctx, batch).Close()
	if isUniqueViolation(err) {
		return fail(KindConflict, "event_exists", "an event with id %q already exists on this timeline", e.ID)
	}
	return err
}

// AddEvent schedules an event or arms a conditional one from the next tick.
func (s *Service) AddEvent(ctx context.Context, userID, timelineID uuid.UUID, event sim.Event) (info EventInfo, err error) {
	err = s.tx(ctx, func(tx pgx.Tx) error {
		a, err := timelineAccess(ctx, tx, userID, timelineID)
		if err != nil {
			return err
		}
		if err := a.requireWritable(); err != nil {
			return err
		}
		locked, err := lockTimeline(ctx, tx, timelineID)
		if err != nil {
			return err
		}
		if locked.ActiveJob {
			return errJobActive
		}
		if locked.Status != "active" {
			return fail(KindConflict, "timeline_archived", "the timeline is archived")
		}
		t, err := getTimeline(ctx, tx, timelineID)
		if err != nil {
			return err
		}
		if err := checkNewEvent(event, factionKeyList(t.Factions), locked.CurrentTick); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM timeline_events WHERE timeline_id = $1`, timelineID).Scan(&count); err != nil {
			return err
		}
		if count >= sim.MaxEvents {
			return fail(KindLimit, "event_limit", "a timeline can hold at most %d events", sim.MaxEvents)
		}
		added := sim.TimelineEvent{Event: event, ActiveFrom: locked.CurrentTick + 1}
		if err := insertEvent(ctx, tx, timelineID, added); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE timelines SET customized = true, updated_at = now() WHERE id = $1`, timelineID); err != nil {
			return err
		}
		info = EventInfo{TimelineEvent: added, TimelineID: timelineID}
		info.Status = eventStatus(added, locked.CurrentTick, 0)
		return nil
	})
	return info, err
}

// CancelEvent removes an event that never took part in a tick, or retires one
// so that it has no effect on later ticks while history stays replayable.
func (s *Service) CancelEvent(ctx context.Context, userID, timelineID uuid.UUID, key string) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		a, err := timelineAccess(ctx, tx, userID, timelineID)
		if err != nil {
			return err
		}
		if err := a.requireWritable(); err != nil {
			return err
		}
		locked, err := lockTimeline(ctx, tx, timelineID)
		if err != nil {
			return err
		}
		if locked.ActiveJob {
			return errJobActive
		}
		list, err := listEvents(ctx, tx, timelineID)
		if err != nil {
			return err
		}
		var found *EventInfo
		for i := range list.Events {
			if list.Events[i].ID == key {
				found = &list.Events[i]
			}
		}
		if found == nil {
			return errNotFound
		}
		switch {
		case found.ActiveFrom > locked.CurrentTick:
			_, err = tx.Exec(ctx, `DELETE FROM timeline_events WHERE timeline_id = $1 AND key = $2`, timelineID, key)
		case found.Status == "cancelled":
			return fail(KindConflict, "event_cancelled", "the event is already cancelled")
		case found.Status == "executed" || found.Status == "skipped":
			return fail(KindConflict, "event_completed", "a completed event cannot be cancelled")
		default:
			_, err = tx.Exec(ctx, `UPDATE timeline_events SET retired_after = $3 WHERE timeline_id = $1 AND key = $2`,
				timelineID, key, locked.CurrentTick)
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE timelines SET customized = true, updated_at = now() WHERE id = $1`, timelineID)
		return err
	})
}
