package logger

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/natefinch/lumberjack.v2"
)

// Logger wraps slog.Logger with additional functionality
type Logger struct {
	*slog.Logger
}

// Config holds logger configuration
type Config struct {
	Level      string
	Format     string
	Output     string
	Filename   string
	MaxSize    int
	MaxAge     int
	MaxBackups int
	Compress   bool
}

// New creates a new logger with default configuration
func New() *Logger {
	cfg := &Config{
		Level:      "info",
		Format:     "json",
		Output:     "stdout",
		MaxSize:    100,
		MaxAge:     7,
		MaxBackups: 3,
		Compress:   true,
	}
	return NewWithConfig(cfg)
}

// NewWithConfig creates a new logger with the provided configuration
func NewWithConfig(cfg *Config) *Logger {
	var writer io.Writer
	var handler slog.Handler
	
	// Determine output writer
	switch strings.ToLower(cfg.Output) {
	case "file":
		if cfg.Filename != "" {
			// Ensure log directory exists
			logDir := filepath.Dir(cfg.Filename)
			if logDir != "." {
				os.MkdirAll(logDir, 0755)
			}
			
			writer = &lumberjack.Logger{
				Filename:   cfg.Filename,
				MaxSize:    cfg.MaxSize,
				MaxAge:     cfg.MaxAge,
				MaxBackups: cfg.MaxBackups,
				Compress:   cfg.Compress,
			}
		} else {
			writer = os.Stdout
		}
	case "stderr":
		writer = os.Stderr
	default:
		writer = os.Stdout
	}
	
	// Parse log level
	level := parseLevel(cfg.Level)
	
	// Create handler options
	opts := &slog.HandlerOptions{
		Level: level,
		AddSource: level == slog.LevelDebug,
	}
	
	// Create handler based on format
	switch strings.ToLower(cfg.Format) {
	case "text":
		handler = slog.NewTextHandler(writer, opts)
	default:
		handler = slog.NewJSONHandler(writer, opts)
	}
	
	logger := slog.New(handler)
	
	return &Logger{Logger: logger}
}

// parseLevel converts string level to slog.Level
func parseLevel(level string) slog.Level {
	switch strings.ToLower(level) {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	case "fatal":
		return slog.LevelError // slog doesn't have fatal, using error
	default:
		return slog.LevelInfo
	}
}

// Fatal logs a fatal message and exits the program
func (l *Logger) Fatal(msg string, args ...any) {
	l.Error(msg, args...)
	os.Exit(1)
}

// WithContext creates a new logger with context fields
func (l *Logger) WithContext(args ...any) *Logger {
	return &Logger{Logger: l.Logger.With(args...)}
}

// WithGroup creates a new logger with a group name
func (l *Logger) WithGroup(name string) *Logger {
	return &Logger{Logger: l.Logger.WithGroup(name)}
}

// Close closes the logger (useful for file-based loggers)
func (l *Logger) Close() error {
	// If the handler is using lumberjack, we should close it
	// This is a simplified implementation
	return nil
}