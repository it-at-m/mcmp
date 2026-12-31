<div id="top"></div>

## About The Project

**mcmp-eai-db-oracle** is an Enterprise Application Integration (EAI) service for the Munich Cloud Management Platform (MCMP). It discovers Oracle containers from the MCMP discovery backend, expands every container into its queryable PDBs and collects Oracle-specific metrics (sizes, options, connections, users, tablespaces and backups), which are reported back to one or more MCMP backend instances.

The service is an adapter on top of [`mcmp-eai-db-base`](../mcmp-eai-db-base/README.md): all database-agnostic logic (worker pool, parallel query execution, error aggregation, export model, MCMP delivery) lives in the base module. This module contributes a `spec.Spec` **and** the only server-resolution hook in the family – because Oracle discovery delivers containers (host + SID), not connectable targets.

### Key Features

- **Two-phase discovery**: The discovery backend returns containers (`FQDN` + `SID`). `Spec.ResolveServers` connects to each container and turns it into one target per open PDB (`FQDN` + `SID` + `PDB`), which is the unit that is actually queried.
- **PDB filtering**: Only PDBs with `open_mode = READ WRITE` and `restricted = NO` are queried; skipped PDBs are logged as a warning instead of failing the container.
- **Cluster-wide deduplication**: PDBs are deduplicated by `GUID`, which is identical for a PDB across all RAC nodes – a PDB reported by several discovery entries is queried only once.
- **RAC topology**: For `database_type = RAC` databases the instance and database identifiers are collected from `gv$instance` / `gv$database` and merged into every PDB result of that container.
- **Resilient resolution**: A failing container does not abort the others. Errors are joined and logged; the run only fails if no PDB could be resolved at all.
- **Oracle metrics discovery**: Ten named queries per PDB (`v$`/`gv$` dynamic performance views, `dba_*` dictionary views and the RMAN backup catalog).
- **Multi-MCMP support**: Export data is sent concurrently to multiple MCMP backends via OAuth2; exactly one backend acts as the discovery backend.
- **Standardized export**: `source.NewDatabaseSource` writes a local JSON file (`export_db_oracle.json`) per run and delivers the same payload to all `ApiEndpoint`s.
- **Graceful shutdown**: `app.Main` handles OS signals (`SIGINT`, `SIGTERM`) and cancels the run context; the shared runner closes rotating log files on exit.

### Data Analysis Flow

1. **Configuration loading**: `run` reads the TOML configuration via `config.LoadConfig[Config](appName)`.
2. **Validation**: `runner.Run` validates `GENERAL`, `LOGGING`, `[PROCESSOR]` (via `spec.Config.Validate(defaultPort)`) and every active `[[MCMP]]` block before any side effect occurs. This adapter has no `ProcessorConfig` wrapper – Oracle needs no TLS settings, so the shared `spec.Config` is used directly.
3. **Server discovery**: The processor calls `DatabaseServerEndpoint` on the discovery backend and receives the list of Oracle containers (`FQDN`, `SID`).
4. **Server resolution** (`resolveOraclePDBs`): For every container
   1. connect **by SID** (`go_ora.BuildUrl(host, port, sid, ..., {"SID": "true"})`),
   2. list the PDBs from `v$pdbs` (`con_id > 2`, so `CDB$ROOT` and `PDB$SEED` are excluded),
   3. drop PDBs that are not `READ WRITE` or that are `restricted`, and drop PDBs whose `GUID` was already seen,
   4. detect RAC via `v$instance.database_type`; if RAC, collect `cluster_instances` from `gv$instance`,
   5. always collect `database_info` from `gv$database`.
