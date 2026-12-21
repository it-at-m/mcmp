package spec

import (
	"context"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/mcmp"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
	"github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/processor"
	"github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/testdb"
)

func validConfig() Config {
	return Config{
		WorkerCount:      5,
		QueryConcurrency: 3,
		User:             "mcmp_monitor",
		Password:         "secret",
		Port:             5432,
	}
}

func TestConfigValidate_AcceptsValidAndDefaultPort(t *testing.T) {
	cfg := validConfig()
	if err := cfg.Validate(5432); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Port 0 means "use the adapter's DefaultPort" and must be accepted.
	cfg.Port = 0
	if err := cfg.Validate(5432); err != nil {
		t.Fatalf("Port 0 must select the default port, got: %v", err)
	}
}

func TestConfigValidate_Rejects(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Config)
		wantSub string
	}{
		{"blank user", func(c *Config) { c.User = "   " }, "User is required"},
		{"empty password", func(c *Config) { c.Password = "" }, "Password is required"},
		{"port too large", func(c *Config) { c.Port = 70000 }, "Port must be between"},
		{"negative port", func(c *Config) { c.Port = -1 }, "Port must be between"},
		{"negative workers", func(c *Config) { c.WorkerCount = -1 }, "WorkerCount"},
		{"negative concurrency", func(c *Config) { c.QueryConcurrency = -1 }, "QueryConcurrency"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validConfig()
			tc.mutate(&cfg)

			err := cfg.Validate(5432)
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("error %q does not contain %q", err, tc.wantSub)
			}
		})
	}
}

// HostPort must bracket IPv6 literals. A plain "%s:%d" would produce
// "::1:5432" and break the DSN.
func TestHostPort(t *testing.T) {
	tests := []struct {
		fqdn string
		port int
		want string
	}{
		{"dbserver01.example.com", 5432, "dbserver01.example.com:5432"},
		{"::1", 5432, "[::1]:5432"},
		{"2001:db8::1", 1433, "[2001:db8::1]:1433"},
	}

	for _, tc := range tests {
		got := HostPort(Credentials{Port: tc.port}, processor.Server{FQDN: tc.fqdn})
		if got != tc.want {
			t.Errorf("HostPort(%q, %d) = %q, want %q", tc.fqdn, tc.port, got, tc.want)
		}
	}
}

// stubProvider delivers discovery results without touching the MCMP API.
type stubProvider struct {
	servers []mcmp.DatabaseServer
	err     error
}

func (p stubProvider) GetAllDatabaseServers(context.Context) ([]mcmp.DatabaseServer, error) {
	return p.servers, p.err
}

// newFakePipeline wires a Spec whose DSNs are recorded and always resolve to a
// registered fake connection. The tests below use exactly one server, so the
// recorded slice is written from a single goroutine.
func newFakePipeline(
	t *testing.T,
	queries []processor.NamedQuery,
	format func(Credentials, processor.Server) string,
) (Spec, *[]string) {
	t.Helper()
	testdb.Register(t, "ok", &testdb.Conn{
		Columns: []string{"V"},
		Rows:    map[string][][]driver.Value{"SELECT 1": {{"1"}}},
	})

	dsns := &[]string{}
	return Spec{
		Name:        "fake",
		DriverName:  testdb.DriverName,
		DefaultPort: 5432,
		BuildDSN: func(creds Credentials, server processor.Server) string {
			*dsns = append(*dsns, format(creds, server))
			return "ok"
		},
		Queries: queries,
	}, dsns
}

func TestNewProcessor_RequiresProvider(t *testing.T) {
	if _, err := NewProcessor(Spec{Name: "x", DriverName: "x"}, validConfig(), nil, nil); !errors.Is(err, processor.ErrNilProvider) {
		t.Fatalf("expected ErrNilProvider, got %v", err)
	}
}

