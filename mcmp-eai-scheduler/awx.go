package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	awx "github.com/euerla/goawx/client"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
)

var changeRegex = regexp.MustCompile(`(?i)\${CHANGE}`)

type JobUpdater interface {
	UpdateJob(job *db.Job) error
	SaveAwxJob(awxJob *db.AwxJob) error
	UpdateAwxJob(awxJob *db.AwxJob) error
	SaveAwxNode(node *db.AwxNode) error
}

// awxResponseDecodeErrorMarker is part of the error text returned by the AWX
// client when the HTTP response body does not match the expected schema.
const awxResponseDecodeErrorMarker = "could not decode response body"

// awxDecodeErrorBody returns the raw response body attached to an AWX client
// decode error. It returns "" when the body is not available, so the incident
// text simply omits the "AWX-Antwort" line in that case.
func awxDecodeErrorBody(err error) string {
	if err == nil {
		return ""
	}
	var decodeErr *awx.DecodeError
	if errors.As(err, &decodeErr) {
		return decodeErr.Body
	}
	return ""
}

// awxResponseDecodeErrorMarker is kept as a fallback for client versions which
// still return the decode failure as a plain error string.
func isPermanentAwxClientError(err error) bool {
	if err == nil {
		return false
	}

	// The AWX client wraps schema mismatches in a typed DecodeError and keeps it in
	// the error chain (see getAskLabelsOnLaunch). Detecting the type is more robust
	// than matching the message text.
	var decodeErr *awx.DecodeError
	if errors.As(err, &decodeErr) {
		return true
	}

	return strings.Contains(err.Error(), awxResponseDecodeErrorMarker)
}

// awxLabelsNotAllowedMarker is part of the error text returned by the AWX client
// when labels are passed to a launch but the template does not allow setting them
// on launch (ask_labels_on_launch is false). The client checks this before sending
// the launch request, so no AWX job was started.
const awxLabelsNotAllowedMarker = "labels cannot be set on launch"

// isAwxLabelsNotAllowedError reports whether a launch failed because labels cannot be
// set on launch for the template. Retrying the launch cannot succeed until the option
// "Prompt on launch" for labels is enabled on the template, so the error is permanent.
func isAwxLabelsNotAllowedError(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), awxLabelsNotAllowedMarker)
}

// isTemporaryAwxError reports whether an AWX error is transient and the operation
// should be retried on the next scheduler run. It mirrors the classification of
// handleAwxLaunchError: 3xx/4xx responses and schema mismatches are permanent, while
// 5xx responses (e.g. 504 Gateway Time-out) and network errors are temporary.
func isTemporaryAwxError(err error) bool {
	if err == nil {
		return false
	}
	if isPermanentAwxClientError(err) {
		return false
	}
	var awxErr *awx.AWXError
	if errors.As(err, &awxErr) {
		return awxErr.StatusCode < 300 || awxErr.StatusCode >= 500
	}
	// Unexpected errors (network, DNS, timeouts, ...) are temporary.
	return true
}

type PermanentLaunchError struct {
	StatusCode int
	Message    string
	// ResponseBody contains the raw AWX response body when the client exposes it.
	// The AWX client keeps the excerpt already length-limited, so it can be added
	// to the incident text without further truncation.
	ResponseBody string
	Err          error
	// LabelsNotAllowed marks a launch which was rejected because the template does
	// not allow setting labels on launch (ask_labels_on_launch is false). No AWX job
	// was started in this case.
	LabelsNotAllowed bool
}

func (e *PermanentLaunchError) Error() string {
	if e.StatusCode == 0 {
		return fmt.Sprintf("AWX launch failed permanently: %s", e.Message)
	}
	return fmt.Sprintf("AWX launch failed permanently (HTTP %d): %s", e.StatusCode, e.Message)
}

func (e *PermanentLaunchError) Unwrap() error {
	return e.Err
}

// waitForAwxEnablement moves the job into the waiting state which is used when the AWX
// instance of the job is disabled or its client cannot be created.
func waitForAwxEnablement(mcmpClient *db.Client, job *db.Job) error {
	if job.Status == db.JobStatusWaitingForAwxEnablement && job.AwxStatus == db.AwxStatusWaitingForAwxEnablement {
		return nil
	}
	job.Status = db.JobStatusWaitingForAwxEnablement
	job.AwxStatus = db.AwxStatusWaitingForAwxEnablement
	return mcmpClient.UpdateJob(job)
}

