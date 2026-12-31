<div id="top"></div>

## About The Project

**mcmp-eai-db-mariadb** is an Enterprise Application Integration (EAI) service for the Munich Cloud Management Platform (MCMP). It discovers MariaDB servers from the MCMP discovery backend, collects MariaDB-specific metrics (server version, character set, start time, login privileges and databases) and reports them back to one or more MCMP backend instances.

The service is a thin adapter on top of [`mcmp-eai-db-base`](../mcmp-eai-db-base/README.md): all database-agnostic logic (worker pool, parallel query execution, error aggregation, export model, MCMP delivery) lives in the base module. This module only contributes the `spec.Spec` – DSN construction and the SQL queries.

### Key Features

- **MariaDB metrics discovery**: Executes a fixed set of named queries against every discovered server (`@@version`, `@@character_set_server`, `performance_schema.global_status`, `mysql.db`, `mysql.user`).
- **Spec-driven adapter**: The complete database-specific behaviour is described by a single `spec.Spec` (`Name`, `DriverName`, `DefaultPort`, `BuildDSN`, `Queries`). No `ResolveServers` hook is needed – MariaDB servers are used exactly as delivered by discovery.
- **Multi-MCMP support**: Export data is sent concurrently to multiple MCMP backends via OAuth2; exactly one backend acts as the discovery backend.
- **Discovery backend integration**: The list of servers to analyze is fetched dynamically from the backend with `DiscoveryBackend = true` (via `DatabaseServerEndpoint`).
- **Parallel processing**: Configurable worker pool (`WorkerCount`) with a separately configurable number of concurrent queries per server (`QueryConcurrency`).
- **Standardized export**: `source.NewDatabaseSource` writes a local JSON file (`export_db_mariadb.json`) per run and delivers the same payload to all `ApiEndpoint`s.
- **Graceful shutdown**: `app.Main` handles OS signals (`SIGINT`, `SIGTERM`) and cancels the run context; the shared runner closes rotating log files on exit.

### Data Analysis Flow

1. **Configuration loading**: `run` reads the TOML configuration via `config.LoadConfig[Config](appName)`.
2. **Validation**: `runner.Run` validates `GENERAL`, `LOGGING`, `[PROCESSOR]` (via `ProcessorConfig.Validate`: shared settings plus `SSLMode`) and every active `[[MCMP]]` block before any side effect occurs.
3. **Client creation**: One MCMP client per enabled backend. Exactly one active backend must set `DiscoveryBackend = true`, otherwise the run aborts.
4. **Server discovery**: `Processor.FetchDatabaseMetrics` calls `DatabaseServerEndpoint` on the discovery backend and receives the list of MariaDB servers (`FQDN`; `SID`/`PDB` are irrelevant for MariaDB).
5. **Concurrent analysis**: `WorkerCount` goroutines open one connection per server (DSN built with `mysql.NewConfig()` / `FormatDSN()`, default port `3306`), ping it and execute the queries of `mariadbQueries`:

   | Query name | Source | Returns |
   | --- | --- | --- |
   | `version` | `@@version` | MariaDB server version string. |
   | `charset` | `@@character_set_server` | Server default character set. |
   | `start_time` | `performance_schema.global_status` (`Uptime`) | `server_start_time` computed as `NOW() - INTERVAL Uptime SECOND`. |
   | `login_privileges` | `mysql.user` | `user`, `host` for all non-system accounts (internal accounts `PUBLIC`, `mon`, `dbm`, `mydba`, `mysql`, `root`, `logrotate`, `mcmp%`, `*.sys`, `mysql.%` are excluded). |
   | `databases` | `mysql.db` | Databases with granted privileges, excluding `mysql`, `sys` and `performance_schema`. |

6. **Aggregation & statistics**: Failed servers are logged and counted. If **all** servers fail, the run fails with `ErrAllServersFailed`; on partial failure the export `status` is set to `ERROR`. Results are sorted by `FQDN`/`PDB` and statistics (count, fastest/slowest server, top 10) are logged.
7. **Persistence & transmission**: The JSON export is written to `export_db_mariadb.json` (optionally under `GENERAL.ExportDir`) and POSTed to every configured `ApiEndpoint`.

## Documentation

### Requirements

