package telegram

import (
	"context"
	"fmt"
	"sync"
	"time"

	"polygon-address-monitor/internal/config"
	"polygon-address-monitor/pkg/logger"
)

// NotificationService implements the main notification service
type NotificationService struct {
	mu           sync.RWMutex
	config       *config.TelegramConfig
	client       BotClientInterface
	retryHandler *ExponentialBackoffRetryHandler
	logger       *logger.Logger
	
	// State management
	running      bool
	ctx          context.Context
	cancel       context.CancelFunc
	
	// Statistics and delivery tracking
	stats        *NotificationStats
	deliveryLog  []*DeliveryResult
	maxLogSize   int
}

// NewNotificationService creates a new notification service
func NewNotificationService(cfg *config.TelegramConfig, logger *logger.Logger) (*NotificationService, error) {
	if !cfg.Enabled {
		return nil, fmt.Errorf("telegram notifications are disabled in configuration")
	}
	
	// Create bot client
	client, err := NewBotClient(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create bot client: %w", err)
	}
	
	// Create retry handler
	retryHandler := NewExponentialBackoffRetryHandler(&cfg.RetryConfig)
	
	service := &NotificationService{
		config:       cfg,
		client:       client,
		retryHandler: retryHandler,
		logger:       logger,
		stats: &NotificationStats{
			LastUpdate: time.Now(),
		},
		deliveryLog: make([]*DeliveryResult, 0),
		maxLogSize:  1000, // Keep last 1000 delivery results
	}
	
	return service, nil
}

// NewNotificationServiceWithClient creates a new notification service with a custom bot client (for testing)
func NewNotificationServiceWithClient(cfg *config.TelegramConfig, logger *logger.Logger, client BotClientInterface) (*NotificationService, error) {
	if !cfg.Enabled {
		return nil, fmt.Errorf("telegram notifications are disabled in configuration")
	}
	
	// Create retry handler
	retryHandler := NewExponentialBackoffRetryHandler(&cfg.RetryConfig)
	
	service := &NotificationService{
		config:       cfg,
		client:       client,
		retryHandler: retryHandler,
		logger:       logger,
		stats: &NotificationStats{
			LastUpdate: time.Now(),
		},
		deliveryLog: make([]*DeliveryResult, 0),
		maxLogSize:  1000,
	}
	
	return service, nil
}

// Start starts the notification service
func (s *NotificationService) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	if s.running {
		return fmt.Errorf("notification service is already running")
	}
	
	s.ctx, s.cancel = context.WithCancel(ctx)
	s.running = true
	
	// Start retry handler
	if err := s.retryHandler.Start(s.ctx); err != nil {
		s.running = false
		return fmt.Errorf("failed to start retry handler: %w", err)
	}
	
	s.logger.Info("Telegram notification service started")
	return nil
}

// Stop stops the notification service gracefully
func (s *NotificationService) Stop(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	if !s.running {
		return nil
	}
	
	s.running = false
	
	// Stop retry handler
	if err := s.retryHandler.Stop(); err != nil {
		s.logger.Warn("Error stopping retry handler", "error", err)
	}
	
	// Close client
	if err := s.client.Close(); err != nil {
		s.logger.Warn("Error closing bot client", "error", err)
	}
	
	// Cancel context
	if s.cancel != nil {
		s.cancel()
	}
	
	s.logger.Info("Telegram notification service stopped")
	return nil
}

// SendNotification sends a single notification
func (s *NotificationService) SendNotification(ctx context.Context, req *NotificationRequest) (*DeliveryResult, error) {
	if !s.running {
		return nil, fmt.Errorf("notification service is not running")
	}
	
	// Check if we're in quiet hours and request is not high priority
	if s.IsQuietHours() && req.Level != LevelHigh {
		result := &DeliveryResult{
			Status:    DeliveryStatusFailed,
			Error:     fmt.Errorf("message suppressed due to quiet hours"),
			Timestamp: time.Now(),
		}
		s.logDeliveryResult(result)
		return result, nil
	}
	
	// Use configured chat IDs if not specified in request
	chatIDs := req.ChatIDs
	if len(chatIDs) == 0 {
		chatIDs = s.config.ChatIDs
	}
	
	if len(chatIDs) == 0 {
		return nil, fmt.Errorf("no chat IDs configured")
	}
	
	// Send to first chat (for single notification)
	chatID := chatIDs[0]
	
	result, err := s.client.SendFormattedMessage(ctx, chatID, req.MessageType, req.Data)
	if err != nil {
		s.stats.TotalFailed++
		
		// Mark for retry if appropriate
		if s.retryHandler.ShouldRetry(result) {
			if retryErr := s.retryHandler.MarkForRetry(result); retryErr == nil {
				s.stats.TotalRetries++
				
				// Set retry callback
				s.retryHandler.SetRetryCallback(result, req, s.retrySendNotification)
			}
		}
	} else {
		s.stats.TotalSent++
	}
	
	// Update statistics
	s.updateStats()
	
	// Log delivery result
	s.logDeliveryResult(result)
	
	return result, err
}

// SendBulkNotifications sends multiple notifications
func (s *NotificationService) SendBulkNotifications(ctx context.Context, reqs []*NotificationRequest) ([]*DeliveryResult, error) {
	if !s.running {
		return nil, fmt.Errorf("notification service is not running")
	}
	
	results := make([]*DeliveryResult, 0, len(reqs))
	
	for _, req := range reqs {
		result, err := s.SendNotification(ctx, req)
		if err != nil {
			// Log error but continue with other requests
			s.logger.Warn("Failed to send notification", "error", err, "message_type", req.MessageType)
		}
		if result != nil {
			results = append(results, result)
		}
	}
	
	return results, nil
}

