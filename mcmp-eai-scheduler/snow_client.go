package main

import (
	"sync"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/snow"
)

// defaultMaxSnowJobsPerMinute is used when cmp.config_snow does not provide a usable
// MaxJobsPerMinute value (the column itself is NOT NULL with the default 20).
const defaultMaxSnowJobsPerMinute = 20

// snowClient bundles one cmp.config_snow row for a single scheduler run.
//
// The ServiceNow client is created lazily on first use, so a run which has no job for
// this instance never opens an OAuth connection. A broken configuration is cached and
// therefore reported for every job which needs the client, instead of silently
// disappearing at startup.
//
// It also carries the change ticket budget of the instance, so the client map, the
// limits and the per-run counter cannot drift apart anymore.
type snowClient struct {
	id               int64 // cmp.config_snow ID, used for logging
	config           snow.ClientConfig
	maxJobsPerMinute int

	once      sync.Once
	client    *snow.Client
	clientErr error

	createdChangeTickets int
}

// Client returns the ServiceNow client of the instance, creating it on first use.
func (c *snowClient) Client() (*snow.Client, error) {
	c.once.Do(func() {
		c.client, c.clientErr = snow.NewClient(c.config)
		if c.clientErr != nil {
			logger.Warn("Failed to create ServiceNow client", "snowId", c.id, "error", c.clientErr)
			return
		}
		logger.DebugPrintf("Created ServiceNow client for client ID: %d (maxJobsPerMinute: %d)", c.id, c.maxJobsPerMinute)
	})
	return c.client, c.clientErr
}

// allowChangeTicket reports whether another change ticket may be created for this
// instance in the current run. The caller decides what to do when the budget is
// exhausted (the job is skipped and retried on the next run).
func (c *snowClient) allowChangeTicket() bool {
	return c.createdChangeTickets < c.maxJobsPerMinute
}

// recordChangeTicket counts a change ticket which ServiceNow actually accepted and
// returns the new counter value for logging.
func (c *snowClient) recordChangeTicket() int {
	c.createdChangeTickets++
	return c.createdChangeTickets
}
