package api

import (
	"net/http"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// ipRateLimiter throttles requests per client IP. It's an in-memory,
// single-process limiter — appropriate for the current single-server
// deployment; a multi-instance deployment would need a shared store (e.g.
// Redis) instead, since each instance would otherwise track its own quota.
type ipRateLimiter struct {
	mu       sync.Mutex
	limiters map[string]*limiterEntry
	rate     rate.Limit
	burst    int
}

type limiterEntry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

const limiterIdleTimeout = 10 * time.Minute

func newIPRateLimiter(r rate.Limit, burst int) *ipRateLimiter {
	l := &ipRateLimiter{limiters: make(map[string]*limiterEntry), rate: r, burst: burst}
	go l.evictIdleLoop()
	return l
}

func (l *ipRateLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	e, ok := l.limiters[ip]
	if !ok {
		e = &limiterEntry{limiter: rate.NewLimiter(l.rate, l.burst)}
		l.limiters[ip] = e
	}
	e.lastSeen = time.Now()
	return e.limiter.Allow()
}

// evictIdleLoop prevents unbounded memory growth from tracking every IP
// that's ever made a request — entries idle longer than limiterIdleTimeout
// are dropped (a limiter for an IP that comes back later just starts fresh).
func (l *ipRateLimiter) evictIdleLoop() {
	ticker := time.NewTicker(limiterIdleTimeout)
	defer ticker.Stop()
	for range ticker.C {
		l.mu.Lock()
		for ip, e := range l.limiters {
			if time.Since(e.lastSeen) > limiterIdleTimeout {
				delete(l.limiters, ip)
			}
		}
		l.mu.Unlock()
	}
}

// middleware responds 429 once the caller's IP exceeds the configured rate,
// otherwise passes the request through to next unchanged.
func (l *ipRateLimiter) middleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !l.allow(clientIP(r)) {
			writeError(w, http.StatusTooManyRequests, "rate_limited", "too many requests, please slow down and try again")
			return
		}
		next(w, r)
	}
}
