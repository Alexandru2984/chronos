package service

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"chronos/internal/sim"
)

// maxSeed keeps seeds exact in JavaScript clients.
const maxSeed int64 = 1<<53 - 1

// Universe is the API view of a universe.
type Universe struct {
	ID            uuid.UUID       `json:"id"`
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	Seed          int64           `json:"seed"`
	SchemaVersion int             `json:"schemaVersion"`
	Revision      int64           `json:"revision"`
	Role          string          `json:"role"`
	OwnerName     string          `json:"ownerName"`
	ArchivedAt    *time.Time      `json:"archivedAt"`
	CreatedAt     time.Time       `json:"createdAt"`
	UpdatedAt     time.Time       `json:"updatedAt"`
	FactionCount  int             `json:"factionCount"`
	TimelineCount int             `json:"timelineCount"`
	Definition    *sim.Definition `json:"definition,omitempty"`
}

const universeColumns = `u.id, u.name, u.description, u.seed, u.schema_version, u.revision,
	CASE WHEN u.owner_id = $1 THEN 'owner' ELSE 'viewer' END, o.display_name, u.archived_at, u.created_at, u.updated_at,
	(SELECT count(*) FROM factions f WHERE f.universe_id = u.id),
	(SELECT count(*) FROM timelines t WHERE t.universe_id = u.id)`

func scanUniverse(row pgx.Row) (Universe, error) {
	var u Universe
	err := row.Scan(&u.ID, &u.Name, &u.Description, &u.Seed, &u.SchemaVersion, &u.Revision, &u.Role, &u.OwnerName,
		&u.ArchivedAt, &u.CreatedAt, &u.UpdatedAt, &u.FactionCount, &u.TimelineCount)
	return u, err
}

// ListUniverses returns universes owned by or shared with the user.
func (s *Service) ListUniverses(ctx context.Context, userID uuid.UUID, archived bool) ([]Universe, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+universeColumns+`
		FROM universes u JOIN users o ON o.id = u.owner_id
		WHERE (u.owner_id = $1 OR u.id IN (SELECT universe_id FROM universe_shares WHERE user_id = $1))
		  AND (u.archived_at IS NOT NULL) = $2
		ORDER BY u.updated_at DESC, u.id LIMIT 500`, userID, archived)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Universe, error) { return scanUniverse(row) })
}

func getUniverse(ctx context.Context, q querier, userID, id uuid.UUID) (Universe, error) {
	u, err := scanUniverse(q.QueryRow(ctx, `SELECT `+universeColumns+`
		FROM universes u JOIN users o ON o.id = u.owner_id
		WHERE u.id = $2 AND (u.owner_id = $1 OR EXISTS(SELECT 1 FROM universe_shares s WHERE s.universe_id = u.id AND s.user_id = $1))`,
		userID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return u, errNotFound
	}
	if err != nil {
		return u, err
	}
	def, err := loadDefinition(ctx, q, id)
	if err != nil {
		return u, err
	}
	u.Definition = &def
	return u, nil
}

// GetUniverse returns one universe with its definition.
func (s *Service) GetUniverse(ctx context.Context, userID, id uuid.UUID) (u Universe, err error) {
	err = s.readTx(ctx, func(tx pgx.Tx) error {
		u, err = getUniverse(ctx, tx, userID, id)
		return err
	})
	return u, err
}

// UniverseInput creates a universe.
type UniverseInput struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Seed        *int64          `json:"seed"`
	Definition  *sim.Definition `json:"definition"`
}

func checkTitle(name, description string) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > 100 || strings.ContainsRune(name, 0) {
		return "", invalidField("name", "must be 1 to 100 characters")
	}
	if utf8.RuneCountInString(description) > 2000 || strings.ContainsRune(description, 0) {
		return "", invalidField("description", "must be at most 2000 characters")
	}
	return name, nil
}

func checkSeed(seed int64) error {
	if seed > maxSeed || seed < -maxSeed {
		return invalidField("seed", "must be between -9007199254740991 and 9007199254740991")
	}
	return nil
}

func randomSeed() (int64, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000_000))
	if err != nil {
		return 0, err
	}
	return n.Int64(), nil
}

