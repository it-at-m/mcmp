package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/app"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/mcmp"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/config"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/datasource"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
	commonrunner "github.com/it-at-m/mcmp/mcmp-eai-common/pkg/runner"
	base "github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/processor"
	"github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/runner"
	"github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/source"
	"github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/spec"
	go_ora "github.com/sijms/go-ora/v2"
)

const appName = "mcmp-eai-db-oracle"

const defaultPort = 1521

// dbSpec is a package-level value because nothing in Oracle's DSN is
// configurable per run. The TLS mode that forces newDBSpec() in the
// postgres/mysql/mariadb/mssql adapters does not exist here.
var dbSpec = spec.Spec{
	Name:        "oracle",
	DriverName:  "oracle",
	DefaultPort: defaultPort,
	BuildDSN: func(creds spec.Credentials, server base.Server) string {
		// PDB connection addressed by its service name.
		return go_ora.BuildUrl(server.FQDN, creds.Port, server.PDB, creds.User, creds.Password, nil)
	},
	Queries:        oracleQueries,
	ResolveServers: resolveOraclePDBs,
}

// resolveOraclePDBs resolves every discovery entry (host + SID) into one
// connection target per queryable PDB. A single failing container does not
// abort the other containers; its error is joined and logged instead.
func resolveOraclePDBs(
	ctx context.Context,
	logger logging.Logger,
	creds spec.Credentials,
	servers []mcmp.DatabaseServer,
) ([]base.Server, error) {
	var (
		out      []base.Server
		errs     error
		seenPDBs = make(map[string]struct{})
	)

	for i := range servers {
		srv := servers[i]
		targets, warn, err := resolveContainer(ctx, creds, srv, seenPDBs)
		if err != nil {
			errs = errors.Join(errs, fmt.Errorf(
				"container %s (SID %s): %w", srv.FQDN, srv.SID, err))
			continue
		}
		if warn != "" {
			logger.Warn("Oracle container partially skipped",
				logging.KeyHostname, srv.FQDN, "warning", warn)
		}
		out = append(out, targets...)
	}

	if len(out) == 0 {
		if errs != nil {
			return nil, errs
		}
		return nil, fmt.Errorf("no queryable PDBs were resolved")
	}
	if errs != nil {
		logger.Warn("some Oracle containers could not be resolved",
			logging.KeyError, errs)
	}
	return out, nil
}

// openDB is a seam for the unit tests: resolveContainer opens the container
// connection itself, so without it the whole Oracle resolver is untestable.
var openDB = sql.Open

// resolveContainer follows the DB team's discovery flow for one container:
// list PDBs, keep only queryable ones, detect RAC and collect the cluster
// topology for RAC databases.
func resolveContainer(
	ctx context.Context,
	creds spec.Credentials,
	srv mcmp.DatabaseServer,
	seenPDBs map[string]struct{},
) ([]base.Server, string, error) {
	dsn := go_ora.BuildUrl(srv.FQDN, creds.Port, srv.SID, creds.User, creds.Password,
		map[string]string{"SID": "true"})

	db, err := openDB("oracle", dsn)
	if err != nil {
		return nil, "", fmt.Errorf("open: %w", err)
	}
	defer db.Close()

	if err := db.PingContext(ctx); err != nil {
		return nil, "", fmt.Errorf("connect: %w", err)
	}

	pdbRows, err := base.QueryRows(ctx, db, sqlPDBList)
	if err != nil {
		return nil, "", fmt.Errorf("list PDBs: %w", err)
	}

	var (
		targets []base.Server
		warns   []string
	)
	for _, row := range pdbRows {
		name, warn, ok := pdbTarget(row, seenPDBs)
		if warn != "" {
			warns = append(warns, warn)
		}
		if !ok {
			continue
		}
		targets = append(targets, base.Server{FQDN: srv.FQDN, SID: srv.SID, PDB: name})
	}

	cluster, err := resolveClusterInfo(ctx, db)
	if err != nil {
		// Cluster topology is supplementary: a failure here must not discard the
		// PDB results that are already resolved. The skipped-PDB warnings are
		// appended instead of replaced, otherwise they would be lost.
		warns = append(warns, fmt.Sprintf("cluster info unavailable: %v", err))
		return targets, strings.Join(warns, "; "), nil
	}
	for i := range targets {
		targets[i].Cluster = cluster
	}

	return targets, strings.Join(warns, "; "), nil
}

