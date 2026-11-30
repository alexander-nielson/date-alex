package store

import (
	"context"
	"fmt"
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

func (f *FirestoreStore) Close() error {
	return f.client.Close()
}
