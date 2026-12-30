package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/app"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/snow"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/config"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/lock"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
	"github.com/it-at-m/mcmp/mcmp-eai-scheduler/pkg/clients/siem"
)

// Global debug flag that controls verbose logging throughout the application
var (
	logger         *logging.StructuredLogger
	berlinLocation *time.Location

	ErrWrongNumberOfArguments = errors.New("wrong number of arguments")
	identifier                = ""
	defaultIncidentOwnerTeam  = ""

	// departments maps an organisation unit (e.g. the AWX organisation of a workflow)
	// to the sys_id of the ServiceNow assignment group an incident is assigned to. It is
	// read from the [DEPARTMENTS] section of the configuration file. A nil map is valid
	// and means that no department is configured.
	departments map[string]string

	// awxIncidentKbArticleLink is set in run() and linked in every AWX incident
	// description as the guide for further manual processing. It is mandatory: the
	// scheduler refuses to start when no link is configured.
	awxIncidentKbArticleLink = ""

	// defaultServiceNowUserSysID is set in run() and used as fallback caller for incidents,
	// because snow.CreateIncident rejects an empty caller_id.
	defaultServiceNowUserSysID = ""
)

// Application name constant used for configuration file naming and identification
const (
	appname = "mcmp-eai-scheduler"
)

// Configuration structs that define the structure of the TOML configuration file
// Viper uses These structs to unmarshal the configuration into Go structs

// General contains general application settings
type General struct {
	Debug                      bool // Enables debug logging when set to true
	Identifier                 string
	CallbackURLChange          string
	CallbackURLQuickDiscovery  string
	CallbackURLIncident        string
	DefaultServiceNowUserSysID string
	DefaultIncidentOwnerTeam   string
	AwxIncidentKbArticleLink   string
}

type Database struct {
	DSN        string
	Username   string
	Password   string
	Passphrase string
}

type ForemanConfig struct {
	Username    string
	Password    string
	APIEndpoint string
}

type SMTPConfig struct {
	Server        string
	Port          int
	Username      string
	Password      string
	ToNonOSS      string
	ToNonPostgres string
	CC            string
	Subject       string
}

// Config is the root configuration structure that combines all configuration sections
// This structure mirrors the TOML configuration file format
type Config struct {
	GENERAL     General // General application settings
	FOREMAN     ForemanConfig
	DATABASE    Database
	SMTP        SMTPConfig
	SIEM        siem.SiemConfig
	LOGGING     logging.LogConfig
	DEPARTMENTS map[string]string
}

func (cfg *Config) validateConfig() error {
	if cfg.GENERAL.CallbackURLChange == "" {
		return fmt.Errorf("callback URL for Change Ticket is not configured")
	}
	if cfg.GENERAL.CallbackURLQuickDiscovery == "" {
		return fmt.Errorf("callback URL for Quick Discovery is not configured")
	}
	if cfg.GENERAL.CallbackURLIncident == "" {
		return fmt.Errorf("callback URL for Incident is not configured")
	}
	if cfg.GENERAL.DefaultServiceNowUserSysID == "" {
		return fmt.Errorf("default ServiceNow user sys_id is not configured")
	}
	if cfg.GENERAL.Identifier == "" {
		return fmt.Errorf("MCMP identifier is not configured")
	}
	if cfg.GENERAL.DefaultIncidentOwnerTeam == "" {
		return fmt.Errorf("default incident owner team is not configured")
	}
	if cfg.GENERAL.AwxIncidentKbArticleLink == "" {
		return fmt.Errorf("AWX incident KB article link is not configured")
	}
	return nil
}

func init() {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		panic(fmt.Sprintf("failed to load time location Europe/Berlin: %v", err))
	}
	berlinLocation = loc
}

