package main

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/snow"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
)

const (
	ChangeTypeNormal   = "normal"
	ChangeTypeStandard = "standard"
)

// unresolvedIncidentCloseNote returns the text which is stored as close note when the
// change request of a job is closed because its ServiceNow incident was closed as
// 'not solved'. The resolution text entered by the operator is used, because it
// documents in ServiceNow why the job was aborted.
func unresolvedIncidentCloseNote(mcmpClient *db.Client, job *db.Job) string {
	incident, err := mcmpClient.FindLatestIncidentForJob(job.ID)
	if err != nil {
		logger.Warn("Failed to load the latest incident for the change close note", "id", job.ID, "error", err)
	}

	if incident != nil && incident.CloseNotes != nil {
		if note := strings.TrimSpace(*incident.CloseNotes); note != "" {
			return note
		}
	}

	// Without a resolution text the change must still get a comprehensible note.
	logger.Warn("The incident carries no close notes. Using a generic text for the change close note", "id", job.ID)

	parts := []string{
		"Der zugehörige ServiceNow-Incident wurde mit dem Status 'Nicht gelöst' geschlossen. Der Job wurde deshalb in der MCMP abgebrochen.",
	}
	if incident != nil && incident.IncidentNumber != nil {
		if number := strings.TrimSpace(*incident.IncidentNumber); number != "" {
			parts = append(parts, fmt.Sprintf("Incident: %s", number))
		}
	}
	return strings.Join(parts, "\n")
}

// closeChangeTicketOnUnresolvedIncident closes the change request of a job which is
// aborted because its incident was closed as 'not solved'. Without this call the
// change request would stay open in ServiceNow forever.
//
// The returned error has to be evaluated by the caller: a temporary error (ServiceNow
// not reachable, HTTP 5xx/429) must not finish the job, otherwise the change request
// would stay open unnoticed.
func closeChangeTicketOnUnresolvedIncident(mcmpClient *db.Client, snowClients map[int64]*snowClient, job *db.Job) error {
	if !job.ChangeRequired {
		// No change request was created for the job, so there is nothing to close.
		job.ChangeCloseStatus = db.ChangeCloseStatusSkipped
		return nil
	}
	if job.ChangeSysId == nil || strings.TrimSpace(*job.ChangeSysId) == "" {
		// The change request creation failed, so no ticket exists which could be closed.
		job.ChangeCloseStatus = db.ChangeCloseStatusNotClosed
		return nil
	}

	// The actual start date of the change is only known from the AWX job. A missing
	// AWX job is no reason to skip the closure.
	var awxJob *db.AwxJob
	if activeAwxJob, err := mcmpClient.GetActiveAwxJobForJob(job.ID); err != nil {
		logger.Warn("Failed to load the AWX job for the actual start date of the change", "id", job.ID, "error", err)
	} else {
		awxJob = activeAwxJob
	}

	logger.Info("  -> Closing the change ticket because the incident was closed as not solved", "id", job.ID)
	return closeSnowChangeTicket(snow.Unsuccessful, unresolvedIncidentCloseNote(mcmpClient, job), snowClients, job, awxJob)
}

// changeCloseStatusForCloseCode maps the ServiceNow close code the change request is
// closed with to the value stored in cmp.job.change_close_status.
func changeCloseStatusForCloseCode(code snow.ChangeCloseCode) db.ChangeCloseStatus {
	switch code {
	case snow.Successful:
		return db.ChangeCloseStatusSuccessful
	case snow.Unsuccessful:
		return db.ChangeCloseStatusFailed
	default:
		return db.ChangeCloseStatusUnknown
	}
}

