package main

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/snow"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
)

const (
	// MaxChangeErrorRetries is the number of consecutive temporary errors
	// (ServiceNow or the OAuth endpoint not reachable, HTTP 5xx, HTTP 429) after
	// which the change ticket creation is given up and the job is failed.
	// The counter is stored per job in cmp.job.change_error_counter.
	MaxChangeErrorRetries = 10
)

// snowChangeErrorInfo contains a human readable description of a failed change
// ticket creation in ServiceNow.
type snowChangeErrorInfo struct {
	Summary   string // compact, human readable error message
	Details   string // technical details (change type, HTTP status, response body, ...)
	Hint      string // suggested resolution for the responsible team
	Permanent bool   // true if a retry without changes will not help
	IsNetwork bool   // true if ServiceNow or the OAuth endpoint was not reachable
}

// retryableChangeErrorMessages contains the ServiceNow error messages for which a
// new attempt to create the change request is useful after the cause has been fixed
// in ServiceNow. Only for these errors the created incident is flagged with
// retry_on_resolve = true, so that closing the incident with the state 'resolved'
// triggers a new change creation. All other errors open an incident as well, but
// closing the incident does not retry the change creation, because the same error
// would occur again.
var retryableChangeErrorMessages = []string{
	"No Business Service Offering found for the Application Service",
	"The assignment group is not of type Assignable.",
}

// describeSnowChangeError evaluates the typed errors returned by the ServiceNow
// client and returns a human readable description which is used for the job
// fields and for the incident created in ServiceNow.
func describeSnowChangeError(changeType string, err error) snowChangeErrorInfo {
	changeTypeLabel := "Change Request"
	switch changeType {
	case ChangeTypeNormal:
		changeTypeLabel = "Normal-Change"
	case ChangeTypeStandard:
		changeTypeLabel = "Standard-Change"
	}

	var apiErr *snow.APIError
	var netErr *snow.NetworkError

	switch {
	case errors.As(err, &apiErr):
		// ServiceNow answered the request with an HTTP error.
		// For 4xx, apiErr.Error() contains exactly the message returned by
		// ServiceNow (e.g. "An assignment group or an assigned user or both must be specified!").
		info := snowChangeErrorInfo{
			Summary:   apiErr.Error(),
			Permanent: apiErr.IsClientError(),
			Details:   fmt.Sprintf("Change-Typ: %s\nHTTP-Status: %d", changeTypeLabel, apiErr.StatusCode),
		}
		if body := strings.TrimSpace(apiErr.Body); body != "" && body != apiErr.Message {
			info.Details += fmt.Sprintf("\nAntwort von ServiceNow: %s", body)
		}
		info.Hint = serviceNowStatusHint(apiErr.StatusCode)
		return info

	case errors.As(err, &netErr):
		// ServiceNow or the OAuth endpoint could not be reached
		// (DNS resolution, TCP/TLS, timeout, proxy).
		info := snowChangeErrorInfo{
			Summary:   fmt.Sprintf("Die ServiceNow-API ist nicht erreichbar (%s).", changeTypeLabel),
			IsNetwork: true,
			Details: fmt.Sprintf("Change-Typ: %s\nAnfrage: %s %s\nUrsache: %v",
				changeTypeLabel, netErr.Method, netErr.URL, netErr.Err),
		}
		switch {
		case netErr.IsDNSError():
			info.Details += "\nKlassifikation: DNS-Auflösung fehlgeschlagen"
		case netErr.IsTimeout():
			info.Details += "\nKlassifikation: Zeitüberschreitung"
		default:
			info.Details += "\nKlassifikation: Netzwerk-/Verbindungsfehler"
		}
		info.Hint = "Bitte prüfen Sie die Netzwerkverbindung, die DNS-Auflösung, den Proxy sowie die Verfügbarkeit von ServiceNow."
		return info

	default:
		return snowChangeErrorInfo{
			Summary: err.Error(),
			Details: fmt.Sprintf("Change-Typ: %s", changeTypeLabel),
			Hint:    "Bitte prüfen Sie die Fehlermeldung und die Stammdaten (Anwendungsservice, Zuordnungsgruppe, Change-Template) des Jobs in der MCMP.",
		}
	}
}

