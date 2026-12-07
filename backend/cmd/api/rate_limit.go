package main

import (
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type rateLimiters struct {
	authRegisterIP        *fixedWindowLimiter
	authRegisterEmail     *fixedWindowLimiter
	authVerifyIP          *fixedWindowLimiter
	authVerifyEmail       *fixedWindowLimiter
	authLoginIP           *fixedWindowLimiter
	authLoginEmail        *fixedWindowLimiter
	authForgotIP          *fixedWindowLimiter
	authForgotEmail       *fixedWindowLimiter
	authResetIP           *fixedWindowLimiter
	authPasswordChangeAcc *fixedWindowLimiter
	invitationLookupIP    *fixedWindowLimiter
	mpesaCallbackIP       *fixedWindowLimiter
	paystackWebhookIP     *fixedWindowLimiter
	internalHeartbeatIP   *fixedWindowLimiter
	internalReceiveIP     *fixedWindowLimiter
	inviteAccount         *fixedWindowLimiter
	inviteTargetEmail     *fixedWindowLimiter
	paymentInitiationAcct *fixedWindowLimiter
	paystackVerifyAcct    *fixedWindowLimiter
	apiKeyMutationAcct    *fixedWindowLimiter
	apiKeyRevealAcct      *fixedWindowLimiter
	smsSendAPIKey         *fixedWindowLimiter
	smsSendIP             *fixedWindowLimiter
}

type fixedWindowLimiter struct {
	mu          sync.Mutex
	limit       int
	window      time.Duration
	entries     map[string]fixedWindowEntry
	lastCleanup time.Time
}

type fixedWindowEntry struct {
	windowStart time.Time
	lastSeen    time.Time
	count       int
}

type rateLimitKeyFunc func(*http.Request) string

func newRateLimiters() rateLimiters {
	return rateLimiters{
		authRegisterIP:        newFixedWindowLimiter(10, 15*time.Minute),
		authRegisterEmail:     newFixedWindowLimiter(5, 30*time.Minute),
		authVerifyIP:          newFixedWindowLimiter(30, 15*time.Minute),
		authVerifyEmail:       newFixedWindowLimiter(10, 15*time.Minute),
		authLoginIP:           newFixedWindowLimiter(40, 15*time.Minute),
		authLoginEmail:        newFixedWindowLimiter(12, 15*time.Minute),
		authForgotIP:          newFixedWindowLimiter(15, 15*time.Minute),
		authForgotEmail:       newFixedWindowLimiter(6, time.Hour),
		authResetIP:           newFixedWindowLimiter(20, 15*time.Minute),
		authPasswordChangeAcc: newFixedWindowLimiter(10, 30*time.Minute),
		invitationLookupIP:    newFixedWindowLimiter(120, time.Minute),
		mpesaCallbackIP:       newFixedWindowLimiter(240, time.Minute),
		paystackWebhookIP:     newFixedWindowLimiter(240, time.Minute),
		internalHeartbeatIP:   newFixedWindowLimiter(1200, time.Minute),
		internalReceiveIP:     newFixedWindowLimiter(1200, time.Minute),
		inviteAccount:         newFixedWindowLimiter(20, time.Hour),
		inviteTargetEmail:     newFixedWindowLimiter(5, time.Hour),
		paymentInitiationAcct: newFixedWindowLimiter(15, 10*time.Minute),
		paystackVerifyAcct:    newFixedWindowLimiter(30, 10*time.Minute),
		apiKeyMutationAcct:    newFixedWindowLimiter(20, 30*time.Minute),
		apiKeyRevealAcct:      newFixedWindowLimiter(20, 10*time.Minute),
		smsSendAPIKey:         newFixedWindowLimiter(120, time.Minute),
		smsSendIP:             newFixedWindowLimiter(240, time.Minute),
	}
}

func newFixedWindowLimiter(limit int, window time.Duration) *fixedWindowLimiter {
	if limit <= 0 || window <= 0 {
		return nil
	}
	return &fixedWindowLimiter{
		limit:   limit,
		window:  window,
		entries: make(map[string]fixedWindowEntry),
	}
}

func (l *fixedWindowLimiter) allow(key string, now time.Time) (bool, time.Duration) {
	if l == nil || strings.TrimSpace(key) == "" {
		return true, 0
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if l.lastCleanup.IsZero() || now.Sub(l.lastCleanup) >= l.window {
		for existingKey, entry := range l.entries {
			if now.Sub(entry.lastSeen) >= 2*l.window {
				delete(l.entries, existingKey)
			}
		}
		l.lastCleanup = now
	}

	entry := l.entries[key]
	if entry.windowStart.IsZero() || now.Sub(entry.windowStart) >= l.window {
		entry.windowStart = now
		entry.count = 0
	}
	entry.lastSeen = now
	entry.count++
	l.entries[key] = entry

	if entry.count <= l.limit {
		return true, 0
	}

	retryAfter := entry.windowStart.Add(l.window).Sub(now)
	if retryAfter < time.Second {
		retryAfter = time.Second
	}
	return false, retryAfter
}

func (a *application) rateLimitMiddleware(scope string, limiter *fixedWindowLimiter, keyFn rateLimitKeyFunc, message string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := ""
			if keyFn != nil {
				key = keyFn(r)
			}
			if !a.allowRateLimitedRequest(w, r, scope, limiter, key, message) {
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (a *application) enforceRateLimit(w http.ResponseWriter, r *http.Request, scope string, limiter *fixedWindowLimiter, key, message string) bool {
	return a.allowRateLimitedRequest(w, r, scope, limiter, key, message)
}

func (a *application) allowRateLimitedRequest(w http.ResponseWriter, r *http.Request, scope string, limiter *fixedWindowLimiter, key, message string) bool {
	key = strings.TrimSpace(key)
	if limiter == nil || key == "" {
		return true
	}

	allowed, retryAfter := limiter.allow(scope+":"+key, time.Now().UTC())
	if allowed {
		return true
	}

	a.rejectRateLimited(w, r, scope, limiter, retryAfter, message)
	return false
}

func (a *application) rejectRateLimited(w http.ResponseWriter, r *http.Request, scope string, limiter *fixedWindowLimiter, retryAfter time.Duration, message string) {
	if message == "" {
		message = "rate limit exceeded; try again later"
	}

	retryAfterSeconds := int(retryAfter / time.Second)
	if retryAfter%time.Second != 0 {
		retryAfterSeconds++
	}
	if retryAfterSeconds < 1 {
		retryAfterSeconds = 1
	}

	w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds))
	if limiter != nil {
		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(limiter.limit))
		w.Header().Set("X-RateLimit-Window", limiter.window.String())
	}

	a.logger.Printf(
		"rate limit exceeded; scope=%s ip=%s method=%s path=%s retry_after=%s",
		scope,
		rateLimitRequestIP(r),
		r.Method,
		r.URL.Path,
		retryAfter.Round(time.Second),
	)
	errorJSON(w, http.StatusTooManyRequests, message)
}

func rateLimitRequestIP(r *http.Request) string {
	remoteAddr := strings.TrimSpace(r.RemoteAddr)
	if remoteAddr == "" {
		return "unknown"
	}
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil && host != "" {
		return host
	}
	return remoteAddr
}

func rateLimitAccountID(r *http.Request) string {
	if acc, ok := accountFromContext(r.Context()); ok {
		return acc.ID.String()
	}
	return rateLimitRequestIP(r)
}

func rateLimitAPIKeyID(r *http.Request) string {
	if key, ok := apiKeyFromContext(r.Context()); ok {
		return key.ID.String()
	}
	return rateLimitRequestIP(r)
}

func rateLimitEmailKey(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
