// Package store implements PostgreSQL persistence for Chronos.
package store

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"chronos/internal/engine"
)

// User is an authenticated Chronos account.
type User struct {
	ID           uuid.UUID `json:"id"`
	Email        string    `json:"email"`
	DisplayName  string    `json:"display_name"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Session is a server-side login session.
type Session struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	TokenHash string
	ExpiresAt time.Time
}

// Universe is a fictional world definition owned by a user.
type Universe struct {
	ID            uuid.UUID       `json:"id"`
	OwnerID       uuid.UUID       `json:"owner_id"`
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	Seed          int64           `json:"seed"`
	SchemaVersion int             `json:"schema_version"`
	Config        json.RawMessage `json:"-"`
	ArchivedAt    *time.Time      `json:"archived_at"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

// Faction is a civilization or faction in a universe.
type Faction struct {
	ID                  uuid.UUID        `json:"id"`
	UniverseID          uuid.UUID        `json:"universe_id"`
	StableID            string           `json:"stable_id"`
	Name                string           `json:"name"`
	Description         string           `json:"description"`
	Population          int64            `json:"population"`
	Food                int64            `json:"food"`
	Energy              int64            `json:"energy"`
	Materials           int64            `json:"materials"`
	Technology          int64            `json:"technology"`
	Stability           int64            `json:"stability"`
	ProductionModifiers engine.Modifiers `json:"production_modifiers"`
	ConsumptionModifiers engine.Modifiers `json:"consumption_modifiers"`
	Position            int              `json:"position"`
	CreatedAt           time.Time        `json:"created_at"`
	UpdatedAt           time.Time        `json:"updated_at"`
}

// Relationship is a directed diplomatic relationship.
type Relationship struct {
	ID              uuid.UUID `json:"id"`
	UniverseID      uuid.UUID `json:"universe_id"`
	SourceFactionID uuid.UUID `json:"source_faction_id"`
	TargetFactionID uuid.UUID `json:"target_faction_id"`
	SourceStableID  string    `json:"source"`
	TargetStableID  string    `json:"target"`
	Score           int64     `json:"score"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// Timeline is a branch of a universe simulation.
type Timeline struct {
	ID               uuid.UUID   `json:"id"`
	UniverseID       uuid.UUID   `json:"universe_id"`
	ParentTimelineID *uuid.UUID  `json:"parent_timeline_id"`
	ForkTick         int64       `json:"fork_tick"`
	BaseTick         int64       `json:"base_tick"`
	Name             string      `json:"name"`
	Description      string      `json:"description"`
	CurrentTick      int64       `json:"current_tick"`
	Config           engine.Rules `json:"config"`
	Status           string      `json:"status"`
	ArchivedAt       *time.Time  `json:"archived_at"`
	CreatedAt        time.Time   `json:"created_at"`
	UpdatedAt        time.Time   `json:"updated_at"`
}

// TimelineEvent is a persisted event plus operational metadata.
type TimelineEvent struct {
	ID         uuid.UUID `json:"-"`
	TimelineID uuid.UUID `json:"-"`
	engine.Event
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Snapshot is a committed simulation state at a tick.
type Snapshot struct {
	ID         uuid.UUID     `json:"-"`
	TimelineID uuid.UUID     `json:"-"`
	Tick       int64         `json:"tick"`
	State      *engine.State `json:"state,omitempty"`
	StateHash  string        `json:"state_hash"`
	CreatedAt  time.Time     `json:"created_at"`
}

// SnapshotMeta is snapshot metadata without the full state.
type SnapshotMeta struct {
	Tick      int64     `json:"tick"`
	StateHash string    `json:"state_hash"`
	CreatedAt time.Time `json:"created_at"`
}

// EventExecution is a persisted event execution record.
type EventExecution struct {
	EventStableID string    `json:"event_stable_id"`
	Tick          int64     `json:"tick"`
	ExecutedAt    time.Time `json:"executed_at"`
}

// Job is an asynchronous or synchronous simulation job.
type Job struct {
	ID              uuid.UUID  `json:"id"`
	TimelineID      uuid.UUID  `json:"timeline_id"`
	UniverseID      uuid.UUID  `json:"universe_id"`
	OwnerID         uuid.UUID  `json:"owner_id"`
	Status          string     `json:"status"`
	StartTick       int64      `json:"start_tick"`
	EndTick         int64      `json:"end_tick"`
	TicksRequested  int        `json:"ticks_requested"`
	TicksCompleted  int        `json:"ticks_completed"`
	ErrorMessage    string     `json:"error_message"`
	CancelRequested bool       `json:"cancel_requested"`
	CreatedAt       time.Time  `json:"created_at"`
	StartedAt       *time.Time `json:"started_at"`
	FinishedAt      *time.Time `json:"finished_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// Share is a read-only sharing link for a universe.
type Share struct {
	ID         uuid.UUID  `json:"id"`
	UniverseID uuid.UUID  `json:"universe_id"`
	Label      string     `json:"label"`
	CreatedAt  time.Time  `json:"created_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
}

// UniverseDetail is the full universe definition used by API responses and exports.
type UniverseDetail struct {
	Universe      Universe       `json:"universe"`
	Factions      []Faction      `json:"factions"`
	Relationships []Relationship `json:"relationships"`
	Timelines     []Timeline     `json:"timelines"`
}