// A nil *mcmp.Client converted to the interface is not == nil. Without the
// reflect-based check in NewProcessor it would pass validation and only panic on
// the first discovery call.
func TestNewProcessor_RejectsTypedNilProvider(t *testing.T) {
	var client *mcmp.Client

	_, err := NewProcessor(Spec{Name: "x", DriverName: "x"}, validConfig(), client, nil)
	if !errors.Is(err, processor.ErrNilProvider) {
		t.Fatalf("expected ErrNilProvider for a typed nil provider, got %v", err)
	}
}

// A provider implemented by a struct value is a non-nilable kind. The nil check must
// treat it as usable instead of panicking on reflect.Value.IsNil.
func TestNewProcessor_AcceptsValueProvider(t *testing.T) {
	p, err := NewProcessor(Spec{Name: "x", DriverName: "x"}, validConfig(), stubProvider{servers: nil}, nil)
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}
	if p == nil {
		t.Fatal("expected a processor")
	}
}

// The provider is queried before any driver is touched, so no fake is needed here.
func TestNewProcessor_PropagatesProviderError(t *testing.T) {
	wantErr := errors.New("discovery backend unreachable")

	p, err := NewProcessor(Spec{Name: "x", DriverName: "x"}, validConfig(), stubProvider{err: wantErr}, nil)
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}
	if _, err := p.FetchDatabaseMetrics(context.Background()); !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
}

// Port 0 must select Spec.DefaultPort instead of dialling port 0.
func TestNewProcessor_ResolvesPort(t *testing.T) {
	tests := []struct {
		name string
		port int
		want string
	}{
		{"zero selects the default", 0, "db01.example.com:5432"},
		{"explicit port wins", 15432, "db01.example.com:15432"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sp, dsns := newFakePipeline(t, nil, HostPort)
			cfg := validConfig()
			cfg.Port = tc.port

			p, err := NewProcessor(sp, cfg, stubProvider{servers: []mcmp.DatabaseServer{{FQDN: "db01.example.com"}}}, logging.NewNoOpLogger())
			if err != nil {
				t.Fatalf("NewProcessor: %v", err)
			}
			export, err := p.FetchDatabaseMetrics(context.Background())
			if err != nil {
				t.Fatalf("FetchDatabaseMetrics: %v", err)
			}
			if len(*dsns) != 1 || (*dsns)[0] != tc.want {
				t.Fatalf("DSN = %v, want %q", *dsns, tc.want)
			}
			// Type is dialect.Name(): a successful run proves the adapter is wired.
			if len(export.Databases) != 1 || export.Databases[0].Type != "fake" {
				t.Fatalf("unexpected export: %+v", export.Databases)
			}
		})
	}
}

// The credentials of the [PROCESSOR] section must reach BuildDSN unchanged.
func TestNewProcessor_PassesCredentials(t *testing.T) {
	sp, dsns := newFakePipeline(t, nil, func(creds Credentials, _ processor.Server) string {
		return creds.User + ":" + creds.Password
	})

	p, err := NewProcessor(sp, validConfig(), stubProvider{servers: []mcmp.DatabaseServer{{FQDN: "db01"}}}, logging.NewNoOpLogger())
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}
	if _, err := p.FetchDatabaseMetrics(context.Background()); err != nil {
		t.Fatalf("FetchDatabaseMetrics: %v", err)
	}
	if len(*dsns) != 1 || (*dsns)[0] != "mcmp_monitor:secret" {
		t.Fatalf("DSN = %v, want the configured credentials", *dsns)
	}
}

// Without ResolveServers the raw discovery entries are mapped one to one.
func TestNewProcessor_MapsServersWithoutResolver(t *testing.T) {
	sp, dsns := newFakePipeline(t, nil, func(_ Credentials, s processor.Server) string {
		return s.FQDN + "/" + s.SID + "/" + s.PDB
	})

	p, err := NewProcessor(sp, validConfig(), stubProvider{servers: []mcmp.DatabaseServer{
		{FQDN: "db01", SID: "ORCL", PDB: "PDB1"},
	}}, logging.NewNoOpLogger())
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}
	if _, err := p.FetchDatabaseMetrics(context.Background()); err != nil {
		t.Fatalf("FetchDatabaseMetrics: %v", err)
	}
	if len(*dsns) != 1 || (*dsns)[0] != "db01/ORCL/PDB1" {
		t.Fatalf("DSN = %v, want the discovery fields", *dsns)
	}
}

