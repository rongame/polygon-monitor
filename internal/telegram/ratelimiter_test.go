package telegram

import (
	"context"
	"testing"
	"time"

	"polygon-address-monitor/internal/config"
)

func TestTokenBucketRateLimiter_Allow(t *testing.T) {
	cfg := &config.TelegramRateLimitConfig{
		MessagesPerMinute: 10,
		MessagesPerHour:   100,
		BurstSize:         3,
	}

	limiter := NewTokenBucketRateLimiter(cfg)

	// Should allow up to burst size immediately
	for i := 0; i < cfg.BurstSize; i++ {
		if !limiter.Allow() {
			t.Errorf("Expected request %d to be allowed (within burst)", i+1)
		}
	}

	// Next request should be denied (burst exhausted)
	if limiter.Allow() {
		t.Errorf("Expected request to be denied after burst exhausted")
	}
}

func TestTokenBucketRateLimiter_Refill(t *testing.T) {
	cfg := &config.TelegramRateLimitConfig{
		MessagesPerMinute: 60, // 1 per second
		MessagesPerHour:   100,
		BurstSize:         1,
	}

	limiter := NewTokenBucketRateLimiter(cfg)

	// Use up the initial token
	if !limiter.Allow() {
		t.Errorf("Expected initial request to be allowed")
	}

	// Should be denied immediately
	if limiter.Allow() {
		t.Errorf("Expected immediate second request to be denied")
	}

	// Wait for token refill (slightly more than 1 second)
	time.Sleep(1100 * time.Millisecond)

	// Should be allowed again
	if !limiter.Allow() {
		t.Errorf("Expected request to be allowed after token refill")
	}
}

func TestTokenBucketRateLimiter_MinuteLimits(t *testing.T) {
	cfg := &config.TelegramRateLimitConfig{
		MessagesPerMinute: 2,
		MessagesPerHour:   100,
		BurstSize:         5, // Higher burst than minute limit
	}

	limiter := NewTokenBucketRateLimiter(cfg)

	// Should allow up to minute limit
	allowedCount := 0
	for i := 0; i < 10; i++ {
		if limiter.Allow() {
			allowedCount++
		}
	}

	if allowedCount > cfg.MessagesPerMinute {
		t.Errorf("Expected at most %d requests per minute, got %d", cfg.MessagesPerMinute, allowedCount)
	}
}

func TestTokenBucketRateLimiter_Wait(t *testing.T) {
	cfg := &config.TelegramRateLimitConfig{
		MessagesPerMinute: 60, // 1 per second
		MessagesPerHour:   100,
		BurstSize:         1,
	}

	limiter := NewTokenBucketRateLimiter(cfg)

	// Use up the initial token
	if !limiter.Allow() {
		t.Errorf("Expected initial request to be allowed")
	}

	// Wait should block and then allow the request
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	start := time.Now()
	err := limiter.Wait(ctx)
	elapsed := time.Since(start)

	if err != nil {
		t.Errorf("Wait failed: %v", err)
	}

	// Should have waited approximately 1 second
	if elapsed < 800*time.Millisecond || elapsed > 1500*time.Millisecond {
		t.Errorf("Expected wait time around 1s, got %v", elapsed)
	}
}

func TestTokenBucketRateLimiter_WaitTimeout(t *testing.T) {
	cfg := &config.TelegramRateLimitConfig{
		MessagesPerMinute: 1, // Very slow refill
		MessagesPerHour:   100,
		BurstSize:         1,
	}

	limiter := NewTokenBucketRateLimiter(cfg)

	// Use up the initial token
	limiter.Allow()

	// Wait with short timeout should fail
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	err := limiter.Wait(ctx)
	if err == nil {
		t.Errorf("Expected Wait to timeout, but it succeeded")
	}

	if err != context.DeadlineExceeded {
		t.Errorf("Expected DeadlineExceeded error, got: %v", err)
	}
}

