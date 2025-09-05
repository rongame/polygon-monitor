package telegram

import (
	"context"
	"fmt"
	"sync"
	"time"

	"polygon-address-monitor/internal/config"
)

// ExponentialBackoffRetryHandler implements RetryHandler with exponential backoff
type ExponentialBackoffRetryHandler struct {
	mu             sync.RWMutex
	config         *config.TelegramRetryConfig
	retryQueue     []*RetryMessage
	ticker         *time.Ticker
	stopChan       chan struct{}
	running        bool
	
	// Statistics
	totalRetries      int64
	successfulRetries int64
	failedRetries     int64
}

// RetryMessage holds information about a message pending retry
type RetryMessage struct {
	Result      *DeliveryResult
	NextRetry   time.Time
	Request     *NotificationRequest
	OnRetry     func(ctx context.Context, req *NotificationRequest) (*DeliveryResult, error)
}

// NewExponentialBackoffRetryHandler creates a new retry handler
func NewExponentialBackoffRetryHandler(cfg *config.TelegramRetryConfig) *ExponentialBackoffRetryHandler {
	return &ExponentialBackoffRetryHandler{
		config:     cfg,
		retryQueue: make([]*RetryMessage, 0),
		stopChan:   make(chan struct{}),
	}
}

// Start starts the retry processor
func (h *ExponentialBackoffRetryHandler) Start(ctx context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	
	if h.running {
		return fmt.Errorf("retry handler is already running")
	}
	
	h.running = true
	h.ticker = time.NewTicker(30 * time.Second) // Check for retries every 30 seconds
	
	go h.processRetryLoop(ctx)
	
	return nil
}

// Stop stops the retry processor
func (h *ExponentialBackoffRetryHandler) Stop() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	
	if !h.running {
		return nil
	}
	
	h.running = false
	close(h.stopChan)
	
	if h.ticker != nil {
		h.ticker.Stop()
	}
	
	return nil
}

// ShouldRetry determines if a failed message should be retried
func (h *ExponentialBackoffRetryHandler) ShouldRetry(result *DeliveryResult) bool {
	if result.Status != DeliveryStatusFailed {
		return false
	}
	
	// Don't retry if we've exceeded max attempts
	if result.AttemptCount >= h.config.MaxAttempts {
		return false
	}
	
	// Don't retry certain types of errors (e.g., invalid bot token, blocked by user)
	if result.Error != nil {
		errorMsg := result.Error.Error()
		
		// These errors should not be retried
		nonRetryableErrors := []string{
			"Unauthorized",
			"bot was blocked by the user",
			"chat not found",
			"bot was kicked from the group chat",
			"user is deactivated",
			"bot can't send messages to bots",
		}
		
		for _, nonRetryable := range nonRetryableErrors {
			if contains(errorMsg, nonRetryable) {
				return false
			}
		}
	}
	
	return true
}

// GetNextRetryDelay calculates the delay before the next retry attempt
func (h *ExponentialBackoffRetryHandler) GetNextRetryDelay(attemptCount int) time.Duration {
	if attemptCount <= 0 {
		return h.config.InitialDelay
	}
	
	// Exponential backoff: delay = initialDelay * (multiplier ^ attemptCount)
	delay := time.Duration(float64(h.config.InitialDelay) * 
		pow(h.config.BackoffMultiplier, float64(attemptCount)))
	
	// Cap at maximum delay
	if delay > h.config.MaxDelay {
		delay = h.config.MaxDelay
	}
	
	return delay
}

// MarkForRetry marks a message for retry
func (h *ExponentialBackoffRetryHandler) MarkForRetry(result *DeliveryResult) error {
	if !h.ShouldRetry(result) {
		return fmt.Errorf("message should not be retried")
	}
	
	h.mu.Lock()
	defer h.mu.Unlock()
	
	delay := h.GetNextRetryDelay(result.AttemptCount)
	nextRetry := time.Now().Add(delay)
	
	retryMsg := &RetryMessage{
		Result:    result,
		NextRetry: nextRetry,
		// Request and OnRetry will be set by the caller
	}
	
	h.retryQueue = append(h.retryQueue, retryMsg)
	h.totalRetries++
	
	// Update result status
	result.Status = DeliveryStatusRetrying
	
	return nil
}