func (s *Service) checkUniverseQuota(ctx context.Context, q querier, userID uuid.UUID) error {
	var count int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM universes WHERE owner_id = $1`, userID).Scan(&count); err != nil {
		return err
	}
	if count >= s.Limits.MaxUniversesPerUser {
		return fail(KindLimit, "universe_limit", "you can own at most %d universes", s.Limits.MaxUniversesPerUser)
	}
	return nil
}

func insertUniverse(ctx context.Context, tx pgx.Tx, id, owner uuid.UUID, name, description string, seed int64, def sim.Definition) error {
	params, err := toJSON(def.Params)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO universes (id, owner_id, name, description, seed, schema_version, rule_params)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`, id, owner, name, description, seed, sim.SchemaVersion, params); err != nil {
		return err
	}
	return saveDefinition(ctx, tx, id, def)
}

// CreateUniverse stores a universe together with its root timeline.
func (s *Service) CreateUniverse(ctx context.Context, userID uuid.UUID, in UniverseInput) (u Universe, err error) {
	name, err := checkTitle(in.Name, in.Description)
	if err != nil {
		return u, err
	}
	var seed int64
	if in.Seed != nil {
		seed = *in.Seed
	} else if seed, err = randomSeed(); err != nil {
		return u, err
	}
	if err := checkSeed(seed); err != nil {
		return u, err
	}
	def := sim.Definition{Params: sim.DefaultParams()}
	if in.Definition != nil {
		def = *in.Definition
	}
	def = normalizeDefinition(def)
	if err := sim.ValidateDefinition(def); err != nil {
		return u, validation(err)
	}
	id := uuid.New()
	err = s.tx(ctx, func(tx pgx.Tx) error {
		if err := s.checkUniverseQuota(ctx, tx, userID); err != nil {
			return err
		}
		if err := insertUniverse(ctx, tx, id, userID, name, in.Description, seed, def); err != nil {
			return err
		}
		if _, err := insertRootTimeline(ctx, tx, id, "Root timeline", "", seed, def); err != nil {
			return err
		}
		u, err = getUniverse(ctx, tx, userID, id)
		return err
	})
	return u, err
}

// UniversePatch changes a universe. Nil fields are left unchanged.
type UniversePatch struct {
	Name        *string         `json:"name"`
	Description *string         `json:"description"`
	Seed        *int64          `json:"seed"`
	Definition  *sim.Definition `json:"definition"`
	// Revision, when set, rejects the update if the universe changed meanwhile.
	Revision *int64 `json:"revision"`
}

// UpdateUniverse edits metadata and the initial definition. Root timelines that
// have never advanced, branched or been customized follow the definition;
// committed history is never touched.
func (s *Service) UpdateUniverse(ctx context.Context, userID, id uuid.UUID, patch UniversePatch) (u Universe, err error) {
	err = s.tx(ctx, func(tx pgx.Tx) error {
		a, err := universeAccess(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if err := a.requireWritable(); err != nil {
			return err
		}
		var name, description string
		var seed, revision int64
		if err := tx.QueryRow(ctx, `SELECT name, description, seed, revision FROM universes WHERE id = $1 FOR UPDATE`, id).
			Scan(&name, &description, &seed, &revision); err != nil {
			return err
		}
		if patch.Revision != nil && *patch.Revision != revision {
			return fail(KindConflict, "revision_conflict", "the universe was changed elsewhere; reload and retry")
		}
		if patch.Name != nil {
			name = *patch.Name
		}
		if patch.Description != nil {
			description = *patch.Description
		}
		if name, err = checkTitle(name, description); err != nil {
			return err
		}
		resync := patch.Definition != nil || (patch.Seed != nil && *patch.Seed != seed)
		if patch.Seed != nil {
			seed = *patch.Seed
		}
		if err := checkSeed(seed); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE universes SET name=$2, description=$3, seed=$4, revision=revision+1, updated_at=now()
			WHERE id=$1`, id, name, description, seed); err != nil {
			return err
		}
		if patch.Definition != nil {
			def := normalizeDefinition(*patch.Definition)
			if err := sim.ValidateDefinition(def); err != nil {
				return validation(err)
			}
			if err := saveDefinition(ctx, tx, id, def); err != nil {
				return err
			}
		}
		if resync {
			def, err := loadDefinition(ctx, tx, id)
			if err != nil {
				return err
			}
			if err := resyncPristineRoots(ctx, tx, id, seed, def); err != nil {
				return err
			}
		}
		u, err = getUniverse(ctx, tx, userID, id)
		return err
	})
	return u, err
}

// DeleteUniverse removes a universe and everything belonging to it.
func (s *Service) DeleteUniverse(ctx context.Context, userID, id uuid.UUID) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		a, err := universeAccess(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if err := a.requireOwner(); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM universes WHERE id = $1`, id)
		return err
	})
}

