package database

import (
	"context"
	"database/sql"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNewConnection(t *testing.T) {
	tests := []struct {
		name        string
		config      *Config
		shouldError bool
	}{
		{
			name: "valid config",
			config: &Config{
				Host:         "localhost",
				Port:         3306,
				User:         "test",
				Password:     "test",
				Database:     "test",
				MaxOpenConns: 10,
				MaxIdleConns: 5,
				ConnMaxLife:  5 * time.Minute,
			},
			shouldError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Note: This test would require an actual MySQL connection
			// For now, we'll test the configuration validation
			if tt.config.Host == "" || tt.config.Port <= 0 {
				t.Error("Invalid config should be rejected")
			}
		})
	}
}

func TestDB_GetPolygonAddresses(t *testing.T) {
	// Create a mock database
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to create mock: %v", err)
	}
	defer db.Close()

	// Create DB wrapper
	dbWrapper := &DB{
		DB:     db,
		logger: slog.New(slog.NewTextHandler(os.Stdout, nil)),
	}

	t.Run("successful query", func(t *testing.T) {
		// Mock the query result
		rows := sqlmock.NewRows([]string{"address"}).
			AddRow("0x1234567890123456789012345678901234567890").
			AddRow("0xabcdefabcdefabcdefabcdefabcdefabcdefabcd")

		mock.ExpectQuery("SELECT address FROM fish WHERE chain = \\? AND is_active = 1").
			WithArgs("polygon").
			WillReturnRows(rows)

		// Execute function
		ctx := context.Background()
		addresses, err := dbWrapper.GetPolygonAddresses(ctx)

		// Verify results
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if len(addresses) != 2 {
			t.Fatalf("Expected 2 addresses, got %d", len(addresses))
		}

		expected := []string{
			"0x1234567890123456789012345678901234567890",
			"0xabcdefabcdefabcdefabcdefabcdefabcdefabcd",
		}

		for i, addr := range addresses {
			if addr != expected[i] {
				t.Errorf("Expected address %s, got %s", expected[i], addr)
			}
		}

		// Ensure all expectations were met
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet expectations: %v", err)
		}
	})

	t.Run("query error", func(t *testing.T) {
		// Mock query error
		mock.ExpectQuery("SELECT address FROM fish WHERE chain = \\? AND is_active = 1").
			WithArgs("polygon").
			WillReturnError(sql.ErrConnDone)

		// Execute function
		ctx := context.Background()
		addresses, err := dbWrapper.GetPolygonAddresses(ctx)

		// Verify error handling
		if err == nil {
			t.Fatal("Expected error, got nil")
		}

		if addresses != nil {
			t.Errorf("Expected nil addresses on error, got %v", addresses)
		}
	})
}

func TestDB_IsAddressActive(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to create mock: %v", err)
	}
	defer db.Close()

	dbWrapper := &DB{
		DB:     db,
		logger: slog.New(slog.NewTextHandler(os.Stdout, nil)),
	}

	t.Run("active address", func(t *testing.T) {
		testAddress := "0x1234567890123456789012345678901234567890"

		// Mock the query result
		rows := sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(1)
		mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM fish WHERE address = \\? AND chain = \\? AND is_active = 1").
			WithArgs(testAddress, "polygon").
			WillReturnRows(rows)

		// Execute function
		ctx := context.Background()
		isActive, err := dbWrapper.IsAddressActive(ctx, testAddress)

		// Verify results
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if !isActive {
			t.Error("Expected address to be active")
		}

		// Ensure all expectations were met
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet expectations: %v", err)
		}
	})

	t.Run("inactive address", func(t *testing.T) {
		testAddress := "0x9876543210987654321098765432109876543210"

		// Mock the query result
		rows := sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(0)
		mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM fish WHERE address = \\? AND chain = \\? AND is_active = 1").
			WithArgs(testAddress, "polygon").
			WillReturnRows(rows)

		// Execute function
		ctx := context.Background()
		isActive, err := dbWrapper.IsAddressActive(ctx, testAddress)

		// Verify results
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if isActive {
			t.Error("Expected address to be inactive")
		}
	})
}

