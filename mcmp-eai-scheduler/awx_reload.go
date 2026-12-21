package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	awx "github.com/euerla/goawx/client"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
)

// errNoAwxJobForLabel is returned when no AWX job carries the MCMP label of a job. It
// means that the AWX template has never been launched successfully (the incident was
// created by a launch error, e.g. the AWX label could not be created). The caller then
// retries the launch instead of waiting for a result which will never appear.
var errNoAwxJobForLabel = errors.New("no AWX job carries the MCMP label")

// errNoNewAwxJob is returned when the newest AWX job carrying the MCMP label is the run
// the resolved incident belonged to. It means that the operator did not start the AWX
// template again, so there is no new result to process. Re-importing the failed run would
// duplicate the row and open incident after incident.
var errNoNewAwxJob = errors.New("no new AWX job was started after the incident")

// mcmpLabelName returns the AWX label which marks all AWX jobs belonging to the given
// MCMP job. The label is stored on the job when it is launched; the fallback keeps the
// reload working for jobs whose label name was not persisted.
func mcmpLabelName(job *db.Job) string {
	if job != nil && job.AwxMcmpLabelName != nil {
		if name := strings.TrimSpace(*job.AwxMcmpLabelName); name != "" {
			return name
		}
	}
	if job == nil {
		return ""
	}
	return fmt.Sprintf("MCMP_JOB_%d", job.ID)
}

// findWorkflowJobIDsByLabel returns all AWX workflow job IDs carrying the given
// label, ordered ascending by ID (oldest run first). The order matters for
// reconstructing the node history, because a relaunched workflow ("Relaunch from
// failed") only executes the previously failed nodes; all other nodes reference
// their last successful run.
func findWorkflowJobIDsByLabel(awxClient *awx.AWX, labelName string) ([]int64, error) {
	if awxClient == nil {
		return nil, errors.New("AWX client must not be nil")
	}
	if strings.TrimSpace(labelName) == "" {
		return nil, errors.New("MCMP label name must not be empty")
	}

	params := map[string]string{
		"page_size": "100",
	}
	workflowJobs, err := awxClient.WorkflowJobService.FindWorkflowJobsByLabelName(labelName, params)
	if err != nil {
		return nil, fmt.Errorf("failed to read workflow jobs with label %q: %w", labelName, err)
	}

	ids := make([]int64, 0, len(workflowJobs))
	for _, workflowJob := range workflowJobs {
		ids = append(ids, int64(workflowJob.ID))
	}
	// AWX may ignore the ordering for some filter combinations, so sort explicitly.
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, nil
}

// findNewestAwxJobID returns the ID of the newest AWX job carrying the given MCMP label.
// Depending on the template type of the MCMP job either the AWX job index or the AWX
// workflow job index is queried. 0 is returned if no job carries the label.
func findNewestAwxJobID(awxClient *awx.AWX, templateType db.AwxTemplateType, labelName string) (int64, error) {
	if awxClient == nil {
		return 0, errors.New("AWX client must not be nil")
	}
	if strings.TrimSpace(labelName) == "" {
		return 0, errors.New("MCMP label name must not be empty")
	}

	// The newest job carries the highest ID, so the list is requested in descending
	// order. The maximum is still calculated over all returned entries, because AWX may
	// ignore the ordering for some filter combinations.
	params := map[string]string{
		"order_by":  "-id",
		"page_size": "100",
	}

	switch templateType {
	case db.AwxTemplateTypeWorkflow:
		workflowJobs, err := awxClient.WorkflowJobService.FindWorkflowJobsByLabelName(labelName, params)
		if err != nil {
			return 0, fmt.Errorf("failed to read workflow jobs with label %q: %w", labelName, err)
		}
		var newestID int64
		for _, workflowJob := range workflowJobs {
			if id := int64(workflowJob.ID); id > newestID {
				newestID = id
			}
		}
		return newestID, nil

	default:
		jobs, err := awxClient.JobService.FindJobsByLabelName(labelName, params)
		if err != nil {
			return 0, fmt.Errorf("failed to read jobs with label %q: %w", labelName, err)
		}
		var newestID int64
		for _, awxJob := range jobs {
			if id := int64(awxJob.ID); id > newestID {
				newestID = id
			}
		}
		return newestID, nil
	}
}

