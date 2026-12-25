package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"chronos/internal/auth"
)

// CreateShare creates a read-only sharing link for a universe. The plaintext token is returned once.
func (s *Store) CreateShare(ctx context.Context, universeID uuid.UUID, label string) (Share, string, error) {
	token, err := auth.GenerateToken()
	if err != nil {
		return Share{}, "", err
	}
	sh := Share{ID: uuid.New(), UniverseID: universeID, Label: label}
	_, err = s.Pool.Exec(ctx, `
		INSERT INTO universe_shares (id, universe_id, token_hash, label) VALUES ($1,$2,$3,$4)`,
		sh.ID, universeID, auth.HashToken(token), label)
	if err != nil {
		return Share{}, "", err
	}
	if err := s.Pool.QueryRow(ctx, `SELECT created_at FROM universe_shares WHERE id=$1`, sh.ID).Scan(&sh.CreatedAt); err != nil {
		return Share{}, "", err
	}
	return sh, token, nil
}

// ListShares returns active sharing links for a universe (tokens are never returned).
func (s *Store) ListShares(ctx context.Context, universeID uuid.UUID) ([]Share, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, universe_id, label, created_at, revoked_at FROM universe_shares
		WHERE universe_id=$1 AND revoked_at IS NULL ORDER BY created_at DESC`, universeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Share{}
	for rows.Next() {
		var sh Share
		if err := rows.Scan(&sh.ID, &sh.UniverseID, &sh.Label, &sh.CreatedAt, &sh.RevokedAt); err != nil {
			return nil, err
		}
		out = append(out, sh)
	}
	return out, rows.Err()
}

// RevokeShare revokes a sharing link.
func (s *Store) RevokeShare(ctx context.Context, universeID, shareID uuid.UUID) error {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE universe_shares SET revoked_at=now() WHERE id=$1 AND universe_id=$2 AND revoked_at IS NULL`,
		shareID, universeID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GetUniverseByShareToken resolves an active read-only share token to a universe.
func (s *Store) GetUniverseByShareToken(ctx context.Context, token string) (Universe, error) {
	u, err := scanUniverse(s.Pool.QueryRow(ctx, `
		SELECT `+universeColsFor("u")+`
		FROM universes u JOIN universe_shares sh ON sh.universe_id = u.id
		WHERE sh.token_hash = $1 AND sh.revoked_at IS NULL`, auth.HashToken(token)))
	if errors.Is(err, pgx.ErrNoRows) {
		return Universe{}, ErrNotFound
	}
	return u, err
}

func universeColsFor(alias string) string {
	return fmt.Sprintf(`%[1]s.id, %[1]s.owner_id, %[1]s.name, %[1]s.description, %[1]s.seed, %[1]s.schema_version, %[1]s.initial_config, %[1]s.archived_at, %[1]s.created_at, %[1]s.updated_at`, alias)
}

// ShareInfo is a read-only shared universe payload.
type ShareInfo struct {
	Universe      Universe       `json:"universe"`
	Factions      []Faction      `json:"factions"`
	Relationships []Relationship `json:"relationships"`
	Timelines     []Timeline     `json:"timelines"`
}

// GetSharedDetail loads universe detail through a valid share token.
func (s *Store) GetSharedDetail(ctx context.Context, token string) (ShareInfo, error) {
	u, err := s.GetUniverseByShareToken(ctx, token)
	if err != nil {
		return ShareInfo{}, err
	}
	factions, err := s.ListFactions(ctx, u.ID)
	if err != nil {
		return ShareInfo{}, err
	}
	rels, err := s.ListRelationships(ctx, u.ID)
	if err != nil {
		return ShareInfo{}, err
	}
	timelines, err := s.ListTimelines(ctx, u.ID)
	if err != nil {
		return ShareInfo{}, err
	}
	return ShareInfo{Universe: u, Factions: factions, Relationships: rels, Timelines: timelines}, nil
}

// ShareTokenAccessible checks that timelineID belongs to the universe shared by token.
func (s *Store) ShareTokenAccessible(ctx context.Context, token string, timelineID uuid.UUID) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM timelines t
			JOIN universe_shares sh ON sh.universe_id = t.universe_id
			WHERE t.id=$1 AND sh.token_hash=$2 AND sh.revoked_at IS NULL
		)`, timelineID, auth.HashToken(token)).Scan(&ok)
	return ok, err
}

var _ = time.Time{}
