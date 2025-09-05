package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"polygon-address-monitor/internal/config"
	"polygon-address-monitor/pkg/logger"
)

func main() {
	// Initialize logger
	log := logger.New()
	
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		log.Fatal("Failed to load configuration", "error", err)
	}
	
	log.Info("Starting Polygon Address Monitor", "version", "1.0.0")
	
	// Setup graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	
	// Handle shutdown signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	
	go func() {
		sig := <-sigChan
		log.Info("Received shutdown signal", "signal", sig)
		cancel()
	}()
	
	log.Info("Configuration loaded successfully", 
		"db_host", cfg.Database.Host,
		"log_level", cfg.Log.Level)
	
	// Wait for shutdown signal
	<-ctx.Done()
	log.Info("Polygon Address Monitor stopped")
}