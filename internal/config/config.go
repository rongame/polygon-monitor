package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config represents the application configuration
type Config struct {
	Database   DatabaseConfig   `yaml:"database" json:"database"`
	Blockchain BlockchainConfig `yaml:"blockchain" json:"blockchain"`
	Telegram   TelegramConfig   `yaml:"telegram" json:"telegram"`
	Monitor    MonitorConfig    `yaml:"monitor" json:"monitor"`
	Log        LogConfig        `yaml:"log" json:"log"`
	Server     ServerConfig     `yaml:"server" json:"server"`
}

// DatabaseConfig holds database configuration
type DatabaseConfig struct {
	Host         string        `yaml:"host" json:"host"`
	Port         int           `yaml:"port" json:"port"`
	User         string        `yaml:"user" json:"user"`
	Password     string        `yaml:"password" json:"password"`
	Database     string        `yaml:"database" json:"database"`
	MaxOpenConns int           `yaml:"max_open_conns" json:"max_open_conns"`
	MaxIdleConns int           `yaml:"max_idle_conns" json:"max_idle_conns"`
	ConnMaxLife  time.Duration `yaml:"conn_max_life" json:"conn_max_life"`
}

// BlockchainConfig holds blockchain configuration
type BlockchainConfig struct {
	InfuraURL           string        `yaml:"infura_url" json:"infura_url"`
	InfuraProjectID     string        `yaml:"infura_project_id" json:"infura_project_id"`
	InfuraProjectSecret string        `yaml:"infura_project_secret" json:"infura_project_secret"`
	ChainID             int64         `yaml:"chain_id" json:"chain_id"`
	BlockConfirmations  int           `yaml:"block_confirmations" json:"block_confirmations"`
	RequestTimeout      time.Duration `yaml:"request_timeout" json:"request_timeout"`
	RetryAttempts       int           `yaml:"retry_attempts" json:"retry_attempts"`
	RetryDelay          time.Duration `yaml:"retry_delay" json:"retry_delay"`
}

// TelegramConfig holds Telegram bot configuration
type TelegramConfig struct {
	BotToken    string                 `yaml:"bot_token" json:"bot_token"`
	ChatIDs     []string               `yaml:"chat_ids" json:"chat_ids"`
	Enabled     bool                   `yaml:"enabled" json:"enabled"`
	Timeout     time.Duration          `yaml:"timeout" json:"timeout"`
	ParseMode   string                 `yaml:"parse_mode" json:"parse_mode"`
	RetryConfig TelegramRetryConfig    `yaml:"retry" json:"retry"`
	RateLimit   TelegramRateLimitConfig `yaml:"rate_limit" json:"rate_limit"`
	QuietHours  TelegramQuietHours     `yaml:"quiet_hours" json:"quiet_hours"`
	Templates   TelegramTemplateConfig  `yaml:"templates" json:"templates"`
}

// TelegramRetryConfig holds retry configuration for Telegram API
type TelegramRetryConfig struct {
	MaxAttempts     int           `yaml:"max_attempts" json:"max_attempts"`
	InitialDelay    time.Duration `yaml:"initial_delay" json:"initial_delay"`
	MaxDelay        time.Duration `yaml:"max_delay" json:"max_delay"`
	BackoffMultiplier float64     `yaml:"backoff_multiplier" json:"backoff_multiplier"`
}

// TelegramRateLimitConfig holds rate limiting configuration
type TelegramRateLimitConfig struct {
	MessagesPerMinute int `yaml:"messages_per_minute" json:"messages_per_minute"`
	MessagesPerHour   int `yaml:"messages_per_hour" json:"messages_per_hour"`
	BurstSize         int `yaml:"burst_size" json:"burst_size"`
}

// TelegramQuietHours defines quiet time periods
type TelegramQuietHours struct {
	Enabled  bool   `yaml:"enabled" json:"enabled"`
	Start    string `yaml:"start" json:"start"`    // Format: "22:00"
	End      string `yaml:"end" json:"end"`        // Format: "08:00"
	Timezone string `yaml:"timezone" json:"timezone"`
}

// TelegramTemplateConfig holds message template configuration
type TelegramTemplateConfig struct {
	TransactionIn  string `yaml:"transaction_in" json:"transaction_in"`
	TransactionOut string `yaml:"transaction_out" json:"transaction_out"`
	SystemStatus   string `yaml:"system_status" json:"system_status"`
	LargeAmount    string `yaml:"large_amount" json:"large_amount"`
}

// MonitorConfig holds monitoring configuration
type MonitorConfig struct {
	ScanInterval     time.Duration `yaml:"scan_interval" json:"scan_interval"`
	MaxBlockLag      int           `yaml:"max_block_lag" json:"max_block_lag"`
	BatchSize        int           `yaml:"batch_size" json:"batch_size"`
	WorkerCount      int           `yaml:"worker_count" json:"worker_count"`
	AlertThreshold   float64       `yaml:"alert_threshold" json:"alert_threshold"`
	HealthCheckPort  int           `yaml:"health_check_port" json:"health_check_port"`
}

