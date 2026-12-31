package main

import (
	"context"
	"database/sql"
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

func TestPDBTarget(t *testing.T) {
	tests := []struct {
		name       string
		row        map[string]any
		wantName   string
		wantWarn   string
		wantAccept bool
	}{
		{
			name:       "open read write is accepted",
			row:        map[string]any{"name": "PDB1", "open_mode": "READ WRITE", "restricted": "NO", "guid": "g1"},
			wantName:   "PDB1",
			wantAccept: true,
		},
		{
			name:       "open_mode is compared case insensitively",
			row:        map[string]any{"name": "PDB1", "open_mode": "read write", "restricted": "no"},
			wantName:   "PDB1",
			wantAccept: true,
		},
		{
			name:     "mounted pdb is rejected with a warning",
			row:      map[string]any{"name": "PDB1", "open_mode": "MOUNTED", "restricted": "NO"},
			wantName: "PDB1",
			wantWarn: "skipping PDB PDB1: open_mode=MOUNTED",
		},
		{
			name:     "read only pdb is rejected with a warning",
			row:      map[string]any{"name": "PDB1", "open_mode": "READ ONLY", "restricted": "NO"},
			wantName: "PDB1",
			wantWarn: "skipping PDB PDB1: open_mode=READ ONLY",
		},
		{
			name:     "restricted pdb is rejected with a warning",
			row:      map[string]any{"name": "PDB1", "open_mode": "READ WRITE", "restricted": "YES"},
			wantName: "PDB1",
			wantWarn: "skipping PDB PDB1: restricted=YES",
		},
		{
			name:     "restricted flag is compared case insensitively",
			row:      map[string]any{"name": "PDB1", "open_mode": "READ WRITE", "restricted": "yes"},
			wantName: "PDB1",
			wantWarn: "skipping PDB PDB1: restricted=yes",
		},
		{
			name:       "missing guid does not prevent acceptance",
			row:        map[string]any{"name": "PDB1", "open_mode": "READ WRITE", "restricted": "NO"},
			wantName:   "PDB1",
			wantAccept: true,
		},
		{
			name: "row without a name is ignored silently",
			row:  map[string]any{"open_mode": "READ WRITE", "restricted": "NO", "guid": "g1"},
		},
		{
			name: "empty row is ignored silently",
			row:  map[string]any{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			seen := make(map[string]struct{})
			name, warn, accept := pdbTarget(tc.row, seen)

			if name != tc.wantName {
				t.Errorf("name = %q, want %q", name, tc.wantName)
			}
			if warn != tc.wantWarn {
				t.Errorf("warn = %q, want %q", warn, tc.wantWarn)
			}
			if accept != tc.wantAccept {
				t.Errorf("accept = %v, want %v", accept, tc.wantAccept)
			}
			// A rejected row must never be recorded, otherwise a later, valid
			// occurrence of the same PDB would be dropped.
			if !tc.wantAccept && tc.wantWarn == "" && name == "" {
				if len(seen) != 0 {
					t.Errorf("rejected row must not register a GUID, got %v", seen)
				}
			}
		})
	}
}

// A PDB is reported by every node of a RAC cluster with the same GUID; it must
// be queried once.
func TestPDBTarget_DeduplicatesByGUID(t *testing.T) {
	seen := make(map[string]struct{})
	row := map[string]any{
		"name": "PDB1", "open_mode": "READ WRITE", "restricted": "NO", "guid": "shared-guid",
	}

	if _, _, accept := pdbTarget(row, seen); !accept {
		t.Fatal("first occurrence must be accepted")
	}

	name, warn, accept := pdbTarget(row, seen)
	if accept {
		t.Fatal("second occurrence with the same GUID must be skipped")
	}
	if warn != "" {
		t.Errorf("a duplicate is not worth a warning, got %q", warn)
	}
	if name != "PDB1" {
		t.Errorf("name = %q, want PDB1", name)
	}
}

func TestPDBTarget_WithoutGUIDIsNeverDeduplicated(t *testing.T) {
	seen := make(map[string]struct{})
	row := map[string]any{"name": "PDB1", "open_mode": "READ WRITE", "restricted": "NO"}

	for i := 1; i <= 2; i++ {
		if _, _, accept := pdbTarget(row, seen); !accept {
			t.Fatalf("occurrence %d without a GUID must be accepted", i)
		}
	}
	if len(seen) != 0 {
		t.Errorf("seen must stay empty when no GUID is present, got %v", seen)
	}
}

// Oracle is the only adapter with a resolver and without a configurable TLS
// mode, so dbSpec is a package variable instead of a function.
func TestDBSpec_Wiring(t *testing.T) {
	if dbSpec.Name != "oracle" {
		t.Errorf("Name = %q, want oracle", dbSpec.Name)
	}
	if dbSpec.DriverName != "oracle" {
		t.Errorf("DriverName = %q, want oracle", dbSpec.DriverName)
	}
	if dbSpec.DefaultPort != defaultPort {
		t.Errorf("DefaultPort = %d, want %d", dbSpec.DefaultPort, defaultPort)
	}
	if dbSpec.ResolveServers == nil {
		t.Error("oracle must resolve the discovery containers into PDB targets")
	}
}

// The DSN addresses the PDB by its service name, which is the whole point of the
// oracle-specific BuildDSN.
func TestDBSpec_BuildDSN(t *testing.T) {
	dsn := dbSpec.BuildDSN(
		spec.Credentials{User: "mcmp_monitor", Password: "s3cret", Port: 1521},
		base.Server{FQDN: "db01.example.org", SID: "ORCL", PDB: "PDB1"},
	)

	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("BuildDSN returned an unparsable DSN %q: %v", dsn, err)
	}
	if u.Scheme != "oracle" {
		t.Errorf("Scheme = %q, want oracle", u.Scheme)
	}
	if u.Host != "db01.example.org:1521" {
		t.Errorf("Host = %q, want db01.example.org:1521", u.Host)
	}
	if u.Path != "/PDB1" {
		t.Errorf("Path = %q, want the PDB service name /PDB1", u.Path)
	}
	if u.User == nil || u.User.Username() != "mcmp_monitor" {
		t.Fatalf("user is missing: %v", u.User)
	}
	if pw, _ := u.User.Password(); pw != "s3cret" {
		t.Errorf("password = %q, want s3cret", pw)
	}
}

