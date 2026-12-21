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
	"github.com/it-at-m/mcmp/mcmp-eai-ucs/pkg/client/ucs"
	"github.com/it-at-m/mcmp/mcmp-eai-ucs/pkg/processor"
)

const appName = "mcmp-eai-ucs"

var (
	ErrNoUCSSource   = errors.New("at least one active UCS source configuration is required")
	ErrNoMCMPBackend = errors.New("at least one active MCMP configuration is required")
)

// sourceConfig wraps the shared UCS client configuration and records whether the
// block came from the [[UCSM]] or the [[CIMC]] section. The runner filters and
// validates sourceConfig values centrally; the factory uses the flag to build
// the right client and a collision-free export file name.
type sourceConfig struct {
	ucs.Config
	isCIMC bool
}

type Config struct {
	GENERAL runner.GeneralConfig
	LOGGING logging.LogConfig
	UCSM    []ucs.Config
	CIMC    []ucs.Config
	MCMP    []mcmp.Config
}

func (c *Config) General() runner.GeneralConfig    { return c.GENERAL }
func (c *Config) LoggingConfig() logging.LogConfig { return c.LOGGING }
func (c *Config) MCMPConfigs() []mcmp.Config       { return c.MCMP }

// SourceConfigs merges the two TOML sections into one slice and marks the origin,
// so the runner sees a single source type while the factory can still distinguish
// a UCS Manager from a CIMC endpoint.
func (c *Config) SourceConfigs() []sourceConfig {
	sources := make([]sourceConfig, 0, len(c.UCSM)+len(c.CIMC))
	for _, s := range c.UCSM {
		sources = append(sources, sourceConfig{Config: s})
	}
	for _, s := range c.CIMC {
		sources = append(sources, sourceConfig{Config: s, isCIMC: true})
	}
	return sources
}

func (c *Config) Validate() error {
	activeSources := 0
	for i := range c.UCSM {
		if !c.UCSM[i].IsEnabled() {
			continue
		}
		activeSources++
		if err := c.UCSM[i].Validate(); err != nil {
			return fmt.Errorf("UCSM[%d]: %w", i, err)
		}
	}
	for i := range c.CIMC {
		if !c.CIMC[i].IsEnabled() {
			continue
		}
		activeSources++
		if err := c.CIMC[i].Validate(); err != nil {
			return fmt.Errorf("CIMC[%d]: %w", i, err)
		}
	}
	if activeSources == 0 {
		return ErrNoUCSSource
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
	// RequireMCMPEndpoint defaults to true, so existing TOMLs keep their old
	// behaviour. Only an explicit false allows a file-only run.
	if activeMCMP == 0 && c.GENERAL.IsMCMPRequired() {
		return ErrNoMCMPBackend
	}
	return nil
}

func main() {
	app.Main(run)
}

func run(ctx context.Context) error {
	cfg, err := config.LoadConfig[Config](appName)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}
	if err := runner.Run(ctx, appName, cfg, newUCSSource); err != nil {
		return fmt.Errorf("failed to run EAI: %w", err)
	}
	return nil
}

// newUCSSource builds one UCS data source.
//
// Client and processor are constructed here rather than in run, so a broken
// source is reported to the runner as a setup error for exactly that source
// instead of aborting the whole run.
func newUCSSource(
	ucsCfg sourceConfig,
	general runner.GeneralConfig,
	targets []datasource.SendTarget,
	logger logging.Logger,
) (app.DataSource[*processor.Cloud], error) {
	ucsClient, err := ucs.NewClient(ucsCfg.Config, logger, ucsCfg.isCIMC)
	if err != nil {
		return nil, fmt.Errorf("failed to create UCS client for %s: %w", ucsCfg.Hostname, err)
	}

	proc, err := processor.NewProcessor(ucsClient, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create processor for %s: %w", ucsCfg.Hostname, err)
	}

	// The identifier is prefixed with the source kind, so a host listed under both
	// UCSM and CIMC does not overwrite its own export file.
	identifier := "ucsm_" + ucsCfg.Hostname
	if ucsCfg.isCIMC {
		identifier = "cimc_" + ucsCfg.Hostname
	}

	return runner.NewJSONSource[*processor.Cloud](
		appName, identifier, general.ExportDir, proc.AggregateData, targets, logger,
	), nil
}
