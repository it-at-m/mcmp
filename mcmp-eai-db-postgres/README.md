<div id="top"></div>

## About The Project

**mcmp-eai-db-postgres** is an Enterprise Application Integration (EAI) service for the Munich Cloud Management Platform (MCMP). It discovers PostgreSQL servers from the MCMP discovery backend, collects PostgreSQL-specific metrics (server version, database encodings, start time, roles, HBA rules and extensions) and reports them back to one or more MCMP backend instances.

The service is a thin adapter on top of [`mcmp-eai-db-base`](../mcmp-eai-db-base/README.md): all database-agnostic logic (worker pool, parallel query execution, error aggregation, export model, MCMP delivery) lives in the base module. This module only contributes the `spec.Spec` – DSN construction and the SQL queries.

### Key Features

- **PostgreSQL metrics discovery**: Executes a fixed set of named queries against every discovered server (`current_setting`, `pg_database`, `pg_postmaster_start_time()`, `pg_roles`, `pg_auth_members`, `pg_hba_file_rules`, `pg_extension`).
- **Spec-driven adapter**: The complete database-specific behaviour is described by a single `spec.Spec` (`Name`, `DriverName`, `DefaultPort`, `BuildDSN`, `Queries`). No `ResolveServers` hook is needed – PostgreSQL servers are used exactly as delivered by discovery.
- **URL-based DSN**: `BuildDSN` assembles a standard Go `url.URL` (`postgres://user:password@host:5432/postgres?sslmode=prefer`), so credentials with special characters are escaped correctly without a hand-written connection string.
- **Multi-MCMP support**: Export data is sent concurrently to multiple MCMP backends via OAuth2; exactly one backend acts as the discovery backend.
- **Discovery backend integration**: The list of servers to analyze is fetched dynamically from the backend with `DiscoveryBackend = true` (via `DatabaseServerEndpoint`).
- **Parallel processing**: Configurable worker pool (`WorkerCount`) with a separately configurable number of concurrent queries per server (`QueryConcurrency`).
- **Standardized export**: `source.NewDatabaseSource` writes a local JSON file (`export_db_postgres.json`) per run and delivers the same payload to all `ApiEndpoint`s.
- **Graceful shutdown**: `app.Main` handles OS signals (`SIGINT`, `SIGTERM`) and cancels the run context; the shared runner closes rotating log files on exit.

### Data Analysis Flow

1. **Configuration loading**: `run` reads the TOML configuration via `config.LoadConfig[Config](appName)`.
2. **Validation**: `runner.Run` validates `GENERAL`, `LOGGING`, `[PROCESSOR]` (via `ProcessorConfig.Validate`: shared settings plus `SSLMode`) and every active `[[MCMP]]` block before any side effect occurs.
3. **Client creation**: One MCMP client per enabled backend. Exactly one active backend must set `DiscoveryBackend = true`, otherwise the run aborts.
4. **Server discovery**: `Processor.FetchDatabaseMetrics` calls `DatabaseServerEndpoint` on the discovery backend and receives the list of PostgreSQL servers (`FQDN`; `SID`/`PDB` are irrelevant for PostgreSQL).
5. **Concurrent analysis**: `WorkerCount` goroutines open one connection per server (DSN `postgres://<user>:<password>@<fqdn>:<port>/postgres?sslmode=<SSLMode>`, default port `5432`, default TLS mode `prefer`), ping it and execute the queries of `postgresQueries`:

   | Query name | Source | Returns |
   | --- | --- | --- |
   | `version` | `current_setting('server_version')` | Unnamed column with the server version. |
   | `charset` | `pg_database` | `datname`, `datctype` for all databases except `postgres`, `template0`, `template1` and `repmgr`. |
   | `start_time` | `pg_postmaster_start_time()::timestamp(0)` | Unnamed column with the postmaster start time. |
   | `active_logins` | `pg_roles` + `pg_auth_members` | `rolname` of all login roles, excluding the internal roles `postgres`, `mon`, `mcmp`, `repmgr`, `pgbouncer`, `replicator`, `networker` and members of the `admin` role. |
   | `login_privileges` | `pg_hba_file_rules` | `type`, `database`, `user_name`, `address`, `auth_method` for all non-`local` rules whose auth method is not `peer`, `pam` or `trust`, excluding rules that only cover the internal roles. |
   | `extensions` | `pg_catalog.pg_extension` | `extname`, `extversion` of all installed extensions. |

