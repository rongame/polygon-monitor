package blockchain

import (
	"context"
	"fmt"
	"math/big"
	"time"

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

// Client wraps ethereum client with additional functionality
type Client struct {
	*ethclient.Client
	config *Config
}

// NewClient creates a new blockchain client
func NewClient(cfg *Config) (*Client, error) {
	url := cfg.InfuraURL
	if url == "" {
		url = fmt.Sprintf("https://polygon-mainnet.infura.io/v3/%s", cfg.InfuraProjectID)
	}
	
	client, err := ethclient.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to blockchain: %w", err)
	}
	
	return &Client{
		Client: client,
		config: cfg,
	}, nil
}

// GetLatestBlockNumber returns the latest block number
func (c *Client) GetLatestBlockNumber(ctx context.Context) (*big.Int, error) {
	ctx, cancel := context.WithTimeout(ctx, c.config.RequestTimeout)
	defer cancel()
	
	blockNum, err := c.BlockNumber(ctx)
	if err != nil {
		return nil, err
	}
	
	return big.NewInt(int64(blockNum)), nil
}

// Close closes the blockchain client connection
func (c *Client) Close() {
	c.Client.Close()
}