func createAwxJob(mcmpClient *db.Client, awxClients map[int64]*awxClientConfig, snowClients map[int64]*snowClient, callbackURLIncident string, job *db.Job) error {
	logger.DebugPrintf("START - create awx job\n")
	if !job.AwxJobEnabled {
		logger.Info("Job is not a awx job. Skipping creation of awx job.", "id", job.ID)
		job.AwxStatus = db.AwxStatusSkipped
		job.Status = db.JobStatusAwxCompleted
		err := mcmpClient.UpdateJob(job)
		if err != nil {
			logger.Error("Failed to update job", "id", job.ID, "error", err)
		}
		return nil
	}
	if job.AwxID == nil || *job.AwxID == 0 {
		logger.Info("Awx ID is not configured for job. Skipping creation of awx job.", "id", job.ID)
		if job.Status != db.JobStatusWaitingForAwxConfiguration {
			job.Status = db.JobStatusWaitingForAwxConfiguration
			err := mcmpClient.UpdateJob(job)
			if err != nil {
				logger.Error("Failed to update job", "id", job.ID, "error", err)
			}
		}
		return nil
	}

	awxInstance, ok := awxClients[job.Awx.ID]
	if !ok {
		logger.Info("AWX Client is not enabled for job. Skipping creation of awx job.", "id", job.ID)
		if err := waitForAwxEnablement(mcmpClient, job); err != nil {
			logger.Error("Failed to update job", "id", job.ID, "error", err)
		}
		return nil
	}

	// The client is created on first use. A broken cmp.config_awx row is reported the
	// same way as a disabled instance, so the job waits for enablement instead of
	// aborting the whole scheduler run.
	awxClient, clientErr := awxInstance.Client()
	if clientErr != nil {
		logger.Info("AWX Client could not be created for job. Skipping creation of awx job.", "id", job.ID, "error", clientErr)
		if err := waitForAwxEnablement(mcmpClient, job); err != nil {
			logger.Error("Failed to update job", "id", job.ID, "error", err)
		}
		return nil
	}
	logger.DebugPrintf("create awx job %+v\n", job)
	if job.AwxTemplateID == nil || *job.AwxTemplateID == 0 {
		logger.Info("Awx template ID is not configured for job. Skipping creation of awx job.", "id", job.ID)
		if job.Status != db.JobStatusWaitingForAwxConfiguration {
			job.Status = db.JobStatusWaitingForAwxConfiguration
			if err := mcmpClient.UpdateJob(job); err != nil {
				logger.Error("Failed to update job", "id", job.ID, "error", err)
			}
		}
		return nil
	}
	jobTemplateID := *job.AwxTemplateID
	data := make(map[string]interface{})
	params := make(map[string]string)
	awxLabelIDs := make([]int, 0)
	mcmpVars := map[string]interface{}{
		"job_id": job.ID,
	}
	additionalExtraVars := map[string]interface{}{
		"mcmp": mcmpVars,
	}

	if job.User != nil && job.User.Username != "" {
		mcmpVars["requesting_user"] = job.User.Username
	}

	if job.Server != nil {
		serverVars := make(map[string]string)
		mcmpVars["server"] = serverVars
		if job.Server.FQDN != nil && *job.Server.FQDN != "" {
			serverVars["fqdn"] = *job.Server.FQDN
		} else {
			logger.Warn("Server has no FQDN, extra_var mcmp.server.fqdn is not set", "jobId", job.ID, "serverId", job.Server.ID)
		}
	}

	if job.ChangeNumber != nil && *job.ChangeNumber != "" && job.ChangeLink != nil && *job.ChangeLink != "" {
		snowTickets := []map[string]interface{}{
			{
				"kind": "change",
				"id":   *job.ChangeNumber,
				"url":  *job.ChangeLink,
			},
		}
		mcmpVars["ticket_refs"] = map[string]interface{}{
			"snow": snowTickets,
		}
	}
	if job.AwxInventoryID != nil && *job.AwxInventoryID != 0 {
		data["inventory_id"] = *job.AwxInventoryID
	}
	if job.AwxCredentials != nil && *job.AwxCredentials != "" {
		values, err := parseStringToIntSlice(*job.AwxCredentials)
		if err == nil {
			data["credentials"] = values
		} else {
			logger.Warn("failed to parse credentials", "jobId", job.ID, "credentials", *job.AwxCredentials, "error", err)
		}
	}
	if job.AwxJobType != nil && *job.AwxJobType != "" {
		data["job_type"] = *job.AwxJobType
	}
	if job.AwxLimit != nil && *job.AwxLimit != "" {
		data["limit"] = *job.AwxLimit
	}
	if job.AwxJobTags != nil && *job.AwxJobTags != "" {
		data["job_tags"] = *job.AwxJobTags
	}
	if job.AwxSkipTags != nil && *job.AwxSkipTags != "" {
		data["skip_tags"] = *job.AwxSkipTags
	}
	if job.AwxExtraVars != nil && *job.AwxExtraVars != "" {
		extraVars := *job.AwxExtraVars
		// Replaces all placeholders ${CHANGE} in AwxExtraVars with the ServiceNow ticket number.
		if job.ChangeNumber != nil && *job.ChangeNumber != "" {
			extraVars = changeRegex.ReplaceAllString(extraVars, *job.ChangeNumber)
		}
		mergedVars, err := mergeExtraVars(extraVars, additionalExtraVars)
		if err != nil {
			return err
		}

		data["extra_vars"] = mergedVars
	} else {
		// Convert map to JSON string
		jsonBytes, err := json.Marshal(additionalExtraVars)
		if err != nil {
			return fmt.Errorf("fehler beim Konvertieren der extra_vars zu JSON: %v", err)
		}
		data["extra_vars"] = string(jsonBytes)
	}
	if job.AwxSCMBranch != nil && *job.AwxSCMBranch != "" {
		data["scm_branch"] = *job.AwxSCMBranch
	}
	if job.AwxVerbosity != nil && *job.AwxVerbosity != 0 {
		data["verbosity"] = *job.AwxVerbosity
	}
	if job.AwxTimeout != nil && *job.AwxTimeout != 0 {
		data["timeout"] = *job.AwxTimeout
	}
	if job.AwxForks != nil && *job.AwxForks != 0 {
		data["forks"] = *job.AwxForks
	}
	if job.AwxJobSliceCount != nil && *job.AwxJobSliceCount != 0 {
		data["job_slice_count"] = *job.AwxJobSliceCount
	}
	if job.AwxExecutionEnvironment != nil && *job.AwxExecutionEnvironment != 0 {
		data["execution_environment"] = *job.AwxExecutionEnvironment
	}
	if job.AwxInstanceGroups != nil && *job.AwxInstanceGroups != "" {
		values, err := parseStringToIntSlice(*job.AwxInstanceGroups)
		if err == nil {
			data["instance_groups"] = values
		} else {
			logger.Warn("failed to parse instance groups", "jobId", job.ID, "groups", *job.AwxInstanceGroups, "error", err)
		}
	}
	if job.AwxLabels != nil && *job.AwxLabels != "" {
		values, err := parseStringToIntSlice(*job.AwxLabels)
		if err == nil {
			awxLabelIDs = appendUniqueInts(awxLabelIDs, values...)
		} else {
			logger.Warn("failed to parse labels", "jobId", job.ID, "labels", *job.AwxLabels, "error", err)
		}
	}

	// Create a label for the MCMP job before the AWX job is started.
	mcmpLabelName := fmt.Sprintf("MCMP_JOB_%d", job.ID)
	label, err := awxClient.LabelService.GetOrCreateLabel(mcmpLabelName, awxInstance.organizationID)
	if err != nil {
		// A 5xx response (e.g. 504 Gateway Time-out) or a network error is transient:
		// the label creation is retried on the next scheduler run instead of failing
		// the job and opening a ServiceNow incident.
		if isTemporaryAwxError(err) {
			logger.Warn("Temporary error creating AWX label for job. Will retry on next run",
				"id", job.ID, "label", mcmpLabelName, "organizationId", awxInstance.organizationID, "error", err)
			return fmt.Errorf("failed to get or create AWX label %q: %w", mcmpLabelName, err)
		}

		errMsg := fmt.Sprintf("Das AWX-Label %q konnte im AWX nicht angelegt werden: %v", mcmpLabelName, err)
		logger.Error("Failed to get or create AWX label for job", "id", job.ID, "label", mcmpLabelName, "organizationId", awxInstance.organizationID, "error", err)

		failedAwxJob := &db.AwxJob{
			JobID:              job.ID,
			AwxJobStatus:       db.AwxStatusFailed,
			AwxError:           &errMsg,
			AwxJobErrorMessage: &errMsg,
		}
		if saveErr := mcmpClient.SaveAwxJob(failedAwxJob); saveErr != nil {
			logger.Error("Failed to save failed AWX job record", "id", job.ID, "error", saveErr)
		}

		summary := fmt.Sprintf("Das AWX-Label %q konnte im AWX nicht angelegt werden: %v", mcmpLabelName, err)
		details := fmt.Sprintf("AWX-Label: %s\nAWX-Organisation-ID: %d\nUrsache: %v", mcmpLabelName, awxInstance.organizationID, err)
		hint := "Bitte prüfen Sie die AWX-Konfiguration und die Berechtigungen des technischen AWX-Benutzers zum Anlegen von Labels."

		// No AWX job exists yet, so there is no workflow organisation to derive an
		// owner team from: the incident is assigned to the default owner team.
		if job.CreateIncidents && handleAwxIncident(callbackURLIncident, mcmpClient, snowClients, job, failedAwxJob, summary, details, hint, "") {
			logger.Info("  -> Incident created for AWX label error", "id", job.ID)
			return nil
		}

		job.AwxStatus = db.AwxStatusFailed
		job.Status = db.JobStatusAwxCompleted
		job.Title = replaceVariables(job.ActionErrorTitle, errMsg)
		job.Description = replaceVariables(job.ActionErrorDescription, errMsg)
		if updateErr := mcmpClient.UpdateJob(job); updateErr != nil {
			return updateErr
		}
		return nil
	}

	labelID := int32(label.ID)
	job.AwxMcmpLabelId = &labelID
	job.AwxMcmpLabelName = &mcmpLabelName
	awxLabelIDs = appendUniqueInts(awxLabelIDs, label.ID)

	mcmpLabelLink, err := buildAwxMcmpLabelLink(job.Awx.ApiEndpoint, mcmpLabelName, jobTemplateID)
	if err != nil {
		logger.Warn("failed to build AWX label link", "id", job.ID, "error", err)
	} else {
		job.AwxMcmpLabelLink = &mcmpLabelLink
	}

	awxJob := &db.AwxJob{
		JobID:        job.ID,
		AwxJobStatus: db.AwxStatusRunning,
		AwxStartDate: new(time.Now().In(berlinLocation)),
	}

	switch job.AwxTemplateType {
	case db.AwxTemplateTypeTemplate:
		logger.Info("  -> Launching AWX Job Template", "templateId", jobTemplateID, "mcmpId", job.ID)
		jobResult, err := awxClient.JobTemplateService.LaunchWithLabels(int(jobTemplateID), data, awxLabelIDs, params)
		if err != nil {
			return handleAwxLaunchError("JobTemplateService", err)
		}

		populateAwxJobFromLaunch(awxJob, jobResult, job)

		awxJobLink, err := getAwxJobURL(job.Awx.ApiEndpoint, jobResult.JobID())
		if err != nil {
			logger.Warn("failed to create awx job url", "error", err)
		} else {
			awxJob.AwxJobLink = awxJobLink
		}

		data["labels"] = awxLabelIDs
		job.AwxVariables = prepareAndSortMap(data)
		job.AwxStatus = db.AwxStatusRunning
		job.Status = db.JobStatusAwxRunning
		logger.Info("  -> AWX Job launched successfully", "awxId", jobResult.JobID())
	case db.AwxTemplateTypeWorkflow:
		logger.Info("  -> Launching AWX Workflow Job Template", "templateId", jobTemplateID, "mcmpId", job.ID)
		jobResult, err := awxClient.WorkflowJobTemplateService.LaunchWithLabels(int(jobTemplateID), data, awxLabelIDs, params)
		if err != nil {
			return handleAwxLaunchError("WorkflowJobTemplateService", err)
		}

		populateAwxJobFromLaunch(awxJob, jobResult, job)

		awxJobLink, err := getAwxWorkflowJobURL(job.Awx.ApiEndpoint, jobResult.JobID())
		if err != nil {
			logger.Warn("failed to create awx workflow job url", "error", err)
		} else {
			awxJob.AwxJobLink = awxJobLink
		}

		data["labels"] = awxLabelIDs
		job.AwxVariables = prepareAndSortMap(data)
		job.AwxStatus = db.AwxStatusRunning
		job.Status = db.JobStatusAwxRunning
		logger.Info("  -> AWX Workflow Job launched successfully", "awxId", jobResult.JobID())
	}

	if err := mcmpClient.SaveAwxJob(awxJob); err != nil {
		return err
	}
	err = mcmpClient.UpdateJob(job)
	if err != nil {
		return err
	}
	return nil
}