// setAwxJobLink stores the AWX web UI link of an imported job on the record. The link is
// not part of the AWX response, so it has to be built from the configured endpoint.
func setAwxJobLink(job *db.Job, awxJob *db.AwxJob) {
	if job == nil || awxJob == nil || awxJob.AwxJobID == nil {
		return
	}

	var (
		link *string
		err  error
	)
	if job.AwxTemplateType == db.AwxTemplateTypeWorkflow {
		link, err = getAwxWorkflowJobURL(job.Awx.ApiEndpoint, int(*awxJob.AwxJobID))
	} else {
		link, err = getAwxJobURL(job.Awx.ApiEndpoint, int(*awxJob.AwxJobID))
	}
	if err != nil {
		logger.Warn("failed to create awx job url", "id", job.ID, "error", err)
		return
	}
	awxJob.AwxJobLink = link
}

// findIncidentAwxJobID returns the AWX job ID (the ID within AWX, not the row ID of
// cmp.awx_job) the latest AWX incident of the given job belonged to. 0 is returned if the
// incident does not carry a reference, which is the case for incidents created before the
// column existed; the caller then falls back to the previous heuristic.
func findIncidentAwxJobID(mcmpClient *db.Client, jobID int64) (int64, error) {
	incident, err := mcmpClient.FindLatestAwxIncidentForJob(jobID)
	if err != nil {
		return 0, err
	}
	if incident == nil || incident.AwxJobID == nil {
		return 0, nil
	}

	awxJob, err := mcmpClient.FindAwxJobByID(*incident.AwxJobID)
	if err != nil {
		// The row can be gone if the job was deleted in the meantime (ON DELETE SET NULL
		// normally prevents that). Fall back to the heuristic instead of blocking the job.
		logger.Warn("Failed to load the AWX job referenced by the incident. Falling back to the error heuristic",
			"id", jobID, "awxJobDbId", *incident.AwxJobID, "error", err)
		return 0, nil
	}
	if awxJob == nil || awxJob.AwxJobID == nil {
		return 0, nil
	}
	return *awxJob.AwxJobID, nil
}

// reloadLatestAwxJob re-reads all AWX jobs which carry the MCMP label of the given job,
// imports the newest one (the one with the highest AWX job ID) into cmp.awx_job and
// cmp.awx_nodes and returns it.
//
// The import is used after a ServiceNow incident has been resolved successfully: the
// operator may have fixed the error and started the AWX template again, so the AWX job
// which originally failed is no longer the current result of the MCMP job.
//
// The relation job -> awx_job is 1:n, so a new cmp.awx_job row is created for a NEW AWX
// job. The record of the failed run stays unchanged as a historical entry; all queries
// use "ORDER BY id DESC" and therefore automatically select the imported (newest) row,
// including its return values.
//
// Guard rails:
//   - The newest AWX job must be newer than the AWX job the resolved incident belonged
//     to. Otherwise the operator did not relaunch the template and re-importing the
//     failed run would open incident after incident (errNoNewAwxJob).
//   - An AWX job which has already been imported by an interrupted attempt is reused
//     instead of creating a duplicate row.
func reloadLatestAwxJob(mcmpClient *db.Client, awxClients map[int64]*awxClientConfig, job *db.Job) (*db.AwxJob, error) {
	if job == nil {
		return nil, errors.New("job must not be nil")
	}
	if job.AwxID == nil || *job.AwxID == 0 {
		return nil, fmt.Errorf("AWX ID is not configured for job %d", job.ID)
	}
	awxInstance, ok := awxClients[job.Awx.ID]
	if !ok {
		return nil, fmt.Errorf("AWX Client is not enabled or not configured. Job ID %d", job.ID)
	}
	awxClient, err := awxInstance.Client()
	if err != nil {
		return nil, fmt.Errorf("AWX Client for job %d could not be created: %w", job.ID, err)
	}

	labelName := mcmpLabelName(job)
	awxJobID, err := findNewestAwxJobID(awxClient, job.AwxTemplateType, labelName)
	if err != nil {
		return nil, err
	}
	if awxJobID == 0 {
		// No AWX job carries the label: the incident must have been created by a launch
		// error. The launch has to be retried instead of waiting for a result.
		return nil, fmt.Errorf("%w %q for job %d", errNoAwxJobForLabel, labelName, job.ID)
	}

	// Determine the AWX job the resolved incident belonged to. The reference is stored in
	// cmp.job_incident.awx_job_id, so the check does not depend on heuristics such as
	// "the record has an awx_error set".
	incidentAwxJobID, err := findIncidentAwxJobID(mcmpClient, job.ID)
	if err != nil {
		return nil, err
	}

	existing, err := mcmpClient.FindAwxJobByJobAndAwxJobID(job.ID, awxJobID)
	if err != nil {
		return nil, err
	}

	switch {
	case incidentAwxJobID != 0:
		if awxJobID <= incidentAwxJobID {
			return nil, fmt.Errorf(
				"%w: newest AWX job is %d, the resolved incident belonged to AWX job %d",
				errNoNewAwxJob, awxJobID, incidentAwxJobID,
			)
		}
	case existing != nil && existing.AwxError != nil:
		// Fallback for incidents created before cmp.job_incident.awx_job_id existed: the
		// newest AWX job was already imported and failed, so no new run was started.
		return nil, fmt.Errorf(
			"%w: newest AWX job %d with the MCMP label %q is the run which already failed",
			errNoNewAwxJob, awxJobID, labelName,
		)
	}

	logger.Info("  -> Re-importing newest AWX job after incident resolution",
		"id", job.ID, "label", labelName, "awxId", awxJobID)

	ctx := context.Background()
	fresh, err := readAwxJob(ctx, awxClient, job.AwxTemplateType, awxJobID, job.Awx.ApiEndpoint)
	if err != nil {
		return nil, fmt.Errorf("failed to read AWX job %d: %w", awxJobID, err)
	}
	fresh.JobID = job.ID
	setAwxJobLink(job, fresh)

	if existing != nil {
		// Reuse the row of the interrupted import. It belongs to a new run, so updating
		// it is allowed - only the record of the failed run must stay untouched.
		fresh.ID = existing.ID
		if err := mcmpClient.UpdateAwxJob(fresh); err != nil {
			return nil, fmt.Errorf("failed to update AWX job %d: %w", awxJobID, err)
		}
	} else if err := mcmpClient.SaveAwxJob(fresh); err != nil {
		return nil, fmt.Errorf("failed to save AWX job %d: %w", awxJobID, err)
	}

	// Workflow jobs consist of several nodes. They are imported as well (upsert keyed by
	// awx job and node ID), so that a still running workflow already exposes its nodes and
	// a repeated import does not create duplicates.
	if job.AwxTemplateType == db.AwxTemplateTypeWorkflow {
		// Reconstruct the full node history after "Relaunch from failed": a relaunched
		// workflow only executes the previously failed nodes, so the data of all
		// successful nodes has to be taken from the older runs of the same label.
		allWorkflowJobIDs, err := findWorkflowJobIDsByLabel(awxClient, labelName)
		if err != nil {
			return nil, err
		}
		var previousWorkflowJobIDs []int64
		for _, id := range allWorkflowJobIDs {
			if id < awxJobID {
				previousWorkflowJobIDs = append(previousWorkflowJobIDs, id)
			}
		}

		if err := syncWorkflowNodes(ctx, awxClient, mcmpClient, job, fresh, previousWorkflowJobIDs); err != nil {
			return nil, fmt.Errorf("failed to import the nodes of AWX job %d: %w", awxJobID, err)
		}
	}

	return fresh, nil
}

