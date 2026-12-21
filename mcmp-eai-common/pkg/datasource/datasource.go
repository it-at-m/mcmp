package datasource

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/app"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
)

const (
	defaultFilePermission = 0o644
	exportDirPermission   = 0o755
)

// JSONSender defines the interface for sending JSON data to MCMP
// Both the common and extended clients should implement this interface
type JSONSender interface {
	SendJSON(ctx context.Context, endpoint string, jsonData []byte) error
}

// DataFetcher defines a function that retrieves data of type T.
// This typically wraps the Processor.AggregateData method.
type DataFetcher[T any] func(ctx context.Context) (T, error)

// SendTarget binds a JSONSender to the endpoint it delivers to.
// One target corresponds to exactly one configured backend.
type SendTarget struct {
	Sender   JSONSender
	Endpoint string
}

// JsonFileSource is a generic implementation of the app.DataSource interface.
// It fetches data, marshals it to JSON, and writes it to a file.
type JsonFileSource[T any] struct {
	Hostname       string
	Enabled        bool
	ExportFilename string         // Full filename or pattern
	Fetcher        DataFetcher[T] // The function to call to get data
	Logger         logging.Logger
	Targets        []SendTarget // MCMP backends the generated JSON is delivered to
}

func (s *JsonFileSource[T]) Name() string {
	return s.Hostname
}

func (s *JsonFileSource[T]) IsEnabled() bool {
	return s.Enabled
}

// logger returns the configured logger, falling back to a no-op logger so a
// source constructed without one cannot panic while logging.
func (s *JsonFileSource[T]) logger() logging.Logger {
	if s.Logger == nil {
		return logging.NewNoOpLogger()
	}
	return s.Logger
}

func (s *JsonFileSource[T]) FetchData(ctx context.Context) (T, error) {
	if s.Fetcher == nil {
		var zero T
		return zero, fmt.Errorf("fetcher function is not initialized")
	}
	return s.Fetcher(ctx)
}

// writeFileAtomic writes data to path via a temporary file in the same
// directory. A crash or a timeout can therefore never leave a half written JSON
// document behind, which downstream consumers could not distinguish from an
// empty export.
func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, exportDirPermission); err != nil {
		return fmt.Errorf("failed to create export directory %s: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".export-*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create temporary file in %s: %w", dir, err)
	}
	tmpName := tmp.Name()

	// Best effort cleanup: after a successful rename the file is gone and the
	// Remove call is a no-op.
	defer func() { _ = os.Remove(tmpName) }()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to write temporary file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to flush temporary file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("failed to close temporary file: %w", err)
	}
	// CreateTemp creates the file with 0600; restore the regular read permission
	// the export file had before.
	if err := os.Chmod(tmpName, defaultFilePermission); err != nil {
		return fmt.Errorf("failed to set permissions on %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("failed to rename %s to %s: %w", tmpName, path, err)
	}
	return nil
}

func (s *JsonFileSource[T]) ProcessData(ctx context.Context, data T) error {
	logger := s.logger()
	holder, hasMetadata := any(data).(app.MetadataHolder)

	// 1. Finalize metadata BEFORE marshalling so the delivered payload carries
	//    EndTime and an initial status. Send failures are reflected in the
	//    persisted export file below, never silently as SUCCESS.
	if hasMetadata {
		meta := holder.GetEaiMetadata()
		app.FinalizeMetadata(&meta)
		holder.SetEaiMetadata(meta)
	}

	// 2. Marshal to JSON
	jsonData, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		logger.Error("failed to marshal data to JSON", logging.KeyHostname, s.Hostname, logging.KeyError, err)
		return fmt.Errorf("failed to marshal data: %w", err)
	}

	// 3. Write to File (backup before delivery)
	if err := writeFileAtomic(s.ExportFilename, jsonData); err != nil {
		logger.Error("failed to write data to file", logging.KeyFilename, s.ExportFilename, logging.KeyError, err)
		return fmt.Errorf("failed to write data to file %s: %w", s.ExportFilename, err)
	}

	// 4. Send data to MCMP APIs.
	// Delivery problems are deliberately NOT returned as an error: a single
	// unreachable backend (e.g. while a new version is being deployed) must not
	// abort the whole run. The payload is already persisted in the export file.
	if len(s.Targets) == 0 {
		logger.Warn("no MCMP backend configured, skipping delivery", logging.KeyHostname, s.Hostname)
	}

	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		failed []string
	)
	for _, target := range s.Targets {
		if target.Sender == nil || target.Endpoint == "" {
			logger.Warn("skipping invalid send target",
				logging.KeyHostname, s.Hostname, logging.KeyEndpoint, target.Endpoint)
			continue
		}
		wg.Add(1)
		go func(t SendTarget) {
			defer wg.Done()
			if err := t.Sender.SendJSON(ctx, t.Endpoint, jsonData); err != nil {
				logger.Warn("failed to send data to MCMP API",
					logging.KeyHostname, s.Hostname, logging.KeyEndpoint, t.Endpoint, logging.KeyError, err)
				mu.Lock()
				failed = append(failed, t.Endpoint)
				mu.Unlock()
				return
			}
			logger.Info("Data sent to MCMP API", logging.KeyHostname, s.Hostname, logging.KeyEndpoint, t.Endpoint)
		}(target)
	}
	wg.Wait()

	// 5. If delivery failed for at least one backend, downgrade the status in
	//    the persisted export file so that failures are not reported as SUCCESS.
	if hasMetadata && len(failed) > 0 {
		meta := holder.GetEaiMetadata()
		if meta.Status == "" || meta.Status == "RUNNING" || meta.Status == "SUCCESS" {
			meta.Status = "WARNING"
		}
		holder.SetEaiMetadata(meta)

		if finalJSON, err := json.MarshalIndent(data, "", "  "); err == nil {
			if err := writeFileAtomic(s.ExportFilename, finalJSON); err != nil {
				logger.Warn("failed to update the export status",
					logging.KeyFilename, s.ExportFilename, logging.KeyError, err)
			}
		}

		// One aggregated message per source instead of a scattered warning per
		// endpoint makes the failure visible in monitoring.
		logger.Warn("delivery to at least one MCMP backend failed",
			logging.KeyHostname, s.Hostname, logging.KeyFailedEndpoints, failed)
	}

	logger.Info("Data exported to file", logging.KeyFilename, s.ExportFilename, logging.KeyHostname, s.Hostname)
	return nil
}
