package monitor

import (
	"context"
	"fmt"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"polygon-address-monitor/internal/config"
	"polygon-address-monitor/internal/database"
	"polygon-address-monitor/pkg/logger"
)

// IntegratedMonitoringService provides a complete monitoring solution
// This service integrates the CoreService with database-loaded addresses
// and provides additional management features
type IntegratedMonitoringService struct {
	core     *CoreService
	dbSvc    *database.Service
	logger   *logger.Logger
	config   *config.Config
	
	// Integration stats
	lastAddressReload time.Time
	addressLoadErrors uint64
	totalReloads      uint64
}

// NewIntegratedService creates a new integrated monitoring service
func NewIntegratedService(cfg *config.Config, log *logger.Logger) (*IntegratedMonitoringService, error) {
	// Create core service
	core, err := NewCoreService(cfg, log)
	if err != nil {
		return nil, fmt.Errorf("failed to create core service: %w", err)
	}
	
	// Create database service
	dbSvc, err := database.NewService(cfg, log)
	if err != nil {
		return nil, fmt.Errorf("failed to create database service: %w", err)
	}
	
	service := &IntegratedMonitoringService{
		core:   core,
		dbSvc:  dbSvc,
		logger: log,
		config: cfg,
	}
	
	return service, nil
}

// Start starts the integrated monitoring service
func (s *IntegratedMonitoringService) Start(ctx context.Context) error {
	s.logger.Info("Starting integrated monitoring service")
	
	// Initial address load from database
	if err := s.loadAddressesFromDatabase(ctx); err != nil {
		s.logger.Warn("Failed to load initial addresses from database", "error", err)
		// Don't fail startup, continue with empty address list
	}
	
	// Add alert handler for Telegram notifications
	s.core.AddAlertHandler(s.handleAlert)
	
	// Add event handler for monitoring events
	s.core.AddEventHandler(s.handleEvent)
	
	// Start core service
	if err := s.core.Start(ctx); err != nil {
		return fmt.Errorf("failed to start core service: %w", err)
	}
	
	s.logger.Info("Integrated monitoring service started successfully")
	return nil
}

// Stop stops the integrated monitoring service
func (s *IntegratedMonitoringService) Stop() error {
	s.logger.Info("Stopping integrated monitoring service...")
	
	// Stop core service
	if err := s.core.Stop(); err != nil {
		s.logger.Error("Error stopping core service", "error", err)
	}
	
	// Close database service
	if err := s.dbSvc.Close(); err != nil {
		s.logger.Error("Error closing database service", "error", err)
	}
	
	s.logger.Info("Integrated monitoring service stopped")
	return nil
}

// loadAddressesFromDatabase loads addresses from the database and updates the core service
func (s *IntegratedMonitoringService) loadAddressesFromDatabase(ctx context.Context) error {
	start := time.Now()
	s.logger.Info("Loading addresses from database...")
	
	// Get addresses from database
	addresses, err := s.dbSvc.GetPolygonAddresses(ctx)
	if err != nil {
		s.addressLoadErrors++
		return fmt.Errorf("failed to get addresses from database: %w", err)
	}
	
	if len(addresses) == 0 {
		s.logger.Warn("No addresses found in database")
		return nil
	}
	
	// Convert to common.Address format
	commonAddresses := make([]common.Address, 0, len(addresses))
	validCount := 0
	
	for _, addr := range addresses {
		if common.IsHexAddress(addr) {
			commonAddresses = append(commonAddresses, common.HexToAddress(addr))
			validCount++
		} else {
			s.logger.Warn("Invalid address format found in database", "address", addr)
		}
	}
	
	// Update core service - this will trigger the blockchain service to monitor these addresses
	// The core service already handles this via refreshAddresses()
	if err := s.core.RefreshAddresses(ctx); err != nil {
		s.addressLoadErrors++
		return fmt.Errorf("failed to refresh addresses in core service: %w", err)
	}
	
	s.totalReloads++
	s.lastAddressReload = time.Now()
	
	s.logger.Info("Successfully loaded addresses from database",
		"total_found", len(addresses),
		"valid_addresses", validCount,
		"load_time", time.Since(start))
	
	return nil
}

// handleAlert processes alerts from the core service
func (s *IntegratedMonitoringService) handleAlert(ctx context.Context, alert *Alert) error {
	// Log the alert
	s.logger.Info("Processing alert",
		"type", alert.Type,
		"severity", alert.Severity,
		"address", alert.Address.Hex(),
		"tx_hash", func() string {
			if alert.Transaction != nil {
				return alert.Transaction.Hash.Hex()
			}
			return ""
		}())
	
	// Additional alert processing can be added here
	// For example: database logging, additional notifications, etc.
	
	return nil
}

