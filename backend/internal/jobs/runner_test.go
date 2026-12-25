package jobs

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestBrokerPubSubAndNonBlockingSlowConsumer(t *testing.T) {
	b := NewBroker()
	jobID := uuid.New()

	ch1, unsub1 := b.Subscribe(jobID)
	ch2, unsub2 := b.Subscribe(jobID)
	defer unsub1()
	defer unsub2()

	ev := ProgressEvent{
		Type:        "progress",
		JobID:       jobID,
		TimelineID:  uuid.New(),
		Status:      "running",
		StartTick:   0,
		CurrentTick: 1,
		TargetTick:  10,
	}
	b.Publish(ev)

	select {
	case got := <-ch1:
		if got.CurrentTick != 1 {
			t.Fatalf("expected tick 1, got %d", got.CurrentTick)
		}
	case <-time.After(time.Second):
		t.Fatalf("subscriber 1 timed out")
	}

	select {
	case got := <-ch2:
		if got.CurrentTick != 1 {
			t.Fatalf("expected tick 1, got %d", got.CurrentTick)
		}
	case <-time.After(time.Second):
		t.Fatalf("subscriber 2 timed out")
	}

	// Publish more events than buffer capacity (64) without reading ch2; must never block!
	done := make(chan struct{})
	go func() {
		for i := 0; i < 200; i++ {
			b.Publish(ev)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatalf("Publish blocked on slow subscriber")
	}

	unsub1()
	unsub2()
	b.mu.RLock()
	remaining := len(b.subs[jobID])
	b.mu.RUnlock()
	if remaining != 0 {
		t.Fatalf("expected 0 remaining subscribers, got %d", remaining)
	}
}
