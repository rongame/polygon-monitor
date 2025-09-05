// Package main provides a demonstration of the Telegram notification system
// This demo shows how to use the notification service to send different types of messages
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	"polygon-address-monitor/internal/config"
	"polygon-address-monitor/internal/telegram"
	"polygon-address-monitor/pkg/logger"
)

func main() {
	var (
		demoType   = flag.String("type", "transaction", "Demo type: transaction, system, large, all")
		chatID     = flag.String("chat", "", "Specific chat ID to send to (optional)")
	)
	flag.Parse()

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	// Enable telegram for demo
	if !cfg.Telegram.Enabled {
		log.Println("Telegram is disabled in config, enabling for demo...")
		cfg.Telegram.Enabled = true
	}

	// Check if bot token is configured
	if cfg.Telegram.BotToken == "" {
		log.Println("Bot token not configured. Please set TELEGRAM_BOT_TOKEN environment variable")
		log.Println("You can create a bot by messaging @BotFather on Telegram")
		return
	}

	// Setup logger
	appLogger := logger.NewWithConfig(&logger.Config{
		Level:  cfg.Log.Level,
		Format: cfg.Log.Format,
		Output: cfg.Log.Output,
		Filename: cfg.Log.Filename,
		MaxSize: cfg.Log.MaxSize,
		MaxAge: cfg.Log.MaxAge,
		MaxBackups: cfg.Log.MaxBackups,
		Compress: cfg.Log.Compress,
	})

	// Create notification service
	notificationService, err := telegram.NewNotificationService(&cfg.Telegram, appLogger)
	if err != nil {
		log.Fatalf("Failed to create notification service: %v", err)
	}

	// Start the service
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := notificationService.Start(ctx); err != nil {
		log.Fatalf("Failed to start notification service: %v", err)
	}
	defer notificationService.Stop(ctx)

	// Override chat IDs if specified
	var chatIDs []string
	if *chatID != "" {
		chatIDs = []string{*chatID}
	}

	log.Printf("Running Telegram notification demo (type: %s)", *demoType)
	
	// Run demo based on type
	switch *demoType {
	case "transaction":
		runTransactionDemo(ctx, notificationService, chatIDs)
	case "system":
		runSystemDemo(ctx, notificationService, chatIDs)
	case "large":
		runLargeAmountDemo(ctx, notificationService, chatIDs)
	case "all":
		runAllDemos(ctx, notificationService, chatIDs)
	default:
		log.Printf("Unknown demo type: %s", *demoType)
		return
	}

	// Print statistics
	printStats(notificationService)
}

func runTransactionDemo(ctx context.Context, service telegram.Notifier, chatIDs []string) {
	log.Println("Sending transaction notification demo...")

	// Create sample transaction in data
	transactionInData := telegram.CreateTransactionData(
		"0xc8ef0901177da5a776e898043cdf082391a946b4",
		"MATIC",
		"TP",
		"注册",
		"新",
		"20.0",
		"MATIC",
		"3097.877358",
		"75875560",
		"2025-08-31 17:37:22",
		"39.144.231.200",
	)
	
	// Add additional fields
	transactionInData["Location"] = "中国贵州贵阳"
	transactionInData["RegisterTime"] = "2025-07-30 20:59:14"
	transactionInData["OtherSymbol"] = "USDT"
	transactionInData["OtherBalance"] = "0.00"

	req := &telegram.NotificationRequest{
		Level:       telegram.LevelMedium,
		MessageType: telegram.MessageTypeTransactionIn,
		Data:        transactionInData,
		ChatIDs:     chatIDs,
	}

	result, err := service.SendNotification(ctx, req)
	if err != nil {
		log.Printf("Error sending transaction notification: %v", err)
	} else {
		log.Printf("Transaction notification sent successfully: %+v", result)
	}

	// Also send a transaction out example
	time.Sleep(2 * time.Second)
	
	transactionOutData := telegram.CreateTransactionData(
		"0xc8ef0901177da5a776e898043cdf082391a946b4",
		"MATIC",
		"TP",
		"注册",
		"新",
		"20.0",
		"MATIC",
		"3077.877358", // Reduced balance after transaction
		"75875561",
		"2025-08-31 17:38:22",
		"39.144.231.200",
	)
	
	// Add additional fields
	transactionOutData["Location"] = "中国贵州贵阳"
	transactionOutData["RegisterTime"] = "2025-07-30 20:59:14"
	transactionOutData["OtherSymbol"] = "USDT"
	transactionOutData["OtherBalance"] = "0.00"

	reqOut := &telegram.NotificationRequest{
		Level:       telegram.LevelMedium,
		MessageType: telegram.MessageTypeTransactionOut,
		Data:        transactionOutData,
		ChatIDs:     chatIDs,
	}

	result, err = service.SendNotification(ctx, reqOut)
	if err != nil {
		log.Printf("Error sending transaction out notification: %v", err)
	} else {
		log.Printf("Transaction out notification sent successfully: %+v", result)
	}
}

