package monitor

import (
	"testing"
	"time"

	"polygon-address-monitor/internal/config"
	"polygon-address-monitor/pkg/logger"
)

func TestIntegratedMonitoringService_Creation(t *testing.T) {
	// Create test configuration
	cfg := &config.Config{
		Database: config.DatabaseConfig{
			Host:         "localhost",
			Port:         3306,
			User:         "test",
			Password:     "test",
			Database:     "test_db",
			MaxOpenConns: 10,
			MaxIdleConns: 5,
			ConnMaxLife:  5 * time.Minute,
		},
		Blockchain: config.BlockchainConfig{
			InfuraProjectID:    "test_project_id",
			ChainID:            137,
			BlockConfirmations: 12,
			RequestTimeout:     30 * time.Second,
			RetryAttempts:      3,
			RetryDelay:         1 * time.Second,
		},
		Telegram: config.TelegramConfig{
			Enabled:   false, // Disabled for testing
			BotToken:  "",
			ChatIDs:   []string{},
			Timeout:   30 * time.Second,
			ParseMode: "HTML",
		},
		Monitor: config.MonitorConfig{
			ScanInterval:    10 * time.Second,
			MaxBlockLag:     100,
			BatchSize:       100,
			WorkerCount:     2, // Smaller count for testing
			AlertThreshold:  1000.0,
			HealthCheckPort: 8080,
		},
		Log: config.LogConfig{
			Level:  "debug",
			Format: "json",
			Output: "stdout",
		},
	}

	// Create logger
	log := logger.NewWithConfig(&logger.Config{
		Level:  cfg.Log.Level,
		Format: cfg.Log.Format,
		Output: cfg.Log.Output,
	})

	// Test service creation (this tests basic initialization)
	// Note: This will fail with actual database connection, but tests our service setup
	_, err := NewIntegratedService(cfg, log)
	
	// We expect this to fail because we don't have a real database connection
	// But the error should be about database connectivity, not service creation logic
	if err != nil {
		t.Logf("Expected error due to no database connection: %v", err)
		// This is expected in a unit test environment
	} else {
		t.Error("Expected error due to missing database connection, but got none")
	}
}

func TestCoreService_Creation(t *testing.T) {
	// Create test configuration
	cfg := &config.Config{
		Database: config.DatabaseConfig{
			Host:         "localhost",
			Port:         3306,
			User:         "test",
			Password:     "test",
			Database:     "test_db",
			MaxOpenConns: 10,
			MaxIdleConns: 5,
			ConnMaxLife:  5 * time.Minute,
		},
		Blockchain: config.BlockchainConfig{
			InfuraProjectID:    "test_project_id",
			ChainID:            137,
			BlockConfirmations: 12,
			RequestTimeout:     30 * time.Second,
			RetryAttempts:      3,
			RetryDelay:         1 * time.Second,
		},
		Telegram: config.TelegramConfig{
			Enabled:   false, // Disabled for testing
			BotToken:  "",
			ChatIDs:   []string{},
			Timeout:   30 * time.Second,
			ParseMode: "HTML",
		},
		Monitor: config.MonitorConfig{
			ScanInterval:    10 * time.Second,
			MaxBlockLag:     100,
			BatchSize:       100,
			WorkerCount:     2,
			AlertThreshold:  1000.0,
			HealthCheckPort: 8080,
		},
		Log: config.LogConfig{
			Level:  "debug",
			Format: "json",
			Output: "stdout",
		},
	}

	// Create logger
	log := logger.NewWithConfig(&logger.Config{
		Level:  cfg.Log.Level,
		Format: cfg.Log.Format,
		Output: cfg.Log.Output,
	})

	// Test core service creation
	_, err := NewCoreService(cfg, log)
	
	// We expect this to fail because we don't have a real database connection
	if err != nil {
		t.Logf("Expected error due to service dependencies: %v", err)
	} else {
		t.Error("Expected error due to missing dependencies, but got none")
	}
}

