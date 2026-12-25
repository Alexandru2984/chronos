package jobs

import (
	"context"
	"fmt"
	"sync"

	"github.com/chronos/chronos/internal/store"
)

type Runner func(ctx context.Context, jobID string) error

type Manager struct {
	mu      sync.Mutex
	sem     chan struct{}
	store   *store.Store
	cancel  map[string]context.CancelFunc
	running map[string]bool
}

func NewManager(s *store.Store, workers int) *Manager {
	if workers < 1 {
		workers = 1
	}
	return &Manager{
		sem:     make(chan struct{}, workers),
		store:   s,
		cancel:  map[string]context.CancelFunc{},
		running: map[string]bool{},
	}
}

func (m *Manager) Start(ctx context.Context, jobID string, run Runner) error {
	m.mu.Lock()
	if m.running[jobID] {
		m.mu.Unlock()
		return fmt.Errorf("job already running")
	}
	m.running[jobID] = true
	runCtx, cancel := context.WithCancel(ctx)
	m.cancel[jobID] = cancel
	m.mu.Unlock()

	go func() {
		m.sem <- struct{}{}
		defer func() { <-m.sem }()
		defer func() {
			m.mu.Lock()
			delete(m.cancel, jobID)
			delete(m.running, jobID)
			m.mu.Unlock()
		}()
		if err := run(runCtx, jobID); err != nil {
			// runner should update job status; log
			_ = err
		}
	}()
	return nil
}

func (m *Manager) Cancel(jobID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, ok := m.cancel[jobID]; ok {
		c()
	}
}

func (m *Manager) IsRunning(jobID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running[jobID]
}
