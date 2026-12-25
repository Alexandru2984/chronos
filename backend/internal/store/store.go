package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("not found")
var ErrForbidden = errors.New("forbidden")
var ErrConflict = errors.New("conflict")

type Store struct {
	Pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store { return &Store{Pool: pool} }

type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	DisplayName  string    `json:"display_name"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}

type Session struct {
	ID        string
	UserID    string
	TokenHash string
	ExpiresAt time.Time
	CreatedAt time.Time
}

type Universe struct {
	ID           string          `json:"id"`
	OwnerID      string          `json:"owner_id"`
	Name         string          `json:"name"`
	Description  string          `json:"description"`
	Seed         int64           `json:"seed"`
	SchemaVersion int            `json:"schema_version"`
	InitialState json.RawMessage `json:"initial_state"`
	Rules        json.RawMessage `json:"rules"`
	ArchivedAt   *time.Time      `json:"archived_at,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
	Permission   string          `json:"permission,omitempty"`
}

type Timeline struct {
	ID               string          `json:"id"`
	UniverseID       string          `json:"universe_id"`
	ParentTimelineID *string         `json:"parent_timeline_id,omitempty"`
	ForkTick         int64           `json:"fork_tick"`
	Name             string          `json:"name"`
	Description      string          `json:"description"`
	CurrentTick      int64           `json:"current_tick"`
	Status           string          `json:"status"`
	Seed             int64           `json:"seed"`
	Rules            json.RawMessage `json:"rules"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

type Event struct {
	ID            string          `json:"id"`
	TimelineID    string          `json:"timeline_id"`
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	Kind          string          `json:"kind"`
	TriggerTick   *int64          `json:"trigger_tick,omitempty"`
	Condition     json.RawMessage `json:"condition,omitempty"`
	Effects       json.RawMessage `json:"effects"`
	Status        string          `json:"status"`
	Priority      int64           `json:"priority"`
	OneTime       bool            `json:"one_time"`
	ExecutedAtTick *int64         `json:"executed_at_tick,omitempty"`
	CreatedAt     time.Time       `json:"created_at"`
}

type Snapshot struct {
	ID         string          `json:"id"`
	TimelineID string          `json:"timeline_id"`
	Tick       int64           `json:"tick"`
	State      json.RawMessage `json:"state"`
	StateHash  string          `json:"state_hash"`
	CreatedAt  time.Time       `json:"created_at"`
}

type Job struct {
	ID             string     `json:"id"`
	TimelineID     string     `json:"timeline_id"`
	RequestedBy    string     `json:"requested_by"`
	Status         string     `json:"status"`
	TotalTicks     int        `json:"total_ticks"`
	CompletedTicks int        `json:"completed_ticks"`
	Error          string     `json:"error"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
}

func (s *Store) Exec(ctx context.Context, sql string, args ...any) error {
	_, err := s.Pool.Exec(ctx, sql, args...)
	return err
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
