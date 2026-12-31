package processor

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/app"
	"github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/testdb"
)

// The fake database lives in pkg/testdb so that the spec tests and the adapter
// tests can use it too. A DSN must be registered before it is opened.

type stubDialect struct {
	driver  string
	dsn     func(Server) string
	queries []NamedQuery
}

func (d stubDialect) Name() string          { return d.driver }
func (d stubDialect) DriverName() string    { return d.driver }
func (d stubDialect) DSN(s Server) string   { return d.dsn(s) }
func (d stubDialect) Queries() []NamedQuery { return d.queries }

func newStubDialect(dsn func(Server) string, queries ...NamedQuery) stubDialect {
	return stubDialect{driver: testdb.DriverName, dsn: dsn, queries: queries}
}

// --- pure functions -------------------------------------------------------

func TestConvertValue(t *testing.T) {
	ts := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		in   any
		want any
	}{
		{"nil becomes null", nil, nil},
		{"bytes become string", []byte("abc"), "abc"},
		{"time becomes RFC3339Nano", ts, "2026-11-22T10:00:00Z"},
		{"int64 stays int64", int64(42), int64(42)},
		{"float stays float", 3.5, 3.5},
		{"string is not reinterpreted", "0042", "0042"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := convertValue(tc.in); got != tc.want {
				t.Errorf("convertValue(%v) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestSanitizeError(t *testing.T) {
	if got := sanitizeError(nil); got != "" {
		t.Errorf("sanitizeError(nil) = %q, want empty", got)
	}

	err := errors.New("line1\nline2\r\n\tline3  ")
	if got, want := sanitizeError(err), "line1 line2 line3"; got != want {
		t.Errorf("sanitizeError = %q, want %q", got, want)
	}
}

// --- constructor ----------------------------------------------------------

func TestNewProcessor_Defaults(t *testing.T) {
	p, err := NewProcessor(
		ServerProviderFunc(func(context.Context) ([]Server, error) { return nil, nil }),
		newStubDialect(func(Server) string { return "" }),
		nil, Config{},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.config.WorkerCount != 5 {
		t.Errorf("WorkerCount = %d, want the default 5", p.config.WorkerCount)
	}
	if p.logger == nil {
		t.Error("a nil logger must be replaced by a no-op logger")
	}
}

func TestNewProcessor_RequiresProviderAndDialect(t *testing.T) {
	dialect := newStubDialect(func(Server) string { return "" })

	if _, err := NewProcessor(nil, dialect, nil, Config{}); !errors.Is(err, ErrNilProvider) {
		t.Errorf("expected ErrNilProvider, got %v", err)
	}
	provider := ServerProviderFunc(func(context.Context) ([]Server, error) { return nil, nil })
	if _, err := NewProcessor(provider, nil, nil, Config{}); !errors.Is(err, ErrNoDialect) {
		t.Errorf("expected ErrNoDialect, got %v", err)
	}
}

// --- pipeline -------------------------------------------------------------

func TestFetchDatabaseMetrics_Success(t *testing.T) {
	testdb.Register(t, "ok", &testdb.Conn{
		Columns: []string{"VERSION"},
		Rows: map[string][][]driver.Value{
			"SELECT version": {{"10.11.6"}},
		},
	})

	p, err := NewProcessor(
		ServerProviderFunc(func(context.Context) ([]Server, error) {
			return []Server{{FQDN: "db01.example.com", PDB: "PDB1"}}, nil
		}),
		newStubDialect(
			func(Server) string { return "ok" },
			NamedQuery{Name: "version", SQL: "SELECT version"},
		),
		nil, Config{WorkerCount: 1},
	)
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}

	export, err := p.FetchDatabaseMetrics(context.Background())
	if err != nil {
		t.Fatalf("FetchDatabaseMetrics: %v", err)
	}

	if export.Status == "ERROR" {
		t.Error("a successful run must not set status ERROR")
	}
	if len(export.Databases) != 1 {
		t.Fatalf("expected 1 database, got %d", len(export.Databases))
	}

	db := export.Databases[0]
	if db.FQDN != "db01.example.com" || db.PDB != "PDB1" {
		t.Errorf("unexpected target: %+v", db)
	}
	if db.Type != testdb.DriverName {
		t.Errorf("type = %q, want %q", db.Type, testdb.DriverName)
	}
	if len(db.Data) != 1 || db.Data[0].QueryName != "version" {
		t.Fatalf("unexpected data: %+v", db.Data)
	}

	// Column names are lower-cased, []byte is converted to string.
	row := db.Data[0].Rows[0]
	if got := row["version"]; got != "10.11.6" {
		t.Errorf("row[version] = %v, want 10.11.6", got)
	}
}

func TestFetchDatabaseMetrics_ProviderError(t *testing.T) {
	wantErr := errors.New("discovery backend unreachable")

	p, err := NewProcessor(
		ServerProviderFunc(func(context.Context) ([]Server, error) { return nil, wantErr }),
		newStubDialect(func(Server) string { return "" }),
		nil, Config{},
	)
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}

	_, err = p.FetchDatabaseMetrics(context.Background())
	if !errors.Is(err, wantErr) {
		t.Errorf("expected the provider error to be wrapped, got %v", err)
	}
}

func TestFetchDatabaseMetrics_EmptyServerList(t *testing.T) {
	p, err := NewProcessor(
		ServerProviderFunc(func(context.Context) ([]Server, error) { return nil, nil }),
		newStubDialect(func(Server) string { return "" }),
		nil, Config{},
	)
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}

	export, err := p.FetchDatabaseMetrics(context.Background())
	if err != nil {
		t.Fatalf("an empty server list is not an error, got %v", err)
	}
	if export.Databases == nil {
		t.Error("Databases must be an empty slice, not nil, so it serialises as []")
	}
	if len(export.Databases) != 0 {
		t.Errorf("expected no databases, got %d", len(export.Databases))
	}
}

func TestFetchDatabaseMetrics_AllServersFail(t *testing.T) {
	testdb.Register(t, "bad", &testdb.Conn{PingErr: errors.New("connection refused")})

	p, err := NewProcessor(
		ServerProviderFunc(func(context.Context) ([]Server, error) {
			return []Server{{FQDN: "db01"}, {FQDN: "db02"}}, nil
		}),
		newStubDialect(func(Server) string { return "bad" }),
		nil, Config{WorkerCount: 2},
	)
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}

	_, err = p.FetchDatabaseMetrics(context.Background())
	if !errors.Is(err, ErrAllServersFailed) {
		t.Fatalf("expected ErrAllServersFailed, got %v", err)
	}
}

