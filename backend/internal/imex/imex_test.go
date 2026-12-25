package imex

import (
	"testing"

	"chronos/backend/internal/domain"
	"chronos/backend/internal/engine"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func buildValidTestExport() domain.UniverseExportDocument {
	factions := []domain.FactionState{
		{ID: "civ-1", Name: "Solaris", Population: 100, Food: 100, Energy: 100, Materials: 100, Technology: 10, Stability: 500},
	}
	initState := engine.BuildInitialWorldState(42, factions, nil)
	_, h0, _ := engine.SerializeCanonical(initState)

	return domain.UniverseExportDocument{
		Format:        ExportFormatIdentifier,
		SchemaVersion: domain.SchemaVersion,
		Universe: domain.ExportUniverseMeta{
			Name:        "Solaris Archive",
			Description: "Portable universe archive",
			Seed:        42,
		},
		InitialConfig: domain.InitialUniverseConfig{
			Factions:      factions,
			Relationships: []domain.RelationshipState{},
			Rules:         engine.DefaultRuleSet(),
		},
		Timelines: []domain.ExportTimeline{
			{
				RefID:       "tl-root",
				ParentRefID: nil,
				ForkTick:    0,
				CurrentTick: 0,
				Name:        "Prime",
				Status:      "active",
				Rules:       engine.DefaultRuleSet(),
				Snapshots: []domain.ExportSnapshot{
					{Tick: 0, StateHash: h0, State: initState},
				},
			},
		},
	}
}

func TestValidateExportDocumentRejectsMalformedCyclicAndTamperedData(t *testing.T) {
	valid := buildValidTestExport()
	require.NoError(t, ValidateExportDocument(valid))

	// 1. Wrong format header
	badFormat := buildValidTestExport()
	badFormat.Format = "unknown.format"
	assert.ErrorContains(t, ValidateExportDocument(badFormat), "invalid document format")

	// 2. Tampered snapshot SHA-256 hash
	tampered := buildValidTestExport()
	tampered.Timelines[0].Snapshots[0].State.Factions[0].Population = 999999
	assert.ErrorContains(t, ValidateExportDocument(tampered), "state_hash integrity mismatch")

	// 3. Out-of-range simulation values
	outOfRange := buildValidTestExport()
	outOfRange.InitialConfig.Factions[0].Stability = 5000
	assert.ErrorContains(t, ValidateExportDocument(outOfRange), "out of range")

	// 4. Cyclic timeline references (A -> B -> A) along with a root timeline
	cyclic := buildValidTestExport()
	pA := "tl-a"
	pB := "tl-b"
	snap := cyclic.Timelines[0].Snapshots[0]
	cyclic.Timelines = append(cyclic.Timelines,
		domain.ExportTimeline{
			RefID:       "tl-a",
			ParentRefID: &pB,
			ForkTick:    0,
			CurrentTick: 0,
			Name:        "Cycle A",
			Rules:       engine.DefaultRuleSet(),
			Snapshots:   []domain.ExportSnapshot{snap},
		},
		domain.ExportTimeline{
			RefID:       "tl-b",
			ParentRefID: &pA,
			ForkTick:    0,
			CurrentTick: 0,
			Name:        "Cycle B",
			Rules:       engine.DefaultRuleSet(),
			Snapshots:   []domain.ExportSnapshot{snap},
		},
	)
	assert.ErrorContains(t, ValidateExportDocument(cyclic), "cyclic timeline reference")

	// 5. Child fork_tick exceeding parent current_tick
	badFork := buildValidTestExport()
	rootRef := "tl-root"
	snap10 := badFork.Timelines[0].Snapshots[0]
	snap10.Tick = 10
	snap10.State.Tick = 10
	snap10.StateHash, _ = engine.ComputeStateHash(snap10.State)
	badFork.Timelines = append(badFork.Timelines, domain.ExportTimeline{
		RefID:       "tl-child",
		ParentRefID: &rootRef,
		ForkTick:    10, // parent current_tick is 0!
		CurrentTick: 10,
		Name:        "Impossible Fork",
		Rules:       engine.DefaultRuleSet(),
		Snapshots:   []domain.ExportSnapshot{snap10},
	})
	assert.ErrorContains(t, ValidateExportDocument(badFork), "exceeds parent")
}
