package config

import (
	"os"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := defaultConfig()
	
	if cfg.Database.Host != "localhost" {
		t.Errorf("expected database host to be localhost, got %s", cfg.Database.Host)
	}
	
	if cfg.Database.Port != 3306 {
		t.Errorf("expected database port to be 3306, got %d", cfg.Database.Port)
	}
	
	if cfg.Blockchain.ChainID != 137 {
		t.Errorf("expected chain ID to be 137, got %d", cfg.Blockchain.ChainID)
	}
	
	if cfg.Log.Level != "info" {
		t.Errorf("expected log level to be info, got %s", cfg.Log.Level)
	}
}

func TestLoadFromEnv(t *testing.T) {
	// Set test environment variables
	os.Setenv("DB_HOST", "testhost")
	os.Setenv("DB_PORT", "3307")
	os.Setenv("LOG_LEVEL", "debug")
	defer func() {
		os.Unsetenv("DB_HOST")
		os.Unsetenv("DB_PORT")
		os.Unsetenv("LOG_LEVEL")
	}()
	
	cfg := defaultConfig()
	loadFromEnv(cfg)
	
	if cfg.Database.Host != "testhost" {
		t.Errorf("expected database host to be testhost, got %s", cfg.Database.Host)
	}
	
	if cfg.Database.Port != 3307 {
		t.Errorf("expected database port to be 3307, got %d", cfg.Database.Port)
	}
	
	if cfg.Log.Level != "debug" {
		t.Errorf("expected log level to be debug, got %s", cfg.Log.Level)
	}
}

func TestValidation(t *testing.T) {
	cfg := defaultConfig()
	cfg.Blockchain.InfuraProjectID = "test-project-id" // Make config valid
	
	// Valid config should pass
	if err := cfg.validate(); err != nil {
		t.Errorf("expected valid config to pass validation, got error: %v", err)
	}
	
	// Invalid database host should fail
	cfg.Database.Host = ""
	if err := cfg.validate(); err == nil {
		t.Error("expected invalid database host to fail validation")
	}
	
	// Reset and test invalid log level
	cfg = defaultConfig()
	cfg.Log.Level = "invalid"
	if err := cfg.validate(); err == nil {
		t.Error("expected invalid log level to fail validation")
	}
}

func TestGetDSN(t *testing.T) {
	cfg := defaultConfig()
	cfg.Database.User = "testuser"
	cfg.Database.Password = "testpass"
	cfg.Database.Host = "testhost"
	cfg.Database.Port = 3306
	cfg.Database.Database = "testdb"
	
	expected := "testuser:testpass@tcp(testhost:3306)/testdb?charset=utf8mb4&parseTime=True&loc=Local"
	if dsn := cfg.GetDSN(); dsn != expected {
		t.Errorf("expected DSN %s, got %s", expected, dsn)
	}
}

func TestGetInfuraURL(t *testing.T) {
	cfg := defaultConfig()
	
	// Test with explicit URL
	cfg.Blockchain.InfuraURL = "https://custom.infura.io"
	expected := "https://custom.infura.io"
	if url := cfg.GetInfuraURL(); url != expected {
		t.Errorf("expected Infura URL %s, got %s", expected, url)
	}
	
	// Test with project ID
	cfg.Blockchain.InfuraURL = ""
	cfg.Blockchain.InfuraProjectID = "test-project-id"
	expected = "https://polygon-mainnet.infura.io/v3/test-project-id"
	if url := cfg.GetInfuraURL(); url != expected {
		t.Errorf("expected Infura URL %s, got %s", expected, url)
	}
}