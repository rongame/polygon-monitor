package database

import (
	"context"
	"fmt"
	"time"

	"polygon-address-monitor/internal/config"
	"polygon-address-monitor/pkg/logger"
)

// Service wraps database operations with higher-level business logic
type Service struct {
	db     *DB
	logger *logger.Logger
	config *config.DatabaseConfig
}

// NewService creates a new database service
func NewService(cfg *config.Config, log *logger.Logger) (*Service, error) {
	// Convert config format
	dbConfig := &Config{
		Host:         cfg.Database.Host,
		Port:         cfg.Database.Port,
		User:         cfg.Database.User,
		Password:     cfg.Database.Password,
		Database:     cfg.Database.Database,
		MaxOpenConns: cfg.Database.MaxOpenConns,
		MaxIdleConns: cfg.Database.MaxIdleConns,
		ConnMaxLife:  cfg.Database.ConnMaxLife,
	}
	
	// Create database connection
	db, err := NewConnectionWithLogger(dbConfig, log.Logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create database connection: %w", err)
	}
	
	service := &Service{
		db:     db,
		logger: log,
		config: &cfg.Database,
	}
	
	log.Info("Database service initialized successfully",
		"host", cfg.Database.Host,
		"port", cfg.Database.Port,
		"database", cfg.Database.Database)
	
	return service, nil
}

// GetPolygonAddresses returns all active Polygon addresses for monitoring
func (s *Service) GetPolygonAddresses(ctx context.Context) ([]string, error) {
	start := time.Now()
	defer func() {
		s.logger.Debug("GetPolygonAddresses completed",
			"duration", time.Since(start))
	}()
	
	addresses, err := s.db.GetPolygonAddresses(ctx)
	if err != nil {
		s.logger.Error("Failed to get Polygon addresses", "error", err)
		return nil, fmt.Errorf("failed to get polygon addresses: %w", err)
	}
	
	s.logger.Info("Retrieved Polygon addresses for monitoring",
		"count", len(addresses))
	
	return addresses, nil
}

// GetPolygonAddressesBatch returns Polygon addresses in batches for efficient processing
func (s *Service) GetPolygonAddressesBatch(ctx context.Context, offset, limit int) ([]FishAddress, error) {
	start := time.Now()
	defer func() {
		s.logger.Debug("GetPolygonAddressesBatch completed",
			"duration", time.Since(start),
			"offset", offset,
			"limit", limit)
	}()
	
	if limit <= 0 || limit > 1000 {
		limit = 100 // Default reasonable batch size
	}
	
	addresses, err := s.db.GetPolygonAddressesBatch(ctx, offset, limit)
	if err != nil {
		s.logger.Error("Failed to get Polygon addresses batch",
			"error", err,
			"offset", offset,
			"limit", limit)
		return nil, fmt.Errorf("failed to get polygon addresses batch: %w", err)
	}
	
	return addresses, nil
}

// IsAddressMonitored checks if an address is actively being monitored
func (s *Service) IsAddressMonitored(ctx context.Context, address string) (bool, error) {
	start := time.Now()
	defer func() {
		s.logger.Debug("IsAddressMonitored completed",
			"duration", time.Since(start),
			"address", address)
	}()
	
	if !isValidAddress(address) {
		return false, fmt.Errorf("invalid address format: %s", address)
	}
	
	isActive, err := s.db.IsAddressActive(ctx, address)
	if err != nil {
		s.logger.Error("Failed to check address monitoring status",
			"error", err,
			"address", address)
		return false, fmt.Errorf("failed to check address: %w", err)
	}
	
	return isActive, nil
}