// populateAwxJobFromLaunch copies the job information AWX already returns in the
// launch response into the AWX job record. readAwxJob replaces these values with the
// authoritative ones on the next status poll, but until then cmp.awx_job should not
// be an almost empty row.
func populateAwxJobFromLaunch(awxJob *db.AwxJob, launch *awx.JobLaunch, job *db.Job) {
	if awxJob == nil || launch == nil || job == nil {
		return
	}

	// JobID() hides the difference between a job template launch (job) and a
	// workflow job template launch (id).
	if id := launch.JobID(); id != 0 {
		awxJob.AwxJobID = new(int64(id))
	}
	if launch.Name != "" {
		awxJob.AwxJobName = new(launch.Name)
	}

	// AwxJobStatus stays db.AwxStatusRunning as set by createAwxJob: a launch
	// response reports a queued job ("pending"), and mapAwxRawStatus maps every
	// non-terminal raw status to db.AwxStatusRunning as well. The value is
	// overwritten by readAwxJob on the first poll anyway.
	awxJob.AwxJobFailed = new(launch.Failed)

	if launch.SummaryFields != nil {
		if launch.SummaryFields.Organization != nil && launch.SummaryFields.Organization.Name != "" {
			awxJob.AwxJobOrg = new(launch.SummaryFields.Organization.Name)
		}
		if launch.SummaryFields.UnifiedJobTemplate != nil && launch.SummaryFields.UnifiedJobTemplate.Name != "" {
			awxJob.AwxTemplateName = new(launch.SummaryFields.UnifiedJobTemplate.Name)
		}
	}

	if job.AwxTemplateID == nil {
		return
	}

	var (
		link *string
		err  error
	)
	if job.AwxTemplateType == db.AwxTemplateTypeWorkflow {
		link, err = getAwxWorkflowTemplateURL(job.Awx.ApiEndpoint, int(*job.AwxTemplateID))
	} else {
		link, err = getAwxTemplateURL(job.Awx.ApiEndpoint, int(*job.AwxTemplateID))
	}
	if err != nil {
		logger.Warn("failed to create awx template url", "id", job.ID, "error", err)
		return
	}
	awxJob.AwxTemplateLink = link
}

