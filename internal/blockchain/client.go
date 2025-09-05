package blockchain

import (
	"context"
	"fmt"
	"math/big"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
)

// Config holds blockchain client configuration
type Config struct {
	InfuraURL           string
	InfuraProjectID     string
	InfuraProjectSecret string
	ChainID             int64
	BlockConfirmations  int
	RequestTimeout      time.Duration
	RetryAttempts       int
	RetryDelay          time.Duration
}

// Client is the main blockchain client with both HTTP and WebSocket support
type Client struct {
	*ethclient.Client  // HTTP client for synchronous operations
	config             *Config
	wsClient           *WebSocketClient
	parser             *Parser
	logger             Logger
	rateLimiter        *RateLimiter
	
	// State management
	mu                 sync.RWMutex
	isStarted          bool
	monitoredAddresses []common.Address
	tokenConfigs       []TokenConfig
}

// RateLimiter implements API call rate limiting
type RateLimiter struct {
	requests chan struct{}
	ticker   *time.Ticker
	stop     chan struct{}
}

// NewRateLimiter creates a new rate limiter
func NewRateLimiter(requestsPerSecond int) *RateLimiter {
	rl := &RateLimiter{
		requests: make(chan struct{}, requestsPerSecond),
		ticker:   time.NewTicker(time.Second / time.Duration(requestsPerSecond)),
		stop:     make(chan struct{}),
	}
	
	// Fill initial capacity
	for i := 0; i < requestsPerSecond; i++ {
		rl.requests <- struct{}{}
	}
	
	// Start refill goroutine
	go rl.refillLoop()
	
	return rl
}

// Wait waits for rate limit permission
func (rl *RateLimiter) Wait(ctx context.Context) error {
	select {
	case <-rl.requests:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Stop stops the rate limiter
func (rl *RateLimiter) Stop() {
	close(rl.stop)
	rl.ticker.Stop()
}

// refillLoop refills the rate limiter
func (rl *RateLimiter) refillLoop() {
	for {
		select {
		case <-rl.ticker.C:
			select {
			case rl.requests <- struct{}{}:
			default:
				// Channel is full, skip
			}
		case <-rl.stop:
			return
		}
	}
}

// NewClient creates a new blockchain client with both HTTP and WebSocket support
func NewClient(cfg *Config, logger Logger) (*Client, error) {
	// Create HTTP client
	url := cfg.InfuraURL
	if url == "" {
		url = fmt.Sprintf("https://polygon-mainnet.infura.io/v3/%s", cfg.InfuraProjectID)
	}
	
	httpClient, err := ethclient.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to blockchain: %w", err)
	}
	
	// Create parser
	parser, err := NewParser(httpClient)
	if err != nil {
		httpClient.Close()
		return nil, fmt.Errorf("failed to create parser: %w", err)
	}
	
	// Create WebSocket client
	wsClient, err := NewWebSocketClient(cfg, logger)
	if err != nil {
		httpClient.Close()
		return nil, fmt.Errorf("failed to create WebSocket client: %w", err)
	}
	
	// Create rate limiter (10 requests per second by default)
	rateLimiter := NewRateLimiter(10)
	
	// Add default token configurations
	tokenConfigs := DefaultTokens()
	for _, token := range tokenConfigs {
		parser.AddTokenConfig(token)
	}
	
	client := &Client{
		Client:       httpClient,
		config:       cfg,
		wsClient:     wsClient,
		parser:       parser,
		logger:       logger,
		rateLimiter:  rateLimiter,
		tokenConfigs: tokenConfigs,
	}
	
	return client, nil
}

// Start starts the blockchain monitoring
func (c *Client) Start(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	if c.isStarted {
		return nil
	}
	
	c.logger.Info("Starting blockchain client...")
	
	// Connect WebSocket
	if err := c.wsClient.Connect(ctx); err != nil {
		return fmt.Errorf("failed to connect WebSocket: %w", err)
	}
	
	// Subscribe to blocks
	if err := c.wsClient.SubscribeToBlocks(ctx); err != nil {
		return fmt.Errorf("failed to subscribe to blocks: %w", err)
	}
	
	c.isStarted = true
	c.logger.Info("Blockchain client started successfully")
	
	return nil
}

// Stop stops the blockchain monitoring
func (c *Client) Stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	if !c.isStarted {
		return
	}
	
	c.logger.Info("Stopping blockchain client...")
	
	// Disconnect WebSocket
	c.wsClient.Disconnect()
	
	// Stop rate limiter
	c.rateLimiter.Stop()
	
	// Close HTTP client
	c.Client.Close()
	
	c.isStarted = false
	c.logger.Info("Blockchain client stopped")
}

// SetMonitoredAddresses sets the addresses to monitor for transactions
func (c *Client) SetMonitoredAddresses(addresses []common.Address) {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	c.monitoredAddresses = addresses
	c.wsClient.SetMonitoredAddresses(addresses)
	
	c.logger.Info("Updated monitored addresses", "count", len(addresses))
}

// GetMonitoredAddresses returns the currently monitored addresses
func (c *Client) GetMonitoredAddresses() []common.Address {
	c.mu.RLock()
	defer c.mu.RUnlock()
	
	addresses := make([]common.Address, len(c.monitoredAddresses))
	copy(addresses, c.monitoredAddresses)
	return addresses
}

// AddBlockHandler adds a handler for new blocks
func (c *Client) AddBlockHandler(handler BlockHandler) {
	c.wsClient.AddBlockHandler(handler)
}

