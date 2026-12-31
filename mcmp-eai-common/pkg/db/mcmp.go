package db

import (
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/url"
	"os"
	"strings"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

const (
	defaultSlowQueryThreshold = 1000 * time.Millisecond
	defaultMaxRetries         = 3
	defaultInitialBackoff     = 100 * time.Millisecond
	defaultMaxBackoff         = 5 * time.Second
	defaultBaseDelay          = 100 * time.Millisecond
)

var berlinLocation *time.Location

// RetryConfig defines the retry behavior for transient database errors
type RetryConfig struct {
	MaxRetries     int
	InitialBackoff time.Duration
	MaxBackoff     time.Duration
}

// Client represents a database client for MCMP operations
type Client struct {
	db          *gorm.DB
	retryConfig RetryConfig
	passphrase  string
}

func init() {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		panic(fmt.Sprintf("failed to load time location Europe/Berlin: %v", err))
	}
	berlinLocation = loc
}

// New creates a new MCMP client with database connection
// Parameters:
//   - username: database username
//   - password: database password
//   - dsn: data source name for database connection
//   - passphrase: encryption key for PGP operations
//   - debug: enable debug logging
//   - logWriter: io.Writer for database logs (optional, uses os.Stderr if nil and debug is true)
func New(username, password, dsn, passphrase string, debug bool, logWriter io.Writer) (*Client, error) {
	if strings.TrimSpace(username) == "" {
		return nil, errors.New("username cannot be empty")
	}
	if strings.TrimSpace(dsn) == "" {
		return nil, errors.New("dsn cannot be empty")
	}
	escapedUsername := url.QueryEscape(username)
	gormLogLevel := logger.Warn
	if debug {
		gormLogLevel = logger.Info
	}

	// Use provided logWriter or disable GORM logging if not needed
	var gormLogger logger.Interface
	if debug && logWriter != nil {
		gormLogger = logger.New(
			log.New(logWriter, "[GORM] ", log.LstdFlags),
			logger.Config{
				SlowThreshold:             defaultSlowQueryThreshold,
				LogLevel:                  gormLogLevel,
				IgnoreRecordNotFoundError: true,
				Colorful:                  false, // Disable colors for structured logging
			},
		)
	} else if debug {
		// Fallback to stderr if no writer provided but debug is enabled
		gormLogger = logger.New(
			log.New(os.Stderr, "[GORM] ", log.LstdFlags),
			logger.Config{
				SlowThreshold:             defaultSlowQueryThreshold,
				LogLevel:                  gormLogLevel,
				IgnoreRecordNotFoundError: true,
				Colorful:                  false,
			},
		)
	} else {
		// Disable GORM logging completely if debug is off
		gormLogger = logger.New(
			log.New(io.Discard, "", 0),
			logger.Config{
				LogLevel: logger.Silent,
			},
		)
	}
	DSN := fmt.Sprintf("%s user=%s password=%s", dsn, escapedUsername, password)
	database, err := gorm.Open(postgres.Open(DSN), &gorm.Config{
		Logger:      gormLogger,
		PrepareStmt: false,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to open Postgres connection: %w", err)
	}

	sqlDB, err := database.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get SQL DB instance: %w", err)
	}
	if err := sqlDB.Ping(); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}
	return &Client{
		db:         database,
		passphrase: passphrase,
		retryConfig: RetryConfig{
			MaxRetries:     defaultMaxRetries,
			InitialBackoff: defaultInitialBackoff,
			MaxBackoff:     defaultMaxBackoff,
		},
	}, nil
}

// isTransientError checks if an error is a transient database error that should be retried
func isTransientError(err error) bool {
	if err == nil {
		return false
	}

	errorMsg := strings.ToLower(err.Error())

	// Transiente PostgreSQL-Fehler
	transientErrors := []string{
		"connection refused",
		"connection reset",
		"broken pipe",
		"timeout",
		"too many connections",
		"deadlock detected",
		"could not serialize access",
		"terminating connection due to administrator command",
		"the database system is starting up",
		"the database system is shutting down",
		"cannot execute",
		"server closed the connection unexpectedly",
		"no connection to the server",
		"could not receive data from server",
	}

	for _, transientErr := range transientErrors {
		if strings.Contains(errorMsg, transientErr) {
			return true
		}
	}

	return false
}

// retryOperation executes a database operation with exponential backoff retry logic
func (c *Client) retryOperation(operation func() error) error {
	var lastErr error
	backoff := c.retryConfig.InitialBackoff

	for attempt := 0; attempt <= c.retryConfig.MaxRetries; attempt++ {
		err := operation()
		if err == nil {
			return nil
		}

		lastErr = err

		// Kein Retry bei nicht-transienten Fehlern
		if !isTransientError(err) {
			return err
		}

		// Letzter Versuch - kein weiteres Warten
		if attempt == c.retryConfig.MaxRetries {
			break
		}

		// Exponentielles Backoff wird von der aufrufenden Anwendung geloggt
		time.Sleep(backoff)

		// Backoff verdoppeln, aber MaxBackoff nicht überschreiten
		backoff *= 2
		if backoff > c.retryConfig.MaxBackoff {
			backoff = c.retryConfig.MaxBackoff
		}
	}

	return fmt.Errorf("operation failed after %d retries: %w", c.retryConfig.MaxRetries, lastErr)
}

// FindJobByID retrieves a Job record from the database by its ID.
// Returns a pointer to the Job record and an error if the operation fails.
// Automatically retries on transient database errors with exponential backoff.
func (c *Client) FindJobByID(id int64) (*Job, error) {
	var job Job
	err := c.retryOperation(func() error {
		err := c.db.
			Preload("Snow").
			Preload("Awx").
			Preload("User").
			Preload("Server").
			Preload("Appservice").
			Preload("Appservice.ChangeGroup").
			Preload("LbVirtualServer").
			Preload("LbVirtualServer.CIs").
			Preload("OntapVolume").
			Preload("OntapQtree").
			Preload("StoragegridBucket").
			Preload("KubernetesNamespace").
			Preload("Repository").
			Preload("KubernetesCluster").
			Preload("JobCis").
			Where("id = ?", id).First(&job).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return err // Kein Retry für RecordNotFound
		}
		return err
	})

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("job with ID %d not found", id)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to load job entry with ID %d: %w", id, err)
	}
	return &job, nil
}

// Close closes the underlying database connection and releases any resources held by the client. Returns an error if any occurs.
func (c *Client) Close() error {
	sqlDB, err := c.db.DB()
	if err != nil {
		return fmt.Errorf("failed to get SQL DB instance: %w", err)
	}
	return sqlDB.Close()
}

// GetDB returns the underlying gorm.DB instance associated with the Client.
func (c *Client) GetDB() *gorm.DB {
	return c.db
}

// preloadJobAssociations returns a query which preloads all associations of a job.
// UpdateJob relies on it so a re-read record keeps its associations on the caller side.
func preloadJobAssociations(query *gorm.DB) *gorm.DB {
	return query.
		Preload("Snow").
		Preload("Awx").
		Preload("User").
		Preload("Server").
		Preload("Appservice").
		Preload("Appservice.ChangeGroup").
		Preload("LbVirtualServer").
		Preload("LbVirtualServer.CIs").
		Preload("OntapVolume").
		Preload("OntapQtree").
		Preload("StoragegridBucket").
		Preload("KubernetesNamespace").
		Preload("Repository").
		Preload("KubernetesCluster").
		Preload("JobCis")
}

// UpdateJob updates an existing job record. It implements a reload-and-merge strategy
// to handle concurrent updates from different processes safely.
func (c *Client) UpdateJob(job *Job) error {
	if job == nil {
		return errors.New("job cannot be nil")
	}

	return c.retryOperation(func() error {
		// 1. Reload the latest state including associations so they are not lost on
		//    the caller side.
		var freshJob Job
		if err := preloadJobAssociations(c.db).First(&freshJob, job.ID).Error; err != nil {
			return fmt.Errorf("failed to reload job %d: %w", job.ID, err)
		}

		// 2. Prepare the update timestamp.
		job.UpdatedAt = time.Now().In(berlinLocation)

		// 3. Perform the update using the job struct's values.
		// We use Model(&freshJob) to ensure GORM uses the latest known state (like Version)
		// but apply the values from our 'job' argument.
		// Omit ensures we don't touch complex associations that might be stale.
		err := c.db.Model(&freshJob).
			Omit("ID", "Snow", "Awx", "User", "Server", "Appservice",
				"LbVirtualServer", "OntapVolume", "OntapQtree", "StoragegridBucket",
				"KubernetesNamespace", "Repository", "KubernetesCluster",
				"AwxJobs", "JobCis", "CreatedAt").
			Updates(job).Error
		if err != nil {
			return err
		}

		// 4. Re-read the record including associations so the caller sees the updated
		//    column values without losing the associations.
		if reloadErr := preloadJobAssociations(c.db).First(&freshJob, job.ID).Error; reloadErr != nil {
			return fmt.Errorf("failed to reload job %d after update: %w", job.ID, reloadErr)
		}
		*job = freshJob
		return nil
	})
}

