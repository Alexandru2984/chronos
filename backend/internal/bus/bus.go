// Package bus provides a small in-memory publish/subscribe broker used for
// Server-Sent Events progress notifications.
package bus

import (
	"sync"
)

// Event is one published notification.
type Event struct {
	Topic string
	Data  []byte
	Done  bool
}

type subscription struct {
	ch chan Event
}

// Broker fans out events to a bounded set of subscribers per topic.
type Broker struct {
	mu     sync.RWMutex
	subs   map[string]map[*subscription]struct{}
	maxSub int
}

// New creates a broker allowing up to maxSub subscribers per topic.
func New(maxSub int) *Broker {
	if maxSub <= 0 {
		maxSub = 32
	}
	return &Broker{subs: map[string]map[*subscription]struct{}{}, maxSub: maxSub}
}

// Subscribe registers a subscriber for a topic and returns its channel plus a
// cleanup function.
func (b *Broker) Subscribe(topic string) (<-chan Event, func()) {
	sub := &subscription{ch: make(chan Event, 128)}
	b.mu.Lock()
	set := b.subs[topic]
	if set == nil {
		set = map[*subscription]struct{}{}
		b.subs[topic] = set
	}
	if len(set) >= b.maxSub {
		b.mu.Unlock()
		// Return a closed channel so callers do not block forever.
		close(sub.ch)
		return sub.ch, func() {}
	}
	set[sub] = struct{}{}
	b.mu.Unlock()
	return sub.ch, func() {
		b.mu.Lock()
		if set, ok := b.subs[topic]; ok {
			delete(set, sub)
			if len(set) == 0 {
				delete(b.subs, topic)
			}
		}
		b.mu.Unlock()
	}
}

// Publish delivers an event to all current subscribers. Slow subscribers never
// block the publisher: if their buffer is full the oldest event is dropped.
func (b *Broker) Publish(ev Event) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for sub := range b.subs[ev.Topic] {
		select {
		case sub.ch <- ev:
		default:
			select {
			case <-sub.ch:
			default:
			}
			select {
			case sub.ch <- ev:
			default:
			}
		}
	}
}
