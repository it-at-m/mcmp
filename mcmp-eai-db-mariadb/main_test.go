package main

import (
	"context"
	"database/sql/driver"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/go-viper/mapstructure/v2"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/mcmp"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/datasource"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
	commonrunner "github.com/it-at-m/mcmp/mcmp-eai-common/pkg/runner"
	base "github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/processor"
	"github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/spec"
	"github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/testdb"
)

func TestMySQLTLSMode(t *testing.T) {
	tests := []struct {
		mode string
		want string
	}{
		{"", ""}, // unset -> driver default stays untouched
		{"disable", "false"},
		{"require", "skip-verify"},
		{"verify-ca", "true"},
		{"verify-full", "true"},
	}

	for _, tc := range tests {
		if got := mysqlTLSMode(tc.mode); got != tc.want {
			t.Errorf("mysqlTLSMode(%q) = %q, want %q", tc.mode, got, tc.want)
		}
	}
}

// The TOML is flat inside [PROCESSOR], so the decoder has to resolve two nested
// squash levels: ProcessorConfig -> spec.Config -> spec.Credentials. If this
// breaks, User/Password are silently empty and only the first connection fails.
func TestProcessorConfig_FlatUnmarshal(t *testing.T) {
	raw := map[string]any{
		"WorkerCount":      10,
		"QueryConcurrency": 5,
		"User":             "mcmp_monitor",
		"Password":         "secret",
		"Port":             3307,
		"SSLMode":          "verify-full",
	}

	var cfg ProcessorConfig
	if err := mapstructure.Decode(raw, &cfg); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if cfg.WorkerCount != 10 || cfg.QueryConcurrency != 5 {
		t.Errorf("worker settings not decoded: %+v", cfg.Config)
	}
	if cfg.User != "mcmp_monitor" || cfg.Password != "secret" || cfg.Port != 3307 {
		t.Errorf("squashed credentials not decoded: %+v", cfg.Credentials)
	}
	if cfg.SSLMode != "verify-full" {
		t.Errorf("SSLMode not decoded: %q", cfg.SSLMode)
	}
}

func TestProcessorConfig_RejectsUnsupportedSSLMode(t *testing.T) {
	for _, mode := range []string{"allow", "prefer", "bogus"} {
		cfg := ProcessorConfig{SSLMode: mode}
		cfg.User = "u"
		cfg.Password = "p"

		err := cfg.Validate()
		if err == nil || !strings.Contains(err.Error(), "not supported") {
			t.Errorf("SSLMode %q: expected a validation error, got %v", mode, err)
		}
	}
}

// newDBSpec is the only place that wires the driver and the query set. A typo in
// the name or the driver breaks every run, but nothing else in the test suite
// touches it.
func TestNewDBSpec_Wiring(t *testing.T) {
	sp := newDBSpec("verify-full")

	if sp.Name != "mariadb" {
		t.Errorf("Name = %q, want mariadb", sp.Name)
	}
	if sp.DriverName != "mysql" {
		t.Errorf("DriverName = %q, want mysql", sp.DriverName)
	}
	if sp.DefaultPort != defaultPort {
		t.Errorf("DefaultPort = %d, want %d", sp.DefaultPort, defaultPort)
	}
}

// BuildDSN captures the configured SSLMode. The assertions go through the real
// parser instead of a string comparison, so a driver change that silently drops
// the tls option fails here.
func TestNewDBSpec_BuildDSN(t *testing.T) {
	tests := []struct {
		sslMode string
		wantTLS string
	}{
		{"", ""}, // unset -> driver default, no tls parameter
		{"disable", "false"},
		{"require", "skip-verify"},
		{"verify-ca", "true"},
		{"verify-full", "true"},
	}

	for _, tc := range tests {
		t.Run("ssl="+tc.sslMode, func(t *testing.T) {
			sp := newDBSpec(tc.sslMode)
			dsn := sp.BuildDSN(
				spec.Credentials{User: "mcmp_monitor", Password: "s3cret", Port: 3307},
				base.Server{FQDN: "db01.example.org"},
			)

			cfg, err := mysql.ParseDSN(dsn)
			if err != nil {
				t.Fatalf("BuildDSN returned an unparsable DSN %q: %v", dsn, err)
			}
			if cfg.Net != "tcp" {
				t.Errorf("Net = %q, want tcp", cfg.Net)
			}
			if cfg.Addr != "db01.example.org:3307" {
				t.Errorf("Addr = %q, want db01.example.org:3307", cfg.Addr)
			}
			if cfg.User != "mcmp_monitor" || cfg.Passwd != "s3cret" {
				t.Errorf("credentials = %q/%q, want mcmp_monitor/s3cret", cfg.User, cfg.Passwd)
			}
			if cfg.TLSConfig != tc.wantTLS {
				t.Errorf("TLSConfig = %q, want %q", cfg.TLSConfig, tc.wantTLS)
			}
		})
	}
}

