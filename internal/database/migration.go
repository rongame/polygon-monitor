package database

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Migration represents a database migration
type Migration struct {
	Version     string    `db:"version"`
	Name        string    `db:"name"`
	AppliedAt   time.Time `db:"applied_at"`
	SQL         string    `db:"-"`
}

// MigrationRunner handles database migrations
type MigrationRunner struct {
	db     *DB
	logger interface {
		Info(msg string, args ...any)
		Error(msg string, args ...any)
		Warn(msg string, args ...any)
	}
}

// NewMigrationRunner creates a new migration runner
func NewMigrationRunner(db *DB) *MigrationRunner {
	return &MigrationRunner{
		db:     db,
		logger: db.logger,
	}
}

// CreateMigrationsTable creates the migrations tracking table
func (mr *MigrationRunner) CreateMigrationsTable(ctx context.Context) error {
	query := `
		CREATE TABLE IF NOT EXISTS migrations (
			version VARCHAR(255) PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			applied_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			
			INDEX idx_applied_at (applied_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
		COMMENT='Database migration tracking table'
	`
	
	_, err := mr.db.ExecContext(ctx, query)
	if err != nil {
		return fmt.Errorf("failed to create migrations table: %w", err)
	}
	
	mr.logger.Info("Migrations table created successfully")
	return nil
}

// RunMigrations runs all pending migrations from the migrations directory
func (mr *MigrationRunner) RunMigrations(ctx context.Context, migrationsDir string) error {
	// Create migrations table if it doesn't exist
	if err := mr.CreateMigrationsTable(ctx); err != nil {
		return err
	}
	
	// Get list of migration files
	migrations, err := mr.loadMigrationFiles(migrationsDir)
	if err != nil {
		return fmt.Errorf("failed to load migration files: %w", err)
	}
	
	// Get already applied migrations
	appliedMigrations, err := mr.getAppliedMigrations(ctx)
	if err != nil {
		return fmt.Errorf("failed to get applied migrations: %w", err)
	}
	
	// Filter out already applied migrations
	pendingMigrations := mr.filterPendingMigrations(migrations, appliedMigrations)
	
	if len(pendingMigrations) == 0 {
		mr.logger.Info("No pending migrations to run")
		return nil
	}
	
	mr.logger.Info("Running migrations", "count", len(pendingMigrations))
	
	// Run pending migrations
	for _, migration := range pendingMigrations {
		if err := mr.runMigration(ctx, migration); err != nil {
			return fmt.Errorf("failed to run migration %s: %w", migration.Version, err)
		}
		
		mr.logger.Info("Migration applied successfully",
			"version", migration.Version,
			"name", migration.Name)
	}
	
	mr.logger.Info("All migrations completed successfully")
	return nil
}

// loadMigrationFiles loads migration files from the specified directory
func (mr *MigrationRunner) loadMigrationFiles(migrationsDir string) ([]Migration, error) {
	var migrations []Migration
	
	// Check if directory exists
	if _, err := os.Stat(migrationsDir); os.IsNotExist(err) {
		return migrations, fmt.Errorf("migrations directory does not exist: %s", migrationsDir)
	}
	
	// Read directory entries
	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read migrations directory: %w", err)
	}
	
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		
		// Parse version and name from filename
		version, name := mr.parseMigrationFilename(entry.Name())
		if version == "" {
			mr.logger.Warn("Skipping invalid migration filename", "filename", entry.Name())
			continue
		}
		
		// Read migration SQL
		filePath := filepath.Join(migrationsDir, entry.Name())
		sqlBytes, err := os.ReadFile(filePath)
		if err != nil {
			return nil, fmt.Errorf("failed to read migration file %s: %w", entry.Name(), err)
		}
		
		migrations = append(migrations, Migration{
			Version: version,
			Name:    name,
			SQL:     string(sqlBytes),
		})
	}
	
	// Sort migrations by version
	sort.Slice(migrations, func(i, j int) bool {
		return migrations[i].Version < migrations[j].Version
	})
	
	return migrations, nil
}

// parseMigrationFilename parses version and name from migration filename
// Expected format: 001_create_table.sql -> version: "001", name: "create_table"
func (mr *MigrationRunner) parseMigrationFilename(filename string) (version, name string) {
	// Remove .sql extension
	base := strings.TrimSuffix(filename, ".sql")
	
	// Split on first underscore
	parts := strings.SplitN(base, "_", 2)
	if len(parts) != 2 {
		return "", ""
	}
	
	return parts[0], parts[1]
}

// getAppliedMigrations retrieves list of already applied migrations
func (mr *MigrationRunner) getAppliedMigrations(ctx context.Context) (map[string]Migration, error) {
	query := "SELECT version, name, applied_at FROM migrations ORDER BY version"
	
	rows, err := mr.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query applied migrations: %w", err)
	}
	defer rows.Close()
	
	appliedMigrations := make(map[string]Migration)
	
	for rows.Next() {
		var migration Migration
		if err := rows.Scan(&migration.Version, &migration.Name, &migration.AppliedAt); err != nil {
			return nil, fmt.Errorf("failed to scan migration: %w", err)
		}
		
		appliedMigrations[migration.Version] = migration
	}
	
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating over migrations: %w", err)
	}
	
	return appliedMigrations, nil
}

// filterPendingMigrations filters out already applied migrations
func (mr *MigrationRunner) filterPendingMigrations(allMigrations []Migration, appliedMigrations map[string]Migration) []Migration {
	var pending []Migration
	
	for _, migration := range allMigrations {
		if _, applied := appliedMigrations[migration.Version]; !applied {
			pending = append(pending, migration)
		}
	}
	
	return pending
}

// runMigration executes a single migration
func (mr *MigrationRunner) runMigration(ctx context.Context, migration Migration) error {
	// Start transaction
	tx, err := mr.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to start transaction: %w", err)
	}
	defer tx.Rollback()
	
	// Execute migration SQL
	if _, err := tx.ExecContext(ctx, migration.SQL); err != nil {
		return fmt.Errorf("failed to execute migration SQL: %w", err)
	}
	
	// Record migration as applied
	insertQuery := "INSERT INTO migrations (version, name, applied_at) VALUES (?, ?, NOW())"
	if _, err := tx.ExecContext(ctx, insertQuery, migration.Version, migration.Name); err != nil {
		return fmt.Errorf("failed to record migration: %w", err)
	}
	
	// Commit transaction
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit migration transaction: %w", err)
	}
	
	return nil
}

// GetMigrationStatus returns the status of all migrations
func (mr *MigrationRunner) GetMigrationStatus(ctx context.Context, migrationsDir string) ([]Migration, error) {
	// Load all migration files
	allMigrations, err := mr.loadMigrationFiles(migrationsDir)
	if err != nil {
		return nil, fmt.Errorf("failed to load migration files: %w", err)
	}
	
	// Get applied migrations
	appliedMigrations, err := mr.getAppliedMigrations(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get applied migrations: %w", err)
	}
	
	// Merge status
	var status []Migration
	for _, migration := range allMigrations {
		if applied, exists := appliedMigrations[migration.Version]; exists {
			migration.AppliedAt = applied.AppliedAt
		}
		status = append(status, migration)
	}
	
	return status, nil
}