package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"chronos/internal/sim"
)

// segment is one timeline of a lineage, root first.
type segment struct {
	id       uuid.UUID
	config   sim.Config
	forkTick int64
}

// replayLineage reconstructs a history from tick 0 up to toTick. Each ancestor
// contributes its own configuration for the ticks before the next fork.
func replayLineage(ctx context.Context, lineage []segment, initial sim.State, toTick int64,
	visit func(sim.State, []sim.Execution) error) (sim.State, error) {
	// A segment ends at the earliest fork of any of its descendants.
	ends := make([]int64, len(lineage))
	end := toTick
	for i := len(lineage) - 1; i >= 0; i-- {
		ends[i] = end
		end = min(end, lineage[i].forkTick)
	}
	state := initial
	for i, part := range lineage {
		if state.Tick >= ends[i] {
			continue
		}
		engine := sim.NewEngine(part.config)
		for state.Tick < ends[i] {
			if err := ctx.Err(); err != nil {
				return state, err
			}
			next, executions, err := engine.Step(state)
			if err != nil {
				return state, err
			}
			state = next
			if err := visit(state, executions); err != nil {
				return state, err
			}
		}
	}
	return state, nil
}

func loadLineage(ctx context.Context, q querier, timelineID uuid.UUID) ([]segment, error) {
	rows, err := q.Query(ctx, `WITH RECURSIVE chain AS (
			SELECT id, parent_id, fork_tick, 0 AS depth FROM timelines WHERE id = $1
			UNION ALL
			SELECT t.id, t.parent_id, t.fork_tick, c.depth + 1 FROM timelines t JOIN chain c ON t.id = c.parent_id
		) SELECT id, fork_tick FROM chain ORDER BY depth DESC`, timelineID)
	if err != nil {
		return nil, err
	}
	lineage, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (segment, error) {
		var s segment
		err := row.Scan(&s.id, &s.forkTick)
		return s, err
	})
	if err != nil {
		return nil, err
	}
	for i := range lineage {
		if lineage[i].config, err = loadConfig(ctx, q, lineage[i].id); err != nil {
			return nil, err
		}
	}
	return lineage, nil
}

func executionFingerprint(x sim.Execution) string {
	changes, _ := json.Marshal(x.Changes)
	return fmt.Sprintf("%d|%s|%s", x.Tick, x.EventID, changes)
}

// ReplayReport is the outcome of reconstructing a timeline from genesis.
type ReplayReport struct {
	Verified          bool      `json:"verified"`
	ToTick            int64     `json:"toTick"`
	Hash              string    `json:"hash"`
	StoredHash        string    `json:"storedHash"`
	FirstMismatchTick *int64    `json:"firstMismatchTick"`
	EventLogMatches   bool      `json:"eventLogMatches"`
	State             sim.State `json:"state"`
}

// Replay re-simulates a timeline and compares every tick with stored history.
// It never writes.
func (s *Service) Replay(ctx context.Context, userID, timelineID uuid.UUID, toTick *int64) (report ReplayReport, err error) {
	err = s.readTx(ctx, func(tx pgx.Tx) error {
		if _, err := timelineAccess(ctx, tx, userID, timelineID); err != nil {
			return err
		}
		var current int64
		if err := tx.QueryRow(ctx, `SELECT current_tick FROM timelines WHERE id = $1`, timelineID).Scan(&current); err != nil {
			return err
		}
		target := current
		if toTick != nil {
			if *toTick < 0 || *toTick > current {
				return invalidField("toTick", "must be a committed tick")
			}
			target = *toTick
		}
		rows, err := tx.Query(ctx, `SELECT hash FROM snapshots WHERE timeline_id = $1 AND tick <= $2 ORDER BY tick`, timelineID, target)
		if err != nil {
			return err
		}
		hashes, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if int64(len(hashes)) != target+1 {
			return fmt.Errorf("timeline %s: history has gaps", timelineID)
		}
		lineage, err := loadLineage(ctx, tx, timelineID)
		if err != nil {
			return err
		}
		initial, _, err := loadState(ctx, tx, timelineID, 0)
		if err != nil {
			return err
		}
		_, initialHash, err := initial.Encode()
		if err != nil {
			return err
		}
		if initialHash != hashes[0] {
			zero := int64(0)
			report.FirstMismatchTick = &zero
		}
		var replayed []string
		final, err := replayLineage(ctx, lineage, initial, target, func(state sim.State, executions []sim.Execution) error {
			_, hash, err := state.Encode()
			if err != nil {
				return err
			}
			if hash != hashes[state.Tick] && report.FirstMismatchTick == nil {
				tick := state.Tick
				report.FirstMismatchTick = &tick
			}
			for _, x := range executions {
				replayed = append(replayed, executionFingerprint(x))
			}
			return nil
		})
		if err != nil {
			return err
		}
		stored, err := loadExecutions(ctx, tx, timelineID, 0, target, int(s.Limits.MaxTimelineTick)*sim.MaxEvents)
		if err != nil {
			return err
		}
		known := map[string]bool{}
		for _, x := range stored {
			known[executionFingerprint(x)] = true
		}
		report.EventLogMatches = len(stored) == len(replayed)
		for _, f := range replayed {
			report.EventLogMatches = report.EventLogMatches && known[f]
		}
		if _, report.Hash, err = final.Encode(); err != nil {
			return err
		}
		report.State, report.ToTick, report.StoredHash = final, target, hashes[target]
		report.Verified = report.FirstMismatchTick == nil && report.EventLogMatches
		return nil
	})
	return report, err
}