// LogConfig holds logging configuration
type LogConfig struct {
	Level      string `yaml:"level" json:"level"`
	Format     string `yaml:"format" json:"format"`
	Output     string `yaml:"output" json:"output"`
	Filename   string `yaml:"filename" json:"filename"`
	MaxSize    int    `yaml:"max_size" json:"max_size"`
	MaxAge     int    `yaml:"max_age" json:"max_age"`
	MaxBackups int    `yaml:"max_backups" json:"max_backups"`
	Compress   bool   `yaml:"compress" json:"compress"`
}

// ServerConfig holds server configuration
type ServerConfig struct {
	Port         int           `yaml:"port" json:"port"`
	ReadTimeout  time.Duration `yaml:"read_timeout" json:"read_timeout"`
	WriteTimeout time.Duration `yaml:"write_timeout" json:"write_timeout"`
	IdleTimeout  time.Duration `yaml:"idle_timeout" json:"idle_timeout"`
}

// Load loads configuration from file and environment variables
func Load() (*Config, error) {
	cfg := defaultConfig()
	
	// Load from config file
	if err := loadFromFile(cfg); err != nil {
		return nil, fmt.Errorf("failed to load config file: %w", err)
	}
	
	// Override with environment variables
	loadFromEnv(cfg)
	
	// Validate configuration
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}
	
	return cfg, nil
}

// defaultConfig returns default configuration
func defaultConfig() *Config {
	return &Config{
		Database: DatabaseConfig{
			Host:         "localhost",
			Port:         3306,
			User:         "root",
			Database:     "polygon_monitor",
			MaxOpenConns: 25,
			MaxIdleConns: 5,
			ConnMaxLife:  5 * time.Minute,
		},
		Blockchain: BlockchainConfig{
			ChainID:            137, // Polygon Mainnet
			BlockConfirmations: 12,
			RequestTimeout:     30 * time.Second,
			RetryAttempts:      3,
			RetryDelay:         1 * time.Second,
		},
		Telegram: TelegramConfig{
			Enabled:   false,
			Timeout:   30 * time.Second,
			ParseMode: "HTML",
			RetryConfig: TelegramRetryConfig{
				MaxAttempts:       3,
				InitialDelay:      1 * time.Second,
				MaxDelay:          30 * time.Second,
				BackoffMultiplier: 2.0,
			},
			RateLimit: TelegramRateLimitConfig{
				MessagesPerMinute: 20,
				MessagesPerHour:   100,
				BurstSize:         3,
			},
			QuietHours: TelegramQuietHours{
				Enabled:  false,
				Start:    "22:00",
				End:      "08:00",
				Timezone: "UTC",
			},
			Templates: TelegramTemplateConfig{
				TransactionIn:  "🔔polygon-转入{{.TokenType}}({{.TransactionType}},{{.UserType}},{{.Status}})\n{{.Address}}\n转入: +{{.Amount}} {{.Symbol}} 💰\n{{.Symbol}}余额: {{.Balance}}\n{{if .OtherBalance}}{{.OtherSymbol}}余额: {{.OtherBalance}}\n{{end}}区块: {{.BlockNumber}}\n操作时间: {{.Timestamp}}\n{{if .RegisterTime}}注册时间: {{.RegisterTime}}\n{{end}}地址 : {{.Location}},{{.IP}}\n{{if .Notes}}备注 : {{.Notes}}{{else}}备注 : None{{end}}",
				TransactionOut: "🔔polygon-转出{{.TokenType}}({{.TransactionType}},{{.UserType}},{{.Status}})\n{{.Address}}\n转出: -{{.Amount}} {{.Symbol}} 💰\n{{.Symbol}}余额: {{.Balance}}\n{{if .OtherBalance}}{{.OtherSymbol}}余额: {{.OtherBalance}}\n{{end}}区块: {{.BlockNumber}}\n操作时间: {{.Timestamp}}\n{{if .RegisterTime}}注册时间: {{.RegisterTime}}\n{{end}}地址 : {{.Location}},{{.IP}}\n{{if .Notes}}备注 : {{.Notes}}{{else}}备注 : None{{end}}",
				SystemStatus:   "⚙️ *系统状态*\n\n**状态**: {{.Status}}\n**监控地址**: {{.AddressCount}}个\n**最后更新**: {{.LastUpdate}}\n**24小时统计**: {{.DailyStats}}",
				LargeAmount:    "⚠️ *大额交易提醒*\n\n**地址**: `{{.Address}}`\n**金额**: {{.Amount}} {{.Symbol}}\n**类型**: {{.Direction}}\n**时间**: {{.Timestamp}}",
			},
		},
		Monitor: MonitorConfig{
			ScanInterval:    10 * time.Second,
			MaxBlockLag:     100,
			BatchSize:       100,
			WorkerCount:     4,
			AlertThreshold:  1000.0, // in MATIC
			HealthCheckPort: 8080,
		},
		Log: LogConfig{
			Level:      "info",
			Format:     "json",
			Output:     "stdout",
			MaxSize:    100, // MB
			MaxAge:     7,   // days
			MaxBackups: 3,
			Compress:   true,
		},
		Server: ServerConfig{
			Port:         8080,
			ReadTimeout:  15 * time.Second,
			WriteTimeout: 15 * time.Second,
			IdleTimeout:  60 * time.Second,
		},
	}
}