func getAwxJobStatus(mcmpClient *db.Client, awxClients map[int64]*awxClientConfig, snowClients map[int64]*snowClient, callbackURLIncident string, job *db.Job) (bool, error) {
	awxInstance, ok := awxClients[job.Awx.ID]
	if !ok {
		return false, fmt.Errorf("AWX Client is not enabled or not configured. Job ID %d", job.ID)
	}
	awxClient, clientErr := awxInstance.Client()
	if clientErr != nil {
		return false, fmt.Errorf("AWX Client for job %d could not be created: %w", job.ID, clientErr)
	}

	awxJob, err := mcmpClient.GetActiveAwxJobForJob(job.ID)
	if err != nil {
		return true, err
	}
	if awxJob == nil || awxJob.AwxJobID == nil {
		return true, fmt.Errorf("job %d has no active AWX job to poll", job.ID)
	}

	if job.AwxEstimatedRuntime != nil && *job.AwxEstimatedRuntime > 1 && awxJob.AwxStartDate != nil {
		estimatedEnd := awxJob.AwxStartDate.Add(time.Duration(*job.AwxEstimatedRuntime) * time.Minute).In(berlinLocation)
		now := time.Now().In(berlinLocation)
		if now.Before(estimatedEnd) {
			logger.Info("  -> AWX Job is estimated to run. Skipping status check.", "awxId", *awxJob.AwxJobID, "mcmpId", job.ID, "until", estimatedEnd.Format(time.RFC3339))
			return true, nil
		}
	}

	fresh, err := readAwxJob(context.Background(), awxClient, job.AwxTemplateType, *awxJob.AwxJobID, job.Awx.ApiEndpoint)
	if err != nil {
		// A schema mismatch of the AWX response is permanent: polling will fail on every
		// run and the job would stay in 'awx_running' forever. Escalate it the same way as
		// a failed AWX job so an incident is created and the job leaves the polling loop.
		if isPermanentAwxClientError(err) {
			return false, failJobOnPermanentAwxError(callbackURLIncident, mcmpClient, snowClients, job, awxJob, err)
		}
		return true, err
	}

	// Preserve identity and FK of the existing record.
	fresh.ID = awxJob.ID
	fresh.JobID = job.ID

	// readAwxJob builds a fresh record from the AWX response. That response does not
	// contain the job link, and it only contains a start date once AWX reports the
	// job as started. Keep the values written at launch time until AWX supplies its
	// own, otherwise the link and the start date would be cleared on the first poll
	// (UpdateAwxJob writes every column). The start date is what the estimated
	// runtime check above relies on.
	if fresh.AwxJobLink == nil {
		fresh.AwxJobLink = awxJob.AwxJobLink
	}
	if fresh.AwxStartDate == nil {
		fresh.AwxStartDate = awxJob.AwxStartDate
	}

	if err := mcmpClient.UpdateAwxJob(fresh); err != nil {
		return true, err
	}
	awxJob = fresh

	if isAwxJobRunning(awxJob) {
		logger.Info("  -> AWX Job is still running.", "awxId", *awxJob.AwxJobID, "status", awxJob.AwxJobStatus)
		return true, nil
	}

	switch job.AwxTemplateType {
	case db.AwxTemplateTypeTemplate:
		processErr := processAwxJobStatusTemplate(mcmpClient, job, awxJob)
		if processErr == nil {
			processErr = validateAndMarkAwxReturnData(mcmpClient, job, awxJob)
		}
		handleAwxJobStatusIncident(callbackURLIncident, mcmpClient, snowClients, job, awxJob, processErr)
		return false, processErr
	case db.AwxTemplateTypeWorkflow:
		processErr := processAwxJobStatusWorkflow(mcmpClient, awxClient, job, awxJob)
		// Reading the workflow nodes can hit an AWX response which does not match the
		// expected client schema. That error occurs on every run, so the job is failed
		// here instead of being polled forever.
		if processErr != nil && isPermanentAwxClientError(processErr) {
			return false, failJobOnPermanentAwxError(callbackURLIncident, mcmpClient, snowClients, job, awxJob, processErr)
		}
		if processErr == nil {
			processErr = validateAndMarkAwxReturnData(mcmpClient, job, awxJob)
		}
		handleAwxJobStatusIncident(callbackURLIncident, mcmpClient, snowClients, job, awxJob, processErr)
		return false, processErr
	}
	return false, nil
}