// serviceNowStatusHint returns a resolution hint for the HTTP status code
// returned by ServiceNow.
func serviceNowStatusHint(statusCode int) string {
	switch {
	case statusCode == http.StatusBadRequest:
		return "ServiceNow hat die Anfrage abgelehnt. Bitte prüfen Sie die im Fehlertext genannten Stammdaten (z. B. Anwendungsservice, Zuordnungsgruppe, CI, Standard-Change-Template oder die übergebenen Variablen) und korrigieren Sie diese."
	case statusCode == http.StatusUnauthorized:
		return "Die MCMP konnte sich nicht bei ServiceNow authentifizieren. Bitte prüfen Sie die OAuth-Konfiguration (Client-ID, Client-Secret und Token-URL)."
	case statusCode == http.StatusForbidden:
		return "Der MCMP fehlt die Berechtigung für diese Aktion. Bitte prüfen Sie die Rollen des technischen ServiceNow-Benutzers."
	case statusCode == http.StatusNotFound:
		return "Der aufgerufene ServiceNow-Endpunkt bzw. das referenzierte Objekt wurde nicht gefunden. Bitte prüfen Sie die ServiceNow-Konfiguration."
	case statusCode == http.StatusTooManyRequests:
		return "ServiceNow hat zu viele Anfragen registriert. Bitte versuchen Sie es zu einem späteren Zeitpunkt erneut."
	case statusCode >= 500:
		return "ServiceNow hat einen internen Fehler gemeldet. Bitte versuchen Sie es zu einem späteren Zeitpunkt erneut bzw. wenden Sie sich an die ServiceNow-Administration."
	default:
		return "Bitte prüfen Sie die Fehlermeldung und die Stammdaten des Jobs in der MCMP."
	}
}

// formatSnowChangeErrorText returns the readable summary plus the technical
// details as a single string (e.g. for the job error fields).
func formatSnowChangeErrorText(info snowChangeErrorInfo) string {
	text := info.Summary
	if details := strings.TrimSpace(info.Details); details != "" {
		text = fmt.Sprintf("%s\n%s", text, details)
	}
	return text
}

// isRetryableChangeError reports whether the given change creation error is
// expected to be fixable in ServiceNow, so that a new attempt to create the change
// request can be successful. Errors which are not explicitly listed in
// retryableChangeErrorMessages are treated as not retryable.
func isRetryableChangeError(err error) bool {
	if err == nil {
		return false
	}

	message := err.Error()

	// For typed ServiceNow errors the plain message returned by ServiceNow is the
	// most reliable source (the wrapped error contains HTTP status and body).
	var apiErr *snow.APIError
	if errors.As(err, &apiErr) && apiErr.Message != "" {
		message = apiErr.Message
	}

	for _, retryableMessage := range retryableChangeErrorMessages {
		if strings.Contains(message, retryableMessage) {
			return true
		}
	}
	return false
}

// isTemporarySnowError reports whether the change ticket creation should be
// retried on the next scheduler run instead of failing the job immediately.
//
// Temporary means the request never reached ServiceNow (DNS, TCP, TLS, timeout)
// or ServiceNow answered with a server side error (HTTP 5xx) or a rate limit
// (HTTP 429). In these cases an incident cannot be created in ServiceNow either,
// so the job is left in its current status and retried on the next run.
func isTemporarySnowError(err error) bool {
	if isMissingSnowClientError(err) {
		return true
	}

	if _, ok := errors.AsType[*snow.NetworkError](err); ok {
		return true
	}

	if apiErr, ok := errors.AsType[*snow.APIError](err); ok {
		return apiErr.StatusCode >= 500 || apiErr.StatusCode == http.StatusTooManyRequests
	}

	return false
}

