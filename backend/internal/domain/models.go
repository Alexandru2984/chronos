package domain

import (
	"encoding/json"
	"time"
)

// SchemaVersion is the canonical schema version for simulation state and exports.
const SchemaVersion = 1

// MaxSimulationValue bounds user-supplied resource/population inputs to prevent overflow abuse.
const MaxSimulationValue int64 = 1_000_000_000_000_000 // 10^15

// User represents an authenticated Chronos account.
type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	Username     string    `json:"username"`
	DisplayName  string    `json:"display_name"`
	PasswordHash string    `json:"-"`
	Theme        string    `json:"theme"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Session represents an active user session. Plaintext tokens are never persisted.
type Session struct {
	ID        string     `json:"id"`
	UserID    string     `json:"user_id"`
	TokenHash string     `json:"-"`
	UserAgent string     `json:"user_agent,omitempty"`
	IPAddress string     `json:"ip_address,omitempty"`
	ExpiresAt time.Time  `json:"expires_at"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

// ResourceModifiers defines per-faction additive basis-point modifiers (0 = +0%, 2500 = +25%, -2500 = -25%).
type ResourceModifiers struct {
	FoodBps      int64 `json:"food_bps"`
	EnergyBps    int64 `json:"energy_bps"`
	MaterialsBps int64 `json:"materials_bps"`
}

// FactionState is the canonical simulation state of a civilization/faction.
// Field order is fixed for deterministic canonical JSON serialization.
type FactionState struct {
	ID                   string            `json:"id"`
	Name                 string            `json:"name"`
	Description          string            `json:"description,omitempty"`
	Population           int64             `json:"population"`
	Food                 int64             `json:"food"`
	Energy               int64             `json:"energy"`
	Materials            int64             `json:"materials"`
	Technology           int64             `json:"technology"`
	Stability            int64             `json:"stability"`
	Shortage             bool              `json:"shortage"`
	ProductionModifiers  ResourceModifiers `json:"production_modifiers"`
	ConsumptionModifiers ResourceModifiers `json:"consumption_modifiers"`
}

// CanonicalFaction is used exclusively inside CanonicalWorldState to exclude non-simulation prose like Description.
type CanonicalFaction struct {
	ID                   string            `json:"id"`
	Name                 string            `json:"name"`
	Population           int64             `json:"population"`
	Food                 int64             `json:"food"`
	Energy               int64             `json:"energy"`
	Materials            int64             `json:"materials"`
	Technology           int64             `json:"technology"`
	Stability            int64             `json:"stability"`
	Shortage             bool              `json:"shortage"`
	ProductionModifiers  ResourceModifiers `json:"production_modifiers"`
	ConsumptionModifiers ResourceModifiers `json:"consumption_modifiers"`
}

// RelationshipState represents a directed or bilateral diplomatic stance from Source to Target.
type RelationshipState struct {
	SourceFactionID string `json:"source_faction_id"`
	TargetFactionID string `json:"target_faction_id"`
	Score           int64  `json:"score"`  // -100 to 100
	Status          string `json:"status"` // "cooperative", "neutral", "hostile"
}

// CanonicalWorldState is the deterministic, metadata-free simulation state hashed via SHA-256.
type CanonicalWorldState struct {
	SchemaVersion    int                 `json:"schema_version"`
	Tick             int64               `json:"tick"`
	Seed             int64               `json:"seed"`
	Factions         []CanonicalFaction  `json:"factions"`
	Relationships    []RelationshipState `json:"relationships"`
	ExecutedEventIDs []string            `json:"executed_event_ids"`
}

// BaseRules holds global simulation parameters in integer basis points (10000 bps = 1.0 unit per pop, or 100%).
type BaseRules struct {
	FoodProductionBps            int64 `json:"food_production_bps"`
	FoodConsumptionBps           int64 `json:"food_consumption_bps"`
	EnergyProductionBps          int64 `json:"energy_production_bps"`
	EnergyConsumptionBps         int64 `json:"energy_consumption_bps"`
	MaterialsProductionBps       int64 `json:"materials_production_bps"`
	MaterialsConsumptionBps      int64 `json:"materials_consumption_bps"`
	PopulationGrowthBps          int64 `json:"population_growth_bps"`
	ShortagePopulationDeclineBps int64 `json:"shortage_population_decline_bps"`
	ShortageStabilityPenalty     int64 `json:"shortage_stability_penalty"`
	NormalStabilityRecovery      int64 `json:"normal_stability_recovery"`
	TechProductionModifierBps    int64 `json:"tech_production_modifier_bps"`
	TechConsumptionReductionBps  int64 `json:"tech_consumption_reduction_bps"`
}