// FindJobIncidentByID retrieves a JobIncident record from the database by its ID.
// Returns a pointer to the JobIncident record and an error if the operation fails.
// Automatically retries on transient database errors with exponential backoff.
func (c *Client) FindJobIncidentByID(id int64) (*JobIncident, error) {
	var incident JobIncident
	err := c.retryOperation(func() error {
		err := c.db.Where("id = ?", id).First(&incident).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		return err
	})

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, fmt.Errorf("job incident with ID %d not found", id)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to load job incident entry with ID %d: %w", id, err)
	}
	return &incident, nil
}

// FindLatestAwxIncidentForJob returns the most recent incident of the given job which
// was created for an AWX error (source_type = 'awx'), or nil if the job has none.
// It is used to determine the AWX job a resolved incident belonged to.
func (c *Client) FindLatestAwxIncidentForJob(jobID int64) (*JobIncident, error) {
	if c.db == nil {
		return nil, errors.New("no DB client available")
	}
	if jobID == 0 {
		return nil, errors.New("job ID cannot be zero")
	}

	var incident JobIncident
	err := c.retryOperation(func() error {
		return c.db.
			Where("job_id = ? AND source_type = ?", jobID, IncidentSourceTypeAwx).
			Order("id DESC").
			First(&incident).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to load the latest AWX incident of job %d: %w", jobID, err)
	}
	return &incident, nil
}

// FindLatestIncidentForJob returns the most recent incident of the given job,
// independent of its source type, or nil if the job has no incident at all.
//
// It is used to document why a job was aborted: when the operator closes an incident
// as 'not solved', the resolution text is stored in cmp.job_incident.close_notes and
// becomes the close note of the change request.
func (c *Client) FindLatestIncidentForJob(jobID int64) (*JobIncident, error) {
	if c.db == nil {
		return nil, errors.New("no DB client available")
	}
	if jobID == 0 {
		return nil, errors.New("job ID cannot be zero")
	}

	var incident JobIncident
	err := c.retryOperation(func() error {
		return c.db.
			Where("job_id = ?", jobID).
			Order("id DESC").
			First(&incident).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to load the latest incident of job %d: %w", jobID, err)
	}
	return &incident, nil
}

// FindAwxJobByID loads a cmp.awx_job record by its primary key.
func (c *Client) FindAwxJobByID(id int64) (*AwxJob, error) {
	if c.db == nil {
		return nil, errors.New("no DB client available")
	}
	if id == 0 {
		return nil, errors.New("AWX job ID cannot be zero")
	}

	var awxJob AwxJob
	description := fmt.Sprintf("AWX job with ID %d", id)
	if err := c.findFirstBy(&awxJob, description, "id = ?", id); err != nil {
		return nil, err
	}
	return &awxJob, nil
}

// UpdateJobIncident updates an existing job incident record in the database with the provided
// job incident object and sets the current timestamp.
// Returns an error if the database client is uninitialized or the update operation fails.
func (c *Client) UpdateJobIncident(incident *JobIncident) error {
	if incident == nil {
		return errors.New("incident cannot be nil")
	}
	return c.retryOperation(func() error {
		incident.UpdatedAt = time.Now()
		return c.db.Model(incident).Save(incident).Error
	})
}

// SaveJobIncident creates a new job incident record in the database.
func (c *Client) SaveJobIncident(incident *JobIncident) error {
	if incident == nil {
		return errors.New("incident cannot be nil")
	}
	return c.retryOperation(func() error {
		return c.db.Create(incident).Error
	})
}

// GetAllConfigAwx loads all config_awx entries and decrypts the passwords
func (c *Client) GetAllConfigAwx() ([]ConfigAwx, error) {
	var results []ConfigAwx

	query := `
		SELECT
			id,
			api_description,
			api_username,
			api_endpoint,
			enabled,
			max_jobs_per_minute,
			capacity_greediness_pct,
			synthetic_per_job_capacity,
			mcmp_awx_organization_id,
			self_test_template_id,
			self_test_template_type,
			self_test_enabled,
			pgp_sym_decrypt(api_password_encrypted, ?) as api_password
		FROM cmp.config_awx
		ORDER BY id
	`

	rows, err := c.db.Raw(query, c.passphrase).Rows()
	if err != nil {
		return nil, fmt.Errorf("error loading config_awx entries: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var result ConfigAwx
		var apiPasswordDecrypted *string

		err := rows.Scan(
			&result.ID,
			&result.ApiDescription,
			&result.ApiUsername,
			&result.ApiEndpoint,
			&result.Enabled,
			&result.MaxJobsPerMinute,
			&result.CapacityGreedinessPct,
			&result.SyntheticPerJobCapacity,
			&result.McmpAwxOrganizationID,
			&result.SelfTestTemplateID,
			&result.SelfTestTemplateType,
			&result.SelfTestEnabled,
			&apiPasswordDecrypted,
		)
		if err != nil {
			return nil, fmt.Errorf("error scanning config_awx row: %w", err)
		}

		if apiPasswordDecrypted != nil {
			result.ApiPassword = *apiPasswordDecrypted
		}

		results = append(results, result)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating over config_awx rows: %w", err)
	}

	return results, nil
}

// GetAllConfigSnow loads all config_snow entries and decrypts the client secrets.
func (c *Client) GetAllConfigSnow() ([]ConfigSnow, error) {
	var results []ConfigSnow

	query := `
		SELECT
			id,
			api_description,
			api_client_id,
			api_client_auth_url,
			api_endpoint,
			enabled,
			proxy,
			use_proxy,
			is_default,
			max_jobs_per_minute,
			pgp_sym_decrypt(api_client_secret_encrypted, ?) as api_client_secret
		FROM cmp.config_snow
		ORDER BY id
	`

	rows, err := c.db.Raw(query, c.passphrase).Rows()
	if err != nil {
		return nil, fmt.Errorf("error loading config_snow entries: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var result ConfigSnow
		var apiClientSecretDecrypted *string

		err := rows.Scan(
			&result.ID,
			&result.ApiDescription,
			&result.ApiClientID,
			&result.ApiClientAuthUrl,
			&result.ApiEndpoint,
			&result.Enabled,
			&result.Proxy,
			&result.UseProxy,
			&result.IsDefault,
			&result.MaxJobsPerMinute,
			&apiClientSecretDecrypted,
		)
		if err != nil {
			return nil, fmt.Errorf("error scanning config_snow row: %w", err)
		}

		if apiClientSecretDecrypted != nil {
			result.ApiClientSecret = *apiClientSecretDecrypted
		}

		results = append(results, result)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating over config_snow rows: %w", err)
	}

	return results, nil
}

// GetJobsByStatus loads all job entries with the specified statuses
func (c *Client) GetJobsByStatus() ([]*Job, error) {
	var jobs []*Job

	// Define the desired statuses
	statuses := []JobStatus{
		JobStatusSuccessful,
		JobStatusFailed,
		JobStatusError,
		JobStatusCanceled,
		JobStatusRejected,
	}

	err := c.db.Where("status not in ?", statuses).
		Preload("Snow").
		Preload("Awx").
		Preload("User").
		Preload("Server").
		Preload("Appservice").
		Preload("Appservice.ChangeGroup").
		Preload("LbVirtualServer").
		Preload("LbVirtualServer.CIs").
		Preload("OntapVolume").
		Preload("OntapQtree").
		Preload("StoragegridBucket").
		Preload("KubernetesNamespace").
		Preload("Repository").
		Preload("KubernetesCluster").
		Preload("JobCis").
		Order("is_low_priority ASC, id ASC").
		Find(&jobs).Error
	if err != nil {
		return nil, fmt.Errorf("error loading job entries: %w", err)
	}

	return jobs, nil
}

func (c *Client) FindServerByInstanceUUID(uuid string) ([]Server, error) {
	var servers []Server
	err := c.db.Where("instance_uuid = ?", uuid).Order("created_at desc").Find(&servers).Error
	if err != nil {
		return nil, fmt.Errorf("error searching for a server with instance UUID %s: %w", uuid, err)
	}
	return servers, nil
}

func (c *Client) UpdateServer(server *Server) error {
	if c.db == nil {
		return fmt.Errorf("no DB client available")
	}

	snowServerSysID := server.SnowServerSysID
	snowServerSysClass := server.SnowServerSysClass
	snowInstanceSysID := server.SnowInstanceSysID
	snowInstanceSysClass := server.SnowInstanceSysClass

	return c.retryOperation(func() error {
		server.UpdatedAt = time.Now().In(berlinLocation)
		server.Version += 1

		err := c.db.Model(server).
			Select("snow_server_sys_id", "snow_server_sys_class", "snow_instance_sys_id", "snow_instance_sys_class", "updated_at", "version").
			Updates(map[string]interface{}{
				"snow_server_sys_id":      snowServerSysID,
				"snow_server_sys_class":   snowServerSysClass,
				"snow_instance_sys_id":    snowInstanceSysID,
				"snow_instance_sys_class": snowInstanceSysClass,
				"updated_at":              server.UpdatedAt,
				"version":                 server.Version,
			}).Error
		if err != nil {
			var freshServer Server
			if reloadErr := c.db.First(&freshServer, server.ID).Error; reloadErr == nil {
				freshServer.SnowServerSysID = snowServerSysID
				freshServer.SnowServerSysClass = snowServerSysClass
				freshServer.SnowInstanceSysID = snowInstanceSysID
				freshServer.SnowInstanceSysClass = snowInstanceSysClass
				*server = freshServer
			}
			return err
		}

		return nil
	})
}

// SaveServerAssignment links a server to an appservice. The write is idempotent, so a
// retried tagging does not fail on the already existing assignment.
func (c *Client) SaveServerAssignment(server *ServerAssignment) error {
	if c.db == nil {
		return errors.New("no DB client available")
	}
	return c.retryOperation(func() error {
		if err := c.db.Clauses(clause.OnConflict{DoNothing: true}).Create(server).Error; err != nil {
			return fmt.Errorf("error saving server assignment: %w", err)
		}
		return nil
	})
}

// SaveAwxJob creates a new AWX job record in the database. The relation job -> awx_job
// is 1:n on purpose: every run of an AWX template produces its own row, so a failed run
// whose incident has already been resolved stays untouched as a historical record.
func (c *Client) SaveAwxJob(awxJob *AwxJob) error {
	if c.db == nil {
		return fmt.Errorf("no DB client available")
	}
	if awxJob == nil {
		return errors.New("awxJob cannot be nil")
	}

	err := c.db.Create(awxJob).Error
	if err != nil {
		return fmt.Errorf("error creating AWX job: %w", err)
	}
	return nil
}

// UpdateAwxJob updates an existing AWX job record with retry logic.
// Select("*") is used so that nullable pointer fields (e.g. awx_error) can be
// cleared to NULL as well; awx_duration is ignored automatically via its -> tag.
func (c *Client) UpdateAwxJob(awxJob *AwxJob) error {
	if c.db == nil {
		return fmt.Errorf("no DB client available")
	}
	if awxJob == nil {
		return errors.New("awxJob cannot be nil")
	}

	return c.retryOperation(func() error {
		awxJob.UpdatedAt = time.Now().In(berlinLocation)

		if !hasTerminalAwxStatus(awxJob.AwxJobStatus) {
			awxJob.AwxEndDate = nil
		}

		return c.db.Model(awxJob).
			Select("*").
			Omit("ID", "CreatedAt", "Version").
			Updates(awxJob).Error
	})
}

// GetActiveAwxJobForJob returns the AWX job record which is currently relevant
// for status polling of a MCMP job: the most recent non-terminal one, or, if all
// records already reached a terminal status, the most recent one overall.
func (c *Client) GetActiveAwxJobForJob(jobID int64) (*AwxJob, error) {
	var awxJobs []AwxJob
	terminalStatuses := []AwxStatus{AwxStatusSuccessful, AwxStatusFailed, AwxStatusError, AwxStatusCanceled}

	err := c.db.Where("job_id = ? AND awx_job_status NOT IN ?", jobID, terminalStatuses).
		Order("id DESC").
		Find(&awxJobs).Error
	if err != nil {
		return nil, fmt.Errorf("failed to load AWX jobs for job %d: %w", jobID, err)
	}

	if len(awxJobs) == 0 {
		err = c.db.Where("job_id = ?", jobID).Order("id DESC").Limit(1).Find(&awxJobs).Error
		if err != nil {
			return nil, fmt.Errorf("failed to load AWX jobs for job %d: %w", jobID, err)
		}
	}

	if len(awxJobs) == 0 {
		return nil, nil
	}
	return &awxJobs[0], nil
}

// GetAwxJobReturnData returns the AWX return data for the most recent AWX job of the
// given MCMP job. For template jobs the value is read directly from
// awx_job.awx_job_return_data. For workflow jobs the value is read from the most recent
// awx_node belonging to that AWX job which has a non-empty job_return_data entry.
func (c *Client) GetAwxJobReturnData(jobID int64, templateType AwxTemplateType) (*string, error) {
	if c.db == nil {
		return nil, errors.New("no DB client available")
	}
	if jobID == 0 {
		return nil, errors.New("job ID cannot be zero")
	}

	var awxJob AwxJob
	err := c.retryOperation(func() error {
		return c.db.
			Where("job_id = ?", jobID).
			Order("id DESC").
			Limit(1).
			First(&awxJob).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to load AWX jobs for job %d: %w", jobID, err)
	}

	switch templateType {
	case AwxTemplateTypeTemplate:
		return awxJob.AwxJobReturnData, nil

	case AwxTemplateTypeWorkflow:
		var node AwxNode
		err := c.retryOperation(func() error {
			return c.db.
				Where("awx_job_id = ? AND job_return_data IS NOT NULL AND job_return_data <> ''", awxJob.ID).
				Order("id DESC").
				Limit(1).
				First(&node).Error
		})
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("failed to load AWX nodes for AWX job %d: %w", awxJob.ID, err)
		}
		return node.JobReturnData, nil

	default:
		return nil, fmt.Errorf("unsupported AWX template type %q", templateType)
	}
}

// SaveAwxNode creates a new AWX node entry in the database. A node is identified by the
// AWX job it belongs to and its AWX node ID: if such a record already exists it is
// updated instead of creating a second row. That keeps the node import idempotent, which
// matters when a finished AWX job is imported again (e.g. after an incident has been
// resolved and the newest AWX job is re-read).
func (c *Client) SaveAwxNode(node *AwxNode) error {
	if c.db == nil {
		return fmt.Errorf("no DB client available")
	}
	if node == nil {
		return errors.New("node cannot be nil")
	}

	return c.retryOperation(func() error {
		var existing AwxNode
		err := c.db.Where("awx_job_id = ? AND node_id = ?", node.AwxJobID, node.NodeID).
			First(&existing).Error
		if err == nil {
			node.ID = existing.ID
			node.Version = existing.Version
			node.CreatedAt = existing.CreatedAt
			node.UpdatedAt = time.Now().In(berlinLocation)

			if err := c.db.Model(&existing).
				Select("*").
				Omit("ID", "CreatedAt").
				Updates(node).Error; err != nil {
				return fmt.Errorf("error updating AWX node: %w", err)
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("failed to look up existing AWX node: %w", err)
		}

		if err := c.db.Create(node).Error; err != nil {
			return fmt.Errorf("error creating AWX node: %w", err)
		}
		return nil
	})
}

// UpdateAwxNode updates an existing AWX node entry with retry logic
func (c *Client) UpdateAwxNode(node *AwxNode) error {
	if c.db == nil {
		return fmt.Errorf("no DB client available")
	}
	if node == nil {
		return errors.New("node cannot be nil")
	}

	return c.retryOperation(func() error {
		node.UpdatedAt = time.Now().In(berlinLocation)

		err := c.db.Model(node).Omit("ID", "CreatedAt").Updates(node).Error
		if err != nil {
			var freshNode AwxNode
			if reloadErr := c.db.First(&freshNode, node.ID).Error; reloadErr == nil {
				*node = freshNode
			}
			return err
		}
		return nil
	})
}

// -----------------------------------------------------------------------------
// Generic helpers
// -----------------------------------------------------------------------------

// findFirstBy loads the first record matching the given condition into dest.
// Transient database errors are retried via retryOperation.
func (c *Client) findFirstBy(dest any, description string, query any, args ...any) error {
	err := c.retryOperation(func() error {
		return c.db.Where(query, args...).First(dest).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return fmt.Errorf("%s not found", description)
	}
	if err != nil {
		return fmt.Errorf("failed to load %s: %w", description, err)
	}
	return nil
}

// nilIfEmptyString returns nil for empty or whitespace-only values, otherwise the
// trimmed string. Useful for optional text columns.
func nilIfEmptyString(value string) any {
	if trimmed := strings.TrimSpace(value); trimmed != "" {
		return trimmed
	}
	return nil
}

// -----------------------------------------------------------------------------
// Job references (nullable FKs)
// -----------------------------------------------------------------------------

// JobReferenceField identifies a nullable foreign key column of cmp.job.
type JobReferenceField string

const (
	JobReferenceLbVirtualServer     JobReferenceField = "lb_virtual_server_id"
	JobReferenceOntapVolume         JobReferenceField = "ontap_volume_id"
	JobReferenceOntapQtree          JobReferenceField = "ontap_qtree_id"
	JobReferenceStoragegridBucket   JobReferenceField = "storagegrid_bucket_id"
	JobReferenceKubernetesNamespace JobReferenceField = "kubernetes_namespace_id"
	JobReferenceRepository          JobReferenceField = "repository_id"
	JobReferenceKubernetesCluster   JobReferenceField = "kubernetes_cluster_id"
)

// jobReferenceColumns is the whitelist of columns that may be written by the
// job reference helpers. It prevents SQL injection via the column name.
var jobReferenceColumns = map[JobReferenceField]struct{}{
	JobReferenceLbVirtualServer:     {},
	JobReferenceOntapVolume:         {},
	JobReferenceOntapQtree:          {},
	JobReferenceStoragegridBucket:   {},
	JobReferenceKubernetesNamespace: {},
	JobReferenceRepository:          {},
	JobReferenceKubernetesCluster:   {},
}

// updateJobReference sets a single FK column of a job without touching any other
// column (except updated_at). It is used inside transactions.
func updateJobReference(tx *gorm.DB, jobID int64, field JobReferenceField, id int64, now time.Time) error {
	if _, ok := jobReferenceColumns[field]; !ok {
		return fmt.Errorf("unsupported job reference field %q", field)
	}
	if jobID == 0 {
		return errors.New("job ID cannot be zero")
	}
	if id == 0 {
		return fmt.Errorf("value for %s cannot be zero", field)
	}

	result := tx.Model(&Job{}).
		Where("id = ?", jobID).
		Updates(map[string]any{
			string(field): id,
			"updated_at":  now,
		})
	if result.Error != nil {
		return fmt.Errorf("failed to update %s of job %d: %w", field, jobID, result.Error)
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("job with ID %d not found", jobID)
	}
	return nil
}

// UpdateJobReferenceID writes a single FK column of a job, e.g. after a new entity
// has been created for the job. The column is validated against a whitelist.
func (c *Client) UpdateJobReferenceID(jobID int64, field JobReferenceField, id int64) error {
	now := time.Now().In(berlinLocation)
	return c.retryOperation(func() error {
		return updateJobReference(c.db, jobID, field, id, now)
	})
}

// -----------------------------------------------------------------------------
// Kubernetes cluster
// -----------------------------------------------------------------------------

// FindKubernetesClusterByID loads a kubernetes cluster by its primary key.
func (c *Client) FindKubernetesClusterByID(id int64) (*KubernetesCluster, error) {
	if id == 0 {
		return nil, errors.New("kubernetes cluster ID cannot be zero")
	}
	var cluster KubernetesCluster
	description := fmt.Sprintf("kubernetes cluster with ID %d", id)
	if err := c.findFirstBy(&cluster, description, "id = ?", id); err != nil {
		return nil, err
	}
	return &cluster, nil
}

// FindKubernetesClusterByK8sUID loads a kubernetes cluster by its k8s_uid.
func (c *Client) FindKubernetesClusterByK8sUID(k8sUID string) (*KubernetesCluster, error) {
	if strings.TrimSpace(k8sUID) == "" {
		return nil, errors.New("kubernetes cluster k8s_uid cannot be empty")
	}
	var cluster KubernetesCluster
	description := fmt.Sprintf("kubernetes cluster with k8s_uid %q", k8sUID)
	if err := c.findFirstBy(&cluster, description, "k8s_uid = ?", k8sUID); err != nil {
		return nil, err
	}
	return &cluster, nil
}

// -----------------------------------------------------------------------------
// Kubernetes namespace
// -----------------------------------------------------------------------------

// validateKubernetesNamespace checks the mandatory fields of a new namespace.
func validateKubernetesNamespace(namespace *KubernetesNamespace) error {
	if namespace == nil {
		return errors.New("kubernetes namespace cannot be nil")
	}
	if namespace.ClusterID == 0 {
		return errors.New("kubernetes namespace cluster_id cannot be zero")
	}
	if strings.TrimSpace(namespace.Name) == "" {
		return errors.New("kubernetes namespace name cannot be empty")
	}
	if strings.TrimSpace(namespace.SysID) == "" {
		return errors.New("kubernetes namespace sys_id cannot be empty")
	}
	return nil
}

// createKubernetesNamespace inserts a new namespace row. Used inside transactions.
func createKubernetesNamespace(tx *gorm.DB, namespace *KubernetesNamespace, now time.Time) error {
	if err := validateKubernetesNamespace(namespace); err != nil {
		return err
	}

	namespace.ID = 0
	namespace.Version = 0
	namespace.CreatedAt = now
	namespace.UpdatedAt = now
	namespace.Name = strings.TrimSpace(namespace.Name)
	namespace.SysID = strings.TrimSpace(namespace.SysID)
	if namespace.K8sUID != nil {
		uid := strings.TrimSpace(*namespace.K8sUID)
		if uid == "" {
			namespace.K8sUID = nil
		} else {
			namespace.K8sUID = &uid
		}
	}
	if namespace.LastDiscovered == nil {
		namespace.LastDiscovered = &now
	}

	if err := tx.Create(namespace).Error; err != nil {
		return fmt.Errorf("failed to create kubernetes namespace %q: %w", namespace.Name, err)
	}
	return nil
}

// CreateKubernetesNamespace inserts a completely new kubernetes_namespace row.
// sys_id must already be set (NOT NULL UNIQUE in the database).
func (c *Client) CreateKubernetesNamespace(namespace *KubernetesNamespace) error {
	now := time.Now().In(berlinLocation)
	return c.retryOperation(func() error {
		return createKubernetesNamespace(c.db, namespace, now)
	})
}

// FindKubernetesNamespaceByID loads a namespace by its primary key.
func (c *Client) FindKubernetesNamespaceByID(id int64) (*KubernetesNamespace, error) {
	if id == 0 {
		return nil, errors.New("kubernetes namespace ID cannot be zero")
	}
	var namespace KubernetesNamespace
	description := fmt.Sprintf("kubernetes namespace with ID %d", id)
	if err := c.findFirstBy(&namespace, description, "id = ?", id); err != nil {
		return nil, err
	}
	return &namespace, nil
}

// FindKubernetesNamespaceByClusterAndUID loads a namespace via cluster_id and k8s_uid.
// Useful to make namespace creation idempotent.
func (c *Client) FindKubernetesNamespaceByClusterAndUID(clusterID int64, k8sUID string) (*KubernetesNamespace, error) {
	if clusterID == 0 {
		return nil, errors.New("kubernetes cluster ID cannot be zero")
	}
	if strings.TrimSpace(k8sUID) == "" {
		return nil, errors.New("kubernetes namespace k8s_uid cannot be empty")
	}
	var namespace KubernetesNamespace
	description := fmt.Sprintf("kubernetes namespace with cluster_id %d and k8s_uid %q", clusterID, k8sUID)
	if err := c.findFirstBy(&namespace, description, "cluster_id = ? AND k8s_uid = ?", clusterID, k8sUID); err != nil {
		return nil, err
	}
	return &namespace, nil
}

// UpdateKubernetesNamespaceSnowIdentity stores sys_id/sys_class of an existing
// namespace row. Only needed if the row was created before the SNow call
// (requires a nullable sys_id column).
func (c *Client) UpdateKubernetesNamespaceSnowIdentity(namespaceID int64, sysID, sysClass string) (*KubernetesNamespace, error) {
	if namespaceID == 0 {
		return nil, errors.New("kubernetes namespace ID cannot be zero")
	}
	if strings.TrimSpace(sysID) == "" {
		return nil, errors.New("sys_id cannot be empty")
	}

	now := time.Now().In(berlinLocation)
	err := c.retryOperation(func() error {
		result := c.db.Model(&KubernetesNamespace{}).
			Where("id = ?", namespaceID).
			Updates(map[string]any{
				"sys_id":          strings.TrimSpace(sysID),
				"sys_class":       nilIfEmptyString(sysClass),
				"last_discovered": now,
				"updated_at":      now,
				"version":         gorm.Expr("version + 1"),
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return fmt.Errorf("kubernetes namespace with ID %d not found", namespaceID)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to update SNow identity of kubernetes namespace %d: %w", namespaceID, err)
	}
	return c.FindKubernetesNamespaceByID(namespaceID)
}

// assignAppserviceToKubernetesNamespace creates the join row. Idempotent.
func assignAppserviceToKubernetesNamespace(tx *gorm.DB, namespaceID, appserviceID int64) error {
	if namespaceID == 0 {
		return errors.New("kubernetes namespace ID cannot be zero")
	}
	if appserviceID == 0 {
		return errors.New("appservice ID cannot be zero")
	}
	assignment := KubernetesNamespaceHasAppservice{
		KubernetesNamespaceID: namespaceID,
		AppserviceID:          appserviceID,
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&assignment).Error; err != nil {
		return fmt.Errorf("failed to assign appservice %d to kubernetes namespace %d: %w", appserviceID, namespaceID, err)
	}
	return nil
}

// AssignAppserviceToKubernetesNamespace links a namespace to an appservice in
// cmp.kubernetes_namespace_has_appservices (idempotent).
func (c *Client) AssignAppserviceToKubernetesNamespace(namespaceID, appserviceID int64) error {
	return c.retryOperation(func() error {
		return assignAppserviceToKubernetesNamespace(c.db, namespaceID, appserviceID)
	})
}

// CreateKubernetesNamespaceForJob implements use case 1: the namespace is created
// completely new, linked to the job's appservice and its ID is written into job.
// The returned namespace contains the generated ID.
func (c *Client) CreateKubernetesNamespaceForJob(jobID, appserviceID int64, namespace *KubernetesNamespace) error {
	if jobID == 0 {
		return errors.New("job ID cannot be zero")
	}
	if appserviceID == 0 {
		return errors.New("appservice ID cannot be zero")
	}
	if err := validateKubernetesNamespace(namespace); err != nil {
		return err
	}

	now := time.Now().In(berlinLocation)
	return c.retryOperation(func() error {
		return c.db.Transaction(func(tx *gorm.DB) error {
			if err := createKubernetesNamespace(tx, namespace, now); err != nil {
				return err
			}
			if err := assignAppserviceToKubernetesNamespace(tx, namespace.ID, appserviceID); err != nil {
				return err
			}
			return updateJobReference(tx, jobID, JobReferenceKubernetesNamespace, namespace.ID, now)
		})
	})
}

// -----------------------------------------------------------------------------
// Repository
// -----------------------------------------------------------------------------

// FindRepositoryByID loads a repository by its primary key.
func (c *Client) FindRepositoryByID(id int64) (*Repository, error) {
	if id == 0 {
		return nil, errors.New("repository ID cannot be zero")
	}
	var repository Repository
	description := fmt.Sprintf("repository with ID %d", id)
	if err := c.findFirstBy(&repository, description, "id = ?", id); err != nil {
		return nil, err
	}
	return &repository, nil
}

// FindRepositoryByName loads a repository by its unique name.
// If no repository with the given name exists, gorm.ErrRecordNotFound is returned
// so callers can distinguish "not found" from other lookup errors.
func (c *Client) FindRepositoryByName(name string) (*Repository, error) {
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("repository name cannot be empty")
	}

	var repository Repository
	err := c.retryOperation(func() error {
		return c.db.Where("name = ?", strings.TrimSpace(name)).First(&repository).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, gorm.ErrRecordNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to load repository with name %q: %w", name, err)
	}
	return &repository, nil
}

// FindRepositoryBySnowSysID loads a repository by its ServiceNow sys_id.
func (c *Client) FindRepositoryBySnowSysID(sysID string) (*Repository, error) {
	if strings.TrimSpace(sysID) == "" {
		return nil, errors.New("repository sys_id cannot be empty")
	}
	var repository Repository
	description := fmt.Sprintf("repository with snow_sys_id %q", sysID)
	if err := c.findFirstBy(&repository, description, "snow_sys_id = ?", sysID); err != nil {
		return nil, err
	}
	return &repository, nil
}

// updateRepositorySnowIdentity stores snow_name/snow_sys_id/snow_sys_class.
func updateRepositorySnowIdentity(tx *gorm.DB, repositoryID int64, snowName, sysID, sysClass string, now time.Time) error {
	if repositoryID == 0 {
		return errors.New("repository ID cannot be zero")
	}
	if strings.TrimSpace(sysID) == "" {
		return errors.New("sys_id cannot be empty")
	}

	result := tx.Model(&Repository{}).
		Where("id = ?", repositoryID).
		Updates(map[string]any{
			"snow_name":            nilIfEmptyString(snowName),
			"snow_sys_id":          strings.TrimSpace(sysID),
			"snow_sys_class":       nilIfEmptyString(sysClass),
			"snow_last_discovered": now,
			"updated_at":           now,
			"version":              gorm.Expr("version + 1"),
		})
	if result.Error != nil {
		return fmt.Errorf("failed to update SNow identity of repository %d: %w", repositoryID, result.Error)
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("repository with ID %d not found", repositoryID)
	}
	return nil
}

// UpdateRepositorySnowIdentity stores the SNow identity of an existing repository.
func (c *Client) UpdateRepositorySnowIdentity(repositoryID int64, snowName, sysID, sysClass string) (*Repository, error) {
	now := time.Now().In(berlinLocation)
	err := c.retryOperation(func() error {
		return updateRepositorySnowIdentity(c.db, repositoryID, snowName, sysID, sysClass, now)
	})
	if err != nil {
		return nil, err
	}
	return c.FindRepositoryByID(repositoryID)
}

// assignAppserviceToRepository creates the join row. Idempotent.
func assignAppserviceToRepository(tx *gorm.DB, repositoryID, appserviceID int64) error {
	if repositoryID == 0 {
		return errors.New("repository ID cannot be zero")
	}
	if appserviceID == 0 {
		return errors.New("appservice ID cannot be zero")
	}
	assignment := RepositoryHasAppservice{
		RepositoryID: repositoryID,
		AppserviceID: appserviceID,
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&assignment).Error; err != nil {
		return fmt.Errorf("failed to assign appservice %d to repository %d: %w", appserviceID, repositoryID, err)
	}
	return nil
}

// AssignAppserviceToRepository links a repository to an appservice in
// cmp.repository_has_appservices (idempotent).
func (c *Client) AssignAppserviceToRepository(repositoryID, appserviceID int64) error {
	return c.retryOperation(func() error {
		return assignAppserviceToRepository(c.db, repositoryID, appserviceID)
	})
}

// UpdateRepositoryForJob implements use case 2: the existing repository gets its
// SNow identity, the appservice relation is created and repository_id is written
// into the job – all in one transaction.
func (c *Client) UpdateRepositoryForJob(jobID, repositoryID, appserviceID int64, snowName, sysID, sysClass string) error {
	if jobID == 0 {
		return errors.New("job ID cannot be zero")
	}

	now := time.Now().In(berlinLocation)
	return c.retryOperation(func() error {
		return c.db.Transaction(func(tx *gorm.DB) error {
			if err := updateRepositorySnowIdentity(tx, repositoryID, snowName, sysID, sysClass, now); err != nil {
				return err
			}
			if err := assignAppserviceToRepository(tx, repositoryID, appserviceID); err != nil {
				return err
			}
			return updateJobReference(tx, jobID, JobReferenceRepository, repositoryID, now)
		})
	})
}

// -----------------------------------------------------------------------------
// Loadbalancer
// -----------------------------------------------------------------------------

// FindLbVirtualServerByID loads a lb_virtual_server by its primary key.
func (c *Client) FindLbVirtualServerByID(id int64) (*LbVirtualServer, error) {
	if id == 0 {
		return nil, errors.New("lb virtual server ID cannot be zero")
	}
	var virtualServer LbVirtualServer
	description := fmt.Sprintf("lb virtual server with ID %d", id)
	if err := c.findFirstBy(&virtualServer, description, "id = ?", id); err != nil {
		return nil, err
	}
	return &virtualServer, nil
}

// assignAppserviceToLbVirtualServer creates the join row for the logical virtual
// server. Idempotent, so a retried tagging does not create duplicates.
func assignAppserviceToLbVirtualServer(tx *gorm.DB, virtualServerID, appserviceID int64) error {
	if virtualServerID == 0 {
		return errors.New("lb virtual server ID cannot be zero")
	}
	if appserviceID == 0 {
		return errors.New("appservice ID cannot be zero")
	}
	assignment := LbVirtualServerHasAppservice{
		LbVirtualServerID: virtualServerID,
		AppserviceID:      appserviceID,
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&assignment).Error; err != nil {
		return fmt.Errorf("failed to assign appservice %d to lb virtual server %d: %w", appserviceID, virtualServerID, err)
	}
	return nil
}

// AssignAppserviceToLbVirtualServer links a virtual server to an appservice in
// cmp.lb_virtual_server_has_appservices (idempotent).
func (c *Client) AssignAppserviceToLbVirtualServer(virtualServerID, appserviceID int64) error {
	return c.retryOperation(func() error {
		return assignAppserviceToLbVirtualServer(c.db, virtualServerID, appserviceID)
	})
}

// FindLbVirtualServerByName loads a lb_virtual_server by its unique name.
// If no virtual server with the given name exists, gorm.ErrRecordNotFound is
// returned so callers can distinguish "not found" from other lookup errors.
func (c *Client) FindLbVirtualServerByName(name string) (*LbVirtualServer, error) {
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("lb virtual server name cannot be empty")
	}

	var virtualServer LbVirtualServer
	err := c.retryOperation(func() error {
		return c.db.Where("name = ?", strings.TrimSpace(name)).First(&virtualServer).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, gorm.ErrRecordNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to load lb virtual server with name %q: %w", name, err)
	}
	return &virtualServer, nil
}

// FindLbVirtualServerCIs loads all lb_virtual_server_ci rows of a virtual server.
func (c *Client) FindLbVirtualServerCIs(virtualServerID int64) ([]LbVirtualServerCi, error) {
	if virtualServerID == 0 {
		return nil, errors.New("lb virtual server ID cannot be zero")
	}
	var cis []LbVirtualServerCi
	err := c.retryOperation(func() error {
		return c.db.Where("lb_virtual_server_id = ?", virtualServerID).Order("id ASC").Find(&cis).Error
	})
	if err != nil {
		return nil, fmt.Errorf("failed to load CIs of lb_virtual_server %d: %w", virtualServerID, err)
	}
	return cis, nil
}

// upsertLbVirtualServerCis inserts or updates the given CIs. The conflict target is
// snow_sys_id, so re-running the job does not create duplicates and existing
// appservice relations stay intact.
func upsertLbVirtualServerCIs(tx *gorm.DB, virtualServerID int64, cis []LbVirtualServerCi, now time.Time) error {
	if virtualServerID == 0 {
		return errors.New("lb virtual server ID cannot be zero")
	}
	if len(cis) == 0 {
		return nil
	}

	for i := range cis {
		if strings.TrimSpace(cis[i].SnowSysID) == "" {
			return fmt.Errorf("lb virtual server CI at index %d has no snow_sys_id", i)
		}
		if strings.TrimSpace(cis[i].SnowName) == "" {
			return fmt.Errorf("lb virtual server CI %q has no snow_name", cis[i].SnowSysID)
		}
		if strings.TrimSpace(cis[i].SnowSysClass) == "" {
			return fmt.Errorf("lb virtual server CI %q has no snow_sys_class", cis[i].SnowSysID)
		}
		cis[i].LbVirtualServerID = virtualServerID
		cis[i].UpdatedAt = now
	}

	err := tx.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "snow_sys_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"lb_virtual_server_id",
			"snow_name",
			"snow_sys_class",
			"snow_last_discovered",
			"updated_at",
		}),
	}).Create(&cis).Error
	if err != nil {
		return fmt.Errorf("failed to upsert %d CIs for lb_virtual_server %d: %w", len(cis), virtualServerID, err)
	}
	return nil
}

// UpsertLbVirtualServerCIs inserts or updates lb_virtual_server_ci rows.
func (c *Client) UpsertLbVirtualServerCIs(virtualServerID int64, cis []LbVirtualServerCi) error {
	now := time.Now().In(berlinLocation)
	return c.retryOperation(func() error {
		return upsertLbVirtualServerCIs(c.db, virtualServerID, cis, now)
	})
}

// AssignAppserviceToLbVirtualServerCi links a single CI to an appservice.
func (c *Client) AssignAppserviceToLbVirtualServerCi(ciID, appserviceID int64) error {
	if ciID == 0 {
		return errors.New("lb virtual server CI ID cannot be zero")
	}
	if appserviceID == 0 {
		return errors.New("appservice ID cannot be zero")
	}

	assignment := LbVirtualServerCiHasAppservice{
		LbVirtualServerCiID: ciID,
		AppserviceID:        appserviceID,
	}
	return c.retryOperation(func() error {
		if err := c.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&assignment).Error; err != nil {
			return fmt.Errorf("failed to assign appservice %d to lb virtual server CI %d: %w", appserviceID, ciID, err)
		}
		return nil
	})
}

// -----------------------------------------------------------------------------
// Storage (ontap volume / qtree, storagegrid bucket)
// -----------------------------------------------------------------------------

// FindOntapVolumeByID loads an ontap_volume by its primary key.
func (c *Client) FindOntapVolumeByID(id int64) (*OntapVolume, error) {
	if id == 0 {
		return nil, errors.New("ontap volume ID cannot be zero")
	}
	var volume OntapVolume
	description := fmt.Sprintf("ontap volume with ID %d", id)
	if err := c.findFirstBy(&volume, description, "id = ?", id); err != nil {
		return nil, err
	}
	return &volume, nil
}

// FindOntapQtreeByID loads an ontap_qtree by its primary key.
func (c *Client) FindOntapQtreeByID(id int64) (*OntapQtree, error) {
	if id == 0 {
		return nil, errors.New("ontap qtree ID cannot be zero")
	}
	var qtree OntapQtree
	description := fmt.Sprintf("ontap qtree with ID %d", id)
	if err := c.findFirstBy(&qtree, description, "id = ?", id); err != nil {
		return nil, err
	}
	return &qtree, nil
}

// FindStoragegridBucketByID loads a storagegrid bucket by its primary key.
func (c *Client) FindStoragegridBucketByID(id int64) (*StoragegridBucket, error) {
	if id == 0 {
		return nil, errors.New("storagegrid bucket ID cannot be zero")
	}
	var bucket StoragegridBucket
	description := fmt.Sprintf("storagegrid bucket with ID %d", id)
	if err := c.findFirstBy(&bucket, description, "id = ?", id); err != nil {
		return nil, err
	}
	return &bucket, nil
}

// FindAwxJobByJobAndAwxJobID returns the cmp.awx_job record which links the given MCMP
// job with the given AWX job. It returns nil (and no error) if the AWX job has not been
// imported for the job yet.
//
// It is used to detect whether an AWX job has already been imported: the relation
// job -> awx_job is 1:n, so several runs exist side by side, but a single AWX job must
// never be imported twice (that would duplicate rows and history entries).
func (c *Client) FindAwxJobByJobAndAwxJobID(jobID, awxJobID int64) (*AwxJob, error) {
	if c.db == nil {
		return nil, errors.New("no DB client available")
	}
	if jobID == 0 {
		return nil, errors.New("job ID cannot be zero")
	}
	if awxJobID == 0 {
		return nil, errors.New("AWX job ID cannot be zero")
	}

	var awxJob AwxJob
	err := c.retryOperation(func() error {
		return c.db.
			Where("job_id = ? AND awx_job_id = ?", jobID, awxJobID).
			Order("id DESC").
			First(&awxJob).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to load AWX job %d of job %d: %w", awxJobID, jobID, err)
	}
	return &awxJob, nil
}

// FindAwxNodesByAwxJobID returns all workflow nodes persisted for the given AWX job
// row (cmp.awx_nodes.awx_job_id), ordered by id.
func (c *Client) FindAwxNodesByAwxJobID(awxJobID int64) ([]AwxNode, error) {
	if awxJobID == 0 {
		return nil, errors.New("AWX job ID cannot be zero")
	}

	var nodes []AwxNode
	err := c.retryOperation(func() error {
		return c.db.Where("awx_job_id = ?", awxJobID).Order("id ASC").Find(&nodes).Error
	})
	if err != nil {
		return nil, fmt.Errorf("failed to load AWX nodes for AWX job %d: %w", awxJobID, err)
	}
	return nodes, nil
}

// FindIncidentsForJob returns all incidents of the given job ordered by creation,
// independent of their status. It is used to list the numbers of previously created
// incidents in the description of a new incident.
func (c *Client) FindIncidentsForJob(jobID int64) ([]JobIncident, error) {
	if jobID == 0 {
		return nil, errors.New("job ID cannot be zero")
	}

	var incidents []JobIncident
	err := c.retryOperation(func() error {
		return c.db.Where("job_id = ?", jobID).Order("id ASC").Find(&incidents).Error
	})
	if err != nil {
		return nil, fmt.Errorf("failed to load incidents for job %d: %w", jobID, err)
	}
	return incidents, nil
}

// hasTerminalAwxStatus reports whether the given AWX status is final, i.e. the
// AWX job has really finished and therefore may carry an end date.
func hasTerminalAwxStatus(status AwxStatus) bool {
	switch status {
	case AwxStatusSuccessful, AwxStatusFailed, AwxStatusError, AwxStatusCanceled:
		return true
	default:
		return false
	}
}

// -----------------------------------------------------------------------------
// CIs of a job (cmp.job_ci)
// -----------------------------------------------------------------------------

// validateJobCi checks the mandatory fields of a job CI row.
func validateJobCi(jobCi *JobCi) error {
	if jobCi == nil {
		return errors.New("job CI cannot be nil")
	}
	if jobCi.JobID == 0 {
		return errors.New("job CI job_id cannot be zero")
	}
	if strings.TrimSpace(jobCi.SnowSysID) == "" {
		return errors.New("job CI snow_sys_id cannot be empty")
	}
	return nil
}

// SaveJobCi inserts a new CI row for a job. Use UpsertJobCi if the row may
// already exist, e.g. when discovery or tagging is retried.
func (c *Client) SaveJobCi(jobCi *JobCi) error {
	if err := validateJobCi(jobCi); err != nil {
		return err
	}
	return c.retryOperation(func() error {
		if err := c.db.Create(jobCi).Error; err != nil {
			return fmt.Errorf("failed to create job CI %q: %w", jobCi.SnowSysID, err)
		}
		return nil
	})
}

// UpdateJobCi writes all columns of an existing job CI row. Nullable fields are
// written as well, so a previously set tagging_error can be cleared again.
func (c *Client) UpdateJobCi(jobCi *JobCi) error {
	if jobCi == nil {
		return errors.New("job CI cannot be nil")
	}
	if jobCi.ID == 0 {
		return errors.New("job CI ID cannot be zero")
	}
	return c.retryOperation(func() error {
		jobCi.UpdatedAt = time.Now().In(berlinLocation)
		jobCi.Version++

		result := c.db.Model(jobCi).
			Select("*").
			Omit("ID", "CreatedAt").
			Updates(jobCi)
		if result.Error != nil {
			return fmt.Errorf("failed to update job CI %d: %w", jobCi.ID, result.Error)
		}
		if result.RowsAffected == 0 {
			return fmt.Errorf("job CI with ID %d not found", jobCi.ID)
		}
		return nil
	})
}

// UpsertJobCi inserts a CI row or updates the existing row with the same
// (job_id, snow_sys_id). Discovery and tagging may run more than once for the
// same job (retries, incident resolution), so the write has to be idempotent.
// On return jobCi contains the persisted row including its ID.
func (c *Client) UpsertJobCi(jobCi *JobCi) error {
	if err := validateJobCi(jobCi); err != nil {
		return err
	}

	jobCi.SnowSysID = strings.TrimSpace(jobCi.SnowSysID)

	now := time.Now().In(berlinLocation)
	err := c.retryOperation(func() error {
		jobCi.UpdatedAt = now
		if jobCi.CreatedAt.IsZero() {
			jobCi.CreatedAt = now
		}
		return c.db.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "job_id"}, {Name: "snow_sys_id"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"tagging_action",
				"snow_name",
				"snow_sys_class",
				"snow_link",
				"appservice_number",
				"updated_at",
			}),
		}).Create(jobCi).Error
	})
	if err != nil {
		return fmt.Errorf("failed to upsert job CI %q: %w", jobCi.SnowSysID, err)
	}

	// On a conflict GORM does not fill the generated ID, so the row is re-read.
	stored, err := c.FindJobCiByJobAndSysID(jobCi.JobID, jobCi.SnowSysID)
	if err != nil {
		return err
	}
	if stored == nil {
		return fmt.Errorf("job CI %q of job %d not found after upsert", jobCi.SnowSysID, jobCi.JobID)
	}
	*jobCi = *stored
	return nil
}

// FindJobCiByJobAndSysID loads the CI row of a job. It returns nil (and no
// error) if the job has no such CI yet.
func (c *Client) FindJobCiByJobAndSysID(jobID int64, sysID string) (*JobCi, error) {
	if c.db == nil {
		return nil, errors.New("no DB client available")
	}
	if jobID == 0 {
		return nil, errors.New("job ID cannot be zero")
	}
	if strings.TrimSpace(sysID) == "" {
		return nil, errors.New("sys_id cannot be empty")
	}

	var jobCi JobCi
	err := c.retryOperation(func() error {
		return c.db.
			Where("job_id = ? AND snow_sys_id = ?", jobID, strings.TrimSpace(sysID)).
			First(&jobCi).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to load CI %q of job %d: %w", sysID, jobID, err)
	}
	return &jobCi, nil
}

// FindJobCisByJobID loads all CIs of a job, ordered by creation.
func (c *Client) FindJobCisByJobID(jobID int64) ([]JobCi, error) {
	if jobID == 0 {
		return nil, errors.New("job ID cannot be zero")
	}

	var jobCis []JobCi
	err := c.retryOperation(func() error {
		return c.db.Where("job_id = ?", jobID).Order("id ASC").Find(&jobCis).Error
	})
	if err != nil {
		return nil, fmt.Errorf("failed to load CIs of job %d: %w", jobID, err)
	}
	return jobCis, nil
}

// pendingJobCiConflict is the conflict target of the pending CI row of a job.
var pendingJobCiConflict = []clause.Column{{Name: "job_id"}, {Name: "snow_sys_id"}}

// FindPendingJobCi returns the pending CI row of a job (empty snow_sys_id) or nil
// if the job has none.
func (c *Client) FindPendingJobCi(jobID int64) (*JobCi, error) {
	if jobID == 0 {
		return nil, errors.New("job ID cannot be zero")
	}

	var jobCi JobCi
	err := c.retryOperation(func() error {
		return c.db.Where("job_id = ? AND snow_sys_id = ?", jobID, PendingSnowSysID).First(&jobCi).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to load pending CI of job %d: %w", jobID, err)
	}
	return &jobCi, nil
}

// EnsurePendingJobCi registers the pending CI row of a job before a discovery is
// started whose CI is reported asynchronously (SERVER quick discovery). An already
// existing pending row is kept unchanged, so its attempt counter survives retries.
func (c *Client) EnsurePendingJobCi(jobID int64, action TaggingAction, sysClass string, appserviceNumber *string) (*JobCi, error) {
	if jobID == 0 {
		return nil, errors.New("job ID cannot be zero")
	}

	now := time.Now().In(berlinLocation)
	class := strings.TrimSpace(sysClass)
	row := &JobCi{
		CreatedAt:        now,
		UpdatedAt:        now,
		JobID:            jobID,
		TaggingAction:    action,
		SnowSysID:        PendingSnowSysID,
		SnowSysClass:     &class,
		TaggingStatus:    TaggingStatusNew,
		DiscoveryStatus:  DiscoveryStatusNew,
		AppserviceNumber: appserviceNumber,
	}
	err := c.retryOperation(func() error {
		return c.db.Clauses(clause.OnConflict{Columns: pendingJobCiConflict, DoNothing: true}).Create(row).Error
	})
	if err != nil {
		return nil, fmt.Errorf("failed to register pending CI of job %d: %w", jobID, err)
	}
	return c.FindPendingJobCi(jobID)
}

// RecordPendingJobCiDiscoveryFailure counts a failed discovery attempt on the pending
// CI row of a job and stores the error. A missing pending row is created with the
// counter set to 1, so no attempt is lost. It returns the new attempt counter.
func (c *Client) RecordPendingJobCiDiscoveryFailure(jobID int64, action TaggingAction, sysClass, errMessage string) (int, error) {
	if jobID == 0 {
		return 0, errors.New("job ID cannot be zero")
	}

	now := time.Now().In(berlinLocation)
	class := strings.TrimSpace(sysClass)
	msg := errMessage
	row := &JobCi{
		CreatedAt:         now,
		UpdatedAt:         now,
		JobID:             jobID,
		TaggingAction:     action,
		SnowSysID:         PendingSnowSysID,
		SnowSysClass:      &class,
		TaggingStatus:     TaggingStatusNew,
		DiscoveryStatus:   DiscoveryStatusFailed,
		DiscoveryAttempts: 1,
		DiscoveryError:    &msg,
	}
	err := c.retryOperation(func() error {
		return c.db.Clauses(clause.OnConflict{
			Columns: pendingJobCiConflict,
			DoUpdates: clause.Assignments(map[string]any{
				"discovery_status":   DiscoveryStatusFailed,
				"discovery_attempts": gorm.Expr("job_ci.discovery_attempts + 1"),
				"discovery_error":    msg,
				"updated_at":         now,
				"version":            gorm.Expr("job_ci.version + 1"),
			}),
		}).Create(row).Error
	})
	if err != nil {
		return 0, fmt.Errorf("failed to record discovery failure of job %d: %w", jobID, err)
	}

	pending, err := c.FindPendingJobCi(jobID)
	if err != nil {
		return 0, err
	}
	if pending == nil {
		return 0, fmt.Errorf("pending CI of job %d not found after recording the failure", jobID)
	}
	return pending.DiscoveryAttempts, nil
}

// CompletePendingJobCiDiscovery turns the pending CI row of a job into the discovered
// CI. If a row with the discovered sys_id already exists (e.g. a repeated callback),
// that row is updated and the pending row is removed. Without a pending row the CI
// is inserted, so a successful discovery is never lost.
func (c *Client) CompletePendingJobCiDiscovery(jobID int64, action TaggingAction, sysClass, sysID, snowName string) error {
	if jobID == 0 {
		return errors.New("job ID cannot be zero")
	}
	sysID = strings.TrimSpace(sysID)
	if sysID == "" {
		return errors.New("sys_id cannot be empty")
	}

	now := time.Now().In(berlinLocation)
	discovered := map[string]any{
		"snow_name":          nilIfEmptyString(snowName),
		"discovery_status":   DiscoveryStatusSuccessful,
		"discovery_attempts": 0,
		"discovery_error":    nil,
		"discovered_at":      now,
		"updated_at":         now,
		"version":            gorm.Expr("version + 1"),
	}

	return c.retryOperation(func() error {
		return c.db.Transaction(func(tx *gorm.DB) error {
			// 1. The CI is already known: update it and drop the pending row.
			result := tx.Model(&JobCi{}).Where("job_id = ? AND snow_sys_id = ?", jobID, sysID).Updates(discovered)
			if result.Error != nil {
				return fmt.Errorf("failed to update discovered CI %q of job %d: %w", sysID, jobID, result.Error)
			}
			if result.RowsAffected > 0 {
				return tx.Where("job_id = ? AND snow_sys_id = ?", jobID, PendingSnowSysID).Delete(&JobCi{}).Error
			}

			// 2. Turn the pending row into the discovered CI.
			withSysID := maps.Clone(discovered)
			withSysID["snow_sys_id"] = sysID
			result = tx.Model(&JobCi{}).Where("job_id = ? AND snow_sys_id = ?", jobID, PendingSnowSysID).Updates(withSysID)
			if result.Error != nil {
				return fmt.Errorf("failed to complete pending CI of job %d: %w", jobID, result.Error)
			}
			if result.RowsAffected > 0 {
				return nil
			}

			// 3. No pending row exists: insert the discovered CI.
			class := strings.TrimSpace(sysClass)
			row := &JobCi{
				CreatedAt:       now,
				UpdatedAt:       now,
				JobID:           jobID,
				TaggingAction:   action,
				SnowSysID:       sysID,
				SnowSysClass:    &class,
				TaggingStatus:   TaggingStatusNew,
				DiscoveryStatus: DiscoveryStatusSuccessful,
				DiscoveredAt:    &now,
			}
			if name := strings.TrimSpace(snowName); name != "" {
				row.SnowName = &name
			}
			if err := tx.Create(row).Error; err != nil {
				return fmt.Errorf("failed to insert discovered CI %q of job %d: %w", sysID, jobID, err)
			}
			return nil
		})
	})
}

// updateJobCiTaggingState sets the tagging result of a single CI row. A successful
// tag resets the attempt counter and stores the tagged timestamp; a failed tag
// increments the counter and stores the error.
func (c *Client) updateJobCiTaggingState(jobCiID int64, status TaggingStatus, errMessage *string) error {
	if jobCiID == 0 {
		return errors.New("job CI ID cannot be zero")
	}

	now := time.Now().In(berlinLocation)
	updates := map[string]any{
		"tagging_status": status,
		"tagging_error":  errMessage,
		"updated_at":     now,
		"version":        gorm.Expr("version + 1"),
	}
	if status == TaggingStatusSuccessful {
		updates["tagged_at"] = now
		updates["tagging_attempts"] = 0
	} else {
		updates["tagging_attempts"] = gorm.Expr("tagging_attempts + 1")
	}

	return c.retryOperation(func() error {
		result := c.db.Model(&JobCi{}).Where("id = ?", jobCiID).Updates(updates)
		if result.Error != nil {
			return fmt.Errorf("failed to update tagging state of job CI %d: %w", jobCiID, result.Error)
		}
		if result.RowsAffected == 0 {
			return fmt.Errorf("job CI with ID %d not found", jobCiID)
		}
		return nil
	})
}

// MarkJobCiTagged records that ServiceNow accepted the tag for the CI.
func (c *Client) MarkJobCiTagged(jobCiID int64) error {
	return c.updateJobCiTaggingState(jobCiID, TaggingStatusSuccessful, nil)
}

// MarkJobCiTaggingFailed records a failed tagging attempt for the CI.
func (c *Client) MarkJobCiTaggingFailed(jobCiID int64, errMessage string) error {
	return c.updateJobCiTaggingState(jobCiID, TaggingStatusFailed, &errMessage)
}

// updateJobCiDiscoveryState sets the discovery result of a single CI row. A
// successful discovery resets the attempt counter; a failed one increments it and
// stores the error.
func (c *Client) updateJobCiDiscoveryState(jobCiID int64, status DiscoveryStatus, errMessage *string) error {
	if jobCiID == 0 {
		return errors.New("job CI ID cannot be zero")
	}

	now := time.Now().In(berlinLocation)
	updates := map[string]any{
		"discovery_status": status,
		"discovery_error":  errMessage,
		"updated_at":       now,
		"version":          gorm.Expr("version + 1"),
	}
	if status == DiscoveryStatusSuccessful {
		updates["discovery_attempts"] = 0
	} else {
		updates["discovery_attempts"] = gorm.Expr("discovery_attempts + 1")
	}

	return c.retryOperation(func() error {
		result := c.db.Model(&JobCi{}).Where("id = ?", jobCiID).Updates(updates)
		if result.Error != nil {
			return fmt.Errorf("failed to update discovery state of job CI %d: %w", jobCiID, result.Error)
		}
		if result.RowsAffected == 0 {
			return fmt.Errorf("job CI with ID %d not found", jobCiID)
		}
		return nil
	})
}

// MarkJobCiDiscovered records that the CI was successfully discovered.
func (c *Client) MarkJobCiDiscovered(jobCiID int64) error {
	return c.updateJobCiDiscoveryState(jobCiID, DiscoveryStatusSuccessful, nil)
}

// ResetJobCiDiscoveryForRetry resets discovery status, attempts and error of all
// CIs of a job which were not discovered successfully, before a retry after an
// incident has been resolved. Successfully discovered CIs keep their state.
func (c *Client) ResetJobCiDiscoveryForRetry(jobID int64) error {
	if jobID == 0 {
		return errors.New("job ID cannot be zero")
	}

	now := time.Now().In(berlinLocation)
	return c.retryOperation(func() error {
		result := c.db.Model(&JobCi{}).
			Where("job_id = ? AND discovery_status <> ?", jobID, DiscoveryStatusSuccessful).
			Updates(map[string]any{
				"discovery_status":   DiscoveryStatusNew,
				"discovery_attempts": 0,
				"discovery_error":    nil,
				"updated_at":         now,
				"version":            gorm.Expr("version + 1"),
			})
		if result.Error != nil {
			return fmt.Errorf("failed to reset discovery state of job %d CIs: %w", jobID, result.Error)
		}
		return nil
	})
}

// ResetJobCiTaggingForRetry resets tagging status, attempts and error of all CIs of
// a job which were not tagged successfully, before a retry after an incident has
// been resolved. Successfully tagged CIs keep their state and tagged_at.
func (c *Client) ResetJobCiTaggingForRetry(jobID int64) error {
	if jobID == 0 {
		return errors.New("job ID cannot be zero")
	}

	now := time.Now().In(berlinLocation)
	return c.retryOperation(func() error {
		result := c.db.Model(&JobCi{}).
			Where("job_id = ? AND tagging_status <> ?", jobID, TaggingStatusSuccessful).
			Updates(map[string]any{
				"tagging_status":   TaggingStatusNew,
				"tagging_attempts": 0,
				"tagging_error":    nil,
				"tagged_at":        nil,
				"updated_at":       now,
				"version":          gorm.Expr("version + 1"),
			})
		if result.Error != nil {
			return fmt.Errorf("failed to reset tagging state of job %d CIs: %w", jobID, result.Error)
		}
		return nil
	})
}
