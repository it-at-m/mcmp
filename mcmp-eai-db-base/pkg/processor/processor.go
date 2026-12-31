package processor

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/app"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
	"golang.org/x/sync/errgroup"
)

var (
	ErrNilProvider      = errors.New("server provider must not be nil")
	ErrNoDialect        = errors.New("dialect is required")
	ErrAllServersFailed = errors.New("all servers failed processing")
)

type (
	Server struct {
		FQDN string
		SID  string // Oracle container SID
		PDB  string // Oracle PDB (service name)

		// Cluster carries optional cluster-wide query results discovered
		// during server resolution (e.g. Oracle RAC instance topology).
		// They are merged into the per-database results, reported once per
		// PDB target.
		Cluster []QueryResult
	}

	ServerProvider interface {
		GetServers(ctx context.Context) ([]Server, error)
	}

	ServerProviderFunc func(ctx context.Context) ([]Server, error)

	Dialect interface {
		// Name is the logical database type, e.g. "mariadb" or "postgres".
		Name() string
		// DriverName is the registered database/sql driver name.
		DriverName() string
		DSN(server Server) string
		Queries() []NamedQuery
	}

	NamedQuery struct {
		Name string
		SQL  string
	}

	Config struct {
		WorkerCount      int `mapstructure:"WorkerCount"`
		QueryConcurrency int `mapstructure:"QueryConcurrency"`
	}

	Processor struct {
		serverProvider ServerProvider
		dialect        Dialect
		logger         logging.Logger
		config         Config
	}

	serverResult struct {
		metrics DatabaseMetrics
		err     error
	}

	Export struct {
		app.EaiMetadata `json:"metadata"`
		Databases       []DatabaseMetrics `json:"databases"`
	}

	DatabaseMetrics struct {
		FQDN      string        `json:"fqdn"`
		SID       string        `json:"sid,omitempty"`
		PDB       string        `json:"pdb,omitempty"`
		Type      string        `json:"type,omitempty"`
		StartTime time.Time     `json:"startTime"`
		EndTime   time.Time     `json:"endTime"`
		Duration  time.Duration `json:"duration"`
		Data      []QueryResult `json:"data"`
	}

	QueryResult struct {
		QueryName string           `json:"queryName"`
		Duration  time.Duration    `json:"duration"`
		Rows      []map[string]any `json:"rows"`
	}

	serverDuration struct {
		fqdn     string
		duration time.Duration
	}
)

func (f ServerProviderFunc) GetServers(ctx context.Context) ([]Server, error) { return f(ctx) }

func (e *Export) SetEaiMetadata(meta app.EaiMetadata) { e.EaiMetadata = meta }
func (e *Export) GetEaiMetadata() app.EaiMetadata     { return e.EaiMetadata }

func NewProcessor(provider ServerProvider, dialect Dialect, logger logging.Logger, config Config) (*Processor, error) {
	if provider == nil {
		return nil, ErrNilProvider
	}
	if dialect == nil {
		return nil, ErrNoDialect
	}
	if logger == nil {
		logger = logging.NewNoOpLogger()
	}
	if config.WorkerCount <= 0 {
		config.WorkerCount = 5
	}
	return &Processor{serverProvider: provider, dialect: dialect, logger: logger, config: config}, nil
}

func (p *Processor) FetchDatabaseMetrics(ctx context.Context) (*Export, error) {
	servers, err := p.serverProvider.GetServers(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get servers: %w", err)
	}

	jobs := make(chan Server, len(servers))
	results := make(chan serverResult, len(servers))
	var wg sync.WaitGroup

	for i := 0; i < min(p.config.WorkerCount, len(servers)); i++ {
		wg.Add(1)
		go p.worker(ctx, jobs, results, &wg)
	}
	for _, s := range servers {
		jobs <- s
	}
	close(jobs)

	go func() { wg.Wait(); close(results) }()

	export := &Export{Databases: make([]DatabaseMetrics, 0)}
	processed, failed := 0, 0
	for res := range results {
		if res.err != nil {
			cleanErr := strings.ReplaceAll(res.err.Error(), "\n", " ")
			cleanErr = strings.ReplaceAll(cleanErr, "\r", " ")
			cleanErr = strings.Join(strings.Fields(cleanErr), " ")
			p.logger.Error("Error processing database", "error", cleanErr)
			failed++
			continue
		}
		if res.metrics.FQDN != "" {
			export.Databases = append(export.Databases, res.metrics)
		}
		processed++
	}

	if failed > 0 && processed == 0 {
		return nil, fmt.Errorf("%w: %d databases", ErrAllServersFailed, failed)
	}
	if failed > 0 {
		export.Status = "ERROR"
	}

	// Stable output: the concurrent workers finish in arbitrary order.
	sort.Slice(export.Databases, func(i, j int) bool {
		if export.Databases[i].FQDN != export.Databases[j].FQDN {
			return export.Databases[i].FQDN < export.Databases[j].FQDN
		}
		return export.Databases[i].PDB < export.Databases[j].PDB
	})

	p.printStatistics(export.Databases)

	return export, nil
}

