package blockchain

import (
	"context"
	"fmt"
	"math/big"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/rpc"
)

// WebSocketClient provides WebSocket connectivity with auto-reconnection
type WebSocketClient struct {
	config          *Config
	httpClient      *ethclient.Client  // Fallback HTTP client
	wsClient        *ethclient.Client  // WebSocket client
	rpcClient       *rpc.Client        // Raw RPC client for WebSocket
	parser          *Parser
	logger          Logger
	
	// Connection management
	mu              sync.RWMutex
	isConnected     bool
	reconnectTicker *time.Ticker
	stopCh          chan struct{}
	wg              sync.WaitGroup
	
	// Subscriptions
	blockHeadersSub ethereum.Subscription
	blockHeadersCh  chan *types.Header
	
	// Monitoring
	monitoredAddresses []common.Address
	blockHandlers      []BlockHandler
	txHandlers         []TransactionHandler
	
	// Connection stats
	stats WebSocketStats
}

// WebSocketStats tracks connection statistics
type WebSocketStats struct {
	ConnectedAt        time.Time `json:"connectedAt"`
	ReconnectCount     int       `json:"reconnectCount"`
	LastReconnectAt    time.Time `json:"lastReconnectAt"`
	BlocksProcessed    uint64    `json:"blocksProcessed"`
	TransactionsProcessed uint64 `json:"transactionsProcessed"`
	LastBlockNumber    uint64    `json:"lastBlockNumber"`
	LastBlockTime      time.Time `json:"lastBlockTime"`
	IsHealthy          bool      `json:"isHealthy"`
}

// BlockHandler defines a function to handle new blocks
type BlockHandler func(ctx context.Context, block *ParsedBlockData) error

// TransactionHandler defines a function to handle new transactions
type TransactionHandler func(ctx context.Context, tx *Transaction) error

// Logger interface for WebSocket client logging
type Logger interface {
	Info(msg string, fields ...interface{})
	Warn(msg string, fields ...interface{})
	Error(msg string, fields ...interface{})
	Debug(msg string, fields ...interface{})
}

// NewWebSocketClient creates a new WebSocket client
func NewWebSocketClient(config *Config, logger Logger) (*WebSocketClient, error) {
	// Create HTTP client as fallback
	httpURL := config.InfuraURL
	if httpURL == "" {
		httpURL = fmt.Sprintf("https://polygon-mainnet.infura.io/v3/%s", config.InfuraProjectID)
	}
	
	httpClient, err := ethclient.Dial(httpURL)
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP client: %w", err)
	}
	
	// Create parser
	parser, err := NewParser(httpClient)
	if err != nil {
		return nil, fmt.Errorf("failed to create parser: %w", err)
	}
	
	client := &WebSocketClient{
		config:          config,
		httpClient:      httpClient,
		parser:          parser,
		logger:          logger,
		stopCh:          make(chan struct{}),
		blockHeadersCh:  make(chan *types.Header, 100),
		blockHandlers:   make([]BlockHandler, 0),
		txHandlers:      make([]TransactionHandler, 0),
	}
	
	return client, nil
}

// Connect establishes WebSocket connection
func (c *WebSocketClient) Connect(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	if c.isConnected {
		return nil
	}
	
	// Get WebSocket URL
	wsURL := c.getWebSocketURL()
	
	// Create WebSocket connection
	rpcClient, err := rpc.DialContext(ctx, wsURL)
	if err != nil {
		return fmt.Errorf("failed to connect to WebSocket: %w", err)
	}
	
	// Create eth client
	wsClient := ethclient.NewClient(rpcClient)
	
	// Test connection
	if _, err := wsClient.ChainID(ctx); err != nil {
		rpcClient.Close()
		return fmt.Errorf("failed to verify connection: %w", err)
	}
	
	c.rpcClient = rpcClient
	c.wsClient = wsClient
	c.isConnected = true
	c.stats.ConnectedAt = time.Now()
	c.stats.IsHealthy = true
	
	c.logger.Info("WebSocket connection established", "url", wsURL)
	
	// Start monitoring goroutines
	c.startMonitoring()
	
	return nil
}

// Disconnect closes WebSocket connection
func (c *WebSocketClient) Disconnect() {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	if !c.isConnected {
		return
	}
	
	// Signal stop
	close(c.stopCh)
	c.stopCh = make(chan struct{})
	
	// Unsubscribe from events
	if c.blockHeadersSub != nil {
		c.blockHeadersSub.Unsubscribe()
		c.blockHeadersSub = nil
	}
	
	// Close connections
	if c.wsClient != nil {
		c.wsClient.Close()
	}
	if c.rpcClient != nil {
		c.rpcClient.Close()
	}
	
	// Stop reconnect ticker
	if c.reconnectTicker != nil {
		c.reconnectTicker.Stop()
		c.reconnectTicker = nil
	}
	
	c.isConnected = false
	c.stats.IsHealthy = false
	
	// Wait for goroutines to finish
	c.wg.Wait()
	
	c.logger.Info("WebSocket connection disconnected")
}

