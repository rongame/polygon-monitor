package blockchain

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

// MockEthClient provides a mock implementation for testing
type MockEthClient struct {
	blocks   map[uint64]*types.Block
	receipts map[common.Hash]*types.Receipt
}

func NewMockEthClient() *MockEthClient {
	return &MockEthClient{
		blocks:   make(map[uint64]*types.Block),
		receipts: make(map[common.Hash]*types.Receipt),
	}
}

func (m *MockEthClient) AddMockBlock(block *types.Block) {
	m.blocks[block.NumberU64()] = block
}

func (m *MockEthClient) AddMockReceipt(txHash common.Hash, receipt *types.Receipt) {
	m.receipts[txHash] = receipt
}

func TestNewTransaction(t *testing.T) {
	// Create mock data
	to := common.HexToAddress("0x0987654321098765432109876543210987654321")
	
	// Create mock transaction
	tx := types.NewTransaction(
		0, // nonce
		to,
		big.NewInt(1000000000000000000), // 1 ETH in wei
		21000, // gas limit
		big.NewInt(20000000000), // gas price (20 gwei)
		nil, // data
	)
	
	// Create mock receipt
	receipt := &types.Receipt{
		Status:           1, // success
		GasUsed:          21000,
		TransactionIndex: 0,
	}
	
	// Create mock block header
	header := &types.Header{
		Number:     big.NewInt(12345),
		Time:       1234567890,
		GasLimit:   8000000,
		GasUsed:    21000,
	}
	block := types.NewBlockWithHeader(header)
	
	// Test NewTransaction
	parsedTx := NewTransaction(tx, receipt, block)
	
	// Verify basic fields
	if parsedTx.Hash != tx.Hash() {
		t.Errorf("Expected hash %s, got %s", tx.Hash().Hex(), parsedTx.Hash.Hex())
	}
	
	if parsedTx.To == nil || *parsedTx.To != to {
		t.Errorf("Expected to %s, got %v", to.Hex(), parsedTx.To)
	}
	
	if parsedTx.Value.Cmp(tx.Value()) != 0 {
		t.Errorf("Expected value %s, got %s", tx.Value().String(), parsedTx.Value.String())
	}
	
	if parsedTx.BlockNumber != block.NumberU64() {
		t.Errorf("Expected block number %d, got %d", block.NumberU64(), parsedTx.BlockNumber)
	}
	
	if parsedTx.Status != 1 {
		t.Errorf("Expected status 1, got %d", parsedTx.Status)
	}
}

func TestTransaction_IsSuccessful(t *testing.T) {
	// Test successful transaction
	successTx := &Transaction{Status: 1}
	if !successTx.IsSuccessful() {
		t.Error("Expected transaction to be successful")
	}
	
	// Test failed transaction
	failedTx := &Transaction{Status: 0}
	if failedTx.IsSuccessful() {
		t.Error("Expected transaction to be failed")
	}
}

func TestTransaction_IsNativeTransfer(t *testing.T) {
	// Test native transfer
	nativeTx := &Transaction{
		IsTokenTransfer: false,
		Value:           big.NewInt(1000000000000000000), // 1 ETH
	}
	if !nativeTx.IsNativeTransfer() {
		t.Error("Expected transaction to be native transfer")
	}
	
	// Test token transfer
	tokenTx := &Transaction{
		IsTokenTransfer: true,
		Value:           big.NewInt(1000000000000000000),
	}
	if tokenTx.IsNativeTransfer() {
		t.Error("Expected transaction to not be native transfer")
	}
	
	// Test zero value transaction
	zeroTx := &Transaction{
		IsTokenTransfer: false,
		Value:           big.NewInt(0),
	}
	if zeroTx.IsNativeTransfer() {
		t.Error("Expected zero value transaction to not be native transfer")
	}
}

func TestTransaction_ValueInEther(t *testing.T) {
	// Test 1 ETH
	tx := &Transaction{Value: big.NewInt(1000000000000000000)}
	ether := tx.ValueInEther()
	expected := big.NewFloat(1.0)
	
	if ether.Cmp(expected) != 0 {
		t.Errorf("Expected %s ETH, got %s ETH", expected.String(), ether.String())
	}
	
	// Test nil value
	nilTx := &Transaction{Value: nil}
	nilEther := nilTx.ValueInEther()
	expectedZero := big.NewFloat(0)
	
	if nilEther.Cmp(expectedZero) != 0 {
		t.Errorf("Expected 0 ETH for nil value, got %s ETH", nilEther.String())
	}
}

