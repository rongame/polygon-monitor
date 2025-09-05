package monitor

import (
	"context"
	"fmt"
	"math/big"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"polygon-address-monitor/internal/blockchain"
	"polygon-address-monitor/internal/config"
	"polygon-address-monitor/pkg/logger"
)

// Service provides comprehensive address monitoring
type Service struct {
	config           *config.Config
	logger           *logger.Logger
	blockchainSvc    *blockchain.Service
	
	// Monitoring state
	mu               sync.RWMutex
	monitoredAddresses []common.Address
	isRunning        bool
	stats            Stats
	
	// Event handlers
	alertHandlers    []AlertHandler
	eventHandlers    []EventHandler
}

// Stats tracks monitoring statistics
type Stats struct {
	StartedAt            time.Time `json:"startedAt"`
	BlocksProcessed      uint64    `json:"blocksProcessed"`
	TransactionsMonitored uint64   `json:"transactionsMonitored"`
	AlertsTriggered      uint64    `json:"alertsTriggered"`
	LastBlockNumber      uint64    `json:"lastBlockNumber"`
	MonitoredAddresses   int       `json:"monitoredAddresses"`
	ErrorCount           uint64    `json:"errorCount"`
}

// Alert represents a monitoring alert
type Alert struct {
	Type        string                 `json:"type"`
	Message     string                 `json:"message"`
	Address     common.Address         `json:"address"`
	Transaction *blockchain.Transaction `json:"transaction,omitempty"`
	Block       uint64                 `json:"block"`
	Timestamp   time.Time              `json:"timestamp"`
	Severity    string                 `json:"severity"`
	Metadata    map[string]interface{} `json:"metadata,omitempty"`
}

// AlertHandler processes monitoring alerts
type AlertHandler func(ctx context.Context, alert *Alert) error

// EventHandler processes monitoring events
type EventHandler func(ctx context.Context, event *MonitoringEvent) error

// MonitoringEvent represents a monitoring event
type MonitoringEvent struct {
	Type        string                 `json:"type"`
	Address     common.Address         `json:"address"`
	Transaction *blockchain.Transaction `json:"transaction,omitempty"`
	Block       *blockchain.ParsedBlockData `json:"block,omitempty"`
	Timestamp   time.Time              `json:"timestamp"`
	Metadata    map[string]interface{} `json:"metadata,omitempty"`
}

// NewService creates a new monitoring service
func NewService(cfg *config.Config, log *logger.Logger) (*Service, error) {
	// Create blockchain service
	blockchainSvc, err := blockchain.NewService(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create blockchain service: %w", err)
	}
	
	service := &Service{
		config:        cfg,
		logger:        log,
		blockchainSvc: blockchainSvc,
		stats: Stats{
			StartedAt: time.Now(),
		},
		alertHandlers: make([]AlertHandler, 0),
		eventHandlers: make([]EventHandler, 0),
	}
	
	// Register blockchain event handlers
	blockchainSvc.AddBlockEventHandler(service.handleBlock)
	blockchainSvc.AddTransactionEventHandler(service.handleTransaction)
	
	return service, nil
}

// Start starts the monitoring service
func (s *Service) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.isRunning {
		s.mu.Unlock()
		return nil
	}
	s.isRunning = true
	s.mu.Unlock()
	
	s.logger.Info("Starting address monitoring service",
		"monitored_addresses", len(s.monitoredAddresses),
		"alert_threshold", s.config.Monitor.AlertThreshold)
	
	// Start blockchain service
	if err := s.blockchainSvc.Start(ctx); err != nil {
		return fmt.Errorf("failed to start blockchain service: %w", err)
	}
	
	s.stats.StartedAt = time.Now()
	s.logger.Info("Address monitoring service started successfully")
	
	return nil
}

// Stop stops the monitoring service
func (s *Service) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	if !s.isRunning {
		return
	}
	
	s.logger.Info("Stopping address monitoring service...")
	s.blockchainSvc.Stop()
	s.isRunning = false
	s.logger.Info("Address monitoring service stopped")
}

// SetMonitoredAddresses sets the addresses to monitor
func (s *Service) SetMonitoredAddresses(addresses []common.Address) {
	s.mu.Lock()
	s.monitoredAddresses = make([]common.Address, len(addresses))
	copy(s.monitoredAddresses, addresses)
	s.stats.MonitoredAddresses = len(addresses)
	s.mu.Unlock()
	
	// Update blockchain service
	s.blockchainSvc.SetMonitoredAddresses(addresses)
	
	s.logger.Info("Updated monitored addresses", "count", len(addresses))
}

