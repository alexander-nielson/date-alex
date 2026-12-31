package config

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	EnvDevelopment = "development"
	EnvStaging     = "staging"
	EnvProduction  = "production"

	minSecretLen = 32
)

// Config holds validated runtime configuration loaded from environment variables.
type Config struct {
	Port                string
	Env                 string
	BaseURL             string
	GCPProjectID        string
	FirestoreDatabaseID string
	FirestoreCollection string

	CFOriginSecret     string
	TurnstileSiteKey   string
	TurnstileSecretKey string
	AdminSigningSecret []byte

	// Server-side self-alert targets only; NEVER pass to visitor templates or logs.
	AlexPhoneNumber string
	AlexAlertEmail  string

	ResendAPIKey     string
	ResendFromEmail  string
	PushoverAppToken string
	PushoverUserKey  string

	IPDailyLimit     int
	GlobalDailyLimit int
}

// IsCloudEnv reports whether the server is running in staging or production behind Cloudflare.
func (c *Config) IsCloudEnv() bool {
	return c.Env == EnvProduction || c.Env == EnvStaging
}

// LoadFromEnv reads configuration from process environment variables and validates invariants.
func LoadFromEnv() (*Config, error) {
	port := envOr("PORT", "8080")
	env := strings.ToLower(envOr("ENV", EnvDevelopment))
	if env != EnvDevelopment && env != EnvStaging && env != EnvProduction {
		return nil, fmt.Errorf("invalid ENV %q: must be development, staging, or production", env)
	}

	baseURL := strings.TrimRight(envOr("BASE_URL", "http://localhost:"+port), "/")

	cfg := &Config{
		Port:                port,
		Env:                 env,
		BaseURL:             baseURL,
		GCPProjectID:        strings.TrimSpace(os.Getenv("GCP_PROJECT_ID")),
		FirestoreDatabaseID: envOr("FIRESTORE_DATABASE_ID", "(default)"),
		FirestoreCollection: envOr("FIRESTORE_COLLECTION", "threads"),
		CFOriginSecret:      strings.TrimSpace(os.Getenv("CF_ORIGIN_SECRET")),
		TurnstileSiteKey:    cleanOptionalSecret(os.Getenv("TURNSTILE_SITE_KEY")),
		TurnstileSecretKey:  strings.TrimSpace(os.Getenv("TURNSTILE_SECRET_KEY")),
		AlexPhoneNumber:     cleanOptionalSecret(os.Getenv("ALEX_PHONE_NUMBER")),
		AlexAlertEmail:      cleanOptionalSecret(os.Getenv("ALEX_ALERT_EMAIL")),
		ResendAPIKey:        cleanOptionalSecret(os.Getenv("RESEND_API_KEY")),
		ResendFromEmail:     envOr("RESEND_FROM_EMAIL", "Alex's Raven <raven@datealex.love>"),
		PushoverAppToken:    cleanOptionalSecret(os.Getenv("PUSHOVER_APP_TOKEN")),
		PushoverUserKey:     cleanOptionalSecret(os.Getenv("PUSHOVER_USER_KEY")),
		IPDailyLimit:        envPositiveInt("IP_DAILY_LIMIT", 2),
		GlobalDailyLimit:    envPositiveInt("GLOBAL_DAILY_LIMIT", 25),
	}

	rawSigning := strings.TrimSpace(os.Getenv("ADMIN_SIGNING_SECRET"))
	if cfg.IsCloudEnv() {
		if len(cfg.CFOriginSecret) < minSecretLen {
			return nil, fmt.Errorf("CF_ORIGIN_SECRET must be at least %d characters in %s", minSecretLen, cfg.Env)
		}
		if len(rawSigning) < minSecretLen {
			return nil, fmt.Errorf("ADMIN_SIGNING_SECRET must be at least %d characters in %s", minSecretLen, cfg.Env)
		}
		if cfg.TurnstileSecretKey == "" {
			return nil, errors.New("TURNSTILE_SECRET_KEY is required in staging/production")
		}
		if isPlaceholderSecret(cfg.TurnstileSecretKey) {
			if cfg.Env == EnvProduction {
				return nil, errors.New("TURNSTILE_SECRET_KEY cannot use a placeholder in production")
			}
			// Staging may temporarily use DISABLED before Cloudflare Turnstile keys are created.
			cfg.TurnstileSecretKey = ""
		}
		cfg.AdminSigningSecret = []byte(rawSigning)
	} else {
		if rawSigning != "" {
			cfg.AdminSigningSecret = []byte(rawSigning)
		} else {
			ephemeral := make([]byte, 32)
			if _, err := rand.Read(ephemeral); err != nil {
				return nil, fmt.Errorf("generate ephemeral signing key: %w", err)
			}
			cfg.AdminSigningSecret = ephemeral
		}
	}

	return cfg, nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envPositiveInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}

func isPlaceholderSecret(val string) bool {
	trimmed := strings.TrimSpace(val)
	return strings.EqualFold(trimmed, "DISABLED") ||
		strings.EqualFold(trimmed, "NONE") ||
		strings.EqualFold(trimmed, "PLACEHOLDER")
}

func cleanOptionalSecret(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if isPlaceholderSecret(trimmed) {
		return ""
	}
	return trimmed
}