// SubscribeToBlocks subscribes to new block headers
func (c *WebSocketClient) SubscribeToBlocks(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	if !c.isConnected {
		return fmt.Errorf("not connected to WebSocket")
	}
	
	if c.blockHeadersSub != nil {
		return nil // Already subscribed
	}
	
	// Subscribe to new block headers
	sub, err := c.wsClient.SubscribeNewHead(ctx, c.blockHeadersCh)
	if err != nil {
		return fmt.Errorf("failed to subscribe to new heads: %w", err)
	}
	
	c.blockHeadersSub = sub
	c.logger.Info("Subscribed to new block headers")
	
	// Start block processing goroutine
	c.wg.Add(1)
	go c.processBlocks()
	
	return nil
}

// AddBlockHandler adds a handler for new blocks
func (c *WebSocketClient) AddBlockHandler(handler BlockHandler) {
	c.blockHandlers = append(c.blockHandlers, handler)
}

// AddTransactionHandler adds a handler for new transactions
func (c *WebSocketClient) AddTransactionHandler(handler TransactionHandler) {
	c.txHandlers = append(c.txHandlers, handler)
}

// SetMonitoredAddresses sets the addresses to monitor
func (c *WebSocketClient) SetMonitoredAddresses(addresses []common.Address) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.monitoredAddresses = addresses
}

// GetStats returns connection statistics
func (c *WebSocketClient) GetStats() WebSocketStats {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.stats
}

// IsConnected returns current connection status
func (c *WebSocketClient) IsConnected() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.isConnected
}

// GetLatestBlockNumber returns the latest block number using HTTP fallback if needed
func (c *WebSocketClient) GetLatestBlockNumber(ctx context.Context) (*big.Int, error) {
	client := c.getActiveClient()
	if client == nil {
		return nil, fmt.Errorf("no active client available")
	}
	
	blockNum, err := client.BlockNumber(ctx)
	if err != nil {
		// Try HTTP fallback
		if c.httpClient != nil {
			blockNum, err = c.httpClient.BlockNumber(ctx)
		}
		if err != nil {
			return nil, fmt.Errorf("failed to get block number: %w", err)
		}
	}
	
	return big.NewInt(int64(blockNum)), nil
}

// getWebSocketURL constructs the WebSocket URL
func (c *WebSocketClient) getWebSocketURL() string {
	if c.config.InfuraProjectID != "" {
		return fmt.Sprintf("wss://polygon-mainnet.infura.io/ws/v3/%s", c.config.InfuraProjectID)
	}
	
	// Convert HTTP URL to WebSocket URL
	httpURL := c.config.InfuraURL
	if httpURL == "" {
		return ""
	}
	
	// Simple conversion from https to wss
	if len(httpURL) > 8 && httpURL[:8] == "https://" {
		return "wss://" + httpURL[8:]
	} else if len(httpURL) > 7 && httpURL[:7] == "http://" {
		return "ws://" + httpURL[7:]
	}
	
	return httpURL
}

// getActiveClient returns the active client (WebSocket preferred, HTTP fallback)
func (c *WebSocketClient) getActiveClient() *ethclient.Client {
	c.mu.RLock()
	defer c.mu.RUnlock()
	
	if c.isConnected && c.wsClient != nil {
		return c.wsClient
	}
	return c.httpClient
}

// startMonitoring starts connection monitoring goroutines
func (c *WebSocketClient) startMonitoring() {
	// Health check goroutine
	c.wg.Add(1)
	go c.healthCheckLoop()
	
	// Start reconnection ticker
	c.reconnectTicker = time.NewTicker(30 * time.Second)
	c.wg.Add(1)
	go c.reconnectLoop()
}

// healthCheckLoop periodically checks connection health
func (c *WebSocketClient) healthCheckLoop() {
	defer c.wg.Done()
	
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	
	for {
		select {
		case <-ticker.C:
			c.checkHealth()
		case <-c.stopCh:
			return
		}
	}
}

// reconnectLoop handles automatic reconnection
func (c *WebSocketClient) reconnectLoop() {
	defer c.wg.Done()
	
	for {
		select {
		case <-c.reconnectTicker.C:
			c.mu.RLock()
			needsReconnect := !c.isConnected || !c.stats.IsHealthy
			c.mu.RUnlock()
			
			if needsReconnect {
				c.attemptReconnection()
			}
		case <-c.stopCh:
			return
		}
	}
}

