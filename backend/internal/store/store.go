package store

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"chronos/internal/sim"
)

type Store struct {
	Pool *pgxpool.Pool
}

func New(ctx context.Context, dsn string) (*Store, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	for i := 0; i < 30; i++ {
		if err := pool.Ping(ctx); err == nil {
			break
		}
		if i == 29 {
			return nil, fmt.Errorf("database not reachable: %w", err)
		}
		time.Sleep(2 * time.Second)
	}
	return &Store{Pool: pool}, nil
}

// MigrationsFS is not used directly; migrations are embedded in this package
// via the migrations directory copied at build time (see Migrate).
func (s *Store) Migrate(ctx context.Context, files map[string]string) error {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	var applied []string
	_, err := s.Pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (name TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`)
	if err != nil {
		return err
	}
	for _, name := range names {
		var exists bool
		err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE name=$1)`, name).Scan(&exists)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		tx, err := s.Pool.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, files[name]); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("migration %s: %w", name, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations(name) VALUES($1)`, name); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
		applied = append(applied, name)
	}
	return nil
}

// --- Domain structs ---

type User struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	CreatedAt   string `json:"created_at,omitempty"`
}

type Universe struct {
	ID            string `json:"id"`
	OwnerID       string `json:"owner_id"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	Seed          int64  `json:"seed"`
	SchemaVersion int    `json:"schema_version"`
	Archived      bool   `json:"archived"`
	Role          string `json:"role,omitempty"` // owner | reader
	CreatedAt     string `json:"created_at,omitempty"`
	UpdatedAt     string `json:"updated_at,omitempty"`
}

type Faction struct {
	ID                     string `json:"id"`
	UniverseID             string `json:"universe_id,omitempty"`
	Name                   string `json:"name"`
	Description            string `json:"description"`
	Population             int64  `json:"population"`
	Food                   int64  `json:"food"`
	Energy                 int64  `json:"energy"`
	Materials              int64  `json:"materials"`
	Technology             int64  `json:"technology"`
	Stability              int64  `json:"stability"`
	ProductionModifierBps  int64  `json:"production_modifier_bps"`
	ConsumptionModifierBps int64  `json:"consumption_modifier_bps"`
}

type RelationshipRow struct {
	ID              string `json:"id"`
	UniverseID      string `json:"universe_id,omitempty"`
	SourceFactionID string `json:"source_faction_id"`
	TargetFactionID string `json:"target_faction_id"`
	Score           int64  `json:"score"`
	Status          string `json:"status"`
}

type Timeline struct {
	ID           string       `json:"id"`
	UniverseID   string       `json:"universe_id"`
	ParentID     *string      `json:"parent_id"`
	ForkTick     int64        `json:"fork_tick"`
	Name         string       `json:"name"`
	Description  string       `json:"description"`
	CurrentTick  int64        `json:"current_tick"`
	Status       string       `json:"status"`
	Rules        sim.Rules    `json:"rules"`
	CreatedAt    string       `json:"created_at,omitempty"`
	UpdatedAt    string       `json:"updated_at,omitempty"`
}

