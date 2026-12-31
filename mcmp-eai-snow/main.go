package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/app"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/mcmp"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/config"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/datasource"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/runner"
	"github.com/it-at-m/mcmp/mcmp-eai-snow/pkg/processor"
)

const appName = "mcmp-eai-snow"

var (
	ErrNoSnowSource  = errors.New("an active SERVICENOW source configuration is required")
	ErrNoMCMPBackend = errors.New("at least one active MCMP configuration is required")
)

type Config struct {
	GENERAL    runner.GeneralConfig
	LOGGING    logging.LogConfig
	SERVICENOW processor.Config
	MCMP       []mcmp.Config
}

func (c *Config) General() runner.GeneralConfig     { return c.GENERAL }
func (c *Config) LoggingConfig() logging.LogConfig  { return c.LOGGING }
func (c *Config) MCMPConfigs() []mcmp.Config        { return c.MCMP }
func (c *Config) SourceConfigs() []processor.Config { return []processor.Config{c.SERVICENOW} }

func (c *Config) Validate() error {
	if !c.SERVICENOW.IsEnabled() {
		return ErrNoSnowSource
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
	// RequireMCMPEndpoint defaults to true, so existing TOMLs keep their old behaviour.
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
	return runner.Run(ctx, appName, cfg, newSnowSource)
}

func newSnowSource(
	snowCfg processor.Config,
	general runner.GeneralConfig,
	targets []datasource.SendTarget,
	logger logging.Logger,
) (app.DataSource[*processor.SnowData], error) {
	proc, err := processor.NewProcessor(snowCfg, logger)
	if err != nil {
		return nil, err
	}

	identifier := snowCfg.ApiEndpoint
	if u, err := url.Parse(snowCfg.ApiEndpoint); err == nil {
		identifier = u.Hostname()
	}

	return runner.NewJSONSource[*processor.SnowData](
		appName, identifier, general.ExportDir, proc.Fetch, targets, logger,
	), nil
}