// failJobOnPermanentAwxError marks a job as failed when the AWX response cannot be
// interpreted. Such an error occurs on every poll, so the job has to leave the polling
// loop and an incident is created instead of retrying forever.
func failJobOnPermanentAwxError(callbackURLIncident string, mcmpClient *db.Client, snowClients map[int64]*snowClient, job *db.Job, awxJob *db.AwxJob, err error) error {
	errMsg := fmt.Sprintf("Der Status des AWX-Jobs konnte nicht gelesen werden: %v", err)
	awxID := int64(0)
	if awxJob != nil && awxJob.AwxJobID != nil {
		awxID = *awxJob.AwxJobID
	}
	logger.Error("  -> AWX response could not be decoded while polling", "id", job.ID, "awxId", awxID, "error", err)

	job.Status = db.JobStatusAwxCompleted
	job.AwxStatus = db.AwxStatusError
	if awxJob != nil {
		awxJob.AwxError = &errMsg
		if updateErr := mcmpClient.UpdateAwxJob(awxJob); updateErr != nil {
			return updateErr
		}
	}
	handleAwxJobStatusIncident(callbackURLIncident, mcmpClient, snowClients, job, awxJob, err)
	return mcmpClient.UpdateJob(job)
}

// validateAndMarkAwxReturnData validates the AWX return data required for the
// discovery phase. When validation fails, the job is marked as logically failed
// and the error is stored on the AWX job. The subsequent
// handleAwxJobStatusIncident call then opens an incident during the AWX phase
// instead of deferring the failure to the discovery phase. After the incident has
// been resolved, the job continues with the discovery.
func validateAndMarkAwxReturnData(mcmpClient *db.Client, job *db.Job, awxJob *db.AwxJob) error {
	if job == nil || awxJob == nil || !job.RequiresDiscovery() {
		return nil
	}
	if isAwxFailureStatus(job.AwxStatus) {
		// Do not override an already failed AWX status (e.g. AWX itself failed).
		return nil
	}

	validationErr := validateAwxReturnDataForDiscovery(mcmpClient, job)
	if validationErr == nil {
		return nil
	}

	errMsg := validationErr.Error()
	job.AwxStatus = db.AwxStatusLogicalFailed
	awxJob.AwxError = &errMsg

	if err := mcmpClient.UpdateAwxJob(awxJob); err != nil {
		logger.Error("Failed to update AWX job after return data validation", "id", job.ID, "error", err)
		return err
	}
	if err := mcmpClient.UpdateJob(job); err != nil {
		logger.Error("Failed to update job after return data validation", "id", job.ID, "error", err)
		return err
	}

	logger.Warn("AWX return data incomplete, opening incident in AWX phase", "jobId", job.ID, "error", errMsg)
	return validationErr
}

