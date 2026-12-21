package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/it-at-m/mcmp/mcmp-eai-checkmk/pkg/client/checkmk"
	"github.com/it-at-m/mcmp/mcmp-eai-checkmk/pkg/processor"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/app"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/mcmp"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/config"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/datasource"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/runner"
)

const appName = "mcmp-eai-checkmk"

var (
	ErrNoCheckMKSource = errors.New("at least one active CheckMK source configuration is required")
	ErrNoMCMPBackend   = errors.New("at least one active MCMP configuration is required")
)

type Config struct {
	GENERAL runner.GeneralConfig
	LOGGING logging.LogConfig
	CHECKMK []checkmk.Config
	MCMP    []mcmp.Config
}

func (c *Config) General() runner.GeneralConfig    { return c.GENERAL }
func (c *Config) LoggingConfig() logging.LogConfig { return c.LOGGING }
func (c *Config) MCMPConfigs() []mcmp.Config       { return c.MCMP }
func (c *Config) SourceConfigs() []checkmk.Config  { return c.CHECKMK }

func (c *Config) Validate() error {
	activeSources := 0
	for i := range c.CHECKMK {
		if !c.CHECKMK[i].IsEnabled() {
			continue
		}
		activeSources++
		if err := c.CHECKMK[i].Validate(); err != nil {
			return fmt.Errorf("CHECKMK[%d]: %w", i, err)
		}
	}
	if activeSources == 0 {
		return ErrNoCheckMKSource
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
	return runner.Run(ctx, appName, cfg, newCheckMKSource)
}

// newCheckMKSource builds one CheckMK data source.
//
// Client and processor are constructed here rather than in run, so a broken
// source is reported to the runner as a setup error for exactly that source
// instead of aborting the whole run.
func newCheckMKSource(
	checkmkCfg checkmk.Config,
	general runner.GeneralConfig,
	targets []datasource.SendTarget,
	logger logging.Logger,
) (app.DataSource[*processor.CheckmkAggregatedData], error) {
	client, err := checkmk.NewClient(checkmkCfg, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create CheckMK client for %s: %w", checkmkCfg.Hostname, err)
	}

	proc, err := processor.NewProcessor(client, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create processor for %s: %w", checkmkCfg.Hostname, err)
	}

	// Enabled filtering happens centrally in runner.Active, so the source is
	// always created as enabled. The export file name is derived from appName
	// and the raw hostname: "export_checkmk_<host>.json".
	return runner.NewJSONSource[*processor.CheckmkAggregatedData](
		appName, checkmkCfg.Hostname, general.ExportDir, proc.AggregateData, targets, logger,
	), nil
}