// A partial failure must still produce an export, marked as ERROR.
func TestFetchDatabaseMetrics_PartialFailure(t *testing.T) {
	testdb.Register(t, "ok", &testdb.Conn{
		Columns: []string{"v"},
		Rows:    map[string][][]driver.Value{"SELECT 1": {{"1"}}},
	})
	testdb.Register(t, "bad", &testdb.Conn{PingErr: errors.New("timeout")})

	p, err := NewProcessor(
		ServerProviderFunc(func(context.Context) ([]Server, error) {
			return []Server{{FQDN: "healthy"}, {FQDN: "broken"}}, nil
		}),
		// The DSN decides whether the connection works: "healthy" resolves to the
		// registered working connection, "broken" to the one whose ping fails.
		newStubDialect(
			func(s Server) string {
				if s.FQDN == "healthy" {
					return "ok"
				}
				return "bad"
			},
			NamedQuery{Name: "v", SQL: "SELECT 1"},
		),
		nil, Config{WorkerCount: 2},
	)
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}

	export, err := p.FetchDatabaseMetrics(context.Background())
	if err != nil {
		t.Fatalf("a partial failure must not abort the run, got %v", err)
	}
	if export.Status != "ERROR" {
		t.Errorf("status = %q, want ERROR", export.Status)
	}
	if len(export.Databases) != 1 || export.Databases[0].FQDN != "healthy" {
		t.Fatalf("expected only the healthy server, got %+v", export.Databases)
	}
}

