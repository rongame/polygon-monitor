package blockchain

import (
	"context"
	"fmt"
	"math/big"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"polygon-address-monitor/internal/config"
)

// Service provides high-level blockchain operations
type Service struct {
	client     *Client
	config     *config.Config
	logger     Logger
	
	// Event handlers
	mu                  sync.RWMutex
	blockHandlers       []BlockEventHandler
	transactionHandlers []TransactionEventHandler
	
	// Statistics
	stats ServiceStats
}

// ServiceStats tracks service statistics
type ServiceStats struct {
	StartedAt             time.Time          `json:"startedAt"`
	BlocksProcessed       uint64            `json:"blocksProcessed"`
	TransactionsProcessed uint64            `json:"transactionsProcessed"`
	NativeTransfers       uint64            `json:"nativeTransfers"`
	TokenTransfers        uint64            `json:"tokenTransfers"`
	ErrorCount            uint64            `json:"errorCount"`
	LastProcessedBlock    uint64            `json:"lastProcessedBlock"`
	ConnectionStats       WebSocketStats    `json:"connectionStats"`
	MonitoredAddresses    int              `json:"monitoredAddresses"`
}

// BlockEventHandler handles block events with additional context
type BlockEventHandler func(ctx context.Context, block *ParsedBlockData, stats *ServiceStats) error

// TransactionEventHandler handles transaction events with additional context  
type TransactionEventHandler func(ctx context.Context, tx *Transaction, stats *ServiceStats) error

// NewService creates a new blockchain service
func NewService(cfg *config.Config) (*Service, error) {
	// Create blockchain config
	blockchainConfig := &Config{
		InfuraURL:           cfg.GetInfuraURL(),
		InfuraProjectID:     cfg.Blockchain.InfuraProjectID,
		InfuraProjectSecret: cfg.Blockchain.InfuraProjectSecret,
		ChainID:             cfg.Blockchain.ChainID,
		BlockConfirmations:  cfg.Blockchain.BlockConfirmations,
		RequestTimeout:      cfg.Blockchain.RequestTimeout,
		RetryAttempts:       cfg.Blockchain.RetryAttempts,
		RetryDelay:          cfg.Blockchain.RetryDelay,
	}
	
	// Create logger
	logger := NewLoggerAdapter()
	
	// Create client
	client, err := NewClient(blockchainConfig, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create blockchain client: %w", err)
	}
	
	service := &Service{
		client: client,
		config: cfg,
		logger: logger,
		stats: ServiceStats{
			StartedAt: time.Now(),
		},
	}
	
	// Register event handlers
	client.AddBlockHandler(service.handleBlock)
	client.AddTransactionHandler(service.handleTransaction)
	
	return service, nil
}

// Start starts the blockchain service
func (s *Service) Start(ctx context.Context) error {
	s.logger.Info("Starting blockchain service...")
	
	// Start the client
	if err := s.client.Start(ctx); err != nil {
		return fmt.Errorf("failed to start blockchain client: %w", err)
	}
	
	s.stats.StartedAt = time.Now()
	s.logger.Info("Blockchain service started successfully")
	
	return nil
}

// Stop stops the blockchain service
func (s *Service) Stop() {
	s.logger.Info("Stopping blockchain service...")
	s.client.Stop()
	s.logger.Info("Blockchain service stopped")
}

// SetMonitoredAddresses sets addresses to monitor
func (s *Service) SetMonitoredAddresses(addresses []common.Address) {
	s.client.SetMonitoredAddresses(addresses)
	s.mu.Lock()
	s.stats.MonitoredAddresses = len(addresses)
	s.mu.Unlock()
	
	s.logger.Info("Updated monitored addresses", "count", len(addresses))
}

// AddBlockEventHandler adds a block event handler
func (s *Service) AddBlockEventHandler(handler BlockEventHandler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.blockHandlers = append(s.blockHandlers, handler)
}

// AddTransactionEventHandler adds a transaction event handler
func (s *Service) AddTransactionEventHandler(handler TransactionEventHandler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.transactionHandlers = append(s.transactionHandlers, handler)
}

// GetStats returns service statistics
func (s *Service) GetStats() ServiceStats {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	stats := s.stats
	stats.ConnectionStats = s.client.GetConnectionStats()
	return stats
}

// IsHealthy returns true if the service is healthy
func (s *Service) IsHealthy() bool {
	return s.client.IsHealthy()
}

// GetLatestBlockNumber returns the latest block number
func (s *Service) GetLatestBlockNumber(ctx context.Context) (*big.Int, error) {
	return s.client.GetLatestBlockNumber(ctx)
}

// GetBlockWithTransactions gets a block with transactions
func (s *Service) GetBlockWithTransactions(ctx context.Context, blockNumber *big.Int) (*ParsedBlockData, error) {
	return s.client.GetBlockWithTransactions(ctx, blockNumber)
}

// GetTransactionHistory gets transaction history for an address
func (s *Service) GetTransactionHistory(ctx context.Context, address common.Address, fromBlock, toBlock *big.Int) ([]*Transaction, error) {
	return s.client.GetTransactionsByAddress(ctx, address, fromBlock, toBlock)
}

