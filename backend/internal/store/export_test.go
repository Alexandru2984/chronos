package store

import (
	"testing"

	"github.com/chronos-sim/chronos/internal/sim"
)

func TestValidateExportDocRejectsCyclesAndInvalidValues(t *testing.T) {
	cfg := sim.DefaultConfig()
	base := UniverseExportDoc{
		SchemaVersion: sim.SchemaVersion,
		Universe: ExportUniverseMetadata{
			Name:          "Test",
			Seed:          1,
			InitialConfig: cfg,
		},
		Timelines: []ExportTimeline{
			{
				ExportKey:        "root",
				IsRoot:           true,
				Name:             "Root",
				ForkTick:         0,
				CurrentTick:      5,
				SimulationConfig: cfg,
				Status:           "active",
			},
		},
	}

	if _, err := ValidateExportDoc(base); err != nil {
		t.Fatalf("expected valid doc to pass, got: %v", err)
	}

	// Cyclic reference
	cyclic := base
	aKey, bKey := "a", "b"
	cyclic.Timelines = append(cyclic.Timelines,
		ExportTimeline{ExportKey: "a", ParentExportKey: &bKey, Name: "A", SimulationConfig: cfg},
		ExportTimeline{ExportKey: "b", ParentExportKey: &aKey, Name: "B", SimulationConfig: cfg},
	)
	if _, err := ValidateExportDoc(cyclic); err == nil {
		t.Fatalf("expected cyclic reference to be rejected")
	}

	// Invalid fork tick > parent current tick
	rootKey := "root"
	badFork := base
	badFork.Timelines = append(badFork.Timelines,
		ExportTimeline{ExportKey: "child", ParentExportKey: &rootKey, ForkTick: 10, CurrentTick: 10, Name: "Child", SimulationConfig: cfg},
	)
	if _, err := ValidateExportDoc(badFork); err == nil {
		t.Fatalf("expected fork_tick > parent current_tick to be rejected")
	}

	// Negative faction population
	badFaction := base
	badFaction.Timelines[0].Factions = []sim.Faction{
		{
			StableKey:            "f1",
			Name:                 "F1",
			Population:           -5,
			ProductionModifiers:  sim.DefaultProductionModifiers(),
			ConsumptionModifiers: sim.DefaultConsumptionModifiers(),
		},
	}
	if _, err := ValidateExportDoc(badFaction); err == nil {
		t.Fatalf("expected negative population to be rejected")
	}
}
