package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/app"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/mcmp"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/repo"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/snow"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/config"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/datasource"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/runner"
	"github.com/it-at-m/mcmp/mcmp-eai-snow-repo-discovery/pkg/processor"
)

const appName = "mcmp-eai-snow-repo-discovery"

var (
	ErrNoRepoSource  = errors.New("at least one active repo source configuration is required")
	ErrNoMCMPBackend = errors.New("at least one active MCMP configuration is required")
)

// ServiceNowConfig carries the ServiceNow client configuration plus the pause
// between consecutive reconciliation calls.
type ServiceNowConfig struct {
	snow.ClientConfig   `mapstructure:",squash"`
	WaitBetweenRequests string `mapstructure:"WaitBetweenRequests"`
}

type Config struct {
	GENERAL    runner.GeneralConfig
	LOGGING    logging.LogConfig
	REPO       []repo.Config
	MCMP       []mcmp.Config
	SERVICENOW ServiceNowConfig
}

func (c *Config) General() runner.GeneralConfig    { return c.GENERAL }
func (c *Config) LoggingConfig() logging.LogConfig { return c.LOGGING }
func (c *Config) MCMPConfigs() []mcmp.Config       { return c.MCMP }
func (c *Config) SourceConfigs() []repo.Config     { return c.REPO }

func (c *Config) Validate() error {
	activeRepos := 0
	for i := range c.REPO {
		if !c.REPO[i].IsEnabled() {
			continue
		}
		activeRepos++
		if err := c.REPO[i].Validate(); err != nil {
			return fmt.Errorf("REPO[%d]: %w", i, err)
		}
	}
	if activeRepos == 0 {
		return ErrNoRepoSource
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

	factory := &sourceFactory{nowCfg: cfg.SERVICENOW}

	if err := runner.Run(ctx, appName, cfg, factory.newRepoSource); err != nil {
		return fmt.Errorf("failed to run EAI: %w", err)
	}
	return nil
}

// sourceFactory holds the dependencies shared by all repository sources. The
// runner calls newRepoSource once per enabled REPO block, but the ServiceNow
// client must be constructed only once and is therefore initialized lazily on
// the first call - that call already has the runner's logger at hand.
type sourceFactory struct {
	nowCfg ServiceNowConfig

	snowClient   *snow.Client
	once         sync.Once
	waitDuration time.Duration
}

func (f *sourceFactory) initSnow(logger logging.Logger) {
	f.waitDuration = 2 * time.Second

	if f.nowCfg.WaitBetweenRequests != "" {
		if d, err := time.ParseDuration(f.nowCfg.WaitBetweenRequests); err != nil {
			logger.Error("Failed to parse WaitBetweenRequests duration, falling back to default (2s)", "error", err)
		} else {
			f.waitDuration = d
		}
	}

	if f.nowCfg.ApiEndpoint == "" {
		return
	}

	snowClient, err := snow.NewClient(f.nowCfg.ClientConfig)
	if err != nil {
		logger.Warn("Failed to initialize ServiceNow client, CI reconciliation will be skipped", "error", err)
		return
	}
	f.snowClient = snowClient
}

// newRepoSource builds one repository discovery data source.
//
// Client and processor are constructed here rather than in run, so a broken
// source is reported to the runner as a setup error for exactly that source
// instead of aborting the whole run.
func (f *sourceFactory) newRepoSource(
	repoCfg repo.Config,
	general runner.GeneralConfig,
	targets []datasource.SendTarget,
	logger logging.Logger,
) (app.DataSource[*processor.RepoExport], error) {
	f.once.Do(func() {
		f.initSnow(logger)
	})

	repoClient, err := repo.NewClient(repoCfg, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create repo client for %s: %w", repoCfg.RepoUrl, err)
	}

	proc := processor.NewProcessor(repoClient, f.snowClient, logger)
	proc.SetWaitDuration(f.waitDuration)

	return runner.NewJSONSource[*processor.RepoExport](
		appName, repoClient.RepositoryName(), general.ExportDir, proc.Fetch, targets, logger,
	), nil
}
