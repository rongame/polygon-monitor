package blockchain

import (
	"context"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
)

const (
	// ERC-20 Transfer event signature
	TransferEventSignature = "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"
	
	// ERC-20 ABI for Transfer event
	ERC20TransferABI = `[{"anonymous":false,"inputs":[{"indexed":true,"name":"from","type":"address"},{"indexed":true,"name":"to","type":"address"},{"indexed":false,"name":"value","type":"uint256"}],"name":"Transfer","type":"event"}]`
)

// Parser handles blockchain transaction parsing
type Parser struct {
	client       *ethclient.Client
	tokenConfigs map[common.Address]TokenConfig
	erc20ABI     abi.ABI
}

// NewParser creates a new transaction parser
func NewParser(client *ethclient.Client) (*Parser, error) {
	// Parse ERC-20 ABI
	parsedABI, err := abi.JSON(strings.NewReader(ERC20TransferABI))
	if err != nil {
		return nil, fmt.Errorf("failed to parse ERC-20 ABI: %w", err)
	}
	
	// Initialize with default tokens
	tokenConfigs := make(map[common.Address]TokenConfig)
	for _, token := range DefaultTokens() {
		tokenConfigs[token.Address] = token
	}
	
	return &Parser{
		client:       client,
		tokenConfigs: tokenConfigs,
		erc20ABI:     parsedABI,
	}, nil
}

// AddTokenConfig adds a new token configuration
func (p *Parser) AddTokenConfig(token TokenConfig) {
	p.tokenConfigs[token.Address] = token
}

// ParseBlock parses a block and extracts relevant transaction data
func (p *Parser) ParseBlock(ctx context.Context, blockNumber *big.Int, monitoredAddresses []common.Address) (*ParsedBlockData, error) {
	// Get block with transactions
	block, err := p.client.BlockByNumber(ctx, blockNumber)
	if err != nil {
		return nil, fmt.Errorf("failed to get block %s: %w", blockNumber, err)
	}
	
	// Create address lookup map for efficiency
	addressMap := make(map[common.Address]bool)
	for _, addr := range monitoredAddresses {
		addressMap[addr] = true
	}
	
	result := &ParsedBlockData{
		Block: &Block{
			Number:     block.NumberU64(),
			Hash:       block.Hash(),
			ParentHash: block.ParentHash(),
			Timestamp:  time.Unix(int64(block.Time()), 0),
			GasLimit:   block.GasLimit(),
			GasUsed:    block.GasUsed(),
			TxCount:    len(block.Transactions()),
		},
		NativeTransfers: make([]*Transaction, 0),
		TokenTransfers:  make([]*TokenTransferEvent, 0),
		TotalGasUsed:    block.GasUsed(),
		ProcessedAt:     time.Now(),
	}
	
	// Parse transactions
	for _, tx := range block.Transactions() {
		// Get transaction receipt for logs and status
		receipt, err := p.client.TransactionReceipt(ctx, tx.Hash())
		if err != nil {
			continue // Skip transactions we can't get receipts for
		}
		
		// Check if transaction involves monitored addresses
		from, _ := types.Sender(types.NewEIP155Signer(tx.ChainId()), tx)
		isRelevant := addressMap[from]
		if tx.To() != nil {
			isRelevant = isRelevant || addressMap[*tx.To()]
		}
		
		if !isRelevant {
			// Check if any logs involve monitored addresses (for token transfers)
			for _, log := range receipt.Logs {
				if p.isTokenTransferLog(log) {
					if event := p.parseTokenTransferLog(log); event != nil {
						if addressMap[event.From] || addressMap[event.To] {
							isRelevant = true
							break
						}
					}
				}
			}
		}
		
		if !isRelevant {
			continue // Skip irrelevant transactions
		}
		
		// Create basic transaction
		parsedTx := NewTransaction(tx, receipt, block)
		
		// Parse native MATIC transfers
		if parsedTx.IsNativeTransfer() && parsedTx.IsSuccessful() {
			result.NativeTransfers = append(result.NativeTransfers, parsedTx)
			result.Block.Transactions = append(result.Block.Transactions, parsedTx)
		}
		
		// Parse token transfers from logs
		for _, log := range receipt.Logs {
			if p.isTokenTransferLog(log) {
				if event := p.parseTokenTransferLog(log); event != nil {
					// Only include if it involves monitored addresses
					if addressMap[event.From] || addressMap[event.To] {
						result.TokenTransfers = append(result.TokenTransfers, event)
						
						// Create enhanced transaction with token data
						tokenTx := NewTransaction(tx, receipt, block)
						p.enhanceTransactionWithTokenData(tokenTx, event)
						result.Block.Transactions = append(result.Block.Transactions, tokenTx)
					}
				}
			}
		}
	}
	
	return result, nil
}

// isTokenTransferLog checks if a log is an ERC-20 Transfer event
func (p *Parser) isTokenTransferLog(log *types.Log) bool {
	return len(log.Topics) > 0 && log.Topics[0].Hex() == TransferEventSignature
}

// parseTokenTransferLog parses an ERC-20 Transfer log
func (p *Parser) parseTokenTransferLog(log *types.Log) *TokenTransferEvent {
	// Validate log structure
	if len(log.Topics) < 3 {
		return nil
	}
	
	// Parse Transfer event
	event := &TokenTransferEvent{
		Contract:    log.Address,
		From:        common.HexToAddress(log.Topics[1].Hex()),
		To:          common.HexToAddress(log.Topics[2].Hex()),
		TxHash:      log.TxHash,
		BlockNumber: log.BlockNumber,
		LogIndex:    log.Index,
	}
	
	// Parse value from log data
	if len(log.Data) >= 32 {
		event.Value = new(big.Int).SetBytes(log.Data[:32])
	}
	
	return event
}