// resolveClusterInfo detects RAC via v$database and only then queries
// gv$instance. Both branches run against the fake driver.
func TestResolveClusterInfo_RAC(t *testing.T) {
	testdb.Register(t, "rac", &testdb.Conn{
		Columns: []string{"V"},
		Rows: map[string][][]driver.Value{
			sqlDatabaseType:     {{"RAC"}},
			sqlClusterInstances: {{"node1"}, {"node2"}},
			sqlDatabaseInfo:     {{"db01"}},
		},
	})

	db, err := testdb.Open("rac")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	results, err := resolveClusterInfo(context.Background(), db)
	if err != nil {
		t.Fatalf("resolveClusterInfo: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("got %d results, want 2", len(results))
	}
	if results[0].QueryName != "cluster_instances" || len(results[0].Rows) != 2 {
		t.Errorf("cluster_instances not collected: %+v", results[0])
	}
	if results[1].QueryName != "database_info" || len(results[1].Rows) != 1 {
		t.Errorf("database_info not collected: %+v", results[1])
	}
}

func TestResolveClusterInfo_NonRAC(t *testing.T) {
	testdb.Register(t, "single", &testdb.Conn{
		Columns: []string{"V"},
		Rows: map[string][][]driver.Value{
			sqlDatabaseType: {{"SINGLE"}},
			sqlDatabaseInfo: {{"db01"}},
		},
	})

	db, err := testdb.Open("single")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	results, err := resolveClusterInfo(context.Background(), db)
	if err != nil {
		t.Fatalf("resolveClusterInfo: %v", err)
	}
	// Without RAC there are no cluster instances, only the database info.
	if len(results) != 1 || results[0].QueryName != "database_info" {
		t.Fatalf("got %+v, want only database_info", results)
	}
}

// A failing v$database query must be reported, otherwise the PDB targets would
// silently lose their cluster topology.
func TestResolveClusterInfo_ReportsQueryError(t *testing.T) {
	testdb.Register(t, "broken", &testdb.Conn{
		Columns: []string{"V"},
		Rows:    map[string][][]driver.Value{}, // no statement registered
	})

	db, err := testdb.Open("broken")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	if _, err := resolveClusterInfo(context.Background(), db); err == nil {
		t.Fatal("expected an error for an unregistered statement")
	}
}

// A row error after the last row of v$database must not be swallowed; it decides
// whether the cluster topology counts as collected.
func TestResolveClusterInfo_ReportsRowError(t *testing.T) {
	testdb.Register(t, "row-err", &testdb.Conn{
		Columns: []string{"DATABASE_TYPE"},
		Rows:    map[string][][]driver.Value{sqlDatabaseType: {{"SINGLE"}}},
		NextErr: errors.New("connection reset"),
	})

	db, err := testdb.Open("row-err")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	if _, err := resolveClusterInfo(context.Background(), db); err == nil {
		t.Fatal("expected rows.Err() of v$database to be reported")
	}
}

// Without gv$instance a RAC database has no instance topology. The error must be
// attributed to that query, not to the whole RAC detection.
func TestResolveClusterInfo_ClusterInstancesError(t *testing.T) {
	testdb.Register(t, "rac-partial", &testdb.Conn{
		Columns: []string{"V"},
		Rows: map[string][][]driver.Value{
			sqlDatabaseType: {{"RAC"}},
			// Registered on purpose: the failure must provably come from gv$instance.
			sqlDatabaseInfo: {{"db01"}},
		},
	})

	db, err := testdb.Open("rac-partial")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	_, err = resolveClusterInfo(context.Background(), db)
	if err == nil || !strings.Contains(err.Error(), "gv$instance") {
		t.Fatalf("expected a gv$instance error, got %v", err)
	}
}

// The v$database query itself fails: no topology at all, not even database_info.
func TestResolveClusterInfo_DatabaseInfoError(t *testing.T) {
	testdb.Register(t, "no-info", &testdb.Conn{
		Columns: []string{"V"},
		Rows: map[string][][]driver.Value{
			sqlDatabaseType: {{"SINGLE"}},
			// sqlDatabaseInfo is deliberately not registered.
		},
	})

	db, err := testdb.Open("no-info")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	_, err = resolveClusterInfo(context.Background(), db)
	if err == nil || !strings.Contains(err.Error(), "gv$database") {
		t.Fatalf("expected a gv$database error, got %v", err)
	}
}

// v$database is expected to return a single column. A wider result set makes the
// Scan fail; that must not be reported as "not RAC" and silently continue.
func TestResolveClusterInfo_ScanError(t *testing.T) {
	testdb.Register(t, "wide", &testdb.Conn{
		QueryColumns: map[string][]string{
			sqlDatabaseType: {"DATABASE_TYPE", "EXTRA"},
		},
		Rows: map[string][][]driver.Value{
			// Two columns, but the code scans into a single destination.
			sqlDatabaseType: {{"SINGLE", "x"}},
		},
	})

	db, err := testdb.Open("wide")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	if _, err := resolveClusterInfo(context.Background(), db); err == nil {
		t.Fatal("expected the Scan mismatch to be reported")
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
	rows := make(map[string][][]driver.Value, len(oracleQueries))
	seen := make(map[string]struct{}, len(oracleQueries))
	for _, q := range oracleQueries {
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

	// dbSpec is a package variable: copy it and strip the resolver, which would
	// open real "oracle" connections to the discovery containers.
	sp := dbSpec
	sp.DriverName = testdb.DriverName
	sp.BuildDSN = func(spec.Credentials, base.Server) string { return "fake" }
	sp.ResolveServers = nil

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
	if len(data) != len(oracleQueries) {
		t.Fatalf("got %d results, want %d", len(data), len(oracleQueries))
	}
	// Data is indexed by query position, so the order must match the spec.
	for i, q := range oracleQueries {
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

// Oracle has no TLS mode, so the [PROCESSOR] section is the shared spec.Config.
func validProcessorConfig() spec.Config {
	var cfg spec.Config
	cfg.User = "u"
	cfg.Password = "p"
	return cfg
}

// disabledBackend is empty and therefore invalid; used to prove that a disabled
// backend is skipped instead of validated.
func disabledBackend() mcmp.Config {
	disabled := false
	var cfg mcmp.Config
	cfg.Enabled = &disabled
	return cfg
}

func TestConfig_Accessors(t *testing.T) {
	backend := validBackend()
	general := commonrunner.GeneralConfig{TimeoutSeconds: 60}
	logCfg := logging.LogConfig{Level: logging.LevelError, Output: logging.OutputConsole, Format: logging.FormatPlain}
	processor := validProcessorConfig()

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
	if got := cfg.ProcessorConfig(); got.User != processor.User {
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
			name: "disabled backend is not validated",
			config: Config{
				PROCESSOR: validProcessorConfig(),
				// Invalid but disabled: it must be skipped, not fail the run.
				MCMP: []mcmp.Config{disabledBackend(), validBackend()},
			},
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
	if want := filepath.Join("/tmp/export", "export_db_oracle.json"); fileSrc.ExportFilename != want {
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

// --- container resolver -----------------------------------------------------

// swapOpenDB replaces the connection seam. The variable is package level, so
// tests using this helper must not call t.Parallel().
func swapOpenDB(t *testing.T, fn func(string, string) (*sql.DB, error)) {
	t.Helper()
	previous := openDB
	openDB = fn
	t.Cleanup(func() { openDB = previous })
}

// registerContainer registers a container connection whose v$pdbs query works.
// Cluster detection deliberately fails (sqlDatabaseType is not registered), so
// the supplementary warning path of resolveContainer runs.
func registerContainer(t *testing.T, dsn string, pdbRows [][]driver.Value) {
	t.Helper()
	testdb.Register(t, dsn, &testdb.Conn{
		Columns: []string{"NAME", "GUID", "OPEN_MODE", "RESTRICTED"},
		Rows:    map[string][][]driver.Value{sqlPDBList: pdbRows},
	})
}

func TestResolveContainer_KeepsPDBsAndWarnings(t *testing.T) {
	registerContainer(t, "container", [][]driver.Value{
		{"PDB1", "g1", "READ WRITE", "NO"},
		{"PDB2", "g2", "MOUNTED", "NO"},
	})
	swapOpenDB(t, func(string, string) (*sql.DB, error) { return testdb.Open("container") })

	targets, warn, err := resolveContainer(context.Background(),
		spec.Credentials{User: "u", Password: "p", Port: 1521},
		mcmp.DatabaseServer{FQDN: "db01", SID: "ORCL"},
		make(map[string]struct{}))
	if err != nil {
		t.Fatalf("resolveContainer: %v", err)
	}
	if len(targets) != 1 || targets[0].PDB != "PDB1" {
		t.Fatalf("targets = %+v, want only PDB1", targets)
	}
	if targets[0].FQDN != "db01" || targets[0].SID != "ORCL" {
		t.Errorf("target lost the container identity: %+v", targets[0])
	}
	// A failing cluster detection must not discard the skipped-PDB warning.
	if !strings.Contains(warn, "open_mode=MOUNTED") {
		t.Errorf("warn = %q, want the rejected PDB", warn)
	}
	if !strings.Contains(warn, "cluster info unavailable") {
		t.Errorf("warn = %q, want the cluster info warning", warn)
	}
}

func TestResolveContainer_OpenError(t *testing.T) {
	wantErr := errors.New("no driver")
	swapOpenDB(t, func(string, string) (*sql.DB, error) { return nil, wantErr })

	_, _, err := resolveContainer(context.Background(), spec.Credentials{},
		mcmp.DatabaseServer{FQDN: "db01"}, make(map[string]struct{}))
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
	if !strings.Contains(err.Error(), "open:") {
		t.Errorf("error = %q, want an open error", err)
	}
}

func TestResolveContainer_PingError(t *testing.T) {
	testdb.Register(t, "down", &testdb.Conn{PingErr: errors.New("connection refused")})
	swapOpenDB(t, func(string, string) (*sql.DB, error) { return testdb.Open("down") })

	_, _, err := resolveContainer(context.Background(), spec.Credentials{},
		mcmp.DatabaseServer{FQDN: "db01"}, make(map[string]struct{}))
	if err == nil || !strings.Contains(err.Error(), "connect:") {
		t.Fatalf("expected a connect error, got %v", err)
	}
}

func TestResolveContainer_ListPDBsError(t *testing.T) {
	testdb.Register(t, "empty", &testdb.Conn{Columns: []string{"NAME"}})
	swapOpenDB(t, func(string, string) (*sql.DB, error) { return testdb.Open("empty") })

	_, _, err := resolveContainer(context.Background(), spec.Credentials{},
		mcmp.DatabaseServer{FQDN: "db01"}, make(map[string]struct{}))
	if err == nil || !strings.Contains(err.Error(), "list PDBs:") {
		t.Fatalf("expected a list error, got %v", err)
	}
}

// The happy path: a queryable PDB plus a successfully detected cluster topology.
// The query shapes differ (4 columns for v$pdbs, 1 for v$database), which is what
// testdb.Conn.QueryColumns is for.
func TestResolveContainer_AttachesCluster(t *testing.T) {
	testdb.Register(t, "container", &testdb.Conn{
		QueryColumns: map[string][]string{
			sqlPDBList:      {"NAME", "GUID", "OPEN_MODE", "RESTRICTED"},
			sqlDatabaseType: {"DATABASE_TYPE"},
			sqlDatabaseInfo: {"NAME"},
		},
		Rows: map[string][][]driver.Value{
			sqlPDBList:      {{"PDB1", "g1", "READ WRITE", "NO"}},
			sqlDatabaseType: {{"SINGLE"}},
			sqlDatabaseInfo: {{"db01"}},
		},
	})
	swapOpenDB(t, func(string, string) (*sql.DB, error) { return testdb.Open("container") })

	targets, warn, err := resolveContainer(context.Background(),
		spec.Credentials{User: "u", Password: "p", Port: 1521},
		mcmp.DatabaseServer{FQDN: "db01", SID: "ORCL"},
		make(map[string]struct{}))
	if err != nil {
		t.Fatalf("resolveContainer: %v", err)
	}
	if warn != "" {
		t.Errorf("a fully resolvable container must not warn, got %q", warn)
	}
	if len(targets) != 1 || targets[0].PDB != "PDB1" {
		t.Fatalf("targets = %+v, want only PDB1", targets)
	}

	cluster := targets[0].Cluster
	if len(cluster) != 1 || cluster[0].QueryName != "database_info" {
		t.Fatalf("cluster = %+v, want the database_info result", cluster)
	}
	// SINGLE is not RAC, so there are no cluster instances.
	if len(cluster[0].Rows) != 1 || cluster[0].Rows[0]["name"] != "db01" {
		t.Errorf("unexpected cluster rows: %+v", cluster[0].Rows)
	}
}

// --- container aggregation --------------------------------------------------

// The same PDB GUID reaches resolveOraclePDBs once per RAC node; it must be
// queried only once.
func TestResolveOraclePDBs_DeduplicatesAcrossContainers(t *testing.T) {
	registerContainer(t, "container", [][]driver.Value{
		{"PDB1", "shared-guid", "READ WRITE", "NO"},
	})
	swapOpenDB(t, func(string, string) (*sql.DB, error) { return testdb.Open("container") })

	out, err := resolveOraclePDBs(context.Background(), logging.NewNoOpLogger(),
		spec.Credentials{User: "u", Password: "p", Port: 1521},
		[]mcmp.DatabaseServer{{FQDN: "db01", SID: "ORCL"}, {FQDN: "db02", SID: "ORCL"}})
	if err != nil {
		t.Fatalf("resolveOraclePDBs: %v", err)
	}
	if len(out) != 1 || out[0].PDB != "PDB1" {
		t.Fatalf("out = %+v, want PDB1 exactly once", out)
	}
}

// A broken container must not discard the PDBs of the other containers.
func TestResolveOraclePDBs_PartialFailure(t *testing.T) {
	registerContainer(t, "container", [][]driver.Value{
		{"PDB1", "g1", "READ WRITE", "NO"},
	})
	swapOpenDB(t, func(_, dsn string) (*sql.DB, error) {
		if strings.Contains(dsn, "broken") {
			return nil, errors.New("dial failed")
		}
		return testdb.Open("container")
	})

	out, err := resolveOraclePDBs(context.Background(), logging.NewNoOpLogger(),
		spec.Credentials{},
		[]mcmp.DatabaseServer{{FQDN: "db01"}, {FQDN: "broken"}})
	if err != nil {
		t.Fatalf("a single failing container must not abort the run: %v", err)
	}
	if len(out) != 1 || out[0].FQDN != "db01" {
		t.Fatalf("out = %+v, want the target of db01", out)
	}
}

func TestResolveOraclePDBs_AllContainersFail(t *testing.T) {
	wantErr := errors.New("dial failed")
	swapOpenDB(t, func(string, string) (*sql.DB, error) { return nil, wantErr })

	_, err := resolveOraclePDBs(context.Background(), logging.NewNoOpLogger(),
		spec.Credentials{}, []mcmp.DatabaseServer{{FQDN: "db01", SID: "ORCL"}})
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
	if !strings.Contains(err.Error(), "container db01") {
		t.Errorf("error = %q, want the container context", err)
	}
}

func TestResolveOraclePDBs_NoQueryablePDBs(t *testing.T) {
	registerContainer(t, "container", nil) // v$pdbs yields no rows
	swapOpenDB(t, func(string, string) (*sql.DB, error) { return testdb.Open("container") })

	_, err := resolveOraclePDBs(context.Background(), logging.NewNoOpLogger(),
		spec.Credentials{}, []mcmp.DatabaseServer{{FQDN: "db01"}})
	if err == nil || !strings.Contains(err.Error(), "no queryable PDBs") {
		t.Fatalf("expected the no-PDB error, got %v", err)
	}
}
