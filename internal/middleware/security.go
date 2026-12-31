package middleware

import "net/http"

const maxRequestBodyBytes int64 = 64 * 1024 // 64 KB

const cspHeader = "default-src 'self'; " +
	"script-src 'self' 'unsafe-eval' https://challenges.cloudflare.com https://static.cloudflareinsights.com; " +
	"frame-src https://challenges.cloudflare.com; " +
	"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; " +
	"font-src 'self' https://fonts.gstatic.com; " +
	"img-src 'self' data: https://media.datealex.love https://storage.googleapis.com/alex-love-prod-datealex-media/; " +
	"media-src 'self' https://media.datealex.love https://storage.googleapis.com/alex-love-prod-datealex-media/; " +
	"connect-src 'self' https://challenges.cloudflare.com https://cloudflareinsights.com; " +
	"object-src 'none'; " +
	"base-uri 'self'; " +
	"frame-ancestors 'none'"

// SecurityHeaders attaches strict HTTP response headers and caps request body size at 64 KB.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", cspHeader)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("X-Robots-Tag", "noindex, nofollow, noarchive, noai, noimageai")

		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
		}
		next.ServeHTTP(w, r)
	})
}