// GetBalance gets native or token balance
func (s *Service) GetBalance(ctx context.Context, address common.Address, tokenContract *common.Address) (*big.Int, error) {
	return s.client.GetBalance(ctx, address, tokenContract)
}

// GetAllBalances gets all balances (native + tokens) for an address
func (s *Service) GetAllBalances(ctx context.Context, address common.Address) (map[string]*big.Int, error) {
	balances := make(map[string]*big.Int)
	
	// Get native balance
	nativeBalance, err := s.client.GetBalance(ctx, address, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get native balance: %w", err)
	}
	balances["MATIC"] = nativeBalance
	
	// Get token balances for known tokens
	tokenConfigs := DefaultTokens()
	for _, token := range tokenConfigs {
		tokenBalance, err := s.client.GetBalance(ctx, address, &token.Address)
		if err != nil {
			s.logger.Warn("Failed to get token balance", 
				"token", token.Symbol, 
				"address", address.Hex(), 
				"error", err)
			continue
		}
		balances[token.Symbol] = tokenBalance
	}
	
	return balances, nil
}

// AddTokenConfig adds a new token configuration
func (s *Service) AddTokenConfig(token TokenConfig) {
	s.client.AddTokenConfig(token)
}

// handleBlock processes new blocks
func (s *Service) handleBlock(ctx context.Context, block *ParsedBlockData) error {
	// Update statistics
	s.mu.Lock()
	s.stats.BlocksProcessed++
	s.stats.LastProcessedBlock = block.Block.Number
	s.stats.NativeTransfers += uint64(len(block.NativeTransfers))
	s.stats.TokenTransfers += uint64(len(block.TokenTransfers))
	handlers := make([]BlockEventHandler, len(s.blockHandlers))
	copy(handlers, s.blockHandlers)
	stats := s.stats
	s.mu.Unlock()
	
	// Call registered handlers
	for _, handler := range handlers {
		if err := handler(ctx, block, &stats); err != nil {
			s.mu.Lock()
			s.stats.ErrorCount++
			s.mu.Unlock()
			
			s.logger.Error("Block handler error", 
				"block", block.Block.Number, 
				"error", err)
		}
	}
	
	s.logger.Debug("Processed block", 
		"number", block.Block.Number,
		"hash", block.Block.Hash.Hex(),
		"transactions", len(block.Block.Transactions),
		"nativeTransfers", len(block.NativeTransfers),
		"tokenTransfers", len(block.TokenTransfers))
	
	return nil
}

// handleTransaction processes new transactions
func (s *Service) handleTransaction(ctx context.Context, tx *Transaction) error {
	// Update statistics
	s.mu.Lock()
	s.stats.TransactionsProcessed++
	handlers := make([]TransactionEventHandler, len(s.transactionHandlers))
	copy(handlers, s.transactionHandlers)
	stats := s.stats
	s.mu.Unlock()
	
	// Call registered handlers
	for _, handler := range handlers {
		if err := handler(ctx, tx, &stats); err != nil {
			s.mu.Lock()
			s.stats.ErrorCount++
			s.mu.Unlock()
			
			s.logger.Error("Transaction handler error", 
				"txHash", tx.Hash.Hex(), 
				"error", err)
		}
	}
	
	s.logger.Debug("Processed transaction", 
		"hash", tx.Hash.Hex(),
		"from", tx.From.Hex(),
		"to", func() string {
			if tx.To != nil {
				return tx.To.Hex()
			}
			return "nil"
		}(),
		"value", tx.Value.String(),
		"isToken", tx.IsTokenTransfer)
	
	return nil
}

// ScanHistoricalBlocks scans historical blocks for transactions
func (s *Service) ScanHistoricalBlocks(ctx context.Context, fromBlock, toBlock *big.Int) error {
	s.logger.Info("Starting historical block scan", 
		"fromBlock", fromBlock, 
		"toBlock", toBlock)
	
	for blockNum := fromBlock.Uint64(); blockNum <= toBlock.Uint64(); blockNum++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		
		blockData, err := s.client.GetBlockWithTransactions(ctx, big.NewInt(int64(blockNum)))
		if err != nil {
			s.logger.Error("Failed to process historical block", 
				"block", blockNum, 
				"error", err)
			continue
		}
		
		// Process the block through normal handlers
		if err := s.handleBlock(ctx, blockData); err != nil {
			s.logger.Error("Failed to handle historical block", 
				"block", blockNum, 
				"error", err)
		}
		
		// Process transactions
		for _, tx := range blockData.Block.Transactions {
			if err := s.handleTransaction(ctx, tx); err != nil {
				s.logger.Error("Failed to handle historical transaction", 
					"txHash", tx.Hash.Hex(), 
					"error", err)
			}
		}
		
		// Rate limiting - don't overwhelm the API
		if blockNum%100 == 0 {
			s.logger.Info("Historical scan progress", "processed", blockNum, "target", toBlock)
			time.Sleep(100 * time.Millisecond)
		}
	}
	
	s.logger.Info("Completed historical block scan", 
		"fromBlock", fromBlock, 
		"toBlock", toBlock)
	
	return nil
}