type EventRow struct {
	ID          string      `json:"id"`
	TimelineID  string      `json:"timeline_id,omitempty"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Kind        string      `json:"kind"`
	Priority    int64       `json:"priority"`
	Enabled     bool        `json:"enabled"`
	Trigger     sim.EventTrigger `json:"trigger"`
	Effects     []sim.EventEffect `json:"effects"`
	Executions  []Execution `json:"executions,omitempty"`
}

type Execution struct {
	EventID string `json:"event_id"`
	Tick    int64  `json:"tick"`
}

type Job struct {
	ID             string `json:"id"`
	TimelineID     string `json:"timeline_id"`
	UserID         string `json:"user_id,omitempty"`
	Status         string `json:"status"`
	FromTick       int64  `json:"from_tick"`
	RequestedTicks int64  `json:"requested_ticks"`
	CompletedTicks int64  `json:"completed_ticks"`
	Error          string `json:"error,omitempty"`
	CreatedAt      string `json:"created_at,omitempty"`
	UpdatedAt      string `json:"updated_at,omitempty"`
}

type Snapshot struct {
	TimelineID string     `json:"timeline_id"`
	Tick       int64      `json:"tick"`
	State      sim.State  `json:"state"`
	StateHash  string     `json:"state_hash"`
}

func scanUniverse(row pgx.Row) (Universe, error) {
	var u Universe
	var archived *time.Time
	err := row.Scan(&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &archived, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return u, err
	}
	u.Archived = archived != nil
	return u, nil
}

const universeCols = `id, owner_id, name, description, seed, schema_version, archived_at, created_at::text, updated_at::text`

// --- Users & sessions ---

func (s *Store) CreateUser(ctx context.Context, email, hash, name string) (User, error) {
	var u User
	err := s.Pool.QueryRow(ctx,
		`INSERT INTO users(email,password_hash,display_name) VALUES($1,$2,$3) RETURNING id,email,display_name,created_at::text`,
		strings.ToLower(email), hash, name).Scan(&u.ID, &u.Email, &u.DisplayName, &u.CreatedAt)
	return u, err
}

func (s *Store) UserByEmail(ctx context.Context, email string) (User, string, error) {
	var u User
	var hash string
	err := s.Pool.QueryRow(ctx,
		`SELECT id,email,display_name,password_hash,created_at::text FROM users WHERE email=$1`,
		strings.ToLower(email)).Scan(&u.ID, &u.Email, &u.DisplayName, &hash, &u.CreatedAt)
	return u, hash, err
}

func (s *Store) UserByID(ctx context.Context, id string) (User, error) {
	var u User
	err := s.Pool.QueryRow(ctx,
		`SELECT id,email,display_name,created_at::text FROM users WHERE id=$1`, id).
		Scan(&u.ID, &u.Email, &u.DisplayName, &u.CreatedAt)
	return u, err
}

func (s *Store) UpdateUser(ctx context.Context, id, name, hash string) error {
	if hash != "" {
		_, err := s.Pool.Exec(ctx, `UPDATE users SET display_name=$2,password_hash=$3,updated_at=now() WHERE id=$1`, id, name, hash)
		return err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE users SET display_name=$2,updated_at=now() WHERE id=$1`, id, name)
	return err
}

func (s *Store) CreateSession(ctx context.Context, tokenHash, userID string, ttl time.Duration) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2,now()+$3::interval)`,
		tokenHash, userID, ttl.String())
	return err
}

func (s *Store) SessionUser(ctx context.Context, tokenHash string) (string, error) {
	var uid string
	err := s.Pool.QueryRow(ctx,
		`SELECT user_id FROM sessions WHERE token_hash=$1 AND expires_at>now()`, tokenHash).Scan(&uid)
	return uid, err
}

func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash=$1`, tokenHash)
	return err
}

// --- Universes ---

func (s *Store) CreateUniverse(ctx context.Context, ownerID, name, desc string, seed int64) (Universe, error) {
	var u Universe
	err := s.Pool.QueryRow(ctx,
		`INSERT INTO universes(owner_id,name,description,seed) VALUES($1,$2,$3,$4) RETURNING `+universeCols,
		ownerID, name, desc, seed).Scan(&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, new(*time.Time), &u.CreatedAt, &u.UpdatedAt)
	u.Role = "owner"
	return u, err
}

func (s *Store) UniverseByID(ctx context.Context, id string) (Universe, error) {
	return scanUniverse(s.Pool.QueryRow(ctx, `SELECT `+universeCols+` FROM universes WHERE id=$1`, id))
}

// UniverseAccess returns role "" (no access), "owner" or "reader".
func (s *Store) UniverseAccess(ctx context.Context, universeID, userID string) (Universe, string, error) {
	u, err := s.UniverseByID(ctx, universeID)
	if err != nil {
		return u, "", err
	}
	if u.OwnerID == userID {
		u.Role = "owner"
		return u, "owner", nil
	}
	var perm string
	err = s.Pool.QueryRow(ctx, `SELECT permission FROM shares WHERE universe_id=$1 AND user_id=$2`, universeID, userID).Scan(&perm)
	if err != nil {
		return u, "", nil
	}
	u.Role = "reader"
	return u, "reader", nil
}