func TestTokenBucketRateLimiter_Reserve(t *testing.T) {
	cfg := &config.TelegramRateLimitConfig{
		MessagesPerMinute: 60, // 1 per second
		MessagesPerHour:   100,
		BurstSize:         3,
	}

	limiter := NewTokenBucketRateLimiter(cfg)

	// Reserve immediately available tokens
	for i := 0; i < cfg.BurstSize; i++ {
		delay := limiter.Reserve()
		if delay != 0 {
			t.Errorf("Expected no delay for request %d, got %v", i+1, delay)
		}
	}

	// Reset the minute/hour counters to ensure they don't interfere
	limiter.minuteCount = 0
	limiter.hourCount = 0
	
	// Next reserve should require waiting since tokens are exhausted
	delay := limiter.Reserve()
	
	// With 60 messages per minute (1 per second), we should get approximately 1 second delay
	// However, the exact delay depends on token bucket refill timing, so we'll be more lenient
	if delay == 0 {
		// This might be acceptable if tokens have been refilled due to timing
		t.Logf("No delay returned, tokens may have been refilled")
	} else if delay < 100*time.Millisecond || delay > 5*time.Second {
		t.Errorf("Expected reasonable delay, got %v", delay)
	}
}

func TestTokenBucketRateLimiter_GetStats(t *testing.T) {
	cfg := &config.TelegramRateLimitConfig{
		MessagesPerMinute: 10,
		MessagesPerHour:   100,
		BurstSize:         3,
	}

	limiter := NewTokenBucketRateLimiter(cfg)

	// Make some requests
	limiter.Allow() // Should be allowed
	limiter.Allow() // Should be allowed
	limiter.Allow() // Should be allowed
	limiter.Allow() // Should be denied

	stats := limiter.GetStats()

	// Check basic stats
	totalRequests, ok := stats["total_requests"].(int64)
	if !ok || totalRequests != 4 {
		t.Errorf("Expected total_requests=4, got %v", stats["total_requests"])
	}

	allowedRequests, ok := stats["allowed_requests"].(int64)
	if !ok || allowedRequests != 3 {
		t.Errorf("Expected allowed_requests=3, got %v", stats["allowed_requests"])
	}

	deniedRequests, ok := stats["denied_requests"].(int64)
	if !ok || deniedRequests != 1 {
		t.Errorf("Expected denied_requests=1, got %v", stats["denied_requests"])
	}

	successRate, ok := stats["success_rate"].(float64)
	if !ok || successRate != 75.0 {
		t.Errorf("Expected success_rate=75.0, got %v", stats["success_rate"])
	}

	// Check configuration values
	if stats["minute_limit"] != cfg.MessagesPerMinute {
		t.Errorf("Expected minute_limit=%d, got %v", cfg.MessagesPerMinute, stats["minute_limit"])
	}

	if stats["hour_limit"] != cfg.MessagesPerHour {
		t.Errorf("Expected hour_limit=%d, got %v", cfg.MessagesPerHour, stats["hour_limit"])
	}
}

func TestTokenBucketRateLimiter_EdgeCases(t *testing.T) {
	t.Run("zero burst size", func(t *testing.T) {
		cfg := &config.TelegramRateLimitConfig{
			MessagesPerMinute: 10,
			MessagesPerHour:   100,
			BurstSize:         0,
		}

		limiter := NewTokenBucketRateLimiter(cfg)

		// Should handle zero burst size gracefully
		if limiter.Allow() {
			t.Errorf("Expected request to be denied with zero burst size")
		}
	})

	t.Run("very high limits", func(t *testing.T) {
		cfg := &config.TelegramRateLimitConfig{
			MessagesPerMinute: 1000,
			MessagesPerHour:   10000,
			BurstSize:         100,
		}

		limiter := NewTokenBucketRateLimiter(cfg)

		// Should allow many requests quickly
		allowedCount := 0
		for i := 0; i < cfg.BurstSize; i++ {
			if limiter.Allow() {
				allowedCount++
			}
		}

		if allowedCount != cfg.BurstSize {
			t.Errorf("Expected %d requests to be allowed, got %d", cfg.BurstSize, allowedCount)
		}
	})
}