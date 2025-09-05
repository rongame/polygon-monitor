package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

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

	// Initialize integrated monitoring service
	monitoringSvc, err := monitor.NewIntegratedService(cfg, log)
	if err != nil {
		log.Fatal("Failed to initialize integrated monitoring service", "error", err)
	}
	
	// Validate configuration
	if err := monitoringSvc.ValidateConfiguration(); err != nil {
		log.Fatal("Invalid configuration", "error", err)
	}

	// Register alert handler for logging alerts
	monitoringSvc.AddAlertHandler(func(ctx context.Context, alert *monitor.Alert) error {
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
	monitoringSvc.AddEventHandler(func(ctx context.Context, event *monitor.MonitoringEvent) error {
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
	log.Info("Starting integrated monitoring service...")
	if err := monitoringSvc.Start(ctx); err != nil {
		log.Fatal("Failed to start integrated monitoring service", "error", err)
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
				stats := monitoringSvc.GetStats()
				log.Info("Health check",
					"healthy", monitoringSvc.IsHealthy(),
					"addresses_loaded", stats["addresses_loaded"],
					"blocks_processed", stats["blocks_processed"],
					"transactions_processed", stats["transactions_processed"],
					"transactions_matched", stats["transactions_matched"],
					"notifications_sent", stats["notifications_sent"],
					"active_workers", stats["active_workers"],
					"last_block", stats["last_block"])
			}
		}
	}()

	log.Info("Polygon Address Monitor started successfully")

	// Wait for shutdown signal
	<-sigChan
	log.Info("Shutdown signal received, stopping services...")

	// Stop monitoring service
	if err := monitoringSvc.Stop(); err != nil {
		log.Error("Error stopping integrated monitoring service", "error", err)
	}

	// Give services time to shutdown gracefully
	time.Sleep(2 * time.Second)

	log.Info("Polygon Address Monitor stopped")
}