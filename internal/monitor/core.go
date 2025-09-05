package monitor

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"polygon-address-monitor/internal/blockchain"
	"polygon-address-monitor/internal/config"
	"polygon-address-monitor/internal/database"
	"polygon-address-monitor/internal/telegram"
	"polygon-address-monitor/pkg/logger"
)

// CoreService provides the main monitoring orchestration
type CoreService struct {
	config          *config.Config
	logger          *logger.Logger
	
	// Service dependencies
	blockchainSvc   *blockchain.Service
	dbSvc           *database.Service
	telegramSvc     *telegram.NotificationService
	
	// Core state
	mu              sync.RWMutex
	running         bool
	ctx             context.Context
	cancel          context.CancelFunc
	
	// Address management
	addressCache    map[common.Address]bool
	addressRefresh  time.Time
	addressWorkers  int
	
	// Processing pools
	txWorkerPool    *TransactionWorkerPool
	eventWorkerPool *EventWorkerPool
	
	// Statistics
	stats           *CoreStats
	
	// Handlers
	alertHandlers   []AlertHandler
	eventHandlers   []EventHandler
}

// CoreStats tracks comprehensive monitoring statistics
type CoreStats struct {
	StartedAt               time.Time `json:"startedAt"`
	LastAddressRefresh      time.Time `json:"lastAddressRefresh"`
	TotalAddressesLoaded    int       `json:"totalAddressesLoaded"`
	ActiveWorkers           int       `json:"activeWorkers"`
	TransactionsProcessed   uint64    `json:"transactionsProcessed"`
	TransactionsMatched     uint64    `json:"transactionsMatched"`
	NotificationsSent       uint64    `json:"notificationsSent"`
	NotificationsFailed     uint64    `json:"notificationsFailed"`
	BlocksProcessed         uint64    `json:"blocksProcessed"`
	LastBlockNumber         uint64    `json:"lastBlockNumber"`
	ProcessingLatency       time.Duration `json:"processingLatency"`
	ErrorCount              uint64    `json:"errorCount"`
}

// TransactionWorkerPool manages concurrent transaction processing
type TransactionWorkerPool struct {
	core          *CoreService
	workerCount   int
	txChannel     chan *TransactionJob
	workers       []*TransactionWorker
	ctx           context.Context
	cancel        context.CancelFunc
	logger        *logger.Logger
	stats         *WorkerPoolStats
}

// TransactionJob represents a transaction to be processed
type TransactionJob struct {
	Transaction     *blockchain.Transaction
	MatchedAddress  common.Address
	AddressType     string
	Timestamp       time.Time
}

// TransactionWorker processes individual transactions
type TransactionWorker struct {
	id          int
	core        *CoreService
	jobChannel  <-chan *TransactionJob
	logger      *logger.Logger
	processed   uint64
}

// EventWorkerPool manages concurrent event processing
type EventWorkerPool struct {
	core          *CoreService
	workerCount   int
	eventChannel  chan *EventJob
	workers       []*EventWorker
	ctx           context.Context
	cancel        context.CancelFunc
	logger        *logger.Logger
}

// EventJob represents a monitoring event to be processed
type EventJob struct {
	Event     *MonitoringEvent
	Timestamp time.Time
}

// EventWorker processes monitoring events
type EventWorker struct {
	id          int
	core        *CoreService
	jobChannel  <-chan *EventJob
	logger      *logger.Logger
	processed   uint64
}

// WorkerPoolStats tracks worker pool performance
type WorkerPoolStats struct {
	ActiveWorkers    int       `json:"activeWorkers"`
	QueuedJobs       int       `json:"queuedJobs"`
	ProcessedJobs    uint64    `json:"processedJobs"`
	AverageLatency   time.Duration `json:"averageLatency"`
	LastUpdate       time.Time `json:"lastUpdate"`
}

// NewCoreService creates a new core monitoring service
func NewCoreService(cfg *config.Config, log *logger.Logger) (*CoreService, error) {
	// Initialize blockchain service
	blockchainSvc, err := blockchain.NewService(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create blockchain service: %w", err)
	}
	
	// Initialize database service
	dbSvc, err := database.NewService(cfg, log)
	if err != nil {
		return nil, fmt.Errorf("failed to create database service: %w", err)
	}
	
	// Initialize Telegram service (if enabled)
	var telegramSvc *telegram.NotificationService
	if cfg.Telegram.Enabled {
		telegramSvc, err = telegram.NewNotificationService(&cfg.Telegram, log)
		if err != nil {
			log.Warn("Failed to create Telegram service, notifications will be disabled", "error", err)
		}
	}
	
	core := &CoreService{
		config:        cfg,
		logger:        log,
		blockchainSvc: blockchainSvc,
		dbSvc:         dbSvc,
		telegramSvc:   telegramSvc,
		addressCache:  make(map[common.Address]bool),
		addressWorkers: cfg.Monitor.WorkerCount,
		stats: &CoreStats{
			StartedAt: time.Now(),
		},
		alertHandlers: make([]AlertHandler, 0),
		eventHandlers: make([]EventHandler, 0),
	}
	
	// Create worker pools
	core.txWorkerPool = NewTransactionWorkerPool(cfg.Monitor.WorkerCount, core, log)
	core.eventWorkerPool = NewEventWorkerPool(cfg.Monitor.WorkerCount/2, core, log)
	
	// Register blockchain event handlers
	blockchainSvc.AddBlockEventHandler(core.handleBlockEvent)
	blockchainSvc.AddTransactionEventHandler(core.handleTransactionEvent)
	
	return core, nil
}

