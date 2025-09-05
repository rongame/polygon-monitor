package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"polygon-address-monitor/internal/config"
	"polygon-address-monitor/internal/database"
	"polygon-address-monitor/pkg/logger"
)

// testDatabase runs database functionality tests
func testDatabase() error {
	fmt.Println("Testing MySQL database integration...")
	
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}
	
	// Create logger
	log := logger.NewWithConfig(&logger.Config{
		Level:  cfg.Log.Level,
		Format: cfg.Log.Format,
		Output: cfg.Log.Output,
	})
	
	// Create database service
	dbService, err := database.NewService(cfg, log)
	if err != nil {
		return fmt.Errorf("failed to create database service: %w", err)
	}
	defer dbService.Close()
	
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	
	// Test 1: Health Check
	fmt.Printf("1. Testing database health check...\n")
	health, err := dbService.CheckHealth(ctx)
	if err != nil {
		return fmt.Errorf("health check failed: %w", err)
	}
	
	fmt.Printf("   ✓ Database is healthy: %v\n", health.IsHealthy)
	fmt.Printf("   ✓ Response time: %v\n", health.ResponseTime)
	fmt.Printf("   ✓ Open connections: %d\n", health.OpenConnections)
	fmt.Printf("   ✓ In use connections: %d\n", health.InUseConnections)
	fmt.Printf("   ✓ Idle connections: %d\n", health.IdleConnections)
	
	if !health.IsHealthy {
		return fmt.Errorf("database is not healthy: %s", health.Error)
	}
	
	// Test 2: Run Migrations
	fmt.Printf("\n2. Running database migrations...\n")
	if err := dbService.RunMigrations(ctx, "migrations"); err != nil {
		return fmt.Errorf("migration failed: %w", err)
	}
	fmt.Printf("   ✓ Migrations completed successfully\n")
	
	// Test 3: Migration Status
	fmt.Printf("\n3. Checking migration status...\n")
	migrations, err := dbService.GetMigrationStatus(ctx, "migrations")
	if err != nil {
		return fmt.Errorf("failed to get migration status: %w", err)
	}
	
	for _, migration := range migrations {
		status := "Pending"
		if !migration.AppliedAt.IsZero() {
			status = fmt.Sprintf("Applied at %s", migration.AppliedAt.Format("2006-01-02 15:04:05"))
		}
		fmt.Printf("   - %s_%s: %s\n", migration.Version, migration.Name, status)
	}
	
	// Test 4: Get Statistics
	fmt.Printf("\n4. Getting monitoring statistics...\n")
	stats, err := dbService.GetMonitoringStats(ctx)
	if err != nil {
		return fmt.Errorf("failed to get stats: %w", err)
	}
	
	fmt.Printf("   ✓ Total addresses: %d\n", stats.TotalAddresses)
	fmt.Printf("   ✓ Active addresses: %d\n", stats.ActiveAddresses)
	fmt.Printf("   ✓ Polygon addresses: %d\n", stats.PolygonAddresses)
	
	// Test 5: Get Polygon Addresses
	fmt.Printf("\n5. Retrieving Polygon addresses...\n")
	addresses, err := dbService.GetPolygonAddresses(ctx)
	if err != nil {
		return fmt.Errorf("failed to get addresses: %w", err)
	}
	
	fmt.Printf("   ✓ Retrieved %d Polygon addresses\n", len(addresses))
	
	// Show first few addresses as examples
	maxShow := 5
	if len(addresses) < maxShow {
		maxShow = len(addresses)
	}
	
	for i := 0; i < maxShow; i++ {
		fmt.Printf("   - %s\n", addresses[i])
	}
	
	if len(addresses) > maxShow {
		fmt.Printf("   ... and %d more addresses\n", len(addresses)-maxShow)
	}
	
	// Test 6: Test Address Monitoring Check
	if len(addresses) > 0 {
		fmt.Printf("\n6. Testing address monitoring check...\n")
		testAddr := addresses[0]
		isMonitored, err := dbService.IsAddressMonitored(ctx, testAddr)
		if err != nil {
			return fmt.Errorf("failed to check address monitoring: %w", err)
		}
		
		fmt.Printf("   ✓ Address %s is monitored: %v\n", testAddr, isMonitored)
		
		// Test invalid address
		invalidAddr := "0xinvalid"
		_, err = dbService.IsAddressMonitored(ctx, invalidAddr)
		if err != nil {
			fmt.Printf("   ✓ Invalid address correctly rejected: %s\n", invalidAddr)
		} else {
			fmt.Printf("   ⚠ Invalid address was accepted (unexpected)\n")
		}
	}
	
	// Test 7: Address Validation
	fmt.Printf("\n7. Running address validation...\n")
	if err := dbService.ValidateAddressList(ctx); err != nil {
		return fmt.Errorf("address validation failed: %w", err)
	}
	fmt.Printf("   ✓ Address validation completed successfully\n")
	
	// Test 8: Batch Processing
	fmt.Printf("\n8. Testing batch address retrieval...\n")
	batch, err := dbService.GetPolygonAddressesBatch(ctx, 0, 5)
	if err != nil {
		return fmt.Errorf("failed to get address batch: %w", err)
	}
	
	fmt.Printf("   ✓ Retrieved batch of %d addresses\n", len(batch))
	for _, addr := range batch {
		fmt.Printf("   - %s\n", addr.Address)
	}
	
	fmt.Println("\n✅ All database tests passed successfully!")
	fmt.Println("🗄️ MySQL integration is working correctly")
	
	return nil
}

