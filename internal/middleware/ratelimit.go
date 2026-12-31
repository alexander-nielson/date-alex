package middleware

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

type visitorBucket struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// IPRateLimiter enforces a per-IP token bucket on mutating requests.
// Default policy: 3 POSTs per 15 minutes per IP (refill 1 every 5 minutes, burst 3).
type IPRateLimiter struct {
	mu           sync.Mutex
	visitors     map[string]*visitorBucket
	refillRate   rate.Limit
	burst        int
	trustCFIP    bool
	nowFn        func() time.Time
	lastCleanup  time.Time
	evictAfter   time.Duration
}

// NewIPRateLimiter constructs a limiter enforcing 3 requests per 15 minutes per IP.
func NewIPRateLimiter(trustCloudflareIP bool) *IPRateLimiter {
	return &IPRateLimiter{
		visitors:    make(map[string]*visitorBucket),
		refillRate:  rate.Every(5 * time.Minute),
		burst:       3,
		trustCFIP:   trustCloudflareIP,
		nowFn:       time.Now,
		lastCleanup: time.Now(),
		evictAfter:  30 * time.Minute,
	}
}

// NewChatRateLimiter constructs a more forgiving limiter for active Secret Scroll conversations
// (burst 10, refill 1 reply every 30 seconds per IP).
func NewChatRateLimiter(trustCloudflareIP bool) *IPRateLimiter {
	return &IPRateLimiter{
		visitors:    make(map[string]*visitorBucket),
		refillRate:  rate.Every(30 * time.Second),
		burst:       10,
		trustCFIP:   trustCloudflareIP,
		nowFn:       time.Now,
		lastCleanup: time.Now(),
		evictAfter:  30 * time.Minute,
	}
}

// Middleware enforces rate limiting on POST requests (passing GET/HEAD through).
func (l *IPRateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			next.ServeHTTP(w, r)
			return
		}
		ip := l.clientIP(r)
		if !l.allow(ip) {
			w.Header().Set("Retry-After", "300")
			http.Error(w, "Too many submissions from this address. Please wait a few minutes and try again.", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (l *IPRateLimiter) allow(ip string) bool {
	now := l.nowFn()
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastCleanup) > 10*time.Minute {
		for k, v := range l.visitors {
			if now.Sub(v.lastSeen) > l.evictAfter {
				delete(l.visitors, k)
			}
		}
		l.lastCleanup = now
	}

	b, ok := l.visitors[ip]
	if !ok {
		b = &visitorBucket{
			limiter:  rate.NewLimiter(l.refillRate, l.burst),
			lastSeen: now,
		}
		l.visitors[ip] = b
	}
	b.lastSeen = now
	return b.limiter.AllowN(now, 1)
}

func (l *IPRateLimiter) clientIP(r *http.Request) string {
	if l.trustCFIP {
		if cfIP := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cfIP != "" {
			return cfIP
		}
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	if r.RemoteAddr != "" {
		return r.RemoteAddr
	}
	return "unknown"
}