func runSystemDemo(ctx context.Context, service telegram.Notifier, chatIDs []string) {
	log.Println("Sending system status demo...")

	systemData := telegram.CreateSystemStatusData(
		"正常运行",
		"25",
		time.Now().Format("2006-01-02 15:04:05"),
		"交易: 156 | 错误: 2 | 成功率: 98.7%",
	)

	req := &telegram.NotificationRequest{
		Level:       telegram.LevelLow,
		MessageType: telegram.MessageTypeSystemStatus,
		Data:        systemData,
		ChatIDs:     chatIDs,
	}

	result, err := service.SendNotification(ctx, req)
	if err != nil {
		log.Printf("Error sending system status notification: %v", err)
	} else {
		log.Printf("System status notification sent successfully: %+v", result)
	}
}

func runLargeAmountDemo(ctx context.Context, service telegram.Notifier, chatIDs []string) {
	log.Println("Sending large amount alert demo...")

	largeAmountData := telegram.CreateLargeAmountData(
		"0xc8ef0901177da5a776e898043cdf082391a946b4",
		"5000.0",
		"MATIC",
		"转出",
		time.Now().Format("2006-01-02 15:04:05"),
	)

	req := &telegram.NotificationRequest{
		Level:       telegram.LevelHigh,
		MessageType: telegram.MessageTypeLargeAmount,
		Data:        largeAmountData,
		ChatIDs:     chatIDs,
	}

	result, err := service.SendNotification(ctx, req)
	if err != nil {
		log.Printf("Error sending large amount notification: %v", err)
	} else {
		log.Printf("Large amount notification sent successfully: %+v", result)
	}
}

func runAllDemos(ctx context.Context, service telegram.Notifier, chatIDs []string) {
	log.Println("Running all demos...")
	
	runTransactionDemo(ctx, service, chatIDs)
	time.Sleep(3 * time.Second)
	
	runSystemDemo(ctx, service, chatIDs)
	time.Sleep(3 * time.Second)
	
	runLargeAmountDemo(ctx, service, chatIDs)
}

func printStats(service telegram.Notifier) {
	stats := service.GetStats()
	fmt.Println("\n=== Notification Statistics ===")
	fmt.Printf("Total Sent: %d\n", stats.TotalSent)
	fmt.Printf("Total Failed: %d\n", stats.TotalFailed)
	fmt.Printf("Total Retries: %d\n", stats.TotalRetries)
	fmt.Printf("Success Rate: %.2f%%\n", stats.SuccessRate)
	fmt.Printf("Average Delay: %v\n", stats.AverageDelay)
	fmt.Printf("Last Update: %v\n", stats.LastUpdate)
	
	// Check if service implements detailed stats interface
	if detailedService, ok := service.(*telegram.NotificationService); ok {
		detailedStats := detailedService.GetDetailedStats()
		fmt.Println("\n=== Detailed Statistics ===")
		for key, value := range detailedStats {
			fmt.Printf("%s: %v\n", key, value)
		}
	}
}