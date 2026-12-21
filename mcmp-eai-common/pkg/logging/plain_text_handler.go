package logging

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
)

// PlainTextHandler is a custom slog.Handler that outputs log messages in plain
// text format with space-separated key=value pairs.
type PlainTextHandler struct {
	writer io.Writer
	level  slog.Level
	// groups holds the currently open groups, outermost first.
	groups []string
	// attrs holds the attributes registered through WithAttrs.
	attrs []slog.Attr
}

// NewPlainTextHandler creates a new PlainTextHandler with the specified writer and level.
func NewPlainTextHandler(writer io.Writer, level slog.Level) *PlainTextHandler {
	return &PlainTextHandler{
		writer: writer,
		level:  level,
	}
}

// Enabled reports whether the handler handles records at the given level.
func (h *PlainTextHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.level
}

// Handle formats a record as "TIMESTAMP [LEVEL] MESSAGE key=value ...".
func (h *PlainTextHandler) Handle(_ context.Context, r slog.Record) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%s [%s] %s", r.Time.Format("2006/01/02 15:04:05"), r.Level.String(), r.Message)

	for _, a := range h.attrs {
		appendAttr(&b, h.groups, a)
	}
	r.Attrs(func(a slog.Attr) bool {
		appendAttr(&b, h.groups, a)
		return true
	})

	_, err := fmt.Fprintln(h.writer, b.String())
	return err
}

// appendAttr renders a resolved attribute. An attribute without a key is
// printed without a name, matching slog's handling of empty keys.
func appendAttr(b *strings.Builder, groups []string, a slog.Attr) {
	a.Value = a.Value.Resolve()
	if a.Equal(slog.Attr{}) {
		return
	}

	key := a.Key
	if len(groups) > 0 && key != "" {
		key = strings.Join(groups, ".") + "." + key
	}

	b.WriteByte(' ')
	if key == "" {
		b.WriteString(a.Value.String())
		return
	}
	b.WriteString(key)
	b.WriteByte('=')
	b.WriteString(a.Value.String())
}

// WithAttrs returns a handler that emits the given attributes on every record.
// The previous implementation returned the receiver unchanged, so every
// logger.With("source", name) silently dropped its context.
func (h *PlainTextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	clone := *h
	clone.attrs = append(slices.Clone(h.attrs), attrs...)
	return &clone
}

// WithGroup returns a handler that prefixes attribute keys with the group name.
//
// Note: this only covers groups established via WithGroup. An inline slog.Group
// in a call such as logger.Info("msg", slog.Group("run", "source", "host1"))
// is not flattened into "run.source=host1".
func (h *PlainTextHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	clone := *h
	clone.groups = append(slices.Clone(h.groups), name)
	return &clone
}