// handleEvent processes monitoring events from the core service
func (s *IntegratedMonitoringService) handleEvent(ctx context.Context, event *MonitoringEvent) error {
	// Log important events
	if event.Type == "transaction" {
		s.logger.Debug("Processing transaction event",
			"address", event.Address.Hex(),
			"tx_hash", func() string {
				if event.Transaction != nil {
					return event.Transaction.Hash.Hex()
				}
				return ""
			}())
	} else if event.Type == "block" {
		s.logger.Debug("Processing block event",
			"block_number", func() uint64 {
				if event.Block != nil {
					return event.Block.Block.Number
				}
				return 0
			}())
	}
	
	// Additional event processing can be added here
	return nil
}

// ReloadAddresses manually triggers an address reload from database
func (s *IntegratedMonitoringService) ReloadAddresses(ctx context.Context) error {
	return s.loadAddressesFromDatabase(ctx)
}

// GetStats returns comprehensive statistics from both services
func (s *IntegratedMonitoringService) GetStats() map[string]interface{} {
	coreStats := s.core.GetStats()
	
	stats := map[string]interface{}{
		// Core service stats
		"addresses_loaded":      coreStats.TotalAddressesLoaded,
		"blocks_processed":      coreStats.BlocksProcessed,
		"transactions_processed": coreStats.TransactionsProcessed,
		"transactions_matched":  coreStats.TransactionsMatched,
		"notifications_sent":    coreStats.NotificationsSent,
		"notifications_failed":  coreStats.NotificationsFailed,
		"active_workers":        coreStats.ActiveWorkers,
		"last_block":            coreStats.LastBlockNumber,
		"processing_latency":    coreStats.ProcessingLatency.String(),
		"error_count":           coreStats.ErrorCount,
		
		// Integration stats
		"last_address_reload":   s.lastAddressReload,
		"address_load_errors":   s.addressLoadErrors,
		"total_reloads":         s.totalReloads,
		"started_at":            coreStats.StartedAt,
		"last_address_refresh":  coreStats.LastAddressRefresh,
	}
	
	return stats
}

// IsHealthy returns the overall health status
func (s *IntegratedMonitoringService) IsHealthy() bool {
	// Check core service health
	if !s.core.IsHealthy() {
		return false
	}
	
	// Check database connectivity
	if health, err := s.dbSvc.CheckHealth(context.Background()); err != nil || !health.IsHealthy {
		return false
	}
	
	return true
}

// GetAddressCount returns the number of monitored addresses
func (s *IntegratedMonitoringService) GetAddressCount() int {
	return s.core.GetAddressCount()
}

// IsAddressMonitored checks if an address is being monitored
func (s *IntegratedMonitoringService) IsAddressMonitored(address string) bool {
	if !common.IsHexAddress(address) {
		return false
	}
	return s.core.IsAddressMonitored(common.HexToAddress(address))
}

// GetDatabaseStats returns database-specific statistics
func (s *IntegratedMonitoringService) GetDatabaseStats(ctx context.Context) (*database.AddressStats, error) {
	return s.dbSvc.GetMonitoringStats(ctx)
}

// ValidateConfiguration validates the service configuration
func (s *IntegratedMonitoringService) ValidateConfiguration() error {
	// Check database configuration
	if s.config.Database.Host == "" {
		return fmt.Errorf("database host not configured")
	}
	
	// Check blockchain configuration
	if s.config.Blockchain.InfuraURL == "" && s.config.Blockchain.InfuraProjectID == "" {
		return fmt.Errorf("blockchain connection not configured")
	}
	
	// Telegram is optional, but if enabled, should be properly configured
	if s.config.Telegram.Enabled && s.config.Telegram.BotToken == "" {
		return fmt.Errorf("telegram enabled but bot token not configured")
	}
	
	return nil
}

// GetTelegramStats returns Telegram notification statistics if available
func (s *IntegratedMonitoringService) GetTelegramStats() map[string]interface{} {
	// Access the Telegram service through the core service
	// This is a bit indirect, but maintains encapsulation
	if s.core.telegramSvc != nil {
		return s.core.telegramSvc.GetDetailedStats()
	}
	
	return map[string]interface{}{
		"telegram_enabled": false,
		"message": "Telegram service not available",
	}
}

// AddAlertHandler adds a custom alert handler
func (s *IntegratedMonitoringService) AddAlertHandler(handler AlertHandler) {
	s.core.AddAlertHandler(handler)
}

// AddEventHandler adds a custom event handler
func (s *IntegratedMonitoringService) AddEventHandler(handler EventHandler) {
	s.core.AddEventHandler(handler)
}