// checkHealth performs health check
func (c *WebSocketClient) checkHealth() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	
	client := c.getActiveClient()
	if client == nil {
		c.mu.Lock()
		c.stats.IsHealthy = false
		c.mu.Unlock()
		return
	}
	
	// Try to get latest block number
	_, err := client.BlockNumber(ctx)
	
	c.mu.Lock()
	c.stats.IsHealthy = err == nil
	c.mu.Unlock()
	
	if err != nil {
		c.logger.Warn("Health check failed", "error", err)
	}
}

// attemptReconnection attempts to reconnect with exponential backoff
func (c *WebSocketClient) attemptReconnection() {
	c.logger.Info("Attempting to reconnect WebSocket...")
	
	// Disconnect first
	c.mu.Lock()
	wasConnected := c.isConnected
	if wasConnected {
		if c.blockHeadersSub != nil {
			c.blockHeadersSub.Unsubscribe()
			c.blockHeadersSub = nil
		}
		if c.wsClient != nil {
			c.wsClient.Close()
		}
		if c.rpcClient != nil {
			c.rpcClient.Close()
		}
		c.isConnected = false
	}
	c.mu.Unlock()
	
	// Exponential backoff
	maxRetries := 5
	baseDelay := 1 * time.Second
	
	for i := 0; i < maxRetries; i++ {
		delay := time.Duration(1<<uint(i)) * baseDelay
		if delay > 30*time.Second {
			delay = 30 * time.Second
		}
		
		time.Sleep(delay)
		
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := c.Connect(ctx)
		cancel()
		
		if err == nil {
			c.mu.Lock()
			c.stats.ReconnectCount++
			c.stats.LastReconnectAt = time.Now()
			c.mu.Unlock()
			
			c.logger.Info("WebSocket reconnected successfully", "attempt", i+1)
			
			// Re-subscribe to blocks
			if err := c.SubscribeToBlocks(context.Background()); err != nil {
				c.logger.Error("Failed to re-subscribe to blocks", "error", err)
			}
			
			return
		}
		
		c.logger.Warn("Reconnection attempt failed", "attempt", i+1, "error", err)
	}
	
	c.logger.Error("Failed to reconnect after maximum attempts", "max_retries", maxRetries)
}

// processBlocks processes incoming block headers
func (c *WebSocketClient) processBlocks() {
	defer c.wg.Done()
	
	for {
		select {
		case header := <-c.blockHeadersCh:
			if header != nil {
				c.handleNewBlock(header)
			}
		case err := <-c.blockHeadersSub.Err():
			c.logger.Error("Block subscription error", "error", err)
			c.mu.Lock()
			c.stats.IsHealthy = false
			c.isConnected = false
			c.mu.Unlock()
			return
		case <-c.stopCh:
			return
		}
	}
}

// handleNewBlock processes a new block header
func (c *WebSocketClient) handleNewBlock(header *types.Header) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	
	c.mu.Lock()
	c.stats.BlocksProcessed++
	c.stats.LastBlockNumber = header.Number.Uint64()
	c.stats.LastBlockTime = time.Unix(int64(header.Time), 0)
	monitoredAddresses := make([]common.Address, len(c.monitoredAddresses))
	copy(monitoredAddresses, c.monitoredAddresses)
	c.mu.Unlock()
	
	// Parse block data
	blockData, err := c.parser.ParseBlock(ctx, header.Number, monitoredAddresses)
	if err != nil {
		c.logger.Error("Failed to parse block", "block", header.Number, "error", err)
		return
	}
	
	c.logger.Debug("Parsed new block", 
		"number", header.Number, 
		"hash", header.Hash().Hex(),
		"txCount", len(blockData.Block.Transactions),
		"nativeTransfers", len(blockData.NativeTransfers),
		"tokenTransfers", len(blockData.TokenTransfers))
	
	// Update transaction count
	c.mu.Lock()
	c.stats.TransactionsProcessed += uint64(len(blockData.Block.Transactions))
	c.mu.Unlock()
	
	// Call block handlers
	for _, handler := range c.blockHandlers {
		if err := handler(ctx, blockData); err != nil {
			c.logger.Error("Block handler error", "error", err)
		}
	}
	
	// Call transaction handlers
	for _, tx := range blockData.Block.Transactions {
		for _, handler := range c.txHandlers {
			if err := handler(ctx, tx); err != nil {
				c.logger.Error("Transaction handler error", "error", err)
			}
		}
	}
}