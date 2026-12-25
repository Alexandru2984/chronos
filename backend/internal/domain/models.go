package domain

import (
	"time"

	"github.com/google/uuid"
)

const CurrentSchemaVersion = 1

type User struct {
	ID          uuid.UUID `json:"id"`
	Email       string    `json:"email"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	PasswordHash string   `json:"-"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Session struct {
	ID            uuid.UUID `json:"id"`
	UserID        uuid.UUID `json:"user_id"`
	TokenHash     string    `json:"-"`
	CSRFTokenHash string    `json:"-"`
	UserAgent     string    `json:"user_agent"`
	IPAddress     string    `json:"ip_address"`
	ExpiresAt     time.Time `json:"expires_at"`
	CreatedAt     time.Time `json:"created_at"`
	LastSeenAt    time.Time `json:"last_seen_at"`
}

type ProductionModifiers struct {
	FoodBps      int64 `json:"food_bps"`
	EnergyBps    int64 `json:"energy_bps"`
	MaterialsBps int64 `json:"materials_bps"`
}

type ConsumptionModifiers struct {
	FoodBps   int64 `json:"food_bps"`
	EnergyBps int64 `json:"energy_bps"`
}

type RuleConfig struct {
	FoodProductionPerPop        int64 `json:"food_production_per_pop"`
	FoodConsumptionPerPop       int64 `json:"food_consumption_per_pop"`
	EnergyProductionPerPop      int64 `json:"energy_production_per_pop"`
	EnergyConsumptionPerPop     int64 `json:"energy_consumption_per_pop"`
	MaterialsProductionNum      int64 `json:"materials_production_num"`
	MaterialsProductionDen      int64 `json:"materials_production_den"`
	PopulationGrowthBps         int64 `json:"population_growth_bps"`
	ShortagePopulationDeclineBps int64 `json:"shortage_population_decline_bps"`
	ShortageStabilityPenalty    int64 `json:"shortage_stability_penalty"`
	NormalStabilityRecovery     int64 `json:"normal_stability_recovery"`
	TechProductionBonusBps      int64 `json:"tech_production_bonus_bps"`
	TechConsumptionModifierBps  int64 `json:"tech_consumption_modifier_bps"`
}

func DefaultRuleConfig() RuleConfig {
	return RuleConfig{
		FoodProductionPerPop:         2,
		FoodConsumptionPerPop:        1,
		EnergyProductionPerPop:       1,
		EnergyConsumptionPerPop:      1,
		MaterialsProductionNum:       1,
		MaterialsProductionDen:       10,
		PopulationGrowthBps:          100,
		ShortagePopulationDeclineBps: 200,
		ShortageStabilityPenalty:     20,
		NormalStabilityRecovery:      5,
		TechProductionBonusBps:       0,
		TechConsumptionModifierBps:   0,
	}
}

type Universe struct {
	ID            uuid.UUID  `json:"id"`
	OwnerID       uuid.UUID  `json:"owner_id"`
	Name          string     `json:"name"`
	Description   string     `json:"description"`
	Seed          int64      `json:"seed"`
	SchemaVersion int        `json:"schema_version"`
	InitialConfig RuleConfig `json:"initial_config"`
	IsArchived    bool       `json:"is_archived"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	AccessRole    string     `json:"access_role,omitempty"` // "owner" or "read"
}

type UniverseShare struct {
	ID                uuid.UUID  `json:"id"`
	UniverseID        uuid.UUID  `json:"universe_id"`
	SharedWithUserID  *uuid.UUID `json:"shared_with_user_id,omitempty"`
	SharedWithEmail   string     `json:"shared_with_email,omitempty"`
	SharedWithName    string     `json:"shared_with_name,omitempty"`
	ShareTokenHash    string     `json:"-"`
	ShareToken        string     `json:"share_token,omitempty"` // Only returned on creation
	Label             string     `json:"label"`
	Permission        string     `json:"permission"`
	CreatedBy         uuid.UUID  `json:"created_by"`
	CreatedAt         time.Time  `json:"created_at"`
	RevokedAt         *time.Time `json:"revoked_at,omitempty"`
}

type Faction struct {
	ID                   uuid.UUID            `json:"id"`
	UniverseID           uuid.UUID            `json:"universe_id"`
	Key                  string               `json:"key"`
	Name                 string               `json:"name"`
	Description          string               `json:"description"`
	Population           int64                `json:"population"`
	Food                 int64                `json:"food"`
	Energy               int64                `json:"energy"`
	Materials            int64                `json:"materials"`
	Technology           int64                `json:"technology"`
	Stability            int64                `json:"stability"`
	ProductionModifiers  ProductionModifiers  `json:"production_modifiers"`
	ConsumptionModifiers ConsumptionModifiers `json:"consumption_modifiers"`
	CreatedAt            time.Time            `json:"created_at"`
	UpdatedAt            time.Time            `json:"updated_at"`
}

type Relationship struct {
	ID               uuid.UUID `json:"id"`
	UniverseID       uuid.UUID `json:"universe_id"`
	SourceFactionKey string    `json:"source_faction_key"`
	TargetFactionKey string    `json:"target_faction_key"`
	Score            int64     `json:"score"`
	Status           string    `json:"status"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type Timeline struct {
	ID               uuid.UUID  `json:"id"`
	UniverseID       uuid.UUID  `json:"universe_id"`
	ParentTimelineID *uuid.UUID `json:"parent_timeline_id,omitempty"`
	ForkTick         int64      `json:"fork_tick"`
	Name             string     `json:"name"`
	Description      string     `json:"description"`
	CurrentTick      int64      `json:"current_tick"`
	Config           RuleConfig `json:"config"`
	Status           string     `json:"status"`
	IsRoot           bool       `json:"is_root"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// Condition represents a validated declarative predicate AST node.
// Either Logic ("and"/"or") with Children is set, OR leaf Field + Op + Value is set.
type Condition struct {
	Logic            string      `json:"logic,omitempty"`
	Children         []Condition `json:"children,omitempty"`
	Field            string      `json:"field,omitempty"`
	Op               string      `json:"op,omitempty"`
	Value            int64       `json:"value,omitempty"`
	FactionKey       string      `json:"faction_key,omitempty"`
	TargetFactionKey string      `json:"target_faction_key,omitempty"`
}

type RuleEffect struct {
	TargetFactionKey         string `json:"target_faction_key,omitempty"` // "" or "all" applies to matched faction
	FoodProductionBpsDelta   int64  `json:"food_production_bps_delta,omitempty"`
	EnergyProductionBpsDelta int64  `json:"energy_production_bps_delta,omitempty"`
	MaterialsProductionBpsDelta int64 `json:"materials_production_bps_delta,omitempty"`
	FoodConsumptionBpsDelta  int64  `json:"food_consumption_bps_delta,omitempty"`
	EnergyConsumptionBpsDelta int64 `json:"energy_consumption_bps_delta,omitempty"`
	PopulationGrowthBpsDelta int64  `json:"population_growth_bps_delta,omitempty"`
	ShortageDeclineBpsDelta  int64  `json:"shortage_decline_bps_delta,omitempty"`
	StabilityPenaltyDelta    int64  `json:"stability_penalty_delta,omitempty"`
	StabilityRecoveryDelta   int64  `json:"stability_recovery_delta,omitempty"`
	TechnologyDelta          int64  `json:"technology_delta,omitempty"`
}

type SimulationRule struct {
	ID          uuid.UUID  `json:"id"`
	UniverseID  uuid.UUID  `json:"universe_id"`
	TimelineID  *uuid.UUID `json:"timeline_id,omitempty"`
	Key         string     `json:"key"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Priority    int        `json:"priority"`
	Enabled     bool       `json:"enabled"`
	Condition   Condition  `json:"condition"`
	Effect      RuleEffect `json:"effect"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type EventEffect struct {
	Type             string `json:"type"` // food_delta, energy_delta, materials_delta, population_delta, technology_delta, stability_delta, relationship_delta
	TargetFactionKey string `json:"target_faction_key"` // faction key or "all" (for non-relationship effects)
	SourceFactionKey string `json:"source_faction_key,omitempty"` // required for relationship_delta
	Value            int64  `json:"value"`
}

type TimelineEvent struct {
	ID            uuid.UUID     `json:"id"`
	TimelineID    uuid.UUID     `json:"timeline_id"`
	Key           string        `json:"key"`
	Name          string        `json:"name"`
	Description   string        `json:"description"`
	EventType     string        `json:"event_type"` // "scheduled" or "conditional"
	ScheduledTick *int64        `json:"scheduled_tick,omitempty"`
	Condition     *Condition    `json:"condition,omitempty"`
	OneTime       bool          `json:"one_time"`
	Priority      int           `json:"priority"`
	Effects       []EventEffect `json:"effects"`
	Status        string        `json:"status"` // "pending", "executed", "disabled"
	ExecutedTick  *int64        `json:"executed_tick,omitempty"`
	CreatedAt     time.Time     `json:"created_at"`
	UpdatedAt     time.Time     `json:"updated_at"`
}

type EventExecution struct {
	ID             uuid.UUID     `json:"id"`
	TimelineID     uuid.UUID     `json:"timeline_id"`
	EventID        uuid.UUID     `json:"event_id"`
	EventKey       string        `json:"event_key"`
	EventName      string        `json:"event_name"`
	EventType      string        `json:"event_type"`
	Tick           int64         `json:"tick"`
	EffectsApplied []EventEffect `json:"effects_applied"`
	CreatedAt      time.Time     `json:"created_at"`
}

// Canonical simulation state structs (free of DB UUIDs and wall-clock timestamps).

type FactionState struct {
	Key                  string               `json:"key"`
	Name                 string               `json:"name"`
	Population           int64                `json:"population"`
	Food                 int64                `json:"food"`
	Energy               int64                `json:"energy"`
	Materials            int64                `json:"materials"`
	Technology           int64                `json:"technology"`
	Stability            int64                `json:"stability"`
	ProductionModifiers  ProductionModifiers  `json:"production_modifiers"`
	ConsumptionModifiers ConsumptionModifiers `json:"consumption_modifiers"`
}

type RelationshipState struct {
	SourceFactionKey string `json:"source_faction_key"`
	TargetFactionKey string `json:"target_faction_key"`
	Score            int64  `json:"score"`
	Status           string `json:"status"`
}

type SimulationState struct {
	SchemaVersion     int                 `json:"schema_version"`
	Tick              int64               `json:"tick"`
	Seed              int64               `json:"seed"`
	RNGState          uint64              `json:"rng_state"`
	Factions          []FactionState      `json:"factions"`
	Relationships     []RelationshipState `json:"relationships"`
	ExecutedEventKeys []string            `json:"executed_event_keys"`
}

type SnapshotSummary struct {
	TotalPopulation  int64 `json:"total_population"`
	TotalFood        int64 `json:"total_food"`
	TotalEnergy      int64 `json:"total_energy"`
	TotalMaterials   int64 `json:"total_materials"`
	AvgTechnology    int64 `json:"avg_technology"`
	AvgStability     int64 `json:"avg_stability"`
	FactionCount     int64 `json:"faction_count"`
	ShortageCount    int64 `json:"shortage_count"`
	EventsExecuted   int64 `json:"events_executed"`
}

type Snapshot struct {
	ID         uuid.UUID       `json:"id"`
	TimelineID uuid.UUID       `json:"timeline_id"`
	Tick       int64           `json:"tick"`
	State      SimulationState `json:"state"`
	StateHash  string          `json:"state_hash"`
	Summary    SnapshotSummary `json:"summary"`
	CreatedAt  time.Time       `json:"created_at"`
}

type SnapshotMetadata struct {
	ID         uuid.UUID       `json:"id"`
	TimelineID uuid.UUID       `json:"timeline_id"`
	Tick       int64           `json:"tick"`
	StateHash  string          `json:"state_hash"`
	Summary    SnapshotSummary `json:"summary"`
	CreatedAt  time.Time       `json:"created_at"`
}

type SimulationJob struct {
	ID              uuid.UUID  `json:"id"`
	TimelineID      uuid.UUID  `json:"timeline_id"`
	UserID          uuid.UUID  `json:"user_id"`
	StartTick       int64      `json:"start_tick"`
	TargetTick      int64      `json:"target_tick"`
	CurrentTick     int64      `json:"current_tick"`
	TicksRequested  int64      `json:"ticks_requested"`
	Status          string     `json:"status"` // queued, running, completed, cancelled, failed
	ErrorMessage    string     `json:"error_message"`
	CancelRequested bool       `json:"cancel_requested"`
	CreatedAt       time.Time  `json:"created_at"`
	StartedAt       *time.Time `json:"started_at,omitempty"`
	CompletedAt     *time.Time `json:"completed_at,omitempty"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func RelationshipStatusFromScore(score int64) string {
	switch {
	case score >= 60:
		return "allied"
	case score >= 20:
		return "cooperative"
	case score > -20:
		return "neutral"
	case score > -60:
		return "tense"
	default:
		return "hostile"
	}
}
