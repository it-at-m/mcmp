<div id="top"></div>

## About The Project

**mcmp-eai-db-mssql** is an Enterprise Application Integration (EAI) service for the Munich Cloud Management Platform (MCMP). It discovers Microsoft SQL Server instances from the MCMP discovery backend, collects instance-specific metrics (version, collation, start time, logins, services and backup status) and reports them back to one or more MCMP backend instances.

The service is a thin adapter on top of [`mcmp-eai-db-base`](../mcmp-eai-db-base/README.md): all database-agnostic logic (worker pool, parallel query execution, error aggregation, export model, MCMP delivery) lives in the base module. This module only contributes the `spec.Spec` – DSN construction and the SQL queries.

### Key Features

- **MSSQL metrics discovery**: Executes a fixed set of named queries against every discovered server (`@@VERSION`, `DATABASEPROPERTYEX`, `sys.dm_os_sys_info`, `sys.server_principals`, `sys.dm_server_services`, `msdb.dbo.backupset`).
- **Spec-driven adapter**: The complete database-specific behaviour is described by a single `spec.Spec` (`Name`, `DriverName`, `DefaultPort`, `BuildDSN`, `Queries`). No `ResolveServers` hook is needed – MSSQL servers are used exactly as delivered by discovery.
- **URL-based DSN**: `BuildDSN` assembles a standard Go `url.URL` (`sqlserver://user:password@host:1433`), so credentials with special characters are escaped correctly without a hand-written connection string.
- **Multi-MCMP support**: Export data is sent concurrently to multiple MCMP backends via OAuth2; exactly one backend acts as the discovery backend.
- **Discovery backend integration**: The list of servers to analyze is fetched dynamically from the backend with `DiscoveryBackend = true` (via `DatabaseServerEndpoint`).
- **Parallel processing**: Configurable worker pool (`WorkerCount`) with a separately configurable number of concurrent queries per server (`QueryConcurrency`).
- **Standardized export**: `source.NewDatabaseSource` writes a local JSON file (`export_db_mssql.json`) per run and delivers the same payload to all `ApiEndpoint`s.
- **Graceful shutdown**: `app.Main` handles OS signals (`SIGINT`, `SIGTERM`) and cancels the run context; the shared runner closes rotating log files on exit.

### Data Analysis Flow

1. **Configuration loading**: `run` reads the TOML configuration via `config.LoadConfig[Config](appName)`.
2. **Validation**: `runner.Run` validates `GENERAL`, `LOGGING`, `[PROCESSOR]` (via `ProcessorConfig.Validate`: shared settings plus `SSLMode`) and every active `[[MCMP]]` block before any side effect occurs.
3. **Client creation**: One MCMP client per enabled backend. Exactly one active backend must set `DiscoveryBackend = true`, otherwise the run aborts.
4. **Server discovery**: `Processor.FetchDatabaseMetrics` calls `DatabaseServerEndpoint` on the discovery backend and receives the list of MSSQL servers (`FQDN`; `SID`/`PDB` are irrelevant for MSSQL).
5. **Concurrent analysis**: `WorkerCount` goroutines open one connection per server (DSN `sqlserver://<user>:<password>@<fqdn>:<port>`, default port `1433`), ping it and execute the queries of `mssqlQueries`:

   | Query name | Source | Returns |
   | --- | --- | --- |
   | `version` | `@@VERSION` | Unnamed column with the full product/version/edition/OS string. |
   | `charset` | `DATABASEPROPERTYEX(DB_NAME(), 'Collation')` | Unnamed column with the collation of the login's default database. |
   | `start_time` | `sys.dm_os_sys_info` | `sqlserver_start_time` of the instance. |
   | `active_logins` | `sys.server_principals` | `name` of all `WINDOWS_LOGIN`, `WINDOWS_GROUP` and `SQL_LOGIN` principals, excluding built-in and internal accounts (`sa`, `checkmk`, `MONNAGIOS`, `MCMP`, the two `MUENCHEN\srv-l-mg-*` admin groups, `##MS%`, `NT-AUTORI%`, `NT SERVICE%`). |
   | `extensions` | `sys.dm_server_services` | `servicename` of the SQL Server services of the instance. |
   | `backups` | `msdb.dbo.backupset` + `msdb.dbo.backupmediafamily` | Latest `Full`/`Differential`/`Log` backup of the `model` database per backup type and media path – aliased `Sicherungstyp`, `Letzte_Sicherung`, `Pfad_zum_Backup`. |

6. **Aggregation & statistics**: Failed servers are logged and counted. If **all** servers fail, the run fails with `ErrAllServersFailed`; on partial failure the export `status` is set to `ERROR`. Results are sorted by `FQDN`/`PDB` and statistics (count, fastest/slowest server, top 10) are logged.
7. **Persistence & transmission**: The JSON export is written to `export_db_mssql.json` (optionally under `GENERAL.ExportDir`) and POSTed to every configured `ApiEndpoint`.

## Documentation

### Requirements