// loadFromFile loads configuration from YAML file
func loadFromFile(cfg *Config) error {
	configPaths := []string{
		"configs/config.yaml",
		"config.yaml",
		"/etc/polygon-monitor/config.yaml",
	}
	
	var data []byte
	var err error
	
	for _, path := range configPaths {
		if data, err = os.ReadFile(path); err == nil {
			break
		}
	}
	
	// If no config file found, use defaults
	if err != nil {
		return nil
	}
	
	return yaml.Unmarshal(data, cfg)
}

// loadFromEnv loads configuration from environment variables
func loadFromEnv(cfg *Config) {
	// Database
	if v := os.Getenv("DB_HOST"); v != "" {
		cfg.Database.Host = v
	}
	if v := os.Getenv("DB_PORT"); v != "" {
		if port := parseInt(v, cfg.Database.Port); port > 0 {
			cfg.Database.Port = port
		}
	}
	if v := os.Getenv("DB_USER"); v != "" {
		cfg.Database.User = v
	}
	if v := os.Getenv("DB_PASSWORD"); v != "" {
		cfg.Database.Password = v
	}
	if v := os.Getenv("DB_DATABASE"); v != "" {
		cfg.Database.Database = v
	}
	
	// Blockchain
	if v := os.Getenv("INFURA_URL"); v != "" {
		cfg.Blockchain.InfuraURL = v
	}
	if v := os.Getenv("INFURA_PROJECT_ID"); v != "" {
		cfg.Blockchain.InfuraProjectID = v
	}
	if v := os.Getenv("INFURA_PROJECT_SECRET"); v != "" {
		cfg.Blockchain.InfuraProjectSecret = v
	}
	
	// Telegram
	if v := os.Getenv("TELEGRAM_BOT_TOKEN"); v != "" {
		cfg.Telegram.BotToken = v
	}
	if v := os.Getenv("TELEGRAM_CHAT_IDS"); v != "" {
		cfg.Telegram.ChatIDs = strings.Split(v, ",")
	}
	if v := os.Getenv("TELEGRAM_ENABLED"); v != "" {
		cfg.Telegram.Enabled = parseBool(v)
	}
	
	// Log
	if v := os.Getenv("LOG_LEVEL"); v != "" {
		cfg.Log.Level = v
	}
	if v := os.Getenv("LOG_FORMAT"); v != "" {
		cfg.Log.Format = v
	}
}

// validate validates the configuration
func (c *Config) validate() error {
	if c.Database.Host == "" {
		return fmt.Errorf("database host is required")
	}
	
	if c.Database.Port <= 0 || c.Database.Port > 65535 {
		return fmt.Errorf("invalid database port: %d", c.Database.Port)
	}
	
	if c.Blockchain.InfuraURL == "" && c.Blockchain.InfuraProjectID == "" {
		return fmt.Errorf("either infura_url or infura_project_id is required")
	}
	
	if c.Telegram.Enabled && c.Telegram.BotToken == "" {
		return fmt.Errorf("telegram bot token is required when telegram is enabled")
	}
	
	validLogLevels := map[string]bool{
		"debug": true, "info": true, "warn": true, "error": true, "fatal": true,
	}
	if !validLogLevels[c.Log.Level] {
		return fmt.Errorf("invalid log level: %s", c.Log.Level)
	}
	
	return nil
}

// GetDSN returns database connection string
func (c *Config) GetDSN() string {
	return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local",
		c.Database.User,
		c.Database.Password,
		c.Database.Host,
		c.Database.Port,
		c.Database.Database,
	)
}

// GetInfuraURL returns the complete Infura URL
func (c *Config) GetInfuraURL() string {
	if c.Blockchain.InfuraURL != "" {
		return c.Blockchain.InfuraURL
	}
	
	return fmt.Sprintf("https://polygon-mainnet.infura.io/v3/%s", c.Blockchain.InfuraProjectID)
}

// GetLogFilePath returns the complete log file path
func (c *Config) GetLogFilePath() string {
	if c.Log.Filename == "" {
		return ""
	}
	
	if filepath.IsAbs(c.Log.Filename) {
		return c.Log.Filename
	}
	
	return filepath.Join("logs", c.Log.Filename)
}

// Helper functions
func parseInt(s string, defaultVal int) int {
	var i int
	if n, _ := fmt.Sscanf(s, "%d", &i); n == 1 {
		return i
	}
	return defaultVal
}

func parseBool(s string) bool {
	return strings.ToLower(s) == "true" || s == "1"
}