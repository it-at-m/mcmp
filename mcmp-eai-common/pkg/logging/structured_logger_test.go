package logging

import (
	"os"
	"path/filepath"
	"testing"
)

// A log file whose parent is a regular file can never be opened, on every OS:
// opening it yields ENOTDIR (Unix) respectively an equivalent error on Windows.
// Before checkWritable this configuration was accepted and the whole run logged
// into the void, because lumberjack opens the file lazily and slog drops the
// handler error.
func TestNewStructuredLogger_RejectsUnwritableFile(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatalf("preparing blocker file: %v", err)
	}

	_, err := NewStructuredLogger(LogConfig{
		Level:    LevelInfo,
		Output:   OutputFile,
		Format:   FormatPlain,
		Filename: filepath.Join(blocker, "app.log"),
	})
	if err == nil {
		t.Fatal("expected an error for an unwritable log file")
	}
}

func TestNewStructuredLogger_AcceptsWritableFile(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "app.log")

	logger, err := NewStructuredLogger(LogConfig{
		Level:    LevelInfo,
		Output:   OutputFile,
		Format:   FormatPlain,
		Filename: filename,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer func() { _ = logger.Close() }()

	logger.Info("hello")

	if err := logger.Close(); err != nil {
		t.Fatalf("closing the logger failed: %v", err)
	}

	content, err := os.ReadFile(filename)
	if err != nil {
		t.Fatalf("reading the log file: %v", err)
	}
	if len(content) == 0 {
		t.Fatal("expected at least one log line in the file")
	}
}

// Output without a file component must not touch the filesystem, so an empty
// Filename stays valid for console logging.
func TestNewStructuredLogger_ConsoleOutputIgnoresFilename(t *testing.T) {
	logger, err := NewStructuredLogger(LogConfig{
		Level:  LevelError,
		Output: OutputConsole,
		Format: FormatPlain,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer func() { _ = logger.Close() }()
}
