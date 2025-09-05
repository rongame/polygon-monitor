package telegram

import (
	"context"
	"fmt"
	"testing"
	"time"

	"polygon-address-monitor/internal/config"
	"polygon-address-monitor/pkg/logger"
)

// createTestLogger creates a logger for testing
func createTestLogger() *logger.Logger {
	cfg := &logger.Config{
		Level:  "info",
		Format: "text",
		Output: "stderr", // Use stderr to avoid cluttering test output
	}
	return logger.NewWithConfig(cfg)
}

// mockBotClient implements BotClientInterface for testing
type mockBotClient struct {
	sendMessageError   error
	isQuietHours       bool
	healthError        error
	messagesSent       int
	sentMessages       []string
}

func newMockBotClient() *mockBotClient {
	return &mockBotClient{
		sentMessages: make([]string, 0),
	}
}

func (m *mockBotClient) SendMessage(ctx context.Context, chatID string, message string) (*DeliveryResult, error) {
	if m.sendMessageError != nil {
		return &DeliveryResult{
			ChatID:    chatID,
			Status:    DeliveryStatusFailed,
			Error:     m.sendMessageError,
			Timestamp: time.Now(),
		}, m.sendMessageError
	}

	m.messagesSent++
	m.sentMessages = append(m.sentMessages, message)

	return &DeliveryResult{
		ChatID:        chatID,
		Status:        DeliveryStatusSent,
		Timestamp:     time.Now(),
		TelegramMsgID: m.messagesSent,
	}, nil
}

func (m *mockBotClient) SendFormattedMessage(ctx context.Context, chatID string, msgType MessageType, data map[string]interface{}) (*DeliveryResult, error) {
	// Simple mock implementation - just format the message type and send
	message := fmt.Sprintf("Mock message: %s", msgType)
	return m.SendMessage(ctx, chatID, message)
}

func (m *mockBotClient) IsQuietHours() bool {
	return m.isQuietHours
}

func (m *mockBotClient) GetStats() map[string]interface{} {
	return map[string]interface{}{
		"messages_sent": m.messagesSent,
		"sent_messages": m.sentMessages,
	}
}

func (m *mockBotClient) Health() error {
	return m.healthError
}

func (m *mockBotClient) Close() error {
	return nil
}

func TestNotificationService_Creation(t *testing.T) {
	tests := []struct {
		name       string
		config     *config.TelegramConfig
		shouldFail bool
	}{
		{
			name: "valid configuration",
			config: &config.TelegramConfig{
				BotToken: "test-token",
				ChatIDs:  []string{"123456789"},
				Enabled:  true,
				Timeout:  30 * time.Second,
				RetryConfig: config.TelegramRetryConfig{
					MaxAttempts:       3,
					InitialDelay:      1 * time.Second,
					MaxDelay:          30 * time.Second,
					BackoffMultiplier: 2.0,
				},
				RateLimit: config.TelegramRateLimitConfig{
					MessagesPerMinute: 20,
					MessagesPerHour:   100,
					BurstSize:         3,
				},
				Templates: config.TelegramTemplateConfig{
					TransactionIn:  "Test transaction in: {{.Amount}}",
					TransactionOut: "Test transaction out: {{.Amount}}",
					SystemStatus:   "Test system: {{.Status}}",
					LargeAmount:    "Test large: {{.Amount}}",
				},
			},
			shouldFail: false,
		},
		{
			name: "disabled configuration",
			config: &config.TelegramConfig{
				Enabled: false,
			},
			shouldFail: true,
		},
		{
			name: "missing bot token",
			config: &config.TelegramConfig{
				Enabled:  true,
				BotToken: "",
			},
			shouldFail: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testLogger := createTestLogger()
			mockClient := newMockBotClient()
			
			// Use the mock client constructor for successful cases, regular constructor for failure cases
			var service *NotificationService
			var err error
			
			if tt.shouldFail {
				service, err = NewNotificationService(tt.config, testLogger)
			} else {
				service, err = NewNotificationServiceWithClient(tt.config, testLogger, mockClient)
			}

			if tt.shouldFail {
				if err == nil {
					t.Errorf("Expected service creation to fail, but it succeeded")
				}
				return
			}

			if err != nil {
				t.Errorf("Unexpected error creating service: %v", err)
				return
			}

			if service == nil {
				t.Errorf("Expected service to be created, got nil")
			}
		})
	}
}

