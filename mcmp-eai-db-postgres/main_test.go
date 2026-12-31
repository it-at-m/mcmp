package main

import (
	"context"
	"database/sql/driver"
	"errors"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/mcmp"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/datasource"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
	commonrunner "github.com/it-at-m/mcmp/mcmp-eai-common/pkg/runner"
	base "github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/processor"
	"github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/spec"
	"github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/testdb"
)

func TestSSLModeOrDefault(t *testing.T) {
	if got := sslModeOrDefault(""); got != defaultSSLMode {
		t.Errorf("empty mode = %q, want %q", got, defaultSSLMode)
	}
	if got := sslModeOrDefault("verify-full"); got != "verify-full" {
		t.Errorf("explicit mode = %q, want %q", got, "verify-full")
	}
}

// PostgreSQL is the only adapter that accepts the full libpq set.
func TestProcessorConfig_AcceptsAllLibpqModes(t *testing.T) {
	for _, mode := range supportedSSLModes {
		cfg := ProcessorConfig{SSLMode: mode}
		cfg.User = "u"
		cfg.Password = "p"

		if err := cfg.Validate(); err != nil {
			t.Errorf("SSLMode %q rejected: %v", mode, err)
		}
	}
}

func TestProcessorConfig_RejectsUnknownSSLMode(t *testing.T) {
	cfg := ProcessorConfig{SSLMode: "skip-verify"} // valid for mysql, NOT for postgres
	cfg.User = "u"
	cfg.Password = "p"

	if err := cfg.Validate(); err == nil {
		t.Fatal("expected a validation error for a mysql-only mode")
	}
}

// The captured SSLMode must end up in the DSN; this is the only place where the
// per-adapter TLS configuration actually takes effect.
func TestNewDBSpec_DSNContainsSSLMode(t *testing.T) {
	sp := newDBSpec("verify-full")

	dsn := sp.BuildDSN(
		spec.Credentials{User: "u", Password: "p", Port: 5432},
		base.Server{FQDN: "db.example.com"},
	)

	if !strings.Contains(dsn, "sslmode=verify-full") {
		t.Errorf("DSN does not contain the configured sslmode: %s", dsn)
	}
	if !strings.HasPrefix(dsn, "postgres://u:p@db.example.com:5432/postgres") {
		t.Errorf("unexpected DSN shape: %s", dsn)
	}
}

func TestNewDBSpec_DSNUsesDefaultSSLMode(t *testing.T) {
	sp := newDBSpec("")

	dsn := sp.BuildDSN(
		spec.Credentials{User: "u", Password: "p", Port: 5432},
		base.Server{FQDN: "db.example.com"},
	)

	if !strings.Contains(dsn, "sslmode="+defaultSSLMode) {
		t.Errorf("DSN does not carry the default sslmode: %s", dsn)
	}
}

// newDBSpec is the only place that wires driver, name and query set together.
func TestNewDBSpec_Wiring(t *testing.T) {
	sp := newDBSpec("verify-full")

	if sp.Name != "postgres" {
		t.Errorf("Name = %q, want postgres", sp.Name)
	}
	if sp.DriverName != "pgx" {
		t.Errorf("DriverName = %q, want pgx", sp.DriverName)
	}
	if sp.DefaultPort != defaultPort {
		t.Errorf("DefaultPort = %d, want %d", sp.DefaultPort, defaultPort)
	}
	if sp.ResolveServers != nil {
		t.Error("postgres has no server resolver, the discovery result is used as-is")
	}
}

// The DSN is parsed back instead of compared as a string, so a change in the
// URL format fails here and not only in production.
func TestNewDBSpec_BuildDSN(t *testing.T) {
	tests := []struct {
		sslMode string
		want    string
	}{
		{"", defaultSSLMode},
		{"require", "require"},
		{"verify-full", "verify-full"},
	}

	for _, tc := range tests {
		t.Run("ssl="+tc.sslMode, func(t *testing.T) {
			sp := newDBSpec(tc.sslMode)
			dsn := sp.BuildDSN(
				spec.Credentials{User: "u", Password: "p", Port: 5432},
				base.Server{FQDN: "db01.example.com"},
			)

			u, err := url.Parse(dsn)
			if err != nil {
				t.Fatalf("BuildDSN returned an unparsable DSN %q: %v", dsn, err)
			}
			if u.Scheme != "postgres" {
				t.Errorf("Scheme = %q, want postgres", u.Scheme)
			}
			if u.Host != "db01.example.com:5432" {
				t.Errorf("Host = %q, want db01.example.com:5432", u.Host)
			}
			if u.Path != "/postgres" {
				t.Errorf("Path = %q, want /postgres", u.Path)
			}
			if u.User == nil || u.User.Username() != "u" {
				t.Fatalf("user is missing: %v", u.User)
			}
			if pw, _ := u.User.Password(); pw != "p" {
				t.Errorf("password = %q, want p", pw)
			}
			if got := u.Query().Get("sslmode"); got != tc.want {
				t.Errorf("sslmode = %q, want %q", got, tc.want)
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
	rows := make(map[string][][]driver.Value, len(postgresQueries))
	seen := make(map[string]struct{}, len(postgresQueries))
	for _, q := range postgresQueries {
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
	if len(data) != len(postgresQueries) {
		t.Fatalf("got %d results, want %d", len(data), len(postgresQueries))
	}
	// Data is indexed by query position, so the order must match the spec.
	for i, q := range postgresQueries {
		if data[i].QueryName != q.Name {
			t.Errorf("data[%d].QueryName = %q, want %q", i, data[i].QueryName, q.Name)
		}
	}
}

// --- configuration ---------------------------------------------------------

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

// TestProcessorConfig_AcceptsAllLibpqModes covers the explicit modes; an unset
// SSLMode must also be accepted and falls back to defaultSSLMode in the DSN.
func TestProcessorConfig_AcceptsEmptySSLMode(t *testing.T) {
	if err := validProcessorConfig().Validate(); err != nil {
		t.Fatalf("an unset SSLMode must be accepted: %v", err)
	}
}

func TestProcessorConfig_DelegatesToSharedValidation(t *testing.T) {
	cfg := ProcessorConfig{}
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
	if want := filepath.Join("/tmp/export", "export_db_postgres.json"); fileSrc.ExportFilename != want {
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

func TestRun_PassesConfigToRunner(t *testing.T) {
	swapLoadConfig(t, func(string) (*Config, error) {
		return &Config{PROCESSOR: validProcessorConfig()}, nil
	})

	err := run(context.Background())
	if !errors.Is(err, commonrunner.ErrTimeoutRequired) {
		t.Fatalf("expected ErrTimeoutRequired, got %v", err)
	}
}
