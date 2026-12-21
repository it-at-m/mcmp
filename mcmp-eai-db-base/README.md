<div id="top"></div>

## About The Project

**mcmp-eai-db-base** is the shared base module for all database EAI services of the Munich Cloud Management Platform (MCMP). It contains the database-agnostic logic used by the concrete adapters: `mcmp-eai-db-oracle`, `mcmp-eai-db-postgres`, `mcmp-eai-db-mysql`, `mcmp-eai-db-mariadb`, `mcmp-eai-db-mssql` and others.

An adapter only provides the dialect-specific parts – DSN construction, SQL queries and optionally a resolution of the discovery results into connection targets – described by a `spec.Spec`.

### Key Features

- **Spec-driven adapters**: An adapter describes its database in a single `spec.Spec` (`Name`, `DriverName`, `DefaultPort`, `BuildDSN`, `Queries`, optional `ResolveServers` hook).
- **Generic processing pipeline**: Worker pool across all servers, parallel queries per server (`QueryConcurrency`), error aggregation, statistics logging and stable output ordering.
- **Dialect abstraction**: Driver name, DSN construction and the SQL queries to execute are provided via the `Dialect` interface.
- **Pluggable server discovery**: The server list (`FQDN`, `SID`, `PDB`) is obtained from the MCMP discovery backend via `DatabaseServerProvider`. `Spec.ResolveServers` lets an adapter transform it (Oracle: host + SID → one target per PDB, including RAC topology).
- **Multi-MCMP support**: Export data is sent in parallel to multiple configured MCMP backends (OAuth2); exactly one backend acts as the discovery backend.
- **Standardized data source**: `source.NewDatabaseSource` creates a fully configured `datasource.JsonFileSource`, including a local JSON export file per run (`export_db_<type>.json`).
- **Shared runner**: `runner.Run` handles logging setup, validation, client creation, timeout/locking and lifecycle (graceful shutdown, closing rotating log files).
- **Unified export data model**: `processor.Export` / `processor.DatabaseMetrics` / `processor.QueryResult` with automatic conversion of SQL values into JSON-friendly types.

### Processing Flow

1. **Load configuration**: `run` reads the TOML file via `config.LoadConfig[Config](appName)`.
2. **Validate before side effects**: `runner.Run` checks the timeout (`TimeoutSeconds > 0`), `MaxWorkers >= 0`, the logging configuration and `Config.Validate()`, which delegates to the adapter's `ProcessorConfig.Validate` (shared settings plus adapter-specific TLS). Only afterwards is the global logger set up.
3. **Create clients**: A timeout context is derived from `GENERAL.TimeoutSeconds`; one client is built per active `[[MCMP]]` backend. Exactly one backend must set `DiscoveryBackend = true`, otherwise the run aborts with `ErrNoDiscoveryBackend`. Disabled backends are skipped.
4. **Create processor**: The `SourceFactory` builds the spec for this run (`newDBSpec(cfg.SSLMode)`) and calls `spec.NewProcessor`, which returns a `*processor.Processor` (dialect + server provider).
5. **Server discovery**: `Processor.FetchDatabaseMetrics` calls `GetAllDatabaseServers` and applies `Spec.ResolveServers` if present.
6. **Parallel analysis**: `WorkerCount` goroutines process the servers. Per server: `sql.Open`, `PingContext` (fail fast), then the dialect's `NamedQuery` entries in parallel via `errgroup` (`QueryConcurrency > 0` limits concurrency, `0` means unlimited).
7. **Aggregation & statistics**: Failed servers are logged and counted. If **all** servers failed, `ErrAllServersFailed` is returned; on partial failure `Export.Status` is set to `ERROR`. Results are then sorted by `FQDN`/`PDB` and statistics are logged (count, fastest/slowest database, top 10).
8. **Persistence & transmission**: `source.NewDatabaseSource` writes the JSON file and sends it in parallel to all `ApiEndpoint`s.

## Documentation

### Requirements

