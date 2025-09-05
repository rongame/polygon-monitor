package telegram

import (
	"context"
	"sync"
	"time"

	"polygon-address-monitor/internal/config"
)

// TokenBucketRateLimiter implements rate limiting using the token bucket algorithm
type TokenBucketRateLimiter struct {
	mu                sync.Mutex
	tokens            float64
	maxTokens         int
	refillRate        float64 // tokens per second
	lastRefill        time.Time
	burstSize         int
	minuteCount       int
	hourCount         int
	minuteResetTime   time.Time
	hourResetTime     time.Time
	messagesPerMinute int
	messagesPerHour   int
	
	// Statistics
	totalRequests    int64
	allowedRequests  int64
	deniedRequests   int64
}

// NewTokenBucketRateLimiter creates a new rate limiter with the given configuration
func NewTokenBucketRateLimiter(cfg *config.TelegramRateLimitConfig) *TokenBucketRateLimiter {
	now := time.Now()
	
	return &TokenBucketRateLimiter{
		tokens:            float64(cfg.BurstSize),
		maxTokens:         cfg.BurstSize,
		refillRate:        float64(cfg.MessagesPerMinute) / 60.0, // convert to per-second rate
		lastRefill:        now,
		burstSize:         cfg.BurstSize,
		messagesPerMinute: cfg.MessagesPerMinute,
		messagesPerHour:   cfg.MessagesPerHour,
		minuteResetTime:   now.Add(time.Minute),
		hourResetTime:     now.Add(time.Hour),
	}
}

// Allow checks if a request is allowed under current rate limits
func (r *TokenBucketRateLimiter) Allow() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	r.totalRequests++
	
	// Refill tokens based on time elapsed
	r.refillTokens()
	
	// Check time-based limits first
	if !r.checkTimeLimits() {
		r.deniedRequests++
		return false
	}
	
	// Check token bucket
	if r.tokens >= 1.0 {
		r.tokens--
		r.allowedRequests++
		r.minuteCount++
		r.hourCount++
		return true
	}
	
	r.deniedRequests++
	return false
}

// Wait waits until the next request is allowed
func (r *TokenBucketRateLimiter) Wait(ctx context.Context) error {
	for {
		if r.Allow() {
			return nil
		}
		
		// Calculate wait time
		waitTime := r.calculateWaitTime()
		
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(waitTime):
			// Continue to check again
		}
	}
}

// Reserve reserves a token for future use and returns the wait duration
func (r *TokenBucketRateLimiter) Reserve() time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	r.refillTokens()
	
	// Check if we can accommodate immediately
	if r.tokens >= 1.0 && r.checkTimeLimits() {
		r.tokens--
		r.minuteCount++
		r.hourCount++
		return 0
	}
	
	return r.calculateWaitTime()
}

// GetStats returns rate limiting statistics
func (r *TokenBucketRateLimiter) GetStats() map[string]interface{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	successRate := float64(0)
	if r.totalRequests > 0 {
		successRate = float64(r.allowedRequests) / float64(r.totalRequests) * 100
	}
	
	return map[string]interface{}{
		"total_requests":     r.totalRequests,
		"allowed_requests":   r.allowedRequests,
		"denied_requests":    r.deniedRequests,
		"success_rate":       successRate,
		"current_tokens":     r.tokens,
		"max_tokens":         r.maxTokens,
		"minute_count":       r.minuteCount,
		"hour_count":         r.hourCount,
		"minute_limit":       r.messagesPerMinute,
		"hour_limit":         r.messagesPerHour,
		"refill_rate":        r.refillRate,
	}
}

// refillTokens refills the token bucket based on elapsed time
func (r *TokenBucketRateLimiter) refillTokens() {
	now := time.Now()
	elapsed := now.Sub(r.lastRefill).Seconds()
	
	tokensToAdd := elapsed * r.refillRate
	r.tokens = min(r.tokens+tokensToAdd, float64(r.maxTokens))
	r.lastRefill = now
}

// checkTimeLimits checks minute and hour limits
func (r *TokenBucketRateLimiter) checkTimeLimits() bool {
	now := time.Now()
	
	// Reset minute counter if needed
	if now.After(r.minuteResetTime) {
		r.minuteCount = 0
		r.minuteResetTime = now.Add(time.Minute)
	}
	
	// Reset hour counter if needed
	if now.After(r.hourResetTime) {
		r.hourCount = 0
		r.hourResetTime = now.Add(time.Hour)
	}
	
	// Check limits
	return r.minuteCount < r.messagesPerMinute && r.hourCount < r.messagesPerHour
}

// calculateWaitTime calculates how long to wait before the next request can be allowed
func (r *TokenBucketRateLimiter) calculateWaitTime() time.Duration {
	// Calculate time until next token is available
	tokenWait := time.Duration(0)
	if r.tokens < 1.0 {
		tokensNeeded := 1.0 - r.tokens
		tokenWait = time.Duration(tokensNeeded/r.refillRate) * time.Second
	}
	
	// Calculate time until minute limit resets
	minuteWait := time.Duration(0)
	if r.minuteCount >= r.messagesPerMinute {
		minuteWait = time.Until(r.minuteResetTime)
	}
	
	// Calculate time until hour limit resets
	hourWait := time.Duration(0)
	if r.hourCount >= r.messagesPerHour {
		hourWait = time.Until(r.hourResetTime)
	}
	
	// Return the maximum of all wait times
	return max(tokenWait, minuteWait, hourWait)
}

// min returns the minimum of two float64 values
func min(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

// max returns the maximum of three durations
func max(durations ...time.Duration) time.Duration {
	maxDuration := time.Duration(0)
	for _, d := range durations {
		if d > maxDuration {
			maxDuration = d
		}
	}
	return maxDuration
}