package middleware

import (
	"crypto/subtle"
	"net/http"

	"github.com/alexander-nielson/date-alex/internal/config"
)

// OriginSecretHeader is injected by Cloudflare Request Header Transform Rules.
// Cloudflare reserves `cf-*` and `x-cf-*` prefixes in Transform Rules, so we use `X-Origin-Secret`.
const OriginSecretHeader = "X-Origin-Secret"

// RequireCloudflareOrigin verifies X-Origin-Secret in staging and production
// using constant-time comparison. GET/HEAD /healthz is exempted so Cloud Run
// startup/liveness probes and container smoke checks remain reachable.
func RequireCloudflareOrigin(cfg *config.Config) func(http.Handler) http.Handler {
	expected := []byte(cfg.CFOriginSecret)
	enforce := cfg.IsCloudEnv()

	return func(next http.Handler) http.Handler {
		if !enforce {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if (r.Method == http.MethodGet || r.Method == http.MethodHead) && r.URL.Path == "/healthz" {
				next.ServeHTTP(w, r)
				return
			}
			provided := []byte(r.Header.Get(OriginSecretHeader))
			if len(provided) != len(expected) || subtle.ConstantTimeCompare(provided, expected) != 1 {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
