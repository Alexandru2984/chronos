package store

import (
	"context"
	"encoding/json"

	"chronos/backend/internal/compare"
)

// LoadComparisonData reads committed snapshot and event histories for timelines.
func (s *Store) LoadComparisonData(ctx context.Context, ids []string) ([]compare.TimelineData, error) {
	out := make([]compare.TimelineData, 0, len(ids))
	for _, id := range ids {
		var tl compare.TimelineData
		err := s.pool.QueryRow(ctx, `SELECT id, name, current_tick FROM timelines WHERE id = $1`, id).
			Scan(&tl.ID, &tl.Name, &tl.CurrentTick)
		if err != nil {
			return nil, mapErr(err)
		}
		tl.Snapshots = []compare.StatePoint{}
		rows, err := s.pool.Query(ctx,
			`SELECT tick, state_hash, state FROM snapshots WHERE timeline_id = $1 ORDER BY tick ASC LIMIT 1000`, id)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var sp compare.StatePoint
			var stateJSON []byte
			if err := rows.Scan(&sp.Tick, &sp.StateHash, &stateJSON); err != nil {
				rows.Close()
				return nil, err
			}
			if err := json.Unmarshal(stateJSON, &sp.State); err != nil {
				rows.Close()
				return nil, err
			}
			tl.Snapshots = append(tl.Snapshots, sp)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		ee, err := s.ListEventExecutions(ctx, id, 1000)
		if err != nil {
			return nil, err
		}
		tl.Events = make([]compare.EventRecord, 0, len(ee))
		for _, e := range ee {
			tl.Events = append(tl.Events, compare.EventRecord{
				EventID: e.EventID, EventName: e.EventName, Tick: e.Tick, Source: e.Source,
			})
		}
		out = append(out, tl)
	}
	return out, nil
}
