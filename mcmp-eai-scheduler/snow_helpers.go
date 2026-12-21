package main

import (
	"errors"
	"fmt"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/snow"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
)

var (
	errSnowIDNotConfigured  = errors.New("service now ID is not configured")
	errSnowClientNotEnabled = errors.New("service now Client is not enabled")
)

// isMissingSnowClientError reports whether the given error means that the ServiceNow
// client of a job is currently unusable because its configuration is missing or
// disabled. The error is temporary: it disappears once the configuration is enabled.
func isMissingSnowClientError(err error) bool {
	return errors.Is(err, errSnowIDNotConfigured) || errors.Is(err, errSnowClientNotEnabled)
}

// snowClientForJob returns the configuration of the ServiceNow client which is used for
// the given job. It returns an error if the job's Snow ID is not set or if the
// corresponding client is not enabled.
func snowClientForJob(snowClients map[int64]*snowClient, job *db.Job) (*snowClient, error) {
	if job.SnowID == nil || *job.SnowID == 0 {
		return nil, fmt.Errorf("%w for job id %d", errSnowIDNotConfigured, job.ID)
	}
	client, ok := snowClients[*job.SnowID]
	if !ok {
		return nil, fmt.Errorf("%w for job id %d", errSnowClientNotEnabled, job.ID)
	}
	return client, nil
}

// findSnowClient is the error-free variant of snowClientForJob. It is used where a
// missing client must not skip the job (the change ticket budget), because the missing
// configuration is reported later by createSnowChangeTicket.
func findSnowClient(snowClients map[int64]*snowClient, job *db.Job) *snowClient {
	client, err := snowClientForJob(snowClients, job)
	if err != nil {
		return nil
	}
	return client
}

// getSnowClientForJob retrieves the ServiceNow client for the specified job. The client
// of an instance is created on the first call which needs it.
func getSnowClientForJob(snowClients map[int64]*snowClient, job *db.Job) (*snow.Client, error) {
	config, err := snowClientForJob(snowClients, job)
	if err != nil {
		return nil, err
	}
	return config.Client()
}
