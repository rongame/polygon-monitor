package blockchain

import (
	"context"
	"math/big"
	"os"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"polygon-address-monitor/internal/config"
)

// TestIntegration_BlockchainService tests the blockchain service with real Infura connection
// This test is skipped by default and should be run manually with an Infura API key
func TestIntegration_BlockchainService(t *testing.T) {
	// Skip if no Infura project ID is provided
	infuraProjectID := os.Getenv("INFURA_PROJECT_ID")
	if infuraProjectID == "" {
		t.Skip("Skipping integration test - INFURA_PROJECT_ID environment variable not set")
	}

	// Create test configuration
	cfg := &config.Config{
		Blockchain: config.BlockchainConfig{
			InfuraProjectID:    infuraProjectID,
			ChainID:            137, // Polygon mainnet
			BlockConfirmations: 1,
			RequestTimeout:     30 * time.Second,
			RetryAttempts:      3,
			RetryDelay:         1 * time.Second,
		},
	}

	// Create blockchain service
	service, err := NewService(cfg)
	if err != nil {
		t.Fatalf("Failed to create blockchain service: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Test 1: Get latest block number
	t.Run("GetLatestBlockNumber", func(t *testing.T) {
		blockNumber, err := service.GetLatestBlockNumber(ctx)
		if err != nil {
			t.Fatalf("Failed to get latest block number: %v", err)
		}

		if blockNumber.Cmp(big.NewInt(0)) <= 0 {
			t.Errorf("Expected positive block number, got %s", blockNumber.String())
		}

		t.Logf("Latest block number: %s", blockNumber.String())
	})

	// Test 2: Get block with transactions
	t.Run("GetBlockWithTransactions", func(t *testing.T) {
		// Use a known block number with transactions
		blockNumber := big.NewInt(60000000) // A recent block

		blockData, err := service.GetBlockWithTransactions(ctx, blockNumber)
		if err != nil {
			t.Fatalf("Failed to get block with transactions: %v", err)
		}

		if blockData.Block.Number != blockNumber.Uint64() {
			t.Errorf("Expected block number %s, got %d", blockNumber.String(), blockData.Block.Number)
		}

		t.Logf("Block %d has %d transactions", blockData.Block.Number, len(blockData.Block.Transactions))
	})

	// Test 3: Get balance for a known address
	t.Run("GetBalance", func(t *testing.T) {
		// Test with a known address that should have some balance
		address := common.HexToAddress("0x8894E0a0c962CB723c1976a4421c95949bE2D4E3") // Binance hot wallet

		// Get native MATIC balance
		balance, err := service.GetBalance(ctx, address, nil)
		if err != nil {
			t.Fatalf("Failed to get native balance: %v", err)
		}

		t.Logf("Address %s has %s wei MATIC", address.Hex(), balance.String())

		// Get USDT balance
		usdtContract := USDTPolygon.Address
		tokenBalance, err := service.GetBalance(ctx, address, &usdtContract)
		if err != nil {
			t.Fatalf("Failed to get USDT balance: %v", err)
		}

		t.Logf("Address %s has %s USDT units", address.Hex(), tokenBalance.String())
	})

	// Test 4: Real-time monitoring (short test)
	t.Run("RealTimeMonitoring", func(t *testing.T) {
		// Set a monitored address
		monitoredAddress := common.HexToAddress("0x8894E0a0c962CB723c1976a4421c95949bE2D4E3")
		service.SetMonitoredAddresses([]common.Address{monitoredAddress})

		// Add event handlers
		var blocksReceived int
		var transactionsReceived int

		service.AddBlockEventHandler(func(ctx context.Context, block *ParsedBlockData, stats *ServiceStats) error {
			blocksReceived++
			t.Logf("Received block %d with %d transactions", block.Block.Number, len(block.Block.Transactions))
			return nil
		})

		service.AddTransactionEventHandler(func(ctx context.Context, tx *Transaction, stats *ServiceStats) error {
			transactionsReceived++
			t.Logf("Received transaction %s involving monitored address", tx.Hash.Hex())
			return nil
		})

		// Start the service
		if err := service.Start(ctx); err != nil {
			t.Fatalf("Failed to start service: %v", err)
		}

		// Wait for a few seconds to receive some blocks
		time.Sleep(30 * time.Second)

		// Stop the service
		service.Stop()

		// Check that we received some data
		if blocksReceived == 0 {
			t.Errorf("Expected to receive at least one block, got %d", blocksReceived)
		}

		stats := service.GetStats()
		t.Logf("Service stats: blocks=%d, transactions=%d", stats.BlocksProcessed, stats.TransactionsProcessed)
	})
}

// TestIntegration_WebSocketReconnection tests WebSocket reconnection logic
func TestIntegration_WebSocketReconnection(t *testing.T) {
	// Skip if no Infura project ID is provided
	infuraProjectID := os.Getenv("INFURA_PROJECT_ID")
	if infuraProjectID == "" {
		t.Skip("Skipping integration test - INFURA_PROJECT_ID environment variable not set")
	}

	cfg := &Config{
		InfuraProjectID: infuraProjectID,
		ChainID:         137,
		RequestTimeout:  10 * time.Second,
		RetryAttempts:   3,
		RetryDelay:      1 * time.Second,
	}

	logger := NewLoggerAdapter()

	client, err := NewWebSocketClient(cfg, logger)
	if err != nil {
		t.Fatalf("Failed to create WebSocket client: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Test connection
	if err := client.Connect(ctx); err != nil {
		t.Fatalf("Failed to connect: %v", err)
	}

	if !client.IsConnected() {
		t.Fatal("Expected client to be connected")
	}

	// Subscribe to blocks
	if err := client.SubscribeToBlocks(ctx); err != nil {
		t.Fatalf("Failed to subscribe to blocks: %v", err)
	}

	// Wait for some blocks
	time.Sleep(10 * time.Second)

	stats := client.GetStats()
	if stats.BlocksProcessed == 0 {
		t.Error("Expected to receive at least one block")
	}

	t.Logf("WebSocket stats: blocks=%d, healthy=%v", stats.BlocksProcessed, stats.IsHealthy)

	// Disconnect
	client.Disconnect()

	if client.IsConnected() {
		t.Error("Expected client to be disconnected")
	}
}

// BenchmarkTransactionParsing benchmarks transaction parsing performance
func BenchmarkTransactionParsing(b *testing.B) {
	// Skip if no Infura project ID is provided
	infuraProjectID := os.Getenv("INFURA_PROJECT_ID")
	if infuraProjectID == "" {
		b.Skip("Skipping benchmark - INFURA_PROJECT_ID environment variable not set")
	}

	cfg := &config.Config{
		Blockchain: config.BlockchainConfig{
			InfuraProjectID: infuraProjectID,
			ChainID:         137,
			RequestTimeout:  30 * time.Second,
			RetryAttempts:   1,
			RetryDelay:      1 * time.Second,
		},
	}

	service, err := NewService(cfg)
	if err != nil {
		b.Fatalf("Failed to create service: %v", err)
	}

	ctx := context.Background()

	// Set some monitored addresses
	monitoredAddresses := []common.Address{
		common.HexToAddress("0x8894E0a0c962CB723c1976a4421c95949bE2D4E3"),
		common.HexToAddress("0xF977814e90dA44bFA03b6295A0616a897441aceC"),
	}
	service.SetMonitoredAddresses(monitoredAddresses)

	// Use a known block with transactions
	blockNumber := big.NewInt(60000000)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := service.GetBlockWithTransactions(ctx, blockNumber)
		if err != nil {
			b.Fatalf("Failed to parse block: %v", err)
		}
	}
}

// TestTransactionFiltering tests transaction filtering with various criteria
func TestTransactionFiltering(t *testing.T) {
	parser := &Parser{}

	// Create test addresses
	addr1 := common.HexToAddress("0x1111111111111111111111111111111111111111")
	addr2 := common.HexToAddress("0x2222222222222222222222222222222222222222")
	tokenContract := common.HexToAddress("0x3333333333333333333333333333333333333333")

	// Create test transactions
	transactions := []*Transaction{
		{
			From:   addr1,
			To:     &addr2,
			Value:  big.NewInt(1000000000000000000), // 1 ETH
			Status: 1,
		},
		{
			From:            addr2,
			To:              &tokenContract, // Token contract address
			Value:           big.NewInt(0), // No native value in token transfer
			Status:          1,
			IsTokenTransfer: true,
			TokenContract:   &tokenContract,
			TokenFrom:       &addr2,
			TokenTo:         &addr1,
			TokenValue:      big.NewInt(1000000), // 1 USDT (6 decimals)
		},
		{
			From:   addr1,
			To:     &addr2,
			Value:  big.NewInt(100000000000000000), // 0.1 ETH (below threshold)
			Status: 0, // Failed
		},
	}

	// Test filtering by addresses
	filters := TransactionFilters{
		Addresses: []common.Address{addr1},
	}
	filtered := parser.FilterTransactions(transactions, filters)
	if len(filtered) != 3 { // All involve addr1: first as From, second as TokenTo, third as From
		t.Errorf("Expected 3 transactions involving addr1, got %d", len(filtered))
	}

	// Test filtering by success
	filters = TransactionFilters{
		OnlySuccessful: true,
	}
	filtered = parser.FilterTransactions(transactions, filters)
	if len(filtered) != 2 { // Two successful
		t.Errorf("Expected 2 successful transactions, got %d", len(filtered))
	}

	// Test filtering by value (successful native transfers only)
	filters = TransactionFilters{
		MinValue:       big.NewInt(800000000000000000), // 0.8 ETH
		OnlySuccessful: true,
		OnlyNative:     true, // Only native transfers
	}
	filtered = parser.FilterTransactions(transactions, filters)
	if len(filtered) != 1 { // Only the 1 ETH transaction
		t.Errorf("Expected 1 successful transaction above threshold, got %d", len(filtered))
		for i, tx := range filtered {
			t.Logf("Filtered tx %d: from=%s, value=%s, isToken=%v, status=%d", i, tx.From.Hex(), tx.Value.String(), tx.IsTokenTransfer, tx.Status)
		}
	}

	// Test filtering by token transfers only
	filters = TransactionFilters{
		OnlyToken: true,
	}
	filtered = parser.FilterTransactions(transactions, filters)
	if len(filtered) != 1 { // Only the token transfer
		t.Errorf("Expected 1 token transaction, got %d", len(filtered))
	}
}