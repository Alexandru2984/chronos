package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chronos/chronos/internal/models"
)

type Store struct {
	Pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store { return &Store{Pool: pool} }

func (s *Store) DB() *pgxpool.Pool { return s.Pool }

// Users
func (s *Store) CreateUser(ctx context.Context, email, hash, name string) (*models.User, error) {
	u := &models.User{ID: uuid.New().String(), Email: email, PasswordHash: hash, DisplayName: name, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	_, err := s.Pool.Exec(ctx, `INSERT INTO users(id,email,password_hash,display_name,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6)`,
		u.ID, u.Email, u.PasswordHash, u.DisplayName, u.CreatedAt, u.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (*models.User, error) {
	u := &models.User{}
	err := s.Pool.QueryRow(ctx, `SELECT id,email,password_hash,display_name,created_at,updated_at FROM users WHERE email=$1`, email).
		Scan(&u.ID, &u.Email, &u.PasswordHash, &u.DisplayName, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Store) GetUserByID(ctx context.Context, id string) (*models.User, error) {
	u := &models.User{}
	err := s.Pool.QueryRow(ctx, `SELECT id,email,password_hash,display_name,created_at,updated_at FROM users WHERE id=$1`, id).
		Scan(&u.ID, &u.Email, &u.PasswordHash, &u.DisplayName, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return u, nil
}

// Sessions
func (s *Store) CreateSession(ctx context.Context, userID string, tokenHash string, expires time.Time) (*models.Session, error) {
	sess := &models.Session{ID: uuid.New().String(), UserID: userID, TokenHash: tokenHash, ExpiresAt: expires, CreatedAt: time.Now()}
	_, err := s.Pool.Exec(ctx, `INSERT INTO sessions(id,user_id,token_hash,expires_at,created_at) VALUES($1,$2,$3,$4,$5)`,
		sess.ID, sess.UserID, sess.TokenHash, sess.ExpiresAt, sess.CreatedAt)
	if err != nil {
		return nil, err
	}
	return sess, nil
}

func (s *Store) GetSessionByTokenHash(ctx context.Context, hash string) (*models.Session, error) {
	sess := &models.Session{}
	err := s.Pool.QueryRow(ctx, `SELECT id,user_id,token_hash,expires_at,created_at FROM sessions WHERE token_hash=$1`, hash).
		Scan(&sess.ID, &sess.UserID, &sess.TokenHash, &sess.ExpiresAt, &sess.CreatedAt)
	if err != nil {
		return nil, err
	}
	return sess, nil
}

func (s *Store) DeleteSession(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM sessions WHERE id=$1`, id)
	return err
}

func (s *Store) DeleteSessionsByUser(ctx context.Context, userID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM sessions WHERE user_id=$1`, userID)
	return err
}

// Universes
func (s *Store) CreateUniverse(ctx context.Context, u *models.Universe) error {
	if u.ID == "" {
		u.ID = uuid.New().String()
	}
	now := time.Now()
	u.CreatedAt = now
	u.UpdatedAt = now
	if u.SchemaVersion == 0 {
		u.SchemaVersion = 1
	}
	rules, _ := json.Marshal(u.InitialRules)
	if u.InitialRules == nil {
		rules = []byte("{}")
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO universes(id,owner_id,name,description,seed,schema_version,initial_rules,archived,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		u.ID, u.OwnerID, u.Name, u.Description, u.Seed, u.SchemaVersion, rules, u.Archived, u.CreatedAt, u.UpdatedAt)
	return err
}

func (s *Store) GetUniverse(ctx context.Context, id string) (*models.Universe, error) {
	u := &models.Universe{}
	var rules []byte
	err := s.Pool.QueryRow(ctx, `SELECT id,owner_id,name,description,seed,schema_version,initial_rules,archived,created_at,updated_at FROM universes WHERE id=$1`, id).
		Scan(&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &rules, &u.Archived, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if len(rules) > 0 {
		json.Unmarshal(rules, &u.InitialRules)
	}
	if u.InitialRules == nil {
		u.InitialRules = map[string]any{}
	}
	return u, nil
}

func (s *Store) ListUniversesByOwner(ctx context.Context, ownerID string) ([]*models.Universe, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,owner_id,name,description,seed,schema_version,initial_rules,archived,created_at,updated_at FROM universes WHERE owner_id=$1 ORDER BY created_at DESC`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.Universe
	for rows.Next() {
		u := &models.Universe{}
		var rules []byte
		if err := rows.Scan(&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &rules, &u.Archived, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, err
		}
		if len(rules) > 0 {
			json.Unmarshal(rules, &u.InitialRules)
		}
		if u.InitialRules == nil {
			u.InitialRules = map[string]any{}
		}
		out = append(out, u)
	}
	return out, nil
}

func (s *Store) ListSharedUniverses(ctx context.Context, userID string) ([]*models.Universe, error) {
	rows, err := s.Pool.Query(ctx, `SELECT u.id,u.owner_id,u.name,u.description,u.seed,u.schema_version,u.initial_rules,u.archived,u.created_at,u.updated_at FROM universes u JOIN shares sh ON sh.universe_id=u.id WHERE sh.user_id=$1 ORDER BY u.created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.Universe
	for rows.Next() {
		u := &models.Universe{}
		var rules []byte
		if err := rows.Scan(&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &rules, &u.Archived, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, err
		}
		if len(rules) > 0 {
			json.Unmarshal(rules, &u.InitialRules)
		}
		if u.InitialRules == nil {
			u.InitialRules = map[string]any{}
		}
		out = append(out, u)
	}
	return out, nil
}

func (s *Store) UpdateUniverse(ctx context.Context, u *models.Universe) error {
	u.UpdatedAt = time.Now()
	rules, _ := json.Marshal(u.InitialRules)
	if u.InitialRules == nil {
		rules = []byte("{}")
	}
	_, err := s.Pool.Exec(ctx, `UPDATE universes SET name=$1,description=$2,seed=$3,schema_version=$4,initial_rules=$5,archived=$6,updated_at=$7 WHERE id=$8`,
		u.Name, u.Description, u.Seed, u.SchemaVersion, rules, u.Archived, u.UpdatedAt, u.ID)
	return err
}

func (s *Store) DeleteUniverse(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM universes WHERE id=$1`, id)
	return err
}

func (s *Store) DuplicateUniverse(ctx context.Context, srcID, newOwnerID string) (*models.Universe, error) {
	src, err := s.GetUniverse(ctx, srcID)
	if err != nil {
		return nil, err
	}
	// factions & relationships
	factions, _ := s.ListFactions(ctx, srcID)
	rels, _ := s.ListRelationships(ctx, srcID)
	newU := &models.Universe{
		OwnerID: newOwnerID, Name: src.Name + " (copy)", Description: src.Description,
		Seed: src.Seed, SchemaVersion: src.SchemaVersion, InitialRules: src.InitialRules, Archived: false,
	}
	if err := s.CreateUniverse(ctx, newU); err != nil {
		return nil, err
	}
	// map old faction id -> new
	idmap := map[string]string{}
	for _, f := range factions {
		nf := *f
		nf.ID = uuid.New().String()
		nf.UniverseID = newU.ID
		idmap[f.ID] = nf.ID
		if err := s.CreateFaction(ctx, &nf); err != nil {
			return nil, err
		}
	}
	for _, r := range rels {
		nr := *r
		nr.ID = uuid.New().String()
		nr.UniverseID = newU.ID
		nr.SourceFactionID = idmap[r.SourceFactionID]
		nr.TargetFactionID = idmap[r.TargetFactionID]
		if err := s.CreateRelationship(ctx, &nr); err != nil {
			return nil, err
		}
	}
	return newU, nil
}

// Factions
func (s *Store) CreateFaction(ctx context.Context, f *models.Faction) error {
	if f.ID == "" {
		f.ID = uuid.New().String()
	}
	now := time.Now()
	f.CreatedAt = now
	f.UpdatedAt = now
	pm, _ := json.Marshal(f.ProdModifiers)
	if f.ProdModifiers == nil {
		pm = []byte("{}")
	}
	cm, _ := json.Marshal(f.ConsModifiers)
	if f.ConsModifiers == nil {
		cm = []byte("{}")
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO factions(id,universe_id,name,description,population,food,energy,materials,technology,stability,prod_modifiers,cons_modifiers,sort_order,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		f.ID, f.UniverseID, f.Name, f.Description, f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability, pm, cm, f.SortOrder, now, now)
	return err
}

func (s *Store) GetFaction(ctx context.Context, id string) (*models.Faction, error) {
	f := &models.Faction{}
	var pm, cm []byte
	err := s.Pool.QueryRow(ctx, `SELECT id,universe_id,name,description,population,food,energy,materials,technology,stability,prod_modifiers,cons_modifiers,sort_order,created_at,updated_at FROM factions WHERE id=$1`, id).
		Scan(&f.ID, &f.UniverseID, &f.Name, &f.Description, &f.Population, &f.Food, &f.Energy, &f.Materials, &f.Technology, &f.Stability, &pm, &cm, &f.SortOrder, &f.CreatedAt, &f.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if len(pm) > 0 {
		json.Unmarshal(pm, &f.ProdModifiers)
	}
	if len(cm) > 0 {
		json.Unmarshal(cm, &f.ConsModifiers)
	}
	if f.ProdModifiers == nil {
		f.ProdModifiers = map[string]any{}
	}
	if f.ConsModifiers == nil {
		f.ConsModifiers = map[string]any{}
	}
	return f, nil
}

func (s *Store) ListFactions(ctx context.Context, universeID string) ([]*models.Faction, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,universe_id,name,description,population,food,energy,materials,technology,stability,prod_modifiers,cons_modifiers,sort_order,created_at,updated_at FROM factions WHERE universe_id=$1 ORDER BY sort_order, id`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.Faction
	for rows.Next() {
		f := &models.Faction{}
		var pm, cm []byte
		if err := rows.Scan(&f.ID, &f.UniverseID, &f.Name, &f.Description, &f.Population, &f.Food, &f.Energy, &f.Materials, &f.Technology, &f.Stability, &pm, &cm, &f.SortOrder, &f.CreatedAt, &f.UpdatedAt); err != nil {
			return nil, err
		}
		if len(pm) > 0 {
			json.Unmarshal(pm, &f.ProdModifiers)
		}
		if len(cm) > 0 {
			json.Unmarshal(cm, &f.ConsModifiers)
		}
		if f.ProdModifiers == nil {
			f.ProdModifiers = map[string]any{}
		}
		if f.ConsModifiers == nil {
			f.ConsModifiers = map[string]any{}
		}
		out = append(out, f)
	}
	return out, nil
}

func (s *Store) UpdateFaction(ctx context.Context, f *models.Faction) error {
	f.UpdatedAt = time.Now()
	pm, _ := json.Marshal(f.ProdModifiers)
	if f.ProdModifiers == nil {
		pm = []byte("{}")
	}
	cm, _ := json.Marshal(f.ConsModifiers)
	if f.ConsModifiers == nil {
		cm = []byte("{}")
	}
	_, err := s.Pool.Exec(ctx, `UPDATE factions SET name=$1,description=$2,population=$3,food=$4,energy=$5,materials=$6,technology=$7,stability=$8,prod_modifiers=$9,cons_modifiers=$10,sort_order=$11,updated_at=$12 WHERE id=$13`,
		f.Name, f.Description, f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability, pm, cm, f.SortOrder, f.UpdatedAt, f.ID)
	return err
}

func (s *Store) DeleteFaction(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM factions WHERE id=$1`, id)
	return err
}

// Relationships
func (s *Store) CreateRelationship(ctx context.Context, r *models.Relationship) error {
	if r.ID == "" {
		r.ID = uuid.New().String()
	}
	now := time.Now()
	r.CreatedAt = now
	r.UpdatedAt = now
	_, err := s.Pool.Exec(ctx, `INSERT INTO relationships(id,universe_id,source_faction_id,target_faction_id,score,status,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`,
		r.ID, r.UniverseID, r.SourceFactionID, r.TargetFactionID, r.Score, r.Status, now, now)
	return err
}

func (s *Store) ListRelationships(ctx context.Context, universeID string) ([]*models.Relationship, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,universe_id,source_faction_id,target_faction_id,score,status,created_at,updated_at FROM relationships WHERE universe_id=$1 ORDER BY id`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.Relationship
	for rows.Next() {
		r := &models.Relationship{}
		if err := rows.Scan(&r.ID, &r.UniverseID, &r.SourceFactionID, &r.TargetFactionID, &r.Score, &r.Status, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func (s *Store) UpdateRelationship(ctx context.Context, r *models.Relationship) error {
	r.UpdatedAt = time.Now()
	_, err := s.Pool.Exec(ctx, `UPDATE relationships SET score=$1,status=$2,updated_at=$3 WHERE id=$4`, r.Score, r.Status, r.UpdatedAt, r.ID)
	return err
}

func (s *Store) DeleteRelationship(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM relationships WHERE id=$1`, id)
	return err
}

// Timelines
func (s *Store) CreateTimeline(ctx context.Context, t *models.Timeline) error {
	if t.ID == "" {
		t.ID = uuid.New().String()
	}
	now := time.Now()
	t.CreatedAt = now
	t.UpdatedAt = now
	if t.CurrentTick == 0 && t.ForkTick == 0 {
	}
	rules, _ := json.Marshal(t.Rules)
	if t.Rules == nil {
		rules = []byte("{}")
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO timelines(id,universe_id,parent_id,fork_tick,name,description,current_tick,rules,status,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		t.ID, t.UniverseID, t.ParentID, t.ForkTick, t.Name, t.Description, t.CurrentTick, rules, t.Status, now, now)
	return err
}

func (s *Store) GetTimeline(ctx context.Context, id string) (*models.Timeline, error) {
	t := &models.Timeline{}
	var rules []byte
	var parent *string
	err := s.Pool.QueryRow(ctx, `SELECT id,universe_id,parent_id,fork_tick,name,description,current_tick,rules,status,created_at,updated_at FROM timelines WHERE id=$1`, id).
		Scan(&t.ID, &t.UniverseID, &parent, &t.ForkTick, &t.Name, &t.Description, &t.CurrentTick, &rules, &t.Status, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, err
	}
	t.ParentID = parent
	if len(rules) > 0 {
		json.Unmarshal(rules, &t.Rules)
	}
	if t.Rules == nil {
		t.Rules = map[string]any{}
	}
	return t, nil
}

func (s *Store) ListTimelines(ctx context.Context, universeID string) ([]*models.Timeline, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,universe_id,parent_id,fork_tick,name,description,current_tick,rules,status,created_at,updated_at FROM timelines WHERE universe_id=$1 ORDER BY created_at`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.Timeline
	for rows.Next() {
		t := &models.Timeline{}
		var rules []byte
		var parent *string
		if err := rows.Scan(&t.ID, &t.UniverseID, &parent, &t.ForkTick, &t.Name, &t.Description, &t.CurrentTick, &rules, &t.Status, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		t.ParentID = parent
		if len(rules) > 0 {
			json.Unmarshal(rules, &t.Rules)
		}
		if t.Rules == nil {
			t.Rules = map[string]any{}
		}
		out = append(out, t)
	}
	return out, nil
}

func (s *Store) UpdateTimeline(ctx context.Context, t *models.Timeline) error {
	t.UpdatedAt = time.Now()
	rules, _ := json.Marshal(t.Rules)
	if t.Rules == nil {
		rules = []byte("{}")
	}
	_, err := s.Pool.Exec(ctx, `UPDATE timelines SET name=$1,description=$2,current_tick=$3,rules=$4,status=$5,updated_at=$6 WHERE id=$7`,
		t.Name, t.Description, t.CurrentTick, rules, t.Status, t.UpdatedAt, t.ID)
	return err
}

func (s *Store) DeleteTimeline(ctx context.Context, id string) error {
	// prevent deleting root? handled in service
	_, err := s.Pool.Exec(ctx, `DELETE FROM timelines WHERE id=$1`, id)
	return err
}

// Events
func (s *Store) CreateEvent(ctx context.Context, e *models.Event) error {
	if e.ID == "" {
		e.ID = uuid.New().String()
	}
	now := time.Now()
	e.CreatedAt = now
	e.UpdatedAt = now
	tc, _ := json.Marshal(e.TriggerConfig)
	if e.TriggerConfig == nil {
		tc = []byte("{}")
	}
	ec, _ := json.Marshal(e.EffectConfig)
	if e.EffectConfig == nil {
		ec = []byte("{}")
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO events(id,timeline_id,name,description,trigger_type,trigger_config,effect_config,one_time,executed,execution_tick,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		e.ID, e.TimelineID, e.Name, e.Description, e.TriggerType, tc, ec, e.OneTime, e.Executed, e.ExecutionTick, now, now)
	return err
}

func (s *Store) ListEvents(ctx context.Context, timelineID string) ([]*models.Event, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,timeline_id,name,description,trigger_type,trigger_config,effect_config,one_time,executed,execution_tick,created_at,updated_at FROM events WHERE timeline_id=$1 ORDER BY id`, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.Event
	for rows.Next() {
		e := &models.Event{}
		var tc, ec []byte
		if err := rows.Scan(&e.ID, &e.TimelineID, &e.Name, &e.Description, &e.TriggerType, &tc, &ec, &e.OneTime, &e.Executed, &e.ExecutionTick, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return nil, err
		}
		if len(tc) > 0 {
			json.Unmarshal(tc, &e.TriggerConfig)
		}
		if len(ec) > 0 {
			json.Unmarshal(ec, &e.EffectConfig)
		}
		if e.TriggerConfig == nil {
			e.TriggerConfig = map[string]any{}
		}
		if e.EffectConfig == nil {
			e.EffectConfig = map[string]any{}
		}
		out = append(out, e)
	}
	return out, nil
}

func (s *Store) GetEvent(ctx context.Context, id string) (*models.Event, error) {
	e := &models.Event{}
	var tc, ec []byte
	err := s.Pool.QueryRow(ctx, `SELECT id,timeline_id,name,description,trigger_type,trigger_config,effect_config,one_time,executed,execution_tick,created_at,updated_at FROM events WHERE id=$1`, id).
		Scan(&e.ID, &e.TimelineID, &e.Name, &e.Description, &e.TriggerType, &tc, &ec, &e.OneTime, &e.Executed, &e.ExecutionTick, &e.CreatedAt, &e.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if len(tc) > 0 {
		json.Unmarshal(tc, &e.TriggerConfig)
	}
	if len(ec) > 0 {
		json.Unmarshal(ec, &e.EffectConfig)
	}
	if e.TriggerConfig == nil {
		e.TriggerConfig = map[string]any{}
	}
	if e.EffectConfig == nil {
		e.EffectConfig = map[string]any{}
	}
	return e, nil
}

func (s *Store) UpdateEvent(ctx context.Context, e *models.Event) error {
	e.UpdatedAt = time.Now()
	tc, _ := json.Marshal(e.TriggerConfig)
	ec, _ := json.Marshal(e.EffectConfig)
	_, err := s.Pool.Exec(ctx, `UPDATE events SET name=$1,description=$2,trigger_type=$3,trigger_config=$4,effect_config=$5,one_time=$6,executed=$7,execution_tick=$8,updated_at=$9 WHERE id=$10`,
		e.Name, e.Description, e.TriggerType, tc, ec, e.OneTime, e.Executed, e.ExecutionTick, e.UpdatedAt, e.ID)
	return err
}

func (s *Store) DeleteEvent(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM events WHERE id=$1`, id)
	return err
}

func (s *Store) RecordEventExecution(ctx context.Context, eventID, timelineID string, tick int, result map[string]any) error {
	id := uuid.New().String()
	r, _ := json.Marshal(result)
	if result == nil {
		r = []byte("{}")
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO event_executions(id,event_id,timeline_id,tick,result,executed_at) VALUES($1,$2,$3,$4,$5,NOW()) ON CONFLICT (event_id,timeline_id,tick) DO NOTHING`,
		id, eventID, timelineID, tick, r)
	return err
}

// Snapshots
func (s *Store) CreateSnapshot(ctx context.Context, snap *models.Snapshot) error {
	if snap.ID == "" {
		snap.ID = uuid.New().String()
	}
	snap.CreatedAt = time.Now()
	st, _ := json.Marshal(snap.State)
	if snap.State == nil {
		st = []byte("{}")
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO snapshots(id,timeline_id,tick,state,state_hash,created_at) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT (timeline_id,tick) DO UPDATE SET state=$4,state_hash=$5`,
		snap.ID, snap.TimelineID, snap.Tick, st, snap.StateHash, snap.CreatedAt)
	return err
}

func (s *Store) GetSnapshot(ctx context.Context, timelineID string, tick int) (*models.Snapshot, error) {
	snap := &models.Snapshot{}
	var st []byte
	err := s.Pool.QueryRow(ctx, `SELECT id,timeline_id,tick,state,state_hash,created_at FROM snapshots WHERE timeline_id=$1 AND tick=$2`, timelineID, tick).
		Scan(&snap.ID, &snap.TimelineID, &snap.Tick, &st, &snap.StateHash, &snap.CreatedAt)
	if err != nil {
		return nil, err
	}
	if len(st) > 0 {
		json.Unmarshal(st, &snap.State)
	}
	if snap.State == nil {
		snap.State = map[string]any{}
	}
	return snap, nil
}

func (s *Store) ListSnapshots(ctx context.Context, timelineID string) ([]*models.Snapshot, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,timeline_id,tick,state,state_hash,created_at FROM snapshots WHERE timeline_id=$1 ORDER BY tick`, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.Snapshot
	for rows.Next() {
		snap := &models.Snapshot{}
		var st []byte
		if err := rows.Scan(&snap.ID, &snap.TimelineID, &snap.Tick, &st, &snap.StateHash, &snap.CreatedAt); err != nil {
			return nil, err
		}
		if len(st) > 0 {
			json.Unmarshal(st, &snap.State)
		}
		if snap.State == nil {
			snap.State = map[string]any{}
		}
		out = append(out, snap)
	}
	return out, nil
}

func (s *Store) GetLatestSnapshot(ctx context.Context, timelineID string) (*models.Snapshot, error) {
	snap := &models.Snapshot{}
	var st []byte
	err := s.Pool.QueryRow(ctx, `SELECT id,timeline_id,tick,state,state_hash,created_at FROM snapshots WHERE timeline_id=$1 ORDER BY tick DESC LIMIT 1`, timelineID).
		Scan(&snap.ID, &snap.TimelineID, &snap.Tick, &st, &snap.StateHash, &snap.CreatedAt)
	if err != nil {
		return nil, err
	}
	if len(st) > 0 {
		json.Unmarshal(st, &snap.State)
	}
	if snap.State == nil {
		snap.State = map[string]any{}
	}
	return snap, nil
}

// Jobs
func (s *Store) CreateJob(ctx context.Context, j *models.Job) error {
	if j.ID == "" {
		j.ID = uuid.New().String()
	}
	now := time.Now()
	j.CreatedAt = now
	j.UpdatedAt = now
	_, err := s.Pool.Exec(ctx, `INSERT INTO jobs(id,timeline_id,status,start_tick,target_ticks,current_tick,error,cancelled,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		j.ID, j.TimelineID, j.Status, j.StartTick, j.TargetTicks, j.CurrentTick, j.Error, j.Cancelled, now, now)
	return err
}

func (s *Store) GetJob(ctx context.Context, id string) (*models.Job, error) {
	j := &models.Job{}
	err := s.Pool.QueryRow(ctx, `SELECT id,timeline_id,status,start_tick,target_ticks,current_tick,error,cancelled,created_at,updated_at FROM jobs WHERE id=$1`, id).
		Scan(&j.ID, &j.TimelineID, &j.Status, &j.StartTick, &j.TargetTicks, &j.CurrentTick, &j.Error, &j.Cancelled, &j.CreatedAt, &j.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return j, nil
}

func (s *Store) UpdateJob(ctx context.Context, j *models.Job) error {
	j.UpdatedAt = time.Now()
	_, err := s.Pool.Exec(ctx, `UPDATE jobs SET status=$1,current_tick=$2,error=$3,cancelled=$4,updated_at=$5 WHERE id=$6`,
		j.Status, j.CurrentTick, j.Error, j.Cancelled, j.UpdatedAt, j.ID)
	return err
}

func (s *Store) HasActiveJob(ctx context.Context, timelineID string) (bool, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM jobs WHERE timeline_id=$1 AND status IN ('pending','running')`, timelineID).Scan(&n)
	return n > 0, err
}

// Shares
func (s *Store) CreateShare(ctx context.Context, sh *models.Share) error {
	if sh.ID == "" {
		sh.ID = uuid.New().String()
	}
	sh.CreatedAt = time.Now()
	_, err := s.Pool.Exec(ctx, `INSERT INTO shares(id,universe_id,user_id,permission,created_at) VALUES($1,$2,$3,$4,$5) ON CONFLICT (universe_id,user_id) DO UPDATE SET permission=$4`,
		sh.ID, sh.UniverseID, sh.UserID, sh.Permission, sh.CreatedAt)
	return err
}

func (s *Store) ListShares(ctx context.Context, universeID string) ([]*models.Share, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,universe_id,user_id,permission,created_at FROM shares WHERE universe_id=$1`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*models.Share
	for rows.Next() {
		sh := &models.Share{}
		if err := rows.Scan(&sh.ID, &sh.UniverseID, &sh.UserID, &sh.Permission, &sh.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, sh)
	}
	return out, nil
}

func (s *Store) CanAccessUniverse(ctx context.Context, userID, universeID string) (bool, string, error) {
	u, err := s.GetUniverse(ctx, universeID)
	if err != nil {
		return false, "", err
	}
	if u.OwnerID == userID {
		return true, "owner", nil
	}
	shares, _ := s.ListShares(ctx, universeID)
	for _, sh := range shares {
		if sh.UserID == userID {
			return true, sh.Permission, nil
		}
	}
	return false, "", nil
}

// helpers
func (s *Store) Tx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}

var _ = fmt.Sprintf
