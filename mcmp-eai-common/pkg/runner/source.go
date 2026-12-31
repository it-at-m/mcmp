package runner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/app"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/datasource"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
)

const (
	// maxFilenameLength bounds the base file name (export directory excluded).
	// 255 bytes is the limit of common filesystems; the margin leaves room for
	// the temporary file prefix used while writing atomically.
	maxFilenameLength = 200

	filenamePrefix = "export_"
	filenameExt    = ".json"

	// shortHashLength is the number of hex characters in the disambiguating
	// suffix, and simultaneously the minimum number of characters kept from a
	// name that has to be truncated.
	shortHashLength = 8

	// maxKindLength bounds the application type. A pathological app name must
	// not consume the whole budget and starve the identifier.
	maxKindLength = 40
)

// exportType derives the type from the application name:
// "mcmp-eai-awx" -> "awx", "mcmp-eai-checkmk" -> "checkmk".
func exportType(appName string) string {
	return strings.TrimPrefix(appName, "mcmp-eai-")
}

// SanitizeIdentifier makes a value safe for use in an export filename.
// Only alphanumerics, '.', '_' and '-' survive; everything else is replaced
// with '_'. An empty result falls back to "unknown".
func SanitizeIdentifier(value string) string {
	var b strings.Builder
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r)
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '.' || r == '_' || r == '-':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	if b.Len() == 0 {
		return "unknown"
	}
	return b.String()
}

// shortHash returns the first shortHashLength hex characters of the SHA-256 sum
// of value.
func shortHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])[:shortHashLength]
}

// exportFilename builds "export_<type>_<identifier>[_<hash>].json".
//
// The identifier is sanitized to prevent path traversal. Distinct inputs can
// collapse onto the same sanitized identifier ("a/b" and "a:b" both become
// "a_b"), which would make two sources overwrite each other, so every value that
// had to be transformed additionally carries a content derived suffix. Names
// that are already filename-safe keep their short, unchanged form.
//
// The length limit applies to the complete base name, not only to the
// identifier: "export_awx_" and ".json" are part of what the filesystem counts.
func exportFilename(appName, name, exportDir string) string {
	rawKind := exportType(appName)
	kind := SanitizeIdentifier(rawKind)

	// Bound the kind first so an unusual app name cannot shrink the identifier
	// budget to zero.
	if len(kind) > maxKindLength {
		kind = kind[:maxKindLength] + "_" + shortHash(rawKind)
	}

	// Budget for the identifier and its optional hash suffix: everything that
	// is not already fixed by prefix, kind, separator and extension.
	budget := maxFilenameLength -
		len(filenamePrefix) - len(kind) - 1 /* separator */ - len(filenameExt)

	safeName := SanitizeIdentifier(name)

	// A transformed name needs a hash suffix: "a/b" and "a:b" both sanitize to
	// "a_b" and would otherwise overwrite each other's export file.
	suffix := ""
	if safeName != name {
		suffix = "_" + shortHash(name)
	}

	if len(safeName)+len(suffix) > budget {
		// Truncation always keeps a hash: two long names sharing a prefix must
		// stay distinguishable after being cut to the same length.
		suffix = "_" + shortHash(name)
		keep := budget - len(suffix)
		if keep < 1 {
			keep = 1
		}
		// SanitizeIdentifier only emits ASCII, so slicing cannot split a rune.
		safeName = safeName[:keep]
	}

	filename := filenamePrefix + kind + "_" + safeName + suffix + filenameExt
	if exportDir != "" {
		filename = filepath.Join(exportDir, filename)
	}
	return filename
}

// NewJSONSource builds a JsonFileSource with a uniform export file name:
// "export_<type>_<identifier>.json". See exportFilename for the exact rules.
func NewJSONSource[T Export](
	appName, name, exportDir string,
	fetcher func(ctx context.Context) (T, error),
	targets []datasource.SendTarget,
	logger logging.Logger,
) app.DataSource[T] {
	return &datasource.JsonFileSource[T]{
		// Hostname intentionally keeps the raw value: it is only used for log
		// messages, never as a path component.
		Hostname:       name,
		Enabled:        true,
		ExportFilename: exportFilename(appName, name, exportDir),
		Logger:         logger,
		Targets:        targets,
		Fetcher:        fetcher,
	}
}
