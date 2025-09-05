# Blockchain Integration Guide

This document explains how to use the Infura API integration for Polygon blockchain connectivity.

## Quick Start

### Prerequisites

1. **Infura Account**: Sign up at [infura.io](https://infura.io) and create a project
2. **Environment Variables**: Set your Infura credentials
3. **Go 1.24+**: Ensure Go is installed

### Environment Setup

```bash
export INFURA_PROJECT_ID="your_project_id_here"
export INFURA_PROJECT_SECRET="your_project_secret_here" # Optional
```

### Basic Usage

```go
package main

import (
    "context"
    "log"
    
    "github.com/ethereum/go-ethereum/common"
    "polygon-address-monitor/internal/config"
    "polygon-address-monitor/internal/monitor"
    "polygon-address-monitor/pkg/logger"
)

func main() {
    // Load configuration
    cfg, err := config.Load()
    if err != nil {
        log.Fatal(err)
    }
    
    // Initialize logger
    logger := logger.New()
    
    // Create monitoring service
    monitorSvc, err := monitor.NewService(cfg, logger)
    if err != nil {
        log.Fatal(err)
    }
    
    // Set monitored addresses
    addresses := []common.Address{
        common.HexToAddress("0x8894E0a0c962CB723c1976a4421c95949bE2D4E3"),
    }
    monitorSvc.SetMonitoredAddresses(addresses)
    
    // Add alert handler
    monitorSvc.AddAlertHandler(func(ctx context.Context, alert *monitor.Alert) error {
        log.Printf("ALERT: %s - %s", alert.Severity, alert.Message)
        return nil
    })
    
    // Start monitoring
    ctx := context.Background()
    if err := monitorSvc.Start(ctx); err != nil {
        log.Fatal(err)
    }
    
    // Keep running
    select {}
}
```

## Features

### Real-time Monitoring

The system uses WebSocket connections to receive real-time block updates:

- **Block Monitoring**: Subscribes to `newHeads` for immediate block notifications
- **Transaction Filtering**: Only processes transactions involving monitored addresses
- **Auto-reconnection**: Handles connection failures with exponential backoff

### Transaction Types Supported

1. **MATIC Native Transfers**
   - Direct MATIC transfers between addresses
   - Value tracking in wei (18 decimals)
   - Gas fee analysis

2. **ERC-20 Token Transfers**
   - USDT, USDC, WETH automatically recognized
   - Custom token support via configuration
   - Transfer event log parsing

### Address Management

```go
// Add single address
monitorSvc.AddMonitoredAddress(common.HexToAddress("0x123..."))

// Remove address
monitorSvc.RemoveMonitoredAddress(common.HexToAddress("0x123..."))

// Set multiple addresses
addresses := []common.Address{
    common.HexToAddress("0x123..."),
    common.HexToAddress("0x456..."),
}
monitorSvc.SetMonitoredAddresses(addresses)

// Get current addresses
current := monitorSvc.GetMonitoredAddresses()
```

### Event Handling

#### Block Events

```go
monitorSvc.AddBlockEventHandler(func(ctx context.Context, block *blockchain.ParsedBlockData, stats *blockchain.ServiceStats) error {
    log.Printf("New block %d with %d transactions", 
        block.Block.Number, 
        len(block.Block.Transactions))
    return nil
})
```

#### Transaction Events

```go
monitorSvc.AddTransactionEventHandler(func(ctx context.Context, tx *blockchain.Transaction, stats *blockchain.ServiceStats) error {
    if tx.IsTokenTransfer {
        log.Printf("Token transfer: %s %s", 
            tx.TokenValueFormatted().String(), 
            tx.TokenSymbol)
    } else {
        log.Printf("MATIC transfer: %s MATIC", 
            tx.ValueInEther().String())
    }
    return nil
})
```

#### Alert Handling

```go
monitorSvc.AddAlertHandler(func(ctx context.Context, alert *monitor.Alert) error {
    switch alert.Severity {
    case "critical":
        // Send urgent notification
        sendUrgentAlert(alert)
    case "high":
        // Send high priority notification  
        sendHighPriorityAlert(alert)
    default:
        // Log standard alert
        log.Printf("Alert: %s", alert.Message)
    }
    return nil
})
```

### Balance Checking

```go
// Get MATIC balance
balance, err := monitorSvc.GetBalance(ctx, address, nil)

// Get USDT balance
usdtContract := common.HexToAddress("0xc2132D05D31c914a87C6611C10748AEb04B58e8F")
tokenBalance, err := monitorSvc.GetBalance(ctx, address, &usdtContract)

// Get all balances
balances, err := monitorSvc.GetAllBalances(ctx, address)
// Returns map[string]*big.Int with "MATIC", "USDT", "USDC", "WETH"
```

### Transaction History

```go
// Get transaction history for address
fromBlock := big.NewInt(60000000)
toBlock := big.NewInt(60001000)

transactions, err := monitorSvc.GetTransactionHistory(ctx, address, fromBlock, toBlock)

for _, tx := range transactions {
    if tx.IsSuccessful() {
        log.Printf("Successful transaction: %s", tx.Hash.Hex())
    }
}
```

### Health Monitoring

```go
// Check service health
healthy := monitorSvc.IsHealthy()

// Get detailed statistics
stats := monitorSvc.GetStats()
log.Printf("Blocks processed: %d", stats.BlocksProcessed)
log.Printf("Transactions monitored: %d", stats.TransactionsMonitored)
log.Printf("Alerts triggered: %d", stats.AlertsTriggered)
```

## Configuration

### Config File (config.yaml)

```yaml
blockchain:
  infura_project_id: "" # Set via INFURA_PROJECT_ID env var
  infura_project_secret: "" # Set via INFURA_PROJECT_SECRET env var
  chain_id: 137 # Polygon Mainnet
  block_confirmations: 12
  request_timeout: 30s
  retry_attempts: 3
  retry_delay: 1s

monitor:
  scan_interval: 10s
  max_block_lag: 100
  batch_size: 100
  worker_count: 4
  alert_threshold: 1000.0 # MATIC threshold for alerts
```

### Environment Variables

```bash
# Required
export INFURA_PROJECT_ID="your_project_id"

# Optional
export INFURA_PROJECT_SECRET="your_project_secret"
export INFURA_URL="https://polygon-mainnet.infura.io/v3/your_project_id"
```

## Token Configuration

### Adding Custom Tokens

```go
// Add custom token
customToken := blockchain.TokenConfig{
    Address:  common.HexToAddress("0x123..."),
    Symbol:   "CUSTOM",
    Decimals: 18,
    Name:     "Custom Token",
}
monitorSvc.AddTokenConfig(customToken)
```

### Supported Default Tokens

- **USDT**: `0xc2132D05D31c914a87C6611C10748AEb04B58e8F` (6 decimals)
- **USDC**: `0x2791Bca1f2de4661ED88A30C99A7a9449Aa84174` (6 decimals)  
- **WETH**: `0x7ceB23fD6bC0adD59E62ac25578270cFf1b9f619` (18 decimals)

## Error Handling

### Connection Failures

The system automatically handles:
- WebSocket connection drops
- Network timeouts
- API rate limits
- Infura service outages

### Retry Logic

- **Exponential Backoff**: 1s, 2s, 4s, 8s, 16s, 30s (max)
- **Maximum Attempts**: Configurable (default: 3)
- **Health Checks**: Every 30 seconds
- **Auto-recovery**: Automatic reconnection when service is restored

### Error Events

```go
// Monitor errors through logs
logger.Error("Connection failed", "error", err)
logger.Warn("Retrying connection", "attempt", attempt)
logger.Info("Connection restored", "after", duration)
```

## Performance

### Rate Limiting

- **Default**: 10 requests/second
- **Configurable**: Adjust based on your Infura plan
- **Automatic**: Prevents quota exhaustion

### Memory Usage

- **Selective Processing**: Only processes relevant transactions
- **Efficient Parsing**: Minimal memory allocation
- **Connection Pooling**: Reuses HTTP connections

### Throughput

- **Real-time**: Zero-delay block notifications via WebSocket
- **Parallel Processing**: Concurrent transaction parsing
- **Optimized Filtering**: Early filtering reduces processing overhead

## Testing

### Unit Tests

```bash
go test ./internal/blockchain/... -short -v
```

### Integration Tests

```bash
export INFURA_PROJECT_ID="your_project_id"
go test ./internal/blockchain/... -v
```

### Load Testing

```bash
go test ./internal/blockchain/... -bench=. -v
```

## Troubleshooting

### Common Issues

1. **"WebSocket connection failed"**
   - Check Infura project ID
   - Verify network connectivity
   - Ensure WebSocket endpoint is accessible

2. **"Rate limit exceeded"**
   - Reduce request frequency
   - Upgrade Infura plan
   - Check retry logic configuration

3. **"Block parsing failed"**
   - Check block number validity
   - Verify network (mainnet vs testnet)
   - Review monitored address format

### Debugging

Enable debug logging:

```yaml
log:
  level: debug
```

Monitor connection stats:

```go
stats := monitorSvc.GetConnectionStats()
log.Printf("WebSocket stats: %+v", stats)
```

## Production Deployment

### Recommendations

1. **Environment Variables**: Store credentials securely
2. **Health Monitoring**: Implement health check endpoints
3. **Alerting**: Set up monitoring for connection failures
4. **Logging**: Use structured logging for production
5. **Metrics**: Track processing rates and error counts

### Docker Support

The application is containerized and can be deployed using the provided Dockerfile with environment variable configuration.

### Monitoring

Set up monitoring for:
- WebSocket connection health
- Transaction processing rates
- Error rates and types
- API quota usage
- Memory and CPU usage