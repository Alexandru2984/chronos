package store

import (
	"context"
	"fmt"

	"chronos/internal/sim"

	"github.com/jackc/pgx/v5"
)

// LoadTimelineConfig decodes and validates a timeline's simulation config.
func (s *Store) LoadTimelineConfig(ctx context.Context, timelineID string) (*sim.SimulationConfig, error) {
	var raw []byte
	if err := s.pool.QueryRow(ctx, `SELECT config FROM timelines WHERE id=$1::uuid`, timelineID).Scan(&raw); err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return decodeConfig(raw)
}

// LoadUniverseConfig decodes and validates a universe's initial config.
func (s *Store) LoadUniverseConfig(ctx context.Context, universeID string) (*sim.SimulationConfig, error) {
	var raw []byte
	if err := s.pool.QueryRow(ctx, `SELECT config FROM universes WHERE id=$1::uuid`, universeID).Scan(&raw); err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return decodeConfig(raw)
}

// VerifySnapshot recomputes the canonical state hash for a committed tick and
// compares it with the stored hash. It is used for integrity checks and
// deterministic replay validation.
func (s *Store) VerifySnapshot(ctx context.Context, timelineID string, tick int64) error {
	cfg, err := s.LoadTimelineConfig(ctx, timelineID)
	if err != nil {
		return err
	}
	sn, err := s.GetSnapshot(ctx, timelineID, tick)
	if err != nil {
		return err
	}
	st, err := decodeState(sn.State)
	if err != nil {
		return err
	}
	execs, err := s.ListExecutions(ctx, timelineID, tick)
	if err != nil {
		return err
	}
	history := make([]sim.Execution, 0, len(execs))
	for _, x := range execs {
		history = append(history, sim.Execution{EventID: x.EventID, Tick: x.Tick})
	}
	hash, err := sim.HashCanonicalState(cfg, st, history)
	if err != nil {
		return err
	}
	if hash != sn.StateHash {
		return fmt.Errorf("snapshot at tick %d has been altered: expected %s, computed %s", tick, sn.StateHash, hash)
	}
	return nil
}

// ReplayTimeline deterministically reconstructs the state at targetTick from
// the committed state at fromTick using only persisted inputs. It does not
// modify any data.
func (s *Store) ReplayTimeline(ctx context.Context, timelineID string, fromTick, targetTick int64) (*sim.State, []sim.Execution, error) {
	cfg, err := s.LoadTimelineConfig(ctx, timelineID)
	if err != nil {
		return nil, nil, err
	}
	start, err := s.GetSnapshot(ctx, timelineID, fromTick)
	if err != nil {
		return nil, nil, err
	}
	st, err := decodeState(start.State)
	if err != nil {
		return nil, nil, err
	}
	events, err := s.PendingEvents(ctx, timelineID)
	if err != nil {
		return nil, nil, err
	}
	all, err := s.ListExecutions(ctx, timelineID, fromTick)
	if err != nil {
		return nil, nil, err
	}
	executed := map[string]map[int64]bool{}
	for _, x := range all {
		if executed[x.EventID] == nil {
			executed[x.EventID] = map[int64]bool{}
		}
		executed[x.EventID][x.Tick] = true
	}
	filtered := make([]sim.EventDefinition, 0, len(events))
	for _, ev := range events {
		if n := len(executed[ev.ID]); n > 0 {
			if ev.Trigger.Kind == sim.TriggerScheduled || (ev.Trigger.Kind == sim.TriggerConditional && ev.Trigger.Once) {
				continue
			}
		}
		filtered = append(filtered, ev)
	}
	final, execs, err := sim.Replay(fromTick, targetTick, cfg, st, filtered)
	if err != nil {
		return nil, nil, err
	}
	return final, execs, nil
}
