package database

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

// Config holds database configuration
type Config struct {
	Host         string
	Port         int
	User         string
	Password     string
	Database     string
	MaxOpenConns int
	MaxIdleConns int
	ConnMaxLife  time.Duration
}

// DB wraps sql.DB with additional functionality
type DB struct {
	*sql.DB
	config *Config
	logger *slog.Logger
}

// ConnectionHealth represents database connection health status
type ConnectionHealth struct {
	IsHealthy        bool          `json:"is_healthy"`
	LastCheckedAt    time.Time     `json:"last_checked_at"`
	ResponseTime     time.Duration `json:"response_time"`
	OpenConnections  int           `json:"open_connections"`
	InUseConnections int           `json:"in_use_connections"`
	IdleConnections  int           `json:"idle_connections"`
	Error            string        `json:"error,omitempty"`
}

// RetryConfig holds retry configuration
type RetryConfig struct {
	MaxAttempts    int           `json:"max_attempts"`
	InitialDelay   time.Duration `json:"initial_delay"`
	MaxDelay       time.Duration `json:"max_delay"`
	BackoffFactor  float64       `json:"backoff_factor"`
	Timeout        time.Duration `json:"timeout"`
}

// DefaultRetryConfig returns default retry configuration
func DefaultRetryConfig() *RetryConfig {
	return &RetryConfig{
		MaxAttempts:   3,
		InitialDelay:  1 * time.Second,
		MaxDelay:      10 * time.Second,
		BackoffFactor: 2.0,
		Timeout:       30 * time.Second,
	}
}

// NewConnection creates a new database connection
func NewConnection(cfg *Config) (*DB, error) {
	return NewConnectionWithLogger(cfg, slog.Default())
}

// NewConnectionWithLogger creates a new database connection with logger
func NewConnectionWithLogger(cfg *Config, logger *slog.Logger) (*DB, error) {
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local&timeout=30s&readTimeout=30s&writeTimeout=30s",
		cfg.User,
		cfg.Password,
		cfg.Host,
		cfg.Port,
		cfg.Database,
	)
	
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open database connection: %w", err)
	}
	
	// Configure connection pool
	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.ConnMaxLife)
	
	// Test connection with retry
	dbWrapper := &DB{
		DB:     db,
		config: cfg,
		logger: logger,
	}
	
	retryConfig := DefaultRetryConfig()
	if err := dbWrapper.executeWithRetry(context.Background(), retryConfig, func(ctx context.Context) error {
		return db.PingContext(ctx)
	}); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to ping database after retries: %w", err)
	}
	
	logger.Info("Database connection established successfully",
		"host", cfg.Host,
		"port", cfg.Port,
		"database", cfg.Database)
	
	return dbWrapper, nil
}

// GetPolygonAddresses retrieves all active Polygon addresses from the fish table
func (db *DB) GetPolygonAddresses(ctx context.Context) ([]string, error) {
	query := `SELECT address FROM fish WHERE chain = ? AND is_active = 1`
	
	var addresses []string
	retryConfig := DefaultRetryConfig()
	
	err := db.executeWithRetry(ctx, retryConfig, func(ctx context.Context) error {
		rows, err := db.QueryContext(ctx, query, "polygon")
		if err != nil {
			return fmt.Errorf("failed to query polygon addresses: %w", err)
		}
		defer rows.Close()
		
		addresses = addresses[:0] // Clear slice for retry
		for rows.Next() {
			var address string
			if err := rows.Scan(&address); err != nil {
				return fmt.Errorf("failed to scan address: %w", err)
			}
			
			// Validate Ethereum address format
			if db.isValidPolygonAddress(address) {
				addresses = append(addresses, address)
			} else {
				db.logger.Warn("Invalid address format found", "address", address)
			}
		}
		
		if err := rows.Err(); err != nil {
			return fmt.Errorf("error iterating over rows: %w", err)
		}
		
		return nil
	})
	
	if err != nil {
		return nil, err
	}
	
	db.logger.Info("Retrieved Polygon addresses", "count", len(addresses))
	return addresses, nil
}

// GetPolygonAddressesBatch retrieves Polygon addresses in batches
func (db *DB) GetPolygonAddressesBatch(ctx context.Context, offset, limit int) ([]FishAddress, error) {
	query := `SELECT address FROM fish WHERE chain = ? AND is_active = 1 ORDER BY id LIMIT ? OFFSET ?`
	
	var addresses []FishAddress
	retryConfig := DefaultRetryConfig()
	
	err := db.executeWithRetry(ctx, retryConfig, func(ctx context.Context) error {
		rows, err := db.QueryContext(ctx, query, "polygon", limit, offset)
		if err != nil {
			return fmt.Errorf("failed to query polygon addresses batch: %w", err)
		}
		defer rows.Close()
		
		addresses = addresses[:0] // Clear slice for retry
		for rows.Next() {
			var addr FishAddress
			if err := rows.Scan(&addr.Address); err != nil {
				return fmt.Errorf("failed to scan address: %w", err)
			}
			
			if db.isValidPolygonAddress(addr.Address) {
				addresses = append(addresses, addr)
			}
		}
		
		return rows.Err()
	})
	
	if err != nil {
		return nil, err
	}
	
	return addresses, nil
}

