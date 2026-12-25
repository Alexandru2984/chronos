package store

import (
	"encoding/json"
	"fmt"
	"time"

	"chronos/internal/sim"
)

// User is an account record. PasswordHash never leaves the store layer except
// through dedicated authentication helpers.
type User struct {
	ID           string
	Email        string
	Username     string
	DisplayName  string
	PasswordHash string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Session is a persisted login session.
type Session struct {
	ID         string
	UserID     string
	TokenHash  string
	CSRFToken  string
	ExpiresAt  time.Time
	CreatedAt  time.Time
	LastSeenAt time.Time
	RevokedAt  *time.Time
}

// Universe is an owned simulation template and its operational metadata.
type Universe struct {
	ID            string
	OwnerID       string
	Name          string
	Description   string
	Seed          int64
	SchemaVersion int
	Config        json.RawMessage
	Status        string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Timeline is one branch of a universe's history.
type Timeline struct {
	ID          string
	UniverseID  string
	ParentID    *string
	ForkTick    int64
	Name        string
	Description string
	Seed        int64
	Config      json.RawMessage
	CurrentTick int64
	StateHash   *string
	Status      string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Snapshot is an immutable committed state at one tick.
type Snapshot struct {
	ID         string
	TimelineID string
	Tick       int64
	State      json.RawMessage
	StateHash  string
	CreatedAt  time.Time
}

// EventRecord is a timeline event definition plus its current status.
type EventRecord struct {
	ID            string
	TimelineID    string
	EventID       string
	Name          string
	Description   string
	Trigger       json.RawMessage
	Effects       json.RawMessage
	Enabled       bool
	Status        string
	ExecutionTick *int64
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// ExecutionRecord is an idempotent event execution entry.
type ExecutionRecord struct {
	ID         string
	TimelineID string
	EventID    string
	Tick       int64
	CreatedAt  time.Time
}

// Job is an asynchronous simulation run.
type Job struct {
	ID              string
	TimelineID      string
	RequestedTicks  int64
	Status          string
	CurrentTick     int64
	Error           *string
	CancelRequested bool
	CreatedBy       *string
	CreatedAt       time.Time
	StartedAt       *time.Time
	FinishedAt      *time.Time
}

func decodeConfig(raw []byte) (*sim.SimulationConfig, error) {
	var cfg sim.SimulationConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("decode config: %w", err)
	}
	if err := sim.ValidateConfig(&cfg); err != nil {
		return nil, fmt.Errorf("stored config invalid: %w", err)
	}
	return &cfg, nil
}

func encodeConfig(cfg *sim.SimulationConfig) (json.RawMessage, error) {
	if err := sim.ValidateConfig(cfg); err != nil {
		return nil, err
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func decodeState(raw []byte) (*sim.State, error) {
	var st sim.State
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, fmt.Errorf("decode state: %w", err)
	}
	if st.Tick < 0 {
		return nil, fmt.Errorf("invalid stored tick %d", st.Tick)
	}
	if st.Factions == nil {
		st.Factions = []sim.FactionRuntime{}
	}
	if st.Relationships == nil {
		st.Relationships = []sim.RelationshipState{}
	}
	return &st, nil
}

func encodeState(st *sim.State) (json.RawMessage, error) {
	data, err := json.Marshal(st)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func scanTimePtr(b []byte) *time.Time {
	if len(b) == 0 {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, string(b))
	if err != nil {
		return nil
	}
	return &t
}