// Start starts the core monitoring service
func (c *CoreService) Start(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	if c.running {
		return fmt.Errorf("core service is already running")
	}
	
	c.ctx, c.cancel = context.WithCancel(ctx)
	c.running = true
	
	c.logger.Info("Starting core monitoring service",
		"workers", c.addressWorkers,
		"telegram_enabled", c.telegramSvc != nil)
	
	// Start Telegram service if available
	if c.telegramSvc != nil {
		if err := c.telegramSvc.Start(c.ctx); err != nil {
			c.logger.Warn("Failed to start Telegram service", "error", err)
		}
	}
	
	// Start worker pools
	if err := c.txWorkerPool.Start(c.ctx); err != nil {
		return fmt.Errorf("failed to start transaction worker pool: %w", err)
	}
	
	if err := c.eventWorkerPool.Start(c.ctx); err != nil {
		return fmt.Errorf("failed to start event worker pool: %w", err)
	}
	
	// Load initial addresses from database
	if err := c.refreshAddresses(c.ctx); err != nil {
		c.logger.Warn("Failed to load initial addresses", "error", err)
	}
	
	// Start blockchain monitoring
	if err := c.blockchainSvc.Start(c.ctx); err != nil {
		return fmt.Errorf("failed to start blockchain service: %w", err)
	}
	
	// Start periodic address refresh
	go c.periodicAddressRefresh()
	
	// Start statistics reporting
	go c.periodicStatsReport()
	
	c.stats.StartedAt = time.Now()
	c.logger.Info("Core monitoring service started successfully",
		"monitored_addresses", len(c.addressCache))
	
	return nil
}

// Stop stops the core monitoring service
func (c *CoreService) Stop() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	if !c.running {
		return nil
	}
	
	c.logger.Info("Stopping core monitoring service...")
	
	c.running = false
	
	// Stop blockchain service
	c.blockchainSvc.Stop()
	
	// Stop worker pools
	c.txWorkerPool.Stop()
	c.eventWorkerPool.Stop()
	
	// Stop Telegram service
	if c.telegramSvc != nil {
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := c.telegramSvc.Stop(stopCtx); err != nil {
			c.logger.Warn("Error stopping Telegram service", "error", err)
		}
	}
	
	// Close database service
	if err := c.dbSvc.Close(); err != nil {
		c.logger.Warn("Error closing database service", "error", err)
	}
	
	// Cancel context
	if c.cancel != nil {
		c.cancel()
	}
	
	c.logger.Info("Core monitoring service stopped")
	return nil
}

// refreshAddresses loads addresses from the database and updates the monitoring list
func (c *CoreService) refreshAddresses(ctx context.Context) error {
	start := time.Now()
	
	addresses, err := c.dbSvc.GetPolygonAddresses(ctx)
	if err != nil {
		c.mu.Lock()
		c.stats.ErrorCount++
		c.mu.Unlock()
		return fmt.Errorf("failed to load addresses from database: %w", err)
	}
	
	// Convert string addresses to common.Address and build cache
	commonAddresses := make([]common.Address, 0, len(addresses))
	newCache := make(map[common.Address]bool)
	
	for _, addr := range addresses {
		if common.IsHexAddress(addr) {
			commonAddr := common.HexToAddress(addr)
			commonAddresses = append(commonAddresses, commonAddr)
			newCache[commonAddr] = true
		} else {
			c.logger.Warn("Invalid address format in database", "address", addr)
		}
	}
	
	// Update cache and blockchain service
	c.mu.Lock()
	c.addressCache = newCache
	c.stats.TotalAddressesLoaded = len(commonAddresses)
	c.stats.LastAddressRefresh = time.Now()
	c.addressRefresh = time.Now()
	c.mu.Unlock()
	
	// Update blockchain service with new address list
	c.blockchainSvc.SetMonitoredAddresses(commonAddresses)
	
	c.logger.Info("Address list refreshed",
		"count", len(commonAddresses),
		"duration", time.Since(start))
	
	return nil
}

// periodicAddressRefresh periodically refreshes the address list from database
func (c *CoreService) periodicAddressRefresh() {
	// Refresh addresses every 5 minutes by default
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-ticker.C:
			if err := c.refreshAddresses(c.ctx); err != nil {
				c.logger.Error("Failed to refresh addresses", "error", err)
			}
		}
	}
}

// periodicStatsReport periodically reports monitoring statistics
func (c *CoreService) periodicStatsReport() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-ticker.C:
			stats := c.GetStats()
			c.logger.Info("Monitoring statistics",
				"addresses_loaded", stats.TotalAddressesLoaded,
				"transactions_processed", stats.TransactionsProcessed,
				"transactions_matched", stats.TransactionsMatched,
				"blocks_processed", stats.BlocksProcessed,
				"last_block", stats.LastBlockNumber,
				"notifications_sent", stats.NotificationsSent,
				"active_workers", stats.ActiveWorkers,
				"processing_latency", stats.ProcessingLatency.String())
		}
	}
}