5. **Concurrent analysis**: `WorkerCount` goroutines connect to each PDB **by service name** (`go_ora.BuildUrl(host, port, pdb, ...)`, default port `1521`), ping it and execute the queries of `oracleQueries`:

   | Query name | Source | Returns |
   | --- | --- | --- |
   | `size_db` | `dba_data_files` + `dba_temp_files` | `db_size_b` – total allocated bytes. |
   | `size_sga` | `gv$sga` | `sga_b` – SGA size summed over all instances. |
   | `size_pga` | `gv$pgastat` | `pga_b` – `maximum PGA allocated`. |
   | `options_db` | `dba_registry` | `comp_name` of installed `ORDIM`, `SDO`, `CONTEXT`, `JAVAVM`, `RAC` (status ≠ `OPTION OFF`). |
   | `connections_max` | `gv$parameter` | `max_conn` – sum of `processes`. |
   | `connections_active` | `gv$session` | `inst_id`, `sid`, `serial#`, `username`, `machine`, `status`, `last_call_et`; background sessions and `C##MCMP` are excluded. |
   | `instances` | `v$instance` + `v$nls_parameters` | `pdb_name`, `host_name` (for RAC the literal `RAC`), `characterset`, `startup_time`, `database_type`. |
   | `users` | `dba_users` + `dba_segments` | `user_name`, `profile` (`Application` / `End User` / `General`), `account_status`, `last_login`, `tablespaces`; non-common users with an `LHM_APP` profile only. |
   | `tablespaces` | `dba_tablespaces`, `dba_data_files`, `dba_temp_files`, `dba_segments` | `tablespace_name`, `tablespace_type`, `data_used_in_b`, `data_max_in_b`. |
   | `backups` | `v$backup_set_details` + `v$backup_piece` | `start_time`, `backup_type` (`FULL`/`ARCH`), `tag`, `keep_until`, `db_size_mb`, `bu_size_mb`, `duration_min`; only keep-until protected backups with tag `RP_%` from the last four days. |

6. **Aggregation & statistics**: The per-PDB cluster results are appended to `data` after the regular queries. Failed PDBs are logged and counted. If **all** targets fail, the run fails with `ErrAllServersFailed`; on partial failure the export `status` is set to `ERROR`. Results are sorted by `FQDN`/`PDB` and statistics (count, fastest/slowest server, top 10) are logged.
7. **Persistence & transmission**: The JSON export is written to `export_db_oracle.json` (optionally under `GENERAL.ExportDir`) and POSTed to every configured `ApiEndpoint`.

## Documentation

### Requirements