- [Go](https://go.dev/) >= 1.27
- Network connectivity to the MariaDB servers to be analyzed (default port: 3306)
- Network connectivity to Keycloak / OAuth2 servers and the MCMP API endpoints
- A MariaDB user allowed to read `mysql.user`, `mysql.db` and `performance_schema.global_status`

### Installation

#### 1. Clone the repository
```bash
git clone https://github.com/it-at-m/mcmp.git
cd mcmp/mcmp-eai-db-mariadb
```

#### 2. Install dependencies
```bash
go mod tidy
```

#### 3. Build the application
```bash
go build -o mcmp-eai-db-mariadb .
```

### Configuration

#### 1. Create the configuration file
```bash
cp mcmp-eai-db-mariadb.toml.example mcmp-eai-db-mariadb.toml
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
  - `ApiEndpoint`: target for the exported metrics (e.g. `/clients/eai-backend-service/db/mariadb/import`).
  - `DiscoveryBackend`: boolean. **Exactly one** active backend must set this to `true`.
  - `DatabaseServerEndpoint`: endpoint on the discovery backend returning the MariaDB server list (e.g. `/clients/eai-backend-service/db/mariadb/servers`). Only meaningful on the discovery backend.
- **[PROCESSOR]**
  - `WorkerCount`: number of parallel database workers (`<= 0` falls back to `5`).
  - `QueryConcurrency`: max. concurrent queries per server (`0` = unlimited).
  - `User` / `Password` (required): credentials used for every MariaDB server.
  - `Port` (optional, default `3306`).
  - `SSLMode` (optional): TLS mode, see *Connection details*. Unset keeps the driver default.

#### 3. Example configuration

```toml
[GENERAL]
TimeoutSeconds = 600
# MaxWorkers   = 8
# LockEnabled  = true
# ExportDir    = "/var/lib/mcmp-eai-db-mariadb"

[LOGGING]
Level      = "INFO"
Output     = "file"
Format     = "plain"
Filename   = "/var/log/mcmp-eai-db-mariadb.log"
MaxSize    = 10
MaxBackups = 7
MaxAge     = 30
Compress   = true

# Discovery backend: DatabaseServerEndpoint provides the list of MariaDB servers.
[[MCMP]]
Enabled                = true
OAuthUrl               = 'http://kubernetes.docker.internal:8100/auth'
OAuthRealm             = 'local_realm'
OAuthClientId          = 'local'
OAuthClientSecret      = 'client_secret'
ApiEndpoint            = 'http://mcmp1.example.org/clients/eai-backend-service/db/mariadb/import'
DiscoveryBackend       = true
DatabaseServerEndpoint = 'http://mcmp1.example.org/clients/eai-backend-service/db/mariadb/servers'

# Additional delivery target (no discovery).
[[MCMP]]
Enabled           = true
OAuthUrl          = 'http://kubernetes.docker.internal:8100/auth'
OAuthRealm        = 'local_realm'
OAuthClientId     = 'local'
OAuthClientSecret = 'client_secret'
ApiEndpoint       = 'https://mcmp2.example.org/clients/eai-backend-service/db/mariadb/import'
DiscoveryBackend  = false

[PROCESSOR]
WorkerCount      = 10
QueryConcurrency = 5
User             = '<USERNAME>'
Password         = '<PASSWORD>'
Port             = 3306
```

### Execution

```bash
./mcmp-eai-db-mariadb
```

The exit code is `0` on success and non-zero on configuration or processing errors. Logs are written to the configured destination; the JSON export ends up in `ExportDir` (or the working directory).

## Architecture

```
mcmp-eai-db-mariadb/
├── main.go                       # spec.Spec, Config, runner.Run wiring
├── queries.go                    # MariaDB queries (mariadbQueries)
├── mcmp-eai-db-mariadb.toml.example
├── go.mod
└── README.md
```

### Key Components

- **`newDBSpec(sslMode)` (`spec.Spec`)**: `Name = "mariadb"`, `DriverName = "mysql"`, `DefaultPort = 3306`, `BuildDSN` via `mysql.NewConfig()` (capturing `sslMode`) and the `Queries` of `mariadbQueries`.
- **`ProcessorConfig`**: `spec.Config` + `SSLMode`; `Validate()` runs the shared checks and then the TLS mode allow-list.
- **`Config`**: implements `runner.AppConfig[ProcessorConfig]` (`General`, `LoggingConfig`, `MCMPConfigs`, `ProcessorConfig`, `Validate`).
- **`newSource`**: builds the `*processor.Processor` with `spec.NewProcessor` and wraps it into a data source with `source.NewDatabaseSource`.
- **`mcmp-eai-db-base`**: provides the generic pipeline (`processor`), the adapter abstraction (`spec`), the export source (`source`) and the shared runner (`runner`).

The MariaDB driver (`github.com/go-sql-driver/mysql`) is imported **named**, because its API is needed for DSN construction – the import registers the `mysql` driver via `init()` at the same time.

### Connection details

- **DSN**: built with `mysql.NewConfig()` / `FormatDSN()` against `<fqdn>:<port>`. Without `SSLMode` no `tls` parameter is emitted, so the connection stays as before.
- **TLS**: controlled by `[PROCESSOR] SSLMode`, translated to the driver's `tls` option:

  | `SSLMode` | `tls=` | Meaning |
  | --- | --- | --- |
  | *(unset)* | – | go-sql-driver default: plaintext. |
  | `disable` | `false` | Plaintext, explicit. |
  | `require` | `skip-verify` | Encrypted, certificate **not** verified. |
  | `verify-ca` | `true` | Verified against the system roots. |
  | `verify-full` | `true` | Same as `verify-ca`. |

      `allow` and `prefer` are rejected at validation time: go-sql-driver has no negotiated downgrade to plaintext. `verify-ca` cannot be expressed separately – with `tls=true` the driver always sets `tls.Config.ServerName` from the dialed address, so the hostname is verified as well. Custom CAs are not supported yet; the driver verifies against the system trust store.

### Relation to `mcmp-eai-db-mysql`

MySQL and MariaDB are served by two separate adapters whose code is currently identical apart from the identity of the EAI:

| Aspect | `mcmp-eai-db-mariadb` | `mcmp-eai-db-mysql` |
| --- | --- | --- |
| `Spec.Name` → export file | `export_db_mariadb.json` | `export_db_mysql.json` |
| `type` field in the export | `mariadb` | `mysql` |
| MCMP endpoints | `.../db/mariadb/...` | `.../db/mysql/...` |

Driver, port, DSN construction, TLS mapping and **all** queries (including the `login_privileges` exclusion list) are the same. Keep the two `queries.go`, `mysqlTLSMode` and `ProcessorConfig` implementations in sync when changing either.

## Data Model

### Export JSON

File name: `export_db_mariadb.json`

```json
{
  "metadata": {
    "name": "mcmp-eai-db-mariadb",
    "version": "1.0.0",
    "status": "SUCCESS",
    "fqdn": "mcmp-runner.example.com",
    "startTime": "2026-11-22T10:00:00Z",
    "endTime": "2026-11-22T10:00:42Z"
  },
  "databases": [
    {
      "fqdn": "dbserver01.example.com",
      "type": "mariadb",
      "startTime": "2026-11-22T10:00:05Z",
      "endTime": "2026-11-22T10:00:07.5Z",
      "duration": 2500000000,
      "data": [
        {
          "queryName": "version",
          "duration": 12000000,
          "rows": [
            {
              "@@version": "10.11.6-MariaDB-1:10.11.6+maria~ubu2204"
            }
          ]
        },
        {
          "queryName": "charset",
          "duration": 9000000,
          "rows": [
            {
              "@@character_set_server": "utf8mb4"
            }
          ]
        },
        {
          "queryName": "start_time",
          "duration": 15000000,
          "rows": [
            {
              "server_start_time": "2026-11-02 08:14:11"
            }
          ]
        },
        {
          "queryName": "login_privileges",
          "duration": 21000000,
          "rows": [
            {
              "user": "app_user",
              "host": "10.0.0.%"
            }
          ]
        },
        {
          "queryName": "databases",
          "duration": 11000000,
          "rows": [
            {
              "db": "appdb"
            }
          ]
        }
      ]
    }
  ]
}
```

- `metadata` is produced by the shared framework (`app.EaiMetadata`) and injected afterwards; `status` is set to `ERROR` on partial failures.
- `sid`, `pdb` and `type` are omitted when empty. `sid`/`pdb` stay empty for MariaDB.
- `duration` is a `time.Duration` serialized as an integer number of nanoseconds.
- Column names are lower-cased and kept as-is – hence keys like `@@version`.
- Values are not reinterpreted: text stays text, `NULL` becomes `null`, `[]byte` becomes a string, `time.Time` becomes an RFC3339Nano string.

## License

Distributed under the MIT License. See `LICENSE` file for more information.

## Contact

it@M - opensource@muenchen.de

Project Link: [mcmp-eai-db-mariadb](https://github.com/it-at-m/mcmp/tree/main/mcmp-eai-db-mariadb)

<p align="right">(<a href="#top">back to top</a>)</p>
```