// Workers finish in arbitrary order; the export must be stable.
func TestFetchDatabaseMetrics_SortsOutput(t *testing.T) {
	for _, dsn := range []string{"db-a", "db-b", "db-c"} {
		testdb.Register(t, dsn, &testdb.Conn{
			Columns: []string{"v"},
			Rows:    map[string][][]driver.Value{"SELECT 1": {{"1"}}},
		})
	}

	p, err := NewProcessor(
		ServerProviderFunc(func(context.Context) ([]Server, error) {
			// Deliberately unsorted, and two PDBs of the same host in reverse.
			return []Server{
				{FQDN: "db-c"},
				{FQDN: "db-a", PDB: "PDB2"},
				{FQDN: "db-a", PDB: "PDB1"},
				{FQDN: "db-b"},
			}, nil
		}),
		newStubDialect(
			func(s Server) string {
				if s.PDB != "" {
					return "db-a"
				}
				if s.FQDN == "db-b" {
					return "db-b"
				}
				return "db-c"
			},
			NamedQuery{Name: "v", SQL: "SELECT 1"},
		),
		nil, Config{WorkerCount: 4},
	)
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}

	export, err := p.FetchDatabaseMetrics(context.Background())
	if err != nil {
		t.Fatalf("FetchDatabaseMetrics: %v", err)
	}
	if len(export.Databases) != 4 {
		t.Fatalf("expected 4 databases, got %d", len(export.Databases))
	}

	want := []struct{ fqdn, pdb string }{
		{"db-a", "PDB1"},
		{"db-a", "PDB2"},
		{"db-b", ""},
		{"db-c", ""},
	}
	for i, w := range want {
		got := export.Databases[i]
		if got.FQDN != w.fqdn || got.PDB != w.pdb {
			t.Errorf("index %d = {%s, %s}, want {%s, %s}", i, got.FQDN, got.PDB, w.fqdn, w.pdb)
		}
	}
}

// Cluster results collected during resolution are appended after the queries.
func TestFetchDatabaseMetrics_AppendsClusterResults(t *testing.T) {
	testdb.Register(t, "ok", &testdb.Conn{
		Columns: []string{"v"},
		Rows:    map[string][][]driver.Value{"SELECT 1": {{"1"}}},
	})

	cluster := []QueryResult{
		{QueryName: "cluster_instances", Rows: []map[string]any{{"instance_name": "ORCL1"}}},
	}

	p, err := NewProcessor(
		ServerProviderFunc(func(context.Context) ([]Server, error) {
			return []Server{{FQDN: "db01", PDB: "PDB1", Cluster: cluster}}, nil
		}),
		newStubDialect(
			func(Server) string { return "ok" },
			NamedQuery{Name: "v", SQL: "SELECT 1"},
		),
		nil, Config{WorkerCount: 1},
	)
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}

	export, err := p.FetchDatabaseMetrics(context.Background())
	if err != nil {
		t.Fatalf("FetchDatabaseMetrics: %v", err)
	}

	data := export.Databases[0].Data
	if len(data) != 2 {
		t.Fatalf("expected 1 query + 1 cluster result, got %d entries", len(data))
	}
	if data[1].QueryName != "cluster_instances" {
		t.Errorf("cluster result must come last, got %q", data[1].QueryName)
	}
	if data[1].Duration != 0 {
		t.Errorf("cluster results carry no worker duration, got %v", data[1].Duration)
	}
}

func TestExport_EaiMetadataAccessors(t *testing.T) {
	e := &Export{}
	e.SetEaiMetadata(app.EaiMetadata{Status: "OK"})

	if got := e.GetEaiMetadata().Status; got != "OK" {
		t.Fatalf("Status = %q, want OK", got)
	}
}

// The JSON shape is the contract with MCMP; field tags and the duration encoding
// must not change unnoticed.
func TestExport_JSONContract(t *testing.T) {
	ts := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	e := Export{Databases: []DatabaseMetrics{{
		FQDN:      "db01",
		PDB:       "PDB1",
		Type:      "oracle",
		StartTime: ts,
		EndTime:   ts,
		Data:      []QueryResult{{QueryName: "q", Rows: []map[string]any{{"k": "v"}}}},
	}}}

	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	if _, ok := got["metadata"]; !ok {
		t.Error("metadata is missing")
	}

	databases, ok := got["databases"].([]any)
	if !ok || len(databases) != 1 {
		t.Fatalf("databases = %v", got["databases"])
	}
	db := databases[0].(map[string]any)
	for _, key := range []string{"fqdn", "pdb", "type", "startTime", "endTime", "duration", "data"} {
		if _, ok := db[key]; !ok {
			t.Errorf("%s is missing", key)
		}
	}
	// time.Duration has no MarshalJSON and is serialised as a nanosecond count.
	if _, ok := db["duration"].(float64); !ok {
		t.Errorf("duration = %T, want a JSON number", db["duration"])
	}
}

// --- helpers used by the adapter resolvers --------------------------------

