// Package service holds Chronos business rules: authorization, transactions and
// persistence around the pure simulation engine.
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"chronos/internal/sim"
)

// Kind classifies errors so transports can map them to status codes.
type Kind int

const (
	KindInvalid Kind = iota + 1
	KindUnauthorized
	KindForbidden
	KindNotFound
	KindConflict
	KindUnprocessable
	KindLimit
)

// Error is a failure that is safe to show to the client.
type Error struct {
	Kind    Kind
	Code    string
	Message string
	Details []sim.FieldError
}

func (e *Error) Error() string { return e.Message }

func fail(kind Kind, code, format string, args ...any) error {
	return &Error{Kind: kind, Code: code, Message: fmt.Sprintf(format, args...)}
}

var errNotFound = &Error{Kind: KindNotFound, Code: "not_found", Message: "resource not found"}

func invalidField(field, message string) error {
	return &Error{Kind: KindUnprocessable, Code: "validation_failed", Message: "validation failed",
		Details: []sim.FieldError{{Field: field, Message: message}}}
}

// validation converts engine validation errors into client errors.
func validation(err error) error {
	var problems sim.ValidationError
	if errors.As(err, &problems) {
		return &Error{Kind: KindUnprocessable, Code: "validation_failed", Message: "validation failed", Details: problems}
	}
	return err
}

// Limits bound what a user can ask the server to do.
type Limits struct {
	MaxJobTicks             int64
	MaxTimelineTick         int64
	MaxActiveJobsPerUser    int
	MaxUniversesPerUser     int
	MaxTimelinesPerUniverse int
	MaxImportTicks          int64
}

// DefaultLimits are used when nothing is configured.
func DefaultLimits() Limits {
	return Limits{
		MaxJobTicks: 1000, MaxTimelineTick: 10_000, MaxActiveJobsPerUser: 10,
		MaxUniversesPerUser: 200, MaxTimelinesPerUniverse: 100, MaxImportTicks: 20_000,
	}
}

// Service implements every application operation.
type Service struct {
	pool       *pgxpool.Pool
	Limits     Limits
	SessionTTL time.Duration
	Hub        *Hub
	wake       chan struct{}
	hashing    chan struct{} // bounds concurrent password hashing memory
	importing  chan struct{} // bounds concurrent document verification
}

// New builds a Service.
func New(pool *pgxpool.Pool, limits Limits, sessionTTL time.Duration) *Service {
	return &Service{
		pool: pool, Limits: limits, SessionTTL: sessionTTL, Hub: NewHub(),
		wake: make(chan struct{}, 1), hashing: make(chan struct{}, 4), importing: make(chan struct{}, 2),
	}
}

// Ready reports whether the database answers.
func (s *Service) Ready(ctx context.Context) error {
	var one int
	return s.pool.QueryRow(ctx, `SELECT 1 FROM schema_migrations LIMIT 1`).Scan(&one)
}

type querier interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (s *Service) tx(ctx context.Context, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, fn)
}

// readTx runs fn against one consistent snapshot of the database.
func (s *Service) readTx(ctx context.Context, fn func(pgx.Tx) error) error {
	return pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, fn)
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// Roles a user can have on a universe.
const (
	RoleOwner  = "owner"
	RoleViewer = "viewer"
)

type access struct {
	UniverseID uuid.UUID
	Role       string
	Archived   bool
}

// universeAccess is the single authorization check for universe resources.
// Users without any relation to a universe learn nothing about its existence.
func universeAccess(ctx context.Context, q querier, userID, universeID uuid.UUID) (access, error) {
	a := access{UniverseID: universeID}
	var owner, shared bool
	err := q.QueryRow(ctx, `
		SELECT u.owner_id = $2, EXISTS(SELECT 1 FROM universe_shares s WHERE s.universe_id = u.id AND s.user_id = $2),
		       u.archived_at IS NOT NULL
		FROM universes u WHERE u.id = $1`, universeID, userID).Scan(&owner, &shared, &a.Archived)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return a, errNotFound
	case err != nil:
		return a, err
	case owner:
		a.Role = RoleOwner
	case shared:
		a.Role = RoleViewer
	default:
		return a, errNotFound
	}
	return a, nil
}

func (a access) requireOwner() error {
	if a.Role != RoleOwner {
		return fail(KindForbidden, "read_only", "you have read-only access to this universe")
	}
	return nil
}

func (a access) requireWritable() error {
	if err := a.requireOwner(); err != nil {
		return err
	}
	if a.Archived {
		return fail(KindConflict, "universe_archived", "restore the universe before changing it")
	}
	return nil
}

func timelineAccess(ctx context.Context, q querier, userID, timelineID uuid.UUID) (access, error) {
	var universeID uuid.UUID
	err := q.QueryRow(ctx, `SELECT universe_id FROM timelines WHERE id = $1`, timelineID).Scan(&universeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return access{}, errNotFound
	}
	if err != nil {
		return access{}, err
	}
	return universeAccess(ctx, q, userID, universeID)
}

func toJSON(v any) (string, error) {
	data, err := json.Marshal(v)
	return string(data), err
}

// collectJSON reads rows holding a single JSON document each.
func collectJSON[T any](ctx context.Context, q querier, sql string, args ...any) ([]T, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var value T
		if err := json.Unmarshal(data, &value); err != nil {
			return nil, fmt.Errorf("decode stored document: %w", err)
		}
		out = append(out, value)
	}
	return out, rows.Err()
}