// fakeProvider delivers the discovery result without touching the MCMP API.
type fakeProvider struct{ servers []mcmp.DatabaseServer }

func (p fakeProvider) GetAllDatabaseServers(context.Context) ([]mcmp.DatabaseServer, error) {
	return p.servers, nil
}

// The adapter's queries are the only part that mcmp-eai-db-base does not cover.
// Registering exactly their SQL strings in the fake driver proves that every
// statement really reaches the database: a changed statement fails with
// "unexpected query" instead of silently producing an empty result.
func TestQueries_RunAgainstFakeDriver(t *testing.T) {
	rows := make(map[string][][]driver.Value, len(mariadbQueries))
	seen := make(map[string]struct{}, len(mariadbQueries))
	for _, q := range mariadbQueries {
		if q.Name == "" || strings.TrimSpace(q.SQL) == "" {
			t.Fatalf("query %+v has an empty name or statement", q)
		}
		if _, dup := seen[q.Name]; dup {
			t.Fatalf("duplicate query name %q", q.Name)
		}
		seen[q.Name] = struct{}{}
		rows[q.SQL] = nil // known statement, zero rows
	}
	testdb.Register(t, "fake", &testdb.Conn{Columns: []string{"V"}, Rows: rows})

	// The real spec, but pointed at the fake driver: the queries stay untouched.
	sp := newDBSpec("")
	sp.DriverName = testdb.DriverName
	sp.BuildDSN = func(spec.Credentials, base.Server) string { return "fake" }

	proc, err := spec.NewProcessor(sp, spec.Config{WorkerCount: 1},
		fakeProvider{servers: []mcmp.DatabaseServer{{FQDN: "db01.example.com"}}}, nil)
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}

	export, err := proc.FetchDatabaseMetrics(context.Background())
	if err != nil {
		t.Fatalf("FetchDatabaseMetrics: %v", err)
	}
	if len(export.Databases) != 1 {
		t.Fatalf("got %d databases, want 1", len(export.Databases))
	}
	if got := export.Databases[0].Type; got != sp.Name {
		t.Errorf("Type = %q, want %q", got, sp.Name)
	}

	data := export.Databases[0].Data
	if len(data) != len(mariadbQueries) {
		t.Fatalf("got %d results, want %d", len(data), len(mariadbQueries))
	}
	// Data is indexed by query position, so the order must match the spec.
	for i, q := range mariadbQueries {
		if data[i].QueryName != q.Name {
			t.Errorf("data[%d].QueryName = %q, want %q", i, data[i].QueryName, q.Name)
		}
	}
}

// --- configuration ---------------------------------------------------------

// validBackend builds an MCMP config that mcmp.Config.Validate accepts. Token
// acquisition is lazy, so building a client performs no network access.
func validBackend() mcmp.Config {
	var cfg mcmp.Config
	cfg.OAuthUrl = "https://keycloak.example.com/auth"
	cfg.OAuthRealm = "mcmp"
	cfg.OAuthClientId = "client"
	cfg.OAuthClientSecret = "secret"
	cfg.ApiEndpoint = "https://mcmp.example.com/api/import"
	cfg.DiscoveryBackend = true
	cfg.DatabaseServerEndpoint = "https://mcmp.example.com/api/databaseservers"
	return cfg
}

func validProcessorConfig() ProcessorConfig {
	cfg := ProcessorConfig{}
	cfg.User = "u"
	cfg.Password = "p"
	return cfg
}

// Validate hides the promoted spec.Config.Validate, so an unset SSLMode must not
// short-circuit the shared credential checks.
func TestProcessorConfig_AcceptsValidSettings(t *testing.T) {
	modes := append([]string{""}, supportedSSLModes...)

	for _, mode := range modes {
		cfg := validProcessorConfig()
		cfg.SSLMode = mode

		if err := cfg.Validate(); err != nil {
			t.Errorf("SSLMode %q: unexpected error: %v", mode, err)
		}
	}
}

func TestProcessorConfig_DelegatesToSharedValidation(t *testing.T) {
	cfg := ProcessorConfig{} // no credentials
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected the missing credentials to be reported")
	}
}

func TestConfig_Accessors(t *testing.T) {
	backend := validBackend()
	general := commonrunner.GeneralConfig{TimeoutSeconds: 60}
	logCfg := logging.LogConfig{Level: logging.LevelError, Output: logging.OutputConsole, Format: logging.FormatPlain}
	processor := validProcessorConfig()
	processor.SSLMode = "require"

	cfg := Config{
		GENERAL:   general,
		LOGGING:   logCfg,
		PROCESSOR: processor,
		MCMP:      []mcmp.Config{backend},
	}

	if got := cfg.General(); got.TimeoutSeconds != general.TimeoutSeconds {
		t.Errorf("General() = %+v, want %+v", got, general)
	}
	if got := cfg.LoggingConfig(); got.Level != logCfg.Level {
		t.Errorf("LoggingConfig() = %+v, want %+v", got, logCfg)
	}
	if got := cfg.MCMPConfigs(); len(got) != 1 || got[0].ApiEndpoint != backend.ApiEndpoint {
		t.Errorf("MCMPConfigs() = %+v, want the configured backend", got)
	}
	if got := cfg.ProcessorConfig(); got.SSLMode != processor.SSLMode {
		t.Errorf("ProcessorConfig() = %+v, want %+v", got, processor)
	}
}

