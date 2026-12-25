package postgres

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"chronos/backend/internal/domain"
	"chronos/backend/internal/engine"
	"chronos/backend/internal/store"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store implements store.Store backed by PostgreSQL 17 via pgxpool.
type Store struct {
	pool *pgxpool.Pool
}

// New creates a PostgreSQL-backed Store wrapping an initialized pgxpool.Pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

func (s *Store) Close() {
	s.pool.Close()
}

func isValidUUID(id string) bool {
	_, err := uuid.Parse(id)
	return err == nil
}

func isPgUniqueViolation(err error) (bool, string) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return true, pgErr.ConstraintName
	}
	return false, ""
}

func isPgForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

// --- Users & Sessions ---

func (s *Store) CreateUser(ctx context.Context, user domain.User) (domain.User, error) {
	if user.ID == "" {
		user.ID = uuid.NewString()
	}
	if user.Theme == "" {
		user.Theme = "dark"
	}
	user.Email = strings.ToLower(strings.TrimSpace(user.Email))
	user.Username = strings.TrimSpace(user.Username)

	err := s.pool.QueryRow(ctx, `
		INSERT INTO users (id, email, username, display_name, password_hash, theme)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id::text, email, username, display_name, password_hash, theme, created_at, updated_at
	`, user.ID, user.Email, user.Username, user.DisplayName, user.PasswordHash, user.Theme).Scan(
		&user.ID, &user.Email, &user.Username, &user.DisplayName, &user.PasswordHash, &user.Theme, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		if ok, _ := isPgUniqueViolation(err); ok {
			return domain.User{}, store.ErrConflict
		}
		return domain.User{}, err
	}
	return user, nil
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (domain.User, error) {
	var u domain.User
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, email, username, display_name, password_hash, theme, created_at, updated_at
		FROM users
		WHERE LOWER(email) = LOWER($1)
	`, strings.TrimSpace(email)).Scan(
		&u.ID, &u.Email, &u.Username, &u.DisplayName, &u.PasswordHash, &u.Theme, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, store.ErrNotFound
	}
	return u, err
}

func (s *Store) GetUserByUsername(ctx context.Context, username string) (domain.User, error) {
	var u domain.User
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, email, username, display_name, password_hash, theme, created_at, updated_at
		FROM users
		WHERE LOWER(username) = LOWER($1)
	`, strings.TrimSpace(username)).Scan(
		&u.ID, &u.Email, &u.Username, &u.DisplayName, &u.PasswordHash, &u.Theme, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, store.ErrNotFound
	}
	return u, err
}