func (s *Store) ListUniverses(ctx context.Context, userID string) ([]Universe, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT u.id,u.owner_id,u.name,u.description,u.seed,u.schema_version,u.archived_at,u.created_at::text,u.updated_at::text,
		       CASE WHEN u.owner_id=$1 THEN 'owner' ELSE 'reader' END
		FROM universes u LEFT JOIN shares sh ON sh.universe_id=u.id AND sh.user_id=$1
		WHERE u.owner_id=$1 OR sh.user_id IS NOT NULL
		ORDER BY u.updated_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Universe{}
	for rows.Next() {
		var u Universe
		var arch *time.Time
		if err := rows.Scan(&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &arch, &u.CreatedAt, &u.UpdatedAt, &u.Role); err != nil {
			return nil, err
		}
		u.Archived = arch != nil
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) UpdateUniverse(ctx context.Context, id, name, desc string, seed int64, archived *bool) error {
	q := `UPDATE universes SET name=$2,description=$3,seed=$4,updated_at=now()`
	args := []any{id, name, desc, seed}
	if archived != nil && *archived {
		q += `,archived_at=now()`
	} else if archived != nil {
		q += `,archived_at=NULL`
	}
	q += ` WHERE id=$1`
	_, err := s.Pool.Exec(ctx, q, args...)
	return err
}

func (s *Store) DeleteUniverse(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM universes WHERE id=$1`, id)
	return err
}

// --- Factions & relationships ---

func scanFaction(row pgx.Row) (Faction, error) {
	var f Faction
	err := row.Scan(&f.ID, &f.UniverseID, &f.Name, &f.Description, &f.Population, &f.Food, &f.Energy,
		&f.Materials, &f.Technology, &f.Stability, &f.ProductionModifierBps, &f.ConsumptionModifierBps)
	return f, err
}

const factionCols = `id,universe_id,name,description,population,food,energy,materials,technology,stability,production_modifier_bps,consumption_modifier_bps`

func (s *Store) CreateFaction(ctx context.Context, f Faction) (Faction, error) {
	return scanFaction(s.Pool.QueryRow(ctx,
		`INSERT INTO factions(universe_id,name,description,population,food,energy,materials,technology,stability,production_modifier_bps,consumption_modifier_bps)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING `+factionCols,
		f.UniverseID, f.Name, f.Description, f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability,
		f.ProductionModifierBps, f.ConsumptionModifierBps))
}

func (s *Store) ListFactions(ctx context.Context, universeID string) ([]Faction, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+factionCols+` FROM factions WHERE universe_id=$1 ORDER BY id`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Faction{}
	for rows.Next() {
		f, err := scanFaction(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Store) FactionByID(ctx context.Context, id string) (Faction, error) {
	return scanFaction(s.Pool.QueryRow(ctx, `SELECT `+factionCols+` FROM factions WHERE id=$1`, id))
}

func (s *Store) UpdateFaction(ctx context.Context, f Faction) error {
	_, err := s.Pool.Exec(ctx,
		`UPDATE factions SET name=$2,description=$3,population=$4,food=$5,energy=$6,materials=$7,technology=$8,stability=$9,production_modifier_bps=$10,consumption_modifier_bps=$11 WHERE id=$1`,
		f.ID, f.Name, f.Description, f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability, f.ProductionModifierBps, f.ConsumptionModifierBps)
	return err
}

func (s *Store) DeleteFaction(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM factions WHERE id=$1`, id)
	return err
}

func (s *Store) CreateRelationship(ctx context.Context, universeID, src, dst string, score int64) (RelationshipRow, error) {
	var r RelationshipRow
	err := s.Pool.QueryRow(ctx,
		`INSERT INTO relationships(universe_id,source_faction_id,target_faction_id,score) VALUES($1,$2,$3,$4)
		 RETURNING id,universe_id,source_faction_id,target_faction_id,score`,
		universeID, src, dst, score).Scan(&r.ID, &r.UniverseID, &r.SourceFactionID, &r.TargetFactionID, &r.Score)
	r.Status = sim.StatusForScore(r.Score)
	return r, err
}

func (s *Store) ListRelationships(ctx context.Context, universeID string) ([]RelationshipRow, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT id,universe_id,source_faction_id,target_faction_id,score FROM relationships WHERE universe_id=$1 ORDER BY source_faction_id,target_faction_id`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RelationshipRow{}
	for rows.Next() {
		var r RelationshipRow
		if err := rows.Scan(&r.ID, &r.UniverseID, &r.SourceFactionID, &r.TargetFactionID, &r.Score); err != nil {
			return nil, err
		}
		r.Status = sim.StatusForScore(r.Score)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) UpdateRelationship(ctx context.Context, id string, score int64) error {
	_, err := s.Pool.Exec(ctx, `UPDATE relationships SET score=$2 WHERE id=$1`, id, score)
	return err
}

func (s *Store) DeleteRelationship(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM relationships WHERE id=$1`, id)
	return err
}

