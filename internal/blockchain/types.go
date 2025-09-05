package blockchain

import (
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

// Transaction represents a blockchain transaction with parsed data
type Transaction struct {
	Hash            common.Hash    `json:"hash"`
	From            common.Address `json:"from"`
	To              *common.Address `json:"to"` // nil for contract creation
	Value           *big.Int       `json:"value"`
	GasPrice        *big.Int       `json:"gasPrice"`
	GasLimit        uint64         `json:"gasLimit"`
	GasUsed         uint64         `json:"gasUsed"`
	BlockNumber     uint64         `json:"blockNumber"`
	BlockHash       common.Hash    `json:"blockHash"`
	TransactionIndex uint           `json:"transactionIndex"`
	Timestamp       time.Time      `json:"timestamp"`
	Status          uint64         `json:"status"` // 1 for success, 0 for failure
	
	// Token transfer specific fields (for ERC-20)
	IsTokenTransfer bool           `json:"isTokenTransfer"`
	TokenContract   *common.Address `json:"tokenContract,omitempty"`
	TokenFrom       *common.Address `json:"tokenFrom,omitempty"`
	TokenTo         *common.Address `json:"tokenTo,omitempty"`
	TokenValue      *big.Int       `json:"tokenValue,omitempty"`
	TokenSymbol     string         `json:"tokenSymbol,omitempty"`
	TokenDecimals   uint8          `json:"tokenDecimals,omitempty"`
}

// Block represents a blockchain block with relevant transaction data
type Block struct {
	Number       uint64         `json:"number"`
	Hash         common.Hash    `json:"hash"`
	ParentHash   common.Hash    `json:"parentHash"`
	Timestamp    time.Time      `json:"timestamp"`
	GasLimit     uint64         `json:"gasLimit"`
	GasUsed      uint64         `json:"gasUsed"`
	Transactions []*Transaction `json:"transactions"`
	TxCount      int            `json:"txCount"`
}

// TokenTransferEvent represents an ERC-20 Transfer event
type TokenTransferEvent struct {
	Contract    common.Address `json:"contract"`
	From        common.Address `json:"from"`
	To          common.Address `json:"to"`
	Value       *big.Int       `json:"value"`
	TxHash      common.Hash    `json:"txHash"`
	BlockNumber uint64         `json:"blockNumber"`
	LogIndex    uint           `json:"logIndex"`
}

// ParsedBlockData contains all relevant data extracted from a block
type ParsedBlockData struct {
	Block            *Block                `json:"block"`
	NativeTransfers  []*Transaction        `json:"nativeTransfers"`
	TokenTransfers   []*TokenTransferEvent `json:"tokenTransfers"`
	TotalGasUsed     uint64                `json:"totalGasUsed"`
	ProcessedAt      time.Time             `json:"processedAt"`
}

// MonitoringConfig contains configuration for transaction monitoring
type MonitoringConfig struct {
	MonitoredAddresses []common.Address `json:"monitoredAddresses"`
	TokenContracts     []TokenConfig    `json:"tokenContracts"`
	MinValue           *big.Int         `json:"minValue"` // Minimum value to monitor (in wei)
	MaxBlockLag        int              `json:"maxBlockLag"`
}

// TokenConfig represents a token contract configuration
type TokenConfig struct {
	Address  common.Address `json:"address"`
	Symbol   string         `json:"symbol"`
	Decimals uint8          `json:"decimals"`
	Name     string         `json:"name"`
}

// Well-known token contracts on Polygon
var (
	// USDT on Polygon (Tether USD)
	USDTPolygon = TokenConfig{
		Address:  common.HexToAddress("0xc2132D05D31c914a87C6611C10748AEb04B58e8F"),
		Symbol:   "USDT",
		Decimals: 6,
		Name:     "Tether USD",
	}
	
	// USDC on Polygon (USD Coin)
	USDCPolygon = TokenConfig{
		Address:  common.HexToAddress("0x2791Bca1f2de4661ED88A30C99A7a9449Aa84174"),
		Symbol:   "USDC", 
		Decimals: 6,
		Name:     "USD Coin",
	}
	
	// WETH on Polygon (Wrapped Ether)
	WETHPolygon = TokenConfig{
		Address:  common.HexToAddress("0x7ceB23fD6bC0adD59E62ac25578270cFf1b9f619"),
		Symbol:   "WETH",
		Decimals: 18,
		Name:     "Wrapped Ether",
	}
)

// DefaultTokens returns default token configurations for Polygon
func DefaultTokens() []TokenConfig {
	return []TokenConfig{
		USDTPolygon,
		USDCPolygon,
		WETHPolygon,
	}
}

// NewTransaction creates a new Transaction from go-ethereum types
func NewTransaction(tx *types.Transaction, receipt *types.Receipt, block *types.Block) *Transaction {
	from, _ := types.Sender(types.NewEIP155Signer(tx.ChainId()), tx)
	
	return &Transaction{
		Hash:            tx.Hash(),
		From:            from,
		To:              tx.To(),
		Value:           tx.Value(),
		GasPrice:        tx.GasPrice(),
		GasLimit:        tx.Gas(),
		GasUsed:         receipt.GasUsed,
		BlockNumber:     block.NumberU64(),
		BlockHash:       block.Hash(),
		TransactionIndex: receipt.TransactionIndex,
		Timestamp:       time.Unix(int64(block.Time()), 0),
		Status:          receipt.Status,
	}
}

// IsSuccessful returns true if the transaction was successful
func (t *Transaction) IsSuccessful() bool {
	return t.Status == 1
}

// IsNativeTransfer returns true if this is a native MATIC transfer
func (t *Transaction) IsNativeTransfer() bool {
	return !t.IsTokenTransfer && t.Value != nil && t.Value.Cmp(big.NewInt(0)) > 0
}

// ValueInEther returns the transaction value in ether (as float64)
func (t *Transaction) ValueInEther() *big.Float {
	if t.Value == nil {
		return big.NewFloat(0)
	}
	
	wei := new(big.Float).SetInt(t.Value)
	ether := new(big.Float).Quo(wei, big.NewFloat(1e18))
	return ether
}

// TokenValueFormatted returns formatted token value based on decimals
func (t *Transaction) TokenValueFormatted() *big.Float {
	if !t.IsTokenTransfer || t.TokenValue == nil {
		return big.NewFloat(0)
	}
	
	value := new(big.Float).SetInt(t.TokenValue)
	divisor := new(big.Float).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(t.TokenDecimals)), nil))
	return new(big.Float).Quo(value, divisor)
}