func createSnowChangeTicket(mcmpCallbackURLChange string, mcmpCallbackURLIncident string, mcmpClient *db.Client, snowClients map[int64]*snowClient, job *db.Job, defaultServiceNowUserSysID string) {
	logger.DebugPrintf("START - create snow change\n")

	// 1. Pre-Check: Is a change necessary at all?
	if !shouldCreateChangeTicket(job) {
		handleSkippedChange(mcmpClient, job)
		return
	}

	// 2. Validation: ServiceNow configuration and client
	snowClient, err := getSnowClientForJob(snowClients, job)
	if err != nil {
		logger.Warn("Skipping creation of snow change ticket", "error", err)
		handleMissingConfig(mcmpClient, job)
		return
	}

	logger.DebugPrintf("create snow change\n")

	// 3. Date Setup
	ensureChangeDates(job)

	// 4. Dispatcher: Call the correct function depending on Change Type
	var sysID, number string
	var changeErr error

	changeType := ""
	if job.ChangeType != nil {
		changeType = strings.ToLower(*job.ChangeType)
	}

	switch changeType {
	case ChangeTypeNormal:
		sysID, number, changeErr = performNormalChange(snowClient, mcmpCallbackURLChange, job, defaultServiceNowUserSysID)
	case ChangeTypeStandard:
		sysID, number, changeErr = performStandardChange(snowClient, mcmpCallbackURLChange, job, defaultServiceNowUserSysID)
	default:
		changeErr = fmt.Errorf("unknown or unsupported change type: '%s'", changeType)
	}

	// 5. Process result (Centralized error and success handling)
	if changeErr != nil {
		// Temporary errors (ServiceNow or the OAuth endpoint is not reachable,
		// HTTP 5xx or 429) must not fail the job immediately: in that case an
		// incident could not be created in ServiceNow either. The retry counter of
		// the job is incremented and the job status is left unchanged, so the next
		// scheduler run retries the change ticket creation.
		if isTemporarySnowError(changeErr) {
			handleTemporarySnowChangeError(mcmpClient, job, changeErr, changeType)
			return
		}

		// Permanent errors: ServiceNow is reachable, so an incident can be created.
		// Evaluate typed errors: *snow.APIError (HTTP status + ServiceNow message)
		// and untyped errors (e.g. local validation) are translated into a readable
		// summary including details and a resolution hint.
		info := describeSnowChangeError(changeType, changeErr)

		// Reset the retry counter, so retries after the incident has been resolved
		// start with a clean state.
		job.ChangeErrorCounter = 0

		logger.Warn("Change ticket creation failed",
			"id", job.ID,
			"changeType", changeType,
			"permanent", info.Permanent,
			"error", changeErr,
		)

		if job.CreateIncidents {
			// handleSnowChangeIncident creates the incident with a readable
			// error message, technical details and a resolution hint.
			handleSnowChangeIncident(mcmpCallbackURLIncident, mcmpClient, snowClient, job, changeErr, changeType)
		} else {
			handleSnowChangeError(mcmpClient, job, errors.New(formatSnowChangeErrorText(info)))
		}
		return
	}

	handleSnowChangeSuccess(mcmpClient, snowClient, job, sysID, number)
	logger.DebugPrintf("END - create snow change\n")
}

// performNormalChange creates a normal change request in ServiceNow and returns the SysID, change number, and an error, if any.
func performNormalChange(client *snow.Client, callbackBaseURL string, job *db.Job, defaultServiceNowUserSysID string) (string, string, error) {
	var requestedBy string
	var assignedTo string
	var assignmentGroup string
	username := ""

	if job.User != nil && job.User.SysID != "" {
		// User is set in the database
		requestedBy = job.User.SysID
		assignedTo = job.User.SysID
		username = job.User.Username
	} else {
		// User is null in the database -> use default sys_id from toml file
		requestedBy = defaultServiceNowUserSysID

		// Check if the Appservice has a ChangeGroup set
		if job.Appservice != nil && job.Appservice.ChangeGroup != nil && job.Appservice.ChangeGroup.SysID != "" {
			assignmentGroup = job.Appservice.ChangeGroup.SysID
		}
	}
	changeRequest := snow.NormalChangeRequest{
		CallbackUrl: fmt.Sprintf("%s%d", callbackBaseURL, job.ID),
		Change: snow.NewNormalChangeObject{
			CIs:                getCISysIDs(job),
			ApplicationService: getApplicationAserviceSysID(job),
			ShortDescription:   buildChangeShortDescription(username, *replaceVariables(job.ActionTitle, "")),
			Description:        *replaceVariables(job.ActionDescription, ""),
			StartDate:          formatChangeDate(job.ChangeStartDate),
			EndDate:            formatChangeDate(job.ChangeEndDate),
			RequestedBy:        requestedBy,
			AssignedTo:         assignedTo,
			AssignmentGroup:    assignmentGroup,
			Justification:      *replaceVariables(job.ChangeJustification, ""),
			ImplementationPlan: *replaceVariables(job.ChangeImplementationPlan, ""),
			RiskImpactAnalysis: *replaceVariables(job.ChangeRiskImpactAnalysis, ""),
			BackoutPlan:        *replaceVariables(job.ChangeBackoutPlan, ""),
		},
	}
	if job.ChangeAction != nil {
		changeRequest.Variables = snow.ChangeVariables{
			Action: *job.ChangeAction,
		}
	}

	response, err := client.CreateNormalChangeTicket(changeRequest)
	if err != nil {
		// Typed ServiceNow errors are returned unchanged (evaluable by
		// createSnowChangeTicket), validation errors get additional context.
		return "", "", normalizeChangeTicketError("Normal-Change", err)
	}
	return response.SysID, response.Number, nil
}

