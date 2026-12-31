package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/app"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/mcmp"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/config"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/datasource"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/runner"
	"github.com/it-at-m/mcmp/mcmp-eai-foreman/pkg/processor"
)

const (
	// appName is used for the config file lookup and for the version output.
	appName = "mcmp-eai-foreman"

	// aggregatedSourceName is the identifier of the single data source and therefore
	// part of the export filename ("export_foreman_all.json").
	//
	// Unlike the AWX EAI, the MCMP import endpoint expects one document covering all
	// Foreman instances. Naming the file after a single instance would be wrong: the
	// name would change whenever the instance list is edited and would suggest one
	// payload per instance, which does not exist.
	aggregatedSourceName = "all"
)

var (
	// ErrNoForemanSource is returned when every [[FOREMAN]] block is missing or disabled.
	ErrNoForemanSource = errors.New("at least one active Foreman source configuration is required")
	// ErrNoMCMPBackend is returned when MCMP is required but no backend is active.
	ErrNoMCMPBackend = errors.New("at least one active MCMP configuration is required")
)

// foremanSources bundles all [[FOREMAN]] blocks into the single data source this EAI
// needs. The runner iterates over a list of source configs; here that list contains
// exactly one element, so every instance ends up in one export document that is then
// delivered once per active MCMP backend.
type foremanSources []processor.Config

// IsEnabled reports whether at least one instance is active. A FOREMAN section that
// consists only of disabled blocks is thereby treated like a missing one by the
// runner instead of producing an empty export.
func (s foremanSources) IsEnabled() bool {
	for i := range s {
		if s[i].IsEnabled() {
			return true
		}
	}
	return false
}

// Validate checks every enabled instance and joins the errors, so a config with two
// broken instances reports both instead of only the first one.
func (s foremanSources) Validate() error {
	var errs error
	for i := range s {
		if !s[i].IsEnabled() {
			continue
		}
		if err := s[i].Validate(); err != nil {
			errs = errors.Join(errs, fmt.Errorf("FOREMAN[%d]: %w", i, err))
		}
	}
	return errs
}

// Config maps the TOML file. GENERAL, LOGGING and the MCMP list are identical for
// every EAI of the family, which keeps the configuration files interchangeable.
type Config struct {
	GENERAL runner.GeneralConfig
	LOGGING logging.LogConfig
	FOREMAN []processor.Config
	MCMP    []mcmp.Config
}

func (c *Config) General() runner.GeneralConfig    { return c.GENERAL }
func (c *Config) LoggingConfig() logging.LogConfig { return c.LOGGING }
func (c *Config) MCMPConfigs() []mcmp.Config       { return c.MCMP }

// SourceConfigs returns exactly one element: the aggregate of all Foreman instances.
// Handing the instances over individually would make the runner write and deliver one
// file per instance, which the MCMP backend cannot consume.
func (c *Config) SourceConfigs() []foremanSources { return []foremanSources{c.FOREMAN} }

// Validate is called by the runner before any side effect happens (the global logger
// is only redirected after a successful validation).
func (c *Config) Validate() error {
	sources := foremanSources(c.FOREMAN)
	if !sources.IsEnabled() {
		return ErrNoForemanSource
	}
	if err := sources.Validate(); err != nil {
		return err
	}

	activeMCMP := 0
	for i := range c.MCMP {
		if !c.MCMP[i].IsEnabled() {
			continue
		}
		activeMCMP++
		if err := c.MCMP[i].Validate(); err != nil {
			return fmt.Errorf("MCMP[%d]: %w", i, err)
		}
	}
	// RequireMCMPEndpoint defaults to true, so an existing TOML keeps its previous
	// behaviour. Only an explicit false allows a file-only run.
	if activeMCMP == 0 && c.GENERAL.IsMCMPRequired() {
		return ErrNoMCMPBackend
	}
	return nil
}

func main() {
	// app.Main handles -version, rejects stray arguments and installs the signal
	// handler, so none of that has to be repeated here.
	app.Main(run)
}

func run(ctx context.Context) error {
	cfg, err := config.LoadConfig[Config](appName)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}
	// runner.Run validates, sets up the logger, builds the MCMP targets, applies the
	// timeout and the single-instance lock, and injects the metadata into the export.
	return runner.Run(ctx, appName, cfg, newForemanSource)
}

// newForemanSource builds the single data source of this EAI. The factory is called
// once by the runner with the aggregated source config.
func newForemanSource(
	cfgs foremanSources,
	general runner.GeneralConfig,
	targets []datasource.SendTarget,
	logger logging.Logger,
) (app.DataSource[*processor.ForemanData], error) {
	proc, err := processor.NewProcessor(cfgs, logger)
	if err != nil {
		return nil, err
	}

	// NewJSONSource derives the export filename from the app name and the identifier:
	// export_foreman_all.json. It also writes the file and delivers it to every target.
	return runner.NewJSONSource[*processor.ForemanData](
		appName, aggregatedSourceName, general.ExportDir, proc.Fetch, targets, logger,
	), nil
}
