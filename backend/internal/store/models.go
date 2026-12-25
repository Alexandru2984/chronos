package store

import (
	"chronos/backend/internal/sim"
	"time"
)

type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	DisplayName  string    `json:"display_name"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type Session struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	TokenHash string    `json:"-"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

type Universe struct {
	ID            string          `json:"id"`
	OwnerID       string          `json:"owner_id"`
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	Seed          int64           `json:"seed"`
	SchemaVersion int             `json:"schema_version"`
	Archived      bool            `json:"archived"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
	Access        string          `json:"access"` // "owner" | "read"
	Factions      []sim.Faction   `json:"factions"`
	Relationships []sim.Relationship `json:"relationships"`
	Rules         sim.Rules       `json:"rules"`
	Events        []sim.Event     `json:"events"`
	Timelines     []Timeline      `json:"timelines,omitempty"`
	Shares        []Share         `json:"shares,omitempty"`
	FactionCount  int             `json:"faction_count,omitempty"`
	TimelineCount int             `json:"timeline_count,omitempty"`
}

type Share struct {
	UserID      string `json:"user_id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Permission  string `json:"permission"`
	CreatedAt   time.Time `json:"created_at"`
}

type Timeline struct {
	ID               string    `json:"id"`
	UniverseID       string    `json:"universe_id"`
	ParentTimelineID *string   `json:"parent_timeline_id"`
	ForkTick         int64     `json:"fork_tick"`
	Name             string    `json:"name"`
	Description      string    `json:"description"`
	CurrentTick      int64     `json:"current_tick"`
	Status           string    `json:"status"`
	Rules            sim.Rules `json:"rules"`
	Events           []sim.Event `json:"events,omitempty"`
	HeadHash         string    `json:"head_hash,omitempty"`
	UniverseName     string    `json:"universe_name,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type Snapshot struct {
	TimelineID string    `json:"timeline_id"`
	Tick       int64     `json:"tick"`
	State      sim.State `json:"state"`
	StateHash  string    `json:"state_hash"`
	CreatedAt  time.Time `json:"created_at"`
}

type Job struct {
	ID              string     `json:"id"`
	TimelineID      string     `json:"timeline_id"`
	UserID          string     `json:"user_id"`
	FromTick        int64      `json:"from_tick"`
	TargetTick      int64      `json:"target_tick"`
	Status          string     `json:"status"`
	ProgressedTicks int        `json:"progressed_ticks"`
	LastHash        string     `json:"last_hash"`
	ErrorMessage    string     `json:"error_message,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	StartedAt       *time.Time `json:"started_at,omitempty"`
	FinishedAt      *time.Time `json:"finished_at,omitempty"`
}

type EventExecution struct {
	ID        int64       `json:"id"`
	TimelineID string     `json:"timeline_id"`
	Tick      int64       `json:"tick"`
	EventID   string      `json:"event_id"`
	EventName string      `json:"event_name"`
	Source    string      `json:"source"`
	Effects   []sim.Effect `json:"effects"`
	CreatedAt time.Time   `json:"created_at"`
}
