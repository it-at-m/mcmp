package logging

import (
	"fmt"
	"strings"
)

// Supported log levels.
const (
	LevelDebug = "DEBUG"
	LevelInfo  = "INFO"
	LevelWarn  = "WARN"
	LevelError = "ERROR"
)

// Supported output destinations.
const (
	OutputConsole = "console"
	OutputFile    = "file"
	OutputBoth    = "both"
)

// Supported output formats.
const (
	FormatJSON  = "json"
	FormatText  = "text"
	FormatPlain = "plain"
)

// DefaultLogFilename is used when file output is enabled without an explicit Filename.
const DefaultLogFilename = "application.log"

type LogConfig struct {
	Level      string // DEBUG, INFO, WARN, ERROR
	Output     string // console, file, both
	Format     string // json, text, plain
	Filename   string // log file path
	MaxSize    int    // maximum size in megabytes before rotation
	MaxBackups int    // maximum number of old files to retain
	MaxAge     int    // maximum days to retain old files
	Compress   bool   // compress rotated files with gzip
}

// isFileOutput reports whether the destination writes to a log file.
func isFileOutput(output string) bool {
	switch strings.ToLower(strings.TrimSpace(output)) {
	case OutputFile, OutputBoth:
		return true
	}
	return false
}

// SetDefaults sets default values for configuration fields that are empty or zero.
func (c *LogConfig) SetDefaults() {
	if strings.TrimSpace(c.Level) == "" {
		c.Level = LevelInfo
	} else {
		c.Level = strings.ToUpper(strings.TrimSpace(c.Level))
	}

	if strings.TrimSpace(c.Output) == "" {
		c.Output = OutputConsole
	} else {
		c.Output = strings.ToLower(strings.TrimSpace(c.Output))
	}

	if strings.TrimSpace(c.Format) == "" {
		c.Format = FormatPlain
	} else {
		c.Format = strings.ToLower(strings.TrimSpace(c.Format))
	}

	// The fallback for the file name now lives here instead of being repeated
	// in every branch of NewStructuredLogger.
	if isFileOutput(c.Output) && strings.TrimSpace(c.Filename) == "" {
		c.Filename = DefaultLogFilename
	}

	if c.MaxSize == 0 {
		c.MaxSize = 100
	}
	if c.MaxBackups == 0 {
		c.MaxBackups = 3
	}
	if c.MaxAge == 0 {
		c.MaxAge = 28
	}
}

// Validate reports values that would otherwise be silently replaced by a
// default - e.g. Format = "jsno" turning a production JSON log into plain text
// without any hint.
//
// It uses a value receiver so it can be called on the result of an interface
// method such as AppConfig.LoggingConfig().
func (c LogConfig) Validate() error {
	var problems []string

	switch strings.ToUpper(strings.TrimSpace(c.Level)) {
	case "", LevelDebug, LevelInfo, LevelWarn, LevelError:
	default:
		problems = append(problems, fmt.Sprintf(
			"Level %q is invalid (allowed: %s, %s, %s, %s)",
			c.Level, LevelDebug, LevelInfo, LevelWarn, LevelError))
	}

	switch strings.ToLower(strings.TrimSpace(c.Output)) {
	case "", OutputConsole, OutputFile, OutputBoth:
	default:
		problems = append(problems, fmt.Sprintf(
			"Output %q is invalid (allowed: %s, %s, %s)",
			c.Output, OutputConsole, OutputFile, OutputBoth))
	}

	switch strings.ToLower(strings.TrimSpace(c.Format)) {
	case "", FormatJSON, FormatText, FormatPlain:
	default:
		problems = append(problems, fmt.Sprintf(
			"Format %q is invalid (allowed: %s, %s, %s)",
			c.Format, FormatJSON, FormatText, FormatPlain))
	}

	if c.MaxSize < 0 {
		problems = append(problems, "MaxSize must not be negative")
	}
	if c.MaxBackups < 0 {
		problems = append(problems, "MaxBackups must not be negative")
	}
	if c.MaxAge < 0 {
		problems = append(problems, "MaxAge must not be negative")
	}

	if len(problems) > 0 {
		return fmt.Errorf("invalid logging configuration: %s", strings.Join(problems, "; "))
	}
	return nil
}