// pdbTarget decides whether one row of v$pdbs becomes a query target.
//
// The three filter rules are the part of the Oracle flow most likely to be
// adjusted, so they live in a pure function without database access:
//
//   - a row without a name is ignored,
//   - open_mode must be READ WRITE (compared case-insensitively),
//   - restricted must not be YES (compared case-insensitively),
//   - a GUID already reported by another cluster node is skipped, because the
//     GUID is identical for a PDB across all nodes of a RAC cluster.
//
// accept reports whether the caller should add the PDB. warn is non-empty only
// for a rejection worth logging; a nameless row and a duplicate GUID are skipped
// silently. seen is updated in place for accepted rows that carry a GUID.
func pdbTarget(row map[string]any, seen map[string]struct{}) (name, warn string, accept bool) {
	name, _ = row["name"].(string)
	guid, _ := row["guid"].(string)
	openMode, _ := row["open_mode"].(string)
	restricted, _ := row["restricted"].(string)

	if name == "" {
		return "", "", false
	}
	if !strings.EqualFold(openMode, "READ WRITE") {
		return name, fmt.Sprintf("skipping PDB %s: open_mode=%s", name, openMode), false
	}
	if strings.EqualFold(restricted, "YES") {
		return name, fmt.Sprintf("skipping PDB %s: restricted=%s", name, restricted), false
	}
	if guid != "" {
		if _, dup := seen[guid]; dup {
			return name, "", false
		}
		seen[guid] = struct{}{}
	}
	return name, "", true
}

// resolveClusterInfo detects a RAC database and, if applicable, collects the
// instance and database identifiers that identify the cluster.
func resolveClusterInfo(ctx context.Context, db *sql.DB) ([]base.QueryResult, error) {
	rows, err := db.QueryContext(ctx, sqlDatabaseType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	isRAC := false
	for rows.Next() {
		var dbType string
		if err := rows.Scan(&dbType); err != nil {
			return nil, err
		}
		if strings.EqualFold(dbType, "RAC") {
			isRAC = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]base.QueryResult, 0, 2)
	if isRAC {
		instances, err := base.QueryRows(ctx, db, sqlClusterInstances)
		if err != nil {
			return nil, fmt.Errorf("gv$instance: %w", err)
		}
		out = append(out, base.QueryResult{QueryName: "cluster_instances", Rows: instances})
	}

	databaseInfo, err := base.QueryRows(ctx, db, sqlDatabaseInfo)
	if err != nil {
		return nil, fmt.Errorf("gv$database: %w", err)
	}
	out = append(out, base.QueryResult{QueryName: "database_info", Rows: databaseInfo})

	return out, nil
}

type Config struct {
	GENERAL   commonrunner.GeneralConfig
	LOGGING   logging.LogConfig
	PROCESSOR spec.Config
	MCMP      []mcmp.Config
}

func (c *Config) General() commonrunner.GeneralConfig { return c.GENERAL }
func (c *Config) LoggingConfig() logging.LogConfig    { return c.LOGGING }
func (c *Config) MCMPConfigs() []mcmp.Config          { return c.MCMP }
func (c *Config) ProcessorConfig() spec.Config        { return c.PROCESSOR }

func (c *Config) Validate() error {
	// Oracle needs no adapter-specific settings, so the shared spec.Config is
	// validated directly. The adapters with TLS wrap this call in their own
	// ProcessorConfig.Validate.
	if err := c.PROCESSOR.Validate(defaultPort); err != nil {
		return fmt.Errorf("PROCESSOR: %w", err)
	}
	activeMCMP := 0
	for i := range c.MCMP {
		if !c.MCMP[i].IsEnabled() {
			continue
		}
		activeMCMP++
		if err := c.MCMP[i].Validate(); err != nil {
			return fmt.Errorf("MCMP[%d]: %w", i, err)
		}
	}
	if activeMCMP == 0 {
		return fmt.Errorf("at least one active MCMP configuration is required")
	}
	return nil
}

// loadConfig is a seam for the unit tests: reading the TOML file touches the
// filesystem and the environment and must not run inside a test.
var loadConfig = config.LoadConfig[Config]

func main() { app.Main(run) }

func run(ctx context.Context) error {
	cfg, err := loadConfig(appName)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}
	return runner.Run(ctx, appName, cfg, newSource)
}

func newSource(
	cfg spec.Config,
	discovery *mcmp.Client,
	general commonrunner.GeneralConfig,
	targets []datasource.SendTarget,
	logger logging.Logger,
) (app.DataSource[*base.Export], error) {
	proc, err := spec.NewProcessor(dbSpec, cfg, discovery, logger)
	if err != nil {
		return nil, err
	}
	return source.NewDatabaseSource(dbSpec.Name, general.ExportDir, proc.FetchDatabaseMetrics, targets, logger), nil
}