// GetMonitoringStats returns statistics about the monitoring system
func (s *Service) GetMonitoringStats(ctx context.Context) (*AddressStats, error) {
	start := time.Now()
	defer func() {
		s.logger.Debug("GetMonitoringStats completed",
			"duration", time.Since(start))
	}()
	
	stats, err := s.db.GetAddressStats(ctx)
	if err != nil {
		s.logger.Error("Failed to get monitoring statistics", "error", err)
		return nil, fmt.Errorf("failed to get stats: %w", err)
	}
	
	s.logger.Info("Retrieved monitoring statistics",
		"total_addresses", stats.TotalAddresses,
		"active_addresses", stats.ActiveAddresses,
		"polygon_addresses", stats.PolygonAddresses)
	
	return stats, nil
}

// CheckHealth performs a comprehensive health check
func (s *Service) CheckHealth(ctx context.Context) (*ConnectionHealth, error) {
	health := s.db.CheckHealth(ctx)
	
	if health.IsHealthy {
		s.logger.Debug("Database health check passed",
			"response_time", health.ResponseTime,
			"open_connections", health.OpenConnections,
			"in_use_connections", health.InUseConnections,
			"idle_connections", health.IdleConnections)
	} else {
		s.logger.Error("Database health check failed",
			"error", health.Error,
			"response_time", health.ResponseTime)
	}
	
	return health, nil
}

// RunMigrations runs database migrations
func (s *Service) RunMigrations(ctx context.Context, migrationsDir string) error {
	s.logger.Info("Starting database migrations", "migrations_dir", migrationsDir)
	
	migrationRunner := NewMigrationRunner(s.db)
	
	if err := migrationRunner.RunMigrations(ctx, migrationsDir); err != nil {
		s.logger.Error("Failed to run migrations", "error", err)
		return fmt.Errorf("migration failed: %w", err)
	}
	
	s.logger.Info("Database migrations completed successfully")
	return nil
}

// GetMigrationStatus returns the status of all migrations
func (s *Service) GetMigrationStatus(ctx context.Context, migrationsDir string) ([]Migration, error) {
	migrationRunner := NewMigrationRunner(s.db)
	
	status, err := migrationRunner.GetMigrationStatus(ctx, migrationsDir)
	if err != nil {
		s.logger.Error("Failed to get migration status", "error", err)
		return nil, fmt.Errorf("failed to get migration status: %w", err)
	}
	
	return status, nil
}

// RefreshAddressList refreshes the cached address list
// This could be called periodically to update the monitoring list
func (s *Service) RefreshAddressList(ctx context.Context) (int, error) {
	s.logger.Info("Refreshing address list")
	
	addresses, err := s.GetPolygonAddresses(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to refresh address list: %w", err)
	}
	
	count := len(addresses)
	s.logger.Info("Address list refreshed successfully", "count", count)
	
	return count, nil
}

// ValidateAddressList validates all addresses in the database
func (s *Service) ValidateAddressList(ctx context.Context) error {
	s.logger.Info("Starting address validation")
	
	// Get all addresses in batches
	offset := 0
	batchSize := 100
	totalValidated := 0
	invalidCount := 0
	
	for {
		addresses, err := s.GetPolygonAddressesBatch(ctx, offset, batchSize)
		if err != nil {
			return fmt.Errorf("failed to get address batch: %w", err)
		}
		
		if len(addresses) == 0 {
			break // No more addresses
		}
		
		for _, addr := range addresses {
			if !isValidAddress(addr.Address) {
				s.logger.Warn("Invalid address found", "address", addr.Address)
				invalidCount++
			}
			totalValidated++
		}
		
		offset += batchSize
	}
	
	s.logger.Info("Address validation completed",
		"total_validated", totalValidated,
		"invalid_count", invalidCount)
	
	return nil
}

// Close closes the database connection
func (s *Service) Close() error {
	s.logger.Info("Closing database service")
	return s.db.Close()
}

// isValidAddress validates Ethereum/Polygon address format
func isValidAddress(address string) bool {
	if len(address) != 42 {
		return false
	}
	
	if address[:2] != "0x" {
		return false
	}
	
	for _, r := range address[2:] {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	
	return true
}