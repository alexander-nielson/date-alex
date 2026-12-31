package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alexander-nielson/date-alex/internal/config"
)

func TestRequireCloudflareOrigin(t *testing.T) {
	secret := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

	okHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	for _, env := range []string{config.EnvProduction, config.EnvStaging} {
		t.Run("enforced in "+env, func(t *testing.T) {
			cfg := &config.Config{Env: env, CFOriginSecret: secret}
			h := RequireCloudflareOrigin(cfg)(okHandler)

			// Missing secret -> 403
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("missing secret status = %d, want 403", rec.Code)
			}

			// Wrong secret -> 403
			reqWrong := httptest.NewRequest(http.MethodGet, "/", nil)
			reqWrong.Header.Set(OriginSecretHeader, "wrong-secret")
			recWrong := httptest.NewRecorder()
			h.ServeHTTP(recWrong, reqWrong)
			if recWrong.Code != http.StatusForbidden {
				t.Fatalf("wrong secret status = %d, want 403", recWrong.Code)
			}

			// Matching secret -> 200
			reqOK := httptest.NewRequest(http.MethodGet, "/", nil)
			reqOK.Header.Set(OriginSecretHeader, secret)
			recOK := httptest.NewRecorder()
			h.ServeHTTP(recOK, reqOK)
			if recOK.Code != http.StatusOK {
				t.Fatalf("valid secret status = %d, want 200", recOK.Code)
			}

			// Healthz exempt -> 200 without header
			reqHealth := httptest.NewRequest(http.MethodGet, "/healthz", nil)
			recHealth := httptest.NewRecorder()
			h.ServeHTTP(recHealth, reqHealth)
			if recHealth.Code != http.StatusOK {
				t.Fatalf("/healthz without secret status = %d, want 200", recHealth.Code)
			}
		})
	}

	t.Run("skipped in development", func(t *testing.T) {
		cfg := &config.Config{Env: config.EnvDevelopment}
		h := RequireCloudflareOrigin(cfg)(okHandler)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("dev mode status = %d, want 200", rec.Code)
		}
	})
}

func TestIPRateLimiter(t *testing.T) {
	now := time.Unix(1700000000, 0)
	limiter := NewIPRateLimiter(true)
	limiter.nowFn = func() time.Time { return now }

	okHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := limiter.Middleware(okHandler)

	// GET requests should never be rate-limited
	for i := 0; i < 6; i++ {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("CF-Connecting-IP", "203.0.113.10")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET #%d status = %d, want 200", i+1, rec.Code)
		}
	}

	// First 3 POSTs succeed, 4th is rejected with 429
	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodPost, "/submit/poem", nil)
		req.Header.Set("CF-Connecting-IP", "203.0.113.10")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST #%d status = %d, want 200", i+1, rec.Code)
		}
	}

	req4 := httptest.NewRequest(http.MethodPost, "/submit/poem", nil)
	req4.Header.Set("CF-Connecting-IP", "203.0.113.10")
	rec4 := httptest.NewRecorder()
	h.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusTooManyRequests {
		t.Fatalf("POST #4 status = %d, want 429", rec4.Code)
	}

	// Different IP still allowed
	reqOther := httptest.NewRequest(http.MethodPost, "/submit/poem", nil)
	reqOther.Header.Set("CF-Connecting-IP", "203.0.113.11")
	recOther := httptest.NewRecorder()
	h.ServeHTTP(recOther, reqOther)
	if recOther.Code != http.StatusOK {
		t.Fatalf("other IP POST status = %d, want 200", recOther.Code)
	}

	// After 5 minutes, 1 token refills
	now = now.Add(5 * time.Minute)
	reqRefill := httptest.NewRequest(http.MethodPost, "/submit/poem", nil)
	reqRefill.Header.Set("CF-Connecting-IP", "203.0.113.10")
	recRefill := httptest.NewRecorder()
	h.ServeHTTP(recRefill, reqRefill)
	if recRefill.Code != http.StatusOK {
		t.Fatalf("refilled POST status = %d, want 200", recRefill.Code)
	}
}

func TestSecurityHeadersAndBodyLimit(t *testing.T) {
	h := SecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "body too large", http.StatusRequestEntityTooLarge)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))

	oversize := strings.NewReader(strings.Repeat("a", 65*1024))
	req := httptest.NewRequest(http.MethodPost, "/submit/poem", oversize)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize body status = %d, want 413", rec.Code)
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Errorf("missing X-Frame-Options: DENY")
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("missing X-Content-Type-Options: nosniff")
	}
	if !strings.Contains(rec.Header().Get("Content-Security-Policy"), "'unsafe-eval'") {
		t.Errorf("CSP missing 'unsafe-eval' needed by Datastar")
	}
	if !strings.Contains(rec.Header().Get("Content-Security-Policy"), "https://storage.googleapis.com/alex-love-prod-datealex-media/") {
		t.Errorf("CSP missing GCS media bucket origin")
	}
	if !strings.Contains(rec.Header().Get("Content-Security-Policy"), "https://static.cloudflareinsights.com") || !strings.Contains(rec.Header().Get("Content-Security-Policy"), "https://cloudflareinsights.com") {
		t.Errorf("CSP missing Cloudflare Web Analytics origins")
	}
}
