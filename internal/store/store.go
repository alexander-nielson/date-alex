package store

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"time"
)

var (
	ErrNotFound                 = errors.New("thread not found")
	ErrIPDailyQuotaExceeded     = errors.New("ip daily submission limit reached")
	ErrGlobalDailyQuotaExceeded = errors.New("global daily submission limit reached")
)

type ThreadType string

const (
	ThreadDateRequest ThreadType = "date_request"
	ThreadPoem        ThreadType = "poem"
	ThreadMessage     ThreadType = "message"
)

type ReplyMethod string

const (
	ReplySMS    ReplyMethod = "sms"
	ReplyEmail  ReplyMethod = "email"
	ReplyScroll ReplyMethod = "scroll" // Anonymous bookmarkable link
)

// Thread mirrors the Firestore `threads` document schema.
type Thread struct {
	ID        string     `firestore:"id"`
	Type      ThreadType `firestore:"type"`
	CreatedAt time.Time  `firestore:"created_at"`
	UpdatedAt time.Time  `firestore:"updated_at"`

	// Sender Details
	SenderName  string      `firestore:"sender_name,omitempty"`
	ReplyMethod ReplyMethod `firestore:"reply_method"`
	Phone       string      `firestore:"phone,omitempty"`      // Normalized E.164 if ReplySMS
	Email       string      `firestore:"email,omitempty"`      // Validated if ReplyEmail
	SocialURL   string      `firestore:"social_url,omitempty"` // Optional "put a face to the name" link
	Interests   []string    `firestore:"interests,omitempty"`

	// Date Builder Fields (populated when Type == "date_request")
	DateTier      string   `firestore:"date_tier,omitempty"`      // "first_date" | "cozy_home"
	DateChoice    string   `firestore:"date_choice,omitempty"`    // Curated slug or "custom"/"cozy-custom"
	DateSpot      string   `firestore:"date_spot,omitempty"`      // Specific venue/spot for multi-option dates
	CustomIdea    string   `firestore:"custom_idea,omitempty"`
	FoodChoice    string   `firestore:"food_choice,omitempty"`    // Optional dinner/brunch spot
	DessertChoice string   `firestore:"dessert_choice,omitempty"` // Optional sweet treat add-on
	Availability  []string `firestore:"availability,omitempty"`
	PreferredDay  string   `firestore:"preferred_day,omitempty"`
	ExtraContext  string   `firestore:"extra_context,omitempty"`

	// Conversation History (Initial poem/note + Secret Scroll replies)
	Messages []Note `firestore:"messages"`
}

// Note represents a single message inside a Thread conversation.
type Note struct {
	Author string    `firestore:"author"` // "visitor" | "alex"
	Body   string    `firestore:"body"`
	SentAt time.Time `firestore:"sent_at"`
}

// ThreadStore abstracts Firestore and in-memory persistence.
type ThreadStore interface {
	Create(ctx context.Context, t *Thread) error
	Get(ctx context.Context, id string) (*Thread, error)
	AppendMessage(ctx context.Context, id string, note Note) (*Thread, error)
	UpgradeToSMS(ctx context.Context, id string, normalizedPhone string) (*Thread, error)
	ConsumeDailyQuota(ctx context.Context, ipKey string, ipLimit int, globalKey string, globalLimit int) error
	Watch(ctx context.Context, id string) (<-chan *Thread, error)
	Close() error
}

// NewThreadID generates a 128-bit URL-safe random token (22 base64 RawURLEncoding chars).
func NewThreadID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate thread id: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// IsValidThreadID checks that id is a 22-char base64 RawURLEncoding token (16 bytes).
func IsValidThreadID(id string) bool {
	if len(id) != 22 {
		return false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(id)
	return err == nil && len(decoded) == 16
}

func cloneThread(src *Thread) *Thread {
	if src == nil {
		return nil
	}
	cp := *src
	if src.Interests != nil {
		cp.Interests = append([]string(nil), src.Interests...)
	}
	if src.Availability != nil {
		cp.Availability = append([]string(nil), src.Availability...)
	}
	if src.Messages != nil {
		cp.Messages = append([]Note(nil), src.Messages...)
	}
	return &cp
}