// ConditionNode represents either a logical group (AND / OR) or a leaf field comparison.
type ConditionNode struct {
	// Composite group fields
	LogicalOp  string          `json:"logical_op,omitempty"` // "AND" | "OR"
	Conditions []ConditionNode `json:"conditions,omitempty"`

	// Leaf predicate fields
	Field     string `json:"field,omitempty"`
	Operator  string `json:"operator,omitempty"` // "gt", "gte", "lt", "lte", "eq", "neq"
	Value     int64  `json:"value,omitempty"`
	FactionID string `json:"faction_id,omitempty"` // Optional specific faction ID for global/event evaluation
}

// RuleModifierAction adjusts an effective simulation rule parameter for matching factions on a tick.
type RuleModifierAction struct {
	Parameter string `json:"parameter"` // Whitelisted BaseRules field name
	Operation string `json:"operation"` // "add" | "set"
	Value     int64  `json:"value"`
}

// ConditionalRule is a validated declarative rule with stable ID and explicit integer priority.
type ConditionalRule struct {
	ID          string               `json:"id"`
	Name        string               `json:"name"`
	Description string               `json:"description,omitempty"`
	Priority    int                  `json:"priority"`
	Enabled     bool                 `json:"enabled"`
	Condition   ConditionNode        `json:"condition"`
	Actions     []RuleModifierAction `json:"actions"`
}

// RuleSet combines base simulation rates with prioritized declarative conditional rules.
type RuleSet struct {
	BaseRules        BaseRules         `json:"base_rules"`
	ConditionalRules []ConditionalRule `json:"conditional_rules"`
}

// EventTrigger configures either a scheduled tick trigger or a conditional predicate trigger.
type EventTrigger struct {
	TargetTick int64          `json:"target_tick,omitempty"` // Used when EventType == "scheduled"
	MinTick    int64          `json:"min_tick,omitempty"`    // Optional earliest tick for conditional events
	OneTime    bool           `json:"one_time"`              // One-time execution guarantee for conditional events
	Condition  *ConditionNode `json:"condition,omitempty"`   // Used when EventType == "conditional"
}

// EventEffect describes an atomic state mutation applied when an event executes.
type EventEffect struct {
	Type            string `json:"type"`                        // "food_delta", "energy_delta", "materials_delta", "population_delta", "technology_delta", "stability_delta", "relationship_delta"
	TargetFactionID string `json:"target_faction_id,omitempty"` // Specific faction ID or "*" for all factions
	SourceFactionID string `json:"source_faction_id,omitempty"` // Used for "relationship_delta"
	Delta           int64  `json:"delta"`
	RandomVariance  int64  `json:"random_variance,omitempty"` // Optional deterministic seed-driven jitter >= 0
}

// TimelineEvent represents a scheduled or conditional event attached to a timeline.
type TimelineEvent struct {
	ID           string        `json:"id"` // Stable identifier within timeline (e.g., "evt-drought-50")
	RecordID     string        `json:"record_id,omitempty"`
	TimelineID   string        `json:"timeline_id"`
	Name         string        `json:"name"`
	Description  string        `json:"description"`
	EventType    string        `json:"event_type"` // "scheduled" | "conditional"
	Trigger      EventTrigger  `json:"trigger"`
	Effects      []EventEffect `json:"effects"`
	Status       string        `json:"status"` // "pending" | "executed" | "cancelled"
	ExecutedTick *int64        `json:"executed_tick,omitempty"`
	CreatedAt    time.Time     `json:"created_at"`
}

// EventExecutionRecord persists historical proof that an event fired at a specific tick.
type EventExecutionRecord struct {
	ID           string        `json:"id"`
	TimelineID   string        `json:"timeline_id"`
	EventID      string        `json:"event_id"`
	EventName    string        `json:"event_name"`
	EventType    string        `json:"event_type"`
	ExecutedTick int64         `json:"executed_tick"`
	Effects      []EventEffect `json:"effects"`
	CreatedAt    time.Time     `json:"created_at"`
}

// InitialUniverseConfig bundles the initial world definition of a universe.
type InitialUniverseConfig struct {
	Factions      []FactionState      `json:"factions"`
	Relationships []RelationshipState `json:"relationships"`
	Rules         RuleSet             `json:"rules"`
}

// Universe represents a top-level fictional universe container.
type Universe struct {
	ID              string                `json:"id"`
	OwnerID         string                `json:"owner_id"`
	OwnerUsername   string                `json:"owner_username,omitempty"`
	Name            string                `json:"name"`
	Description     string                `json:"description"`
	Seed            int64                 `json:"seed"`
	SchemaVersion   int                   `json:"schema_version"`
	IsArchived      bool                  `json:"is_archived"`
	IsSharedPublic  bool                  `json:"is_shared_public"` // Read-only sharing for authenticated peers if enabled or via explicit share list
	InitialConfig   InitialUniverseConfig `json:"initial_config"`
	TimelineCount   int                   `json:"timeline_count"`
	AccessRole      string                `json:"access_role,omitempty"` // "owner" | "viewer"
	CreatedAt       time.Time             `json:"created_at"`
	UpdatedAt       time.Time             `json:"updated_at"`
}