// ResolveServers rewrites the discovery result (Oracle: one target per PDB). What
// the hook returns must be what the pipeline connects to.
func TestNewProcessor_UsesResolveServers(t *testing.T) {
	sp, dsns := newFakePipeline(
		t,
		[]processor.NamedQuery{{Name: "version", SQL: "SELECT 1"}},
		func(_ Credentials, s processor.Server) string { return s.FQDN + "/" + s.PDB },
	)

	var gotCreds Credentials
	var gotLogger logging.Logger
	sp.ResolveServers = func(_ context.Context, logger logging.Logger, creds Credentials, servers []mcmp.DatabaseServer) ([]processor.Server, error) {
		gotCreds, gotLogger = creds, logger
		out := make([]processor.Server, 0, len(servers))
		for _, s := range servers {
			out = append(out, processor.Server{FQDN: s.FQDN, SID: s.SID, PDB: "PDB1"})
		}
		return out, nil
	}

	p, err := NewProcessor(sp, validConfig(), stubProvider{servers: []mcmp.DatabaseServer{
		{FQDN: "db01.example.com", SID: "ORCL"},
	}}, logging.NewNoOpLogger())
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}
	export, err := p.FetchDatabaseMetrics(context.Background())
	if err != nil {
		t.Fatalf("FetchDatabaseMetrics: %v", err)
	}

	if len(*dsns) != 1 || (*dsns)[0] != "db01.example.com/PDB1" {
		t.Fatalf("DSN = %v, want the PDB from the resolver", *dsns)
	}
	if gotCreds.Port != 5432 {
		t.Errorf("resolver got port %d, want the configured 5432", gotCreds.Port)
	}
	if gotLogger == nil {
		t.Error("resolver must not receive a nil logger")
	}
	if len(export.Databases) != 1 || export.Databases[0].PDB != "PDB1" {
		t.Fatalf("unexpected export: %+v", export.Databases)
	}
	if len(export.Databases[0].Data) != 1 || export.Databases[0].Data[0].QueryName != "version" {
		t.Errorf("the query was not executed: %+v", export.Databases[0].Data)
	}
}

func TestNewProcessor_ResolveServersErrorIsPropagated(t *testing.T) {
	wantErr := errors.New("no queryable PDBs were resolved")
	sp, _ := newFakePipeline(t, nil, func(Credentials, processor.Server) string { return "ok" })
	sp.ResolveServers = func(context.Context, logging.Logger, Credentials, []mcmp.DatabaseServer) ([]processor.Server, error) {
		return nil, wantErr
	}

	p, err := NewProcessor(sp, validConfig(), stubProvider{servers: []mcmp.DatabaseServer{{FQDN: "db01"}}}, logging.NewNoOpLogger())
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}
	if _, err := p.FetchDatabaseMetrics(context.Background()); !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
}

// dialect adapts a Spec to the processor; each method must forward its field.
func TestDialect(t *testing.T) {
	d := dialect{
		name:       "oracle",
		driverName: "oracle",
		dsn:        func(s processor.Server) string { return s.FQDN + "/" + s.PDB },
		queries:    []processor.NamedQuery{{Name: "q", SQL: "SELECT 1"}},
	}

	if got := d.Name(); got != "oracle" {
		t.Errorf("Name = %q, want oracle", got)
	}
	if got := d.DriverName(); got != "oracle" {
		t.Errorf("DriverName = %q, want oracle", got)
	}
	if got := d.DSN(processor.Server{FQDN: "h", PDB: "P"}); got != "h/P" {
		t.Errorf("DSN = %q, want h/P", got)
	}
	if got := d.Queries(); len(got) != 1 || got[0].Name != "q" {
		t.Errorf("Queries = %+v, want the spec queries", got)
	}
}
