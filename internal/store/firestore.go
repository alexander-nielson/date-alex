package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// FirestoreStore persists threads in GCP Firestore Native Mode using ADC.
type FirestoreStore struct {
	client     *firestore.Client
	collection string
}

// NewFirestoreStore connects to Firestore using Application Default Credentials.
func NewFirestoreStore(ctx context.Context, projectID, databaseID, collection string) (*FirestoreStore, error) {
	if databaseID == "" {
		databaseID = "(default)"
	}
	if collection == "" {
		collection = "threads"
	}
	client, err := firestore.NewClientWithDatabase(ctx, projectID, databaseID)
	if err != nil {
		return nil, fmt.Errorf("create firestore client: %w", err)
	}
	return &FirestoreStore{
		client:     client,
		collection: collection,
	}, nil
}

func (f *FirestoreStore) docRef(id string) *firestore.DocumentRef {
	return f.client.Collection(f.collection).Doc(id)
}

func (f *FirestoreStore) Create(ctx context.Context, t *Thread) error {
	if t == nil || t.ID == "" {
		return fmt.Errorf("thread and thread ID are required")
	}
	if _, err := f.docRef(t.ID).Create(ctx, t); err != nil {
		return fmt.Errorf("firestore create thread: %w", err)
	}
	return nil
}

func (f *FirestoreStore) Get(ctx context.Context, id string) (*Thread, error) {
	snap, err := f.docRef(id).Get(ctx)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("firestore get thread: %w", err)
	}
	var t Thread
	if err := snap.DataTo(&t); err != nil {
		return nil, fmt.Errorf("decode thread: %w", err)
	}
	return &t, nil
}

func (f *FirestoreStore) AppendMessage(ctx context.Context, id string, note Note) (*Thread, error) {
	if note.SentAt.IsZero() {
		note.SentAt = time.Now().UTC()
	}
	var updated *Thread
	err := f.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		ref := f.docRef(id)
		snap, err := tx.Get(ref)
		if err != nil {
			if status.Code(err) == codes.NotFound {
				return ErrNotFound
			}
			return err
		}
		var t Thread
		if err := snap.DataTo(&t); err != nil {
			return err
		}
		t.Messages = append(t.Messages, note)
		t.UpdatedAt = note.SentAt
		if err := tx.Update(ref, []firestore.Update{
			{Path: "messages", Value: t.Messages},
			{Path: "updated_at", Value: t.UpdatedAt},
		}); err != nil {
			return err
		}
		updated = &t
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (f *FirestoreStore) UpgradeToSMS(ctx context.Context, id string, normalizedPhone string) (*Thread, error) {
	var updated *Thread
	err := f.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		ref := f.docRef(id)
		snap, err := tx.Get(ref)
		if err != nil {
			if status.Code(err) == codes.NotFound {
				return ErrNotFound
			}
			return err
		}
		var t Thread
		if err := snap.DataTo(&t); err != nil {
			return err
		}
		now := time.Now().UTC()
		t.Phone = normalizedPhone
		t.ReplyMethod = ReplySMS
		t.UpdatedAt = now
		if err := tx.Update(ref, []firestore.Update{
			{Path: "phone", Value: normalizedPhone},
			{Path: "reply_method", Value: ReplySMS},
			{Path: "updated_at", Value: now},
		}); err != nil {
			return err
		}
		updated = &t
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

type quotaDoc struct {
	Count     int       `firestore:"count"`
	UpdatedAt time.Time `firestore:"updated_at"`
	ExpiresAt time.Time `firestore:"expires_at"`
}

func (f *FirestoreStore) quotaCollection() string {
	if f.collection == "threads" {
		return "rate_limits"
	}
	return strings.TrimSuffix(f.collection, "threads") + "rate_limits"
}

// ConsumeDailyQuota atomically checks and increments per-IP and global daily submission counters in Firestore.
func (f *FirestoreStore) ConsumeDailyQuota(ctx context.Context, ipKey string, ipLimit int, globalKey string, globalLimit int) error {
	col := f.client.Collection(f.quotaCollection())
	ipRef := col.Doc(ipKey)
	globalRef := col.Doc(globalKey)
	now := time.Now().UTC()
	expiresAt := now.Add(48 * time.Hour)

	return f.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		globalCount := 0
		if globalLimit > 0 && globalKey != "" {
			snap, err := tx.Get(globalRef)
			if err != nil {
				if status.Code(err) != codes.NotFound {
					return err
				}
			} else {
				var q quotaDoc
				if err := snap.DataTo(&q); err != nil {
					return err
				}
				globalCount = q.Count
			}
			if globalCount >= globalLimit {
				return ErrGlobalDailyQuotaExceeded
			}
		}

		ipCount := 0
		if ipLimit > 0 && ipKey != "" {
			snap, err := tx.Get(ipRef)
			if err != nil {
				if status.Code(err) != codes.NotFound {
					return err
				}
			} else {
				var q quotaDoc
				if err := snap.DataTo(&q); err != nil {
					return err
				}
				ipCount = q.Count
			}
			if ipCount >= ipLimit {
				return ErrIPDailyQuotaExceeded
			}
		}

		if globalLimit > 0 && globalKey != "" {
			if err := tx.Set(globalRef, quotaDoc{
				Count:     globalCount + 1,
				UpdatedAt: now,
				ExpiresAt: expiresAt,
			}); err != nil {
				return err
			}
		}
		if ipLimit > 0 && ipKey != "" {
			if err := tx.Set(ipRef, quotaDoc{
				Count:     ipCount + 1,
				UpdatedAt: now,
				ExpiresAt: expiresAt,
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

// Watch streams Firestore document snapshots for thread id until ctx is cancelled.
func (f *FirestoreStore) Watch(ctx context.Context, id string) (<-chan *Thread, error) {
	it := f.docRef(id).Snapshots(ctx)
	ch := make(chan *Thread, 1)

	go func() {
		defer close(ch)
		defer it.Stop()
		for {
			snap, err := it.Next()
			if err != nil || !snap.Exists() {
				return
			}
			var t Thread
			if err := snap.DataTo(&t); err != nil {
				continue
			}
			select {
			case ch <- &t:
			default:
				select {
				case <-ch:
				default:
				}
				select {
				case ch <- &t:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	return ch, nil
}

func (f *FirestoreStore) Close() error {
	return f.client.Close()
}
