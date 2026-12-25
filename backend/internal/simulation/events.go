package simulation

import "fmt"

type EventKind string

const (
	EventScheduled  EventKind = "scheduled"
	EventConditional EventKind = "conditional"
)

type EventStatus string

const (
	EventPending   EventStatus = "pending"
	EventExecuted  EventStatus = "executed"
	EventCancelled EventStatus = "cancelled"
)

type EffectOp struct {
	// TargetFaction empty means applies to all factions for faction-targeted ops.
	TargetFaction string `json:"targetFaction,omitempty"`
	Source        string `json:"source,omitempty"`
	Target        string `json:"target,omitempty"`

	FoodDelta       int64  `json:"foodDelta,omitempty"`
	EnergyDelta     int64  `json:"energyDelta,omitempty"`
	MaterialsDelta  int64  `json:"materialsDelta,omitempty"`
	PopulationDelta int64  `json:"populationDelta,omitempty"`
	TechnologyDelta int64  `json:"technologyDelta,omitempty"`
	StabilityDelta  int64  `json:"stabilityDelta,omitempty"`
	RelationshipDelta int64 `json:"relationshipDelta,omitempty"`
	SetRelationshipStatus string `json:"setRelationshipStatus,omitempty"`
}

func (e EffectOp) Validate() error {
	if e.TargetFaction != "" && (e.Source != "" || e.Target != "") {
		// allowed? no, ambiguous
		return fmt.Errorf("effect cannot target both faction and relationship")
	}
	if e.Source != "" || e.Target != "" || e.RelationshipDelta != 0 || e.SetRelationshipStatus != "" {
		if e.Source == "" || e.Target == "" || e.Source == e.Target {
			return fmt.Errorf("relationship effect requires source and target")
		}
		switch e.SetRelationshipStatus {
		case "", "cooperation", "hostility", "neutral":
		default:
			return fmt.Errorf("invalid relationship status")
		}
	}
	// bounds to prevent absurd overflow in single op
	limits := []int64{e.FoodDelta, e.EnergyDelta, e.MaterialsDelta, e.PopulationDelta, e.TechnologyDelta, e.StabilityDelta, e.RelationshipDelta}
	for _, v := range limits {
		if v > 1_000_000_000 || v < -1_000_000_000 {
			return fmt.Errorf("effect delta out of range")
		}
	}
	return nil
}

type Condition struct {
	Op    string      `json:"op,omitempty"`    // and, or, gt,gte,lt,lte,eq,neq
	Args  []Condition `json:"args,omitempty"`
	Field string      `json:"field,omitempty"` // e.g. faction.<key>.stability, tick
	Key   string      `json:"key,omitempty"`   // faction key for convenience
	Value int64       `json:"value,omitempty"`
}

func (c Condition) Validate() error {
	switch c.Op {
	case "", "and", "or":
		for _, a := range c.Args {
			if err := a.Validate(); err != nil {
				return err
			}
		}
		return nil
	case "gt", "gte", "lt", "lte", "eq", "neq":
		if c.Field == "" && c.Key == "" {
			return fmt.Errorf("condition requires field or key")
		}
		return nil
	default:
		return fmt.Errorf("unsupported condition op %q", c.Op)
	}
}

type Event struct {
	ID          string      `json:"id"`
	Key         string      `json:"key"`
	Name        string      `json:"name"`
	Description string      `json:"description,omitempty"`
	Kind        EventKind   `json:"kind"`
	TriggerTick int64       `json:"triggerTick,omitempty"`
	Condition   Condition   `json:"condition,omitempty"`
	Effects     []EffectOp  `json:"effects"`
	Status      EventStatus `json:"status"`
}

func (e Event) Validate() error {
	if e.Key == "" {
		return fmt.Errorf("event key is required")
	}
	switch e.Kind {
	case EventScheduled:
		if e.TriggerTick < 0 {
			return fmt.Errorf("scheduled event triggerTick must be >= 0")
		}
	case EventConditional:
		if err := e.Condition.Validate(); err != nil {
			return err
		}
	default:
		return fmt.Errorf("invalid event kind")
	}
	if len(e.Effects) == 0 {
		return fmt.Errorf("event must have effects")
	}
	for _, ef := range e.Effects {
		if err := ef.Validate(); err != nil {
			return err
		}
	}
	switch e.Status {
	case "", EventPending, EventExecuted, EventCancelled:
	default:
		return fmt.Errorf("invalid event status")
	}
	return nil
}
