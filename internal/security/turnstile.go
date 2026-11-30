package security

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const defaultTurnstileVerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

var ErrTurnstileFailed = errors.New("human verification failed; please complete the check and try again")

// TurnstileVerifier validates Cloudflare Turnstile challenge tokens.
type TurnstileVerifier interface {
	Verify(ctx context.Context, token, remoteIP string) error
}

// CloudflareTurnstileVerifier calls Cloudflare's siteverify endpoint.
type CloudflareTurnstileVerifier struct {
	SecretKey string
	Endpoint  string
	Client    *http.Client
}

// NewTurnstileVerifier constructs a live Cloudflare verifier when secretKey is set,
// or a local development verifier when secretKey is empty.
func NewTurnstileVerifier(secretKey string) TurnstileVerifier {
	if strings.TrimSpace(secretKey) == "" {
		return NoopTurnstileVerifier{}
	}
	return &CloudflareTurnstileVerifier{
		SecretKey: secretKey,
		Endpoint:  defaultTurnstileVerifyURL,
		Client: &http.Client{
			Timeout: 5 * time.Second,
		},
	}
}

type siteVerifyResponse struct {
	Success    bool     `json:"success"`
	ErrorCodes []string `json:"error-codes"`
}

// Verify posts token + secret to Cloudflare Turnstile siteverify.
func (v *CloudflareTurnstileVerifier) Verify(ctx context.Context, token, remoteIP string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return ErrTurnstileFailed
	}

	endpoint := v.Endpoint
	if endpoint == "" {
		endpoint = defaultTurnstileVerifyURL
	}
	client := v.Client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}

	form := url.Values{}
	form.Set("secret", v.SecretKey)
	form.Set("response", token)
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("build turnstile request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("turnstile request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ErrTurnstileFailed
	}

	var decoded siteVerifyResponse
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return fmt.Errorf("decode turnstile response: %w", err)
	}
	if !decoded.Success {
		return ErrTurnstileFailed
	}
	return nil
}

// NoopTurnstileVerifier is used in local development when Turnstile keys are unconfigured.
type NoopTurnstileVerifier struct{}

func (NoopTurnstileVerifier) Verify(_ context.Context, token, _ string) error {
	if strings.TrimSpace(token) == "FAIL_TURNSTILE" {
		return ErrTurnstileFailed
	}
	return nil
}
