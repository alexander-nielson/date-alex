package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alexander-nielson/date-alex/content"
	"github.com/alexander-nielson/date-alex/internal/config"
	"github.com/alexander-nielson/date-alex/internal/middleware"
	"github.com/alexander-nielson/date-alex/internal/security"
	"github.com/alexander-nielson/date-alex/internal/store"
)

func TestFullStackCloudEnvironmentsAndEmbeddedAssets(t *testing.T) {
	canaryPhone := "+15550199999"
	originSecret := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	signingSecret := []byte("fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210")

	for _, env := range []string{config.EnvProduction, config.EnvStaging} {
		t.Run(env, func(t *testing.T) {
			cfg := &config.Config{
				Env:                env,
				BaseURL:            "https://datealex.love",
				CFOriginSecret:     originSecret,
				AdminSigningSecret: signingSecret,
				AlexPhoneNumber:    canaryPhone,
			}
			handler := newServerHandler(
				cfg,
				content.MustLoad(),
				store.NewMemoryStore(),
				security.NoopTurnstileVerifier{},
				nil,
			)

			// 1. GET /healthz allowed without origin secret
			reqHealth := httptest.NewRequest(http.MethodGet, "/healthz", nil)
			recHealth := httptest.NewRecorder()
			handler.ServeHTTP(recHealth, reqHealth)
			if recHealth.Code != http.StatusOK {
				t.Fatalf("/healthz status = %d, want 200", recHealth.Code)
			}

			// 2. GET / rejected without X-CF-Origin-Secret
			reqNoSecret := httptest.NewRequest(http.MethodGet, "/", nil)
			recNoSecret := httptest.NewRecorder()
			handler.ServeHTTP(recNoSecret, reqNoSecret)
			if recNoSecret.Code != http.StatusForbidden {
				t.Fatalf("GET / without secret status = %d, want 403", recNoSecret.Code)
			}

			// 3. GET / succeeds with X-CF-Origin-Secret and leaks zero PII
			reqOK := httptest.NewRequest(http.MethodGet, "/", nil)
			reqOK.Header.Set(middleware.OriginSecretHeader, originSecret)
			recOK := httptest.NewRecorder()
			handler.ServeHTTP(recOK, reqOK)
			if recOK.Code != http.StatusOK {
				t.Fatalf("GET / with secret status = %d, want 200", recOK.Code)
			}
			if strings.Contains(recOK.Body.String(), canaryPhone) {
				t.Fatal("GET / leaked ALEX_PHONE_NUMBER")
			}

			// 4. Embedded static assets (Velvet Grimoire CSS + Datastar + main.js) served
			for _, assetPath := range []string{"/static/styles.css", "/static/datastar.js", "/static/main.js"} {
				reqAsset := httptest.NewRequest(http.MethodGet, assetPath, nil)
				reqAsset.Header.Set(middleware.OriginSecretHeader, originSecret)
				recAsset := httptest.NewRecorder()
				handler.ServeHTTP(recAsset, reqAsset)
				if recAsset.Code != http.StatusOK || recAsset.Body.Len() == 0 {
					t.Fatalf("GET %s status=%d len=%d, want 200 non-empty", assetPath, recAsset.Code, recAsset.Body.Len())
				}
				if assetPath == "/static/styles.css" && !strings.Contains(recAsset.Body.String(), "#0d0b11") {
					t.Errorf("styles.css missing Velvet Grimoire obsidian token #0d0b11")
				}
			}

			// 5. Favicons served with expected Content-Types
			for _, fav := range []struct {
				path string
				ct   string
			}{
				{"/favicon.ico", "image/x-icon"},
				{"/apple-touch-icon.png", "image/png"},
				{"/static/favicon.svg", "image/svg+xml"},
			} {
				reqFav := httptest.NewRequest(http.MethodGet, fav.path, nil)
				reqFav.Header.Set(middleware.OriginSecretHeader, originSecret)
				recFav := httptest.NewRecorder()
				handler.ServeHTTP(recFav, reqFav)
				if recFav.Code != http.StatusOK || recFav.Body.Len() == 0 {
					t.Fatalf("GET %s status=%d len=%d, want 200 non-empty", fav.path, recFav.Code, recFav.Body.Len())
				}
				if got := recFav.Header().Get("Content-Type"); !strings.Contains(got, fav.ct) {
					t.Errorf("GET %s Content-Type = %q, want %q", fav.path, got, fav.ct)
				}
			}

			// 6. Crawler & AI agent opt-out files served with X-Robots-Tag noindex
			for _, botPath := range []string{"/robots.txt", "/llms.txt", "/ai.txt"} {
				reqBot := httptest.NewRequest(http.MethodGet, botPath, nil)
				reqBot.Header.Set(middleware.OriginSecretHeader, originSecret)
				recBot := httptest.NewRecorder()
				handler.ServeHTTP(recBot, reqBot)
				if recBot.Code != http.StatusOK {
					t.Fatalf("GET %s status = %d, want 200", botPath, recBot.Code)
				}
				if tag := recBot.Header().Get("X-Robots-Tag"); !strings.Contains(tag, "noindex") {
					t.Errorf("GET %s X-Robots-Tag = %q, want noindex", botPath, tag)
				}
			}
		})
	}
}
