package logging

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestPlainTextHandler_KeepsWithAttrs(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(NewPlainTextHandler(&buf, slog.LevelDebug)).With("source", "host1")

	logger.Info("starting")

	out := buf.String()
	if !strings.Contains(out, "source=host1") {
		t.Fatalf("attribute passed to With() was dropped: %q", out)
	}
	if !strings.Contains(out, "starting") {
		t.Fatalf("message missing: %q", out)
	}
}

func TestPlainTextHandler_GroupPrefixesKey(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(NewPlainTextHandler(&buf, slog.LevelDebug)).WithGroup("run")

	logger.Info("starting", "source", "host1")

	if out := buf.String(); !strings.Contains(out, "run.source=host1") {
		t.Fatalf("group was not applied: %q", out)
	}
}
