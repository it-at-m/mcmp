package main

import (
	"net/http"
	"sync"

	awx "github.com/euerla/goawx/client"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
)

// defaultMaxAwxJobsPerMinute is used when cmp.config_awx does not provide a usable
// MaxJobsPerMinute value (the column itself is NOT NULL with the default 20).
const defaultMaxAwxJobsPerMinute = 20

// awxUserAgent is sent with every request so AWX logs can attribute traffic to the
// mcmp-eai-scheduler instead of the Go default "Go-http-client/1.1".
const awxUserAgent = "MCMP-http-client/1.1"

// userAgentTransport sets the User-Agent header on outgoing requests.
type userAgentTransport struct {
	base      http.RoundTripper
	userAgent string
}

func (t *userAgentTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req.Header.Set("User-Agent", t.userAgent)
	return t.base.RoundTrip(req)
}

// newAwxHTTPClient returns the http.Client used for AWX API calls.
func newAwxHTTPClient() *http.Client {
	return &http.Client{
		Transport: &userAgentTransport{
			base:      http.DefaultTransport,
			userAgent: awxUserAgent,
		},
	}
}

// awxClientConfig bundles one cmp.config_awx row for a single scheduler run.
//
// Both the AWX client and its job limit are created lazily on first use, so an instance
// without a job in this run neither opens a connection nor triggers the capacity query.
// The limit is cached, so the free capacity is evaluated exactly once per run.
//
// NOTE: the AWX client is deliberately NOT embedded anymore (an embedded nil pointer
// would panic on the first promoted field access). Use Client() instead.
type awxClientConfig struct {
	id                      int64 // cmp.config_awx ID, used for logging
	endpoint                string
	username                string
	password                string
	organizationID          int                // AWX organisation owning the templates and labels
	selfTestTemplateID      *int               // job or workflow template ID used for self-tests (nil if not configured)
	selfTestTemplateType    db.AwxTemplateType // whether the self-test template is a job or workflow template
	selfTestEnabled         bool               // whether the self-test is enabled for this instance
	debug                   bool
	maxJobsPerMinute        int
	capacityGreedinessPct   int
	syntheticPerJobCapacity int

	once      sync.Once
	client    *awx.AWX
	clientErr error

	// selfTestOnce guards the self-test so it runs at most once per scheduler run.
	selfTestOnce sync.Once
	selfTestErr  error

	limitOnce sync.Once
	jobLimit  int

	createdAwxJobs int
}

// Client returns the AWX client of the instance, creating it on first use.
func (c *awxClientConfig) Client() (*awx.AWX, error) {
	c.once.Do(func() {
		c.client, c.clientErr = awx.NewAWXWithLogger(c.endpoint, c.username, c.password, newAwxHTTPClient(), c.debug, logger)
		if c.clientErr != nil {
			logger.Warn("Failed to create AWX client", "awxId", c.id, "error", c.clientErr)
			return
		}
		logger.DebugPrintf("Created AWX client for client ID: %d", c.id)
	})
	return c.client, c.clientErr
}

// jobLimitFor returns how many AWX jobs may be started in the current run for this
// instance:
//
//	min(MaxJobsPerMinute, bulkLaunchCapacity(capacity, consumed, ...))
//
// The capacity is read from AWX on the first call and cached afterwards. When the
// capacity cannot be read or is not configured, MaxJobsPerMinute is used unchanged: it
// is an explicit limit of the instance and keeps the scheduler working when AWX is
// temporarily unavailable.
func (c *awxClientConfig) jobLimitFor() int {
	c.limitOnce.Do(func() {
		limit := c.maxJobsPerMinute
		if limit <= 0 {
			limit = defaultMaxAwxJobsPerMinute
			logger.DebugPrintf("MaxJobsPerMinute of AWX client %d is not configured or invalid, using default: %d", c.id, limit)
		}

		// Without usable capacity values the client is not needed for the limit, so it
		// is not created here.
		if c.capacityGreedinessPct <= 0 || c.syntheticPerJobCapacity <= 0 {
			logger.Warn("Capacity values of the AWX client are not configured or invalid. Falling back to MaxJobsPerMinute",
				"awxId", c.id,
				"maxJobsPerMinute", limit,
				"capacityGreedinessPct", c.capacityGreedinessPct,
				"syntheticPerJobCapacity", c.syntheticPerJobCapacity,
			)
			c.jobLimit = limit
			return
		}

		client, err := c.Client()
		if err != nil {
			logger.Warn("Failed to create the AWX client for the capacity check. Falling back to MaxJobsPerMinute",
				"awxId", c.id, "maxJobsPerMinute", limit, "error", err)
			c.jobLimit = limit
			return
		}

		capacity, consumed, err := readAwxCapacity(client)
		if err != nil {
			logger.Warn("Failed to read the AWX capacity. Falling back to MaxJobsPerMinute",
				"awxId", c.id, "maxJobsPerMinute", limit, "error", err)
			c.jobLimit = limit
			return
		}

		calculated := bulkLaunchCapacity(capacity, consumed, c.capacityGreedinessPct, c.syntheticPerJobCapacity)
		if calculated < limit {
			limit = calculated
		}
		c.jobLimit = limit

		logger.Info("  -> Evaluated AWX job limit",
			"awxId", c.id,
			"capacity", capacity,
			"consumedCapacity", consumed,
			"maxJobsPerMinute", c.maxJobsPerMinute,
			"capacityGreedinessPct", c.capacityGreedinessPct,
			"syntheticPerJobCapacity", c.syntheticPerJobCapacity,
			"calculatedBulkLaunchCapacity", calculated,
			"limit", limit,
		)
	})
	return c.jobLimit
}

// allowAwxJob reports whether another AWX job may be started for this instance in the
// current run. The caller decides what to do when the budget is exhausted (the job is
// skipped and retried on the next run).
func (c *awxClientConfig) allowAwxJob() bool {
	return c.createdAwxJobs < c.jobLimitFor()
}

// recordAwxJob counts an AWX job which was actually started and returns the new counter
// value for logging.
func (c *awxClientConfig) recordAwxJob() int {
	c.createdAwxJobs++
	return c.createdAwxJobs
}

// awxClientForJob returns the handle of the AWX instance configured for the job, or nil
// if the job selects no configured instance. The foreign key is used instead of the
// embedded association, so the budget also applies when the Awx relation was not
// preloaded.
func awxClientForJob(awxClients map[int64]*awxClientConfig, job *db.Job) *awxClientConfig {
	if job.AwxID == nil || *job.AwxID == 0 {
		return nil
	}
	return awxClients[*job.AwxID]
}
