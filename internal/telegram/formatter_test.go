package telegram

import (
	"strings"
	"testing"

	"polygon-address-monitor/internal/config"
)

func TestStandardFormatter_FormatMessage(t *testing.T) {
	cfg := &config.TelegramConfig{
		Templates: config.TelegramTemplateConfig{
			TransactionIn:  "🔔转入{{.Symbol}}: +{{.Amount}}\n地址: {{.Address}}\n余额: {{.Balance}}",
			TransactionOut: "🔔转出{{.Symbol}}: -{{.Amount}}\n地址: {{.Address}}\n余额: {{.Balance}}",
			SystemStatus:   "⚙️状态: {{.Status}}\n地址数: {{.AddressCount}}",
			LargeAmount:    "⚠️大额: {{.Amount}} {{.Symbol}}",
		},
	}

	formatter, err := NewStandardFormatter(cfg)
	if err != nil {
		t.Fatalf("Failed to create formatter: %v", err)
	}

	tests := []struct {
		name        string
		msgType     MessageType
		data        map[string]interface{}
		expectedContains []string
		shouldFail  bool
	}{
		{
			name:    "transaction in message",
			msgType: MessageTypeTransactionIn,
			data: map[string]interface{}{
				"Address":         "0x1234567890abcdef",
				"TokenType":       "MATIC",
				"TransactionType": "Transfer",
				"UserType":        "Regular",
				"Status":          "New",
				"Amount":          "100.5",
				"Symbol":          "MATIC",
				"Balance":         "1000.0",
				"BlockNumber":     "12345",
				"Timestamp":       "2025-01-01 12:00:00",
				"IP":              "192.168.1.1",
			},
			expectedContains: []string{"转入MATIC", "+100.5", "0x1234567890abcdef", "余额: 1000.0"},
			shouldFail:       false,
		},
		{
			name:    "transaction out message",
			msgType: MessageTypeTransactionOut,
			data: map[string]interface{}{
				"Address":         "0x1234567890abcdef",
				"TokenType":       "MATIC",
				"TransactionType": "Transfer",
				"UserType":        "Regular",
				"Status":          "Confirmed",
				"Amount":          "50.25",
				"Symbol":          "MATIC",
				"Balance":         "949.75",
				"BlockNumber":     "12346",
				"Timestamp":       "2025-01-01 12:05:00",
				"IP":              "192.168.1.1",
			},
			expectedContains: []string{"转出MATIC", "-50.25", "0x1234567890abcdef", "余额: 949.75"},
			shouldFail:       false,
		},
		{
			name:    "system status message",
			msgType: MessageTypeSystemStatus,
			data: map[string]interface{}{
				"Status":       "Running",
				"AddressCount": "25",
				"LastUpdate":   "2025-01-01 12:00:00",
				"DailyStats":   "100 transactions",
			},
			expectedContains: []string{"状态: Running", "地址数: 25"},
			shouldFail:       false,
		},
		{
			name:    "large amount message",
			msgType: MessageTypeLargeAmount,
			data: map[string]interface{}{
				"Address":   "0x1234567890abcdef",
				"Amount":    "5000.0",
				"Symbol":    "MATIC",
				"Direction": "out",
				"Timestamp": "2025-01-01 12:00:00",
			},
			expectedContains: []string{"大额: 5000.0 MATIC"},
			shouldFail:       false,
		},
		{
			name:    "missing required field",
			msgType: MessageTypeTransactionIn,
			data: map[string]interface{}{
				"Address": "0x1234567890abcdef",
				// Missing required fields
			},
			shouldFail: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := formatter.FormatMessage(tt.msgType, tt.data)
			
			if tt.shouldFail {
				if err == nil {
					t.Errorf("Expected error but got none")
				}
				return
			}

			if err != nil {
				t.Errorf("Unexpected error: %v", err)
				return
			}

			for _, expected := range tt.expectedContains {
				if !strings.Contains(result, expected) {
					t.Errorf("Expected message to contain '%s', but got: %s", expected, result)
				}
			}
		})
	}
}