// SetArchived archives or restores a universe. Archiving stops its jobs.
func (s *Service) SetArchived(ctx context.Context, userID, id uuid.UUID, archived bool) (u Universe, err error) {
	err = s.tx(ctx, func(tx pgx.Tx) error {
		a, err := universeAccess(ctx, tx, userID, id)
		if err != nil {
			return err
		}
		if err := a.requireOwner(); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE universes SET
			archived_at = CASE WHEN $2 THEN COALESCE(archived_at, now()) END, updated_at = now() WHERE id = $1`, id, archived); err != nil {
			return err
		}
		if archived {
			if _, err := tx.Exec(ctx, `UPDATE jobs SET cancel_requested = true,
				status = CASE WHEN status = 'queued' THEN 'cancelled' ELSE status END,
				finished_at = CASE WHEN status = 'queued' THEN now() ELSE finished_at END, updated_at = now()
				WHERE status IN ('queued','running') AND timeline_id IN (SELECT id FROM timelines WHERE universe_id = $1)`, id); err != nil {
				return err
			}
		}
		u, err = getUniverse(ctx, tx, userID, id)
		return err
	})
	return u, err
}

// Share is a read-only grant.
type Share struct {
	UserID      uuid.UUID `json:"userId"`
	Email       string    `json:"email"`
	DisplayName string    `json:"displayName"`
	CreatedAt   time.Time `json:"createdAt"`
}

// ListShares returns who can view a universe. Owner only.
func (s *Service) ListShares(ctx context.Context, userID, universeID uuid.UUID) ([]Share, error) {
	a, err := universeAccess(ctx, s.pool, userID, universeID)
	if err != nil {
		return nil, err
	}
	if err := a.requireOwner(); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT u.id, u.email, u.display_name, s.created_at FROM universe_shares s
		JOIN users u ON u.id = s.user_id WHERE s.universe_id = $1 ORDER BY s.created_at, u.id`, universeID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Share])
}

// AddShare grants read-only access to a registered user.
func (s *Service) AddShare(ctx context.Context, userID, universeID uuid.UUID, email string) error {
	a, err := universeAccess(ctx, s.pool, userID, universeID)
	if err != nil {
		return err
	}
	if err := a.requireOwner(); err != nil {
		return err
	}
	var target uuid.UUID
	err = s.pool.QueryRow(ctx, `SELECT id FROM users WHERE lower(email) = $1`, strings.ToLower(strings.TrimSpace(email))).Scan(&target)
	if errors.Is(err, pgx.ErrNoRows) {
		return invalidField("email", "no account uses this address")
	}
	if err != nil {
		return err
	}
	if target == userID {
		return invalidField("email", "you already own this universe")
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO universe_shares (universe_id, user_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`,
		universeID, target)
	return err
}

// RemoveShare revokes access. Owners can remove anyone; viewers only themselves.
func (s *Service) RemoveShare(ctx context.Context, userID, universeID, target uuid.UUID) error {
	a, err := universeAccess(ctx, s.pool, userID, universeID)
	if err != nil {
		return err
	}
	if userID != target {
		if err := a.requireOwner(); err != nil {
			return err
		}
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM universe_shares WHERE universe_id = $1 AND user_id = $2`, universeID, target)
	if err == nil && tag.RowsAffected() == 0 {
		return errNotFound
	}
	return err
}
