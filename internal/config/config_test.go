package config

import "testing"

func TestLoadFromEnvDefaults(t *testing.T) {
	for _, k := range []string{
		"PORT", "ENV", "BASE_URL", "GCP_PROJECT_ID", "FIRESTORE_DATABASE_ID",
		"FIRESTORE_COLLECTION", "CF_ORIGIN_SECRET", "ADMIN_SIGNING_SECRET",
		"TURNSTILE_SECRET_KEY", "ALEX_PHONE_NUMBER",
	} {
		t.Setenv(k, "")
	}

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv() unexpected error: %v", err)
	}
	if cfg.Port != "8080" {
		t.Errorf("Port = %q, want 8080", cfg.Port)
	}
	if cfg.Env != EnvDevelopment {
		t.Errorf("Env = %q, want development", cfg.Env)
	}
	if cfg.IsCloudEnv() {
		t.Error("IsCloudEnv() = true in development, want false")
	}
	if cfg.FirestoreCollection != "threads" {
		t.Errorf("FirestoreCollection = %q, want threads", cfg.FirestoreCollection)
	}
	if cfg.IPDailyLimit != 2 || cfg.GlobalDailyLimit != 25 {
		t.Errorf("daily limits = (%d, %d), want (2, 25)", cfg.IPDailyLimit, cfg.GlobalDailyLimit)
	}
	if len(cfg.AdminSigningSecret) < 32 {
		t.Errorf("expected ephemeral AdminSigningSecret >= 32 bytes, got %d", len(cfg.AdminSigningSecret))
	}
}

func TestLoadFromEnvCloudValidation(t *testing.T) {
	longSecret := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

	t.Run("missing origin secret fails in production", func(t *testing.T) {
		t.Setenv("ENV", "production")
		t.Setenv("CF_ORIGIN_SECRET", "")
		t.Setenv("ADMIN_SIGNING_SECRET", longSecret)
		t.Setenv("TURNSTILE_SECRET_KEY", "turnstile-secret")
		if _, err := LoadFromEnv(); err == nil {
			t.Fatal("expected error when CF_ORIGIN_SECRET missing in production")
		}
	})

	t.Run("missing turnstile secret fails in staging", func(t *testing.T) {
		t.Setenv("ENV", "staging")
		t.Setenv("CF_ORIGIN_SECRET", longSecret)
		t.Setenv("ADMIN_SIGNING_SECRET", longSecret)
		t.Setenv("TURNSTILE_SECRET_KEY", "")
		if _, err := LoadFromEnv(); err == nil {
			t.Fatal("expected error when TURNSTILE_SECRET_KEY missing in staging")
		}
	})

	t.Run("valid staging config succeeds", func(t *testing.T) {
		t.Setenv("ENV", "staging")
		t.Setenv("CF_ORIGIN_SECRET", longSecret)
		t.Setenv("ADMIN_SIGNING_SECRET", longSecret)
		t.Setenv("TURNSTILE_SECRET_KEY", "turnstile-secret")
		t.Setenv("FIRESTORE_COLLECTION", "staging_threads")
		cfg, err := LoadFromEnv()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !cfg.IsCloudEnv() {
			t.Error("expected IsCloudEnv() == true for staging")
		}
		if cfg.FirestoreCollection != "staging_threads" {
			t.Errorf("FirestoreCollection = %q, want staging_threads", cfg.FirestoreCollection)
		}
	})

	t.Run("valid staging config with DISABLED placeholders succeeds", func(t *testing.T) {
		t.Setenv("ENV", "staging")
		t.Setenv("CF_ORIGIN_SECRET", longSecret)
		t.Setenv("ADMIN_SIGNING_SECRET", longSecret)
		t.Setenv("TURNSTILE_SECRET_KEY", "DISABLED")
		t.Setenv("RESEND_API_KEY", "DISABLED")
		t.Setenv("PUSHOVER_APP_TOKEN", "NONE")
		t.Setenv("PUSHOVER_USER_KEY", "PLACEHOLDER")
		t.Setenv("ALEX_PHONE_NUMBER", "DISABLED")
		t.Setenv("FIRESTORE_COLLECTION", "staging_threads")
		cfg, err := LoadFromEnv()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.TurnstileSecretKey != "" || cfg.ResendAPIKey != "" || cfg.PushoverAppToken != "" || cfg.PushoverUserKey != "" || cfg.AlexPhoneNumber != "" {
			t.Errorf("expected placeholder secrets to normalize to empty string, got %+v", cfg)
		}
	})

	t.Run("production rejects DISABLED turnstile placeholder", func(t *testing.T) {
		t.Setenv("ENV", "production")
		t.Setenv("CF_ORIGIN_SECRET", longSecret)
		t.Setenv("ADMIN_SIGNING_SECRET", longSecret)
		t.Setenv("TURNSTILE_SECRET_KEY", "DISABLED")
		if _, err := LoadFromEnv(); err == nil {
			t.Fatal("expected error when TURNSTILE_SECRET_KEY is DISABLED in production")
		}
	})

	t.Run("invalid env fails", func(t *testing.T) {
		t.Setenv("ENV", "qa")
		if _, err := LoadFromEnv(); err == nil {
			t.Fatal("expected error for invalid ENV")
		}
	})
}
