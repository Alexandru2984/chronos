package repository

import (
	"testing"

	"github.com/chronos/backend/internal/domain"
	"github.com/chronos/backend/internal/engine"
)

func makeValidExportDoc(t *testing.T) ExportDocument {
	t.Helper()
	f := domain.Faction{
		Key: "sol", Name: "Sol", Population: 100, Food: 100, Energy: 100, Materials: 100, Technology: 10, Stability: 500,
	}
	state, err := engine.BuildInitialState(42, []domain.Faction{f}, nil)
	if err != nil {
		t.Fatalf("BuildInitialState: %v", err)
	}
	hash, _, err := engine.ComputeStateHash(state)
	if err != nil {
		t.Fatalf("ComputeStateHash: %v", err)
	}
	return ExportDocument{
		FormatVersion: ExportFormatVersion,
		Universe: ExportUniverse{
			Name:          "Test Import",
			Description:   "Imported universe",
			Seed:          42,
			SchemaVersion: domain.CurrentSchemaVersion,
			InitialConfig: domain.DefaultRuleConfig(),
		},
		Factions: []ExportFaction{
			{Key: f.Key, Name: f.Name, Population: f.Population, Food: f.Food, Energy: f.Energy, Materials: f.Materials, Technology: f.Technology, Stability: f.Stability},
		},
		Timelines: []ExportTimeline{
			{
				Ref:         "root",
				Name:        "Prime",
				ForkTick:    0,
				CurrentTick: 0,
				Config:      domain.DefaultRuleConfig(),
				Status:      "active",
				IsRoot:      true,
				Snapshots: []ExportSnapshot{
					{Tick: 0, State: state, StateHash: hash, Summary: engine.ComputeSummary(state, 0, 0)},
				},
			},
		},
	}
}

func TestValidateExportDocumentRejectsInvalidInputs(t *testing.T) {
	valid := makeValidExportDoc(t)
	if _, err := ValidateExportDocument(valid); err != nil {
		t.Fatalf("expected valid doc to pass, got: %v", err)
	}

	// Unsupported version
	badVer := makeValidExportDoc(t)
	badVer.FormatVersion = 99
	if _, err := ValidateExportDocument(badVer); err == nil {
		t.Fatalf("expected unsupported format_version to fail")
	}

	// Cyclic timelines
	cyclic := makeValidExportDoc(t)
	cyclic.Timelines = append(cyclic.Timelines,
		ExportTimeline{
			Ref: "a", ParentRef: "b", ForkTick: 0, CurrentTick: 0, Name: "A", Config: domain.DefaultRuleConfig(),
			Snapshots: valid.Timelines[0].Snapshots,
		},
		ExportTimeline{
			Ref: "b", ParentRef: "a", ForkTick: 0, CurrentTick: 0, Name: "B", Config: domain.DefaultRuleConfig(),
			Snapshots: valid.Timelines[0].Snapshots,
		},
	)
	if _, err := ValidateExportDocument(cyclic); err == nil {
		t.Fatalf("expected cyclic timelines to be rejected")
	}

	// Invalid fork tick exceeding parent current tick
	badFork := makeValidExportDoc(t)
	badFork.Timelines = append(badFork.Timelines, ExportTimeline{
		Ref: "child", ParentRef: "root", ForkTick: 5, CurrentTick: 5, Name: "Child", Config: domain.DefaultRuleConfig(),
		Snapshots: valid.Timelines[0].Snapshots,
	})
	if _, err := ValidateExportDocument(badFork); err == nil {
		t.Fatalf("expected invalid fork tick > parent current_tick to be rejected")
	}

	// Tampered snapshot state hash
	tampered := makeValidExportDoc(t)
	tampered.Timelines[0].Snapshots[0].StateHash = "0000000000000000000000000000000000000000000000000000000000000000"
	if _, err := ValidateExportDocument(tampered); err == nil {
		t.Fatalf("expected tampered snapshot hash to be rejected")
	}

	// Negative population
	negPop := makeValidExportDoc(t)
	negPop.Factions[0].Population = -5
	if _, err := ValidateExportDocument(negPop); err == nil {
		t.Fatalf("expected negative population to be rejected")
	}
}