func (s *Store) GetUserByID(ctx context.Context, id string) (domain.User, error) {
	if !isValidUUID(id) {
		return domain.User{}, store.ErrNotFound
	}
	var u domain.User
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, email, username, display_name, password_hash, theme, created_at, updated_at
		FROM users
		WHERE id = $1
	`, id).Scan(
		&u.ID, &u.Email, &u.Username, &u.DisplayName, &u.PasswordHash, &u.Theme, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, store.ErrNotFound
	}
	return u, err
}

func (s *Store) UpdateUserProfile(ctx context.Context, userID, displayName, theme string) (domain.User, error) {
	if !isValidUUID(userID) {
		return domain.User{}, store.ErrNotFound
	}
	var u domain.User
	err := s.pool.QueryRow(ctx, `
		UPDATE users
		SET display_name = $2, theme = $3, updated_at = NOW()
		WHERE id = $1
		RETURNING id::text, email, username, display_name, password_hash, theme, created_at, updated_at
	`, userID, displayName, theme).Scan(
		&u.ID, &u.Email, &u.Username, &u.DisplayName, &u.PasswordHash, &u.Theme, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, store.ErrNotFound
	}
	return u, err
}

func (s *Store) UpdateUserPassword(ctx context.Context, userID, newPasswordHash, keepTokenHash string) error {
	if !isValidUUID(userID) {
		return store.ErrNotFound
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE users SET password_hash = $2, updated_at = NOW() WHERE id = $1
	`, userID, newPasswordHash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	_, err = tx.Exec(ctx, `
		UPDATE sessions
		SET revoked_at = NOW()
		WHERE user_id = $1 AND revoked_at IS NULL AND token_hash <> $2
	`, userID, keepTokenHash)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) CreateSession(ctx context.Context, sess domain.Session) error {
	if sess.ID == "" {
		sess.ID = uuid.NewString()
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO sessions (id, user_id, token_hash, user_agent, ip_address, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, sess.ID, sess.UserID, sess.TokenHash, sess.UserAgent, sess.IPAddress, sess.ExpiresAt)
	return err
}

func (s *Store) GetSessionAndUser(ctx context.Context, tokenHash string) (domain.Session, domain.User, error) {
	var sess domain.Session
	var u domain.User
	err := s.pool.QueryRow(ctx, `
		SELECT
			s.id::text, s.user_id::text, s.token_hash, s.user_agent, s.ip_address, s.expires_at, s.revoked_at, s.created_at,
			u.id::text, u.email, u.username, u.display_name, u.password_hash, u.theme, u.created_at, u.updated_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.revoked_at IS NULL AND s.expires_at > NOW()
	`, tokenHash).Scan(
		&sess.ID, &sess.UserID, &sess.TokenHash, &sess.UserAgent, &sess.IPAddress, &sess.ExpiresAt, &sess.RevokedAt, &sess.CreatedAt,
		&u.ID, &u.Email, &u.Username, &u.DisplayName, &u.PasswordHash, &u.Theme, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Session{}, domain.User{}, store.ErrNotFound
	}
	return sess, u, err
}

func (s *Store) RevokeSession(ctx context.Context, tokenHash string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE sessions SET revoked_at = NOW() WHERE token_hash = $1 AND revoked_at IS NULL
	`, tokenHash)
	return err
}

// --- Universe Access Control & Helpers ---

func (s *Store) checkUniverseAccessTx(ctx context.Context, tx pgx.Tx, universeID, userID string) (string, error) {
	if !isValidUUID(universeID) {
		return "", store.ErrNotFound
	}
	var ownerID string
	var isSharedPublic bool
	var hasShare bool
	err := tx.QueryRow(ctx, `
		SELECT
			u.owner_id::text,
			u.is_shared_public,
			EXISTS(
				SELECT 1 FROM universe_shares us
				WHERE us.universe_id = u.id AND us.shared_with_user_id = $2
			)
		FROM universes u
		WHERE u.id = $1
	`, universeID, userID).Scan(&ownerID, &isSharedPublic, &hasShare)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", store.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if ownerID == userID {
		return "owner", nil
	}
	if isSharedPublic || hasShare {
		return "viewer", nil
	}
	return "", store.ErrForbidden
}

func persistInitialConfigTx(ctx context.Context, tx pgx.Tx, universeID string, cfg domain.InitialUniverseConfig) error {
	if _, err := tx.Exec(ctx, `DELETE FROM relationships WHERE universe_id = $1`, universeID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM factions WHERE universe_id = $1`, universeID); err != nil {
		return err
	}

	sortedFactions := make([]domain.FactionState, len(cfg.Factions))
	copy(sortedFactions, cfg.Factions)
	slices.SortFunc(sortedFactions, func(a, b domain.FactionState) int {
		return cmp.Compare(a.ID, b.ID)
	})
	for _, f := range sortedFactions {
		_, err := tx.Exec(ctx, `
			INSERT INTO factions (
				id, universe_id, faction_key, name, description,
				population, food, energy, materials, technology, stability,
				prod_food_bps, prod_energy_bps, prod_materials_bps,
				cons_food_bps, cons_energy_bps, cons_materials_bps
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
		`, uuid.NewString(), universeID, f.ID, f.Name, f.Description,
			f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability,
			f.ProductionModifiers.FoodBps, f.ProductionModifiers.EnergyBps, f.ProductionModifiers.MaterialsBps,
			f.ConsumptionModifiers.FoodBps, f.ConsumptionModifiers.EnergyBps, f.ConsumptionModifiers.MaterialsBps,
		)
		if err != nil {
			return err
		}
	}

	sortedRels := make([]domain.RelationshipState, len(cfg.Relationships))
	copy(sortedRels, cfg.Relationships)
	slices.SortFunc(sortedRels, func(a, b domain.RelationshipState) int {
		if c := cmp.Compare(a.SourceFactionID, b.SourceFactionID); c != 0 {
			return c
		}
		return cmp.Compare(a.TargetFactionID, b.TargetFactionID)
	})
	for _, r := range sortedRels {
		_, err := tx.Exec(ctx, `
			INSERT INTO relationships (id, universe_id, source_faction_key, target_faction_key, score, status)
			VALUES ($1, $2, $3, $4, $5, $6)
		`, uuid.NewString(), universeID, r.SourceFactionID, r.TargetFactionID, r.Score, r.Status)
		if err != nil {
			return err
		}
	}

	baseBytes, err := json.Marshal(cfg.Rules.BaseRules)
	if err != nil {
		return err
	}
	condRules := cfg.Rules.ConditionalRules
	if condRules == nil {
		condRules = []domain.ConditionalRule{}
	}
	condBytes, err := json.Marshal(condRules)
	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `
		DELETE FROM simulation_rules WHERE universe_id = $1 AND timeline_id IS NULL
	`, universeID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO simulation_rules (id, universe_id, timeline_id, base_rules_json, conditional_rules_json)
		VALUES ($1, $2, NULL, $3::jsonb, $4::jsonb)
	`, uuid.NewString(), universeID, string(baseBytes), string(condBytes))
	return err
}

func loadInitialConfigTx(ctx context.Context, tx pgx.Tx, universeID string) (domain.InitialUniverseConfig, error) {
	rows, err := tx.Query(ctx, `
		SELECT
			faction_key, name, description,
			population, food, energy, materials, technology, stability,
			prod_food_bps, prod_energy_bps, prod_materials_bps,
			cons_food_bps, cons_energy_bps, cons_materials_bps
		FROM factions
		WHERE universe_id = $1
		ORDER BY faction_key ASC
	`, universeID)
	if err != nil {
		return domain.InitialUniverseConfig{}, err
	}
	var factions []domain.FactionState
	for rows.Next() {
		var f domain.FactionState
		if err := rows.Scan(
			&f.ID, &f.Name, &f.Description,
			&f.Population, &f.Food, &f.Energy, &f.Materials, &f.Technology, &f.Stability,
			&f.ProductionModifiers.FoodBps, &f.ProductionModifiers.EnergyBps, &f.ProductionModifiers.MaterialsBps,
			&f.ConsumptionModifiers.FoodBps, &f.ConsumptionModifiers.EnergyBps, &f.ConsumptionModifiers.MaterialsBps,
		); err != nil {
			rows.Close()
			return domain.InitialUniverseConfig{}, err
		}
		factions = append(factions, f)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return domain.InitialUniverseConfig{}, err
	}
	if factions == nil {
		factions = []domain.FactionState{}
	}

	rRows, err := tx.Query(ctx, `
		SELECT source_faction_key, target_faction_key, score, status
		FROM relationships
		WHERE universe_id = $1
		ORDER BY source_faction_key ASC, target_faction_key ASC
	`, universeID)
	if err != nil {
		return domain.InitialUniverseConfig{}, err
	}
	var rels []domain.RelationshipState
	for rRows.Next() {
		var r domain.RelationshipState
		if err := rRows.Scan(&r.SourceFactionID, &r.TargetFactionID, &r.Score, &r.Status); err != nil {
			rRows.Close()
			return domain.InitialUniverseConfig{}, err
		}
		rels = append(rels, r)
	}
	rRows.Close()
	if err := rRows.Err(); err != nil {
		return domain.InitialUniverseConfig{}, err
	}
	if rels == nil {
		rels = []domain.RelationshipState{}
	}

	var baseRaw, condRaw []byte
	err = tx.QueryRow(ctx, `
		SELECT base_rules_json, conditional_rules_json
		FROM simulation_rules
		WHERE universe_id = $1 AND timeline_id IS NULL
	`, universeID).Scan(&baseRaw, &condRaw)
	var rs domain.RuleSet
	if errors.Is(err, pgx.ErrNoRows) {
		rs = engine.DefaultRuleSet()
	} else if err != nil {
		return domain.InitialUniverseConfig{}, err
	} else {
		if err := json.Unmarshal(baseRaw, &rs.BaseRules); err != nil {
			return domain.InitialUniverseConfig{}, err
		}
		if err := json.Unmarshal(condRaw, &rs.ConditionalRules); err != nil {
			return domain.InitialUniverseConfig{}, err
		}
		if rs.ConditionalRules == nil {
			rs.ConditionalRules = []domain.ConditionalRule{}
		}
	}

	return domain.InitialUniverseConfig{
		Factions:      factions,
		Relationships: rels,
		Rules:         rs,
	}, nil
}

func upsertTimelineRulesTx(ctx context.Context, tx pgx.Tx, universeID, timelineID string, rs domain.RuleSet) error {
	baseBytes, err := json.Marshal(rs.BaseRules)
	if err != nil {
		return err
	}
	condRules := rs.ConditionalRules
	if condRules == nil {
		condRules = []domain.ConditionalRule{}
	}
	condBytes, err := json.Marshal(condRules)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `DELETE FROM simulation_rules WHERE timeline_id = $1`, timelineID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO simulation_rules (id, universe_id, timeline_id, base_rules_json, conditional_rules_json)
		VALUES ($1, $2, $3, $4::jsonb, $5::jsonb)
	`, uuid.NewString(), universeID, timelineID, string(baseBytes), string(condBytes))
	return err
}

