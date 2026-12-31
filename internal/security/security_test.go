package security

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestHoneypot(t *testing.T) {
	if err := CheckHoneypot(""); err != nil {
		t.Fatalf("empty honeypot should pass, got %v", err)
	}
	if err := CheckHoneypot("   "); err != nil {
		t.Fatalf("whitespace honeypot should pass, got %v", err)
	}
	if err := CheckHoneypot("https://spam.example"); !errors.Is(err, ErrHoneypotTripped) {
		t.Fatalf("filled honeypot err = %v, want ErrHoneypotTripped", err)
	}
}

func TestFormTimestamp(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	rendered := time.Unix(1700000000, 0)
	token := SignFormTimestamp(rendered, secret)

	// Fast bot (< 3s)
	if err := VerifyFormTimestamp(token, rendered.Add(2*time.Second), secret); !errors.Is(err, ErrTooFast) {
		t.Fatalf("2s submit err = %v, want ErrTooFast", err)
	}

	// Valid (>= 3s)
	if err := VerifyFormTimestamp(token, rendered.Add(3*time.Second), secret); err != nil {
		t.Fatalf("3s submit unexpected error: %v", err)
	}

	// Expired (> 24h)
	if err := VerifyFormTimestamp(token, rendered.Add(25*time.Hour), secret); !errors.Is(err, ErrExpiredForm) {
		t.Fatalf("25h submit err = %v, want ErrExpiredForm", err)
	}

	// Tampered token or wrong secret
	if err := VerifyFormTimestamp(token+"00", rendered.Add(10*time.Second), secret); !errors.Is(err, ErrInvalidFormTS) {
		t.Fatalf("tampered token err = %v, want ErrInvalidFormTS", err)
	}
	if err := VerifyFormTimestamp(token, rendered.Add(10*time.Second), []byte("wrong-secret")); !errors.Is(err, ErrInvalidFormTS) {
		t.Fatalf("wrong secret err = %v, want ErrInvalidFormTS", err)
	}
}

func TestAdminToken(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	threadID := "9fK3mP8xQ2vL7nR4aB1cD2e"
	mac := SignAdminToken(threadID, secret)

	if !VerifyAdminToken(threadID, mac, secret) {
		t.Fatal("expected valid admin token to verify")
	}
	if VerifyAdminToken("other-thread-id-123456", mac, secret) {
		t.Fatal("expected different thread ID to fail verification")
	}
	if VerifyAdminToken(threadID, "deadbeef", secret) {
		t.Fatal("expected invalid mac to fail verification")
	}
	if VerifyAdminToken(threadID, mac, []byte("different-secret")) {
		t.Fatal("expected wrong secret to fail verification")
	}
}

func TestCloudflareTurnstileVerifier(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		resp := r.FormValue("response")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": resp == "valid-token",
		})
	})

	client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			return rec.Result(), nil
		}),
	}

	v := &CloudflareTurnstileVerifier{
		SecretKey: "cf-secret",
		Endpoint:  "https://turnstile.test/siteverify",
		Client:    client,
	}

	if err := v.Verify(context.Background(), "valid-token", "198.51.100.1"); err != nil {
		t.Fatalf("expected valid token to succeed, got %v", err)
	}
	if err := v.Verify(context.Background(), "bad-token", "198.51.100.1"); !errors.Is(err, ErrTurnstileFailed) {
		t.Fatalf("expected bad token ErrTurnstileFailed, got %v", err)
	}
	if err := v.Verify(context.Background(), "", "198.51.100.1"); !errors.Is(err, ErrTurnstileFailed) {
		t.Fatalf("expected empty token ErrTurnstileFailed, got %v", err)
	}
}

func TestScrollCookieSigning(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")

	if got := SignScrollCookie(nil, secret); got != "" {
		t.Fatalf("empty ids should return empty cookie, got %q", got)
	}

	raw := SignScrollCookie([]string{"id1", "id2", "id1", "id3", "id4", "id5"}, secret)
	ids := VerifyScrollCookie(raw, secret)
	want := []string{"id2", "id3", "id4", "id5"}
	if len(ids) != len(want) {
		t.Fatalf("got %d ids (%v), want %v", len(ids), ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("ids[%d] = %q, want %q", i, ids[i], want[i])
		}
	}

	if got := VerifyScrollCookie(raw+"00", secret); got != nil {
		t.Fatalf("tampered cookie should return nil, got %v", got)
	}
	if got := VerifyScrollCookie(raw, []byte("wrong-secret")); got != nil {
		t.Fatalf("wrong secret should return nil, got %v", got)
	}
	if got := VerifyScrollCookie("id1,id2", secret); got != nil {
		t.Fatalf("unsigned cookie should return nil, got %v", got)
	}
}