- [Go](https://go.dev/) >= 1.27
- Network connectivity to Keycloak/OAuth2 servers and the MCMP API endpoints
- Network connectivity to the database servers to be analyzed (ports are adapter-specific)

### Dependencies

```go
require (
	github.com/it-at-m/mcmp/mcmp-eai-common v0.0.0-20261025192727-49576af51ef4
	golang.org/x/sync v0.24.0
)
```

The module is wired into the repository via `go.work`:

```bash
go work sync
go mod tidy
```

### Usage in an Adapter

An adapter consists of four parts: the SQL queries, a `spec.Spec`, the `Config` and the `main.go` that calls `runner.Run`.

#### 1. Define queries

```go
var postgresQueries = []base.NamedQuery{
	{Name: "instance_info", SQL: `SELECT version() AS version, current_database() AS database_name`},
	{Name: "users", SQL: `SELECT usename AS username, usesuper AS is_superuser FROM pg_user`},
}
```

The `Name` later appears as `queryName` in the export. Column names are automatically lower-cased.

#### 2. Describe the `spec.Spec`

The spec is built by a function, not a package variable, because `BuildDSN` captures the adapter's TLS mode:

```go
func newDBSpec(sslMode string) spec.Spec {
	return spec.Spec{
		Name:        "postgres",
		DriverName:  "pgx",
		DefaultPort: 5432,
		BuildDSN: func(creds spec.Credentials, s base.Server) string {
			u := url.URL{
				Scheme: "postgres",
				User:   url.UserPassword(creds.User, creds.Password),
				Host:   spec.HostPort(creds, s),
				Path:   "postgres",
			}
			q := u.Query()
			q.Set("sslmode", sslModeOrDefault(sslMode))
			u.RawQuery = q.Encode()
			return u.String()
		},
		Queries: postgresQueries,
		// ResolveServers: nil -> discovery results are used as-is
	}
}
```

`ResolveServers` is only required for types that must transform the raw discovery data (see Oracle below). `spec.HostPort` renders `<fqdn>:<port>` via `net.JoinHostPort` and keeps IPv6 literals valid – prefer it over `fmt.Sprintf("%s:%d")`. `creds.Port` is already pre-filled with `DefaultPort` when `Port = 0` is configured.

#### 3. Provide the configuration (`AppConfig`)

```go
// ProcessorConfig embeds the shared settings and adds what this driver needs.
type ProcessorConfig struct {
spec.Config `mapstructure:",squash"`
SSLMode     string `mapstructure:"SSLMode"` // adapter-specific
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
if err := c.PROCESSOR.Validate(); err != nil { // spec.Config + adapter TLS
return fmt.Errorf("PROCESSOR: %w", err)
}
// ... MCMP validation, see the adapters
return nil
}
```

The shared keys of the `[PROCESSOR]` section are identical for all database EAIs (flat, thanks to `mapstructure:",squash"`). Any additional key is adapter-specific – the TLS adapters add `SSLMode`, Oracle adds nothing:

```toml
[PROCESSOR]
WorkerCount      = 5   # servers analyzed in parallel, <= 0 -> 5
QueryConcurrency = 3   # parallel queries per server, 0 -> unlimited
User             = "mcmp_monitor"
Password         = "********"
Port             = 0   # 0 -> DefaultPort of the spec (e.g. 5432)
# SSLMode        = "verify-full"   # postgres, mysql, mariadb, mssql only
```

#### 4. Call `runner.Run`

```go
const appName = "mcmp-eai-db-postgres"

func main() { app.Main(run) }

func run(ctx context.Context) error {
	cfg, err := config.LoadConfig[Config](appName)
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
    // The spec is built per run because BuildDSN captures the TLS mode.
    sp := newDBSpec(cfg.SSLMode)
    proc, err := spec.NewProcessor(sp, cfg.Config, discovery, logger)
    if err != nil {
        return nil, err
    }
    return source.NewDatabaseSource(sp.Name, general.ExportDir, proc.FetchDatabaseMetrics, targets, logger), nil
}
```

The database driver must be imported in the adapter so that its `database/sql`
registration (`init()`) takes effect. Two forms are common:

```go
// Registration only: the adapter does not need the package's API.
import _ "github.com/jackc/pgx/v5/stdlib"
```

```go
// Registration *and* use: for MySQL/MariaDB the package also provides the DSN
// builder, so a regular named import is required.
import "github.com/go-sql-driver/mysql"

cfg := mysql.NewConfig()
cfg.User = creds.User
cfg.Passwd = creds.Password
cfg.Net = "tcp"
cfg.Addr = spec.HostPort(creds, server)
return cfg.FormatDSN()
```

A blank import is only correct when the package is not otherwise used; importing
it twice (once blank, once named) is redundant, since `init()` runs either way.
Make sure `Spec.DriverName` matches the name the driver registers with
`database/sql` (`mysql`, `pgx`, `oracle`, …).

#### 5. Optional: `ResolveServers` (Oracle example)

Oracle discovery only returns containers (host + SID). The hook opens one connection per container, lists the queryable PDBs, deduplicates them by `GUID` (stable across the whole cluster) and additionally collects the instance topology for RAC databases:

```go
func resolveOraclePDBs(
	ctx context.Context,
	logger logging.Logger,
	creds spec.Credentials,
	servers []mcmp.DatabaseServer,
) ([]base.Server, error) {
	var out []base.Server
	seen := make(map[string]struct{})
	for _, srv := range servers {
		targets, warn, err := resolveContainer(ctx, creds, srv, seen)
		// ... collect errors per container (errors.Join), log warnings
		out = append(out, targets...)
	}
	return out, nil
}
```

Cluster results are stored in `Server.Cluster` and appended to `data` after the per-database queries. For queries inside such hooks, `processor.QueryRows(ctx, db, sql)` is available.

## Architecture

```
mcmp-eai-db-base/
├── pkg/
│   ├── processor/   # Server, Dialect, NamedQuery, worker pool, export data model, QueryRows
│   ├── spec/        # Spec/Credentials/Config + NewProcessor: the adapter-facing part
│   ├── source/      # NewDatabaseSource: JsonFileSource[*processor.Export] + filename scheme
│   └── runner/      # Run(): logging, validation, clients, discovery selection, lifecycle
├── go.mod
├── go.sum
└── README.md
```

A concrete adapter therefore consists only of `main.go` (spec, config, callbacks), `queries.go` and an example TOML – see e.g. `mcmp-eai-db-oracle`.

## API Reference

### Package `processor`

| Symbol | Description |
| --- | --- |
| `Server` | `{FQDN, SID, PDB string; Cluster []QueryResult}` – a target to analyze (`SID`/`PDB` are Oracle-specific). |
| `ServerProvider` / `ServerProviderFunc` | Interface resp. function adapter: `GetServers(ctx) ([]Server, error)`. |
| `Dialect` | `Name()`, `DriverName()`, `DSN(server Server) string`, `Queries() []NamedQuery`. |
| `NamedQuery` | `{Name, SQL string}` – `Name` ends up as `queryName` in the export. |
| `Config` | `{WorkerCount, QueryConcurrency int}` – `WorkerCount <= 0` ⇒ **5**. |
| `NewProcessor(provider, dialect, logger, config)` | Creates the processor; `logger == nil` ⇒ no-op logger. |
| `(*Processor).FetchDatabaseMetrics(ctx)` | Runs discovery and analysis, returns `*Export`. |
| `QueryRows(ctx, *sql.DB, query)` | Executes a query and returns JSON-friendly rows (for `ResolveServers` hooks). |
| `Export` | `app.EaiMetadata` (`json:"metadata"`) + `Databases []DatabaseMetrics`. |
| `DatabaseMetrics` | `fqdn`, `sid` (omitempty), `pdb` (omitempty), `type` (omitempty), `startTime`, `endTime`, `duration`, `data`. |
| `QueryResult` | `queryName`, `duration`, `rows []map[string]any`. |

**Error values**

- `ErrNilProvider` – no `ServerProvider` supplied.
- `ErrNoDialect` – no `Dialect` supplied.
- `ErrAllServersFailed` – not a single server could be processed.

**SQL value conversion**: Column names are lower-cased; `NULL` ⇒ `null`; `[]byte` ⇒ `string`; `time.Time` ⇒ RFC3339Nano string. Other values are **not** reinterpreted – a column the database reports as text stays text, even if its content looks numeric.

**Error handling**: Error messages are normalized to a single line for logging. A failed server does not discard the entire export.

### Package `spec`

| Symbol | Description |
| --- | --- |
| `Credentials` | `User`, `Password`, `Port` (`mapstructure`). TLS settings are deliberately **not** part of this struct – every driver names and structures them differently. |
| `Config` | `{WorkerCount, QueryConcurrency int; Credentials}` – credentials are `squash`ed, so the TOML stays flat. |
| `(Config).Validate(defaultPort int)` | Validates `User`, `Password`, the port range and negative worker/concurrency values. |
| `HostPort(creds Credentials, server processor.Server) string` | Builds `<fqdn>:<port>` via `net.JoinHostPort`; keeps IPv6 literals valid. |
| `Spec` | `Name`, `DriverName`, `DefaultPort`, `BuildDSN`, `Queries`, `ResolveServers` (optional). Has **no** `Validate` method – validation lives in the adapter's `ProcessorConfig`. |
| `NewProcessor(sp, cfg, provider, logger)` | Wires the `Spec` into the generic pipeline; applies the default port and maps `mcmp.DatabaseServer` → `processor.Server`. Rejects a missing provider with `ErrNilProvider` – including a *typed* nil such as a nil `*mcmp.Client`. |

**Method shadowing:** an adapter's `ProcessorConfig.Validate() error` hides the
promoted `spec.Config.Validate(defaultPort int)`. Call the shared validation
explicitly (`p.Config.Validate(defaultPort)`), otherwise the embedded checks for
`User`, `Password` and `Port` never run.


### Package `source`

| Symbol | Description |
| --- | --- |
| `NewDatabaseSource[T](dbType, exportDir string, fetcher datasource.DataFetcher[T], targets []datasource.SendTarget, logger logging.Logger) app.DataSource[T]` | Builds the single data source of a database EAI: a `datasource.JsonFileSource[T]` including the export filename. |
| `Filename(dbType, exportDir string) string` | Returns the derived filename (for tests). |

**Filename scheme**: `export_db_<type>.json`, where `<type>` is lower-cased and reduced to `[a-z0-9_-]` (`MS SQL Server` → `ms_sql_server`). Every database EAI exports all servers of its type into **one** document, which is why the identifier-based naming of `commonrunner.NewJSONSource` is deliberately not used (it would duplicate the type: `export_db-mariadb_mariadb.json`).

### Package `runner`

| Symbol | Description |
| --- | --- |
| `AppConfig[P]` | `General()`, `LoggingConfig()`, `MCMPConfigs() []mcmp.Config`, `ProcessorConfig() P`, `Validate() error`. |
| `SourceFactory[P]` | `func(cfg P, discovery *mcmp.Client, general commonrunner.GeneralConfig, targets []datasource.SendTarget, logger logging.Logger) (app.DataSource[*processor.Export], error)`. |
| `Run[P](ctx, appName string, cfg AppConfig[P], newSource SourceFactory[P]) error` | Executes the complete run: timeout context, logger, validation, clients, data source, `app.RunEAI`. |
| `ErrNoDiscoveryBackend` | No active MCMP backend with `DiscoveryBackend = true`. |

**Runner notes**

- `GENERAL.TimeoutSeconds` bounds the entire run (`context.WithTimeout`) and is mandatory (`ErrTimeoutRequired`).
- `GENERAL.MaxWorkers` must not be negative (`ErrNegativeMaxWorkers`).
- **Exactly one** active MCMP backend must set `DiscoveryBackend = true` – otherwise the run aborts. For database EAIs this backend is mandatory, unlike in the generic `commonrunner`.
- `GENERAL.LockEnabled` prevents concurrent runs of the same EAI (`app.RunEAI`).
- `GENERAL.ExportDir` is used as a prefix for the export filename.
- The logger is closed at the end of the run so that no lines are lost in short-lived cronjob containers.

## Data Model

### Export JSON

```json
{
  "metadata": {
    "name": "mcmp-eai-db-oracle",
    "version": "1.0.0",
    "status": "SUCCESS",
    "fqdn": "mcmp-runner.example.com",
    "startTime": "2026-11-22T10:00:00Z",
    "endTime": "2026-11-22T10:05:00Z"
  },
  "databases": [
    {
      "fqdn": "dbserver01.example.com",
      "sid": "ORCL",
      "pdb": "PDB01",
      "type": "oracle",
      "startTime": "2026-11-22T10:01:23Z",
      "endTime": "2026-11-22T10:01:25.5Z",
      "duration": 2500000000,
      "data": [
        {
          "queryName": "instances",
          "duration": 1500000000,
          "rows": [
            {
              "pdb_name": "PDB01",
              "host_name": "dbserver01.example.com",
              "characterset": "AL32UTF8"
            }
          ]
        },
        {
          "queryName": "cluster_instances",
          "duration": 0,
          "rows": []
        }
      ]
    }
  ]
}
```

- `metadata` is produced by the shared framework (`app.EaiMetadata`) and injected afterwards via `SetEaiMetadata`. On partial failure, `status` is set to `ERROR`.
- `sid`, `pdb` and `type` are omitted when empty.
- `duration` is a `time.Duration` and is serialized as an integer number of nanoseconds.
- Cluster results from `ResolveServers` (e.g. `cluster_instances`, `database_info`) appear after the per-database queries with `duration: 0`, since they are already collected during resolution.

## License

Distributed under the MIT License. See `LICENSE` file for more information.

## Contact

it@M - opensource@muenchen.de

Project Link: [mcmp-eai-db-base](https://github.com/it-at-m/mcmp/tree/main/mcmp-eai-db-base)

<p align="right">(<a href="#top">back to top</a>)</p>
```