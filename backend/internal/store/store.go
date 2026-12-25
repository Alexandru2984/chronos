package store

import (
	"context"
	"errors"

	"chronos/backend/internal/domain"
)

var (
	ErrNotFound            = errors.New("resource not found")
	ErrConflict            = errors.New("resource conflict")
	ErrForbidden           = errors.New("access forbidden")
	ErrActiveJobExists     = errors.New("an active simulation job is already queued or running for this timeline")
	ErrJobCancelled        = errors.New("simulation job was cancelled")
	ErrTimelineHasChildren = errors.New("cannot delete timeline while child timelines depend on it")
	ErrValidation          = errors.New("validation failed")
)

// CommitTickInput bundles all atomic mutations for committing a single simulation tick.
type CommitTickInput struct {
	JobID      string
	TimelineID string
	Tick       int64
	State      domain.CanonicalWorldState
	StateJSON  []byte
	StateHash  string
	Executions []domain.EventExecutionRecord
}

// Store defines the authoritative transactional persistence contract for Chronos.
type Store interface {
	Ping(ctx context.Context) error
	Close()

	// Users & Sessions
	CreateUser(ctx context.Context, user domain.User) (domain.User, error)
	GetUserByEmail(ctx context.Context, email string) (domain.User, error)
	GetUserByUsername(ctx context.Context, username string) (domain.User, error)
	GetUserByID(ctx context.Context, id string) (domain.User, error)
	UpdateUserProfile(ctx context.Context, userID, displayName, theme string) (domain.User, error)
	UpdateUserPassword(ctx context.Context, userID, newPasswordHash, keepTokenHash string) error

	CreateSession(ctx context.Context, sess domain.Session) error
	GetSessionAndUser(ctx context.Context, tokenHash string) (domain.Session, domain.User, error)
	RevokeSession(ctx context.Context, tokenHash string) error

	// Universes & Sharing
	CreateUniverse(ctx context.Context, u domain.Universe, rootTimelineName string) (domain.Universe, domain.Timeline, error)
	ListUniversesForUser(ctx context.Context, userID string, includeArchived bool) ([]domain.Universe, error)
	GetUniverseForUser(ctx context.Context, universeID, userID string) (domain.Universe, error)
	UpdateUniverse(ctx context.Context, universeID, userID string, upd UniverseUpdate) (domain.Universe, error)
	DuplicateUniverse(ctx context.Context, universeID, userID, newName string) (domain.Universe, domain.Timeline, error)
	DeleteUniverse(ctx context.Context, universeID, userID string) error

	ListUniverseShares(ctx context.Context, universeID, ownerID string) ([]domain.UniverseShare, error)
	AddUniverseShare(ctx context.Context, universeID, ownerID, targetIdentifier string) (domain.UniverseShare, error)
	RemoveUniverseShare(ctx context.Context, universeID, ownerID, shareID string) error

	// Timelines & Branching
	ListTimelinesByUniverse(ctx context.Context, universeID, userID string) ([]domain.Timeline, error)
	CreateRootTimeline(ctx context.Context, universeID, userID, name, description string, rules *domain.RuleSet) (domain.Timeline, error)
	GetTimelineForUser(ctx context.Context, timelineID, userID string) (domain.Timeline, string, error) // returns timeline and accessRole ("owner"|"viewer")
	UpdateTimeline(ctx context.Context, timelineID, userID string, upd TimelineUpdate) (domain.Timeline, error)
	DeleteTimeline(ctx context.Context, timelineID, userID string) error
	ForkTimeline(ctx context.Context, parentTimelineID, userID string, req ForkRequest) (domain.Timeline, error)

	// Snapshots
	ListSnapshotSummaries(ctx context.Context, timelineID, userID string) ([]domain.SnapshotSummary, error)
	ListSnapshotsRange(ctx context.Context, timelineID, userID string, fromTick, toTick int64) ([]domain.Snapshot, error)
	GetSnapshotAtTick(ctx context.Context, timelineID, userID string, tick int64) (domain.Snapshot, error)

	// Events
	ListTimelineEvents(ctx context.Context, timelineID, userID string) ([]domain.TimelineEvent, error)
	CreateTimelineEvent(ctx context.Context, timelineID, userID string, ev domain.TimelineEvent) (domain.TimelineEvent, error)
	DeleteTimelineEvent(ctx context.Context, timelineID, userID, eventID string) error
	ListEventExecutions(ctx context.Context, timelineID, userID string) ([]domain.EventExecutionRecord, error)

	// Simulation Jobs & Worker Execution
	CreateSimulationJob(ctx context.Context, timelineID, userID string, ticks int64) (domain.SimulationJob, error)
	GetSimulationJobForUser(ctx context.Context, jobID, userID string) (domain.SimulationJob, error)
	GetSimulationJobInternal(ctx context.Context, jobID string) (domain.SimulationJob, error)
	RequestCancelJob(ctx context.Context, jobID, userID string) (domain.SimulationJob, error)

	// Worker-internal lifecycle methods
	LoadWorkerTimelineContext(ctx context.Context, timelineID string) (domain.Timeline, domain.Snapshot, []domain.TimelineEvent, error)
	MarkJobRunning(ctx context.Context, jobID string) (domain.SimulationJob, error)
	CommitSimulationTick(ctx context.Context, in CommitTickInput) (domain.SimulationJob, error)
	MarkJobTerminal(ctx context.Context, jobID, status, errMsg string) (domain.SimulationJob, error)
	RecoverIncompleteJobs(ctx context.Context) ([]domain.SimulationJob, error)

	// Import & Export
	BuildExportDocument(ctx context.Context, universeID, userID string) (domain.UniverseExportDocument, error)
	ImportUniverseDocument(ctx context.Context, userID string, doc domain.UniverseExportDocument) (domain.Universe, error)
}

// UniverseUpdate holds optional fields for PATCH /api/v1/universes/:id.
type UniverseUpdate struct {
	Name           *string
	Description    *string
	Seed           *int64
	IsArchived     *bool
	IsSharedPublic *bool
	InitialConfig  *domain.InitialUniverseConfig
}

// TimelineUpdate holds optional fields for PATCH /api/v1/timelines/:id.
type TimelineUpdate struct {
	Name        *string
	Description *string
	Status      *string // "active" | "archived"
	Rules       *domain.RuleSet
}

// ForkRequest describes a timeline branching operation at an exact committed historical tick.
type ForkRequest struct {
	Name          string
	Description   string
	ForkTick      int64
	RulesOverride *domain.RuleSet
	InitialEvents []domain.TimelineEvent
}