6. **Aggregation & statistics**: Failed servers are logged and counted. If **all** servers fail, the run fails with `ErrAllServersFailed`; on partial failure the export `status` is set to `ERROR`. Results are sorted by `FQDN`/`PDB` and statistics (count, fastest/slowest server, top 10) are logged.
7. **Persistence & transmission**: The JSON export is written to `export_db_postgres.json` (optionally under `GENERAL.ExportDir`) and POSTed to every configured `ApiEndpoint`.

## Documentation

### Requirements

- [Go](https://go.dev/) >= 1.27
- Network connectivity to the PostgreSQL servers to be analyzed (default port: 5432)
- Network connectivity to Keycloak / OAuth2 servers and the MCMP API endpoints
- A PostgreSQL role allowed to read `pg_database`, `pg_roles`, `pg_auth_members`, `pg_catalog.pg_extension` and `pg_hba_file_rules`

  `pg_hba_file_rules` is only readable by superusers or roles with `pg_read_all_settings` plus `pg_read_server_files`; without that privilege the `login_privileges` query fails.

### Installation

#### 1. Clone the repository
```bash
git clone https://github.com/it-at-m/mcmp.git
cd mcmp/mcmp-eai-db-postgres
```

#### 2. Install dependencies
```bash
go mod tidy
```

#### 3. Build the application
```bash
go build -o mcmp-eai-db-postgres .
```

### Configuration

#### 1. Create the configuration file
```bash
cp mcmp-eai-db-postgres.toml.example mcmp-eai-db-postgres.toml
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
  - `ApiEndpoint`: target for the exported metrics (e.g. `/clients/eai-backend-service/db/postgres/import`).
  - `DiscoveryBackend`: boolean. **Exactly one** active backend must set this to `true`.
  - `DatabaseServerEndpoint`: endpoint on the discovery backend returning the PostgreSQL server list (e.g. `/clients/eai-backend-service/db/postgres/servers`). Only meaningful on the discovery backend.
- **[PROCESSOR]**
  - `WorkerCount`: number of parallel database workers (`<= 0` falls back to `5`).
  - `QueryConcurrency`: max. concurrent queries per server (`0` = unlimited).
  - `User` / `Password` (required): credentials used for every PostgreSQL server.
  - `Port` (optional, default `5432`).
  - `SSLMode` (optional, default `prefer`): TLS mode, see *Connection details*.

    The credentials live **flat** in `[PROCESSOR]`, not in a sub-table: `ProcessorConfig`
    embeds `spec.Config`, which embeds `spec.Credentials` with `mapstructure:",squash"`,
    so `[PROCESSOR.Postgres]` would be ignored. `SSLMode` is part of this adapter's
    `ProcessorConfig` – the shared `spec.Credentials` deliberately knows nothing about TLS.

#### 3. Example configuration

```toml
[GENERAL]
TimeoutSeconds = 600
# MaxWorkers   = 8
# LockEnabled  = true
# ExportDir    = "/var/lib/mcmp-eai-db-postgres"

[LOGGING]
Level      = "INFO"
Output     = "file"
Format     = "plain"
Filename   = "/var/log/mcmp-eai-db-postgres.log"
MaxSize    = 10
MaxBackups = 7
MaxAge     = 30
Compress   = true

# Discovery backend: DatabaseServerEndpoint provides the list of PostgreSQL servers.
[[MCMP]]
OAuthUrl               = "https://keycloak.example.com/auth"
OAuthRealm             = "local_realm"
OAuthClientId          = "<client-id>"
OAuthClientSecret      = "<client-secret>"
ApiEndpoint            = "http://localhost:8083/clients/eai-backend-service/db/postgres/import"
DiscoveryBackend       = true
DatabaseServerEndpoint = "http://localhost:8083/clients/eai-backend-service/db/postgres/servers"

# Additional delivery target (no discovery).
[[MCMP]]
OAuthUrl          = "https://keycloak-secondary.example.com/auth"
OAuthRealm        = "local_realm"
OAuthClientId     = "<client-id>"
OAuthClientSecret = "<client-secret>"
ApiEndpoint       = "http://secondary:8083/clients/eai-backend-service/db/postgres/import"
DiscoveryBackend  = false

# Credentials must be flat – NOT [PROCESSOR.Postgres].
[PROCESSOR]
WorkerCount      = 10
QueryConcurrency = 5
User             = "<USERNAME>"
Password         = "<PASSWORD>"
Port             = 5432
```

### Execution

```bash
./mcmp-eai-db-postgres
```

The exit code is `0` on success and non-zero on configuration or processing errors. Logs are written to the configured destination; the JSON export ends up in `ExportDir` (or the working directory).

## Architecture

```
mcmp-eai-db-postgres/
├── main.go                          # spec.Spec, Config, runner.Run wiring
├── queries.go                       # PostgreSQL queries (postgresQueries)
├── mcmp-eai-db-postgres.toml.example
├── go.mod
└── README.md
```

### Key Components

- **`newDBSpec(sslMode)` (`spec.Spec`)**: `Name = "postgres"`, `DriverName = "pgx"`, `DefaultPort = 5432`, `BuildDSN` via `net/url` (capturing `sslMode`) and the `Queries` of `postgresQueries`.
- **`ProcessorConfig`**: `spec.Config` + `SSLMode`; `Validate()` runs the shared checks and then the TLS mode allow-list.
- **`Config`**: implements `runner.AppConfig[ProcessorConfig]` (`General`, `LoggingConfig`, `MCMPConfigs`, `ProcessorConfig`, `Validate`).
- **`newSource`**: builds the `*processor.Processor` with `spec.NewProcessor` and wraps it into a data source with `source.NewDatabaseSource`.
- **`mcmp-eai-db-base`**: provides the generic pipeline (`processor`), the adapter abstraction (`spec`), the export source (`source`) and the shared runner (`runner`).

The driver (`github.com/jackc/pgx/v5/stdlib`) is imported **blank** (`_`), because the adapter only uses `net/url` for DSN construction – the import exists solely to register the `pgx` driver with `database/sql` via `init()`.

### Connection details

- Database: the connection always targets the `postgres` database (`u.Path = "postgres"`). All metrics that are collected per database (`charset`) are read from catalogs and therefore independent of the connected database.
- TLS: controlled by `[PROCESSOR] SSLMode`, default `prefer` (TLS when the server offers it, plaintext fallback). For production use `verify-full`, which verifies the CA signature *and* the hostname. Optional: `disable`, `allow`, `prefer`, `require`, `verify-ca`. Note that `require` encrypts the connection but does **not** verify the certificate, so it does not protect against a man in the middle.
- Driver / DSN scheme: the registered driver name is `pgx`; the DSN uses the `postgres://` scheme, which is accepted by `pgx`'s `stdlib` wrapper.

## Data Model

### Export JSON

File name: `export_db_postgres.json`

```json
{
  "metadata": {
    "name": "mcmp-eai-db-postgres",
    "version": "1.0.0",
    "status": "SUCCESS",
    "fqdn": "mcmp-runner.example.com",
    "startTime": "2026-11-22T10:00:00Z",
    "endTime": "2026-11-22T10:00:42Z"
  },
  "databases": [
    {
      "fqdn": "dbserver01.example.com",
      "type": "postgres",
      "startTime": "2026-11-22T10:00:05Z",
      "endTime": "2026-11-22T10:00:07.5Z",
      "duration": 2500000000,
      "data": [
        {
          "queryName": "charset",
          "duration": 12000000,
          "rows": [
            {
              "datname": "appdb",
              "datctype": "de_DE.UTF-8"
            }
          ]
        },
        {
          "queryName": "active_logins",
          "duration": 21000000,
          "rows": [
            {
              "rolname": "app_user"
            }
          ]
        },
        {
          "queryName": "extensions",
          "duration": 18000000,
          "rows": [
            {
              "extname": "pg_stat_statements",
              "extversion": "1.10"
            }
          ]
        }
      ]
    }
  ]
}
```

- `metadata` is produced by the shared framework (`app.EaiMetadata`) and injected afterwards; `status` is set to `ERROR` on partial failures.
- `sid`, `pdb` and `type` are omitted when empty. `sid`/`pdb` stay empty for PostgreSQL.
- `duration` is a `time.Duration` serialized as an integer number of nanoseconds.
- Column names are lower-cased and kept as-is. `login_privileges` returns array columns (`database`, `user_name`), which the shared value conversion does not special-case – see the note below.
- Values are not reinterpreted: text stays text, `NULL` becomes `null`, `[]byte` becomes a string, `time.Time` becomes an RFC3339Nano string.

## License

Distributed under the MIT License. See `LICENSE` file for more information.

## Contact

it@M - opensource@muenchen.de

Project Link: [mcmp-eai-db-postgres](https://github.com/it-at-m/mcmp/tree/main/mcmp-eai-db-postgres)

<p align="right">(<a href="#top">back to top</a>)</p>
```