// enhanceTransactionWithTokenData adds token transfer data to a transaction
func (p *Parser) enhanceTransactionWithTokenData(tx *Transaction, event *TokenTransferEvent) {
	tx.IsTokenTransfer = true
	tx.TokenContract = &event.Contract
	tx.TokenFrom = &event.From
	tx.TokenTo = &event.To
	tx.TokenValue = event.Value
	
	// Add token metadata if available
	if config, exists := p.tokenConfigs[event.Contract]; exists {
		tx.TokenSymbol = config.Symbol
		tx.TokenDecimals = config.Decimals
	}
}

// ParsePendingTransaction parses a pending transaction (from mempool)
func (p *Parser) ParsePendingTransaction(ctx context.Context, txHash common.Hash) (*Transaction, error) {
	tx, isPending, err := p.client.TransactionByHash(ctx, txHash)
	if err != nil {
		return nil, fmt.Errorf("failed to get transaction %s: %w", txHash, err)
	}
	
	if !isPending {
		return nil, fmt.Errorf("transaction %s is not pending", txHash)
	}
	
	// For pending transactions, we don't have receipt or block info
	from, _ := types.Sender(types.NewEIP155Signer(tx.ChainId()), tx)
	
	return &Transaction{
		Hash:     tx.Hash(),
		From:     from,
		To:       tx.To(),
		Value:    tx.Value(),
		GasPrice: tx.GasPrice(),
		GasLimit: tx.Gas(),
		Status:   1, // Assume success for pending
	}, nil
}

// GetTokenBalance gets ERC-20 token balance for an address
func (p *Parser) GetTokenBalance(ctx context.Context, tokenContract, address common.Address) (*big.Int, error) {
	// ERC-20 balanceOf method signature
	data := common.FromHex("0x70a08231") // balanceOf(address)
	data = append(data, common.LeftPadBytes(address.Bytes(), 32)...)
	
	msg := ethereum.CallMsg{
		To:   &tokenContract,
		Data: data,
	}
	
	result, err := p.client.CallContract(ctx, msg, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to call balanceOf: %w", err)
	}
	
	if len(result) < 32 {
		return big.NewInt(0), nil
	}
	
	return new(big.Int).SetBytes(result), nil
}

// GetNativeBalance gets native MATIC balance for an address
func (p *Parser) GetNativeBalance(ctx context.Context, address common.Address) (*big.Int, error) {
	balance, err := p.client.BalanceAt(ctx, address, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get native balance: %w", err)
	}
	return balance, nil
}

// FilterTransactions filters transactions by various criteria
func (p *Parser) FilterTransactions(transactions []*Transaction, filters TransactionFilters) []*Transaction {
	var filtered []*Transaction
	
	for _, tx := range transactions {
		if p.matchesFilters(tx, filters) {
			filtered = append(filtered, tx)
		}
	}
	
	return filtered
}

// TransactionFilters defines criteria for filtering transactions
type TransactionFilters struct {
	MinValue        *big.Int
	MaxValue        *big.Int
	Addresses       []common.Address
	TokenContracts  []common.Address
	OnlySuccessful  bool
	OnlyNative      bool
	OnlyToken       bool
}

// matchesFilters checks if a transaction matches the given filters
func (p *Parser) matchesFilters(tx *Transaction, filters TransactionFilters) bool {
	// Success filter
	if filters.OnlySuccessful && !tx.IsSuccessful() {
		return false
	}
	
	// Native/Token type filters
	if filters.OnlyNative && tx.IsTokenTransfer {
		return false
	}
	if filters.OnlyToken && !tx.IsTokenTransfer {
		return false
	}
	
	// Value filters (for native transfers only)
	if !tx.IsTokenTransfer && tx.Value != nil {
		if filters.MinValue != nil && tx.Value.Cmp(filters.MinValue) < 0 {
			return false
		}
		if filters.MaxValue != nil && tx.Value.Cmp(filters.MaxValue) > 0 {
			return false
		}
	}
	
	// Address filters
	if len(filters.Addresses) > 0 {
		addressMatch := false
		addressMap := make(map[common.Address]bool)
		for _, addr := range filters.Addresses {
			addressMap[addr] = true
		}
		
		if addressMap[tx.From] {
			addressMatch = true
		}
		if tx.To != nil && addressMap[*tx.To] {
			addressMatch = true
		}
		if tx.IsTokenTransfer {
			if tx.TokenFrom != nil && addressMap[*tx.TokenFrom] {
				addressMatch = true
			}
			if tx.TokenTo != nil && addressMap[*tx.TokenTo] {
				addressMatch = true
			}
		}
		
		if !addressMatch {
			return false
		}
	}
	
	// Token contract filters
	if len(filters.TokenContracts) > 0 && tx.IsTokenTransfer {
		contractMatch := false
		for _, contract := range filters.TokenContracts {
			if tx.TokenContract != nil && *tx.TokenContract == contract {
				contractMatch = true
				break
			}
		}
		if !contractMatch {
			return false
		}
	}
	
	return true
}