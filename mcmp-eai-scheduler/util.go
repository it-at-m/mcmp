package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
)

// maxChangeShortDescriptionLen is the maximum length of the short description of a
// ServiceNow change request.
const maxChangeShortDescriptionLen = 160

var ansiRegex = regexp.MustCompile("\x1b\\[[0-9;]*[a-zA-Z]")

// ensureTrailingSlash removes leading/trailing whitespace and checks if a string
// ends with "/", adding it if necessary.
//
// Parameters:
//   - s: The string to check
//
// Returns:
//   - string: The trimmed string with guaranteed trailing "/"
func ensureTrailingSlash(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasSuffix(s, "/") {
		return s + "/"
	}
	return s
}

// getApplicationAserviceSysID retrieves the SysID of the Appservice from the provided job object if available.
func getApplicationAserviceSysID(job *db.Job) string {
	if job.Appservice != nil && job.Appservice.SysID != "" {
		return job.Appservice.SysID
	}
	return ""
}

// formatChangeDate formats a given time.Time pointer as an ISO8601 string with milliseconds and Z-UTC suffix.
func formatChangeDate(changeDate *time.Time) string {
	var t time.Time

	if changeDate == nil {
		t = time.Now().In(berlinLocation)
	} else {
		t = *changeDate
	}

	// Format as ISO8601 with milliseconds and Z-suffix (UTC)
	return t.Format("2006-01-02T15:04:05.000Z")
}

// replaceVariables replaces the placeholder ${error} in the given message string with the provided errorMessage value.
func replaceVariables(message *string, errorMessage string) *string {
	// Fallback, wenn keine Vorlage gesetzt ist
	tmpl := ""
	if message != nil && *message != "" {
		tmpl = *message
	}
	result := tmpl

	// Replace ${error} with errorMessage
	result = strings.ReplaceAll(result, "${error}", errorMessage)

	return &result
}

// updateAwxJobDates updates the start and end dates of an AWX job record based on
// the timestamps returned by AWX.
func updateAwxJobDates(awxJob *db.AwxJob, started time.Time, finished time.Time) {
	if !started.IsZero() {
		awxJob.AwxStartDate = new(started.In(berlinLocation))
	}
	if !finished.IsZero() {
		awxJob.AwxEndDate = new(finished.In(berlinLocation))
	} else {
		awxJob.AwxEndDate = new(time.Now().In(berlinLocation))
	}
}

// isUUID checks if a string is a valid UUID.
func isUUID(s string) bool {
	_, err := uuid.Parse(s)
	return err == nil
}

// stripANSI removes ANSI escape codes (like colors) from a given string.
func stripANSI(str string) string {
	return ansiRegex.ReplaceAllString(str, "")
}

// mapAwxRawStatus maps the raw AWX job status string to the MCMP awx_status enum
// stored in cmp.awx_job.awx_job_status. AWX states without a direct MCMP
// equivalent (pending, waiting, new, ...) are treated as still running.
func mapAwxRawStatus(raw string) db.AwxStatus {
	switch raw {
	case "successful":
		return db.AwxStatusSuccessful
	case "failed":
		return db.AwxStatusFailed
	case "error":
		return db.AwxStatusError
	case "canceled":
		return db.AwxStatusCanceled
	default:
		return db.AwxStatusRunning
	}
}

// buildChangeShortDescription builds the short description of a change request in
// the form "[MCMP] <username> : <text>". The username part is omitted if no
// username is available. The result is truncated to maxChangeShortDescriptionLen.
func buildChangeShortDescription(username string, text string) string {
	shortDescription := "[MCMP] " + text
	if username != "" {
		shortDescription = fmt.Sprintf("[MCMP] %s : %s", username, text)
	}
	return truncateString(shortDescription, maxChangeShortDescriptionLen)
}

// truncateString limits s to maxLen characters without breaking multi-byte characters.
func truncateString(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen-3]) + "..."
}
