package blockchain

import (
	"polygon-address-monitor/pkg/logger"
)

// LoggerAdapter adapts our logger to the blockchain package interface
type LoggerAdapter struct {
	logger *logger.Logger
}

// NewLoggerAdapter creates a new logger adapter
func NewLoggerAdapter() *LoggerAdapter {
	return &LoggerAdapter{
		logger: logger.New().WithGroup("blockchain"),
	}
}

// Info logs an info message with fields
func (l *LoggerAdapter) Info(msg string, fields ...interface{}) {
	l.logger.Info(msg, fields...)
}

// Warn logs a warning message with fields
func (l *LoggerAdapter) Warn(msg string, fields ...interface{}) {
	l.logger.Warn(msg, fields...)
}

// Error logs an error message with fields
func (l *LoggerAdapter) Error(msg string, fields ...interface{}) {
	l.logger.Error(msg, fields...)
}

// Debug logs a debug message with fields
func (l *LoggerAdapter) Debug(msg string, fields ...interface{}) {
	l.logger.Debug(msg, fields...)
}