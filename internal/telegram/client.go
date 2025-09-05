package telegram

import (
	"context"
	"fmt"
	"strconv"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"polygon-address-monitor/internal/config"
)

// BotClient wraps the Telegram Bot API with additional functionality
type BotClient struct {
	bot       *tgbotapi.BotAPI
	config    *config.TelegramConfig
	limiter   RateLimiter
	formatter MessageFormatter
	
	// Statistics
	messagesSent     int64
	messagesError    int64
	lastMessageTime  time.Time
}

// NewBotClient creates a new Telegram bot client
func NewBotClient(cfg *config.TelegramConfig) (*BotClient, error) {
	if cfg.BotToken == "" {
		return nil, fmt.Errorf("bot token is required")
	}
	
	bot, err := tgbotapi.NewBotAPI(cfg.BotToken)
	if err != nil {
		return nil, fmt.Errorf("failed to create bot API: %w", err)
	}
	
	// Create rate limiter
	limiter := NewTokenBucketRateLimiter(&cfg.RateLimit)
	
	// Create formatter
	formatter, err := NewStandardFormatter(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create formatter: %w", err)
	}
	
	client := &BotClient{
		bot:       bot,
		config:    cfg,
		limiter:   limiter,
		formatter: formatter,
	}
	
	return client, nil
}

// SendMessage sends a message to the specified chat
func (c *BotClient) SendMessage(ctx context.Context, chatID string, message string) (*DeliveryResult, error) {
	// Check rate limit
	if err := c.limiter.Wait(ctx); err != nil {
		return &DeliveryResult{
			ChatID:    chatID,
			Status:    DeliveryStatusFailed,
			Error:     fmt.Errorf("rate limit wait failed: %w", err),
			Timestamp: time.Now(),
		}, err
	}
	
	// Parse chat ID
	chatIDInt, err := strconv.ParseInt(chatID, 10, 64)
	if err != nil {
		return &DeliveryResult{
			ChatID:    chatID,
			Status:    DeliveryStatusFailed,
			Error:     fmt.Errorf("invalid chat ID: %w", err),
			Timestamp: time.Now(),
		}, err
	}
	
	// Create message config
	msg := tgbotapi.NewMessage(chatIDInt, message)
	
	// Set parse mode
	switch c.config.ParseMode {
	case "HTML":
		msg.ParseMode = "HTML"
	case "Markdown":
		msg.ParseMode = "Markdown"
	case "MarkdownV2":
		msg.ParseMode = "MarkdownV2"
	}
	
	// Send with timeout
	ctx, cancel := context.WithTimeout(ctx, c.config.Timeout)
	defer cancel()
	
	// Use a channel to handle the API call with timeout
	resultChan := make(chan tgbotapi.Message, 1)
	errChan := make(chan error, 1)
	
	go func() {
		sentMsg, err := c.bot.Send(msg)
		if err != nil {
			errChan <- err
		} else {
			resultChan <- sentMsg
		}
	}()
	
	select {
	case <-ctx.Done():
		c.messagesError++
		return &DeliveryResult{
			ChatID:    chatID,
			Status:    DeliveryStatusFailed,
			Error:     fmt.Errorf("send timeout: %w", ctx.Err()),
			Timestamp: time.Now(),
		}, ctx.Err()
		
	case err := <-errChan:
		c.messagesError++
		return &DeliveryResult{
			ChatID:    chatID,
			Status:    DeliveryStatusFailed,
			Error:     fmt.Errorf("telegram API error: %w", err),
			Timestamp: time.Now(),
		}, err
		
	case sentMsg := <-resultChan:
		c.messagesSent++
		c.lastMessageTime = time.Now()
		return &DeliveryResult{
			ChatID:        chatID,
			Status:        DeliveryStatusSent,
			Timestamp:     time.Now(),
			TelegramMsgID: sentMsg.MessageID,
		}, nil
	}
}