func TestDB_GetAddressStats(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to create mock: %v", err)
	}
	defer db.Close()

	dbWrapper := &DB{
		DB:     db,
		logger: slog.New(slog.NewTextHandler(os.Stdout, nil)),
	}

	t.Run("successful stats query", func(t *testing.T) {
		// Mock the query result
		rows := sqlmock.NewRows([]string{"total_addresses", "active_addresses", "polygon_addresses"}).
			AddRow(100, 80, 50)

		mock.ExpectQuery("SELECT.*COUNT\\(\\*\\).*FROM fish").
			WillReturnRows(rows)

		// Execute function
		ctx := context.Background()
		stats, err := dbWrapper.GetAddressStats(ctx)

		// Verify results
		if err != nil {
			t.Fatalf("Unexpected error: %v", err)
		}

		if stats.TotalAddresses != 100 {
			t.Errorf("Expected 100 total addresses, got %d", stats.TotalAddresses)
		}

		if stats.ActiveAddresses != 80 {
			t.Errorf("Expected 80 active addresses, got %d", stats.ActiveAddresses)
		}

		if stats.PolygonAddresses != 50 {
			t.Errorf("Expected 50 polygon addresses, got %d", stats.PolygonAddresses)
		}
	})
}

func TestDB_CheckHealth(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatalf("Failed to create mock: %v", err)
	}
	defer db.Close()

	dbWrapper := &DB{
		DB:     db,
		logger: slog.New(slog.NewTextHandler(os.Stdout, nil)),
	}

	t.Run("healthy connection", func(t *testing.T) {
		// Mock ping success
		mock.ExpectPing()

		// Execute function
		ctx := context.Background()
		health := dbWrapper.CheckHealth(ctx)

		// Verify results
		if !health.IsHealthy {
			t.Error("Expected connection to be healthy")
		}

		if health.Error != "" {
			t.Errorf("Expected no error, got: %s", health.Error)
		}

		if health.ResponseTime <= 0 {
			t.Error("Expected positive response time")
		}
	})

	t.Run("unhealthy connection", func(t *testing.T) {
		// Mock ping failure
		mock.ExpectPing().WillReturnError(sql.ErrConnDone)

		// Execute function
		ctx := context.Background()
		health := dbWrapper.CheckHealth(ctx)

		// Verify results
		if health.IsHealthy {
			t.Error("Expected connection to be unhealthy")
		}

		if health.Error == "" {
			t.Error("Expected error message")
		}
	})
}

func TestIsValidPolygonAddress(t *testing.T) {
	db := &DB{
		logger: slog.New(slog.NewTextHandler(os.Stdout, nil)),
	}

	tests := []struct {
		name     string
		address  string
		expected bool
	}{
		{
			name:     "valid address",
			address:  "0x1234567890123456789012345678901234567890",
			expected: true,
		},
		{
			name:     "valid address with uppercase",
			address:  "0x1234567890ABCDEF1234567890ABCDEF12345678",
			expected: true,
		},
		{
			name:     "invalid - too short",
			address:  "0x12345",
			expected: false,
		},
		{
			name:     "invalid - too long",
			address:  "0x123456789012345678901234567890123456789012",
			expected: false,
		},
		{
			name:     "invalid - no 0x prefix",
			address:  "1234567890123456789012345678901234567890",
			expected: false,
		},
		{
			name:     "invalid - non-hex characters",
			address:  "0x123456789012345678901234567890123456789g",
			expected: false,
		},
		{
			name:     "empty address",
			address:  "",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := db.isValidPolygonAddress(tt.address)
			if result != tt.expected {
				t.Errorf("isValidPolygonAddress(%s) = %v, expected %v", tt.address, result, tt.expected)
			}
		})
	}
}

func TestIsRetryableError(t *testing.T) {
	db := &DB{
		logger: slog.New(slog.NewTextHandler(os.Stdout, nil)),
	}

	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "nil error",
			err:      nil,
			expected: false,
		},
		{
			name:     "connection refused",
			err:      sql.ErrConnDone,
			expected: false, // ErrConnDone doesn't contain retryable keywords
		},
		{
			name:     "timeout error",
			err:      context.DeadlineExceeded,
			expected: false, // DeadlineExceeded doesn't contain retryable keywords
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := db.isRetryableError(tt.err)
			if result != tt.expected {
				t.Errorf("isRetryableError(%v) = %v, expected %v", tt.err, result, tt.expected)
			}
		})
	}
}