// IsQuietHours checks if current time is within quiet hours
func (s *NotificationService) IsQuietHours() bool {
	return s.client.IsQuietHours()
}

// GetStats returns delivery statistics
func (s *NotificationService) GetStats() *NotificationStats {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	// Update success rate
	total := s.stats.TotalSent + s.stats.TotalFailed
	if total > 0 {
		s.stats.SuccessRate = float64(s.stats.TotalSent) / float64(total) * 100
	}
	
	// Calculate average delay from recent deliveries
	s.calculateAverageDelay()
	
	s.stats.LastUpdate = time.Now()
	return s.stats
}

// Health returns the health status of the notification service
func (s *NotificationService) Health() error {
	if !s.running {
		return fmt.Errorf("notification service is not running")
	}
	
	// Check bot client health
	if err := s.client.Health(); err != nil {
		return fmt.Errorf("bot client health check failed: %w", err)
	}
	
	return nil
}

// GetDetailedStats returns detailed statistics including client and retry handler stats
func (s *NotificationService) GetDetailedStats() map[string]interface{} {
	stats := map[string]interface{}{
		"service_running": s.running,
		"quiet_hours":     s.IsQuietHours(),
		"delivery_log_size": len(s.deliveryLog),
	}
	
	// Add notification stats
	notificationStats := s.GetStats()
	stats["total_sent"] = notificationStats.TotalSent
	stats["total_failed"] = notificationStats.TotalFailed
	stats["total_retries"] = notificationStats.TotalRetries
	stats["success_rate"] = notificationStats.SuccessRate
	stats["average_delay"] = notificationStats.AverageDelay.String()
	stats["last_update"] = notificationStats.LastUpdate
	
	// Add client stats
	clientStats := s.client.GetStats()
	for k, v := range clientStats {
		stats["client_"+k] = v
	}
	
	// Add retry handler stats
	retryStats := s.retryHandler.GetStats()
	for k, v := range retryStats {
		stats["retry_"+k] = v
	}
	
	return stats
}

// GetRecentDeliveries returns recent delivery results
func (s *NotificationService) GetRecentDeliveries(limit int) []*DeliveryResult {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	if limit <= 0 || limit > len(s.deliveryLog) {
		limit = len(s.deliveryLog)
	}
	
	// Return the most recent deliveries
	start := len(s.deliveryLog) - limit
	return s.deliveryLog[start:]
}

// Private methods

// retrySendNotification is called by the retry handler to retry a failed notification
func (s *NotificationService) retrySendNotification(ctx context.Context, req *NotificationRequest) (*DeliveryResult, error) {
	// Use configured chat IDs if not specified in request
	chatIDs := req.ChatIDs
	if len(chatIDs) == 0 {
		chatIDs = s.config.ChatIDs
	}
	
	if len(chatIDs) == 0 {
		return &DeliveryResult{
			Status:    DeliveryStatusFailed,
			Error:     fmt.Errorf("no chat IDs configured"),
			Timestamp: time.Now(),
		}, fmt.Errorf("no chat IDs configured")
	}
	
	// Send to first chat
	chatID := chatIDs[0]
	
	result, err := s.client.SendFormattedMessage(ctx, chatID, req.MessageType, req.Data)
	
	// Update statistics
	if err != nil {
		s.stats.TotalFailed++
	} else {
		s.stats.TotalSent++
	}
	
	s.logDeliveryResult(result)
	return result, err
}

// updateStats updates internal statistics
func (s *NotificationService) updateStats() {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	total := s.stats.TotalSent + s.stats.TotalFailed
	if total > 0 {
		s.stats.SuccessRate = float64(s.stats.TotalSent) / float64(total) * 100
	}
	
	s.stats.LastUpdate = time.Now()
}

// logDeliveryResult logs a delivery result and maintains the delivery log
func (s *NotificationService) logDeliveryResult(result *DeliveryResult) {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	s.deliveryLog = append(s.deliveryLog, result)
	
	// Maintain maximum log size
	if len(s.deliveryLog) > s.maxLogSize {
		// Remove oldest entries
		s.deliveryLog = s.deliveryLog[len(s.deliveryLog)-s.maxLogSize:]
	}
}

// calculateAverageDelay calculates the average delay from recent delivery results
func (s *NotificationService) calculateAverageDelay() {
	if len(s.deliveryLog) == 0 {
		return
	}
	
	// Look at the last 100 deliveries or all if less than 100
	limit := 100
	if len(s.deliveryLog) < limit {
		limit = len(s.deliveryLog)
	}
	
	recentDeliveries := s.deliveryLog[len(s.deliveryLog)-limit:]
	
	var totalDelay time.Duration
	validSamples := 0
	
	for _, delivery := range recentDeliveries {
		if delivery.Status == DeliveryStatusSent && delivery.AttemptCount > 1 {
			// This was a retry, so it had some delay
			// Estimate delay based on attempt count
			estimatedDelay := time.Duration(delivery.AttemptCount) * s.config.RetryConfig.InitialDelay
			totalDelay += estimatedDelay
			validSamples++
		}
	}
	
	if validSamples > 0 {
		s.stats.AverageDelay = totalDelay / time.Duration(validSamples)
	} else {
		s.stats.AverageDelay = 0
	}
}