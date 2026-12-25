package jobs

import (
	"sync"

	"github.com/google/uuid"

	"chronos/internal/store"
)

// Broker delivers in-process job progress notifications to SSE subscribers.
type Broker struct {
	mu   sync.Mutex
	subs map[uuid.UUID]map[chan store.Job]struct{}
}

// NewBroker creates a job notification broker.
func NewBroker() *Broker {
	return &Broker{subs: make(map[uuid.UUID]map[chan store.Job]struct{})}
}

// Subscribe registers a listener for job updates. Cancel must be called when done.
func (b *Broker) Subscribe(jobID uuid.UUID) (<-chan store.Job, func()) {
	ch := make(chan store.Job, 16)
	b.mu.Lock()
	if b.subs[jobID] == nil {
		b.subs[jobID] = make(map[chan store.Job]struct{})
	}
	b.subs[jobID][ch] = struct{}{}
	b.mu.Unlock()
	cancel := func() {
		b.mu.Lock()
		if m, ok := b.subs[jobID]; ok {
			if _, exists := m[ch]; exists {
				delete(m, ch)
				close(ch)
			}
			if len(m) == 0 {
				delete(b.subs, jobID)
			}
		}
		b.mu.Unlock()
	}
	return ch, cancel
}

// Publish sends a job update to all subscribers without blocking.
func (b *Broker) Publish(job store.Job) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.subs[job.ID] {
		select {
		case ch <- job:
		default:
		}
	}
}
