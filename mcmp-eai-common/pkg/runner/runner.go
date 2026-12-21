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
)

var (
	ErrNoUsableMCMPBackend = errors.New("at least one usable MCMP backend is required")
	ErrNoUsableSource      = errors.New("no usable data source configured")
	ErrTimeoutRequired     = errors.New("GENERAL.TimeoutSeconds must be greater than 0")
	ErrNegativeMaxWorkers  = errors.New("GENERAL.MaxWorkers must not be negative")
)

// acquireLock is the single-instance lock as seen by Run. It is a variable so the
// unit tests can replace it: Run takes the lock before a logger exists, so a real
// PID file under /var/run/user/<uid> would make the suite depend on the
// permissions of the test host.
var acquireLock = lock.Acquire

type Export interface {
	app.MetadataHolder
}

type SourceConfig interface {
	IsEnabled() bool
	Validate() error
}

type GeneralConfig struct {
	TimeoutSeconds int    `mapstructure:"TimeoutSeconds"`
	LockEnabled    *bool  `mapstructure:"LockEnabled"`
	ExportDir      string `mapstructure:"ExportDir"`
	MaxWorkers     int    `mapstructure:"MaxWorkers"`

	// RequireMCMPEndpoint demands at least one usable MCMP backend.
	// Defaults to true so existing TOMLs keep their previous behaviour; an EAI
	// that only writes export files can switch this off.
	RequireMCMPEndpoint *bool `mapstructure:"RequireMCMPEndpoint"`
}

// IsLockEnabled returns true unless LockEnabled is explicitly set to false.
// The single-instance lock is therefore active by default, so existing TOMLs
// that do not contain the key keep their previous (locked) behaviour.
func (g GeneralConfig) IsLockEnabled() bool {
	return g.LockEnabled == nil || *g.LockEnabled
}

// IsMCMPRequired returns true unless RequireMCMPEndpoint is explicitly false.
func (g GeneralConfig) IsMCMPRequired() bool {
	return g.RequireMCMPEndpoint == nil || *g.RequireMCMPEndpoint
}

type AppConfig[S SourceConfig] interface {
	General() GeneralConfig
	LoggingConfig() logging.LogConfig
	// MCMPConfigs and SourceConfigs SHOULD include disabled entries: Run and
	// NewSendTargets apply the central IsEnabled filtering themselves.
	MCMPConfigs() []mcmp.Config
	SourceConfigs() []S
	Validate() error
}

type SourceFactory[T Export, S SourceConfig] func(
	cfg S, general GeneralConfig, targets []datasource.SendTarget, logger logging.Logger,
) (app.DataSource[T], error)

func Run[T Export, S SourceConfig](
	ctx context.Context,
	appName string,
	cfg AppConfig[S],
	newSource SourceFactory[T, S],
) error {
	general := cfg.General()
	if general.TimeoutSeconds <= 0 {
		return ErrTimeoutRequired
	}
	if general.MaxWorkers < 0 {
		return ErrNegativeMaxWorkers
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

	targets, err := mcmp.NewSendTargets(ctx, cfg.MCMPConfigs(), logger)
	if err != nil {
		return fmt.Errorf("invalid MCMP configuration: %w", err)
	}
	if len(targets) == 0 {
		if general.IsMCMPRequired() {
			return ErrNoUsableMCMPBackend
		}
		logger.Warn("No MCMP backend configured, exports are only written to disk")
	}

	activeSources := Active(cfg.SourceConfigs())
	sources := make([]app.DataSource[T], 0, len(activeSources))
	var setupErrs error
	for _, sc := range activeSources {
		// The SourceConfig interface demands Validate(); not calling it left
		// every implementation's check silently unexecuted.
		if err := sc.Validate(); err != nil {
			setupErrs = errors.Join(setupErrs, err)
			logger.Error("Invalid data source configuration", logging.KeyError, err)
			continue
		}
		src, err := newSource(sc, general, targets, logger)
		if err != nil {
			setupErrs = errors.Join(setupErrs, err)
			logger.Error("Failed to create data source", logging.KeyError, err)
			continue
		}
		sources = append(sources, src)
	}

	if len(sources) == 0 {
		if setupErrs != nil {
			return fmt.Errorf("%w: %w", ErrNoUsableSource, setupErrs)
		}
		return ErrNoUsableSource
	}
	// Partial failures must not disappear: the run continues with the usable
	// sources, but the operator has to see what was skipped.
	if setupErrs != nil {
		logger.Error("Some data sources were skipped", logging.KeyError, setupErrs)
	}

	if err := app.RunEAI(ctx, app.EAIConfig{
		AppName:    appName,
		MaxWorkers: general.MaxWorkers,
		// The lock is already held for the whole duration of Run. Acquiring it
		// again inside RunEAI would collide with our own PID. The lock stays a
		// supported RunEAI feature because the EAIs without a runner use it as
		// their only lock mechanism.
		LockEnabled: false,
	}, sources, logger); err != nil {
		return fmt.Errorf("failed to run EAI: %w", err)
	}
	return nil
}
