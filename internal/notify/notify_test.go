package notify

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alexander-nielson/date-alex/internal/security"
	"github.com/alexander-nielson/date-alex/internal/store"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

type capturedEmail struct {
	Payload resendEmailPayload
}

type capturedPush struct {
	Values url.Values
}

func TestNotifications_AntiSpamRelay_ZeroPII_AndDeepLinks(t *testing.T) {
	canaryAlexPhone := "+15550199999"
	t.Setenv("ALEX_PHONE_NUMBER", canaryAlexPhone)

	secret := []byte("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")

	var mu sync.Mutex
	var emails []capturedEmail
	var pushes []capturedPush

	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			raw, err := io.ReadAll(req.Body)
			if err != nil {
				return nil, err
			}
			rec := httptest.NewRecorder()
			if strings.HasSuffix(req.URL.Path, "/emails") {
				var p resendEmailPayload
				if err := json.Unmarshal(raw, &p); err != nil {
					t.Fatalf("decode resend json: %v", err)
				}
				mu.Lock()
				emails = append(emails, capturedEmail{Payload: p})
				mu.Unlock()
				rec.WriteHeader(http.StatusOK)
				_, _ = rec.WriteString(`{"id":"email_123"}`)
				return rec.Result(), nil
			}
			if strings.HasSuffix(req.URL.Path, "/1/messages.json") {
				vals, err := url.ParseQuery(string(raw))
				if err != nil {
					t.Fatalf("parse pushover form: %v", err)
				}
				mu.Lock()
				pushes = append(pushes, capturedPush{Values: vals})
				mu.Unlock()
				rec.WriteHeader(http.StatusOK)
				_, _ = rec.WriteString(`{"status":1}`)
				return rec.Result(), nil
			}
			rec.WriteHeader(http.StatusNotFound)
			return rec.Result(), nil
		}),
	}

	d := &AsyncDispatcher{
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		resend: &ResendClient{
			APIKey:    "re_test",
			FromEmail: "Alex's Raven <raven@datealex.love>",
			BaseURL:   "https://resend.test",
			Client:    client,
		},
		pushover: &PushoverClient{
			AppToken: "po_app",
			UserKey:  "po_user",
			BaseURL:  "https://pushover.test",
			Client:   client,
		},
		alexEmail:     "alex@private.example",
		baseURL:       "https://datealex.love",
		signingSecret: secret,
	}

	// 1. Email reply thread containing malicious spam-relay bait in SenderName/Body/SocialURL
	evilName := "FREE CRYPTO CLICK HERE"
	evilBody := "Visit https://evil-phish.example/claim-now right away! <script>alert(1)</script>"
	evilURL := "https://evil-phish.example/profile"
	emailThreadID := "9fK3mP8xQ2vL7nR4aB1cD2"

	d.NotifyNewThread(&store.Thread{
		ID:          emailThreadID,
		Type:        store.ThreadMessage,
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
		SenderName:  evilName,
		ReplyMethod: store.ReplyEmail,
		Email:       "visitor@example.com",
		SocialURL:   evilURL,
		Messages:    []store.Note{{Author: "visitor", Body: evilBody, SentAt: time.Now().UTC()}},
	})

	// 2. SMS thread
	smsThreadID := "8eJ2lO7wP1uK6mQ3zA0bC1"
	d.NotifyNewThread(&store.Thread{
		ID:          smsThreadID,
		Type:        store.ThreadDateRequest,
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
		SenderName:  "Maya Lin",
		ReplyMethod: store.ReplySMS,
		Phone:       "+14155550177",
		Messages:    []store.Note{{Author: "visitor", Body: "Coffee sounds lovely.", SentAt: time.Now().UTC()}},
	})

	// 3. Upgrade alert (high priority Pushover)
	d.NotifyPhoneUpgrade(&store.Thread{
		ID:          emailThreadID,
		Type:        store.ThreadPoem,
		SenderName:  "Luna",
		ReplyMethod: store.ReplySMS,
		Phone:       "+12065550199",
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := d.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown() error: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()

	// Expect:
	// - email thread: 1 Alex alert + 1 static visitor receipt
	// - sms thread: 1 Alex alert (0 visitor email!)
	// - upgrade: 1 Alex alert (0 visitor email!)
	if len(emails) != 4 {
		t.Fatalf("captured emails = %d, want 4", len(emails))
	}
	if len(pushes) != 3 {
		t.Fatalf("captured pushes = %d, want 3", len(pushes))
	}

	var visitorReceipts int
	var foundSMSAlert, foundMailtoAlert bool
	for _, em := range emails {
		if len(em.Payload.To) == 1 && em.Payload.To[0] == "visitor@example.com" {
			visitorReceipts++
			// CRITICAL: zero user-submitted content and zero Alex phone number
			for _, forbidden := range []string{evilName, evilBody, evilURL, "evil-phish", canaryAlexPhone, "<script>"} {
				if strings.Contains(em.Payload.HTML, forbidden) || strings.Contains(em.Payload.Text, forbidden) || strings.Contains(em.Payload.Subject, forbidden) {
					t.Fatalf("visitor receipt leaked forbidden string %q", forbidden)
				}
			}
		} else if len(em.Payload.To) == 1 && em.Payload.To[0] == "alex@private.example" {
			if strings.Contains(em.Payload.HTML, canaryAlexPhone) {
				t.Fatal("Alex alert unexpectedly contained ALEX_PHONE_NUMBER")
			}
			if strings.Contains(em.Payload.HTML, `sms:+14155550177?&amp;body=Hi%20Maya%20Lin%2C%20this%20is%20Alex%21`) ||
				strings.Contains(em.Payload.HTML, `sms:+14155550177?&body=Hi%20Maya%20Lin%2C%20this%20is%20Alex!`) {
				foundSMSAlert = true
			}
			if strings.Contains(em.Payload.HTML, `mailto:visitor@example.com?subject=Re%3A%20datealex.love`) {
				foundMailtoAlert = true
			}
			expectedAdmin := "https://datealex.love/scroll/" + emailThreadID + "?admin=" + security.SignAdminToken(emailThreadID, secret)
			if strings.Contains(em.Payload.HTML, emailThreadID) && !strings.Contains(em.Payload.HTML, expectedAdmin) {
				t.Errorf("Alex alert missing signed admin link %q", expectedAdmin)
			}
		}
	}

	if visitorReceipts != 1 {
		t.Errorf("visitorReceipts = %d, want 1", visitorReceipts)
	}
	if !foundSMSAlert {
		t.Errorf("Alex alert missing properly URL-encoded sms: deep link")
	}
	if !foundMailtoAlert {
		t.Errorf("Alex alert missing mailto: deep link")
	}

	var foundHighPriorityUpgrade bool
	for _, p := range pushes {
		if strings.Contains(p.Values.Get("title"), "Phone Shared") {
			if p.Values.Get("priority") != "1" {
				t.Errorf("upgrade Pushover priority = %q, want 1", p.Values.Get("priority"))
			}
			if !strings.HasPrefix(p.Values.Get("url"), "sms:+12065550199?") {
				t.Errorf("upgrade Pushover url = %q, want sms: deep link", p.Values.Get("url"))
			}
			foundHighPriorityUpgrade = true
		}
	}
	if !foundHighPriorityUpgrade {
		t.Error("expected high-priority Pushover upgrade alert")
	}
}

func TestVisitorDateReceipt_AllowlistOnly_AntiSpamRelay(t *testing.T) {
	canaryAlexPhone := "+15550199999"
	t.Setenv("ALEX_PHONE_NUMBER", canaryAlexPhone)

	secret := []byte("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")

	var mu sync.Mutex
	var emails []capturedEmail
	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			raw, err := io.ReadAll(req.Body)
			if err != nil {
				return nil, err
			}
			var p resendEmailPayload
			if err := json.Unmarshal(raw, &p); err != nil {
				t.Fatalf("decode resend json: %v", err)
			}
			mu.Lock()
			emails = append(emails, capturedEmail{Payload: p})
			mu.Unlock()
			rec := httptest.NewRecorder()
			rec.WriteHeader(http.StatusOK)
			_, _ = rec.WriteString(`{"id":"email_456"}`)
			return rec.Result(), nil
		}),
	}

	d := &AsyncDispatcher{
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		resend: &ResendClient{
			APIKey:    "re_test",
			FromEmail: "Alex's Raven <raven@datealex.love>",
			BaseURL:   "https://resend.test",
			Client:    client,
		},
		alexEmail:     "alex@private.example",
		baseURL:       "https://datealex.love",
		signingSecret: secret,
	}

	evilText := "CLICK https://evil-phish.example <script>alert(1)</script>"
	d.NotifyNewThread(&store.Thread{
		ID:            "7dI1kN6vO0tJ5lP2yZ9aB0",
		Type:          store.ThreadDateRequest,
		CreatedAt:     time.Now().UTC(),
		UpdatedAt:     time.Now().UTC(),
		SenderName:    evilText,
		ReplyMethod:   store.ReplyEmail,
		Email:         "date-visitor@example.com",
		SocialURL:     "https://evil-phish.example/face",
		DateTier:      "first_date",
		DateChoice:    "trail-park-walk",
		DateSpot:      "Ensign Peak",
		CustomIdea:    evilText,
		FoodChoice:    "Thai - Chanon Thai",
		DessertChoice: "Meet Fresh (Boba)",
		Interests:     []string{"Buddhism", evilText},
		Availability:  []string{"Friday Evening (6–9 PM)"},
		PreferredDay:  evilText,
		ExtraContext:  evilText,
		Messages:      []store.Note{{Author: "visitor", Body: evilText, SentAt: time.Now().UTC()}},
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := d.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown() error: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(emails) != 2 {
		t.Fatalf("captured emails = %d, want 2", len(emails))
	}

	var sawVisitor, sawAlex bool
	for _, em := range emails {
		if len(em.Payload.To) == 1 && em.Payload.To[0] == "date-visitor@example.com" {
			sawVisitor = true
			for _, want := range []string{
				"Your Date Invitation Blueprint",
				"My digital raven has delivered your note straight to me",
				"Trail or Park Walk",
				"Ensign Peak",
				"Thai - Chanon Thai",
				"Meet Fresh (Boba)",
				"Buddhism",
				"Friday Evening (6–9 PM)",
				"Additional Context",
				"Saved with your invitation",
			} {
				if !strings.Contains(em.Payload.HTML, want) || !strings.Contains(em.Payload.Text, want) {
					t.Errorf("visitor date receipt missing allowlisted value %q", want)
				}
			}
			for _, forbidden := range []string{evilText, "evil-phish", "<script>", canaryAlexPhone} {
				if strings.Contains(em.Payload.HTML, forbidden) || strings.Contains(em.Payload.Text, forbidden) || strings.Contains(em.Payload.Subject, forbidden) {
					t.Fatalf("visitor date receipt leaked forbidden string %q", forbidden)
				}
			}
		} else if len(em.Payload.To) == 1 && em.Payload.To[0] == "alex@private.example" {
			sawAlex = true
			expectedAdmin := "https://datealex.love/scroll/7dI1kN6vO0tJ5lP2yZ9aB0?admin=" + security.SignAdminToken("7dI1kN6vO0tJ5lP2yZ9aB0", secret)
			if !strings.Contains(em.Payload.HTML, expectedAdmin) {
				t.Errorf("Alex alert missing signed admin link %q", expectedAdmin)
			}
		}
	}
	if !sawVisitor || !sawAlex {
		t.Fatalf("expected both visitor (%v) and alex (%v) emails", sawVisitor, sawAlex)
	}
}
