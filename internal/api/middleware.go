// Copyright 2025 NAEOS contributors
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"sync"
	"time"
)

// RateLimiter implements a token-bucket rate limiter per client.
type RateLimiter struct {
	clients    map[string]*clientRecord
	mu         sync.Mutex
	rate       int
	window     time.Duration
	maxClients int
	done       chan struct{}
	stopOnce   sync.Once
	now        func() time.Time
}

type clientRecord struct {
	tokens     float64
	lastRefill time.Time
	lastSeen   time.Time
}

const defaultMaxClients = 10000

// NewRateLimiter creates a token bucket with the given capacity and refill period.
// Invalid limits are normalized to a one-request, one-second bucket so the
// limiter remains usable and its cleanup ticker always receives a positive period.
func NewRateLimiter(requestsPerWindow int, window time.Duration) *RateLimiter {
	if requestsPerWindow <= 0 {
		requestsPerWindow = 1
	}
	if window <= 0 {
		window = time.Second
	}
	rl := &RateLimiter{
		clients:    make(map[string]*clientRecord),
		rate:       requestsPerWindow,
		window:     window,
		maxClients: defaultMaxClients,
		done:       make(chan struct{}),
		now:        time.Now,
	}
	go rl.cleanup()
	return rl
}

// refill updates a client's token balance using elapsed time since its last
// refill. Fractional tokens are retained so frequent requests cannot starve
// replenishment when no single inter-request interval spans a whole window.
func (rl *RateLimiter) refill(record *clientRecord, now time.Time) {
	elapsed := now.Sub(record.lastRefill)
	if elapsed <= 0 {
		return
	}
	record.tokens += float64(elapsed) * float64(rl.rate) / float64(rl.window)
	if record.tokens > float64(rl.rate) {
		record.tokens = float64(rl.rate)
	}
	record.lastRefill = now
}

// Allow reports whether the given client has remaining rate limit tokens.
func (rl *RateLimiter) Allow(clientID string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := rl.now()
	record, exists := rl.clients[clientID]
	if !exists {
		if len(rl.clients) >= rl.maxClients {
			return false
		}
		rl.clients[clientID] = &clientRecord{
			tokens:     float64(rl.rate - 1),
			lastRefill: now,
			lastSeen:   now,
		}
		return true
	}

	rl.refill(record, now)
	record.lastSeen = now
	if record.tokens < 1 {
		return false
	}
	record.tokens--
	return true
}

// Rate returns the maximum requests per window.
func (rl *RateLimiter) Rate() int {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	return rl.rate
}

// Remaining returns the number of remaining requests for the given client.
func (rl *RateLimiter) Remaining(clientID string) int {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	record, exists := rl.clients[clientID]
	if !exists {
		return rl.rate
	}
	tokens := record.tokens
	elapsed := rl.now().Sub(record.lastRefill)
	if elapsed > 0 {
		tokens += float64(elapsed) * float64(rl.rate) / float64(rl.window)
	}
	if tokens > float64(rl.rate) {
		tokens = float64(rl.rate)
	}
	return int(tokens)
}

// ResetTime returns the timestamp when the rate limit window resets for the given client.
func (rl *RateLimiter) ResetTime(clientID string) time.Time {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	record, exists := rl.clients[clientID]
	if !exists {
		return rl.now()
	}
	now := rl.now()
	tokens := record.tokens
	elapsed := now.Sub(record.lastRefill)
	if elapsed > 0 {
		tokens += float64(elapsed) * float64(rl.rate) / float64(rl.window)
	}
	if tokens >= 1 {
		return now
	}
	wait := time.Duration((1 - tokens) * float64(rl.window) / float64(rl.rate))
	return now.Add(wait)
}

// Reset clears all client records from the rate limiter.
func (rl *RateLimiter) Reset() {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	rl.clients = make(map[string]*clientRecord)
}

func (rl *RateLimiter) cleanup() {
	ticker := time.NewTicker(rl.window)
	defer ticker.Stop()

	for {
		select {
		case <-rl.done:
			return
		case <-ticker.C:
			rl.mu.Lock()
			now := time.Now()
			for id, record := range rl.clients {
				if now.Sub(record.lastSeen) > rl.window*10 {
					delete(rl.clients, id)
				}
			}
			rl.mu.Unlock()
		}
	}
}

// Stop signals the cleanup goroutine to stop.
func (rl *RateLimiter) Stop() {
	rl.stopOnce.Do(func() { close(rl.done) })
}

// Middleware wraps an http.Handler with per-client rate limiting. Forwarded
// headers are ignored unless the request comes from an explicitly trusted proxy.
func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return rl.MiddlewareWithTrustedProxies(next, nil)
}

// MiddlewareWithTrustedProxies enables X-Forwarded-For only for connections
// whose immediate peer belongs to a configured trusted proxy CIDR.
func (rl *RateLimiter) MiddlewareWithTrustedProxies(next http.Handler, trustedProxies []netip.Prefix) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clientID := clientIP(r, trustedProxies).String()
		if !rl.Allow(clientID) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", rl.window.String())
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"success":false,"error":"rate limit exceeded"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (rec *statusRecorder) WriteHeader(code int) {
	rec.status = code
	rec.ResponseWriter.WriteHeader(code)
}

func (s *Server) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(rec, r)

		duration := time.Since(start)
		level := slog.LevelInfo
		if rec.status >= 500 {
			level = slog.LevelError
		} else if rec.status >= 400 {
			level = slog.LevelWarn
		}
		slog.LogAttrs(r.Context(), level, "request completed",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", rec.status),
			slog.String("duration", duration.String()),
			slog.String("request_id", RequestIDFromContext(r.Context())),
			slog.String("component", "api-server"),
		)
	})
}

type maxBytesBody struct {
	io.ReadCloser
	exceeded *bool
}

func (b *maxBytesBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			*b.exceeded = true
		}
	}
	return n, err
}

type maxBytesResponseWriter struct {
	http.ResponseWriter
	exceeded *bool
}

func (mw *maxBytesResponseWriter) WriteHeader(code int) {
	if *mw.exceeded {
		code = http.StatusRequestEntityTooLarge
	}
	mw.ResponseWriter.WriteHeader(code)
}

func (mw *maxBytesResponseWriter) Unwrap() http.ResponseWriter {
	return mw.ResponseWriter
}
