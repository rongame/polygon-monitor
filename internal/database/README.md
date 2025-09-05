# Database Package

This package provides MySQL integration for the Polygon address monitoring system. It includes connection management, address data reading, migration support, and health monitoring.

## Features

### Connection Management
- Connection pooling with configurable parameters
- Automatic retry with exponential backoff
- Connection health monitoring
- Graceful error handling and recovery

### Address Data Operations
- Retrieve all active Polygon addresses
- Batch processing for large datasets
- Address validation (Ethereum/Polygon format)
- Monitoring status checking

### Migration System
- Automatic database schema management
- Transaction-safe migrations
- Migration status tracking
- Rollback support

### Health Monitoring
- Connection health checks
- Performance metrics
- Connection pool statistics
- Error tracking and alerting

## Configuration

The database package uses the configuration system from `internal/config`. Key settings:

```yaml
database:
  host: "localhost"
  port: 3306
  user: "polygon_monitor"
  password: "your_password"
  database: "polygon_monitor"
  max_open_conns: 25
  max_idle_conns: 5
  conn_max_life: "5m"
```

Environment variables:
- `DB_HOST` - Database host
- `DB_PORT` - Database port
- `DB_USER` - Database user
- `DB_PASSWORD` - Database password
- `DB_DATABASE` - Database name

## Database Schema

### Fish Table
The main table storing monitored addresses:

```sql
CREATE TABLE fish (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    address VARCHAR(42) NOT NULL,
    name VARCHAR(255),
    chain VARCHAR(50) NOT NULL DEFAULT 'polygon',
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    
    UNIQUE KEY uk_address_chain (address, chain),
    INDEX idx_chain_active (chain, is_active)
);
```

### Migrations Table
Tracks applied database migrations:

```sql
CREATE TABLE migrations (
    version VARCHAR(255) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    applied_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
```

## Usage Examples

### Basic Setup

```go
import (
    "polygon-address-monitor/internal/config"
    "polygon-address-monitor/internal/database"
    "polygon-address-monitor/pkg/logger"
)

// Load configuration
cfg, err := config.Load()
if err != nil {
    log.Fatal(err)
}

// Create logger
log := logger.NewWithConfig(&cfg.Log)

// Create database service
dbService, err := database.NewService(cfg, log)
if err != nil {
    log.Fatal(err)
}
defer dbService.Close()
```

### Running Migrations

```go
ctx := context.Background()
if err := dbService.RunMigrations(ctx, "migrations"); err != nil {
    log.Fatal(err)
}
```

### Getting Polygon Addresses

```go
ctx := context.Background()
addresses, err := dbService.GetPolygonAddresses(ctx)
if err != nil {
    log.Fatal(err)
}

fmt.Printf("Found %d addresses to monitor\n", len(addresses))
for _, addr := range addresses {
    fmt.Printf("- %s\n", addr)
}
```

### Batch Processing

```go
ctx := context.Background()
offset := 0
batchSize := 100

for {
    batch, err := dbService.GetPolygonAddressesBatch(ctx, offset, batchSize)
    if err != nil {
        log.Fatal(err)
    }
    
    if len(batch) == 0 {
        break // No more data
    }
    
    // Process batch
    for _, addr := range batch {
        fmt.Printf("Processing: %s\n", addr.Address)
    }
    
    offset += batchSize
}
```

### Health Monitoring

```go
ctx := context.Background()
health, err := dbService.CheckHealth(ctx)
if err != nil {
    log.Fatal(err)
}

if health.IsHealthy {
    fmt.Printf("Database is healthy (response time: %v)\n", health.ResponseTime)
} else {
    fmt.Printf("Database is unhealthy: %s\n", health.Error)
}
```

### Statistics

```go
ctx := context.Background()
stats, err := dbService.GetMonitoringStats(ctx)
if err != nil {
    log.Fatal(err)
}

fmt.Printf("Total addresses: %d\n", stats.TotalAddresses)
fmt.Printf("Active addresses: %d\n", stats.ActiveAddresses)
fmt.Printf("Polygon addresses: %d\n", stats.PolygonAddresses)
```

## CLI Commands

The application provides several CLI commands for database management:

### Test Database Connection
```bash
./monitor test-db
```

### Run Migrations
```bash
./monitor migrate
```

### Check Migration Status
```bash
./monitor migration-status
```

### Show Database Statistics
```bash
./monitor db-stats
```

## Error Handling

The package implements comprehensive error handling:

### Retry Logic
- Automatic retry for transient errors
- Exponential backoff (1s, 2s, 4s, etc.)
- Maximum retry attempts (default: 3)
- Timeout per attempt (default: 30s)

### Retryable Errors
- Connection refused
- Connection reset
- Timeout errors
- Too many connections
- Server has gone away
- Deadlock errors
- Lock wait timeout

### Non-Retryable Errors
- Invalid SQL syntax
- Permission denied
- Schema violations
- Data validation errors

## Performance Considerations

### Connection Pooling
- `MaxOpenConns`: 25 (configurable)
- `MaxIdleConns`: 5 (configurable)
- `ConnMaxLifetime`: 5 minutes (configurable)

### Query Optimization
- Proper indexing on frequently queried columns
- Batch operations for bulk processing
- Connection context with timeouts
- Query result caching where appropriate

### Monitoring
- Connection pool metrics
- Query performance tracking
- Error rate monitoring
- Health check endpoints

## Testing

The package includes comprehensive unit tests using `go-sqlmock`:

```bash
go test ./internal/database
```

Test coverage includes:
- Connection establishment
- Address retrieval operations
- Health checks
- Error handling scenarios
- Address validation
- Retry mechanisms

## Migration Management

### Creating Migrations
Place SQL files in the `migrations/` directory with naming format:
```
001_create_fish_table.sql
002_sample_data.sql
003_add_indexes.sql
```

### Migration Files
- Must be valid SQL
- Should be idempotent when possible
- Include proper error handling
- Add comments explaining changes

### Best Practices
- Always backup before running migrations
- Test migrations on development environment first
- Use transactions for atomic changes
- Keep migrations small and focused

## Security

### Connection Security
- Use strong database passwords
- Limit database user permissions
- Enable SSL/TLS for production
- Network firewall restrictions

### SQL Injection Prevention
- All queries use parameterized statements
- Input validation on all user data
- Proper escaping of special characters
- No dynamic query construction

### Access Control
- Principle of least privilege
- Separate read/write users if needed
- Audit logging for sensitive operations
- Regular security reviews

## Monitoring and Alerting

### Metrics to Monitor
- Connection pool utilization
- Query response times
- Error rates
- Database availability
- Disk usage and performance

### Health Checks
- Database connectivity
- Query performance
- Connection pool status
- Migration status

### Alerting Thresholds
- Connection failures > 5%
- Response time > 100ms
- Connection pool exhaustion
- Failed migrations