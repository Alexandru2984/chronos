package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (s *Store) ShareUniverse(ctx context.Context, universeID, userID uuid.UUID, permission string) error {
	if permission == "" { permission = "read" }
	_, err := s.pool.Exec(ctx, `INSERT INTO universe_shares (universe_id,user_id,permission) VALUES ($1,$2,$3)
		ON CONFLICT (universe_id,user_id) DO UPDATE SET permission=EXCLUDED.permission`, universeID, userID, permission)
	return err
}

func (s *Store) ListShares(ctx context.Context, universeID uuid.UUID) ([]map[string]any, error) {
	rows, err := s.pool.Query(ctx, `SELECT us.user_id, u.email, us.permission, us.created_at FROM universe_shares us JOIN users u ON u.id=us.user_id WHERE us.universe_id=$1`, universeID)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var userID uuid.UUID; var email, perm string; var created any
		if err := rows.Scan(&userID,&email,&perm,&created); err != nil { return nil, err }
		out = append(out, map[string]any{"userId":userID,"email":email,"permission":perm,"createdAt":created})
	}
	return out, rows.Err()
}

func (s *Store) UnshareUniverse(ctx context.Context, universeID, userID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM universe_shares WHERE universe_id=$1 AND user_id=$2`, universeID, userID)
	return err
}

func (s *Store) FindUserByEmail(ctx context.Context, email string) (User, error) {
	return s.GetUserByEmail(ctx, email)
}

func (s *Store) UpdateFactionsAndRelationships(ctx context.Context, universeID uuid.UUID, factions []FactionInput, relationships []struct{SourceKey string; TargetKey string; Score int; Status string}) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil { return err }
	defer tx.Rollback(ctx)
	// replace factions
	if _, err := tx.Exec(ctx, `DELETE FROM relationships WHERE universe_id=$1`, universeID); err != nil { return err }
	if _, err := tx.Exec(ctx, `DELETE FROM factions WHERE universe_id=$1`, universeID); err != nil { return err }
	keyToID := map[string]uuid.UUID{}
	for _, f := range factions {
		var id uuid.UUID
		err := tx.QueryRow(ctx, `INSERT INTO factions (universe_id,key,name,description,population,food,energy,materials,technology,stability)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`, universeID, f.Key, f.Name, f.Description, f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability).Scan(&id)
		if err != nil { return err }
		keyToID[f.Key] = id
	}
	for _, r := range relationships {
		sid, okS := keyToID[r.SourceKey]; tid, okT := keyToID[r.TargetKey]
		if !okS || !okT { return errors.New("relationship references unknown faction key") }
		if _, err := tx.Exec(ctx, `INSERT INTO relationships (universe_id,source_faction_id,target_faction_id,score,status) VALUES ($1,$2,$3,$4,$5)`, universeID, sid, tid, r.Score, r.Status); err != nil { return err }
	}
	return tx.Commit(ctx)
}

func (s *Store) ListRelationships(ctx context.Context, universeID uuid.UUID) ([]map[string]any, error) {
	rows, err := s.pool.Query(ctx, `SELECT r.id, sf.key, tf.key, r.score, r.status FROM relationships r JOIN factions sf ON sf.id=r.source_faction_id JOIN factions tf ON tf.id=r.target_faction_id WHERE r.universe_id=$1 ORDER BY sf.key, tf.key`, universeID)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id uuid.UUID; var source, target, status string; var score int
		if err := rows.Scan(&id,&source,&target,&score,&status); err != nil { return nil, err }
		out = append(out, map[string]any{"id":id,"sourceKey":source,"targetKey":target,"score":score,"status":status})
	}
	return out, rows.Err()
}

func (s *Store) DuplicateUniverse(ctx context.Context, srcID, ownerID uuid.UUID, newName string) (Universe, Timeline, error) {
	src, err := s.GetUniverse(ctx, srcID)
	if err != nil { return Universe{}, Timeline{}, err }
	src.Config = ensureJSON(src.Config)
	u, err := s.CreateUniverse(ctx, Universe{OwnerID: ownerID, Name: newName, Description: src.Description, Seed: src.Seed, Config: src.Config})
	if err != nil { return Universe{}, Timeline{}, err }
	factions, err := s.ListFactions(ctx, srcID)
	if err != nil { return Universe{}, Timeline{}, err }
	var inputs []FactionInput
	for _, f := range factions { inputs = append(inputs, FactionInput{Key:f.Key,Name:f.Name,Description:f.Description,Population:f.Population,Food:f.Food,Energy:f.Energy,Materials:f.Materials,Technology:f.Technology,Stability:f.Stability}) }
	if err := s.ReplaceFactions(ctx, u.ID, inputs); err != nil { return Universe{}, Timeline{}, err }
	// copy root timeline only
	timelines, err := s.ListTimelinesByUniverse(ctx, srcID)
	if err != nil { return Universe{}, Timeline{}, err }
	var root *Timeline
	for i := range timelines { if timelines[i].ParentTimelineID == nil { root = &timelines[i]; break } }
	if root == nil && len(timelines) > 0 { root = &timelines[0] }
	var newRoot Timeline
	if root != nil {
		newRoot, err = s.CreateTimeline(ctx, Timeline{UniverseID: u.ID, Name: root.Name, Description: root.Description, CurrentTick: root.CurrentTick, Status: root.Status, Config: ensureJSON(root.Config)})
		if err != nil { return Universe{}, Timeline{}, err }
		// copy snapshots and events
		snaps, err := s.ListSnapshots(ctx, root.ID, nil, nil, 5000)
		if err != nil { return Universe{}, Timeline{}, err }
		for _, snap := range snaps {
			_, err = s.pool.Exec(ctx, `INSERT INTO snapshots (timeline_id,tick,state,state_hash) VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`, newRoot.ID, snap.Tick, snap.State, snap.StateHash)
			if err != nil { return Universe{}, Timeline{}, err }
		}
		events, err := s.ListEvents(ctx, root.ID)
		if err != nil { return Universe{}, Timeline{}, err }
		for _, e := range events {
			_, err = s.pool.Exec(ctx, `INSERT INTO events (timeline_id,key,name,description,kind,trigger,effect,status,scheduled_tick,executed_tick) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
				newRoot.ID,e.Key,e.Name,e.Description,e.Kind,ensureJSON(e.Trigger),ensureJSON(e.Effect),e.Status,e.ScheduledTick,e.ExecutedTick)
			if err != nil { return Universe{}, Timeline{}, err }
		}
	} else {
		newRoot, err = s.CreateTimeline(ctx, Timeline{UniverseID: u.ID, Name:"Root Timeline", CurrentTick:0, Status:"active", Config: json.RawMessage(`{}`)})
		if err != nil { return Universe{}, Timeline{}, err }
	}
	return u, newRoot, nil
}

func ensureJSON(b []byte) []byte { if len(b)==0 { return []byte(`{}`) }; return b }

func (s *Store) GetTimelineUniverseOwner(ctx context.Context, timelineID uuid.UUID) (uuid.UUID, uuid.UUID, error) {
	var universeID, ownerID uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT t.universe_id, u.owner_id FROM timelines t JOIN universes u ON u.id=t.universe_id WHERE t.id=$1`, timelineID).Scan(&universeID, &ownerID)
	if errors.Is(err, pgx.ErrNoRows) { return uuid.Nil, uuid.Nil, ErrNotFound }
	return universeID, ownerID, err
}