func TestNotificationService_StartStop(t *testing.T) {
	cfg := &config.TelegramConfig{
		BotToken: "test-token",
		ChatIDs:  []string{"123456789"},
		Enabled:  true,
		Timeout:  30 * time.Second,
		RetryConfig: config.TelegramRetryConfig{
			MaxAttempts:       3,
			InitialDelay:      1 * time.Second,
			MaxDelay:          30 * time.Second,
			BackoffMultiplier: 2.0,
		},
		RateLimit: config.TelegramRateLimitConfig{
			MessagesPerMinute: 20,
			MessagesPerHour:   100,
			BurstSize:         3,
		},
		Templates: config.TelegramTemplateConfig{
			TransactionIn: "Test: {{.Amount}}",
		},
	}

	testLogger := createTestLogger()
	mockClient := newMockBotClient()
	service, err := NewNotificationServiceWithClient(cfg, testLogger, mockClient)
	if err != nil {
		t.Fatalf("Failed to create service: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Test Start
	err = service.Start(ctx)
	if err != nil {
		t.Errorf("Failed to start service: %v", err)
	}

	// Test double start (should fail)
	err = service.Start(ctx)
	if err == nil {
		t.Errorf("Expected second start to fail, but it succeeded")
	}

	// Test Stop
	err = service.Stop(ctx)
	if err != nil {
		t.Errorf("Failed to stop service: %v", err)
	}

	// Test double stop (should not fail)
	err = service.Stop(ctx)
	if err != nil {
		t.Errorf("Second stop should not fail, got: %v", err)
	}
}

func TestNotificationService_QuietHours(t *testing.T) {
	cfg := &config.TelegramConfig{
		BotToken: "test-token",
		ChatIDs:  []string{"123456789"},
		Enabled:  true,
		QuietHours: config.TelegramQuietHours{
			Enabled:  true,
			Start:    "22:00",
			End:      "08:00",
			Timezone: "UTC",
		},
		RateLimit: config.TelegramRateLimitConfig{
			MessagesPerMinute: 20,
			MessagesPerHour:   100,
			BurstSize:         3,
		},
		Templates: config.TelegramTemplateConfig{
			TransactionIn: "Test: {{.Amount}}",
		},
	}

	testLogger := createTestLogger()
	mockClient := newMockBotClient()
	service, err := NewNotificationServiceWithClient(cfg, testLogger, mockClient)
	if err != nil {
		t.Fatalf("Failed to create service: %v", err)
	}

	// Test quiet hours check (this will depend on current time, so we just ensure it doesn't crash)
	isQuiet := service.IsQuietHours()
	if isQuiet {
		t.Logf("Currently in quiet hours")
	} else {
		t.Logf("Not in quiet hours")
	}
}

func TestNotificationService_GetStats(t *testing.T) {
	cfg := &config.TelegramConfig{
		BotToken: "test-token",
		ChatIDs:  []string{"123456789"},
		Enabled:  true,
		RetryConfig: config.TelegramRetryConfig{
			MaxAttempts:       3,
			InitialDelay:      1 * time.Second,
			MaxDelay:          30 * time.Second,
			BackoffMultiplier: 2.0,
		},
		RateLimit: config.TelegramRateLimitConfig{
			MessagesPerMinute: 20,
			MessagesPerHour:   100,
			BurstSize:         3,
		},
		Templates: config.TelegramTemplateConfig{
			TransactionIn: "Test: {{.Amount}}",
		},
	}

	testLogger := createTestLogger()
	mockClient := newMockBotClient()
	service, err := NewNotificationServiceWithClient(cfg, testLogger, mockClient)
	if err != nil {
		t.Fatalf("Failed to create service: %v", err)
	}

	// Get initial stats
	stats := service.GetStats()
	if stats == nil {
		t.Errorf("Expected stats to be returned, got nil")
	}

	// Check initial values
	if stats.TotalSent != 0 {
		t.Errorf("Expected TotalSent=0, got %d", stats.TotalSent)
	}

	if stats.TotalFailed != 0 {
		t.Errorf("Expected TotalFailed=0, got %d", stats.TotalFailed)
	}

	if stats.SuccessRate != 0 {
		t.Errorf("Expected SuccessRate=0, got %f", stats.SuccessRate)
	}

	// Test detailed stats
	detailedStats := service.GetDetailedStats()
	if detailedStats == nil {
		t.Errorf("Expected detailed stats to be returned, got nil")
	}

	// Check that service_running is present
	if running, ok := detailedStats["service_running"]; !ok {
		t.Errorf("Expected service_running in detailed stats")
	} else if running != false {
		t.Errorf("Expected service_running=false (not started), got %v", running)
	}
}

func TestNotificationService_Health(t *testing.T) {
	cfg := &config.TelegramConfig{
		BotToken: "test-token",
		ChatIDs:  []string{"123456789"},
		Enabled:  true,
		RetryConfig: config.TelegramRetryConfig{
			MaxAttempts:       3,
			InitialDelay:      1 * time.Second,
			MaxDelay:          30 * time.Second,
			BackoffMultiplier: 2.0,
		},
		RateLimit: config.TelegramRateLimitConfig{
			MessagesPerMinute: 20,
			MessagesPerHour:   100,
			BurstSize:         3,
		},
		Templates: config.TelegramTemplateConfig{
			TransactionIn: "Test: {{.Amount}}",
		},
	}

	testLogger := createTestLogger()
	mockClient := newMockBotClient()
	service, err := NewNotificationServiceWithClient(cfg, testLogger, mockClient)
	if err != nil {
		t.Fatalf("Failed to create service: %v", err)
	}

	// Health check on stopped service should fail
	err = service.Health()
	if err == nil {
		t.Errorf("Expected health check to fail on stopped service")
	}

	// Start service and test health (this will likely fail due to invalid token, but shouldn't crash)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	service.Start(ctx)
	defer service.Stop(ctx)

	// Health check should now test the bot client (may fail due to invalid token, but shouldn't crash)
	_ = service.Health()
}

func TestNotificationService_RecentDeliveries(t *testing.T) {
	cfg := &config.TelegramConfig{
		BotToken: "test-token",
		ChatIDs:  []string{"123456789"},
		Enabled:  true,
		RetryConfig: config.TelegramRetryConfig{
			MaxAttempts:       3,
			InitialDelay:      1 * time.Second,
			MaxDelay:          30 * time.Second,
			BackoffMultiplier: 2.0,
		},
		RateLimit: config.TelegramRateLimitConfig{
			MessagesPerMinute: 20,
			MessagesPerHour:   100,
			BurstSize:         3,
		},
		Templates: config.TelegramTemplateConfig{
			TransactionIn: "Test: {{.Amount}}",
		},
	}

	testLogger := createTestLogger()
	mockClient := newMockBotClient()
	service, err := NewNotificationServiceWithClient(cfg, testLogger, mockClient)
	if err != nil {
		t.Fatalf("Failed to create service: %v", err)
	}

	// Test getting recent deliveries (should be empty initially)
	deliveries := service.GetRecentDeliveries(10)
	if len(deliveries) != 0 {
		t.Errorf("Expected 0 recent deliveries, got %d", len(deliveries))
	}

	// Test with limit 0
	deliveries = service.GetRecentDeliveries(0)
	if len(deliveries) != 0 {
		t.Errorf("Expected 0 recent deliveries with limit 0, got %d", len(deliveries))
	}

	// Test with negative limit
	deliveries = service.GetRecentDeliveries(-1)
	if len(deliveries) != 0 {
		t.Errorf("Expected 0 recent deliveries with negative limit, got %d", len(deliveries))
	}
}