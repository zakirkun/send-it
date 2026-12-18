package persistence

import (
	"context"
	"sync"
	"time"
)

// DebouncedSaver persists a bounded-context namespace asynchronously off the caller's hot mutex.
// Multiple mutations inside the debounce window coalesce into a single atomic SaveNamespace write.
type DebouncedSaver struct {
	namespace string
	backend   StateBackend
	exportFn  func() ([]byte, error)
	debounce  time.Duration

	mu      sync.Mutex
	dirty   bool
	closed  bool
	notify  chan struct{}
	stopCh  chan struct{}
	doneCh  chan struct{}
	started bool
}

// NewDebouncedSaver creates and starts a background coalescing saver for a module namespace.
func NewDebouncedSaver(namespace string, backend StateBackend, exportFn func() ([]byte, error), debounce time.Duration) *DebouncedSaver {
	if debounce <= 0 {
		debounce = 150 * time.Millisecond
	}
	s := &DebouncedSaver{
		namespace: namespace,
		backend:   backend,
		exportFn:  exportFn,
		debounce:  debounce,
		notify:    make(chan struct{}, 1),
		stopCh:    make(chan struct{}),
		doneCh:    make(chan struct{}),
	}
	if backend != nil && backend.BackendName() != "memory" {
		s.started = true
		go s.loop()
	} else {
		close(s.doneCh)
	}
	return s
}

// MarkDirty schedules an asynchronous snapshot write without blocking the caller's mutex.
func (s *DebouncedSaver) MarkDirty() {
	if s == nil || !s.started {
		return
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.dirty = true
	s.mu.Unlock()

	select {
	case s.notify <- struct{}{}:
	default:
	}
}

// Flush synchronously exports and persists the current snapshot to the StateBackend.
func (s *DebouncedSaver) Flush(ctx context.Context) error {
	if s == nil || s.backend == nil || s.backend.BackendName() == "memory" || s.exportFn == nil {
		return nil
	}
	s.mu.Lock()
	s.dirty = false
	s.mu.Unlock()

	raw, err := s.exportFn()
	if err != nil || len(raw) == 0 {
		return err
	}
	saveCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return s.backend.SaveNamespace(saveCtx, s.namespace, raw)
}

// Close flushes any pending dirty state and stops the background goroutine cleanly.
func (s *DebouncedSaver) Close(ctx context.Context) error {
	if s == nil || !s.started {
		return nil
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()

	close(s.stopCh)
	<-s.doneCh
	return s.Flush(ctx)
}

func (s *DebouncedSaver) loop() {
	defer close(s.doneCh)
	for {
		select {
		case <-s.stopCh:
			return
		case <-s.notify:
			timer := time.NewTimer(s.debounce)
			select {
			case <-s.stopCh:
				timer.Stop()
				return
			case <-timer.C:
			}
			_ = s.Flush(context.Background())
		}
	}
}
