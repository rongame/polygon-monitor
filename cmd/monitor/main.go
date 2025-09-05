package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"polygon-address-monitor/internal/config"
	"polygon-address-monitor/internal/monitor"
	"polygon-address-monitor/pkg/logger"
)

func main() {
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		log := logger.New()
		log.Fatal("Failed to load configuration", "error", err)
	}

	// Initialize logger with config
	log := logger.NewWithConfig(&logger.Config{
		Level:      cfg.Log.Level,
		Format:     cfg.Log.Format,
		Output:     cfg.Log.Output,
		Filename:   cfg.GetLogFilePath(),
		MaxSize:    cfg.Log.MaxSize,
		MaxAge:     cfg.Log.MaxAge,
		MaxBackups: cfg.Log.MaxBackups,
		Compress:   cfg.Log.Compress,
	})

	log.Info("Starting Polygon Address Monitor",
		"version", "1.0.0",
		"log_level", cfg.Log.Level)

	// Initialize monitoring service
	monitorSvc, err := monitor.NewService(cfg, log)
	if err != nil {
		log.Fatal("Failed to initialize monitoring service", "error", err)
	}

	// Add example monitored addresses (replace with your actual addresses)
	exampleAddresses := []common.Address{
		common.HexToAddress("0x8894E0a0c962CB723c1976a4421c95949bE2D4E3"), // Binance Hot Wallet
		common.HexToAddress("0xF977814e90dA44bFA03b6295A0616a897441aceC"), // Binance Treasury
		// Add more addresses as needed
	}
	monitorSvc.SetMonitoredAddresses(exampleAddresses)

	// Register alert handler for logging alerts
	monitorSvc.AddAlertHandler(func(ctx context.Context, alert *monitor.Alert) error {
		log.Info("ALERT TRIGGERED",
			"type", alert.Type,
			"severity", alert.Severity,
			"message", alert.Message,
			"address", alert.Address.Hex(),
			"block", alert.Block,
			"tx_hash", func() string {
				if alert.Transaction != nil {
					return alert.Transaction.Hash.Hex()
				}
				return ""
			}())
		return nil
	})

	// Register event handler for logging events
	monitorSvc.AddEventHandler(func(ctx context.Context, event *monitor.MonitoringEvent) error {
		if event.Type == "transaction" {
			log.Debug("Transaction detected",
				"address", event.Address.Hex(),
				"tx_hash", func() string {
					if event.Transaction != nil {
						return event.Transaction.Hash.Hex()
					}
					return ""
				}(),
				"is_token", func() bool {
					if event.Transaction != nil {
						return event.Transaction.IsTokenTransfer
					}
					return false
				}())
		}
		return nil
	})

	// Set up context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Set up signal handling
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Start monitoring service
	log.Info("Starting monitoring service...")
	if err := monitorSvc.Start(ctx); err != nil {
		log.Fatal("Failed to start monitoring service", "error", err)
	}

	// Start health check reporting
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				stats := monitorSvc.GetStats()
				log.Info("Health check",
					"healthy", monitorSvc.IsHealthy(),
					"blocks_processed", stats.BlocksProcessed,
					"transactions_monitored", stats.TransactionsMonitored,
					"alerts_triggered", stats.AlertsTriggered,
					"monitored_addresses", stats.MonitoredAddresses,
					"last_block", stats.LastBlockNumber)
			}
		}
	}()

	log.Info("Polygon Address Monitor started successfully")

	// Wait for shutdown signal
	<-sigChan
	log.Info("Shutdown signal received, stopping services...")

	// Stop monitoring service
	monitorSvc.Stop()

	// Give services time to shutdown gracefully
	time.Sleep(2 * time.Second)

	log.Info("Polygon Address Monitor stopped")
}