// adoptReloadedAwxJob makes the re-imported AWX job the result of the MCMP job. A job
// which is still running is polled like a freshly started one; a finished job is
// processed immediately, so that the following phases continue with its return values.
// A failed (or logically failed) run is reported through a new incident.
func adoptReloadedAwxJob(callbackURLIncident string, mcmpClient *db.Client, snowClients map[int64]*snowClient, job *db.Job, awxJob *db.AwxJob) error {
	if job == nil || awxJob == nil {
		return errors.New("job and AWX job must not be nil")
	}

	if isAwxJobRunning(awxJob) {
		// The AWX template was started again and is still running: continue with the
		// regular polling of the (newest) AWX job. Clearing the estimated runtime
		// prevents the estimated-runtime poll delay from stalling the freshly adopted
		// run (Restrisiko 4).
		job.Status = db.JobStatusAwxRunning
		job.AwxStatus = db.AwxStatusRunning
		job.AwxEstimatedRuntime = nil
		return mcmpClient.UpdateJob(job)
	}

	switch job.AwxTemplateType {
	case db.AwxTemplateTypeWorkflow:
		// The nodes were already synced by reloadLatestAwxJob. Only apply the final
		// status here to avoid a second syncWorkflowNodes AWX-API round (Restrisiko 3).
		if err := applyAwxJobStatusWorkflow(mcmpClient, job, awxJob); err != nil {
			return err
		}
	default:
		if err := processAwxJobStatusTemplate(mcmpClient, job, awxJob); err != nil {
			return err
		}
	}

	processErr := validateAndMarkAwxReturnData(mcmpClient, job, awxJob)

	// A job which is still failing (or whose return data is incomplete) opens a new
	// incident, so the operator sees that the fix did not lead to a usable AWX result.
	handleAwxJobStatusIncident(callbackURLIncident, mcmpClient, snowClients, job, awxJob, processErr)
	return nil
}
