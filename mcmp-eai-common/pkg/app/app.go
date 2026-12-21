package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/lock"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
)

var ErrWrongNumberOfArguments = errors.New("wrong number of arguments")

// DefaultMaxWorkers caps how many data sources are processed concurrently when
// EAIConfig.MaxWorkers is not set. I/O bound sources benefit from a small
// degree of parallelism, but an unbounded number opens one HTTP session per
// source against the same backend and runs into rate limiting.
const DefaultMaxWorkers = 8

// DataSource defines the interface for a data source (vCenter, NetApp, etc.)
type DataSource[T any] interface {
	// Name returns the unique name of the data source (for logging/locking)
	Name() string
	// IsEnabled checks if the data source is enabled
	IsEnabled() bool
	// FetchData retrieves data from the external source
	FetchData(ctx context.Context) (T, error)
	// ProcessData processes and stores the data
	ProcessData(ctx context.Context, data T) error
}

// EAIConfig contains a common configuration for all EAIs.
//
// LockEnabled controls the single-instance lock for the EAIs that call RunEAI
// directly from their own main function; it is their only lock mechanism.
// EAIs that go through runner.Run pass false: runner.Run acquires the lock
// earlier - before the log file is opened - and a second Acquire inside RunEAI
// would collide with the own PID.
type EAIConfig struct {
	AppName     string
	MaxWorkers  int
	LockEnabled bool
}

func Main(run func(ctx context.Context) error) {
	Bootstrap(func(ctx context.Context) error {
		showVersion := flag.Bool("version", false, "print version information and exit")

		flag.Usage = func() {
			exePath, err := os.Executable()
			if err != nil {
				_, _ = fmt.Fprintf(os.Stderr, "failed to get executable path: %v\n", err)
			}
			_, _ = fmt.Fprintf(flag.CommandLine.Output(), "Usage: %s\n", filepath.Base(exePath))
			flag.PrintDefaults()
		}
		flag.Parse()

		if *showVersion {
			meta := NewEaiMetadata(filepath.Base(os.Args[0]), time.Now())
			_, _ = fmt.Fprintf(flag.CommandLine.Output(), "%s %s (commit %s, %s)\n",
				meta.Name, meta.Version, meta.CommitID, meta.GoVersion)
			return nil
		}

		// flag.NArg only reports arguments left over after flag parsing.
		// Checking len(os.Args) instead would reject every valid flag.
		if flag.NArg() > 0 {
			return ErrWrongNumberOfArguments
		}
		return run(ctx)
	})
}

// RunEAI processes data from multiple sources concurrently using the provided configuration, context, and logger.
// It supports optional locking and metadata injection for data models implementing MetadataHolder.
// Returns a combined error if any source encounters an issue during fetching or processing.
func RunEAI[T any](ctx context.Context, cfg EAIConfig, sources []DataSource[T], logger logging.Logger) error {
	if logger == nil {
		logger = logging.NewNoOpLogger()
	}

	startTime := time.Now()

	// Lock handling (optional). It has to happen before the "Program started"
	// message: a run that immediately aborts because another instance holds the
	// lock must not show up as a full program start in the log.
	if cfg.LockEnabled {
		release, err := lock.Acquire(cfg.AppName)
		if err != nil {
			logger.Error("Another instance is already running, aborting", logging.KeyError, err)
			return err
		}
		defer release()
	}

	logger.Info("Program started", logging.KeyStartedAt, startTime.Format(time.RFC3339))

	workers := cfg.MaxWorkers
	if workers <= 0 {
		workers = DefaultMaxWorkers
	}
	logger.Debug("Concurrency limit configured", "workers", workers)
	semaphore := make(chan struct{}, workers)

	var waitGroup sync.WaitGroup
	errorChannel := make(chan error, len(sources))

	for _, dataSource := range sources {
		if !dataSource.IsEnabled() {
			continue
		}

		waitGroup.Add(1)
		go func(src DataSource[T]) {
			defer waitGroup.Done()

			// Bound the number of concurrently processed sources.
			select {
			case semaphore <- struct{}{}:
			case <-ctx.Done():
				errorChannel <- fmt.Errorf("%s: %w", src.Name(), ctx.Err())
				return
			}
			defer func() { <-semaphore }()

			sourceStartTime := time.Now()
			logger.Info("Starting processing", logging.KeySource, src.Name())

			data, err := src.FetchData(ctx)
			if err != nil {
				logger.Error("FetchData failed", logging.KeySource, src.Name(), logging.KeyError, err)
				errorChannel <- err
				return
			}

			if holder, ok := any(data).(MetadataHolder); ok {
				existingMeta := holder.GetEaiMetadata()
				meta := NewEaiMetadata(cfg.AppName, startTime)
				if existingMeta.Status != "" && existingMeta.Status != "RUNNING" {
					meta.Status = existingMeta.Status
				}
				holder.SetEaiMetadata(meta)
			}

			if err := src.ProcessData(ctx, data); err != nil {
				logger.Error("ProcessData failed", logging.KeySource, src.Name(), logging.KeyError, err)
				errorChannel <- err
				return
			}

			logger.Info("Processing completed",
				logging.KeySource, src.Name(),
				logging.KeyDuration, time.Since(sourceStartTime).String())
		}(dataSource)
	}

	waitGroup.Wait()
	close(errorChannel)

	// Collect errors
	var allErrors error
	for err := range errorChannel {
		allErrors = errors.Join(allErrors, err)
	}

	logger.Info("Program ended",
		logging.KeyDuration, time.Since(startTime).String())

	return allErrors
}
