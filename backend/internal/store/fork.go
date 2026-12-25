package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
)

type ForkResult struct {
	Timeline Timeline
	Snapshot Snapshot
}

func (s *Store) ForkTimeline(ctx context.Context, universeID, parentTimelineID string, forkTick int64, name, description string, seed int64, rules json.RawMessage) (ForkResult, error) {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil { return ForkResult{}, err }
	defer func() { _ = tx.Rollback(ctx) }()

	// ensure parent exists and belongs to universe
	var parentUniverse string
	var parentCurrent int64
	if err := tx.QueryRow(ctx, `SELECT universe_id, current_tick FROM timelines WHERE id=$1`, parentTimelineID).Scan(&parentUniverse, &parentCurrent); err != nil {
		if isNoRows(err) { return ForkResult{}, ErrNotFound }
		return ForkResult{}, err
	}
	if parentUniverse != universeID {
		return ForkResult{}, fmt.Errorf("parent timeline does not belong to universe: %w", ErrConflict)
	}
	if forkTick < 0 || forkTick > parentCurrent {
		return ForkResult{}, fmt.Errorf("invalid fork tick: %w", ErrConflict)
	}

	// get snapshot at fork tick
	var snap Snapshot
	err = tx.QueryRow(ctx, `SELECT id,timeline_id,tick,state,state_hash,created_at FROM snapshots WHERE timeline_id=$1 AND tick=$2`, parentTimelineID, forkTick).
		Scan(&snap.ID,&snap.TimelineID,&snap.Tick,&snap.State,&snap.StateHash,&snap.CreatedAt)
	if err != nil {
		if isNoRows(err) { return ForkResult{}, fmt.Errorf("snapshot at fork tick not found: %w", ErrNotFound) }
		return ForkResult{}, err
	}

	var t Timeline
	err = tx.QueryRow(ctx,
		`INSERT INTO timelines (universe_id,parent_timeline_id,fork_tick,name,description,current_tick,status,seed,rules)
		 VALUES ($1,$2,$3,$4,$5,$6,'active',$7,$8)
		 RETURNING id,universe_id,parent_timeline_id,fork_tick,name,description,current_tick,status,seed,rules,created_at,updated_at`,
		universeID, &parentTimelineID, forkTick, name, description, forkTick, seed, rules,
	).Scan(&t.ID,&t.UniverseID,&t.ParentTimelineID,&t.ForkTick,&t.Name,&t.Description,&t.CurrentTick,&t.Status,&t.Seed,&t.Rules,&t.CreatedAt,&t.UpdatedAt)
	if err != nil { return ForkResult{}, err }

	// copy snapshot
	var newSnap Snapshot
	err = tx.QueryRow(ctx,
		`INSERT INTO snapshots (timeline_id,tick,state,state_hash) VALUES ($1,$2,$3,$4)
		 RETURNING id,timeline_id,tick,state,state_hash,created_at`,
		t.ID, snap.Tick, snap.State, snap.StateHash,
	).Scan(&newSnap.ID,&newSnap.TimelineID,&newSnap.Tick,&newSnap.State,&newSnap.StateHash,&newSnap.CreatedAt)
	if err != nil { return ForkResult{}, err }

	// copy events
	_, err = tx.Exec(ctx,
		`INSERT INTO events (timeline_id,name,description,kind,trigger_tick,condition,effects,status,priority,one_time,executed_at_tick,created_at)
		 SELECT $2,name,description,kind,trigger_tick,condition,effects,
		        CASE WHEN status='executed' AND executed_at_tick IS NOT NULL AND executed_at_tick <= $3 THEN 'executed' ELSE 'pending' END,
		        priority,one_time,
		        CASE WHEN status='executed' AND executed_at_tick IS NOT NULL AND executed_at_tick <= $3 THEN executed_at_tick ELSE NULL END,
		        created_at
		 FROM events WHERE timeline_id=$1`, parentTimelineID, t.ID, forkTick)
	if err != nil { return ForkResult{}, err }

	if err := tx.Commit(ctx); err != nil { return ForkResult{}, err }
	return ForkResult{Timeline: t, Snapshot: newSnap}, nil
}