// AddMonitoredAddress adds a single address to monitor
func (s *Service) AddMonitoredAddress(address common.Address) {
	s.mu.Lock()
	
	// Check if already monitoring
	for _, addr := range s.monitoredAddresses {
		if addr == address {
			s.mu.Unlock()
			return
		}
	}
	
	s.monitoredAddresses = append(s.monitoredAddresses, address)
	s.stats.MonitoredAddresses = len(s.monitoredAddresses)
	addresses := make([]common.Address, len(s.monitoredAddresses))
	copy(addresses, s.monitoredAddresses)
	s.mu.Unlock()
	
	// Update blockchain service
	s.blockchainSvc.SetMonitoredAddresses(addresses)
	
	s.logger.Info("Added monitored address", "address", address.Hex())
}

// RemoveMonitoredAddress removes an address from monitoring
func (s *Service) RemoveMonitoredAddress(address common.Address) {
	s.mu.Lock()
	
	// Find and remove address
	for i, addr := range s.monitoredAddresses {
		if addr == address {
			s.monitoredAddresses = append(s.monitoredAddresses[:i], s.monitoredAddresses[i+1:]...)
			break
		}
	}
	
	s.stats.MonitoredAddresses = len(s.monitoredAddresses)
	addresses := make([]common.Address, len(s.monitoredAddresses))
	copy(addresses, s.monitoredAddresses)
	s.mu.Unlock()
	
	// Update blockchain service
	s.blockchainSvc.SetMonitoredAddresses(addresses)
	
	s.logger.Info("Removed monitored address", "address", address.Hex())
}

// AddAlertHandler adds an alert handler
func (s *Service) AddAlertHandler(handler AlertHandler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.alertHandlers = append(s.alertHandlers, handler)
}

// AddEventHandler adds an event handler
func (s *Service) AddEventHandler(handler EventHandler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.eventHandlers = append(s.eventHandlers, handler)
}

// GetStats returns monitoring statistics
func (s *Service) GetStats() Stats {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.stats
}

// IsHealthy returns true if the service is healthy
func (s *Service) IsHealthy() bool {
	return s.blockchainSvc.IsHealthy()
}

// GetMonitoredAddresses returns currently monitored addresses
func (s *Service) GetMonitoredAddresses() []common.Address {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	addresses := make([]common.Address, len(s.monitoredAddresses))
	copy(addresses, s.monitoredAddresses)
	return addresses
}

// handleBlock processes new blocks
func (s *Service) handleBlock(ctx context.Context, block *blockchain.ParsedBlockData, stats *blockchain.ServiceStats) error {
	s.mu.Lock()
	s.stats.BlocksProcessed++
	s.stats.LastBlockNumber = block.Block.Number
	eventHandlers := make([]EventHandler, len(s.eventHandlers))
	copy(eventHandlers, s.eventHandlers)
	s.mu.Unlock()
	
	// Create monitoring event
	event := &MonitoringEvent{
		Type:      "block",
		Block:     block,
		Timestamp: time.Now(),
		Metadata: map[string]interface{}{
			"txCount":        len(block.Block.Transactions),
			"nativeTransfers": len(block.NativeTransfers),
			"tokenTransfers":  len(block.TokenTransfers),
		},
	}
	
	// Call event handlers
	for _, handler := range eventHandlers {
		if err := handler(ctx, event); err != nil {
			s.logger.Error("Event handler error", "type", "block", "error", err)
		}
	}
	
	return nil
}

