package engine

import (
	"fmt"

	"chronos/backend/internal/domain"
)

// SimulateTicks runs ticks consecutive deterministic steps starting from initial.
func SimulateTicks(
	initial domain.CanonicalWorldState,
	rules domain.RuleSet,
	events []domain.TimelineEvent,
	ticks int64,
) ([]StepResult, error) {
	if ticks < 0 {
		return nil, fmt.Errorf("ticks must be >= 0")
	}
	results := make([]StepResult, 0, ticks)
	cur := NormalizeWorldState(initial)
	for i := int64(0); i < ticks; i++ {
		res, err := StepTick(cur, rules, events)
		if err != nil {
			return nil, err
		}
		results = append(results, res)
		cur = res.State
	}
	return results, nil
}

// VerifyReplay replays a timeline deterministically from startSnapshot across subsequent snapshots
// and verifies that every recomputed canonical SHA-256 state hash matches the persisted snapshot hash.
func VerifyReplay(
	timelineID string,
	rules domain.RuleSet,
	events []domain.TimelineEvent,
	orderedSnapshots []domain.Snapshot,
) (domain.ReplayVerification, error) {
	if len(orderedSnapshots) == 0 {
		return domain.ReplayVerification{}, fmt.Errorf("no snapshots available for replay verification")
	}
	startSnap := orderedSnapshots[0]
	startHash, err := ComputeStateHash(startSnap.State)
	if err != nil {
		return domain.ReplayVerification{}, err
	}
	if startHash != startSnap.StateHash {
		t := startSnap.Tick
		return domain.ReplayVerification{
			TimelineID:     timelineID,
			FromTick:       startSnap.Tick,
			ToTick:         orderedSnapshots[len(orderedSnapshots)-1].Tick,
			VerifiedTicks:  0,
			Deterministic:  false,
			MismatchTick:   &t,
			ExpectedHash:   startSnap.StateHash,
			RecomputedHash: startHash,
			FinalStateHash: startHash,
		}, nil
	}

	// Ignore executed status from later ticks when replaying from startSnap; rely purely on startSnap.State.ExecutedEventIDs.
	replayEvents := make([]domain.TimelineEvent, len(events))
	for i, ev := range events {
		cp := ev
		if cp.Status == "executed" {
			cp.Status = "pending"
			cp.ExecutedTick = nil
		}
		replayEvents[i] = cp
	}

	cur := NormalizeWorldState(startSnap.State)
	lastHash := startHash
	verified := int64(0)

	for idx := 1; idx < len(orderedSnapshots); idx++ {
		expected := orderedSnapshots[idx]
		if expected.Tick != cur.Tick+1 {
			return domain.ReplayVerification{}, fmt.Errorf("non-contiguous snapshot sequence at tick %d -> %d", cur.Tick, expected.Tick)
		}
		stepRes, err := StepTick(cur, rules, replayEvents)
		if err != nil {
			return domain.ReplayVerification{}, err
		}
		if stepRes.StateHash != expected.StateHash {
			t := expected.Tick
			return domain.ReplayVerification{
				TimelineID:     timelineID,
				FromTick:       startSnap.Tick,
				ToTick:         orderedSnapshots[len(orderedSnapshots)-1].Tick,
				VerifiedTicks:  verified,
				Deterministic:  false,
				MismatchTick:   &t,
				ExpectedHash:   expected.StateHash,
				RecomputedHash: stepRes.StateHash,
				FinalStateHash: stepRes.StateHash,
			}, nil
		}
		cur = stepRes.State
		lastHash = stepRes.StateHash
		verified++
	}

	return domain.ReplayVerification{
		TimelineID:     timelineID,
		FromTick:       startSnap.Tick,
		ToTick:         cur.Tick,
		VerifiedTicks:  verified,
		Deterministic:  true,
		FinalStateHash: lastHash,
	}, nil
}