// performStandardChange creates a standard change ticket in ServiceNow using the provided client, job details, and callback URL.
// It returns the ticket's SysID, Number, and any error encountered during the operation.
func performStandardChange(client *snow.Client, callbackBaseURL string, job *db.Job, defaultServiceNowUserSysID string) (string, string, error) {
	// Standard Change strictly requires a template
	template := ""
	if job.ChangeTemplate != nil {
		template = *job.ChangeTemplate
	}

	// Domain pre-check so the incident contains a comprehensible message
	// instead of the generic validation error of the ServiceNow client.
	if strings.TrimSpace(template) == "" {
		return "", "", fmt.Errorf("Standard-Change konnte nicht erstellt werden: Am Job ist kein Change-Template hinterlegt")
	}

	var requestedBy string
	var assignedTo string
	var assignmentGroup string
	username := ""

	if job.User != nil && job.User.SysID != "" {
		// User is set in the database
		requestedBy = job.User.SysID
		assignedTo = job.User.SysID
		username = job.User.Username
	} else {
		// User is null in the database -> use default sys_id from toml file
		requestedBy = defaultServiceNowUserSysID

		// Check if the Appservice has a ChangeGroup set
		if job.Appservice != nil && job.Appservice.ChangeGroup != nil && job.Appservice.ChangeGroup.SysID != "" {
			assignmentGroup = job.Appservice.ChangeGroup.SysID
		}
		log.Printf("assignmentGroup: %s", assignmentGroup)
		log.Printf("requestedBy    : %s", requestedBy)
	}

	changeRequest := snow.StandardChangeRequest{
		CallbackUrl: fmt.Sprintf("%s%d", callbackBaseURL, job.ID),
		Change: snow.NewStandardChangeObject{
			CIs:                    getCISysIDs(job),
			ApplicationService:     getApplicationAserviceSysID(job),
			ShortDescription:       buildChangeShortDescription(username, *replaceVariables(job.ActionTitle, "")),
			Description:            *replaceVariables(job.ActionDescription, ""),
			StartDate:              formatChangeDate(job.ChangeStartDate),
			EndDate:                formatChangeDate(job.ChangeEndDate),
			RequestedBy:            requestedBy,
			AssignedTo:             assignedTo,
			AssignmentGroup:        assignmentGroup,
			StandardChangeTemplate: template,
		},
	}

	response, err := client.CreateStandardChangeTicket(changeRequest)
	if err != nil {
		// Typed ServiceNow errors are returned unchanged (evaluable by
		// createSnowChangeTicket), validation errors get additional context.
		return "", "", normalizeChangeTicketError("Standard-Change", err)
	}
	return response.SysID, response.Number, nil
}

// shouldCreateChangeTicket determines if a change ticket should be created based on the job's properties and status.
func shouldCreateChangeTicket(job *db.Job) bool {
	return job.ChangeRequired &&
		(job.Status == db.JobStatusNew ||
			job.Status == db.JobStatusWaitingForServiceNowEnablement ||
			job.Status == db.JobStatusWaitingForServiceNowConfiguration)
}

// handleSkippedChange updates the job status to skipped and approved for non-change ticket jobs, then saves it to the database.
func handleSkippedChange(mcmpClient *db.Client, job *db.Job) {
	logger.Info("Job is not a change ticket. Skipping creation of snow change ticket.", "id", job.ID)
	job.ChangeStatus = db.ChangeStatusSkipped
	job.ChangeCloseStatus = db.ChangeCloseStatusSkipped
	job.Status = db.JobStatusApproved
	if err := mcmpClient.UpdateJob(job); err != nil {
		logger.Error("Failed to update job", "id", job.ID, "error", err)
	}
}

