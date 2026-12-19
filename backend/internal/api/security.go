package api

import (
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	authMaxFailures = 10
	authWindow      = 5 * time.Minute
)

type authAttemptBucket struct {
	failures  int
	windowEnd time.Time
}

// authRateLimiter tracks failed authentication attempts per client IP.
type authRateLimiter struct {
	mu      sync.Mutex
	buckets map[string]authAttemptBucket
}

func newAuthRateLimiter() *authRateLimiter {
	return &authRateLimiter{
		buckets: make(map[string]authAttemptBucket),
	}
}

func (l *authRateLimiter) allow(ip string, now time.Time) (bool, time.Duration) {
	if l == nil || ip == "" {
		return true, 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	b, ok := l.buckets[ip]
	if !ok {
		return true, 0
	}
	if now.After(b.windowEnd) {
		delete(l.buckets, ip)
		return true, 0
	}
	if b.failures >= authMaxFailures {
		return false, b.windowEnd.Sub(now)
	}
	return true, 0
}

func (l *authRateLimiter) recordFailure(ip string, now time.Time) {
	if l == nil || ip == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	// Prune expired buckets occasionally to keep memory bounded.
	if len(l.buckets) > 256 {
		for k, v := range l.buckets {
			if now.After(v.windowEnd) {
				delete(l.buckets, k)
			}
		}
	}

	b, ok := l.buckets[ip]
	if !ok || now.After(b.windowEnd) {
		l.buckets[ip] = authAttemptBucket{
			failures:  1,
			windowEnd: now.Add(authWindow),
		}
		return
	}
	b.failures++
	l.buckets[ip] = b
}

func (l *authRateLimiter) reset(ip string) {
	if l == nil || ip == "" {
		return
	}
	l.mu.Lock()
	delete(l.buckets, ip)
	l.mu.Unlock()
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		host = strings.TrimSpace(r.RemoteAddr)
	}
	parsed := net.ParseIP(host)
	// Only honor proxy forwarding headers when the direct peer is loopback (e.g., local Caddy or cloudflared).
	if parsed != nil && parsed.IsLoopback() {
		if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cf != "" {
			if ip := net.ParseIP(cf); ip != nil {
				return ip.String()
			}
		}
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			first := strings.TrimSpace(strings.Split(xff, ",")[0])
			if ip := net.ParseIP(first); ip != nil {
				return ip.String()
			}
		}
	}
	if parsed != nil {
		return parsed.String()
	}
	return host
}

func applySecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
}

func isLoopbackOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "localhost" || host == "127.0.0.1"
}
