package web

import (
	"net/http"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/streamflix/backend/internal/auth"
)

type userLimiter struct {
	mu       sync.Mutex
	limiters map[string]*entry
	rps      rate.Limit
	burst    int
	ttl      time.Duration
}

type entry struct {
	lim  *rate.Limiter
	last time.Time
}

func newUserLimiter(rps rate.Limit, burst int, ttl time.Duration) *userLimiter {
	ul := &userLimiter{
		limiters: map[string]*entry{},
		rps:      rps,
		burst:    burst,
		ttl:      ttl,
	}
	go ul.gcLoop()
	return ul
}

func (ul *userLimiter) get(key string) *rate.Limiter {
	ul.mu.Lock()
	defer ul.mu.Unlock()
	e, ok := ul.limiters[key]
	if !ok {
		e = &entry{lim: rate.NewLimiter(ul.rps, ul.burst)}
		ul.limiters[key] = e
	}
	e.last = time.Now()
	return e.lim
}

func (ul *userLimiter) gcLoop() {
	t := time.NewTicker(ul.ttl)
	defer t.Stop()
	for range t.C {
		cutoff := time.Now().Add(-ul.ttl)
		ul.mu.Lock()
		for k, e := range ul.limiters {
			if e.last.Before(cutoff) {
				delete(ul.limiters, k)
			}
		}
		ul.mu.Unlock()
	}
}

// PerUserRateLimit returns middleware enforcing rps/burst per authenticated user.
// Must run AFTER auth middleware so the user is in context.
func PerUserRateLimit(rps rate.Limit, burst int) func(http.Handler) http.Handler {
	ul := newUserLimiter(rps, burst, 10*time.Minute)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user := auth.GetUser(r.Context())
			if user == nil {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if !ul.get(user.ID).Allow() {
				w.Header().Set("Retry-After", "1")
				http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