func loadTimelineRulesTx(ctx context.Context, tx pgx.Tx, universeID, timelineID string) (domain.RuleSet, error) {
	var baseRaw, condRaw []byte
	err := tx.QueryRow(ctx, `
		SELECT base_rules_json, conditional_rules_json
		FROM simulation_rules
		WHERE timeline_id = $1
	`, timelineID).Scan(&baseRaw, &condRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `
			SELECT base_rules_json, conditional_rules_json
			FROM simulation_rules
			WHERE universe_id = $1 AND timeline_id IS NULL
		`, universeID).Scan(&baseRaw, &condRaw)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.DefaultRuleSet(), nil
	}
	if err != nil {
		return domain.RuleSet{}, err
	}
	var rs domain.RuleSet
	if err := json.Unmarshal(baseRaw, &rs.BaseRules); err != nil {
		return domain.RuleSet{}, err
	}
	if err := json.Unmarshal(condRaw, &rs.ConditionalRules); err != nil {
		return domain.RuleSet{}, err
	}
	if rs.ConditionalRules == nil {
		rs.ConditionalRules = []domain.ConditionalRule{}
	}
	return rs, nil
}

// --- Universes & Sharing ---

func (s *Store) CreateUniverse(ctx context.Context, u domain.Universe, rootTimelineName string) (domain.Universe, domain.Timeline, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.Universe{}, domain.Timeline{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if u.ID == "" {
		u.ID = uuid.NewString()
	}
	if u.SchemaVersion == 0 {
		u.SchemaVersion = domain.SchemaVersion
	}
	if strings.TrimSpace(rootTimelineName) == "" {
		rootTimelineName = "Prime Timeline"
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO universes (id, owner_id, name, description, seed, schema_version, is_archived, is_shared_public)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id::text, owner_id::text, name, description, seed, schema_version, is_archived, is_shared_public, created_at, updated_at
	`, u.ID, u.OwnerID, u.Name, u.Description, u.Seed, u.SchemaVersion, u.IsArchived, u.IsSharedPublic).Scan(
		&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &u.IsArchived, &u.IsSharedPublic, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		return domain.Universe{}, domain.Timeline{}, err
	}

	if err := persistInitialConfigTx(ctx, tx, u.ID, u.InitialConfig); err != nil {
		return domain.Universe{}, domain.Timeline{}, err
	}

	tl, err := insertRootTimelineTx(ctx, tx, u.ID, u.Seed, rootTimelineName, "Originating root timeline at tick 0", u.InitialConfig)
	if err != nil {
		return domain.Universe{}, domain.Timeline{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Universe{}, domain.Timeline{}, err
	}

	u.TimelineCount = 1
	u.AccessRole = "owner"
	return u, tl, nil
}

func insertRootTimelineTx(
	ctx context.Context,
	tx pgx.Tx,
	universeID string,
	seed int64,
	name, description string,
	cfg domain.InitialUniverseConfig,
) (domain.Timeline, error) {
	tl := domain.Timeline{
		ID:          uuid.NewString(),
		UniverseID:  universeID,
		ForkTick:    0,
		Name:        name,
		Description: description,
		CurrentTick: 0,
		Rules:       cfg.Rules,
		Status:      "active",
	}
	err := tx.QueryRow(ctx, `
		INSERT INTO timelines (id, universe_id, parent_timeline_id, fork_tick, name, description, current_tick, status)
		VALUES ($1, $2, NULL, 0, $3, $4, 0, 'active')
		RETURNING created_at, updated_at
	`, tl.ID, tl.UniverseID, tl.Name, tl.Description).Scan(&tl.CreatedAt, &tl.UpdatedAt)
	if err != nil {
		return domain.Timeline{}, err
	}

	if err := upsertTimelineRulesTx(ctx, tx, universeID, tl.ID, cfg.Rules); err != nil {
		return domain.Timeline{}, err
	}

	initState := engine.BuildInitialWorldState(seed, cfg.Factions, cfg.Relationships)
	rawBytes, stateHash, err := engine.SerializeCanonical(initState)
	if err != nil {
		return domain.Timeline{}, err
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO snapshots (id, timeline_id, tick, state_json, state_hash)
		VALUES ($1, $2, 0, $3::jsonb, $4)
	`, uuid.NewString(), tl.ID, string(rawBytes), stateHash)
	if err != nil {
		return domain.Timeline{}, err
	}

	tl.LatestStateHash = stateHash
	return tl, nil
}

func (s *Store) ListUniversesForUser(ctx context.Context, userID string, includeArchived bool) ([]domain.Universe, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		SELECT
			u.id::text, u.owner_id::text, ow.username,
			u.name, u.description, u.seed, u.schema_version,
			u.is_archived, u.is_shared_public, u.created_at, u.updated_at,
			(SELECT COUNT(*) FROM timelines t WHERE t.universe_id = u.id) AS timeline_count,
			CASE WHEN u.owner_id = $1 THEN 'owner' ELSE 'viewer' END AS access_role
		FROM universes u
		JOIN users ow ON ow.id = u.owner_id
		WHERE (
			u.owner_id = $1
			OR u.is_shared_public = TRUE
			OR EXISTS (SELECT 1 FROM universe_shares us WHERE us.universe_id = u.id AND us.shared_with_user_id = $1)
		)
		AND ($2::boolean = TRUE OR u.is_archived = FALSE)
		ORDER BY u.updated_at DESC, u.id ASC
	`, userID, includeArchived)
	if err != nil {
		return nil, err
	}
	var list []domain.Universe
	for rows.Next() {
		var u domain.Universe
		if err := rows.Scan(
			&u.ID, &u.OwnerID, &u.OwnerUsername,
			&u.Name, &u.Description, &u.Seed, &u.SchemaVersion,
			&u.IsArchived, &u.IsSharedPublic, &u.CreatedAt, &u.UpdatedAt,
			&u.TimelineCount, &u.AccessRole,
		); err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, u)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range list {
		cfg, err := loadInitialConfigTx(ctx, tx, list[i].ID)
		if err != nil {
			return nil, err
		}
		list[i].InitialConfig = cfg
	}
	if list == nil {
		list = []domain.Universe{}
	}
	return list, nil
}

func (s *Store) GetUniverseForUser(ctx context.Context, universeID, userID string) (domain.Universe, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return domain.Universe{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	role, err := s.checkUniverseAccessTx(ctx, tx, universeID, userID)
	if err != nil {
		return domain.Universe{}, err
	}

	var u domain.Universe
	err = tx.QueryRow(ctx, `
		SELECT
			u.id::text, u.owner_id::text, ow.username,
			u.name, u.description, u.seed, u.schema_version,
			u.is_archived, u.is_shared_public, u.created_at, u.updated_at,
			(SELECT COUNT(*) FROM timelines t WHERE t.universe_id = u.id)
		FROM universes u
		JOIN users ow ON ow.id = u.owner_id
		WHERE u.id = $1
	`, universeID).Scan(
		&u.ID, &u.OwnerID, &u.OwnerUsername,
		&u.Name, &u.Description, &u.Seed, &u.SchemaVersion,
		&u.IsArchived, &u.IsSharedPublic, &u.CreatedAt, &u.UpdatedAt,
		&u.TimelineCount,
	)
	if err != nil {
		return domain.Universe{}, err
	}
	cfg, err := loadInitialConfigTx(ctx, tx, u.ID)
	if err != nil {
		return domain.Universe{}, err
	}
	u.InitialConfig = cfg
	u.AccessRole = role
	return u, nil
}

func (s *Store) UpdateUniverse(ctx context.Context, universeID, userID string, upd store.UniverseUpdate) (domain.Universe, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.Universe{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	role, err := s.checkUniverseAccessTx(ctx, tx, universeID, userID)
	if err != nil {
		return domain.Universe{}, err
	}
	if role != "owner" {
		return domain.Universe{}, store.ErrForbidden
	}

	var u domain.Universe
	err = tx.QueryRow(ctx, `
		SELECT id::text, owner_id::text, name, description, seed, schema_version, is_archived, is_shared_public, created_at, updated_at
		FROM universes WHERE id = $1 FOR UPDATE
	`, universeID).Scan(
		&u.ID, &u.OwnerID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &u.IsArchived, &u.IsSharedPublic, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		return domain.Universe{}, err
	}

	seedChanged := false
	if upd.Name != nil {
		u.Name = *upd.Name
	}
	if upd.Description != nil {
		u.Description = *upd.Description
	}
	if upd.Seed != nil {
		if u.Seed != *upd.Seed {
			seedChanged = true
		}
		u.Seed = *upd.Seed
	}
	if upd.IsArchived != nil {
		u.IsArchived = *upd.IsArchived
	}
	if upd.IsSharedPublic != nil {
		u.IsSharedPublic = *upd.IsSharedPublic
	}

	err = tx.QueryRow(ctx, `
		UPDATE universes
		SET name = $2, description = $3, seed = $4, is_archived = $5, is_shared_public = $6, updated_at = NOW()
		WHERE id = $1
		RETURNING updated_at
	`, u.ID, u.Name, u.Description, u.Seed, u.IsArchived, u.IsSharedPublic).Scan(&u.UpdatedAt)
	if err != nil {
		return domain.Universe{}, err
	}

	var cfg domain.InitialUniverseConfig
	if upd.InitialConfig != nil {
		cfg = *upd.InitialConfig
		if err := persistInitialConfigTx(ctx, tx, u.ID, cfg); err != nil {
			return domain.Universe{}, err
		}
	} else {
		cfg, err = loadInitialConfigTx(ctx, tx, u.ID)
		if err != nil {
			return domain.Universe{}, err
		}
	}

	// Refresh any unadvanced root timelines (current_tick == 0 && parent_timeline_id IS NULL)
	// so editing initial state/rules/seed before starting simulation updates tick-0 snapshots atomically.
	if upd.InitialConfig != nil || seedChanged {
		rows, err := tx.Query(ctx, `
			SELECT id::text FROM timelines
			WHERE universe_id = $1 AND parent_timeline_id IS NULL AND current_tick = 0
			  AND NOT EXISTS (
			      SELECT 1 FROM simulation_jobs j
			      WHERE j.timeline_id = timelines.id AND j.status IN ('queued', 'running')
			  )
			FOR UPDATE
		`, u.ID)
		if err != nil {
			return domain.Universe{}, err
		}
		var rootIDs []string
		for rows.Next() {
			var tid string
			if err := rows.Scan(&tid); err != nil {
				rows.Close()
				return domain.Universe{}, err
			}
			rootIDs = append(rootIDs, tid)
		}
		rows.Close()

		if len(rootIDs) > 0 {
			initState := engine.BuildInitialWorldState(u.Seed, cfg.Factions, cfg.Relationships)
			rawBytes, stateHash, err := engine.SerializeCanonical(initState)
			if err != nil {
				return domain.Universe{}, err
			}
			for _, tid := range rootIDs {
				if upd.InitialConfig != nil {
					if err := upsertTimelineRulesTx(ctx, tx, u.ID, tid, cfg.Rules); err != nil {
						return domain.Universe{}, err
					}
				}
				_, err := tx.Exec(ctx, `
					UPDATE snapshots SET state_json = $2::jsonb, state_hash = $3
					WHERE timeline_id = $1 AND tick = 0
				`, tid, string(rawBytes), stateHash)
				if err != nil {
					return domain.Universe{}, err
				}
			}
		}
	}

	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM timelines WHERE universe_id = $1`, u.ID).Scan(&u.TimelineCount); err != nil {
		return domain.Universe{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Universe{}, err
	}

	u.InitialConfig = cfg
	u.AccessRole = "owner"
	return u, nil
}

func (s *Store) DuplicateUniverse(ctx context.Context, universeID, userID, newName string) (domain.Universe, domain.Timeline, error) {
	orig, err := s.GetUniverseForUser(ctx, universeID, userID)
	if err != nil {
		return domain.Universe{}, domain.Timeline{}, err
	}
	if strings.TrimSpace(newName) == "" {
		newName = orig.Name + " (Copy)"
	}
	dup := domain.Universe{
		ID:            uuid.NewString(),
		OwnerID:       userID,
		Name:          newName,
		Description:   orig.Description,
		Seed:          orig.Seed,
		SchemaVersion: domain.SchemaVersion,
		InitialConfig: orig.InitialConfig,
	}
	return s.CreateUniverse(ctx, dup, "Prime Timeline")
}

func (s *Store) DeleteUniverse(ctx context.Context, universeID, userID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	role, err := s.checkUniverseAccessTx(ctx, tx, universeID, userID)
	if err != nil {
		return err
	}
	if role != "owner" {
		return store.ErrForbidden
	}

	var hasActiveJobs bool
	err = tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM simulation_jobs
			WHERE universe_id = $1 AND status IN ('queued', 'running')
		)
	`, universeID).Scan(&hasActiveJobs)
	if err != nil {
		return err
	}
	if hasActiveJobs {
		return store.ErrActiveJobExists
	}

	// Nullify parent_timeline_id within universe first so ON DELETE RESTRICT on self-FK doesn't block full universe deletion.
	if _, err := tx.Exec(ctx, `UPDATE timelines SET parent_timeline_id = NULL WHERE universe_id = $1`, universeID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM universes WHERE id = $1`, universeID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) ListUniverseShares(ctx context.Context, universeID, ownerID string) ([]domain.UniverseShare, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	role, err := s.checkUniverseAccessTx(ctx, tx, universeID, ownerID)
	if err != nil {
		return nil, err
	}
	if role != "owner" {
		return nil, store.ErrForbidden
	}

	rows, err := tx.Query(ctx, `
		SELECT us.id::text, us.universe_id::text, us.shared_with_user_id::text, u.email, u.username, us.permission, us.created_at
		FROM universe_shares us
		JOIN users u ON u.id = us.shared_with_user_id
		WHERE us.universe_id = $1
		ORDER BY us.created_at ASC
	`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var shares []domain.UniverseShare
	for rows.Next() {
		var sh domain.UniverseShare
		if err := rows.Scan(&sh.ID, &sh.UniverseID, &sh.SharedWithUserID, &sh.SharedWithEmail, &sh.SharedWithName, &sh.Permission, &sh.CreatedAt); err != nil {
			return nil, err
		}
		shares = append(shares, sh)
	}
	if shares == nil {
		shares = []domain.UniverseShare{}
	}
	return shares, rows.Err()
}

func (s *Store) AddUniverseShare(ctx context.Context, universeID, ownerID, targetIdentifier string) (domain.UniverseShare, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.UniverseShare{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	role, err := s.checkUniverseAccessTx(ctx, tx, universeID, ownerID)
	if err != nil {
		return domain.UniverseShare{}, err
	}
	if role != "owner" {
		return domain.UniverseShare{}, store.ErrForbidden
	}

	ident := strings.TrimSpace(targetIdentifier)
	var targetID, targetEmail, targetUsername string
	err = tx.QueryRow(ctx, `
		SELECT id::text, email, username FROM users
		WHERE LOWER(email) = LOWER($1) OR LOWER(username) = LOWER($1)
	`, ident).Scan(&targetID, &targetEmail, &targetUsername)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.UniverseShare{}, store.ErrNotFound
	}
	if err != nil {
		return domain.UniverseShare{}, err
	}
	if targetID == ownerID {
		return domain.UniverseShare{}, fmt.Errorf("%w: cannot share universe with yourself", store.ErrValidation)
	}

	sh := domain.UniverseShare{
		ID:               uuid.NewString(),
		UniverseID:       universeID,
		SharedWithUserID: targetID,
		SharedWithEmail:  targetEmail,
		SharedWithName:   targetUsername,
		Permission:       "readonly",
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO universe_shares (id, universe_id, shared_with_user_id, permission)
		VALUES ($1, $2, $3, 'readonly')
		ON CONFLICT (universe_id, shared_with_user_id) DO UPDATE SET permission = 'readonly'
		RETURNING id::text, created_at
	`, sh.ID, universeID, targetID).Scan(&sh.ID, &sh.CreatedAt)
	if err != nil {
		return domain.UniverseShare{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.UniverseShare{}, err
	}
	return sh, nil
}

func (s *Store) RemoveUniverseShare(ctx context.Context, universeID, ownerID, shareID string) error {
	if !isValidUUID(shareID) {
		return store.ErrNotFound
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	role, err := s.checkUniverseAccessTx(ctx, tx, universeID, ownerID)
	if err != nil {
		return err
	}
	if role != "owner" {
		return store.ErrForbidden
	}

	tag, err := tx.Exec(ctx, `DELETE FROM universe_shares WHERE id = $1 AND universe_id = $2`, shareID, universeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return tx.Commit(ctx)
}

var _ = time.Now