func TestStandardFormatter_ValidateData(t *testing.T) {
	cfg := &config.TelegramConfig{}
	formatter, err := NewStandardFormatter(cfg)
	if err != nil {
		t.Fatalf("Failed to create formatter: %v", err)
	}

	tests := []struct {
		name       string
		msgType    MessageType
		data       map[string]interface{}
		shouldFail bool
	}{
		{
			name:    "valid transaction data",
			msgType: MessageTypeTransactionIn,
			data: map[string]interface{}{
				"Address":         "0x1234",
				"TokenType":       "MATIC",
				"TransactionType": "Transfer",
				"UserType":        "Regular",
				"Status":          "New",
				"Amount":          "100",
				"Symbol":          "MATIC",
				"Balance":         "1000",
				"BlockNumber":     "12345",
				"Timestamp":       "2025-01-01",
				"IP":              "192.168.1.1",
			},
			shouldFail: false,
		},
		{
			name:    "missing required field",
			msgType: MessageTypeTransactionIn,
			data: map[string]interface{}{
				"Address": "0x1234",
				// Missing other required fields
			},
			shouldFail: true,
		},
		{
			name:    "valid system status data",
			msgType: MessageTypeSystemStatus,
			data: map[string]interface{}{
				"Status":       "Running",
				"AddressCount": "25",
				"LastUpdate":   "2025-01-01",
				"DailyStats":   "100 tx",
			},
			shouldFail: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := formatter.ValidateData(tt.msgType, tt.data)
			
			if tt.shouldFail && err == nil {
				t.Errorf("Expected validation to fail but it passed")
			} else if !tt.shouldFail && err != nil {
				t.Errorf("Expected validation to pass but got error: %v", err)
			}
		})
	}
}

func TestCreateHelperFunctions(t *testing.T) {
	t.Run("CreateTransactionData", func(t *testing.T) {
		data := CreateTransactionData(
			"0x1234", "MATIC", "Transfer", "Regular", "New",
			"100", "MATIC", "1000", "12345", "2025-01-01", "192.168.1.1",
		)

		expectedFields := []string{
			"Address", "TokenType", "TransactionType", "UserType", "Status",
			"Amount", "Symbol", "Balance", "BlockNumber", "Timestamp", "IP",
		}

		for _, field := range expectedFields {
			if _, exists := data[field]; !exists {
				t.Errorf("Expected field '%s' to exist in transaction data", field)
			}
		}
	})

	t.Run("CreateSystemStatusData", func(t *testing.T) {
		data := CreateSystemStatusData("Running", "25", "2025-01-01", "100 tx")

		expectedFields := []string{"Status", "AddressCount", "LastUpdate", "DailyStats"}
		for _, field := range expectedFields {
			if _, exists := data[field]; !exists {
				t.Errorf("Expected field '%s' to exist in system status data", field)
			}
		}
	})

	t.Run("CreateLargeAmountData", func(t *testing.T) {
		data := CreateLargeAmountData("0x1234", "5000", "MATIC", "out", "2025-01-01")

		expectedFields := []string{"Address", "Amount", "Symbol", "Direction", "Timestamp"}
		for _, field := range expectedFields {
			if _, exists := data[field]; !exists {
				t.Errorf("Expected field '%s' to exist in large amount data", field)
			}
		}
	})
}

func TestStandardFormatter_DefaultTemplates(t *testing.T) {
	// Test with empty template configuration to ensure defaults are used
	cfg := &config.TelegramConfig{
		Templates: config.TelegramTemplateConfig{}, // Empty templates should trigger defaults
	}

	formatter, err := NewStandardFormatter(cfg)
	if err != nil {
		t.Fatalf("Failed to create formatter with default templates: %v", err)
	}

	// Test that default templates work
	data := map[string]interface{}{
		"Address":         "0x1234567890abcdef",
		"TokenType":       "MATIC",
		"TransactionType": "TP",
		"UserType":        "注册",
		"Status":          "新",
		"Amount":          "20.0",
		"Symbol":          "MATIC",
		"Balance":         "3097.877358",
		"BlockNumber":     "75875560",
		"Timestamp":       "2025-08-31 17:37:22",
		"IP":              "39.144.231.200",
	}

	result, err := formatter.FormatMessage(MessageTypeTransactionIn, data)
	if err != nil {
		t.Errorf("Unexpected error with default template: %v", err)
	}

	// Check that the result contains expected elements from default template
	expectedElements := []string{"🔔polygon-转入", "💰", "区块:", "操作时间:", "备注 : None"}
	for _, element := range expectedElements {
		if !strings.Contains(result, element) {
			t.Errorf("Expected default template to contain '%s', but got: %s", element, result)
		}
	}
}