// IsAddressActive checks if an address is in the active monitoring list
func (db *DB) IsAddressActive(ctx context.Context, address string) (bool, error) {
	query := `SELECT COUNT(*) FROM fish WHERE address = ? AND chain = ? AND is_active = 1`
	
	var count int
	retryConfig := DefaultRetryConfig()
	
	err := db.executeWithRetry(ctx, retryConfig, func(ctx context.Context) error {
		return db.QueryRowContext(ctx, query, address, "polygon").Scan(&count)
	})
	
	if err != nil {
		return false, fmt.Errorf("failed to check address activity: %w", err)
	}
	
	return count > 0, nil
}

// GetAddressStats returns statistics about monitored addresses
func (db *DB) GetAddressStats(ctx context.Context) (*AddressStats, error) {
	query := `
		SELECT 
			COUNT(*) as total_addresses,
			SUM(CASE WHEN is_active = 1 THEN 1 ELSE 0 END) as active_addresses,
			SUM(CASE WHEN chain = 'polygon' AND is_active = 1 THEN 1 ELSE 0 END) as polygon_addresses
		FROM fish
	`
	
	var stats AddressStats
	retryConfig := DefaultRetryConfig()
	
	err := db.executeWithRetry(ctx, retryConfig, func(ctx context.Context) error {
		return db.QueryRowContext(ctx, query).Scan(
			&stats.TotalAddresses,
			&stats.ActiveAddresses,
			&stats.PolygonAddresses,
		)
	})
	
	if err != nil {
		return nil, fmt.Errorf("failed to get address stats: %w", err)
	}
	
	return &stats, nil
}

// CheckHealth performs a health check on the database connection
func (db *DB) CheckHealth(ctx context.Context) *ConnectionHealth {
	health := &ConnectionHealth{
		LastCheckedAt: time.Now(),
	}
	
	// Measure response time
	start := time.Now()
	
	// Test connection
	if err := db.PingContext(ctx); err != nil {
		health.IsHealthy = false
		health.Error = err.Error()
		health.ResponseTime = time.Since(start)
		return health
	}
	
	health.ResponseTime = time.Since(start)
	health.IsHealthy = true
	
	// Get connection stats
	stats := db.Stats()
	health.OpenConnections = stats.OpenConnections
	health.InUseConnections = stats.InUse
	health.IdleConnections = stats.Idle
	
	return health
}

// executeWithRetry executes a function with exponential backoff retry
func (db *DB) executeWithRetry(ctx context.Context, config *RetryConfig, fn func(context.Context) error) error {
	var lastErr error
	
	for attempt := 0; attempt < config.MaxAttempts; attempt++ {
		// Create context with timeout for this attempt
		attemptCtx, cancel := context.WithTimeout(ctx, config.Timeout)
		
		err := fn(attemptCtx)
		cancel()
		
		if err == nil {
			return nil
		}
		
		lastErr = err
		
		// Don't retry on context cancellation or non-retryable errors
		if ctx.Err() != nil || !db.isRetryableError(err) {
			break
		}
		
		// Calculate delay with exponential backoff
		delay := time.Duration(float64(config.InitialDelay) * math.Pow(config.BackoffFactor, float64(attempt)))
		if delay > config.MaxDelay {
			delay = config.MaxDelay
		}
		
		db.logger.Warn("Database operation failed, retrying",
			"attempt", attempt+1,
			"max_attempts", config.MaxAttempts,
			"delay", delay,
			"error", err.Error())
		
		// Wait before retry
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	
	return fmt.Errorf("operation failed after %d attempts: %w", config.MaxAttempts, lastErr)
}

// isRetryableError determines if an error should trigger a retry
func (db *DB) isRetryableError(err error) bool {
	if err == nil {
		return false
	}
	
	errMsg := strings.ToLower(err.Error())
	
	// Common retryable MySQL errors
	retryableErrors := []string{
		"connection refused",
		"connection reset",
		"timeout",
		"too many connections",
		"server has gone away",
		"connection lost",
		"deadlock",
		"lock wait timeout",
	}
	
	for _, retryableError := range retryableErrors {
		if strings.Contains(errMsg, retryableError) {
			return true
		}
	}
	
	return false
}

// isValidPolygonAddress validates if a string is a valid Ethereum/Polygon address
func (db *DB) isValidPolygonAddress(address string) bool {
	if len(address) != 42 {
		return false
	}
	
	if !strings.HasPrefix(address, "0x") {
		return false
	}
	
	// Check if remaining characters are valid hexadecimal
	for _, r := range address[2:] {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	
	return true
}

// Close closes the database connection
func (db *DB) Close() error {
	db.logger.Info("Closing database connection")
	return db.DB.Close()
}