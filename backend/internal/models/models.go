package models

import "time"

type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	DisplayName  string    `json:"display_name"`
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
	ID            string         `json:"id"`
	OwnerID       string         `json:"owner_id"`
	Name          string         `json:"name"`
	Description   string         `json:"description"`
	Seed          int64          `json:"seed"`
	SchemaVersion int            `json:"schema_version"`
	InitialRules  map[string]any `json:"initial_rules"`
	Archived      bool           `json:"archived"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

type Faction struct {
	ID            string         `json:"id"`
	UniverseID    string         `json:"universe_id"`
	Name          string         `json:"name"`
	Description   string         `json:"description"`
	Population    int64          `json:"population"`
	Food          int64          `json:"food"`
	Energy        int64          `json:"energy"`
	Materials     int64          `json:"materials"`
	Technology    int            `json:"technology"`
	Stability     int            `json:"stability"`
	ProdModifiers map[string]any `json:"prod_modifiers"`
	ConsModifiers map[string]any `json:"cons_modifiers"`
	SortOrder     int            `json:"sort_order"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

type Relationship struct {
	ID              string    `json:"id"`
	UniverseID      string    `json:"universe_id"`
	SourceFactionID string    `json:"source_faction_id"`
	TargetFactionID string    `json:"target_faction_id"`
	Score           int       `json:"score"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type Timeline struct {
	ID          string         `json:"id"`
	UniverseID  string         `json:"universe_id"`
	ParentID    *string        `json:"parent_id"`
	ForkTick    int            `json:"fork_tick"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	CurrentTick int            `json:"current_tick"`
	Rules       map[string]any `json:"rules"`
	Status      string         `json:"status"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

type EventTrigger struct {
	Type      string         `json:"type"` // scheduled | conditional
	Tick      int            `json:"tick,omitempty"`
	Predicate map[string]any `json:"predicate,omitempty"`
}

type EventEffect struct {
	FoodDelta          *int64 `json:"food_delta,omitempty"`
	EnergyDelta        *int64 `json:"energy_delta,omitempty"`
	MaterialsDelta     *int64 `json:"materials_delta,omitempty"`
	PopulationDelta    *int64 `json:"population_delta,omitempty"`
	TechnologyDelta    *int   `json:"technology_delta,omitempty"`
	StabilityDelta     *int   `json:"stability_delta,omitempty"`
	RelationshipDeltas []struct {
		Source string `json:"source"`
		Target string `json:"target"`
		Delta  int    `json:"delta"`
	} `json:"relationship_deltas,omitempty"`
}

type Event struct {
	ID            string         `json:"id"`
	TimelineID    string         `json:"timeline_id"`
	Name          string         `json:"name"`
	Description   string         `json:"description"`
	TriggerType   string         `json:"trigger_type"`
	TriggerConfig map[string]any `json:"trigger_config"`
	EffectConfig  map[string]any `json:"effect_config"`
	OneTime       bool           `json:"one_time"`
	Executed      bool           `json:"executed"`
	ExecutionTick *int           `json:"execution_tick"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

type EventExecution struct {
	ID         string         `json:"id"`
	EventID    string         `json:"event_id"`
	TimelineID string         `json:"timeline_id"`
	Tick       int            `json:"tick"`
	Result     map[string]any `json:"result"`
	ExecutedAt time.Time      `json:"executed_at"`
}

type Snapshot struct {
	ID         string         `json:"id"`
	TimelineID string         `json:"timeline_id"`
	Tick       int            `json:"tick"`
	State      map[string]any `json:"state"`
	StateHash  string         `json:"state_hash"`
	CreatedAt  time.Time      `json:"created_at"`
}

type Job struct {
	ID          string    `json:"id"`
	TimelineID  string    `json:"timeline_id"`
	Status      string    `json:"status"`
	StartTick   int       `json:"start_tick"`
	TargetTicks int       `json:"target_ticks"`
	CurrentTick int       `json:"current_tick"`
	Error       *string   `json:"error"`
	Cancelled   bool      `json:"cancelled"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Share struct {
	ID         string    `json:"id"`
	UniverseID string    `json:"universe_id"`
	UserID     string    `json:"user_id"`
	Permission string    `json:"permission"`
	CreatedAt  time.Time `json:"created_at"`
}
