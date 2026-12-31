package source

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/app"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/datasource"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
)

const (
	filenamePrefix = "export_db_"
	filenameExt    = ".json"
)

var unsafeFilenameChars = regexp.MustCompile(`[^a-z0-9_-]+`)

// sanitize turns an arbitrary database type into a filename safe slug,
// e.g. "MS SQL Server" -> "ms_sql_server".
func sanitize(dbType string) string {
	slug := unsafeFilenameChars.ReplaceAllString(strings.ToLower(strings.TrimSpace(dbType)), "_")
	slug = strings.Trim(slug, "_")
	if slug == "" {
		return "unknown"
	}
	return slug
}

// NewDatabaseSource builds the single data source of a database EAI.
//
// Every database EAI exports all of its servers into one document, so the export
// file is named after the database type only: export_db_<type>.json. The
// identifier based naming of commonrunner.NewJSONSource would repeat the type
// ("export_db-mariadb_mariadb.json") and is therefore not used here.
func NewDatabaseSource[T any](
	dbType, exportDir string,
	fetcher datasource.DataFetcher[T],
	targets []datasource.SendTarget,
	logger logging.Logger,
) app.DataSource[T] {
	filename := filenamePrefix + sanitize(dbType) + filenameExt
	if exportDir != "" {
		filename = filepath.Join(exportDir, filename)
	}

	return &datasource.JsonFileSource[T]{
		Hostname:       dbType,
		Enabled:        true,
		ExportFilename: filename,
		Logger:         logger,
		Targets:        targets,
		Fetcher:        fetcher,
	}
}

// Filename is exposed for tests that need the derived name without building a
// source.
func Filename(dbType, exportDir string) string {
	filename := fmt.Sprintf("%s%s%s", filenamePrefix, sanitize(dbType), filenameExt)
	if exportDir != "" {
		filename = filepath.Join(exportDir, filename)
	}
	return filename
}