// --- Timelines ---

func scanTimeline(row pgx.Row) (Timeline, error) {
	var t Timeline
	var parent *string
	var rulesJSON []byte
	err := row.Scan(&t.ID, &t.UniverseID, &parent, &t.ForkTick, &t.Name, &t.Description, &t.CurrentTick, &t.Status, &rulesJSON, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return t, err
	}
	t.ParentID = parent
	if len(rulesJSON) > 0 {
		_ = json.Unmarshal(rulesJSON, &t.Rules)
	}
	if t.Rules.ConditionalRules == nil {
		t.Rules.ConditionalRules = []sim.ConditionalRule{}
	}
	return t, nil
}

const timelineCols = `id,universe_id,parent_id,fork_tick,name,description,current_tick,status,rules,created_at::text,updated_at::text`

func (s *Store) TimelineByID(ctx context.Context, id string) (Timeline, error) {
	return scanTimeline(s.Pool.QueryRow(ctx, `SELECT `+timelineCols+` FROM timelines WHERE id=$1`, id))
}

func (s *Store) ListTimelines(ctx context.Context, universeID string) ([]Timeline, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+timelineCols+` FROM timelines WHERE universe_id=$1 ORDER BY created_at,id`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Timeline{}
	for rows.Next() {
		t, err := scanTimeline(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func marshalRules(r sim.Rules) ([]byte, error) {
	if r.ConditionalRules == nil {
		r.ConditionalRules = []sim.ConditionalRule{}
	}
	return json.Marshal(r)
}

// InitialState builds the tick-0 state from universe faction definitions.
func (s *Store) InitialState(ctx context.Context, universeID string) (sim.State, error) {
	factions, err := s.ListFactions(ctx, universeID)
	if err != nil {
		return sim.State{}, err
	}
	rels, err := s.ListRelationships(ctx, universeID)
	if err != nil {
		return sim.State{}, err
	}
	st := sim.State{Tick: 0}
	for _, f := range factions {
		st.Factions = append(st.Factions, sim.FactionState{
			ID: f.ID, Population: f.Population, Food: f.Food, Energy: f.Energy, Materials: f.Materials,
			Technology: f.Technology, Stability: f.Stability,
			ProductionModifierBps: f.ProductionModifierBps, ConsumptionModifierBps: f.ConsumptionModifierBps,
		})
	}
	for _, r := range rels {
		st.Relationships = append(st.Relationships, sim.Relationship{
			SourceFactionID: r.SourceFactionID, TargetFactionID: r.TargetFactionID, Score: r.Score, Status: r.Status,
		})
	}
	sim.SortState(&st)
	return st, nil
}

// CreateRootTimelineTx helpers are in api layer transaction code; this creates
// root timeline + tick0 snapshot in one transaction.
func (s *Store) CreateRootTimeline(ctx context.Context, universeID, name string, rules sim.Rules) (Timeline, error) {
	st, err := s.InitialState(ctx, universeID)
	if err != nil {
		return Timeline{}, err
	}
	hash, err := sim.Hash(st)
	if err != nil {
		return Timeline{}, err
	}
	rulesJSON, err := marshalRules(rules)
	if err != nil {
		return Timeline{}, err
	}
	stateJSON, err := json.Marshal(st)
	if err != nil {
		return Timeline{}, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Timeline{}, err
	}
	defer tx.Rollback(ctx) //nolint
	var t Timeline
	var parent *string
	err = tx.QueryRow(ctx,
		`INSERT INTO timelines(universe_id,parent_id,fork_tick,name,current_tick,rules) VALUES($1,NULL,0,$2,0,$3) RETURNING `+timelineCols,
		universeID, name, rulesJSON).Scan(&t.ID, &t.UniverseID, &parent, &t.ForkTick, &t.Name, &t.Description, &t.CurrentTick, &t.Status, new([]byte), &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return Timeline{}, err
	}
	t.ParentID = parent
	t.Rules = rules
	if _, err := tx.Exec(ctx, `INSERT INTO snapshots(timeline_id,tick,state,state_hash) VALUES($1,0,$2,$3)`, t.ID, stateJSON, hash); err != nil {
		return Timeline{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Timeline{}, err
	}
	return t, nil
}

func (s *Store) UpdateTimeline(ctx context.Context, t Timeline) error {
	rulesJSON, err := marshalRules(t.Rules)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx,
		`UPDATE timelines SET name=$2,description=$3,status=$4,rules=$5,updated_at=now() WHERE id=$1`,
		t.ID, t.Name, t.Description, t.Status, rulesJSON)
	return err
}

// ForkTimeline creates a child timeline inheriting the exact committed
// snapshot at forkTick. Event definitions are copied (execution history is not).
func (s *Store) ForkTimeline(ctx context.Context, parent Timeline, name, desc string, forkTick int64) (Timeline, error) {
	var snapState []byte
	var snapHash string
	err := s.Pool.QueryRow(ctx, `SELECT state,state_hash FROM snapshots WHERE timeline_id=$1 AND tick=$2`, parent.ID, forkTick).
		Scan(&snapState, &snapHash)
	if err != nil {
		return Timeline{}, err
	}
	rulesJSON, err := marshalRules(parent.Rules)
	if err != nil {
		return Timeline{}, err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Timeline{}, err
	}
	defer tx.Rollback(ctx) //nolint
	var t Timeline
	var pid *string
	err = tx.QueryRow(ctx,
		`INSERT INTO timelines(universe_id,parent_id,fork_tick,name,description,current_tick,rules) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING `+timelineCols,
		parent.UniverseID, parent.ID, forkTick, name, desc, forkTick, rulesJSON).
		Scan(&t.ID, &t.UniverseID, &pid, &t.ForkTick, &t.Name, &t.Description, &t.CurrentTick, &t.Status, new([]byte), &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return Timeline{}, err
	}
	t.ParentID = pid
	t.Rules = parent.Rules
	if _, err := tx.Exec(ctx, `INSERT INTO snapshots(timeline_id,tick,state,state_hash) VALUES($1,$2,$3,$4)`, t.ID, forkTick, snapState, snapHash); err != nil {
		return Timeline{}, err
	}
	// Copy event definitions.
	rows, err := tx.Query(ctx, `SELECT name,description,kind,priority,enabled,definition FROM events WHERE timeline_id=$1 ORDER BY id`, parent.ID)
	if err != nil {
		return Timeline{}, err
	}
	type evr struct {
		name, desc, kind string
		pri              int64
		enabled          bool
		def              []byte
	}
	var evs []evr
	for rows.Next() {
		var e evr
		if err := rows.Scan(&e.name, &e.desc, &e.kind, &e.pri, &e.enabled, &e.def); err != nil {
			rows.Close()
			return Timeline{}, err
		}
		evs = append(evs, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Timeline{}, err
	}
	for _, e := range evs {
		if _, err := tx.Exec(ctx,
			`INSERT INTO events(timeline_id,universe_id,name,description,kind,priority,enabled,definition) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`,
			t.ID, parent.UniverseID, e.name, e.desc, e.kind, e.pri, e.enabled, e.def); err != nil {
			return Timeline{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Timeline{}, err
	}
	return t, nil
}

func (s *Store) DeleteTimeline(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM timelines WHERE id=$1`, id)
	return err
}

func (s *Store) TimelineHasChildren(ctx context.Context, id string) (bool, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM timelines WHERE parent_id=$1`, id).Scan(&n)
	return n > 0, err
}

// --- Events ---

func (s *Store) CreateEvent(ctx context.Context, timelineID, universeID string, ev sim.Event) (sim.Event, error) {
	def := ev
	def.ID = ""
	b, err := json.Marshal(def)
	if err != nil {
		return ev, err
	}
	var id string
	err = s.Pool.QueryRow(ctx,
		`INSERT INTO events(timeline_id,universe_id,name,description,kind,priority,enabled,definition) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
		timelineID, universeID, ev.Name, ev.Description, ev.Kind, ev.Priority, ev.Enabled, b).Scan(&id)
	ev.ID = id
	return ev, err
}

func (s *Store) ListEvents(ctx context.Context, timelineID string) ([]sim.Event, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT id,definition FROM events WHERE timeline_id=$1 ORDER BY priority,id`, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []sim.Event{}
	for rows.Next() {
		var id string
		var def []byte
		if err := rows.Scan(&id, &def); err != nil {
			return nil, err
		}
		var ev sim.Event
		if err := json.Unmarshal(def, &ev); err != nil {
			return nil, err
		}
		ev.ID = id
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (s *Store) DeleteEvent(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM events WHERE id=$1`, id)
	return err
}

func (s *Store) EventTimeline(ctx context.Context, eventID string) (string, error) {
	var tid string
	err := s.Pool.QueryRow(ctx, `SELECT timeline_id FROM events WHERE id=$1`, eventID).Scan(&tid)
	return tid, err
}

func (s *Store) UpdateEvent(ctx context.Context, ev sim.Event) error {
	def := ev
	def.ID = ""
	b, err := json.Marshal(def)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx,
		`UPDATE events SET name=$2,description=$3,kind=$4,priority=$5,enabled=$6,definition=$7 WHERE id=$1`,
		ev.ID, ev.Name, ev.Description, ev.Kind, ev.Priority, ev.Enabled, b)
	return err
}

func (s *Store) ListExecutions(ctx context.Context, timelineID string) ([]Execution, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT event_id::text,tick FROM event_executions WHERE timeline_id=$1 ORDER BY tick,event_id`, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Execution{}
	for rows.Next() {
		var e Execution
		if err := rows.Scan(&e.EventID, &e.Tick); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) ExecutedSet(ctx context.Context, timelineID string) (map[string]bool, error) {
	execs, err := s.ListExecutions(ctx, timelineID)
	if err != nil {
		return nil, err
	}
	m := map[string]bool{}
	for _, e := range execs {
		m[e.EventID] = true
	}
	return m, nil
}

// --- Snapshots ---

func (s *Store) SnapshotAt(ctx context.Context, timelineID string, tick int64) (Snapshot, error) {
	var sn Snapshot
	var raw []byte
	err := s.Pool.QueryRow(ctx,
		`SELECT timeline_id,tick,state,state_hash FROM snapshots WHERE timeline_id=$1 AND tick=$2`, timelineID, tick).
		Scan(&sn.TimelineID, &sn.Tick, &raw, &sn.StateHash)
	if err != nil {
		return sn, err
	}
	if err := json.Unmarshal(raw, &sn.State); err != nil {
		return sn, err
	}
	return sn, nil
}

func (s *Store) ListSnapshotTicks(ctx context.Context, timelineID string) ([]int64, error) {
	rows, err := s.Pool.Query(ctx, `SELECT tick FROM snapshots WHERE timeline_id=$1 ORDER BY tick`, timelineID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var t int64
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) LatestSnapshot(ctx context.Context, timelineID string) (Snapshot, error) {
	var tick int64
	err := s.Pool.QueryRow(ctx, `SELECT max(tick) FROM snapshots WHERE timeline_id=$1`, timelineID).Scan(&tick)
	if err != nil {
		return Snapshot{}, err
	}
	return s.SnapshotAt(ctx, timelineID, tick)
}

// --- Jobs ---

func scanJob(row pgx.Row) (Job, error) {
	var j Job
	err := row.Scan(&j.ID, &j.TimelineID, &j.UserID, &j.Status, &j.FromTick, &j.RequestedTicks, &j.CompletedTicks, &j.Error, &j.CreatedAt, &j.UpdatedAt)
	return j, err
}

const jobCols = `id,timeline_id,user_id,status,from_tick,requested_ticks,completed_ticks,error,created_at::text,updated_at::text`

func (s *Store) CreateJob(ctx context.Context, timelineID, userID string, fromTick, ticks int64) (Job, error) {
	return scanJob(s.Pool.QueryRow(ctx,
		`INSERT INTO jobs(timeline_id,user_id,from_tick,requested_ticks) VALUES($1,$2,$3,$4) RETURNING `+jobCols,
		timelineID, userID, fromTick, ticks))
}

func (s *Store) JobByID(ctx context.Context, id string) (Job, error) {
	return scanJob(s.Pool.QueryRow(ctx, `SELECT `+jobCols+` FROM jobs WHERE id=$1`, id))
}

func (s *Store) ActiveJobForTimeline(ctx context.Context, timelineID string) (Job, bool) {
	j, err := scanJob(s.Pool.QueryRow(ctx,
		`SELECT `+jobCols+` FROM jobs WHERE timeline_id=$1 AND status IN ('queued','running') ORDER BY created_at LIMIT 1`, timelineID))
	if err != nil {
		return Job{}, false
	}
	return j, true
}

func (s *Store) RequestCancel(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx,
		`UPDATE jobs SET cancel_requested=true, updated_at=now() WHERE id=$1 AND status IN ('queued','running')`, id)
	return err
}

func (s *Store) CancelRequested(ctx context.Context, id string) (bool, error) {
	var v bool
	err := s.Pool.QueryRow(ctx, `SELECT cancel_requested FROM jobs WHERE id=$1`, id).Scan(&v)
	return v, err
}

// ClaimJob atomically moves one queued job to running.
func (s *Store) ClaimJob(ctx context.Context) (Job, bool) {
	j, err := scanJob(s.Pool.QueryRow(ctx, `
		UPDATE jobs SET status='running', updated_at=now()
		WHERE id = (SELECT id FROM jobs WHERE status='queued' ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1)
		RETURNING `+jobCols))
	if err != nil {
		return Job{}, false
	}
	return j, true
}

func (s *Store) UpdateJobProgress(ctx context.Context, id string, completed int64) error {
	_, err := s.Pool.Exec(ctx, `UPDATE jobs SET completed_ticks=$2,updated_at=now() WHERE id=$1`, id, completed)
	return err
}

func (s *Store) FinishJob(ctx context.Context, id, status, errMsg string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE jobs SET status=$2,error=$3,updated_at=now() WHERE id=$1`, id, status, errMsg)
	return err
}

// RecoverJobs resets running jobs to queued after restart.
func (s *Store) RecoverJobs(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, `UPDATE jobs SET status='queued',updated_at=now() WHERE status='running'`)
	return err
}

// CommitTick persists one tick transactionally: snapshot, timeline tick,
// executions, job progress.
func (s *Store) CommitTick(ctx context.Context, jobID, timelineID string, state sim.State, executedIDs []string, completedTicks int64) error {
	hash, err := sim.Hash(state)
	if err != nil {
		return err
	}
	stateJSON, err := json.Marshal(state)
	if err != nil {
		return err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint
	if _, err := tx.Exec(ctx,
		`INSERT INTO snapshots(timeline_id,tick,state,state_hash) VALUES($1,$2,$3,$4)
		 ON CONFLICT (timeline_id,tick) DO NOTHING`, timelineID, state.Tick, stateJSON, hash); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE timelines SET current_tick=$2,updated_at=now() WHERE id=$1 AND current_tick<$2`, timelineID, state.Tick); err != nil {
		return err
	}
	for _, eid := range executedIDs {
		if _, err := tx.Exec(ctx,
			`INSERT INTO event_executions(event_id,timeline_id,tick) VALUES($1,$2,$3) ON CONFLICT (event_id,timeline_id) DO NOTHING`,
			eid, timelineID, state.Tick); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE jobs SET completed_ticks=$2,updated_at=now() WHERE id=$1`, jobID, completedTicks); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// --- Shares ---

func (s *Store) AddShare(ctx context.Context, universeID, userID string) error {
	_, err := s.Pool.Exec(ctx,
		`INSERT INTO shares(universe_id,user_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, universeID, userID)
	return err
}

func (s *Store) ListShares(ctx context.Context, universeID string) ([]User, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT u.id,u.email,u.display_name FROM shares sh JOIN users u ON u.id=sh.user_id WHERE sh.universe_id=$1 ORDER BY u.email`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Email, &u.DisplayName); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) RemoveShare(ctx context.Context, universeID, userID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM shares WHERE universe_id=$1 AND user_id=$2`, universeID, userID)
	return err
}

func (s *Store) UserByEmailOnly(ctx context.Context, email string) (User, error) {
	var u User
	err := s.Pool.QueryRow(ctx,
		`SELECT id,email,display_name FROM users WHERE email=$1`, strings.ToLower(email)).
		Scan(&u.ID, &u.Email, &u.DisplayName)
	return u, err
}