// the main is the entry point of the application
// It handles command line argument parsing and delegates to the run function
// The application expects no command line arguments and will show usage if any are provided
func main() {
	app.Bootstrap(func(ctx context.Context) error {
		// Parse command line flags
		flag.Usage = func() {
			exePath, err := os.Executable()
			if err != nil {
				_, _ = fmt.Fprintf(os.Stderr, "failed to get executable path: %v\n", err)
			}
			_, _ = fmt.Fprintf(flag.CommandLine.Output(), "Usage: %s\n", filepath.Base(exePath))
			flag.PrintDefaults()
		}
		flag.Parse()

		if len(os.Args) != 1 {
			return ErrWrongNumberOfArguments
		}

		// Execute main application logic
		return run()
	})
}

// Run executes the main application logic
// This function orchestrates the entire data synchronization process:
// 1. Loads configuration from the TOML file
// 2. Creates ServiceNow client and processes application services
// 3. Retrieves and exports ServiceNow data
// 4. Authenticates with Keycloak to get an access token
// 5. Sends processed data to MCMP API
func run() error {
	release, err := lock.Acquire(appname)
	if err != nil {
		return fmt.Errorf("failed to acquire lock: %w", err)
	}
	defer release()

	// Load configuration from TOML file using the generic ReadConfig function
	cfg, err := config.LoadConfig[Config](appname)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	if err := cfg.validateConfig(); err != nil {
		return err
	}

	identifier = cfg.GENERAL.Identifier
	defaultServiceNowUserSysID = cfg.GENERAL.DefaultServiceNowUserSysID
	defaultIncidentOwnerTeam = cfg.GENERAL.DefaultIncidentOwnerTeam
	awxIncidentKbArticleLink = cfg.GENERAL.AwxIncidentKbArticleLink
	departments = cfg.DEPARTMENTS

	// Initialize Logger using the centralized setup from common
	logger, err = logging.SetupGlobalLogger(cfg.LOGGING)
	if err != nil {
		return fmt.Errorf("failed to initialize logger: %w", err)
	}

	if len(departments) == 0 {
		logger.Warn("DEPARTMENTS is not configured. Incidents will always be assigned to DefaultIncidentOwnerTeam.")
	} else {
		logger.DebugPrintf("Loaded %d DEPARTMENTS entries for incident assignment groups", len(departments))
	}

	siemLogger := siem.NewSiemLogger(cfg.SIEM)
	defer func() {
		if err := siemLogger.Close(); err != nil {
			logger.Warn("Failed to close SIEM logger", "error", err)
		}
	}()
	if cfg.SIEM.Enabled {
		logger.DebugPrintf("SIEM Logger initialized. File: %s, QRadar: %s:%d (%s), Splunk: %s:%d (%s, TLS: %t)",
			cfg.SIEM.File.Filename,
			cfg.SIEM.QRadar.Host, cfg.SIEM.QRadar.Port, cfg.SIEM.QRadar.Protocol,
			cfg.SIEM.Splunk.Host, cfg.SIEM.Splunk.Port, cfg.SIEM.Splunk.Protocol, cfg.SIEM.Splunk.UseTLS)
		for _, t := range siemLogger.ActiveTargets() {
			logger.Info("SIEM target registered", "target", t)
		}
		for _, e := range siemLogger.InitErrors() {
			logger.Error("SIEM target NOT registered", "error", e)
		}
	}

	foremanClient, err := createForemanClient(cfg)
	if err != nil {
		return fmt.Errorf("failed to create Foreman client: %w", err)
	}

	mcmpClient, err := db.New(cfg.DATABASE.Username, cfg.DATABASE.Password, cfg.DATABASE.DSN, cfg.DATABASE.Passphrase, cfg.GENERAL.Debug, logger.GetWriter())
	if err != nil {
		return fmt.Errorf("failed to create MCMP client: %w", err)
	}
	defer func(mcmpClient *db.Client) {
		err := mcmpClient.Close()
		if err != nil {
			logger.Error("Failed to close MCMP client", "error", err)
		}
	}(mcmpClient)

	configAwxList, err := mcmpClient.GetAllConfigAwx()
	if err != nil {
		return fmt.Errorf("failed to get all config awx: %w", err)
	}

	// One entry per enabled cmp.config_awx row. The AWX client and its job limit are
	// created on first use (awxClientConfig.Client / jobLimitFor), so instances without
	// a job in this run neither open a connection nor cost a capacity query.
	awxClients := make(map[int64]*awxClientConfig)
	for _, configAwx := range configAwxList {
		if !configAwx.Enabled {
			continue
		}

		if configAwx.McmpAwxOrganizationID == nil || *configAwx.McmpAwxOrganizationID <= 0 {
			logger.Error("Skipping AWX client config with invalid organization ID", "awxId", configAwx.ID)
			continue
		}

		awxClients[configAwx.ID] = &awxClientConfig{
			id:                      configAwx.ID,
			endpoint:                configAwx.ApiEndpoint,
			username:                configAwx.ApiUsername,
			password:                configAwx.ApiPassword,
			organizationID:          *configAwx.McmpAwxOrganizationID,
			selfTestTemplateID:      configAwx.SelfTestTemplateID,
			selfTestTemplateType:    configAwx.SelfTestTemplateType,
			selfTestEnabled:         configAwx.SelfTestEnabled,
			debug:                   cfg.GENERAL.Debug,
			maxJobsPerMinute:        configAwx.MaxJobsPerMinute,
			capacityGreedinessPct:   configAwx.CapacityGreedinessPct,
			syntheticPerJobCapacity: configAwx.SyntheticPerJobCapacity,
		}

		if configAwx.SelfTestEnabled && (configAwx.SelfTestTemplateID == nil || *configAwx.SelfTestTemplateID <= 0) {
			logger.Warn("AWX self-test is enabled but no self-test template is configured",
				"awxId", configAwx.ID)
		}

		logger.DebugPrintf("Registered AWX client config for client ID: %d (organizationID: %d, maxJobsPerMinute: %d, capacityGreedinessPct: %d, syntheticPerJobCapacity: %d, selfTestEnabled: %t, selfTestTemplateType: %s)",
			configAwx.ID, *configAwx.McmpAwxOrganizationID, configAwx.MaxJobsPerMinute, configAwx.CapacityGreedinessPct, configAwx.SyntheticPerJobCapacity, configAwx.SelfTestEnabled, configAwx.SelfTestTemplateType)
	}

	configSnowList, err := mcmpClient.GetAllConfigSnow()
	if err != nil {
		return fmt.Errorf("failed to get all config snow: %w", err)
	}

	// One entry per enabled cmp.config_snow row. The ServiceNow client itself is created
	// on first use (snowClient.Client()), so instances without a job in this run never
	// open an OAuth connection.
	snowClients := make(map[int64]*snowClient)

	for _, configSnow := range configSnowList {
		if !configSnow.Enabled {
			continue
		}

		limit := configSnow.MaxJobsPerMinute
		if limit <= 0 {
			limit = defaultMaxSnowJobsPerMinute
			logger.DebugPrintf("MaxJobsPerMinute of ServiceNow client %d is not configured or invalid, using default: %d", configSnow.ID, limit)
		}

		snowClients[configSnow.ID] = &snowClient{
			id:               configSnow.ID,
			maxJobsPerMinute: limit,
			config: snow.ClientConfig{
				Debug:           cfg.GENERAL.Debug,
				AuthServerURL:   configSnow.ApiClientAuthUrl,
				ClientID:        configSnow.ApiClientID,
				ClientSecret:    configSnow.ApiClientSecret,
				ApiEndpoint:     configSnow.ApiEndpoint,
				ProxyURL:        configSnow.Proxy,
				EnableTLSVerify: true,
				RequestTimeout:  30 * time.Second,
				Scopes:          []string{},
			},
		}

		logger.DebugPrintf("Registered ServiceNow client config for client ID: %d (maxJobsPerMinute: %d)", configSnow.ID, limit)
	}
	return processJobs(cfg, mcmpClient, awxClients, snowClients, foremanClient, siemLogger)
}
