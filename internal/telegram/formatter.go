package telegram

import (
	"bytes"
	"fmt"
	"text/template"

	"polygon-address-monitor/internal/config"
)

// StandardFormatter implements MessageFormatter with configurable templates
type StandardFormatter struct {
	templates map[MessageType]*template.Template
	config    *config.TelegramConfig
}

// NewStandardFormatter creates a new StandardFormatter with the given configuration
func NewStandardFormatter(cfg *config.TelegramConfig) (*StandardFormatter, error) {
	formatter := &StandardFormatter{
		templates: make(map[MessageType]*template.Template),
		config:    cfg,
	}

	if err := formatter.loadTemplates(); err != nil {
		return nil, fmt.Errorf("failed to load templates: %w", err)
	}

	return formatter, nil
}

// loadTemplates loads and parses all message templates
func (f *StandardFormatter) loadTemplates() error {
	templateConfigs := map[MessageType]string{
		MessageTypeTransactionIn:  f.config.Templates.TransactionIn,
		MessageTypeTransactionOut: f.config.Templates.TransactionOut,
		MessageTypeSystemStatus:   f.config.Templates.SystemStatus,
		MessageTypeLargeAmount:    f.config.Templates.LargeAmount,
	}

	for msgType, templateStr := range templateConfigs {
		if templateStr == "" {
			// Use default template if not configured
			templateStr = f.getDefaultTemplate(msgType)
		}

		tmpl, err := template.New(string(msgType)).Parse(templateStr)
		if err != nil {
			return fmt.Errorf("failed to parse template for %s: %w", msgType, err)
		}

		f.templates[msgType] = tmpl
	}

	return nil
}

// FormatMessage formats a message according to the specified type and data
func (f *StandardFormatter) FormatMessage(msgType MessageType, data map[string]interface{}) (string, error) {
	// Validate data first
	if err := f.ValidateData(msgType, data); err != nil {
		return "", fmt.Errorf("data validation failed: %w", err)
	}

	// Ensure required data fields are present with defaults
	f.setDefaults(msgType, data)

	tmpl, exists := f.templates[msgType]
	if !exists {
		return "", fmt.Errorf("template not found for message type: %s", msgType)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("failed to execute template: %w", err)
	}

	return buf.String(), nil
}

// ValidateData validates that the required data fields are present for the message type
func (f *StandardFormatter) ValidateData(msgType MessageType, data map[string]interface{}) error {
	requiredFields := f.getRequiredFields(msgType)

	for _, field := range requiredFields {
		if _, exists := data[field]; !exists {
			return fmt.Errorf("required field '%s' missing for message type %s", field, msgType)
		}
	}

	return nil
}

// getRequiredFields returns the required fields for each message type
func (f *StandardFormatter) getRequiredFields(msgType MessageType) []string {
	switch msgType {
	case MessageTypeTransactionIn, MessageTypeTransactionOut:
		return []string{
			"Address", "TokenType", "TransactionType", "UserType", "Status",
			"Amount", "Symbol", "Balance", "BlockNumber", "Timestamp", "IP",
		}
	case MessageTypeSystemStatus:
		return []string{
			"Status", "AddressCount", "LastUpdate", "DailyStats",
		}
	case MessageTypeLargeAmount:
		return []string{
			"Address", "Amount", "Symbol", "Direction", "Timestamp",
		}
	default:
		return []string{}
	}
}

// setDefaults sets default values for optional fields
func (f *StandardFormatter) setDefaults(msgType MessageType, data map[string]interface{}) {
	switch msgType {
	case MessageTypeTransactionIn, MessageTypeTransactionOut:
		// Set default location if not provided
		if _, exists := data["Location"]; !exists {
			data["Location"] = "未知位置"
		}
		
		// Set default notes
		if _, exists := data["Notes"]; !exists {
			data["Notes"] = ""
		}

		// Ensure OtherBalance and OtherSymbol are present
		if _, exists := data["OtherBalance"]; !exists {
			data["OtherBalance"] = ""
		}
		if _, exists := data["OtherSymbol"]; !exists {
			data["OtherSymbol"] = ""
		}

		// Set default register time if not provided
		if _, exists := data["RegisterTime"]; !exists {
			data["RegisterTime"] = ""
		}
	}
}

// getDefaultTemplate returns the default template for a message type if not configured
func (f *StandardFormatter) getDefaultTemplate(msgType MessageType) string {
	switch msgType {
	case MessageTypeTransactionIn:
		return `🔔polygon-转入{{.TokenType}}({{.TransactionType}},{{.UserType}},{{.Status}})
{{.Address}}
转入: +{{.Amount}} {{.Symbol}} 💰
{{.Symbol}}余额: {{.Balance}}
{{if .OtherBalance}}{{.OtherSymbol}}余额: {{.OtherBalance}}
{{end}}区块: {{.BlockNumber}}
操作时间: {{.Timestamp}}
{{if .RegisterTime}}注册时间: {{.RegisterTime}}
{{end}}地址 : {{.Location}},{{.IP}}
{{if .Notes}}备注 : {{.Notes}}{{else}}备注 : None{{end}}`

	case MessageTypeTransactionOut:
		return `🔔polygon-转出{{.TokenType}}({{.TransactionType}},{{.UserType}},{{.Status}})
{{.Address}}
转出: -{{.Amount}} {{.Symbol}} 💰
{{.Symbol}}余额: {{.Balance}}
{{if .OtherBalance}}{{.OtherSymbol}}余额: {{.OtherBalance}}
{{end}}区块: {{.BlockNumber}}
操作时间: {{.Timestamp}}
{{if .RegisterTime}}注册时间: {{.RegisterTime}}
{{end}}地址 : {{.Location}},{{.IP}}
{{if .Notes}}备注 : {{.Notes}}{{else}}备注 : None{{end}}`

	case MessageTypeSystemStatus:
		return `⚙️ *系统状态*

**状态**: {{.Status}}
**监控地址**: {{.AddressCount}}个
**最后更新**: {{.LastUpdate}}
**24小时统计**: {{.DailyStats}}`

	case MessageTypeLargeAmount:
		return `⚠️ *大额交易提醒*

**地址**: ` + "`{{.Address}}`" + `
**金额**: {{.Amount}} {{.Symbol}}
**类型**: {{.Direction}}
**时间**: {{.Timestamp}}`

	default:
		return "{{.}}"
	}
}

// CreateTransactionData creates standardized transaction data for formatting
func CreateTransactionData(address, tokenType, transactionType, userType, status, amount, symbol, balance, blockNumber, timestamp, ip string) map[string]interface{} {
	return map[string]interface{}{
		"Address":         address,
		"TokenType":       tokenType,
		"TransactionType": transactionType,
		"UserType":        userType,
		"Status":          status,
		"Amount":          amount,
		"Symbol":          symbol,
		"Balance":         balance,
		"BlockNumber":     blockNumber,
		"Timestamp":       timestamp,
		"IP":             ip,
	}
}

// CreateSystemStatusData creates system status data for formatting
func CreateSystemStatusData(status, addressCount, lastUpdate, dailyStats string) map[string]interface{} {
	return map[string]interface{}{
		"Status":       status,
		"AddressCount": addressCount,
		"LastUpdate":   lastUpdate,
		"DailyStats":   dailyStats,
	}
}

// CreateLargeAmountData creates large amount alert data for formatting
func CreateLargeAmountData(address, amount, symbol, direction, timestamp string) map[string]interface{} {
	return map[string]interface{}{
		"Address":   address,
		"Amount":    amount,
		"Symbol":    symbol,
		"Direction": direction,
		"Timestamp": timestamp,
	}
}