func isAwxJobRunning(awxJob *db.AwxJob) bool {
	switch awxJob.AwxJobStatus {
	case db.AwxStatusSuccessful, db.AwxStatusFailed, db.AwxStatusError, db.AwxStatusCanceled:
		return false
	default:
		return true
	}
}

func processAwxJobStatusTemplate(mcmpClient JobUpdater, job *db.Job, awxJob *db.AwxJob) error {
	var jobSuccess bool
	var errorMessage string
	var finalAwxStatus db.AwxStatus

	if awxJob.AwxJobReturnCompleted == nil {
		switch awxJob.AwxJobStatus {
		case db.AwxStatusSuccessful:
			jobSuccess = true
			finalAwxStatus = db.AwxStatusSuccessful
		case db.AwxStatusCanceled:
			jobSuccess = false
			finalAwxStatus = db.AwxStatusCanceled
			errorMessage = fmt.Sprintf("AWX-Status: %s", awxJob.AwxJobStatus)
		case db.AwxStatusError:
			jobSuccess = false
			finalAwxStatus = db.AwxStatusError
			errorMessage = fmt.Sprintf("AWX-Status: %s", awxJob.AwxJobStatus)
		case db.AwxStatusFailed:
			jobSuccess = false
			finalAwxStatus = db.AwxStatusFailed
			errorMessage = fmt.Sprintf("AWX-Status: %s", awxJob.AwxJobStatus)
		}
	} else {
		jobCompleted := *awxJob.AwxJobReturnCompleted
		awxFailed := awxJob.AwxJobFailed != nil && *awxJob.AwxJobFailed
		if jobCompleted && !awxFailed {
			jobSuccess = true
			finalAwxStatus = db.AwxStatusSuccessful
		} else {
			jobSuccess = false
			finalAwxStatus = db.AwxStatusLogicalFailed
			switch {
			case awxJob.AwxJobReturnMessage != nil && *awxJob.AwxJobReturnMessage != "":
				errorMessage = *awxJob.AwxJobReturnMessage
			case awxFailed && awxJob.AwxJobStatus != "":
				errorMessage = fmt.Sprintf("AWX-Status: %s", awxJob.AwxJobStatus)
			default:
				errorMessage = "AWX job completed but reported logical failure"
			}
		}
	}

	job.Status = db.JobStatusAwxCompleted
	job.AwxStatus = finalAwxStatus

	if jobSuccess {
		awxJob.AwxError = nil
	} else {
		if logger != nil {
			logger.Info("  -> AWX Job failed.", "error", errorMessage)
		}
		awxJob.AwxError = new(string)
		*awxJob.AwxError = errorMessage
	}

	if err := mcmpClient.UpdateAwxJob(awxJob); err != nil {
		return err
	}
	return mcmpClient.UpdateJob(job)
}

func processAwxJobStatusWorkflow(mcmpClient JobUpdater, awxClient *awx.AWX, job *db.Job, awxJob *db.AwxJob) error {
	if err := syncWorkflowNodes(context.Background(), awxClient, mcmpClient, job, awxJob, nil); err != nil {
		return err
	}
	return applyAwxJobStatusWorkflow(mcmpClient, job, awxJob)
}

// applyAwxJobStatusWorkflow writes the MCMP status which follows from a finished AWX
// workflow job without re-syncing the workflow nodes. It is used by the reload path,
// where syncWorkflowNodes has already been executed on the freshly imported record.
func applyAwxJobStatusWorkflow(mcmpClient JobUpdater, job *db.Job, awxJob *db.AwxJob) error {
	switch awxJob.AwxJobStatus {
	case db.AwxStatusSuccessful:
		job.Status = db.JobStatusAwxCompleted
		job.AwxStatus = db.AwxStatusSuccessful
		awxJob.AwxError = nil
	case db.AwxStatusFailed:
		logger.Info("  -> AWX Workflow Job failed.", "status", awxJob.AwxJobStatus)
		job.Status = db.JobStatusAwxCompleted
		job.AwxStatus = db.AwxStatusFailed
		awxJob.AwxError = new(fmt.Sprintf("AWX-Status: %s", awxJob.AwxJobStatus))
	case db.AwxStatusCanceled:
		logger.Info("  -> AWX Workflow Job canceled.")
		job.Status = db.JobStatusAwxCompleted
		job.AwxStatus = db.AwxStatusCanceled
		awxJob.AwxError = new(fmt.Sprintf("AWX-Status: %s", awxJob.AwxJobStatus))
	case db.AwxStatusError:
		logger.Info("  -> AWX Workflow Job failed.", "status", awxJob.AwxJobStatus)
		job.Status = db.JobStatusAwxCompleted
		job.AwxStatus = db.AwxStatusError
		awxJob.AwxError = new(fmt.Sprintf("AWX-Status: %s", awxJob.AwxJobStatus))
	}

	if err := mcmpClient.UpdateAwxJob(awxJob); err != nil {
		return err
	}
	return mcmpClient.UpdateJob(job)
}