- [Go](https://go.dev/) >= 1.27
- Network connectivity to the SQL Server instances to be analyzed (default port: 1433)
- Network connectivity to Keycloak / OAuth2 servers and the MCMP API endpoints
- A SQL Server login with at least
  - `VIEW SERVER STATE` (for `sys.dm_os_sys_info`, `sys.dm_server_services`),
  - `VIEW ANY DEFINITION` / read on `sys.server_principals`,
  - read access to `msdb.dbo.backupset` and `msdb.dbo.backupmediafamily`.

  If the login cannot read the backup history, the `backups` query fails and – because queries of one server are cancelled together – the whole server is reported as failed. Grant the required permissions or remove the query from `mssqlQueries` for such environments.

### Installation

#### 1. Clone the repository
```bash
git clone https://github.com/it-at-m/mcmp.git
cd mcmp/mcmp-eai-db-mssql
```

#### 2. Install dependencies
```bash
go mod tidy
```

#### 3. Build the application
```bash
go build -o mcmp-eai-db-mssql .
```

### Configuration

#### 1. Create the configuration file
```bash
cp mcmp-eai-db-mssql.toml.example mcmp-eai-db-mssql.toml
```

#### 2. Edit the configuration

- **[GENERAL]**
  - `TimeoutSeconds` (required, `> 0`): maximum duration of the whole run.
  - `MaxWorkers` (optional, default `8`): max. concurrent sources.
  - `LockEnabled` (optional, default `true`): prevents concurrent runs of the same EAI.
  - `ExportDir` (optional): directory for the exported JSON file.
- **[LOGGING]**: `Level`, `Output`, `Format`, `Filename` and the rotation settings (`MaxSize`, `MaxBackups`, `MaxAge`, `Compress`).
- **[[MCMP]]**: one block per MCMP backend.
  - `OAuthUrl`, `OAuthRealm`, `OAuthClientId`, `OAuthClientSecret`: OAuth2 / Keycloak credentials.
  - `ApiEndpoint`: target for the exported metrics (e.g. `/clients/eai-backend-service/db/mssql/import`).
  - `DiscoveryBackend`: boolean. **Exactly one** active backend must set this to `true`.
  - `DatabaseServerEndpoint`: endpoint on the discovery backend returning the MSSQL server list (e.g. `/clients/eai-backend-service/db/mssql/servers`). Only meaningful on the discovery backend.
- **[PROCESSOR]**
  - `WorkerCount`: number of parallel database workers (`<= 0` falls back to `5`).
  - `QueryConcurrency`: max. concurrent queries per server (`0` = unlimited).
  - `User` / `Password` (required): credentials used for every SQL Server instance.
  - `Port` (optional, default `1433`).
  - `SSLMode` (optional): TLS mode, see *Connection details*. Unset keeps the driver default.

#### 3. Example configuration

```toml
[GENERAL]
TimeoutSeconds = 600
# MaxWorkers   = 8
# LockEnabled  = true
# ExportDir    = "/var/lib/mcmp-eai-db-mssql"

[LOGGING]
Level      = "INFO"
Output     = "file"
Format     = "plain"
Filename   = "/var/log/mcmp-eai-db-mssql.log"
MaxSize    = 10
MaxBackups = 7
MaxAge     = 30
Compress   = true

# Discovery backend: DatabaseServerEndpoint provides the list of MSSQL servers.
[[MCMP]]
Enabled                = true
OAuthUrl               = 'http://kubernetes.docker.internal:8100/auth'
OAuthRealm             = 'local_realm'
OAuthClientId          = 'local'
OAuthClientSecret      = 'client_secret'
ApiEndpoint            = 'http://mcmp1.example.org/clients/eai-backend-service/db/mssql/import'
DiscoveryBackend       = true
DatabaseServerEndpoint = 'http://mcmp1.example.org/clients/eai-backend-service/db/mssql/servers'

# Additional delivery target (no discovery).
[[MCMP]]
Enabled           = true
OAuthUrl          = 'http://kubernetes.docker.internal:8100/auth'
OAuthRealm        = 'local_realm'
OAuthClientId     = 'local'
OAuthClientSecret = 'client_secret'
ApiEndpoint       = 'https://mcmp2.example.org/clients/eai-backend-service/db/mssql/import'
DiscoveryBackend  = false

[PROCESSOR]
WorkerCount      = 10
QueryConcurrency = 5
User             = '<USERNAME>'
Password         = '<PASSWORD>'
Port             = 1433
```

### Execution

```bash
./mcmp-eai-db-mssql
```

The exit code is `0` on success and non-zero on configuration or processing errors. Logs are written to the configured destination; the JSON export ends up in `ExportDir` (or the working directory).

## Architecture

```
mcmp-eai-db-mssql/
├── main.go                       # spec.Spec, Config, runner.Run wiring
├── queries.go                    # MSSQL queries (mssqlQueries)
├── mcmp-eai-db-mssql.toml.example
├── go.mod
└── README.md
```

### Key Components

- **`newDBSpec(sslMode)` (`spec.Spec`)**: `Name = "mssql"`, `DriverName = "sqlserver"`, `DefaultPort = 1433`, `BuildDSN` via `net/url` (capturing `sslMode`) and the `Queries` of `mssqlQueries`.
- **`ProcessorConfig`**: `spec.Config` + `SSLMode`; `Validate()` runs the shared checks and then the TLS mode allow-list.
- **`Config`**: implements `runner.AppConfig[ProcessorConfig]` (`General`, `LoggingConfig`, `MCMPConfigs`, `ProcessorConfig`, `Validate`).
- **`newSource`**: builds the `*processor.Processor` with `spec.NewProcessor` and wraps it into a data source with `source.NewDatabaseSource`.
- **`mcmp-eai-db-base`**: provides the generic pipeline (`processor`), the adapter abstraction (`spec`), the export source (`source`) and the shared runner (`runner`).

The driver (`github.com/microsoft/go-mssqldb`) is imported **blank** (`_`), because the adapter only uses `net/url` for DSN construction – the import exists solely to register the `sqlserver` driver with `database/sql` via `init()`. This is the main difference to the MariaDB adapter, which needs the package's API and therefore uses a named import.

### Connection details

- **DSN**: `sqlserver://<user>:<password>@<fqdn>:<port>` – built with `net/url`, so credentials with special characters are escaped. Without `SSLMode` the DSN carries no query parameters at all.
- **TLS**: controlled by `[PROCESSOR] SSLMode`, translated to `encrypt` / `TrustServerCertificate`:

  | `SSLMode` | DSN parameters | Meaning |
  | --- | --- | --- |
  | *(unset)* | – | go-mssqldb default, unchanged from previous versions. |
  | `disable` | `encrypt=false` | Plaintext. |
  | `require` | `encrypt=true`, `TrustServerCertificate=true` | Encrypted, certificate **not** verified – no protection against a man in the middle. |
  | `verify-ca` | `encrypt=true`, `TrustServerCertificate=false` | CA **and** hostname verified. |
  | `verify-full` | same as `verify-ca` | See note below. |

  `allow` and `prefer` are rejected at validation time: go-mssqldb has no negotiated downgrade to plaintext. `verify-ca` cannot be expressed separately from `verify-full` – as soon as `TrustServerCertificate=false`, the hostname is verified too.
- **Driver name** is `sqlserver`, as registered by `github.com/microsoft/go-mssqldb`.

## Data Model

### Export JSON

File name: `export_db_mssql.json`

```json
{
  "metadata": {
    "name": "mcmp-eai-db-mssql",
    "version": "1.0.0",
    "status": "SUCCESS",
    "fqdn": "mcmp-runner.example.com",
    "startTime": "2026-11-22T10:00:00Z",
    "endTime": "2026-11-22T10:00:42Z"
  },
  "databases": [
    {
      "fqdn": "dbserver01.example.com",
      "type": "mssql",
      "startTime": "2026-11-22T10:00:05Z",
      "endTime": "2026-11-22T10:00:07.5Z",
      "duration": 2500000000,
      "data": [
        {
          "queryName": "start_time",
          "duration": 12000000,
          "rows": [
            {
              "sqlserver_start_time": "2026-11-02 08:14:11 +01:00"
            }
          ]
        },
        {
          "queryName": "active_logins",
          "duration": 21000000,
          "rows": [
            {
              "name": "MUENCHEN\\svc-mcmp-monitor"
            }
          ]
        },
        {
          "queryName": "backups",
          "duration": 18000000,
          "rows": [
            {
              "sicherungstyp": "Vollsicherung (Full)",
              "letzte_sicherung": "2026-11-22 02:00:00 +01:00",
              "pfad_zum_backup": "\\\\backup01\\sql$\\model_full.bak"
            }
          ]
        }
      ]
    }
  ]
}
```

- `metadata` is produced by the shared framework (`app.EaiMetadata`) and injected afterwards; `status` is set to `ERROR` on partial failures.
- `sid`, `pdb` and `type` are omitted when empty. `sid`/`pdb` stay empty for MSSQL.
- `duration` is a `time.Duration` serialized as an integer number of nanoseconds.
- Column names are lower-cased and kept as-is. The German aliases of the `backups` query (`Sicherungstyp`, `Letzte_Sicherung`, `Pfad_zum_Backup`) are part of the report contract and therefore become `sicherungstyp`, `letzte_sicherung`, `pfad_zum_backup`.
- Values are not reinterpreted: text stays text, `NULL` becomes `null`, `[]byte` becomes a string, `time.Time` becomes an RFC3339Nano string.
- `version` and `charset` select expressions without an alias. SQL Server returns them with an **empty** column name, so they appear under the empty key `""` in the rows. If the consumer needs stable keys, add aliases in `queries.go` (e.g. `SELECT @@VERSION AS version`).

## License

Distributed under the MIT License. See `LICENSE` file for more information.

## Contact

it@M - opensource@muenchen.de

Project Link: [mcmp-eai-db-mssql](https://github.com/it-at-m/mcmp/tree/main/mcmp-eai-db-mssql)

<p align="right">(<a href="#top">back to top</a>)</p>
```