func TestQueryRows(t *testing.T) {
	testdb.Register(t, "rows", &testdb.Conn{
		Columns: []string{"NAME", "GUID"},
		Rows:    map[string][][]driver.Value{"SELECT pdb": {{"PDB1", []byte("g-1")}}},
	})

	db, err := testdb.Open("rows")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	rows, err := QueryRows(context.Background(), db, "SELECT pdb")
	if err != nil {
		t.Fatalf("QueryRows: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	// Column names are lower-cased, []byte becomes a string.
	if rows[0]["name"] != "PDB1" || rows[0]["guid"] != "g-1" {
		t.Errorf("unexpected row: %v", rows[0])
	}
}

// A row error after the last row must not be swallowed.
func TestQueryRows_ReportsRowError(t *testing.T) {
	testdb.Register(t, "next-err", &testdb.Conn{
		Columns: []string{"v"},
		Rows:    map[string][][]driver.Value{"q": {{"1"}}},
		NextErr: errors.New("connection reset"),
	})

	db, err := testdb.Open("next-err")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	if _, err := QueryRows(context.Background(), db, "q"); err == nil {
		t.Fatal("expected rows.Err() to be reported")
	}
}

// --- pipeline error paths -------------------------------------------------

// An already cancelled run must not open a connection at all.
func TestFetchDatabaseMetrics_CancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())

	p, err := NewProcessor(
		ServerProviderFunc(func(context.Context) ([]Server, error) {
			cancel()
			return []Server{{FQDN: "db01"}}, nil
		}),
		// No DSN is registered: reaching the driver would fail differently.
		newStubDialect(func(Server) string { return "never-opened" }),
		nil, Config{WorkerCount: 1},
	)
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}
	if _, err := p.FetchDatabaseMetrics(ctx); !errors.Is(err, ErrAllServersFailed) {
		t.Fatalf("expected ErrAllServersFailed, got %v", err)
	}
}

func TestFetchDatabaseMetrics_UnknownDriver(t *testing.T) {
	p, err := NewProcessor(
		ServerProviderFunc(func(context.Context) ([]Server, error) {
			return []Server{{FQDN: "db01"}}, nil
		}),
		stubDialect{driver: "no-such-driver", dsn: func(Server) string { return "x" }},
		nil, Config{WorkerCount: 1},
	)
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}
	if _, err := p.FetchDatabaseMetrics(context.Background()); !errors.Is(err, ErrAllServersFailed) {
		t.Fatalf("expected ErrAllServersFailed, got %v", err)
	}
}

// A failing query fails its server, not the whole run.
func TestFetchDatabaseMetrics_QueryError(t *testing.T) {
	testdb.Register(t, "empty", &testdb.Conn{Columns: []string{"v"}})

	p, err := NewProcessor(
		ServerProviderFunc(func(context.Context) ([]Server, error) {
			return []Server{{FQDN: "db01"}}, nil
		}),
		newStubDialect(
			func(Server) string { return "empty" },
			NamedQuery{Name: "v", SQL: "SELECT missing"},
		),
		nil, Config{WorkerCount: 1},
	)
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}
	if _, err := p.FetchDatabaseMetrics(context.Background()); !errors.Is(err, ErrAllServersFailed) {
		t.Fatalf("expected ErrAllServersFailed, got %v", err)
	}
}

// QueryConcurrency caps the queries running in parallel per database. The limit
// is the only reason the errgroup is restricted; without this test the branch is
// never taken and a regression in the throttle would go unnoticed.
func TestFetchDatabaseMetrics_QueryConcurrency(t *testing.T) {
	testdb.Register(t, "ok", &testdb.Conn{
		Columns: []string{"v"},
		Rows: map[string][][]driver.Value{
			"SELECT a": {{"a"}},
			"SELECT b": {{"b"}},
		},
	})

	p, err := NewProcessor(
		ServerProviderFunc(func(context.Context) ([]Server, error) {
			return []Server{{FQDN: "db01"}}, nil
		}),
		newStubDialect(
			func(Server) string { return "ok" },
			NamedQuery{Name: "a", SQL: "SELECT a"},
			NamedQuery{Name: "b", SQL: "SELECT b"},
		),
		nil, Config{WorkerCount: 1, QueryConcurrency: 1},
	)
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}

	export, err := p.FetchDatabaseMetrics(context.Background())
	if err != nil {
		t.Fatalf("FetchDatabaseMetrics: %v", err)
	}

	// Data is indexed by query position, so the order must be stable even when the
	// queries run one after another.
	data := export.Databases[0].Data
	if len(data) != 2 {
		t.Fatalf("expected 2 results, got %d", len(data))
	}
	for i, want := range []string{"a", "b"} {
		if data[i].QueryName != want {
			t.Errorf("data[%d].QueryName = %q, want %q", i, data[i].QueryName, want)
		}
	}
}