// checkJobArtifacts checks job artifacts for completed status, msg, and data
// Returns: (completed *bool, message *string, data *string)
func checkJobArtifacts(artifacts interface{}) (*bool, *string, *string) {
	if artifacts == nil {
		return nil, nil, nil
	}

	// Convert artifacts to map for easier access
	artifactsMap, ok := artifacts.(map[string]interface{})
	if !ok {
		return nil, nil, nil
	}

	if len(artifactsMap) == 0 {
		return nil, nil, nil
	}

	// Check for job_result in artifacts
	jobResult, exists := artifactsMap["job_result"]
	if !exists {
		return nil, nil, nil
	}

	jobResultMap, ok := jobResult.(map[string]interface{})
	if !ok {
		return nil, nil, nil
	}

	var completedPtr *bool
	var messagePtr *string
	var dataPtr *string

	// Check completed status
	if completed, exists := jobResultMap["completed"]; exists {
		if completedBool, ok := completed.(bool); ok {
			completedPtr = &completedBool
		}
	}

	// Extract message if present
	if msg, exists := jobResultMap["msg"]; exists {
		if msgStr, ok := msg.(string); ok {
			messagePtr = &msgStr
		}
	}

	// Extract data if present
	if dataValue, exists := jobResultMap["data"]; exists {
		if dataMap, ok := dataValue.(map[string]interface{}); ok && len(dataMap) > 0 {
			if jsonData, err := json.Marshal(dataMap); err == nil {
				dataPtr = new(string(jsonData))
			}
		}
	}

	return completedPtr, messagePtr, dataPtr
}

func handleAwxLaunchError(serviceName string, err error) error {
	var awxErr *awx.AWXError
	if errors.As(err, &awxErr) {
		logger.Error(fmt.Sprintf("  -> Failed to launch %s with HTTP status", serviceName),
			"statusCode", awxErr.StatusCode,
			"message", awxErr.Message,
			"body", awxErr.Body,
		)

		switch {
		case awxErr.StatusCode >= 300 && awxErr.StatusCode < 500:
			// 3xx/4xx: Permanent - kein Retry
			return &PermanentLaunchError{
				StatusCode:       awxErr.StatusCode,
				Message:          awxErr.Message,
				ResponseBody:     awxErr.Body,
				Err:              err,
				LabelsNotAllowed: isAwxLabelsNotAllowedError(err),
			}
		default:
			// 5xx etc.: Temporär - Retry beim nächsten Start
			return fmt.Errorf("failed to launch %s (HTTP %d): %w", serviceName, awxErr.StatusCode, err)
		}
	}

	// Unerwartete Fehler (Netzwerkfehler, DNS etc.): Temporär - Retry beim nächsten Start
	logger.Error(fmt.Sprintf("  -> Unexpected error launching %s", serviceName), "error", err)

	// A schema mismatch in the AWX response is not transient. The launch request
	// itself may already have started an AWX job, so a retry would duplicate it.
	if isPermanentAwxClientError(err) {
		return &PermanentLaunchError{
			StatusCode: 0,
			Message: fmt.Sprintf("%s returned a response body that does not match the "+
				"expected AWX API schema: %v", serviceName, err),
			ResponseBody: awxDecodeErrorBody(err),
			Err:          err,
		}
	}

	// The template does not allow setting labels on launch. The client rejects the
	// launch before an AWX job is started, so retrying on every scheduler run cannot
	// succeed until the template is fixed. The error is therefore permanent and has
	// to open an incident instead of being retried forever.
	if isAwxLabelsNotAllowedError(err) {
		return &PermanentLaunchError{
			StatusCode:       0,
			Message:          err.Error(),
			Err:              err,
			LabelsNotAllowed: true,
		}
	}

	return fmt.Errorf("failed to launch %s: %w", serviceName, err)
}

// readAwxTemplateOwnerTeam returns the AWX organisation of the template of the given job.
// It is used when the launch failed before an AWX job was created, so the organisation
// cannot be read from cmp.awx_job. Errors are logged and result in an empty team, so the
// incident falls back to the default owner team.
func readAwxTemplateOwnerTeam(awxConfig *awxClientConfig, job *db.Job) string {
	if awxConfig == nil || job == nil || job.AwxTemplateID == nil || *job.AwxTemplateID <= 0 {
		return ""
	}

	awxClient, err := awxConfig.Client()
	if err != nil {
		logger.Warn("Failed to create AWX client to read the template organisation", "id", job.ID, "error", err)
		return ""
	}

	org, err := readAwxTemplateOrganization(awxClient, job.AwxTemplateType, int(*job.AwxTemplateID))
	if err != nil {
		logger.Warn("Failed to read the AWX organisation of the template for the incident assignment",
			"id", job.ID, "templateId", *job.AwxTemplateID, "error", err)
		return ""
	}
	return org
}

