package store

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestThreadIDGenerationAndValidation(t *testing.T) {
	seen := make(map[string]struct{}, 32)
	for i := 0; i < 32; i++ {
		id, err := NewThreadID()
		if err != nil {
			t.Fatalf("NewThreadID() error: %v", err)
		}
		if !IsValidThreadID(id) {
			t.Fatalf("IsValidThreadID(%q) = false", id)
		}
		if _, dup := seen[id]; dup {
			t.Fatalf("duplicate thread ID generated: %q", id)
		}
		seen[id] = struct{}{}
	}

	for _, invalid := range []string{"", "too-short", "invalid/char+value==", "9fK3mP8xQ2vL7nR4aB1cD2eEXTRA"} {
		if IsValidThreadID(invalid) {
			t.Errorf("IsValidThreadID(%q) = true, want false", invalid)
		}
	}
}

func TestMemoryStoreCRUDAndConcurrency(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()
	defer s.Close()

	id, err := NewThreadID()
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	created := &Thread{
		ID:          id,
		Type:        ThreadPoem,
		CreatedAt:   now,
		UpdatedAt:   now,
		ReplyMethod: ReplyScroll,
		Messages: []Note{
			{Author: "visitor", Body: "Roses are obsidian...", SentAt: now},
		},
	}

	if err := s.Create(ctx, created); err != nil {
		t.Fatalf("Create() error: %v", err)
	}
	if err := s.Create(ctx, created); err == nil {
		t.Fatal("expected duplicate Create() to fail")
	}

	got, err := s.Get(ctx, id)
	if err != nil {
		t.Fatalf("Get() error: %v", err)
	}
	if got.ID != id || len(got.Messages) != 1 {
		t.Fatalf("unexpected Get() thread: %+v", got)
	}

	// Mutating returned slice must not mutate store state
	got.Messages[0].Body = "tampered"
	got2, _ := s.Get(ctx, id)
	if got2.Messages[0].Body != "Roses are obsidian..." {
		t.Fatal("store leaked internal slice reference")
	}

	if _, err := s.Get(ctx, "missing-id"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing Get() err = %v, want ErrNotFound", err)
	}

	// Concurrent replies
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.AppendMessage(ctx, id, Note{Author: "alex", Body: "Reply", SentAt: time.Now().UTC()})
			if err != nil {
				t.Errorf("AppendMessage() error: %v", err)
			}
		}()
	}
	wg.Wait()

	afterReplies, err := s.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(afterReplies.Messages) != 11 {
		t.Fatalf("Messages len = %d, want 11", len(afterReplies.Messages))
	}

	upgraded, err := s.UpgradeToSMS(ctx, id, "+15550191234")
	if err != nil {
		t.Fatalf("UpgradeToSMS() error: %v", err)
	}
	if upgraded.ReplyMethod != ReplySMS || upgraded.Phone != "+15550191234" {
		t.Fatalf("unexpected upgraded thread: %+v", upgraded)
	}
}

func TestMemoryStoreWatch(t *testing.T) {
	s := NewMemoryStore()
	defer s.Close()

	id, err := NewThreadID()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := s.Create(context.Background(), &Thread{
		ID:          id,
		Type:        ThreadMessage,
		CreatedAt:   now,
		UpdatedAt:   now,
		ReplyMethod: ReplyScroll,
		Messages:    []Note{{Author: "visitor", Body: "Initial", SentAt: now}},
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Watch(context.Background(), "missing-id"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing Watch() err = %v, want ErrNotFound", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ch, err := s.Watch(ctx, id)
	if err != nil {
		t.Fatalf("Watch() error: %v", err)
	}

	select {
	case snap := <-ch:
		if len(snap.Messages) != 1 || snap.Messages[0].Body != "Initial" {
			t.Fatalf("unexpected initial snapshot: %+v", snap)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for initial snapshot")
	}

	if _, err := s.AppendMessage(context.Background(), id, Note{Author: "alex", Body: "Live reply", SentAt: now.Add(time.Second)}); err != nil {
		t.Fatalf("AppendMessage() error: %v", err)
	}

	select {
	case snap := <-ch:
		if len(snap.Messages) != 2 || snap.Messages[1].Body != "Live reply" {
			t.Fatalf("unexpected updated snapshot: %+v", snap)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for live update")
	}

	cancel()
	select {
	case _, ok := <-ch:
		if ok {
			t.Fatal("expected channel to close after context cancel")
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for watcher channel to close")
	}
}

func TestMemoryStoreDailyQuota(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()
	defer s.Close()

	// IP A allowed 2 times; 3rd rejected with ErrIPDailyQuotaExceeded without bumping global counter
	if err := s.ConsumeDailyQuota(ctx, "ip_a", 2, "global_day", 3); err != nil {
		t.Fatalf("first consume ip_a failed: %v", err)
	}
	if err := s.ConsumeDailyQuota(ctx, "ip_a", 2, "global_day", 3); err != nil {
		t.Fatalf("second consume ip_a failed: %v", err)
	}
	if err := s.ConsumeDailyQuota(ctx, "ip_a", 2, "global_day", 3); !errors.Is(err, ErrIPDailyQuotaExceeded) {
		t.Fatalf("third consume ip_a err = %v, want ErrIPDailyQuotaExceeded", err)
	}

	// IP B gets the 3rd global slot; next fails with ErrGlobalDailyQuotaExceeded
	if err := s.ConsumeDailyQuota(ctx, "ip_b", 2, "global_day", 3); err != nil {
		t.Fatalf("first consume ip_b failed: %v", err)
	}
	if err := s.ConsumeDailyQuota(ctx, "ip_b", 2, "global_day", 3); !errors.Is(err, ErrGlobalDailyQuotaExceeded) {
		t.Fatalf("fourth global consume err = %v, want ErrGlobalDailyQuotaExceeded", err)
	}
}