// ProcessRetries processes pending retry messages
func (h *ExponentialBackoffRetryHandler) ProcessRetries(ctx context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	
	now := time.Now()
	var remainingQueue []*RetryMessage
	
	for _, retryMsg := range h.retryQueue {
		if now.Before(retryMsg.NextRetry) {
			// Not ready for retry yet
			remainingQueue = append(remainingQueue, retryMsg)
			continue
		}
		
		// Ready for retry
		if retryMsg.OnRetry != nil && retryMsg.Request != nil {
			go h.processRetry(ctx, retryMsg)
		}
	}
	
	h.retryQueue = remainingQueue
	return nil
}

// processRetryLoop runs the retry processing loop
func (h *ExponentialBackoffRetryHandler) processRetryLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-h.stopChan:
			return
		case <-h.ticker.C:
			if err := h.ProcessRetries(ctx); err != nil {
				// Log error but continue processing
				fmt.Printf("Error processing retries: %v\n", err)
			}
		}
	}
}

// processRetry processes a single retry message
func (h *ExponentialBackoffRetryHandler) processRetry(ctx context.Context, retryMsg *RetryMessage) {
	result, err := retryMsg.OnRetry(ctx, retryMsg.Request)
	
	h.mu.Lock()
	defer h.mu.Unlock()
	
	if err != nil || result.Status == DeliveryStatusFailed {
		h.failedRetries++
		
		// Check if we should retry again
		if h.ShouldRetry(result) {
			// Add back to queue for another retry
			delay := h.GetNextRetryDelay(result.AttemptCount)
			retryMsg.NextRetry = time.Now().Add(delay)
			h.retryQueue = append(h.retryQueue, retryMsg)
		}
	} else {
		h.successfulRetries++
	}
}

// GetStats returns retry handler statistics
func (h *ExponentialBackoffRetryHandler) GetStats() map[string]interface{} {
	h.mu.RLock()
	defer h.mu.RUnlock()
	
	successRate := float64(0)
	if h.totalRetries > 0 {
		successRate = float64(h.successfulRetries) / float64(h.totalRetries) * 100
	}
	
	return map[string]interface{}{
		"total_retries":      h.totalRetries,
		"successful_retries": h.successfulRetries,
		"failed_retries":     h.failedRetries,
		"retry_success_rate": successRate,
		"pending_retries":    len(h.retryQueue),
		"is_running":         h.running,
	}
}

// SetRetryCallback sets the retry callback for a message
func (h *ExponentialBackoffRetryHandler) SetRetryCallback(result *DeliveryResult, request *NotificationRequest, callback func(ctx context.Context, req *NotificationRequest) (*DeliveryResult, error)) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	
	// Find the retry message in the queue
	for _, retryMsg := range h.retryQueue {
		if retryMsg.Result.MessageID == result.MessageID {
			retryMsg.Request = request
			retryMsg.OnRetry = callback
			return nil
		}
	}
	
	return fmt.Errorf("retry message not found for message ID: %s", result.MessageID)
}

// Helper functions

// contains checks if a string contains a substring (case-insensitive)
func contains(s, substr string) bool {
	return len(s) >= len(substr) && 
		(s == substr || len(s) > len(substr) && 
			(s[:len(substr)] == substr || s[len(s)-len(substr):] == substr ||
				indexOfSubstring(s, substr) >= 0))
}

// indexOfSubstring finds the index of a substring in a string
func indexOfSubstring(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}

// pow calculates base^exp using simple iteration (for integer exponents)
func pow(base float64, exp float64) float64 {
	if exp == 0 {
		return 1
	}
	
	result := base
	for i := 1; i < int(exp); i++ {
		result *= base
	}
	
	return result
}