// readAwxTemplateOrganization returns the AWX organisation name of the given template.
// The organisation is exposed as summary_fields.organization.name by the AWX API. It is
// read from the template because a failed launch has not created an AWX job whose
// organisation could be used instead.
func readAwxTemplateOrganization(awxClient *awx.AWX, templateType db.AwxTemplateType, templateID int) (string, error) {
	if awxClient == nil {
		return "", errors.New("AWX client must not be nil")
	}
	if templateID <= 0 {
		return "", fmt.Errorf("invalid AWX template ID %d", templateID)
	}

	if templateType == db.AwxTemplateTypeWorkflow {
		template, err := awxClient.WorkflowJobTemplateService.GetWorkflowJobTemplateByID(templateID, nil)
		if err != nil {
			return "", fmt.Errorf("failed to read workflow job template %d: %w", templateID, err)
		}
		if template.SummaryFields != nil && template.SummaryFields.Organization != nil {
			return strings.TrimSpace(template.SummaryFields.Organization.Name), nil
		}
		return "", nil
	}

	template, err := awxClient.JobTemplateService.GetJobTemplateByID(templateID, nil)
	if err != nil {
		return "", fmt.Errorf("failed to read job template %d: %w", templateID, err)
	}
	if template.SummaryFields != nil && template.SummaryFields.Organization != nil {
		return strings.TrimSpace(template.SummaryFields.Organization.Name), nil
	}
	return "", nil
}

// readAwxJob reads a single AWX job (template or workflow) identified by its AWX
// job id and returns a populated db.AwxJob. It intentionally has no dependency on
// the MCMP job, so it can later be reused to re-read failed jobs found via the
// AWX label: the caller then only has to set JobID/ID and persist the record.
func readAwxJob(ctx context.Context, awxClient *awx.AWX, templateType db.AwxTemplateType, awxJobID int64, awxAPIEndpoint string) (*db.AwxJob, error) {
	awxJob := &db.AwxJob{
		AwxJobID: &awxJobID,
	}

	var name, status string
	var failed bool
	var started, finished time.Time
	var artifacts interface{}
	var orgName, templateName *string
	var templateID int
	var jobExplanation string

	if templateType == db.AwxTemplateTypeTemplate {
		res, err := awxClient.JobService.GetJob(int(awxJobID), nil)
		if err != nil {
			return nil, err
		}
		name, status, failed, started, finished, artifacts = res.Name, res.Status, res.Failed, res.Started, res.Finished, res.Artifacts

		if res.SummaryFields != nil {
			if res.SummaryFields.Organization != nil {
				orgName = &res.SummaryFields.Organization.Name
			}
			if res.SummaryFields.UnifiedJobTemplate != nil {
				templateName = &res.SummaryFields.UnifiedJobTemplate.Name
				templateID = res.SummaryFields.UnifiedJobTemplate.ID
			}
		}
		if len(res.Artifacts) > 0 {
			awxJob.AwxJobArtifacts = sortExtraVarsFromMap(res.Artifacts)
		}

		if status == "failed" || status == "error" {
			explanation := getFailedJobEventsExplanation(ctx, awxClient, res.ID)
			if explanation != "" {
				awxJob.AwxJobErrorMessage = &explanation
			}
		}
	} else {
		res, err := awxClient.WorkflowJobService.GetWorkflowJob(int(awxJobID), nil)
		if err != nil {
			return nil, err
		}
		name, status, failed, started, finished = res.Name, res.Status, res.Failed, res.Started, res.Finished
		jobExplanation = res.JobExplanation

		if res.SummaryFields != nil {
			if res.SummaryFields.Organization != nil {
				orgName = &res.SummaryFields.Organization.Name
			}
			if res.SummaryFields.UnifiedJobTemplate != nil {
				templateName = &res.SummaryFields.UnifiedJobTemplate.Name
				templateID = res.SummaryFields.UnifiedJobTemplate.ID
			}
		}
		if jobExplanation != "" {
			awxJob.AwxJobErrorMessage = new(stripANSI(jobExplanation))
		}
	}

	awxJob.AwxJobName = &name
	awxJob.AwxJobStatus = mapAwxRawStatus(status)
	awxJob.AwxJobFailed = &failed
	awxJob.AwxJobOrg = orgName
	awxJob.AwxTemplateName = templateName
	if templateName != nil {
		// The template type decides the route of the AWX web UI: a workflow job
		// template is not a job template, so linking a workflow with
		// "job_template" leads to a 404 and a wrong awx_template_link.
		var (
			link *string
			err  error
		)
		if templateType == db.AwxTemplateTypeWorkflow {
			link, err = getAwxWorkflowTemplateURL(awxAPIEndpoint, templateID)
		} else {
			link, err = getAwxTemplateURL(awxAPIEndpoint, templateID)
		}
		if err != nil {
			logger.Warn("failed to create awx template url", "awxJobId", awxJobID, "error", err)
		} else {
			awxJob.AwxTemplateLink = link
		}
	}

	completed, msg, data := checkJobArtifacts(artifacts)
	awxJob.AwxJobReturnCompleted = completed
	awxJob.AwxJobReturnMessage = msg
	awxJob.AwxJobReturnData = data

	if isAwxJobRunning(awxJob) {
		awxJob.AwxEndDate = nil
		if !started.IsZero() {
			startedInBerlin := started.In(berlinLocation)
			awxJob.AwxStartDate = &startedInBerlin
		}
	} else {
		updateAwxJobDates(awxJob, started, finished)
	}
	return awxJob, nil
}

// appendUniqueInts appends the given values to values, skipping duplicates and
// preserving the first occurrence order.
func appendUniqueInts(values []int, newValues ...int) []int {
	seen := make(map[int]struct{}, len(values)+len(newValues))
	for _, v := range values {
		seen[v] = struct{}{}
	}
	for _, v := range newValues {
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		values = append(values, v)
	}
	return values
}
