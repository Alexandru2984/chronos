package store

import (
	"errors"
	"time"

	"github.com/chronos-sim/chronos/internal/sim"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound   = errors.New("resource not found")
	ErrForbidden  = errors.New("forbidden")
	ErrConflict   = errors.New("conflict")
	ErrValidation = errors.New("validation error")
	ErrJobActive  = errors.New("a simulation job is already active for this timeline")
)

type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) Pool() *pgxpool.Pool {
	return s.pool
}

type User struct {
	ID           uuid.UUID `json:"id"`
	Email        string    `json:"email"`
	Username     string    `json:"username"`
	DisplayName  string    `json:"display_name"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type Session struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"user_id"`
	TokenHash string    `json:"-"`
	CSRFToken string    `json:"-"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

type Universe struct {
	ID            uuid.UUID  `json:"id"`
	OwnerID       uuid.UUID  `json:"owner_id"`
	OwnerUsername string     `json:"owner_username,omitempty"`
	AccessRole    string     `json:"access_role,omitempty"`
	Name          string     `json:"name"`
	Description   string     `json:"description"`
	Seed          int64      `json:"seed"`
	SchemaVersion int        `json:"schema_version"`
	InitialConfig sim.Config `json:"initial_config"`
	Archived      bool       `json:"archived"`
	TimelineCount int        `json:"timeline_count,omitempty"`
	RootTimelineID *uuid.UUID `json:"root_timeline_id,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type UniverseShare struct {
	ID               uuid.UUID `json:"id"`
	UniverseID       uuid.UUID `json:"universe_id"`
	SharedWithUserID uuid.UUID `json:"shared_with_user_id"`
	Username         string    `json:"username"`
	Email            string    `json:"email"`
	Permission       string    `json:"permission"`
	CreatedAt        time.Time `json:"created_at"`
}

type Timeline struct {
	ID               uuid.UUID  `json:"id"`
	UniverseID       uuid.UUID  `json:"universe_id"`
	ParentTimelineID *uuid.UUID `json:"parent_timeline_id,omitempty"`
	ForkTick         int64      `json:"fork_tick"`
	Name             string     `json:"name"`
	Description      string     `json:"description"`
	IsRoot           bool       `json:"is_root"`
	CurrentTick      int64      `json:"current_tick"`
	SimulationConfig sim.Config `json:"simulation_config"`
	Status           string     `json:"status"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

type FactionRecord struct {
	ID                   uuid.UUID                `json:"id"`
	TimelineID           uuid.UUID                `json:"timeline_id"`
	StableKey            string                   `json:"stable_key"`
	Name                 string                   `json:"name"`
	Description          string                   `json:"description"`
	Population           int64                    `json:"population"`
	Food                 int64                    `json:"food"`
	Energy               int64                    `json:"energy"`
	Materials            int64                    `json:"materials"`
	Technology           int64                    `json:"technology"`
	Stability            int64                    `json:"stability"`
	ProductionModifiers  sim.ProductionModifiers  `json:"production_modifiers"`
	ConsumptionModifiers sim.ConsumptionModifiers `json:"consumption_modifiers"`
	CreatedAt            time.Time                `json:"created_at"`
	UpdatedAt            time.Time                `json:"updated_at"`
}

type RelationshipRecord struct {
	ID               uuid.UUID `json:"id"`
	TimelineID       uuid.UUID `json:"timeline_id"`
	SourceFactionID  uuid.UUID `json:"source_faction_id"`
	TargetFactionID  uuid.UUID `json:"target_faction_id"`
	SourceFactionKey string    `json:"source_faction_key"`
	TargetFactionKey string    `json:"target_faction_key"`
	Score            int64     `json:"score"`
	Status           string    `json:"status"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type RuleRecord struct {
	ID          uuid.UUID       `json:"id"`
	TimelineID  uuid.UUID       `json:"timeline_id"`
	StableKey   string          `json:"stable_key"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Priority    int             `json:"priority"`
	Enabled     bool            `json:"enabled"`
	Condition   *sim.Condition  `json:"condition,omitempty"`
	Effects     sim.RuleEffects `json:"effects"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type ScheduledEventRecord struct {
	ID            uuid.UUID        `json:"id"`
	TimelineID    uuid.UUID        `json:"timeline_id"`
	StableKey     string           `json:"stable_key"`
	Name          string           `json:"name"`
	Description   string           `json:"description"`
	TriggerTick   int64            `json:"trigger_tick"`
	Effects       sim.EventEffects `json:"effects"`
	Status        string           `json:"status"`
	ExecutionTick *int64           `json:"execution_tick,omitempty"`
	CreatedAt     time.Time        `json:"created_at"`
	UpdatedAt     time.Time        `json:"updated_at"`
}

type ConditionalEventRecord struct {
	ID            uuid.UUID        `json:"id"`
	TimelineID    uuid.UUID        `json:"timeline_id"`
	StableKey     string           `json:"stable_key"`
	Name          string           `json:"name"`
	Description   string           `json:"description"`
	Condition     sim.Condition    `json:"condition"`
	Effects       sim.EventEffects `json:"effects"`
	OneTime       bool             `json:"one_time"`
	Status        string           `json:"status"`
	ExecutionTick *int64           `json:"execution_tick,omitempty"`
	CreatedAt     time.Time        `json:"created_at"`
	UpdatedAt     time.Time        `json:"updated_at"`
}

type EventExecutionRecord struct {
	ID             uuid.UUID        `json:"id"`
	TimelineID     uuid.UUID        `json:"timeline_id"`
	EventKind      string           `json:"event_kind"`
	EventID        uuid.UUID        `json:"event_id"`
	EventStableKey string           `json:"event_stable_key"`
	EventName      string           `json:"event_name"`
	ExecutionTick  int64            `json:"execution_tick"`
	AppliedEffects sim.EventEffects `json:"applied_effects"`
	CreatedAt      time.Time        `json:"created_at"`
}

type SnapshotRecord struct {
	ID         uuid.UUID           `json:"id"`
	TimelineID uuid.UUID           `json:"timeline_id"`
	Tick       int64               `json:"tick"`
	StateHash  string              `json:"state_hash"`
	RNGState   int64               `json:"rng_state"`
	StateData  sim.State           `json:"state_data"`
	Summary    sim.SnapshotSummary `json:"summary"`
	CreatedAt  time.Time           `json:"created_at"`
}

type SimulationJob struct {
	ID              uuid.UUID  `json:"id"`
	TimelineID      uuid.UUID  `json:"timeline_id"`
	RequestedBy     uuid.UUID  `json:"requested_by"`
	StartTick       int64      `json:"start_tick"`
	TargetTicks     int64      `json:"target_ticks"`
	CompletedTicks  int64      `json:"completed_ticks"`
	Status          string     `json:"status"`
	ErrorMessage    *string    `json:"error_message,omitempty"`
	CancelRequested bool       `json:"cancel_requested"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	CompletedAt     *time.Time `json:"completed_at,omitempty"`
}
