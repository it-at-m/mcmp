package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
)

// resolveIncidentCallerID returns the ServiceNow sys_id used as the incident caller.
// The requesting user is preferred; otherwise the configured default user is used.
func resolveIncidentCallerID(job *db.Job, defaultUserSysID string) string {
	if job != nil && job.User != nil && job.User.SysID != "" {
		return job.User.SysID
	}
	return defaultUserSysID
}

// workflowOwnerTeam returns the organisation unit which owns the AWX workflow of the
// given job. The AWX organisation of the workflow job is used as the team name.
// Template jobs and workflow jobs without an organisation have no owner team, so an
// empty string is returned for them.
//
// The value is passed to handleAwxIncident as fallback for the incident assignment: for
// workflow jobs the incident is assigned to the owner of the failed node, the workflow
// owner is only used when no failed node provides an owner (e.g. for launch errors).
// Job templates do not use this helper - their owner team is taken from the AWX
// organisation of the AWX job.
func workflowOwnerTeam(job *db.Job, awxJob *db.AwxJob) string {
	if job == nil || job.AwxTemplateType != db.AwxTemplateTypeWorkflow {
		return ""
	}
	if awxJob == nil || awxJob.AwxJobOrg == nil {
		return ""
	}
	return strings.TrimSpace(*awxJob.AwxJobOrg)
}

// resolveIncidentAssignmentGroup returns the ServiceNow sys_id of the assignment group
// an incident has to be assigned to.
//
// The owner team is looked up in the DEPARTMENTS map of the configuration. If the map
// has no usable entry for the team, the configured DefaultIncidentOwnerTeam is used.
//
// An empty string is returned only if neither a department nor a default owner team is
// configured. In that case ServiceNow rejects the incident creation, which is intended:
// the configuration has to be fixed instead of silently creating unassigned incidents.
// The value is used as-is for snow.IncidentObject.AssignmentGroup, where the empty
// string means "not set".
func resolveIncidentAssignmentGroup(departments map[string]string, ownerTeam string, defaultOwnerTeamSysID string) string {
	team := strings.TrimSpace(ownerTeam)

	if team != "" {
		if sysID, ok := lookupDepartment(departments, team); ok {
			if trimmed := strings.TrimSpace(sysID); trimmed != "" {
				return trimmed
			}
			logger.Warn("DEPARTMENTS entry has an empty sys_id. Falling back to the default incident owner team", "team", team)
		} else {
			logger.Warn("No DEPARTMENTS entry found for team. Falling back to the default incident owner team", "team", team)
		}
	}

	if trimmed := strings.TrimSpace(defaultOwnerTeamSysID); trimmed != "" {
		return trimmed
	}

	logger.Error("No assignment group for the incident could be determined. Neither DEPARTMENTS nor DefaultIncidentOwnerTeam is configured")
	return ""
}

// resolveIncidentAssignmentGroupWithMapping behaves like resolveIncidentAssignmentGroup
// but additionally reports whether the owner team was found in the DEPARTMENTS map. This
// allows the incident description to tell the operator that the default owner team was
// used because no explicit mapping exists.
func resolveIncidentAssignmentGroupWithMapping(departments map[string]string, ownerTeam string, defaultOwnerTeamSysID string) (string, bool) {
	team := strings.TrimSpace(ownerTeam)

	if team != "" {
		if sysID, ok := lookupDepartment(departments, team); ok {
			if trimmed := strings.TrimSpace(sysID); trimmed != "" {
				return trimmed, true
			}
			logger.Warn("DEPARTMENTS entry has an empty sys_id. Falling back to the default incident owner team", "team", team)
		} else {
			logger.Warn("No DEPARTMENTS entry found for team. Falling back to the default incident owner team", "team", team)
		}
	}

	if trimmed := strings.TrimSpace(defaultOwnerTeamSysID); trimmed != "" {
		return trimmed, false
	}

	logger.Error("No assignment group for the incident could be determined. Neither DEPARTMENTS nor DefaultIncidentOwnerTeam is configured")
	return "", false
}

// lookupDepartment returns the sys_id configured for the given team.
//
// Viper normalises all configuration keys to lower case while loading the file, so the
// [DEPARTMENTS] entry "IBS48" arrives as "ibs48" in the map. A case sensitive lookup would
// therefore never match the team name returned by workflowOwnerTeam.
func lookupDepartment(departments map[string]string, team string) (string, bool) {
	if sysID, ok := departments[team]; ok {
		return sysID, true
	}

	trimmedTeam := strings.TrimSpace(team)
	for key, sysID := range departments {
		if strings.EqualFold(strings.TrimSpace(key), trimmedTeam) {
			return sysID, true
		}
	}

	return "", false
}

