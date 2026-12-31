package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/app"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/mcmp"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/repo"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/config"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/datasource"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/runner"
	"github.com/it-at-m/mcmp/mcmp-eai-repo/pkg/processor"
)

const appName = "mcmp-eai-repo"

var (
	ErrNoRepoSource  = errors.New("at least one active repo source configuration is required")
	ErrNoMCMPBackend = errors.New("at least one active MCMP configuration is required")
)

type Config struct {
	LOGGING logging.LogConfig
	GENERAL runner.GeneralConfig
	REPO    []repo.Config
	MCMP    []mcmp.Config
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
	if err := runner.Run(ctx, appName, cfg, newRepoSource); err != nil {
		return fmt.Errorf("failed to run EAI: %w", err)
	}
	return nil
}

// newRepoSource builds one repository data source.
//
// Client and processor are constructed here rather than in run, so a broken
// source is reported to the runner as a setup error for exactly that source
// instead of aborting the whole run.
func newRepoSource(
	repoCfg repo.Config,
	general runner.GeneralConfig,
	targets []datasource.SendTarget,
	logger logging.Logger,
) (app.DataSource[*processor.RepoExport], error) {
	repoClient, err := repo.NewClient(repoCfg, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create repo client for %s: %w", repoCfg.RepoUrl, err)
	}

	proc := processor.NewProcessor(repoClient, logger)

	// The repository hostname is part of the export file name, so scheme, port
	// and path from the original URL do not leak into it.
	return runner.NewJSONSource[*processor.RepoExport](
		appName, repoClient.RepositoryName(), general.ExportDir, proc.Fetch, targets, logger,
	), nil
}