// UniverseShare grants read-only access to another user account.
type UniverseShare struct {
	ID                string    `json:"id"`
	UniverseID        string    `json:"universe_id"`
	SharedWithUserID  string    `json:"shared_with_user_id"`
	SharedWithEmail   string    `json:"shared_with_email,omitempty"`
	SharedWithName    string    `json:"shared_with_username,omitempty"`
	Permission        string    `json:"permission"` // "readonly"
	CreatedAt         time.Time `json:"created_at"`
}

// Timeline represents a root or branched historical timeline within a universe.
type Timeline struct {
	ID               string    `json:"id"`
	UniverseID       string    `json:"universe_id"`
	ParentTimelineID *string   `json:"parent_timeline_id"`
	ForkTick         int64     `json:"fork_tick"`
	Name             string    `json:"name"`
	Description      string    `json:"description"`
	CurrentTick      int64     `json:"current_tick"`
	Rules            RuleSet   `json:"rules"`
	Status           string    `json:"status"` // "active" | "archived"
	LatestStateHash  string    `json:"latest_state_hash,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// Snapshot stores the committed canonical world state at a specific tick.
type Snapshot struct {
	ID         string              `json:"id"`
	TimelineID string              `json:"timeline_id"`
	Tick       int64               `json:"tick"`
	State      CanonicalWorldState `json:"state"`
	StateJSON  json.RawMessage     `json:"-"`
	StateHash  string              `json:"state_hash"`
	CreatedAt  time.Time           `json:"created_at"`
}

// SnapshotSummary is a lightweight snapshot row for timeline scrubbing and charts.
type SnapshotSummary struct {
	Tick             int64 `json:"tick"`
	StateHash        string `json:"state_hash"`
	TotalPopulation  int64 `json:"total_population"`
	TotalFood        int64 `json:"total_food"`
	TotalEnergy      int64 `json:"total_energy"`
	TotalMaterials   int64 `json:"total_materials"`
	AverageTech      int64 `json:"average_technology"`
	AverageStability int64 `json:"average_stability"`
	ShortageCount    int   `json:"shortage_count"`
	ExecutedEvents   int   `json:"executed_events"`
}

// SimulationJob tracks synchronous or asynchronous tick advancement on a timeline.
type SimulationJob struct {
	ID             string     `json:"id"`
	TimelineID     string     `json:"timeline_id"`
	UniverseID     string     `json:"universe_id"`
	CreatedBy      string     `json:"created_by"`
	StartTick      int64      `json:"start_tick"`
	TargetTick     int64      `json:"target_tick"`
	CurrentTick    int64      `json:"current_tick"`
	RequestedTicks int64      `json:"requested_ticks"`
	CompletedTicks int64      `json:"completed_ticks"`
	Status         string     `json:"status"` // "queued" | "running" | "completed" | "cancelled" | "failed"
	ErrorMessage   string     `json:"error_message,omitempty"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// ReplayVerification summarizes the outcome of deterministic replay verification.
type ReplayVerification struct {
	TimelineID      string `json:"timeline_id"`
	FromTick        int64  `json:"from_tick"`
	ToTick          int64  `json:"to_tick"`
	VerifiedTicks   int64  `json:"verified_ticks"`
	Deterministic   bool   `json:"deterministic"`
	MismatchTick    *int64 `json:"mismatch_tick,omitempty"`
	ExpectedHash    string `json:"expected_hash,omitempty"`
	RecomputedHash  string `json:"recomputed_hash,omitempty"`
	FinalStateHash  string `json:"final_state_hash"`
}

// MetricDelta captures absolute and mathematically safe percentage differences.
type MetricDelta struct {
	Baseline          int64    `json:"baseline"`
	Value             int64    `json:"value"`
	AbsoluteDiff      int64    `json:"absolute_diff"`
	PercentageDiff    *float64 `json:"percentage_diff"` // nil when baseline == 0 (never NaN/Inf)
	PercentageDefined bool     `json:"percentage_defined"`
}

// TimelineComparisonEntry contains metrics and deltas for one timeline in a comparison.
type TimelineComparisonEntry struct {
	TimelineID       string                    `json:"timeline_id"`
	TimelineName     string                    `json:"timeline_name"`
	ParentTimelineID *string                   `json:"parent_timeline_id"`
	ForkTick         int64                     `json:"fork_tick"`
	CurrentTick      int64                     `json:"current_tick"`
	InspectedTick    int64                     `json:"inspected_tick"`
	StateHash        string                    `json:"state_hash"`
	DivergenceTick   *int64                    `json:"divergence_tick"` // Last tick with identical state hash to baseline, or nil if diverged at 0
	DivergenceReason string                    `json:"divergence_reason,omitempty"`
	Population       MetricDelta               `json:"population"`
	Food             MetricDelta               `json:"food"`
	Energy           MetricDelta               `json:"energy"`
	Materials        MetricDelta               `json:"materials"`
	Technology       MetricDelta               `json:"technology"`
	Stability        MetricDelta               `json:"stability"`
	ExecutedEvents   MetricDelta               `json:"executed_events"`
	CurrentTickDelta MetricDelta               `json:"current_tick_delta"`
	RecentExecutions []EventExecutionRecord    `json:"recent_executions"`
	Factions         map[string]CanonicalFaction `json:"factions"`
}

// FactionSideBySide compares a single stable faction ID across all selected timelines.
type FactionSideBySide struct {
	FactionID   string                      `json:"faction_id"`
	FactionName string                      `json:"faction_name"`
	PerTimeline []FactionTimelineComparison `json:"per_timeline"`
}

// FactionTimelineComparison holds one timeline's values and deltas for a specific faction.
type FactionTimelineComparison struct {
	TimelineID string      `json:"timeline_id"`
	Present    bool        `json:"present"`
	Shortage   bool        `json:"shortage"`
	Population MetricDelta `json:"population"`
	Food       MetricDelta `json:"food"`
	Energy     MetricDelta `json:"energy"`
	Materials  MetricDelta `json:"materials"`
	Technology MetricDelta `json:"technology"`
	Stability  MetricDelta `json:"stability"`
}

// ComparisonTimeSeriesPoint holds per-tick values keyed by timeline ID for historical charting.
type ComparisonTimeSeriesPoint struct {
	Tick       int64            `json:"tick"`
	Population map[string]int64 `json:"population"`
	Food       map[string]int64 `json:"food"`
	Energy     map[string]int64 `json:"energy"`
	Materials  map[string]int64 `json:"materials"`
	Technology map[string]int64 `json:"technology"`
	Stability  map[string]int64 `json:"stability"`
}

// ComparisonResult is the full payload returned by POST /api/v1/compare.
type ComparisonResult struct {
	BaselineTimelineID string                      `json:"baseline_timeline_id"`
	RequestedTick      *int64                      `json:"requested_tick,omitempty"`
	Timelines          []TimelineComparisonEntry   `json:"timelines"`
	FactionComparisons []FactionSideBySide         `json:"faction_comparisons"`
	Series             []ComparisonTimeSeriesPoint `json:"series"`
}

// ExportTimeline represents a timeline in a portable versioned export document.
type ExportTimeline struct {
	RefID       string                 `json:"ref_id"`
	ParentRefID *string                `json:"parent_ref_id"`
	ForkTick    int64                  `json:"fork_tick"`
	CurrentTick int64                  `json:"current_tick"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Status      string                 `json:"status"`
	Rules       RuleSet                `json:"rules"`
	Events      []ExportEvent          `json:"events"`
	Executions  []ExportEventExecution `json:"executions"`
	Snapshots   []ExportSnapshot       `json:"snapshots"`
}

// ExportEvent represents a portable scheduled or conditional event without DB/auth metadata.
type ExportEvent struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Description  string        `json:"description"`
	EventType    string        `json:"event_type"`
	Trigger      EventTrigger  `json:"trigger"`
	Effects      []EventEffect `json:"effects"`
	Status       string        `json:"status"`
	ExecutedTick *int64        `json:"executed_tick,omitempty"`
}

// ExportEventExecution represents a portable event execution record.
type ExportEventExecution struct {
	EventID      string        `json:"event_id"`
	EventName    string        `json:"event_name"`
	EventType    string        `json:"event_type"`
	ExecutedTick int64         `json:"executed_tick"`
	Effects      []EventEffect `json:"effects"`
}

// ExportSnapshot represents a portable canonical snapshot with verifiable SHA-256 hash.
type ExportSnapshot struct {
	Tick      int64               `json:"tick"`
	StateHash string              `json:"state_hash"`
	State     CanonicalWorldState `json:"state"`
}

// UniverseExportDocument is the versioned portable JSON document for import/export.
type UniverseExportDocument struct {
	Format        string                `json:"format"` // "chronos.universe.export"
	SchemaVersion int                   `json:"schema_version"`
	Universe      ExportUniverseMeta    `json:"universe"`
	InitialConfig InitialUniverseConfig `json:"initial_config"`
	Timelines     []ExportTimeline      `json:"timelines"`
}

// ExportUniverseMeta contains credential-free universe metadata.
type ExportUniverseMeta struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Seed        int64  `json:"seed"`
}