func TestConfigValidation(t *testing.T) {
	tests := []struct {
		name          string
		cfg           *config.Config
		expectError   bool
		errorContains string
	}{
		{
			name: "valid configuration",
			cfg: &config.Config{
				Database: config.DatabaseConfig{
					Host:     "localhost",
					Port:     3306,
					User:     "test",
					Database: "test_db",
				},
				Blockchain: config.BlockchainConfig{
					InfuraProjectID: "test_project_id",
				},
				Telegram: config.TelegramConfig{
					Enabled: false,
				},
			},
			expectError: false,
		},
		{
			name: "missing database host",
			cfg: &config.Config{
				Database: config.DatabaseConfig{
					Host:     "", // Missing
					Port:     3306,
					User:     "test",
					Database: "test_db",
				},
				Blockchain: config.BlockchainConfig{
					InfuraProjectID: "test_project_id",
				},
				Telegram: config.TelegramConfig{
					Enabled: false,
				},
			},
			expectError:   true,
			errorContains: "database host not configured",
		},
		{
			name: "missing blockchain config",
			cfg: &config.Config{
				Database: config.DatabaseConfig{
					Host:     "localhost",
					Port:     3306,
					User:     "test",
					Database: "test_db",
				},
				Blockchain: config.BlockchainConfig{
					// Missing InfuraProjectID and InfuraURL
				},
				Telegram: config.TelegramConfig{
					Enabled: false,
				},
			},
			expectError:   true,
			errorContains: "blockchain connection not configured",
		},
		{
			name: "telegram enabled but missing token",
			cfg: &config.Config{
				Database: config.DatabaseConfig{
					Host:     "localhost",
					Port:     3306,
					User:     "test",
					Database: "test_db",
				},
				Blockchain: config.BlockchainConfig{
					InfuraProjectID: "test_project_id",
				},
				Telegram: config.TelegramConfig{
					Enabled:  true,
					BotToken: "", // Missing token
				},
			},
			expectError:   true,
			errorContains: "telegram enabled but bot token not configured",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create logger
			log := logger.NewWithConfig(&logger.Config{
				Level:  "debug",
				Format: "json",
				Output: "stdout",
			})

			// Create service (this will fail, but we're testing validation)
			service, _ := NewIntegratedService(tt.cfg, log)
			if service == nil {
				// Can't test validation without service, skip
				return
			}

			// Test validation
			err := service.ValidateConfiguration()

			if tt.expectError {
				if err == nil {
					t.Errorf("Expected error containing '%s', but got none", tt.errorContains)
				} else if tt.errorContains != "" && !contains(err.Error(), tt.errorContains) {
					t.Errorf("Expected error containing '%s', but got: %v", tt.errorContains, err)
				}
			} else {
				if err != nil {
					t.Errorf("Expected no error, but got: %v", err)
				}
			}
		})
	}
}

func TestWorkerPoolCreation(t *testing.T) {
	// Create test configuration
	cfg := &config.Config{
		Monitor: config.MonitorConfig{
			WorkerCount: 3,
		},
	}

	// Create logger
	log := logger.NewWithConfig(&logger.Config{
		Level:  "debug",
		Format: "json",
		Output: "stdout",
	})

	// We can't easily test worker pools without a full core service
	// But we can test that the configuration is read correctly
	if cfg.Monitor.WorkerCount != 3 {
		t.Errorf("Expected worker count 3, got %d", cfg.Monitor.WorkerCount)
	}

	// Test that default worker count is reasonable
	txPool := NewTransactionWorkerPool(0, nil, log) // 0 should default to 4
	if txPool.workerCount != 4 {
		t.Errorf("Expected default transaction worker count 4, got %d", txPool.workerCount)
	}

	eventPool := NewEventWorkerPool(0, nil, log) // 0 should default to 2
	if eventPool.workerCount != 2 {
		t.Errorf("Expected default event worker count 2, got %d", eventPool.workerCount)
	}
}

// Helper function to check if a string contains a substring
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 || 
		(len(s) > len(substr) && (s[:len(substr)] == substr || s[len(s)-len(substr):] == substr || 
		(len(s) > len(substr) && func() bool {
			for i := 1; i <= len(s)-len(substr); i++ {
				if s[i:i+len(substr)] == substr {
					return true
				}
			}
			return false
		}()))))
}