// handleBlockEvent processes new block events
func (c *CoreService) handleBlockEvent(ctx context.Context, block *blockchain.ParsedBlockData, stats *blockchain.ServiceStats) error {
	start := time.Now()
	
	c.mu.Lock()
	c.stats.BlocksProcessed++
	c.stats.LastBlockNumber = block.Block.Number
	c.mu.Unlock()
	
	// Create monitoring event
	event := &MonitoringEvent{
		Type:      "block",
		Block:     block,
		Timestamp: time.Now(),
		Metadata: map[string]interface{}{
			"txCount":         len(block.Block.Transactions),
			"nativeTransfers": len(block.NativeTransfers),
			"tokenTransfers":  len(block.TokenTransfers),
			"gasUsed":         block.Block.GasUsed,
		},
	}
	
	// Queue event for processing
	c.eventWorkerPool.QueueEvent(event)
	
	// Update processing latency
	c.mu.Lock()
	c.stats.ProcessingLatency = time.Since(start)
	c.mu.Unlock()
	
	return nil
}

// handleTransactionEvent processes transactions involving monitored addresses
func (c *CoreService) handleTransactionEvent(ctx context.Context, tx *blockchain.Transaction, stats *blockchain.ServiceStats) error {
	start := time.Now()
	
	c.mu.Lock()
	c.stats.TransactionsProcessed++
	addressCache := c.addressCache
	c.mu.Unlock()
	
	// Check if this transaction involves any monitored addresses
	matchedAddress, addressType := c.findMatchedAddress(tx, addressCache)
	if matchedAddress == (common.Address{}) {
		return nil // No monitored address involved
	}
	
	c.mu.Lock()
	c.stats.TransactionsMatched++
	c.mu.Unlock()
	
	// Create transaction job for worker processing
	job := &TransactionJob{
		Transaction:    tx,
		MatchedAddress: matchedAddress,
		AddressType:    addressType,
		Timestamp:      time.Now(),
	}
	
	// Queue transaction for processing
	c.txWorkerPool.QueueTransaction(job)
	
	// Update processing latency
	c.mu.Lock()
	c.stats.ProcessingLatency = time.Since(start)
	c.mu.Unlock()
	
	return nil
}

// findMatchedAddress determines which monitored address is involved in a transaction
func (c *CoreService) findMatchedAddress(tx *blockchain.Transaction, addressCache map[common.Address]bool) (common.Address, string) {
	// Check sender
	if addressCache[tx.From] {
		return tx.From, "from"
	}
	
	// Check recipient for native transfers
	if tx.To != nil && addressCache[*tx.To] {
		return *tx.To, "to"
	}
	
	// Check token transfer addresses
	if tx.IsTokenTransfer {
		if tx.TokenFrom != nil && addressCache[*tx.TokenFrom] {
			return *tx.TokenFrom, "token_from"
		}
		if tx.TokenTo != nil && addressCache[*tx.TokenTo] {
			return *tx.TokenTo, "token_to"
		}
	}
	
	return common.Address{}, ""
}

// AddAlertHandler adds an alert handler
func (c *CoreService) AddAlertHandler(handler AlertHandler) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.alertHandlers = append(c.alertHandlers, handler)
}

// AddEventHandler adds an event handler
func (c *CoreService) AddEventHandler(handler EventHandler) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.eventHandlers = append(c.eventHandlers, handler)
}

// GetStats returns comprehensive monitoring statistics
func (c *CoreService) GetStats() *CoreStats {
	c.mu.RLock()
	defer c.mu.RUnlock()
	
	stats := *c.stats
	stats.ActiveWorkers = c.txWorkerPool.GetActiveWorkers() + c.eventWorkerPool.GetActiveWorkers()
	
	return &stats
}

// IsHealthy returns the overall health status
func (c *CoreService) IsHealthy() bool {
	if !c.running {
		return false
	}
	
	// Check blockchain service health
	if !c.blockchainSvc.IsHealthy() {
		return false
	}
	
	// Check database health
	if health, err := c.dbSvc.CheckHealth(c.ctx); err != nil || !health.IsHealthy {
		return false
	}
	
	// Check Telegram service health (if enabled)
	if c.telegramSvc != nil {
		if err := c.telegramSvc.Health(); err != nil {
			c.logger.Warn("Telegram service unhealthy", "error", err)
			// Don't fail overall health check for Telegram issues
		}
	}
	
	return true
}

// GetAddressCount returns the number of monitored addresses
func (c *CoreService) GetAddressCount() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.addressCache)
}

// RefreshAddresses manually triggers an address refresh
func (c *CoreService) RefreshAddresses(ctx context.Context) error {
	return c.refreshAddresses(ctx)
}

// IsAddressMonitored checks if an address is being monitored
func (c *CoreService) IsAddressMonitored(address common.Address) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.addressCache[address]
}