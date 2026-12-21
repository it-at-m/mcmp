package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/go-sql-driver/mysql"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/app"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/mcmp"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/config"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/datasource"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
	commonrunner "github.com/it-at-m/mcmp/mcmp-eai-common/pkg/runner"
	base "github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/processor"
	"github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/runner"
	"github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/source"
	"github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/spec"
)

const appName = "mcmp-eai-db-mariadb"

const defaultPort = 3306

// supportedSSLModes lists the modes mysqlTLSMode can translate. go-sql-driver
// has no "allow"/"prefer": there is no negotiated downgrade to plaintext.
var supportedSSLModes = []string{"disable", "require", "verify-ca", "verify-full"}

// ProcessorConfig is the [PROCESSOR] section of this EAI: the shared database
// settings plus the MariaDB TLS mode.
type ProcessorConfig struct {
	spec.Config `mapstructure:",squash"`
	SSLMode     string `mapstructure:"SSLMode"`
}

func (p ProcessorConfig) Validate() error {
	if err := p.Config.Validate(defaultPort); err != nil {
		return err
	}
	if p.SSLMode == "" {
		return nil
	}
	for _, mode := range supportedSSLModes {
		if mode == p.SSLMode {
			return nil
		}
	}
	return fmt.Errorf("SSLMode %q is not supported (allowed: %s)",
		p.SSLMode, strings.Join(supportedSSLModes, ", "))
}

// mysqlTLSMode translates SSLMode into the driver's "tls" DSN option:
//
//	disable     -> "false"       no TLS at all
//	require     -> "skip-verify" encrypted, certificate NOT verified
//	verify-ca   -> "true"        verified against the system roots
//	verify-full -> "true"        same as verify-ca
//
// "verify-ca" and "verify-full" collapse into one value: with "true" the driver
// always sets tls.Config.ServerName from the dialed address, so the hostname is
// verified as well. An empty mode returns "", leaving the driver default
// (plaintext) untouched.
//
// Keep in sync with mcmp-eai-db-mysql.
func mysqlTLSMode(mode string) string {
	switch mode {
	case "disable":
		return "false"
	case "require":
		return "skip-verify"
	case "verify-ca", "verify-full":
		return "true"
	default:
		return ""
	}
}

// newDBSpec builds the spec for one run. It is a function instead of a package
// variable because BuildDSN captures the configured SSLMode.
func newDBSpec(sslMode string) spec.Spec {
	return spec.Spec{
		Name:        "mariadb",
		DriverName:  "mysql",
		DefaultPort: defaultPort,
		BuildDSN: func(creds spec.Credentials, server base.Server) string {
			cfg := mysql.NewConfig()
			cfg.User = creds.User
			cfg.Passwd = creds.Password
			cfg.Net = "tcp"
			cfg.Addr = spec.HostPort(creds, server)
			cfg.TLSConfig = mysqlTLSMode(sslMode)
			return cfg.FormatDSN()
		},
		Queries: mariadbQueries,
	}
}

type Config struct {
	GENERAL   commonrunner.GeneralConfig
	LOGGING   logging.LogConfig
	PROCESSOR ProcessorConfig
	MCMP      []mcmp.Config
}

func (c *Config) General() commonrunner.GeneralConfig { return c.GENERAL }
func (c *Config) LoggingConfig() logging.LogConfig    { return c.LOGGING }
func (c *Config) MCMPConfigs() []mcmp.Config          { return c.MCMP }
func (c *Config) ProcessorConfig() ProcessorConfig    { return c.PROCESSOR }

func (c *Config) Validate() error {
	if err := c.PROCESSOR.Validate(); err != nil {
		return fmt.Errorf("PROCESSOR: %w", err)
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
	if activeMCMP == 0 {
		return fmt.Errorf("at least one active MCMP configuration is required")
	}
	return nil
}

// loadConfig is a seam for the unit tests: reading the TOML file touches the
// filesystem and the environment and must not run inside a test.
var loadConfig = config.LoadConfig[Config]

func main() {
	app.Main(run)
}

func run(ctx context.Context) error {
	cfg, err := loadConfig(appName)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}
	return runner.Run(ctx, appName, cfg, newSource)
}

func newSource(
	cfg ProcessorConfig,
	discovery *mcmp.Client,
	general commonrunner.GeneralConfig,
	targets []datasource.SendTarget,
	logger logging.Logger,
) (app.DataSource[*base.Export], error) {
	sp := newDBSpec(cfg.SSLMode)
	proc, err := spec.NewProcessor(sp, cfg.Config, discovery, logger)
	if err != nil {
		return nil, err
	}
	return source.NewDatabaseSource(sp.Name, general.ExportDir, proc.FetchDatabaseMetrics, targets, logger), nil
}
