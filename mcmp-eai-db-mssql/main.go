package main

import (
	"context"
	"fmt"
	"net/url"
	"strings"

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
	_ "github.com/microsoft/go-mssqldb"
)

const appName = "mcmp-eai-db-mssql"

const defaultPort = 1433

// supportedSSLModes lists the modes sslQuery can translate. MSSQL has no
// "allow"/"prefer": go-mssqldb either encrypts or it does not, a negotiated
// downgrade like libpq's is not implemented.
var supportedSSLModes = []string{"disable", "require", "verify-ca", "verify-full"}

// ProcessorConfig is the [PROCESSOR] section of this EAI: the shared database
// settings plus the MSSQL TLS mode.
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

// sslQuery translates SSLMode into go-mssqldb DSN parameters:
//
//	disable     -> encrypt=false                              (plaintext)
//	require     -> encrypt=true,  TrustServerCertificate=true  (encrypted, unverified)
//	verify-ca   -> encrypt=true,  TrustServerCertificate=false (CA + hostname)
//	verify-full -> same as verify-ca
//
// "verify-ca" cannot be expressed separately: as soon as
// TrustServerCertificate=false, go-mssqldb verifies the hostname as well.
// An empty mode returns an empty set, leaving the driver default untouched.
func sslQuery(mode string) url.Values {
	q := url.Values{}
	switch mode {
	case "disable":
		q.Set("encrypt", "false")
	case "require":
		q.Set("encrypt", "true")
		q.Set("TrustServerCertificate", "true")
	case "verify-ca", "verify-full":
		q.Set("encrypt", "true")
		q.Set("TrustServerCertificate", "false")
	}
	return q
}

// newDBSpec builds the spec for one run. It is a function instead of a package
// variable because BuildDSN captures the configured SSLMode.
func newDBSpec(sslMode string) spec.Spec {
	return spec.Spec{
		Name:        "mssql",
		DriverName:  "sqlserver",
		DefaultPort: defaultPort,
		BuildDSN: func(creds spec.Credentials, server base.Server) string {
			u := url.URL{
				Scheme: "sqlserver",
				User:   url.UserPassword(creds.User, creds.Password),
				Host:   spec.HostPort(creds, server),
			}
			// Only touch the query when TLS is configured explicitly; otherwise
			// the DSN stays exactly as before.
			if q := sslQuery(sslMode); len(q) > 0 {
				u.RawQuery = q.Encode()
			}
			return u.String()
		},
		Queries: mssqlQueries,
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