// AddTransactionHandler adds a handler for new transactions
func (c *Client) AddTransactionHandler(handler TransactionHandler) {
	c.wsClient.AddTransactionHandler(handler)
}

// AddTokenConfig adds a new token configuration
func (c *Client) AddTokenConfig(token TokenConfig) {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	c.tokenConfigs = append(c.tokenConfigs, token)
	c.parser.AddTokenConfig(token)
	
	c.logger.Info("Added token configuration", "symbol", token.Symbol, "address", token.Address.Hex())
}

// GetLatestBlockNumber returns the latest block number with rate limiting
func (c *Client) GetLatestBlockNumber(ctx context.Context) (*big.Int, error) {
	// Apply rate limiting
	if err := c.rateLimiter.Wait(ctx); err != nil {
		return nil, fmt.Errorf("rate limit wait failed: %w", err)
	}
	
	// Try WebSocket client first, fallback to HTTP
	if c.wsClient.IsConnected() {
		if blockNum, err := c.wsClient.GetLatestBlockNumber(ctx); err == nil {
			return blockNum, nil
		}
	}
	
	// Fallback to HTTP client
	ctx, cancel := context.WithTimeout(ctx, c.config.RequestTimeout)
	defer cancel()
	
	blockNum, err := c.BlockNumber(ctx)
	if err != nil {
		return nil, c.retryOperation(ctx, func() error {
			blockNum, err = c.BlockNumber(ctx)
			return err
		})
	}
	
	return big.NewInt(int64(blockNum)), nil
}

// GetBlockWithTransactions gets a block with parsed transaction data
func (c *Client) GetBlockWithTransactions(ctx context.Context, blockNumber *big.Int) (*ParsedBlockData, error) {
	// Apply rate limiting
	if err := c.rateLimiter.Wait(ctx); err != nil {
		return nil, fmt.Errorf("rate limit wait failed: %w", err)
	}
	
	c.mu.RLock()
	monitoredAddresses := make([]common.Address, len(c.monitoredAddresses))
	copy(monitoredAddresses, c.monitoredAddresses)
	c.mu.RUnlock()
	
	var blockData *ParsedBlockData
	var err error
	
	err = c.retryOperation(ctx, func() error {
		blockData, err = c.parser.ParseBlock(ctx, blockNumber, monitoredAddresses)
		return err
	})
	
	return blockData, err
}

// GetTransactionsByAddress gets transactions for a specific address
func (c *Client) GetTransactionsByAddress(ctx context.Context, address common.Address, fromBlock, toBlock *big.Int) ([]*Transaction, error) {
	var allTransactions []*Transaction
	
	// Iterate through blocks
	for blockNum := fromBlock.Uint64(); blockNum <= toBlock.Uint64(); blockNum++ {
		blockData, err := c.GetBlockWithTransactions(ctx, big.NewInt(int64(blockNum)))
		if err != nil {
			c.logger.Warn("Failed to get block", "block", blockNum, "error", err)
			continue
		}
		
		// Filter transactions for the specific address
		for _, tx := range blockData.Block.Transactions {
			if tx.From == address || (tx.To != nil && *tx.To == address) {
				allTransactions = append(allTransactions, tx)
			}
			
			// Check token transfers
			if tx.IsTokenTransfer {
				if (tx.TokenFrom != nil && *tx.TokenFrom == address) ||
				   (tx.TokenTo != nil && *tx.TokenTo == address) {
					allTransactions = append(allTransactions, tx)
				}
			}
		}
	}
	
	return allTransactions, nil
}

// GetBalance gets both native and token balances for an address
func (c *Client) GetBalance(ctx context.Context, address common.Address, tokenContract *common.Address) (*big.Int, error) {
	// Apply rate limiting
	if err := c.rateLimiter.Wait(ctx); err != nil {
		return nil, fmt.Errorf("rate limit wait failed: %w", err)
	}
	
	var balance *big.Int
	var err error
	
	err = c.retryOperation(ctx, func() error {
		if tokenContract != nil {
			// Get token balance
			balance, err = c.parser.GetTokenBalance(ctx, *tokenContract, address)
		} else {
			// Get native balance
			balance, err = c.parser.GetNativeBalance(ctx, address)
		}
		return err
	})
	
	return balance, err
}

// GetConnectionStats returns connection statistics
func (c *Client) GetConnectionStats() WebSocketStats {
	return c.wsClient.GetStats()
}

// IsHealthy returns true if the client is healthy and connected
func (c *Client) IsHealthy() bool {
	stats := c.wsClient.GetStats()
	return c.wsClient.IsConnected() && stats.IsHealthy
}

// retryOperation retries an operation with exponential backoff
func (c *Client) retryOperation(ctx context.Context, operation func() error) error {
	var lastErr error
	
	for i := 0; i < c.config.RetryAttempts; i++ {
		if err := operation(); err != nil {
			lastErr = err
			
			if i < c.config.RetryAttempts-1 {
				// Calculate exponential backoff delay
				delay := c.config.RetryDelay * time.Duration(1<<uint(i))
				if delay > 30*time.Second {
					delay = 30 * time.Second
				}
				
				c.logger.Debug("Operation failed, retrying...", 
					"attempt", i+1, 
					"delay", delay, 
					"error", err)
				
				select {
				case <-time.After(delay):
					continue
				case <-ctx.Done():
					return ctx.Err()
				}
			}
		} else {
			return nil
		}
	}
	
	return fmt.Errorf("operation failed after %d attempts: %w", c.config.RetryAttempts, lastErr)
}