// handleMissingConfig ensures the job's status is updated based on the presence and value of SnowID in the provided job.
// It updates the job to WaitingForServiceNowConfiguration if SnowID is nil or 0, else to WaitingForServiceNowEnablement.
func handleMissingConfig(mcmpClient *db.Client, job *db.Job) {
	if job.SnowID == nil || *job.SnowID == 0 {
		if job.Status != db.JobStatusWaitingForServiceNowConfiguration {
			job.Status = db.JobStatusWaitingForServiceNowConfiguration
			_ = mcmpClient.UpdateJob(job)
		}
	} else {
		if job.Status != db.JobStatusWaitingForServiceNowEnablement {
			job.Status = db.JobStatusWaitingForServiceNowEnablement
			_ = mcmpClient.UpdateJob(job)
		}
	}
}

// ensureChangeDates ensures that the job's ChangeStartDate and ChangeEndDate are set, assigning default values if nil.
func ensureChangeDates(job *db.Job) {
	now := time.Now().In(berlinLocation)
	if job.ChangeStartDate == nil {
		job.ChangeStartDate = &now
	}
	if job.ChangeEndDate == nil {
		job.ChangeEndDate = new(now.Add(1 * time.Second))
	}
}

// normalizeChangeTicketError returns typed ServiceNow errors (*snow.APIError and
// *snow.NetworkError) unchanged so that createSnowChangeTicket can evaluate the
// status code and render a readable incident. All other errors (e.g. local
// validation errors before the API call) are prefixed with the change type to
// make the message easier to understand.
func normalizeChangeTicketError(changeTypeLabel string, err error) error {
	var apiErr *snow.APIError
	var netErr *snow.NetworkError
	if errors.As(err, &apiErr) || errors.As(err, &netErr) {
		return err
	}
	return fmt.Errorf("%s konnte nicht erstellt werden: %w", changeTypeLabel, err)
}

// handleSnowChangeSuccess handles successful completion (fetch URL, Update DB)
func handleSnowChangeSuccess(mcmpClient *db.Client, snowClient *snow.Client, job *db.Job, sysID, number string) {
	changeURL, err := snowClient.GetChangeURL(sysID)
	if err != nil {
		handleSnowChangeError(mcmpClient, job, fmt.Errorf("ticket created (%s) but failed to get URL: %w", number, err))
		return
	}

	logger.Info("  -> ServiceNow Change Ticket created successfully.", "number", number)

	job.ChangeStatus = db.ChangeStatusWaitingForApproval
	job.ChangeNumber = &number
	job.ChangeSysId = &sysID
	job.ChangeLink = &changeURL
	job.Status = db.JobStatusWaitingForApproval
	// Reset the temporary error counter after a successful creation.
	job.ChangeErrorCounter = 0

	if err := mcmpClient.UpdateJob(job); err != nil {
		logger.Error("Failed to update job after success", "id", job.ID, "error", err)
	}
}

func closeSnowChangeTicket(changeCloseCode snow.ChangeCloseCode, changeCloseNote string, snowClients map[int64]*snowClient, job *db.Job, awxJob *db.AwxJob) error {
	logger.DebugPrintf("close snow change %+v\n", job)
	if job.ChangeRequired {
		if job.ChangeSysId == nil || *job.ChangeSysId == "" {
			return fmt.Errorf("change sys_id is not set for job %d, change ticket cannot be closed", job.ID)
		}
		snowClient, err := getSnowClientForJob(snowClients, job)
		if err != nil {
			return err
		}
		// The CIs of the change ticket depend on the tagging action of the job and are
		// therefore not limited to the server action anymore.
		if err := addCiToChange(snowClients, job); err != nil {
			logger.Warn("Failed to add CI to change ticket.", "jobId", job.ID, "error", err)
		}
		var actualStartDate *time.Time
		if awxJob != nil {
			actualStartDate = awxJob.AwxStartDate
		}
		closeChangeRequest := snow.ChangeCloseRequest{
			CloseCode:       changeCloseCode.String(),
			CloseNotes:      changeCloseNote,
			ActualStartDate: formatChangeDate(actualStartDate),
			ActualEndDate:   formatChangeDate(new(time.Now().In(berlinLocation))),
		}
		_, closeErr := snowClient.CloseChangeTicket(*job.ChangeSysId, closeChangeRequest)
		if closeErr != nil {
			// ServiceNow may have closed the ticket although the request failed (e.g.
			// timeout), so the outcome must not be reported as successful/failed.
			job.ChangeCloseStatus = db.ChangeCloseStatusUnknown
			return closeErr
		}
		job.ChangeCloseStatus = changeCloseStatusForCloseCode(changeCloseCode)
	}
	return nil
}