// SendFormattedMessage sends a formatted message using the configured formatter
func (c *BotClient) SendFormattedMessage(ctx context.Context, chatID string, msgType MessageType, data map[string]interface{}) (*DeliveryResult, error) {
	// Format the message
	formattedMsg, err := c.formatter.FormatMessage(msgType, data)
	if err != nil {
		return &DeliveryResult{
			ChatID:    chatID,
			Status:    DeliveryStatusFailed,
			Error:     fmt.Errorf("message formatting failed: %w", err),
			Timestamp: time.Now(),
		}, err
	}
	
	return c.SendMessage(ctx, chatID, formattedMsg)
}

// SendToMultipleChats sends a message to multiple chats
func (c *BotClient) SendToMultipleChats(ctx context.Context, chatIDs []string, message string) ([]*DeliveryResult, error) {
	if len(chatIDs) == 0 {
		chatIDs = c.config.ChatIDs
	}
	
	results := make([]*DeliveryResult, 0, len(chatIDs))
	
	for _, chatID := range chatIDs {
		result, err := c.SendMessage(ctx, chatID, message)
		if err != nil {
			// Continue sending to other chats even if one fails
			result.Error = err
		}
		results = append(results, result)
	}
	
	return results, nil
}

// SendFormattedToMultipleChats sends a formatted message to multiple chats
func (c *BotClient) SendFormattedToMultipleChats(ctx context.Context, chatIDs []string, msgType MessageType, data map[string]interface{}) ([]*DeliveryResult, error) {
	// Format the message once
	formattedMsg, err := c.formatter.FormatMessage(msgType, data)
	if err != nil {
		return nil, fmt.Errorf("message formatting failed: %w", err)
	}
	
	return c.SendToMultipleChats(ctx, chatIDs, formattedMsg)
}

// GetBotInfo returns information about the bot
func (c *BotClient) GetBotInfo() (tgbotapi.User, error) {
	return c.bot.GetMe()
}

// IsQuietHours checks if the current time is within quiet hours
func (c *BotClient) IsQuietHours() bool {
	if !c.config.QuietHours.Enabled {
		return false
	}
	
	// Parse timezone
	loc, err := time.LoadLocation(c.config.QuietHours.Timezone)
	if err != nil {
		loc = time.UTC
	}
	
	now := time.Now().In(loc)
	currentTime := now.Format("15:04")
	
	// Parse start and end times
	startTime := c.config.QuietHours.Start
	endTime := c.config.QuietHours.End
	
	// Handle cases where quiet hours span midnight
	if startTime <= endTime {
		// Same day: 22:00 - 23:59
		return currentTime >= startTime && currentTime <= endTime
	} else {
		// Spans midnight: 22:00 - 08:00
		return currentTime >= startTime || currentTime <= endTime
	}
}

// GetStats returns client statistics
func (c *BotClient) GetStats() map[string]interface{} {
	stats := map[string]interface{}{
		"messages_sent":     c.messagesSent,
		"messages_error":    c.messagesError,
		"last_message_time": c.lastMessageTime,
		"quiet_hours":       c.IsQuietHours(),
		"bot_username":      "",
	}
	
	// Add bot info if available
	if botInfo, err := c.GetBotInfo(); err == nil {
		stats["bot_username"] = botInfo.UserName
		stats["bot_id"] = botInfo.ID
	}
	
	// Add rate limiter stats
	limiterStats := c.limiter.GetStats()
	for k, v := range limiterStats {
		stats["limiter_"+k] = v
	}
	
	return stats
}

// Health performs a health check on the bot
func (c *BotClient) Health() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	
	// Simple health check by getting bot info
	done := make(chan error, 1)
	
	go func() {
		_, err := c.bot.GetMe()
		done <- err
	}()
	
	select {
	case <-ctx.Done():
		return fmt.Errorf("health check timeout")
	case err := <-done:
		if err != nil {
			return fmt.Errorf("bot health check failed: %w", err)
		}
		return nil
	}
}

// Close closes the bot client and cleans up resources
func (c *BotClient) Close() error {
	// Stop the bot (if it has any background processes)
	c.bot.StopReceivingUpdates()
	return nil
}