// A database EAI needs at least one active backend; a broken one must abort the
// run before any connection is opened.
func TestConfig_Validate(t *testing.T) {
	tests := []struct {
		name    string
		config  Config
		wantSub string
	}{
		{
			name:   "valid configuration",
			config: Config{PROCESSOR: validProcessorConfig(), MCMP: []mcmp.Config{validBackend()}},
		},
		{
			name:    "invalid processor settings",
			config:  Config{MCMP: []mcmp.Config{validBackend()}},
			wantSub: "PROCESSOR",
		},
		{
			name:    "no active backend",
			config:  Config{PROCESSOR: validProcessorConfig()},
			wantSub: "at least one active MCMP configuration",
		},
		{
			name: "invalid backend",
			config: Config{
				PROCESSOR: validProcessorConfig(),
				MCMP:      []mcmp.Config{{}},
			},
			wantSub: "MCMP[0]",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.config.Validate()
			if tc.wantSub == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("error %v does not contain %q", err, tc.wantSub)
			}
		})
	}
}

// newSource wires the spec into the processor and the JSON data source; it is
// the only place where the export filename gets the adapter's name.
func TestNewSource(t *testing.T) {
	backend := validBackend()
	client, err := mcmp.NewClient(context.Background(), backend.ToClientConfig(), logging.NewNoOpLogger())
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	src, err := newSource(
		validProcessorConfig(),
		client,
		commonrunner.GeneralConfig{ExportDir: "/tmp/export"},
		nil,
		logging.NewNoOpLogger(),
	)
	if err != nil {
		t.Fatalf("newSource: %v", err)
	}

	fileSrc, ok := src.(*datasource.JsonFileSource[*base.Export])
	if !ok {
		t.Fatalf("expected *datasource.JsonFileSource[*base.Export], got %T", src)
	}
	if want := filepath.Join("/tmp/export", "export_db_mariadb.json"); fileSrc.ExportFilename != want {
		t.Errorf("ExportFilename = %q, want %q", fileSrc.ExportFilename, want)
	}
	if !fileSrc.Enabled {
		t.Error("the data source must be enabled")
	}
}

// A missing discovery client must be rejected here instead of panicking on the
// first discovery call. The check lives in spec.NewProcessor, which also catches
// the typed nil a plain interface comparison would miss.
func TestNewSource_RequiresDiscoveryClient(t *testing.T) {
	_, err := newSource(validProcessorConfig(), nil, commonrunner.GeneralConfig{}, nil, logging.NewNoOpLogger())
	if !errors.Is(err, base.ErrNilProvider) {
		t.Fatalf("expected ErrNilProvider, got %v", err)
	}
}

// --- run -------------------------------------------------------------------

// swapLoadConfig replaces the config seam for the duration of the test. The
// variable is package level, so tests using this helper must not call
// t.Parallel().
func swapLoadConfig(t *testing.T, fn func(string) (*Config, error)) {
	t.Helper()
	previous := loadConfig
	loadConfig = fn
	t.Cleanup(func() { loadConfig = previous })
}

func TestRun_LoadsConfiguredAppName(t *testing.T) {
	var gotName string
	swapLoadConfig(t, func(name string) (*Config, error) {
		gotName = name
		return nil, errors.New("stop")
	})

	_ = run(context.Background())
	if gotName != appName {
		t.Errorf("loadConfig got %q, want %q", gotName, appName)
	}
}

func TestRun_PropagatesConfigError(t *testing.T) {
	wantErr := errors.New("missing config file")
	swapLoadConfig(t, func(string) (*Config, error) { return nil, wantErr })

	err := run(context.Background())
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
	if !strings.Contains(err.Error(), "failed to load config") {
		t.Errorf("error %q does not mention the config load", err)
	}
}

// A loaded but invalid configuration must reach runner.Run and fail there
// before any side effect: TimeoutSeconds = 0 is rejected first, so no logger
// is set up and no MCMP client is created.
func TestRun_PassesConfigToRunner(t *testing.T) {
	swapLoadConfig(t, func(string) (*Config, error) {
		return &Config{PROCESSOR: validProcessorConfig()}, nil
	})

	err := run(context.Background())
	if !errors.Is(err, commonrunner.ErrTimeoutRequired) {
		t.Fatalf("expected ErrTimeoutRequired, got %v", err)
	}
}