// runMigrations runs database migrations
func runMigrations() error {
	fmt.Println("Running database migrations...")
	
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}
	
	// Create logger
	log := logger.NewWithConfig(&logger.Config{
		Level:  cfg.Log.Level,
		Format: cfg.Log.Format,
		Output: cfg.Log.Output,
	})
	
	// Create database service
	dbService, err := database.NewService(cfg, log)
	if err != nil {
		return fmt.Errorf("failed to create database service: %w", err)
	}
	defer dbService.Close()
	
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	
	// Run migrations
	if err := dbService.RunMigrations(ctx, "migrations"); err != nil {
		return fmt.Errorf("migration failed: %w", err)
	}
	
	fmt.Println("✅ Migrations completed successfully!")
	return nil
}

// showMigrationStatus shows the current migration status
func showMigrationStatus() error {
	fmt.Println("Checking migration status...")
	
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}
	
	// Create logger
	log := logger.NewWithConfig(&logger.Config{
		Level:  cfg.Log.Level,
		Format: cfg.Log.Format,
		Output: cfg.Log.Output,
	})
	
	// Create database service
	dbService, err := database.NewService(cfg, log)
	if err != nil {
		return fmt.Errorf("failed to create database service: %w", err)
	}
	defer dbService.Close()
	
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	
	// Get migration status
	migrations, err := dbService.GetMigrationStatus(ctx, "migrations")
	if err != nil {
		return fmt.Errorf("failed to get migration status: %w", err)
	}
	
	fmt.Println("\nMigration Status:")
	fmt.Println("================")
	
	for _, migration := range migrations {
		status := "❌ Pending"
		if !migration.AppliedAt.IsZero() {
			status = fmt.Sprintf("✅ Applied at %s", migration.AppliedAt.Format("2006-01-02 15:04:05"))
		}
		fmt.Printf("%s_%s: %s\n", migration.Version, migration.Name, status)
	}
	
	return nil
}

// showDatabaseStats shows current database statistics
func showDatabaseStats() error {
	fmt.Println("Getting database statistics...")
	
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}
	
	// Create logger
	log := logger.NewWithConfig(&logger.Config{
		Level:  "error", // Quiet mode for stats display
		Format: cfg.Log.Format,
		Output: cfg.Log.Output,
	})
	
	// Create database service
	dbService, err := database.NewService(cfg, log)
	if err != nil {
		return fmt.Errorf("failed to create database service: %w", err)
	}
	defer dbService.Close()
	
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	
	// Get statistics
	stats, err := dbService.GetMonitoringStats(ctx)
	if err != nil {
		return fmt.Errorf("failed to get stats: %w", err)
	}
	
	// Get health info
	health, err := dbService.CheckHealth(ctx)
	if err != nil {
		return fmt.Errorf("failed to get health: %w", err)
	}
	
	fmt.Println("\nDatabase Statistics:")
	fmt.Println("===================")
	fmt.Printf("Database Health: %s\n", func() string {
		if health.IsHealthy {
			return "✅ Healthy"
		}
		return fmt.Sprintf("❌ Unhealthy (%s)", health.Error)
	}())
	fmt.Printf("Response Time: %v\n", health.ResponseTime)
	fmt.Printf("Open Connections: %d\n", health.OpenConnections)
	fmt.Printf("In Use Connections: %d\n", health.InUseConnections)
	fmt.Printf("Idle Connections: %d\n", health.IdleConnections)
	fmt.Println()
	fmt.Printf("Total Addresses: %d\n", stats.TotalAddresses)
	fmt.Printf("Active Addresses: %d\n", stats.ActiveAddresses)
	fmt.Printf("Polygon Addresses: %d\n", stats.PolygonAddresses)
	
	return nil
}

func init() {
	// Add database-related commands
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "test-db":
			if err := testDatabase(); err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				os.Exit(1)
			}
			os.Exit(0)
		case "migrate":
			if err := runMigrations(); err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				os.Exit(1)
			}
			os.Exit(0)
		case "migration-status":
			if err := showMigrationStatus(); err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				os.Exit(1)
			}
			os.Exit(0)
		case "db-stats":
			if err := showDatabaseStats(); err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				os.Exit(1)
			}
			os.Exit(0)
		}
	}
}