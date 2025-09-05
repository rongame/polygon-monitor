// Package telegram provides Telegram notification functionality for the Polygon address monitor.
// This package implements the notification system requirements specified in Issue #6.
package telegram

import (
	"context"
	"time"
)

// NotificationLevel defines the priority level of notifications
type NotificationLevel int

const (
	LevelLow NotificationLevel = iota
	LevelMedium
	LevelHigh
)

// NotificationRequest represents a request to send a notification
type NotificationRequest struct {
	Level       NotificationLevel `json:"level"`
	MessageType MessageType       `json:"message_type"`
	Data        map[string]interface{} `json:"data"`
	ChatIDs     []string          `json:"chat_ids,omitempty"` // Optional, uses config default if empty
}

// MessageType defines the type of message to send
type MessageType string

const (
	MessageTypeTransactionIn  MessageType = "transaction_in"
	MessageTypeTransactionOut MessageType = "transaction_out"
	MessageTypeSystemStatus   MessageType = "system_status"
	MessageTypeLargeAmount    MessageType = "large_amount"
)

// DeliveryStatus represents the delivery status of a message
type DeliveryStatus int

const (
	DeliveryStatusPending DeliveryStatus = iota
	DeliveryStatusSent
	DeliveryStatusFailed
	DeliveryStatusRetrying
)

// DeliveryResult contains the result of a message delivery attempt
type DeliveryResult struct {
	MessageID     string         `json:"message_id"`
	ChatID        string         `json:"chat_id"`
	Status        DeliveryStatus `json:"status"`
	Error         error          `json:"error,omitempty"`
	Timestamp     time.Time      `json:"timestamp"`
	AttemptCount  int            `json:"attempt_count"`
	TelegramMsgID int            `json:"telegram_msg_id,omitempty"`
}

// NotificationStats holds statistics for notification delivery
type NotificationStats struct {
	TotalSent     int64   `json:"total_sent"`
	TotalFailed   int64   `json:"total_failed"`
	TotalRetries  int64   `json:"total_retries"`
	SuccessRate   float64 `json:"success_rate"`
	AverageDelay  time.Duration `json:"average_delay"`
	LastUpdate    time.Time `json:"last_update"`
}

// Notifier defines the interface for sending Telegram notifications
type Notifier interface {
	// SendNotification sends a notification using the specified request
	SendNotification(ctx context.Context, req *NotificationRequest) (*DeliveryResult, error)
	
	// SendBulkNotifications sends multiple notifications
	SendBulkNotifications(ctx context.Context, reqs []*NotificationRequest) ([]*DeliveryResult, error)
	
	// GetStats returns delivery statistics
	GetStats() *NotificationStats
	
	// IsQuietHours checks if current time is within quiet hours
	IsQuietHours() bool
	
	// Start starts the notification service
	Start(ctx context.Context) error
	
	// Stop stops the notification service gracefully
	Stop(ctx context.Context) error
	
	// Health returns the health status of the notification service
	Health() error
}

// MessageFormatter defines the interface for formatting messages
type MessageFormatter interface {
	// FormatMessage formats a message according to the specified type and data
	FormatMessage(msgType MessageType, data map[string]interface{}) (string, error)
	
	// ValidateData validates that the required data fields are present for the message type
	ValidateData(msgType MessageType, data map[string]interface{}) error
}

// RetryHandler defines the interface for handling message retries
type RetryHandler interface {
	// ShouldRetry determines if a failed message should be retried
	ShouldRetry(result *DeliveryResult) bool
	
	// GetNextRetryDelay calculates the delay before the next retry attempt
	GetNextRetryDelay(attemptCount int) time.Duration
	
	// MarkForRetry marks a message for retry
	MarkForRetry(result *DeliveryResult) error
	
	// ProcessRetries processes pending retry messages
	ProcessRetries(ctx context.Context) error
}

// RateLimiter defines the interface for rate limiting
type RateLimiter interface {
	// Allow checks if a request is allowed under current rate limits
	Allow() bool
	
	// Wait waits until the next request is allowed
	Wait(ctx context.Context) error
	
	// Reserve reserves a token for future use
	Reserve() time.Duration
	
	// GetStats returns rate limiting statistics
	GetStats() map[string]interface{}
}

// BotClientInterface defines the interface for bot clients (for testing)
type BotClientInterface interface {
	// SendMessage sends a message to the specified chat
	SendMessage(ctx context.Context, chatID string, message string) (*DeliveryResult, error)
	
	// SendFormattedMessage sends a formatted message using the configured formatter
	SendFormattedMessage(ctx context.Context, chatID string, msgType MessageType, data map[string]interface{}) (*DeliveryResult, error)
	
	// IsQuietHours checks if the current time is within quiet hours
	IsQuietHours() bool
	
	// GetStats returns client statistics
	GetStats() map[string]interface{}
	
	// Health performs a health check on the bot
	Health() error
	
	// Close closes the bot client and cleans up resources
	Close() error
}