// handleTemporarySnowChangeError handles temporary errors (ServiceNow or the OAuth
// endpoint not reachable, HTTP 5xx or 429). The job status is left unchanged, so the
// change ticket creation is retried on the next scheduler run. The retry counter of
// the job (change_error_counter) is incremented on every attempt; once
// MaxChangeErrorRetries is exceeded the job is failed.
//
// No ServiceNow incident is created for temporary errors, because ServiceNow itself
// is not reachable in that situation.
func handleTemporarySnowChangeError(mcmpClient *db.Client, job *db.Job, jobErr error, changeType string) {
	info := describeSnowChangeError(changeType, jobErr)
	job.ChangeErrorCounter++

	if job.ChangeErrorCounter > MaxChangeErrorRetries {
		logger.Error("Retry limit for ServiceNow change ticket creation exceeded. Failing job",
			"id", job.ID,
			"changeType", changeType,
			"attempts", job.ChangeErrorCounter,
			"maxRetries", MaxChangeErrorRetries,
			"error", jobErr,
		)

		errorMsg := fmt.Sprintf("%s\n\nDer Change Request wurde nach %d fehlgeschlagenen Versuchen endgültig abgebrochen.",
			formatSnowChangeErrorText(info), MaxChangeErrorRetries)
		handleSnowChangeError(mcmpClient, job, errors.New(errorMsg))
		return
	}

	logger.Warn("Temporary error while creating ServiceNow change ticket. Job status left unchanged, retrying on next run",
		"id", job.ID,
		"changeType", changeType,
		"attempt", job.ChangeErrorCounter,
		"maxAttempts", MaxChangeErrorRetries,
		"error", jobErr,
	)

	errorMsg := formatSnowChangeErrorText(info)
	job.ChangeError = &errorMsg
	if updateErr := mcmpClient.UpdateJob(job); updateErr != nil {
		logger.Error("Failed to persist change error counter", "id", job.ID, "error", updateErr)
	}
}