func TestTransaction_TokenValueFormatted(t *testing.T) {
	// Test USDT (6 decimals) - 100 USDT
	usdtTx := &Transaction{
		IsTokenTransfer: true,
		TokenValue:      big.NewInt(100000000), // 100 * 10^6
		TokenDecimals:   6,
	}
	
	formatted := usdtTx.TokenValueFormatted()
	expected := big.NewFloat(100.0)
	
	if formatted.Cmp(expected) != 0 {
		t.Errorf("Expected 100 USDT, got %s", formatted.String())
	}
	
	// Test non-token transfer
	nativeTx := &Transaction{IsTokenTransfer: false}
	nativeFormatted := nativeTx.TokenValueFormatted()
	expectedZero := big.NewFloat(0)
	
	if nativeFormatted.Cmp(expectedZero) != 0 {
		t.Errorf("Expected 0 for non-token transfer, got %s", nativeFormatted.String())
	}
}

func TestDefaultTokens(t *testing.T) {
	tokens := DefaultTokens()
	
	if len(tokens) == 0 {
		t.Error("Expected at least one default token")
	}
	
	// Check for USDT
	foundUSDT := false
	for _, token := range tokens {
		if token.Symbol == "USDT" {
			foundUSDT = true
			if token.Decimals != 6 {
				t.Errorf("Expected USDT decimals to be 6, got %d", token.Decimals)
			}
			if token.Address != USDTPolygon.Address {
				t.Errorf("Expected USDT address %s, got %s", USDTPolygon.Address.Hex(), token.Address.Hex())
			}
			break
		}
	}
	
	if !foundUSDT {
		t.Error("Expected to find USDT in default tokens")
	}
}

func TestTransactionFilters_matchesFilters(t *testing.T) {
	parser := &Parser{}
	
	// Create test transaction
	testAddr := common.HexToAddress("0x1234567890123456789012345678901234567890")
	tx := &Transaction{
		From:   testAddr,
		To:     &testAddr,
		Value:  big.NewInt(1000000000000000000), // 1 ETH
		Status: 1,
	}
	
	// Test address filter
	filters := TransactionFilters{
		Addresses: []common.Address{testAddr},
	}
	
	if !parser.matchesFilters(tx, filters) {
		t.Error("Expected transaction to match address filter")
	}
	
	// Test address filter with different address
	differentAddr := common.HexToAddress("0x0987654321098765432109876543210987654321")
	filters.Addresses = []common.Address{differentAddr}
	
	if parser.matchesFilters(tx, filters) {
		t.Error("Expected transaction to not match different address filter")
	}
	
	// Test min value filter
	filters = TransactionFilters{
		MinValue: big.NewInt(500000000000000000), // 0.5 ETH
	}
	
	if !parser.matchesFilters(tx, filters) {
		t.Error("Expected transaction to match min value filter")
	}
	
	// Test min value filter with higher value
	filters.MinValue = big.NewInt(2000000000000000000) // 2 ETH
	
	if parser.matchesFilters(tx, filters) {
		t.Error("Expected transaction to not match higher min value filter")
	}
	
	// Test only successful filter
	filters = TransactionFilters{
		OnlySuccessful: true,
	}
	
	if !parser.matchesFilters(tx, filters) {
		t.Error("Expected successful transaction to match OnlySuccessful filter")
	}
	
	// Test failed transaction with only successful filter
	failedTx := &Transaction{Status: 0}
	
	if parser.matchesFilters(failedTx, filters) {
		t.Error("Expected failed transaction to not match OnlySuccessful filter")
	}
}

func TestFilterTransactions(t *testing.T) {
	parser := &Parser{}
	
	// Create test transactions
	addr1 := common.HexToAddress("0x1111111111111111111111111111111111111111")
	addr2 := common.HexToAddress("0x2222222222222222222222222222222222222222")
	
	transactions := []*Transaction{
		{From: addr1, Value: big.NewInt(1000000000000000000), Status: 1}, // 1 ETH, successful
		{From: addr2, Value: big.NewInt(2000000000000000000), Status: 1}, // 2 ETH, successful
		{From: addr1, Value: big.NewInt(500000000000000000), Status: 0},  // 0.5 ETH, failed
	}
	
	// Filter by address
	filters := TransactionFilters{
		Addresses: []common.Address{addr1},
	}
	
	filtered := parser.FilterTransactions(transactions, filters)
	
	if len(filtered) != 2 {
		t.Errorf("Expected 2 transactions for addr1, got %d", len(filtered))
	}
	
	// Filter by min value and success
	filters = TransactionFilters{
		MinValue:       big.NewInt(1000000000000000000), // 1 ETH
		OnlySuccessful: true,
	}
	
	filtered = parser.FilterTransactions(transactions, filters)
	
	if len(filtered) != 2 {
		t.Errorf("Expected 2 transactions with >= 1 ETH and successful, got %d", len(filtered))
	}
	
	// Filter by success only
	filters = TransactionFilters{
		OnlySuccessful: true,
	}
	
	filtered = parser.FilterTransactions(transactions, filters)
	
	if len(filtered) != 2 {
		t.Errorf("Expected 2 successful transactions, got %d", len(filtered))
	}
}