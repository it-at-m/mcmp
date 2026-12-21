package logging

import (
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"strings"

	"gopkg.in/natefinch/lumberjack.v2"
)

// SetupGlobalLogger initializes a StructuredLogger with defaults and redirects standard library logging.
func SetupGlobalLogger(config LogConfig) (*StructuredLogger, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}
	config.SetDefaults()

	logger, err := NewStructuredLogger(config)
	if err != nil {
		return nil, err
	}

	log.SetOutput(logger.GetWriter())
	log.SetPrefix("[STDLIB] ")
	log.SetFlags(0)

	return logger, nil
}

// StructuredLogger provides structured logging capabilities with support for different
// log levels, file rotation, and configurable output destinations.
// It wraps Go's structured logging (slog) with additional functionality for
// production use cases like file rotation and retention policies.
type StructuredLogger struct {
	logger  *slog.Logger
	writer  io.Writer // Store the writer for external use
	closers []io.Closer
}

// Close flushes and closes the underlying writers, e.g. the rotating log file.
// Without it the last lines written by a short lived cronjob container can be
// lost because lumberjack buffers writes.
func (sl *StructuredLogger) Close() error {
	var err error
	for _, c := range sl.closers {
		err = errors.Join(err, c.Close())
	}
	sl.closers = nil
	return err
}

// NewStructuredLogger creates a new StructuredLogger instance with the specified configuration.
// It sets up output destinations, log levels, and file rotation based on the provided config.
//
// Parameters:
//   - config: LogConfig containing all logging configuration options
//
// Returns:
//   - *StructuredLogger: A configured logger ready for use
//   - error: An error if setup fails (invalid config, file permissions, etc.)
//
// Example:
//
//	config := LogConfig{
//		Level:      "INFO",
//		Output:     "file",
//		Filename:   "/var/log/app.log",
//		MaxSize:    100,
//		MaxBackups: 3,
//		MaxAge:     28,
//		Compress:   true,
//	}
//	logger, err := NewStructuredLogger(config)
func NewStructuredLogger(config LogConfig) (*StructuredLogger, error) {
	config.SetDefaults()

	// Parse log level
	var level slog.Level
	switch strings.ToUpper(config.Level) {
	case LevelDebug:
		level = slog.LevelDebug
	case LevelInfo:
		level = slog.LevelInfo
	case LevelWarn:
		level = slog.LevelWarn
	case LevelError:
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	// Configure the rotating file writer once; the output switch below only
	// decides whether it is used directly, wrapped or not at all.
	var rotator *lumberjack.Logger
	if isFileOutput(config.Output) {
		rotator = &lumberjack.Logger{
			Filename:   config.Filename,
			MaxSize:    config.MaxSize,
			MaxBackups: config.MaxBackups,
			MaxAge:     config.MaxAge,
			Compress:   config.Compress,
		}

		// lumberjack opens the file lazily on the first write and slog discards the
		// error returned by the handler. Without this check a typo in Filename or a
		// missing permission silences the whole run: the process keeps going, every
		// log line is lost and only the final error on stderr stays visible.
		//
		// A configured log file that cannot be written is a configuration error, so
		// this fails even for Output = "both" where stderr would still work. Silently
		// downgrading the configured destination would hide the broken setup.
		if err := checkWritable(rotator.Filename); err != nil {
			return nil, err
		}
	}

	var writer io.Writer
	switch strings.ToLower(config.Output) {
	case OutputFile:
		writer = rotator
	case OutputBoth:
		writer = io.MultiWriter(os.Stderr, rotator)
	default:
		writer = os.Stderr
	}

	opts := &slog.HandlerOptions{
		Level: level,
	}

	var handler slog.Handler
	switch strings.ToLower(config.Format) {
	case FormatJSON:
		handler = slog.NewJSONHandler(writer, opts)
	case FormatText:
		handler = slog.NewTextHandler(writer, opts)
	default:
		handler = NewPlainTextHandler(writer, level)
	}

	// Stamp the PID on every record. Several instances write into the same log
	// file (a slow run overlaps the next cron start), and without the PID a line
	// of the dying instance looks like it belongs to the running one.
	handler = handler.WithAttrs([]slog.Attr{slog.Int(KeyPID, os.Getpid())})

	logger := slog.New(handler)

	var closers []io.Closer
	if rotator != nil {
		closers = append(closers, rotator)
	}

	return &StructuredLogger{
		logger:  logger,
		writer:  writer,
		closers: closers,
	}, nil
}

// Info logs an informational message with optional key-value attributes.
func (sl *StructuredLogger) Info(msg string, args ...any) {
	sl.logger.Info(msg, args...)
}

// Debug logs a debug message with optional key-value attributes.
// Only outputs if debug level is enabled.
func (sl *StructuredLogger) Debug(msg string, args ...any) {
	sl.logger.Debug(msg, args...)
}

// Warn logs a warning message with optional key-value attributes.
func (sl *StructuredLogger) Warn(msg string, args ...any) {
	sl.logger.Warn(msg, args...)
}

// Error logs an error message with optional key-value attributes.
func (sl *StructuredLogger) Error(msg string, args ...any) {
	sl.logger.Error(msg, args...)
}

// Printf provides compatibility with the Logger interface.
// Maps to Info level for compatibility.
func (sl *StructuredLogger) Printf(format string, v ...interface{}) {
	// If it's a simple string without placeholders, use it as is.
	// Otherwise, format it first.
	if len(v) == 0 {
		sl.logger.Info(format)
	} else {
		sl.logger.Info(fmt.Sprintf(format, v...))
	}
}

// DebugPrintf provides conditional debug logging with Printf-style formatting.
func (sl *StructuredLogger) DebugPrintf(format string, args ...interface{}) {
	if len(args) == 0 {
		sl.logger.Debug(format)
	} else {
		sl.logger.Debug(fmt.Sprintf(format, args...))
	}
}

// GetWriter returns the underlying io.Writer used by this logger.
// This can be useful for integrating with other logging systems like GORM.
func (sl *StructuredLogger) GetWriter() io.Writer {
	return sl.writer
}

// checkWritable verifies that a log file can be created or appended to without
// changing its content. The file is opened once and closed again; the actual
// writing is still done by lumberjack.
//
// The permission 0644 matches what lumberjack itself uses for a new file.
func checkWritable(filename string) error {
	f, err := os.OpenFile(filename, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("log file %q is not writable: %w", filename, err)
	}
	return f.Close()
}
