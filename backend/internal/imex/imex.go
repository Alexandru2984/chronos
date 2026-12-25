package imex

import (
	"fmt"
	"strings"

	"chronos/backend/internal/domain"
	"chronos/backend/internal/engine"
)

const ExportFormatIdentifier = "chronos.universe.export"

// ValidateExportDocument strictly validates an imported JSON universe document before persistence.
// It rejects malformed metadata, invalid simulation bounds, invalid rules/events, cyclic timeline graphs,
// invalid fork ticks, and tampered snapshot SHA-256 hashes.
func ValidateExportDocument(doc domain.UniverseExportDocument) error {
	if doc.Format != ExportFormatIdentifier {
		return fmt.Errorf("invalid document format %q (expected %q)", doc.Format, ExportFormatIdentifier)
	}
	if doc.SchemaVersion != domain.SchemaVersion {
		return fmt.Errorf("unsupported schema_version %d (expected %d)", doc.SchemaVersion, domain.SchemaVersion)
	}
	name := strings.TrimSpace(doc.Universe.Name)
	if name == "" || len(name) > 120 {
		return fmt.Errorf("universe name must be 1..120 characters")
	}
	if len(doc.Universe.Description) > 4000 {
		return fmt.Errorf("universe description exceeds 4000 characters")
	}

	if err := engine.ValidateFactionsAndRelationships(doc.InitialConfig.Factions, doc.InitialConfig.Relationships); err != nil {
		return fmt.Errorf("initial_config: %w", err)
	}
	if err := engine.ValidateRuleSet(doc.InitialConfig.Rules); err != nil {
		return fmt.Errorf("initial_config.rules: %w", err)
	}

	if len(doc.Timelines) == 0 || len(doc.Timelines) > 200 {
		return fmt.Errorf("document must contain between 1 and 200 timelines")
	}

	byRef := make(map[string]domain.ExportTimeline, len(doc.Timelines))
	rootCount := 0
	for i, tl := range doc.Timelines {
		if strings.TrimSpace(tl.RefID) == "" || len(tl.RefID) > 128 {
			return fmt.Errorf("timelines[%d]: invalid ref_id", i)
		}
		if _, exists := byRef[tl.RefID]; exists {
			return fmt.Errorf("duplicate timeline ref_id %q", tl.RefID)
		}
		if strings.TrimSpace(tl.Name) == "" || len(tl.Name) > 120 {
			return fmt.Errorf("timeline %q name must be 1..120 characters", tl.RefID)
		}
		if tl.ForkTick < 0 || tl.CurrentTick < tl.ForkTick {
			return fmt.Errorf("timeline %q has invalid fork_tick/current_tick (%d / %d)", tl.RefID, tl.ForkTick, tl.CurrentTick)
		}
		if tl.ParentRefID == nil || *tl.ParentRefID == "" {
			if tl.ForkTick != 0 {
				return fmt.Errorf("root timeline %q must have fork_tick == 0", tl.RefID)
			}
			rootCount++
		}
		if err := engine.ValidateRuleSet(tl.Rules); err != nil {
			return fmt.Errorf("timeline %q rules: %w", tl.RefID, err)
		}

		seenEvents := make(map[string]bool, len(tl.Events))
		for _, ev := range tl.Events {
			tev := domain.TimelineEvent{
				ID:          ev.ID,
				Name:        ev.Name,
				Description: ev.Description,
				EventType:   ev.EventType,
				Trigger:     ev.Trigger,
				Effects:     ev.Effects,
				Status:      ev.Status,
			}
			if err := engine.ValidateEvent(tev); err != nil {
				return fmt.Errorf("timeline %q event %q: %w", tl.RefID, ev.ID, err)
			}
			if seenEvents[ev.ID] {
				return fmt.Errorf("timeline %q has duplicate event id %q", tl.RefID, ev.ID)
			}
			seenEvents[ev.ID] = true
		}

		if len(tl.Snapshots) == 0 {
			return fmt.Errorf("timeline %q must include at least one committed snapshot", tl.RefID)
		}
		seenTicks := make(map[int64]bool, len(tl.Snapshots))
		hasCurrentTick := false
		for _, sp := range tl.Snapshots {
			if sp.Tick < 0 || sp.Tick > tl.CurrentTick {
				return fmt.Errorf("timeline %q snapshot tick %d out of range [0, %d]", tl.RefID, sp.Tick, tl.CurrentTick)
			}
			if seenTicks[sp.Tick] {
				return fmt.Errorf("timeline %q has duplicate snapshot at tick %d", tl.RefID, sp.Tick)
			}
			seenTicks[sp.Tick] = true
			if sp.Tick == tl.CurrentTick {
				hasCurrentTick = true
			}
			if sp.State.Tick != sp.Tick {
				return fmt.Errorf("timeline %q snapshot tick mismatch (%d vs state.tick %d)", tl.RefID, sp.Tick, sp.State.Tick)
			}
			if err := engine.ValidateCanonicalWorldState(sp.State); err != nil {
				return fmt.Errorf("timeline %q snapshot[%d]: %w", tl.RefID, sp.Tick, err)
			}
			computedHash, err := engine.ComputeStateHash(sp.State)
			if err != nil {
				return fmt.Errorf("timeline %q snapshot[%d] hash error: %w", tl.RefID, sp.Tick, err)
			}
			if sp.StateHash != computedHash {
				return fmt.Errorf("timeline %q snapshot[%d] state_hash integrity mismatch", tl.RefID, sp.Tick)
			}
		}
		if !hasCurrentTick {
			return fmt.Errorf("timeline %q missing snapshot for current_tick %d", tl.RefID, tl.CurrentTick)
		}

		byRef[tl.RefID] = tl
	}

	if rootCount == 0 {
		return fmt.Errorf("export document must contain at least one root timeline")
	}

	// Verify parent references, fork_tick <= parent.current_tick, and absence of cycles via 3-color DFS.
	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	color := make(map[string]int, len(doc.Timelines))

	var dfs func(ref string) error
	dfs = func(ref string) error {
		color[ref] = visiting
		tl := byRef[ref]
		if tl.ParentRefID != nil && *tl.ParentRefID != "" {
			parentRef := *tl.ParentRefID
			if parentRef == ref {
				return fmt.Errorf("cyclic timeline reference detected: timeline %q references itself", ref)
			}
			parent, ok := byRef[parentRef]
			if !ok {
				return fmt.Errorf("timeline %q references unknown parent_ref_id %q", ref, parentRef)
			}
			if color[parentRef] == visiting {
				return fmt.Errorf("cyclic timeline reference detected involving %q and %q", ref, parentRef)
			}
			if tl.ForkTick > parent.CurrentTick {
				return fmt.Errorf("timeline %q fork_tick %d exceeds parent %q current_tick %d", ref, tl.ForkTick, parentRef, parent.CurrentTick)
			}
			if color[parentRef] == unvisited {
				if err := dfs(parentRef); err != nil {
					return err
				}
			}
		}
		color[ref] = visited
		return nil
	}

	for _, tl := range doc.Timelines {
		if color[tl.RefID] == unvisited {
			if err := dfs(tl.RefID); err != nil {
				return err
			}
		}
	}

	return nil
}