// handleSnowChangeIncident handles the creation of an incident when a change ticket fails.
// The incident description contains a human readable message, the technical details
// (e.g. the HTTP status returned by ServiceNow) and a hint how to resolve the problem.
func handleSnowChangeIncident(callbackURLIncident string, mcmpClient *db.Client, snowClient *snow.Client, job *db.Job, changeErr error, changeType string) {
	// Build the error description including details and a resolution hint.
	info := describeSnowChangeError(changeType, changeErr)

	// Only errors which can be fixed in ServiceNow lead to a new attempt after the
	// incident has been resolved. All other errors are documented in the incident,
	// but closing it must not retry the change creation.
	retryOnResolve := isRetryableChangeError(changeErr)

	logger.Warn("Creating Incident because ServiceNow change ticket failed",
		"jobId", job.ID,
		"changeType", changeType,
		"permanent", info.Permanent,
		"networkError", info.IsNetwork,
		"retryOnResolve", retryOnResolve,
		"error", changeErr)

	errorMessage := info.Summary
	callerID := resolveIncidentCallerID(job, defaultServiceNowUserSysID)

	title := ""
	if job.Title != nil {
		title = fmt.Sprintf("[MCMP] %d : %s", job.ID, *job.Title)
	} else {
		title = fmt.Sprintf("[MCMP] Job-ID %d", job.ID)
	}
	title = truncateString(title, maxChangeShortDescriptionLen)

	// Build a structured incident description: context, error message,
	// technical details and a concrete resolution hint.
	descriptionBuilder := &strings.Builder{}
	descriptionBuilder.WriteString(fmt.Sprintf("Die MCMP (%s) konnte keinen Change Request für den Job mit der ID %d erstellen.\n\n", identifier, job.ID))
	descriptionBuilder.WriteString(fmt.Sprintf("\nFehlermeldung:\n%s\n", info.Summary))
	if details := strings.TrimSpace(info.Details); details != "" {
		descriptionBuilder.WriteString(fmt.Sprintf("\nDetails:\n%s\n", details))
	}
	if hint := strings.TrimSpace(info.Hint); hint != "" {
		descriptionBuilder.WriteString(fmt.Sprintf("\nHinweis zur Behebung:\n%s\n", hint))
	}
	descriptionBuilder.WriteString("\nBitte prüfen Sie die Fehlerursache und leiten Sie das Ticket gegebenenfalls an das zuständige Team zur Behebung weiter.\n\n")
	descriptionBuilder.WriteString("Hinweise zur weiteren Verarbeitung:\n")
	if retryOnResolve {
		descriptionBuilder.WriteString("- Wird dieser Incident mit dem Status 'Gelöst' geschlossen, startet die MCMP automatisch einen neuen Versuch, den Change Request zu eröffnen.\n")
		descriptionBuilder.WriteString("- Wird der Incident mit dem Status 'Nicht gelöst' geschlossen, wird der zugehörige Job in der MCMP endgültig mit einem Fehler abgebrochen.")
	} else {
		descriptionBuilder.WriteString("- Dieser Fehler kann durch einen erneuten Aufruf nicht behoben werden. Wird dieser Incident mit dem Status 'Gelöst' geschlossen, wird deshalb kein neuer Change Request eröffnet; der zugehörige Job wird in der MCMP endgültig mit einem Fehler abgebrochen.\n")
		descriptionBuilder.WriteString("- Wird der Incident mit dem Status 'Nicht gelöst' geschlossen, wird der zugehörige Job in der MCMP ebenfalls endgültig mit einem Fehler abgebrochen.")
	}
	description := descriptionBuilder.String()

	jobIncident := db.JobIncident{
		JobID:            job.ID,
		Status:           db.IncidentStatusOpen,
		SourceType:       db.IncidentSourceTypeChange,
		ShortDescription: &title,
		Description:      &description,
		CallerSysID:      &callerID,
		CmdbCiSysID:      new(getApplicationAserviceSysID(job)),
		RetryOnResolve:   retryOnResolve,
	}

	if err := mcmpClient.SaveJobIncident(&jobIncident); err != nil {
		logger.Error("Failed to save job incident to database", "jobId", job.ID, "error", err)
		handleSnowChangeError(mcmpClient, job, changeErr)
		return
	}

	// 2. Open Incident in ServiceNow
	incidentRequest := snow.IncidentRequest{
		CallbackUrl: fmt.Sprintf("%s%d", callbackURLIncident, jobIncident.ID),
		Incident: snow.IncidentObject{
			ShortDescription: *jobIncident.ShortDescription,
			Description:      *jobIncident.Description,
			CallerID:         callerID,
			CmdbCi:           getApplicationAserviceSysID(job),
		},
	}

	incidentResponse, err := snowClient.CreateIncident(incidentRequest)
	if err != nil {
		jobIncident.Status = db.IncidentStatusFailed
		jobIncident.ErrorMessage = new(err.Error())
		_ = mcmpClient.UpdateJobIncident(&jobIncident)

		// ServiceNow might have become unreachable between the change request and
		// the incident creation. Leave the job status unchanged in that case, so the
		// next scheduler run retries the complete flow. Failing the job here would
		// turn a temporary outage into a final error.
		if isTemporarySnowError(err) {
			logger.Warn("Temporary error creating ServiceNow incident. Job status left unchanged, retrying on next run",
				"jobId", job.ID,
				"error", err,
			)
			return
		}

		logger.Error("Failed to create ServiceNow incident", "jobId", job.ID, "error", err)
		handleSnowChangeError(mcmpClient, job, changeErr)
		return
	}

	// 3. Update Job Incident with ServiceNow response
	jobIncident.IncidentSysID = incidentResponse.SysID
	jobIncident.IncidentNumber = &incidentResponse.Number
	if incidentLink, linkErr := snowClient.GetIncidentURL(incidentResponse.SysID); linkErr != nil {
		logger.Warn("Cannot build ServiceNow incident link", "jobId", job.ID, "incidentSysId", incidentResponse.SysID, "error", linkErr)
	} else {
		jobIncident.IncidentLink = &incidentLink
	}

	if err := mcmpClient.UpdateJobIncident(&jobIncident); err != nil {
		logger.Error("Failed to update job incident with ServiceNow data", "jobId", job.ID, "error", err)
	}

	// 4. Update Job status
	job.ChangeStatus = db.ChangeStatusWaitingForIncidentResolution
	job.Status = db.JobStatusWaitingForIncidentResolution
	job.ChangeError = &errorMessage
	job.Title = replaceVariables(job.ActionErrorTitle, errorMessage)
	job.Description = replaceVariables(job.ActionErrorDescription, errorMessage)

	if err := mcmpClient.UpdateJob(job); err != nil {
		logger.Error("Failed to update job status after incident creation", "jobId", job.ID, "error", err)
	}
}

// handleSnowChangeError manages errors that occur while creating ServiceNow change tickets for a given job.
func handleSnowChangeError(mcmpClient *db.Client, job *db.Job, err error) {
	logger.Warn("Failed to create ServiceNow change ticket for job ID", "id", job.ID, "error", err)

	errorMsg := err.Error()
	job.ChangeStatus = db.ChangeStatusFailed
	job.Status = db.JobStatusFailed
	job.ChangeError = &errorMsg
	job.Title = replaceVariables(job.ActionErrorTitle, errorMsg)
	job.Description = replaceVariables(job.ActionErrorDescription, errorMsg)

	if updateErr := mcmpClient.UpdateJob(job); updateErr != nil {
		logger.Error("Failed to update job after snow error", "id", job.ID, "error", updateErr)
	}
}