// handleTransaction processes transactions involving monitored addresses
func (s *Service) handleTransaction(ctx context.Context, tx *blockchain.Transaction, stats *blockchain.ServiceStats) error {
	s.mu.Lock()
	s.stats.TransactionsMonitored++
	eventHandlers := make([]EventHandler, len(s.eventHandlers))
	copy(eventHandlers, s.eventHandlers)
	alertHandlers := make([]AlertHandler, len(s.alertHandlers))
	copy(alertHandlers, s.alertHandlers)
	s.mu.Unlock()
	
	// Determine which address is involved
	var monitoredAddress common.Address
	var addressType string
	
	s.mu.RLock()
	for _, addr := range s.monitoredAddresses {
		if tx.From == addr {
			monitoredAddress = addr
			addressType = "from"
			break
		}
		if tx.To != nil && *tx.To == addr {
			monitoredAddress = addr
			addressType = "to"
			break
		}
		if tx.IsTokenTransfer {
			if tx.TokenFrom != nil && *tx.TokenFrom == addr {
				monitoredAddress = addr
				addressType = "token_from"
				break
			}
			if tx.TokenTo != nil && *tx.TokenTo == addr {
				monitoredAddress = addr
				addressType = "token_to"
				break
			}
		}
	}
	s.mu.RUnlock()
	
	if monitoredAddress == (common.Address{}) {
		return nil // No monitored address involved
	}
	
	// Create monitoring event
	event := &MonitoringEvent{
		Type:        "transaction",
		Address:     monitoredAddress,
		Transaction: tx,
		Timestamp:   time.Now(),
		Metadata: map[string]interface{}{
			"addressType":    addressType,
			"isTokenTransfer": tx.IsTokenTransfer,
			"successful":     tx.IsSuccessful(),
		},
	}
	
	// Call event handlers
	for _, handler := range eventHandlers {
		if err := handler(ctx, event); err != nil {
			s.logger.Error("Event handler error", "type", "transaction", "error", err)
		}
	}
	
	// Check if we should trigger an alert
	shouldAlert := s.shouldTriggerAlert(tx, monitoredAddress)
	if shouldAlert {
		alert := s.createAlert(tx, monitoredAddress, addressType)
		
		s.mu.Lock()
		s.stats.AlertsTriggered++
		s.mu.Unlock()
		
		// Call alert handlers
		for _, handler := range alertHandlers {
			if err := handler(ctx, alert); err != nil {
				s.logger.Error("Alert handler error", "error", err)
			}
		}
	}
	
	return nil
}

// shouldTriggerAlert determines if an alert should be triggered
func (s *Service) shouldTriggerAlert(tx *blockchain.Transaction, address common.Address) bool {
	// Check if transaction was successful
	if !tx.IsSuccessful() {
		return false
	}
	
	// Check value threshold for native transfers
	if !tx.IsTokenTransfer && tx.Value != nil {
		// Convert threshold from float (MATIC) to wei
		thresholdWei := new(big.Float).Mul(
			big.NewFloat(s.config.Monitor.AlertThreshold),
			big.NewFloat(1e18),
		)
		thresholdInt, _ := thresholdWei.Int(nil)
		
		return tx.Value.Cmp(thresholdInt) >= 0
	}
	
	// For token transfers, always alert for now
	// TODO: Add token-specific thresholds
	if tx.IsTokenTransfer {
		return true
	}
	
	return false
}

// createAlert creates an alert for a transaction
func (s *Service) createAlert(tx *blockchain.Transaction, address common.Address, addressType string) *Alert {
	alertType := "large_transaction"
	severity := "info"
	
	var message string
	if tx.IsTokenTransfer {
		message = fmt.Sprintf("Token transfer involving monitored address %s", address.Hex())
		if tx.TokenSymbol != "" {
			formatted := tx.TokenValueFormatted()
			message = fmt.Sprintf("%s %s transfer involving %s", 
				formatted.String(), tx.TokenSymbol, address.Hex())
		}
	} else {
		ethValue := tx.ValueInEther()
		message = fmt.Sprintf("%.6f MATIC transfer involving %s", ethValue, address.Hex())
		
		// Determine severity based on value
		if ethValue.Cmp(big.NewFloat(10000)) >= 0 {
			severity = "critical"
		} else if ethValue.Cmp(big.NewFloat(1000)) >= 0 {
			severity = "high"
		} else if ethValue.Cmp(big.NewFloat(100)) >= 0 {
			severity = "medium"
		}
	}
	
	return &Alert{
		Type:        alertType,
		Message:     message,
		Address:     address,
		Transaction: tx,
		Block:       tx.BlockNumber,
		Timestamp:   time.Now(),
		Severity:    severity,
		Metadata: map[string]interface{}{
			"addressType":     addressType,
			"transactionHash": tx.Hash.Hex(),
			"blockNumber":     tx.BlockNumber,
		},
	}
}

// GetTransactionHistory gets transaction history for a monitored address
func (s *Service) GetTransactionHistory(ctx context.Context, address common.Address, fromBlock, toBlock *big.Int) ([]*blockchain.Transaction, error) {
	return s.blockchainSvc.GetTransactionHistory(ctx, address, fromBlock, toBlock)
}

// GetBalance gets balance for an address
func (s *Service) GetBalance(ctx context.Context, address common.Address, tokenContract *common.Address) (*big.Int, error) {
	return s.blockchainSvc.GetBalance(ctx, address, tokenContract)
}

// GetAllBalances gets all balances for an address
func (s *Service) GetAllBalances(ctx context.Context, address common.Address) (map[string]*big.Int, error) {
	return s.blockchainSvc.GetAllBalances(ctx, address)
}