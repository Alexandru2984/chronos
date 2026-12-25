package store

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type User struct {
	ID           uuid.UUID `json:"id"`
	Email        string    `json:"email"`
	DisplayName  string    `json:"displayName"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type Session struct {
	ID        uuid.UUID  `json:"id"`
	UserID    uuid.UUID  `json:"userId"`
	TokenHash string     `json:"-"`
	CreatedAt time.Time  `json:"createdAt"`
	ExpiresAt time.Time  `json:"expiresAt"`
	RevokedAt *time.Time `json:"revokedAt,omitempty"`
}

type Universe struct {
	ID            uuid.UUID       `json:"id"`
	OwnerID       uuid.UUID       `json:"ownerId"`
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	Seed          int64           `json:"seed"`
	SchemaVersion int             `json:"schemaVersion"`
	IsArchived    bool            `json:"isArchived"`
	Config        json.RawMessage `json:"config"`
	CreatedAt     time.Time       `json:"createdAt"`
	UpdatedAt     time.Time       `json:"updatedAt"`
}

type Faction struct {
	ID                  uuid.UUID       `json:"id"`
	UniverseID          uuid.UUID       `json:"universeId"`
	Key                 string          `json:"key"`
	Name                string          `json:"name"`
	Description         string          `json:"description"`
	Population          int64           `json:"population"`
	Food                int64           `json:"food"`
	Energy              int64           `json:"energy"`
	Materials           int64           `json:"materials"`
	Technology          int             `json:"technology"`
	Stability           int             `json:"stability"`
	ProductionModifiers json.RawMessage `json:"productionModifiers"`
	ConsumptionModifiers json.RawMessage `json:"consumptionModifiers"`
	CreatedAt           time.Time       `json:"createdAt"`
	UpdatedAt           time.Time       `json:"updatedAt"`
}

type Relationship struct {
	ID              uuid.UUID `json:"id"`
	UniverseID      uuid.UUID `json:"universeId"`
	SourceFactionID uuid.UUID `json:"sourceFactionId"`
	TargetFactionID uuid.UUID `json:"targetFactionId"`
	Score           int       `json:"score"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type Timeline struct {
	ID               uuid.UUID       `json:"id"`
	UniverseID       uuid.UUID       `json:"universeId"`
	ParentTimelineID *uuid.UUID      `json:"parentTimelineId,omitempty"`
	ForkTick         *int64          `json:"forkTick,omitempty"`
	Name             string          `json:"name"`
	Description      string          `json:"description"`
	CurrentTick      int64           `json:"currentTick"`
	Status           string          `json:"status"`
	Config           json.RawMessage `json:"config"`
	CreatedAt        time.Time       `json:"createdAt"`
	UpdatedAt        time.Time       `json:"updatedAt"`
}

type Event struct {
	ID            uuid.UUID       `json:"id"`
	TimelineID    uuid.UUID       `json:"timelineId"`
	Key           string          `json:"key"`
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	Kind          string          `json:"kind"`
	Trigger       json.RawMessage `json:"trigger"`
	Effect        json.RawMessage `json:"effect"`
	Status        string          `json:"status"`
	ScheduledTick *int64          `json:"scheduledTick,omitempty"`
	ExecutedTick  *int64          `json:"executedTick,omitempty"`
	CreatedAt     time.Time       `json:"createdAt"`
	UpdatedAt     time.Time       `json:"updatedAt"`
}

type Snapshot struct {
	ID         uuid.UUID       `json:"id"`
	TimelineID uuid.UUID       `json:"timelineId"`
	Tick       int64           `json:"tick"`
	State      json.RawMessage `json:"state"`
	StateHash  string          `json:"stateHash"`
	CreatedAt  time.Time       `json:"createdAt"`
}

type SimulationJob struct {
	ID             uuid.UUID  `json:"id"`
	TimelineID     uuid.UUID  `json:"timelineId"`
	RequestedBy    uuid.UUID  `json:"requestedBy"`
	Status         string     `json:"status"`
	TargetTicks    int64      `json:"targetTicks"`
	CompletedTicks int64      `json:"completedTicks"`
	StartTick      int64      `json:"startTick"`
	FinalTick      *int64     `json:"finalTick,omitempty"`
	Error          *string    `json:"error,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	StartedAt      *time.Time `json:"startedAt,omitempty"`
	FinishedAt     *time.Time `json:"finishedAt,omitempty"`
	UpdatedAt      time.Time  `json:"updatedAt"`
}
