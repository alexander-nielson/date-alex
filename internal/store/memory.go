package store

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// MemoryStore implements ThreadStore in memory for local dev and tests.
type MemoryStore struct {
	mu       sync.RWMutex
	threads  map[string]*Thread
	watchers map[string]map[chan *Thread]struct{}
	quotas   map[string]int
}

// NewMemoryStore initializes an empty in-memory ThreadStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		threads:  make(map[string]*Thread),
		watchers: make(map[string]map[chan *Thread]struct{}),
		quotas:   make(map[string]int),
	}
}

func (m *MemoryStore) Create(_ context.Context, t *Thread) error {
	if t == nil || t.ID == "" {
		return fmt.Errorf("thread and thread ID are required")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.threads[t.ID]; exists {
		return fmt.Errorf("thread %q already exists", t.ID)
	}
	m.threads[t.ID] = cloneThread(t)
	return nil
}

func (m *MemoryStore) Get(_ context.Context, id string) (*Thread, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	t, ok := m.threads[id]
	if !ok {
		return nil, ErrNotFound
	}
	return cloneThread(t), nil
}

func (m *MemoryStore) AppendMessage(_ context.Context, id string, note Note) (*Thread, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.threads[id]
	if !ok {
		return nil, ErrNotFound
	}
	if note.SentAt.IsZero() {
		note.SentAt = time.Now().UTC()
	}
	t.Messages = append(t.Messages, note)
	t.UpdatedAt = note.SentAt
	m.notifyLocked(t)
	return cloneThread(t), nil
}

func (m *MemoryStore) UpgradeToSMS(_ context.Context, id string, normalizedPhone string) (*Thread, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.threads[id]
	if !ok {
		return nil, ErrNotFound
	}
	t.Phone = normalizedPhone
	t.ReplyMethod = ReplySMS
	t.UpdatedAt = time.Now().UTC()
	m.notifyLocked(t)
	return cloneThread(t), nil
}

// ConsumeDailyQuota atomically checks and increments per-IP and global daily counters.
func (m *MemoryStore) ConsumeDailyQuota(_ context.Context, ipKey string, ipLimit int, globalKey string, globalLimit int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.quotas == nil {
		m.quotas = make(map[string]int)
	}
	if globalLimit > 0 && m.quotas[globalKey] >= globalLimit {
		return ErrGlobalDailyQuotaExceeded
	}
	if ipLimit > 0 && m.quotas[ipKey] >= ipLimit {
		return ErrIPDailyQuotaExceeded
	}
	if globalKey != "" && globalLimit > 0 {
		m.quotas[globalKey]++
	}
	if ipKey != "" && ipLimit > 0 {
		m.quotas[ipKey]++
	}
	return nil
}

func (m *MemoryStore) notifyLocked(t *Thread) {
	if m.watchers == nil {
		return
	}
	subs := m.watchers[t.ID]
	for ch := range subs {
		cp := cloneThread(t)
		select {
		case ch <- cp:
		default:
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- cp:
			default:
			}
		}
	}
}

// Watch delivers the current thread snapshot and subsequent updates until ctx is cancelled.
func (m *MemoryStore) Watch(ctx context.Context, id string) (<-chan *Thread, error) {
	m.mu.Lock()
	t, ok := m.threads[id]
	if !ok {
		m.mu.Unlock()
		return nil, ErrNotFound
	}
	if m.watchers == nil {
		m.watchers = make(map[string]map[chan *Thread]struct{})
	}
	ch := make(chan *Thread, 1)
	ch <- cloneThread(t)
	subs := m.watchers[id]
	if subs == nil {
		subs = make(map[chan *Thread]struct{})
		m.watchers[id] = subs
	}
	subs[ch] = struct{}{}
	m.mu.Unlock()

	go func() {
		<-ctx.Done()
		m.mu.Lock()
		if cur, exists := m.watchers[id]; exists {
			delete(cur, ch)
			if len(cur) == 0 {
				delete(m.watchers, id)
			}
		}
		close(ch)
		m.mu.Unlock()
	}()

	return ch, nil
}

func (m *MemoryStore) Close() error {
	return nil
}