- [Go](https://go.dev/) >= 1.27
- Network connectivity to the Oracle listeners (default port: 1521)
- Network connectivity to Keycloak / OAuth2 servers and the MCMP API endpoints
- An Oracle monitoring user that can log on to the container **and** to every PDB, with read access to
  - container resolution: `v$pdbs`, `v$instance`, `gv$database`, `gv$instance`,
  - performance/metrics: `gv$sga`, `gv$pgastat`, `gv$parameter`, `gv$session`, `v$nls_parameters`,
  - dictionary: `dba_data_files`, `dba_temp_files`, `dba_tablespaces`, `dba_segments`, `dba_users`, `dba_registry`,
  - RMAN catalog: `v$backup_set_details`, `v$backup_piece`.

  The queries assume a **common user** (e.g. `C##MCMP`) that is reachable from both the CDB and the PDBs. The literal `C##MCMP` is hard-coded as an exclusion in `connections_active`.

### Installation

#### 1. Clone the repository
```bash
git clone https://github.com/it-at-m/mcmp.git
cd mcmp/mcmp-eai-db-oracle
```

#### 2. Install dependencies
```bash
go mod tidy
```

#### 3. Build the application
```bash
go build -o mcmp-eai-db-oracle .
```

### Configuration

#### 1. Create the configuration file
```bash
cp mcmp-eai-db-oracle.toml.example mcmp-eai-db-oracle.toml
```

#### 2. Edit the configuration

- **[GENERAL]**
  - `TimeoutSeconds` (required, `> 0`): maximum duration of the whole run. Note that container resolution happens **before** the workers start, so the budget must cover both phases.
  - `MaxWorkers` (optional, default `8`): max. concurrent sources.
  - `LockEnabled` (optional, default `true`): prevents concurrent runs of the same EAI.
  - `ExportDir` (optional): directory for the exported JSON file.
- **[LOGGING]**: `Level`, `Output`, `Format`, `Filename` and the rotation settings (`MaxSize`, `MaxBackups`, `MaxAge`, `Compress`).
- **[[MCMP]]**: one block per MCMP backend.
  - `OAuthUrl`, `OAuthRealm`, `OAuthClientId`, `OAuthClientSecret`: OAuth2 / Keycloak credentials.
  - `ApiEndpoint`: target for the exported metrics (e.g. `/clients/eai-backend-service/db/oracle/import`).
  - `DiscoveryBackend`: boolean. **Exactly one** active backend must set this to `true`.
  - `DatabaseServerEndpoint`: endpoint on the discovery backend returning the container list (e.g. `/clients/eai-backend-service/db/oracle/servers`). Only meaningful on the discovery backend.
- **[PROCESSOR]**
  - `WorkerCount`: number of parallel database workers (`<= 0` falls back to `5`).
  - `QueryConcurrency`: max. concurrent queries per server (`0` = unlimited).
  - `User` / `Password` (required): credentials used for the container **and** the PDB connections.
  - `Port` (optional, default `1521`): listener port of the containers.

    The credentials live **flat** in `[PROCESSOR]`, not in a sub-table: `spec.Config`
    embeds `spec.Credentials` with `mapstructure:",squash"`, so `[PROCESSOR.Oracle]`
    would be ignored. There is deliberately **no** `SSLMode` here – `go-ora` encrypts
    through `go_ora.BuildUrl` options, which this adapter does not expose.

#### 3. Example configuration

```toml
[GENERAL]
TimeoutSeconds = 600
# MaxWorkers   = 8
# LockEnabled  = true
# ExportDir    = "/var/lib/mcmp-eai-db-oracle"

[LOGGING]
Level      = "INFO"
Output     = "file"
Format     = "plain"
Filename   = "/var/log/mcmp-eai-db-oracle.log"
MaxSize    = 10
MaxBackups = 7
MaxAge     = 30
Compress   = true

# Discovery backend: DatabaseServerEndpoint provides the list of Oracle containers.
[[MCMP]]
Enabled                = true
OAuthUrl               = 'http://kubernetes.docker.internal:8100/auth'
OAuthRealm             = 'local_realm'
OAuthClientId          = 'local'
OAuthClientSecret      = 'client_secret'
ApiEndpoint            = 'http://mcmp1.example.org/clients/eai-backend-service/db/oracle/import'
DiscoveryBackend       = true
DatabaseServerEndpoint = 'http://mcmp1.example.org/clients/eai-backend-service/db/oracle/servers'

# Additional delivery target (no discovery).
[[MCMP]]
Enabled           = true
OAuthUrl          = 'http://kubernetes.docker.internal:8100/auth'
OAuthRealm        = 'local_realm'
OAuthClientId     = 'local'
OAuthClientSecret = 'client_secret'
ApiEndpoint       = 'https://mcmp2.example.org/clients/eai-backend-service/db/oracle/import'
DiscoveryBackend  = false

# Credentials must be flat – NOT [PROCESSOR.Oracle].
[PROCESSOR]
WorkerCount      = 10
QueryConcurrency = 5
User             = '<USERNAME>'
Password         = '<PASSWORD>'
Port             = 1521
```

### Execution

```bash
./mcmp-eai-db-oracle
```

The exit code is `0` on success and non-zero on configuration or processing errors. Logs are written to the configured destination; the JSON export ends up in `ExportDir` (or the working directory).

## Architecture

```
mcmp-eai-db-oracle/
├── main.go                        # spec.Spec, PDB resolution (ResolveServers), Config, runner.Run wiring
├── queries.go                     # Oracle queries (oracleQueries) + resolution queries
├── mcmp-eai-db-oracle.toml.example
├── go.mod
└── README.md
```

### Key Components

- **`dbSpec` (`spec.Spec`)**: `Name = "oracle"`, `DriverName = "oracle"`, `DefaultPort = 1521`, `BuildDSN` via `go_ora.BuildUrl` and the `Queries` of `oracleQueries`. `ResolveServers: resolveOraclePDBs` is the only non-nil hook in the database family.
- **`resolveOraclePDBs`**: iterates all containers, joins per-container errors with `errors.Join`, logs partial warnings and returns the flattened target list.
- **`resolveContainer`**: opens the container connection by SID, reads `v$pdbs`, filters, deduplicates and attaches the cluster results.
- **`resolveClusterInfo`**: detects RAC and collects `cluster_instances` / `database_info` via `processor.QueryRows`.
- **`Config`**: implements `runner.AppConfig[spec.Config]` (`General`, `LoggingConfig`, `MCMPConfigs`, `ProcessorConfig`, `Validate`).
- **`newSource`**: builds the `*processor.Processor` with `spec.NewProcessor` and wraps it into a data source with `source.NewDatabaseSource`.
- **`mcmp-eai-db-base`**: provides the generic pipeline (`processor`), the adapter abstraction (`spec`), the export source (`source`) and the shared runner (`runner`).

The driver (`github.com/sijms/go-ora/v2`) is imported **named** (`go_ora`), because `go_ora.BuildUrl` is used for DSN construction – the import registers the `oracle` driver via `init()` at the same time.

### Connection details

- **Two DSNs, two purposes.** Container connections use `{"SID": "true"}` and therefore address the instance; PDB connections pass the PDB name as the service name.
- **The unit of the report is the PDB.** Every entry in `databases[]` carries `fqdn`, `sid` (container) and `pdb`. A container with three open PDBs produces three entries.
- **Cluster results are repeated.** `cluster_instances` and `database_info` are container-wide, but they are attached to every PDB target of that container – they appear once per PDB entry, not once per container.
- **`-- hidden` is only a comment.** Columns marked with `-- hidden` in `queries.go` (e.g. `database_type` in `instances`, `inst_id`/`sid`/`serial#` in `connections_active`) are still selected and therefore still appear in the export. The marker is documentation for maintainers, not a filter.

## Data Model

### Export JSON

File name: `export_db_oracle.json`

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
      "fqdn": "dbora01.example.com",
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
              "host_name": "RAC",
              "characterset": "AL32UTF8",
              "startup_time": "2026-11-02 08:14:11",
              "database_type": "RAC"
            }
          ]
        },
        {
          "queryName": "tablespaces",
          "duration": 340000000,
          "rows": [
            {
              "tablespace_name": "USERS",
              "tablespace_type": "Persistent Data",
              "data_used_in_b": 524288000,
              "data_max_in_b": 10737418240
            }
          ]
        },
        {
          "queryName": "cluster_instances",
          "duration": 0,
          "rows": [
            {
              "instance_number": 1,
              "instance_name": "ORCL1",
              "host_name": "dbora01.example.com"
            }
          ]
        },
        {
          "queryName": "database_info",
          "duration": 0,
          "rows": [
            {
              "inst_id": 1,
              "dbid": 1234567890,
              "name": "ORCL"
            }
          ]
        }
      ]
    }
  ]
}
```

- `metadata` is produced by the shared framework (`app.EaiMetadata`) and injected afterwards; `status` is set to `ERROR` on partial failures.
- `sid` and `pdb` are populated for every Oracle entry and omitted only when empty.
- `duration` is a `time.Duration` serialized as an integer number of nanoseconds. The cluster entries show `duration: 0`, because they are collected during resolution rather than by the worker.
- Column names are lower-cased; Oracle returns unquoted identifiers in upper case, so `USERNAME` becomes `username`. Quoted mixed-case aliases are preserved as-is.
- Values are not reinterpreted: text stays text, `NULL` becomes `null`, `[]byte` becomes a string, `time.Time` becomes an RFC3339Nano string. `NUMBER` values may arrive as `int64`, `float64` or string depending on the driver's type mapping.

## License

Distributed under the MIT License. See `LICENSE` file for more information.

## Contact

it@M - opensource@muenchen.de

Project Link: [mcmp-eai-db-oracle](https://github.com/it-at-m/mcmp/tree/main/mcmp-eai-db-oracle)

<p align="right">(<a href="#top">back to top</a>)</p>
```