package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/app"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/mcmp"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/datasource"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/lock"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
	commonrunner "github.com/it-at-m/mcmp/mcmp-eai-common/pkg/runner"
	"github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/processor"
)

// ErrNoDiscoveryBackend reports a configuration without a usable discovery backend.
// A database EAI always needs exactly one backend to enumerate its servers, so
// MCMP is mandatory for this family even though commonrunner allows disabling it.
var ErrNoDiscoveryBackend = errors.New("no MCMP backend with DiscoveryBackend enabled is configured")

// acquireLock is the single-instance lock as seen by Run. It is a variable so the
// unit tests can replace it: Run takes the lock before a logger exists, so a real
// PID file under /var/run/user/<uid> would make the suite depend on the
// permissions of the test host.
var acquireLock = lock.Acquire

// runEAI is a seam for the unit tests: app.RunEAI performs the real export
// (writing the export file, delivering to MCMP) and must not run inside a
// test. Production always reaches app.RunEAI through this wrapper.
//
// The single-instance lock is NOT part of this wrapper: Run acquires it before
// the logger exists and passes LockEnabled=false. A mistake in the forwarded
// arguments is only caught in production, because the wrapper body below is
// never executed by the test suite - TestRun_HappyPath therefore asserts the
// forwarded app.EAIConfig, including LockEnabled.
type runEAIFunc func(
	ctx context.Context,
	cfg app.EAIConfig,
	sources []app.DataSource[*processor.Export],
	logger *logging.StructuredLogger,
) error

// runEAI is a seam for the unit tests: app.RunEAI performs the real export and
// must not run inside a test.
var runEAI runEAIFunc = func(
	ctx context.Context,
	cfg app.EAIConfig,
	sources []app.DataSource[*processor.Export],
	logger *logging.StructuredLogger,
) error {
	return app.RunEAI(ctx, cfg, sources, logger)
}

// AppConfig is the database variant of commonrunner.AppConfig.
//
// A database EAI has exactly one data source (its database type) that aggregates
// every server found through the MCMP discovery backend, therefore it exposes a
// single ProcessorConfig instead of a list of SourceConfigs.
type AppConfig[P any] interface {
	General() commonrunner.GeneralConfig
	LoggingConfig() logging.LogConfig
	MCMPConfigs() []mcmp.Config
	ProcessorConfig() P
	Validate() error
}

// SourceFactory builds the single database data source. Unlike
// commonrunner.SourceFactory it additionally receives the discovery client,
// which is required to enumerate the database servers.
type SourceFactory[P any] func(
	cfg P,
	discovery *mcmp.Client,
	general commonrunner.GeneralConfig,
	targets []datasource.SendTarget,
	logger logging.Logger,
) (app.DataSource[*processor.Export], error)

// Run mirrors commonrunner.Run but adds the discovery client plumbing.
func Run[P any](ctx context.Context, appName string, cfg AppConfig[P], newSource SourceFactory[P]) error {
	general := cfg.General()
	if general.TimeoutSeconds <= 0 {
		return commonrunner.ErrTimeoutRequired
	}
	if general.MaxWorkers < 0 {
		return commonrunner.ErrNegativeMaxWorkers
	}

	// Validate before any side effect. SetupGlobalLogger redirects the global
	// stdlib logger, so it must run only after the configuration is known good.
	if err := cfg.LoggingConfig().Validate(); err != nil {
		return fmt.Errorf("invalid logging configuration: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}

	// Acquire the single-instance lock before the logger is initialised. A second
	// instance must not open the rotating log file the running one is still
	// writing to, so it has to fail before logging.SetupGlobalLogger is reached.
	// There is no logger yet, Bootstrap reports the returned error on stderr.
	if general.IsLockEnabled() {
		release, err := acquireLock(appName)
		if err != nil {
			return fmt.Errorf("failed to run EAI: %w", err)
		}
		defer release()
	}

	ctx, cancel := context.WithTimeout(ctx, time.Duration(general.TimeoutSeconds)*time.Second)
	defer cancel()

	logger, err := logging.SetupGlobalLogger(cfg.LoggingConfig())
	if err != nil {
		return fmt.Errorf("failed to initialize logger: %w", err)
	}
	// Flush and close rotating log files, otherwise the last lines of a short
	// lived cronjob container may be lost.
	defer func() {
		if closeErr := logger.Close(); closeErr != nil {
			_, _ = fmt.Fprintf(os.Stderr, "warning: closing the logger failed: %v\n", closeErr)
		}
	}()

	targets, discovery, err := newClients(ctx, cfg.MCMPConfigs(), logger)
	if err != nil {
		return fmt.Errorf("invalid MCMP configuration: %w", err)
	}

	src, err := newSource(cfg.ProcessorConfig(), discovery, general, targets, logger)
	if err != nil {
		return fmt.Errorf("failed to create data source: %w", err)
	}

	if err := runEAI(ctx, app.EAIConfig{
		AppName:    appName,
		MaxWorkers: general.MaxWorkers,
		// The lock is already held for the whole duration of Run. Acquiring it
		// again inside RunEAI would collide with our own PID and make every run
		// fail with ErrAlreadyRunning - naming the process itself.
		LockEnabled: false,
	}, []app.DataSource[*processor.Export]{src}, logger); err != nil {
		return fmt.Errorf("failed to run EAI: %w", err)
	}
	return nil
}

// newClients builds one client per enabled backend, binds it to its endpoint and
// identifies the unique discovery backend.
//
// This intentionally does not reuse mcmp.NewSendTargets: that helper drops the
// mapping between a target and its originating Config, which is exactly what the
// discovery selection needs. Disabled backends are still skipped silently.
func newClients(
	ctx context.Context, cfgs []mcmp.Config, logger logging.Logger,
) ([]datasource.SendTarget, *mcmp.Client, error) {
	targets := make([]datasource.SendTarget, 0, len(cfgs))
	var discovery *mcmp.Client
	var errs error

	for i := range cfgs {
		cfg := &cfgs[i]
		if !cfg.IsEnabled() {
			logger.Debug("Skipping disabled MCMP backend",
				logging.KeyIndex, i, logging.KeyEndpoint, cfg.ApiEndpoint)
			continue
		}

		client, err := mcmp.NewClient(ctx, cfg.ToClientConfig(), logger)
		if err != nil {
			errs = errors.Join(errs, fmt.Errorf("MCMP backend #%d (%s): %w", i, cfg.ApiEndpoint, err))
			continue
		}
		targets = append(targets, datasource.SendTarget{Sender: client, Endpoint: cfg.ApiEndpoint})

		if !client.IsDiscoveryBackend() {
			continue
		}
		if discovery != nil {
			errs = errors.Join(errs, fmt.Errorf(
				"MCMP backend #%d (%s): DiscoveryBackend is already enabled on another backend", i, cfg.ApiEndpoint))
			continue
		}
		discovery = client
	}

	if errs != nil {
		return nil, nil, errs
	}
	if discovery == nil {
		return nil, nil, ErrNoDiscoveryBackend
	}
	return targets, discovery, nil
}