// finalizeJobAfterUnresolvedIncident finishes a job whose ServiceNow incident was
// closed as 'not solved'. At that moment the change request is usually still open,
// because the job is aborted before the change can be closed. The change is
// therefore closed as unsuccessful here, using the resolution text of the incident
// as close note, and the job is finished with an error.
//
// A temporary error while closing the change request leaves the job in the
// incident_failed state, so the closure is retried on the next scheduler run. Only
// after the change request is closed (or a permanent error occurred) the job is
// finished, so an open change request cannot be forgotten.
func finalizeJobAfterUnresolvedIncident(mcmpClient *db.Client, snowClients map[int64]*snowClient, job *db.Job) error {
	abortMessage := "Der zugehörige Incident wurde mit dem Status 'Nicht gelöst' geschlossen."

	if closeErr := closeChangeTicketOnUnresolvedIncident(mcmpClient, snowClients, job); closeErr != nil {
		if isTemporarySnowError(closeErr) {
			// Keep the status, so the closure is retried on the next run.
			return closeErr
		}

		// A permanent error would occur again on every run, so the job is finished
		// below. The change request then stays open in ServiceNow, which must not only
		// be logged: the error is persisted on the job so the responsible team can
		// close the change manually.
		changeRef := ""
		if job.ChangeNumber != nil && strings.TrimSpace(*job.ChangeNumber) != "" {
			changeRef = " " + strings.TrimSpace(*job.ChangeNumber)
		}
		closeErrMsg := fmt.Sprintf("Der Change Request%s konnte nicht geschlossen werden und ist in ServiceNow weiterhin offen: %v", changeRef, closeErr)
		logger.Error("Failed to close the change ticket of the aborted job. The change request stays open in ServiceNow",
			"id", job.ID, "changeNumber", changeRef, "error", closeErr)

		if job.ChangeError != nil && strings.TrimSpace(*job.ChangeError) != "" {
			combined := *job.ChangeError + "\n" + closeErrMsg
			job.ChangeError = &combined
		} else {
			job.ChangeError = &closeErrMsg
		}
		abortMessage = abortMessage + "\n" + closeErrMsg
	}

	job.JobEndDate = new(time.Now().In(berlinLocation))
	job.Notification = true
	job.Status = db.JobStatusFailed

	// The callback of the incident normally already documented the abort on the job.
	// Only a job without text gets a generic message, so a more detailed existing
	// error description is not overwritten.
	if job.Title == nil || strings.TrimSpace(*job.Title) == "" {
		job.Title = replaceVariables(job.ActionErrorTitle, abortMessage)
	}
	if job.Description == nil || strings.TrimSpace(*job.Description) == "" {
		job.Description = replaceVariables(job.ActionErrorDescription, abortMessage)
	}

	return mcmpClient.UpdateJob(job)
}

// recoverJobFromClosedIncident checks the latest incident for job and, if closed, syncs the job's change, quick discovery,
// tagging, and AWX statuses with the incident outcome before updating the job.
// It returns false without error when no incident exists or the incident is still open, and true after a successful update.
func recoverJobFromClosedIncident(mcmpClient *db.Client, job *db.Job) (bool, error) {
	incident, err := mcmpClient.FindLatestIncidentForJob(job.ID)
	if err != nil {
		return false, err
	}
	if incident == nil || incident.Status == db.IncidentStatusOpen {
		return false, nil
	}

	logger.Warn("Job wartet auf einen bereits geschlossenen Incident. Job-Status wird nachgezogen",
		"id", job.ID, "incidentId", incident.ID, "incidentStatus", incident.Status)

	if incident.Status == db.IncidentStatusFailed {
		// Der Scheduler schließt im incident_failed-Block den offenen Change Request.
		job.Status = db.JobStatusIncidentFailed
	} else {
		// resolved: dieselben Transitionen wie im Incident-Callback anwenden.
		if job.ChangeStatus == db.ChangeStatusWaitingForIncidentResolution {
			if incident.RetryOnResolve {
				job.ChangeStatus = db.ChangeStatusNew
				job.Status = db.JobStatusNew
			} else {
				job.ChangeStatus = db.ChangeStatusFailed
				job.Status = db.JobStatusFailed
			}
		}
		if job.QuickDiscoveryStatus == db.QuickdiscoveryStatusWaitingForIncidentResolution {
			job.QuickDiscoveryStatus = db.QuickdiscoveryStatusNew
			job.Status = db.JobStatusAwxCompleted
		}
		if job.TaggingStatus == db.TaggingStatusWaitingForIncidentResolution {
			job.TaggingStatus = db.TaggingStatusNew
			job.Status = db.JobStatusQuickdiscoveryCompleted
		}
		if job.AwxStatus == db.AwxStatusWaitingForIncidentResolution {
			job.AwxStatus = db.AwxStatusIncidentSuccessful
			job.Status = db.JobStatusAwxCompleted
		}
	}

	if err := mcmpClient.UpdateJob(job); err != nil {
		return false, err
	}
	return true, nil
}