func (p *Processor) worker(ctx context.Context, jobs <-chan Server, results chan<- serverResult, wg *sync.WaitGroup) {
	defer wg.Done()
	for server := range jobs {
		if ctx.Err() != nil {
			results <- serverResult{err: ctx.Err()}
			continue
		}
		m, err := p.processDatabase(ctx, server)
		results <- serverResult{metrics: m, err: err}
	}
}

func (p *Processor) processDatabase(ctx context.Context, server Server) (DatabaseMetrics, error) {
	db, err := sql.Open(p.dialect.DriverName(), p.dialect.DSN(server))
	if err != nil {
		return DatabaseMetrics{}, fmt.Errorf("failed to open connection to %s: %w", server.FQDN, err)
	}
	defer db.Close()

	// Fail fast instead of discovering connection problems on the first query.
	if err := db.PingContext(ctx); err != nil {
		return DatabaseMetrics{}, fmt.Errorf("failed to connect to %s: %w", server.FQDN, err)
	}

	// Fetch the queries only once; each call may allocate a fresh slice.
	queries := p.dialect.Queries()

	startTime := time.Now()
	metrics := DatabaseMetrics{
		FQDN:      server.FQDN,
		SID:       server.SID,
		PDB:       server.PDB,
		Type:      p.dialect.Name(),
		StartTime: startTime,
		Data:      make([]QueryResult, len(queries)),
	}

	// WithContext cancels the remaining queries as soon as one of them fails.
	g, gCtx := errgroup.WithContext(ctx)
	if p.config.QueryConcurrency > 0 {
		g.SetLimit(p.config.QueryConcurrency)
	}

	for i := range queries {
		q := queries[i]

		g.Go(func() error {
			queryStart := time.Now()
			rows, err := queryRows(gCtx, db, q.SQL)
			if err != nil {
				return fmt.Errorf("query %s failed for %s: %s", q.Name, server.FQDN, sanitizeError(err))
			}
			metrics.Data[i] = QueryResult{
				QueryName: q.Name,
				Rows:      rows,
				Duration:  time.Since(queryStart),
			}
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		return DatabaseMetrics{}, err
	}
	// Cluster-wide results discovered during resolution (e.g. Oracle RAC
	// instances) are appended after the per-database queries.
	metrics.Data = append(metrics.Data, server.Cluster...)
	metrics.EndTime = time.Now()
	metrics.Duration = metrics.EndTime.Sub(startTime)
	return metrics, nil
}

// QueryRows executes query against db and returns the rows as JSON friendly
// maps, mirroring the per-database query path. It is used by server resolution
// hooks (e.g. Oracle) that run detection queries on the container connection.
func QueryRows(ctx context.Context, db *sql.DB, query string) ([]map[string]any, error) {
	return queryRows(ctx, db, query)
}

func queryRows(ctx context.Context, db *sql.DB, query string) ([]map[string]any, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("failed to read column names: %w", err)
	}

	var result []map[string]any
	for rows.Next() {
		values := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range values {
			ptrs[i] = &values[i]
		}
		// Dropping the row silently would corrupt the report without any trace.
		if err := rows.Scan(ptrs...); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}

		m := make(map[string]any, len(cols))
		for i, name := range cols {
			m[strings.ToLower(name)] = convertValue(values[i])
		}
		result = append(result, m)
	}
	return result, rows.Err()
}

// convertValue maps a raw driver value to a JSON friendly Go value.
// Values are deliberately not reinterpreted: a column that the database
// reports as text stays text, even if its content looks numeric.
func convertValue(v any) any {
	switch t := v.(type) {
	case nil:
		return nil
	case []byte:
		return string(t)
	case time.Time:
		return t.Format(time.RFC3339Nano)
	default:
		return v
	}
}

// sanitizeError collapses an error into a single log line without
// changing its meaning.
func sanitizeError(err error) string {
	if err == nil {
		return ""
	}
	return strings.Join(strings.Fields(strings.ReplaceAll(err.Error(), "\r", " ")), " ")
}

func (p *Processor) printStatistics(databases []DatabaseMetrics) {
	if len(databases) == 0 {
		p.logger.Info("=== DATABASE STATISTICS ===")
		p.logger.Info("No databases processed")
		return
	}

	allServers := make([]serverDuration, 0, len(databases))
	for _, db := range databases {
		name := db.FQDN
		if db.PDB != "" {
			name = db.FQDN + " (PDB: " + db.PDB + ")"
		}
		allServers = append(allServers, serverDuration{fqdn: name, duration: db.Duration})
	}

	sort.Slice(allServers, func(i, j int) bool {
		return allServers[i].duration > allServers[j].duration
	})

	fastest := allServers[len(allServers)-1]
	slowest := allServers[0]

	p.logger.Info("=== DATABASE QUERY STATISTICS ===")
	p.logger.Info("Total databases processed", "count", len(allServers))
	p.logger.Info("Fastest database time", "duration", fastest.duration, "database", fastest.fqdn)
	p.logger.Info("Slowest database time", "duration", slowest.duration, "database", slowest.fqdn)

	limit := min(len(allServers), 10)
	p.logger.Info("Slowest databases", "count", limit)
	for i, server := range allServers[:limit] {
		p.logger.Info("Slow database entry", "rank", i+1, "database", server.fqdn, "duration", server.duration)
	}
	p.logger.Info("=== END STATISTICS ===")
}
