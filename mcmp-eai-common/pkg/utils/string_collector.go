package utils

import "strings"

// StringCollector collects unique, non-empty strings while preserving the order in
// which they were added. It is intended for identifier lists (e.g. ServiceNow
// sys_ids) which are handed over to an external API and must not contain duplicates
// or empty values.
//
// The zero value is ready to use:
//
//	var collector utils.StringCollector
//	collector.Add("a")
//
// A StringCollector is not safe for concurrent use.
type StringCollector struct {
	values []string
	seen   map[string]struct{}
}

// NewStringCollector creates an empty StringCollector. It is equivalent to using the
// zero value and only exists for readability at the call site.
func NewStringCollector() *StringCollector {
	return &StringCollector{seen: make(map[string]struct{})}
}

// Add appends value after trimming surrounding whitespace. Values which are empty
// after trimming are ignored, as well as values which have already been added.
func (c *StringCollector) Add(value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	// Lazy initialization keeps the zero value usable.
	if c.seen == nil {
		c.seen = make(map[string]struct{})
	}
	if _, exists := c.seen[value]; exists {
		return
	}
	c.seen[value] = struct{}{}
	c.values = append(c.values, value)
}

// AddPtr is the nil-safe variant of Add for optional (nullable) values.
func (c *StringCollector) AddPtr(value *string) {
	if value == nil {
		return
	}
	c.Add(*value)
}

// Values returns the collected strings in insertion order. The result is a copy, so
// the caller cannot modify the collector state. A collector without values returns
// an empty (non-nil) slice.
func (c *StringCollector) Values() []string {
	values := make([]string, len(c.values))
	copy(values, c.values)
	return values
}
