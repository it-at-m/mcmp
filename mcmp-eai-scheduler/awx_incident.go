package main

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/snow"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
)

// isAwxFailureStatus reports whether the given AWX status represents a failed AWX job.
func isAwxFailureStatus(status db.AwxStatus) bool {
	switch status {
	case db.AwxStatusFailed, db.AwxStatusError, db.AwxStatusCanceled, db.AwxStatusLogicalFailed, db.AwxStatusIncidentFailed:
		return true
	default:
		return false
	}
}

// isQuickDiscoveryFailureStatus reports whether the given quick discovery status
// represents a failed discovery. After such a status no CI was discovered, so the
// tagging phase must be skipped.
func isQuickDiscoveryFailureStatus(status db.QuickdiscoveryStatus) bool {
	switch status {
	case db.QuickdiscoveryStatusFailed, db.QuickdiscoveryStatusError, db.QuickdiscoveryStatusCanceled:
		return true
	default:
		return false
	}
}

// awxLabelsNotAllowedSummary builds the incident summary for a launch which was
// rejected because the AWX template does not allow setting labels on launch. The
// summary names the MCMP job and the template ID so the operator can fix the
// correct template in AWX.
func awxLabelsNotAllowedSummary(job *db.Job) string {
	templateType := "AWX-Job-Template"
	if job != nil && job.AwxTemplateType == db.AwxTemplateTypeWorkflow {
		templateType = "AWX-Workflow-Template"
	}
	if job != nil && job.AwxTemplateID != nil {
		return fmt.Sprintf("Der AWX-Job konnte nicht gestartet werden: Am %s %d (MCMP-Job %d) ist die Option \"Prompt on launch\" für Labels nicht aktiviert (ask_labels_on_launch ist false).",
			templateType, *job.AwxTemplateID, job.ID)
	}
	return "Der AWX-Job konnte nicht gestartet werden: Am AWX-Template ist die Option \"Prompt on launch\" für Labels nicht aktiviert (ask_labels_on_launch ist false)."
}

// describeAwxLaunchError returns a human readable summary, technical details and
// a resolution hint for a permanent AWX launch error.
func describeAwxLaunchError(launchErr *PermanentLaunchError, job *db.Job) (string, string, string) {
	if launchErr == nil {
		return "Der AWX-Job konnte nicht gestartet werden.", "", "Bitte prüfen Sie die AWX-Konfiguration und den fehlgeschlagenen Start im AWX-Webinterface."
	}

	// StatusCode 0 means the error did not originate from an HTTP response, e.g.
	// when the AWX response body does not match the expected client schema.
	// Printing "HTTP 0" in that case would be wrong and confuse the incident reader.
	var summary string
	switch {
	case launchErr.LabelsNotAllowed:
		summary = awxLabelsNotAllowedSummary(job)
	case launchErr.StatusCode != 0:
		// Only the response body is appended, not the AWX client message: that
		// message already contains "HTTP <code>", which would duplicate the
		// "(HTTP <code>)" prefix added here.
		summary = fmt.Sprintf("Der AWX-Job konnte nicht gestartet werden (HTTP %d)", launchErr.StatusCode)
		if launchErr.ResponseBody != "" {
			summary = fmt.Sprintf("%s: %s", summary, launchErr.ResponseBody)
		}
	default:
		summary = "Der AWX-Job konnte nicht gestartet werden: Die Antwort von AWX konnte nicht ausgewertet werden (Schema-Decode-Fehler)."
	}

	details := &strings.Builder{}
	details.WriteString(fmt.Sprintf("AWX-Template-Typ: %s\n", job.AwxTemplateType))
	if job.AwxTemplateID != nil {
		details.WriteString(fmt.Sprintf("AWX-Template-ID: %d\n", *job.AwxTemplateID))
	}
	if job.Awx.ApiEndpoint != "" {
		details.WriteString(fmt.Sprintf("AWX-API-Endpunkt: %s\n", job.Awx.ApiEndpoint))
	}
	// Only print an "HTTP-Status" line for a real HTTP error. In the other two cases
	// the line names the actual root cause, so the incident reader can recognize it
	// at a glance instead of being misled by an "HTTP-Status" prefix.
	switch {
	case launchErr.StatusCode != 0:
		details.WriteString(fmt.Sprintf("HTTP-Status: %d\n", launchErr.StatusCode))
	case launchErr.LabelsNotAllowed:
		details.WriteString("Fehlerursache: Das AWX-Template erlaubt kein Setzen von Labels beim Start (ask_labels_on_launch ist false), daher wurde kein AWX-Job gestartet.\n")
	default:
		details.WriteString("Fehlerursache: Die Antwort von AWX konnte nicht ausgewertet werden (Schema-Decode-Fehler).\n")
		if launchErr.ResponseBody != "" {
			details.WriteString(fmt.Sprintf("AWX-Antwort: %s\n", launchErr.ResponseBody))
		}
		if launchErr.Err != nil {
			details.WriteString(fmt.Sprintf("Ursache: %v\n", launchErr.Err))
		}
	}

	hint := awxStatusHint(launchErr.StatusCode)
	if launchErr.LabelsNotAllowed {
		// The template has to be changed in AWX before a launch can succeed. After the
		// incident is resolved, the next scheduler run retries the launch automatically.
		hint = "Aktivieren Sie im AWX-Template die Option \"Prompt on launch\" für Labels. " +
			"Lösen Sie den Incident anschließend als gelöst, damit die MCMP den AWX-Job erneut startet."
	} else if launchErr.StatusCode == 0 {
		// awxStatusHint cannot interpolate the job ID, so the concrete label is built
		// here where the job is known.
		hint = fmt.Sprintf("Die Antwort (Schema-Decode-Fehler) von AWX konnte nicht ausgewertet werden. "+
			"Bitte prüfen Sie im AWX-Webinterface, ob unter dem Label %s ein Job gestartet wurde, "+
			"und starten Sie den Job nicht erneut, solange dieser AWX-Job läuft. "+
			"Informieren Sie das MCMP-Team.",
			mcmpLabelName(job))
	}

	return summary, details.String(), hint
}

// awxStatusHint returns a resolution hint for an HTTP error returned by AWX.
func awxStatusHint(statusCode int) string {
	switch statusCode {
	// No HTTP status: the AWX response could not be decoded. The caller overrides this
	// hint with one that contains the concrete job ID.
	case 0:
		return "Die Antwort von AWX konnte nicht ausgewertet werden. Bitte prüfen Sie im AWX-Webinterface, ob der Job gestartet wurde, und informieren Sie das MCMP-Team."
	case http.StatusBadRequest:
		return "AWX hat den Start des Jobs abgelehnt. Bitte prüfen Sie das AWX-Template, das Inventar, die Credentials sowie die übergebenen Extra-Variablen und korrigieren Sie die Konfiguration."
	case http.StatusUnauthorized:
		return "Die MCMP konnte sich nicht bei AWX authentifizieren. Bitte prüfen Sie die AWX-Zugangsdaten (Benutzername und Passwort/Token)."
	case http.StatusForbidden:
		return "Der MCMP fehlt die Berechtigung zum Starten des AWX-Jobs. Bitte prüfen Sie die Rollen und Berechtigungen des technischen AWX-Benutzers."
	case http.StatusNotFound:
		return "Das AWX-Template, das Inventar oder eine referenzierte Ressource wurde nicht gefunden. Bitte prüfen Sie die AWX-Konfiguration des Jobs."
	case http.StatusTooManyRequests:
		return "AWX hat zu viele Anfragen registriert. Bitte versuchen Sie es zu einem späteren Zeitpunkt erneut."
	default:
		return "Bitte prüfen Sie die AWX-Konfiguration des Jobs und den fehlgeschlagenen Start im AWX-Webinterface."
	}
}

// isStatusOnlyMessage reports whether the given message only repeats one of the known
// AWX status values and therefore does not describe the actual error cause. Such a
// message must not be used as incident summary, otherwise the reader sees
// "Fehlermeldung: AWX-Status: failed" instead of the real cause.
func isStatusOnlyMessage(message string, statuses ...string) bool {
	normalized := strings.ToLower(strings.TrimSpace(message))
	if normalized == "" {
		return true
	}
	prefixes := []string{"awx-status:", "awx status:", "awx-job-status:", "mcmp-awx-status:", "status:"}
	for _, status := range statuses {
		status = strings.ToLower(strings.TrimSpace(status))
		if status == "" {
			continue
		}
		if normalized == status {
			return true
		}
		for _, prefix := range prefixes {
			if rest := strings.TrimPrefix(normalized, prefix); rest != normalized && strings.TrimSpace(rest) == status {
				return true
			}
		}
	}
	return false
}

// describeAwxJobError returns a human readable summary, technical details and a
// resolution hint for a failed AWX job status.
func describeAwxJobError(job *db.Job, awxJob *db.AwxJob, processErr error) (string, string, string) {
	status := job.AwxStatus.String()
	awxStatus := ""
	if awxJob != nil {
		awxStatus = awxJob.AwxJobStatus.String()
	}

	// Candidate messages ordered by relevance. Messages that only repeat the AWX status
	// are skipped, otherwise the incident would show a status line as "Fehlermeldung"
	// and hide the actual cause from the reader.
	var candidates []string
	if awxJob != nil {
		if awxJob.AwxError != nil {
			candidates = append(candidates, *awxJob.AwxError)
		}
		if awxJob.AwxJobReturnMessage != nil {
			candidates = append(candidates, *awxJob.AwxJobReturnMessage)
		}
		if awxJob.AwxJobErrorMessage != nil {
			candidates = append(candidates, *awxJob.AwxJobErrorMessage)
		}
	}
	if processErr != nil {
		candidates = append(candidates, processErr.Error())
	}

	errorMessage := ""
	for _, candidate := range candidates {
		candidate = strings.TrimSpace(candidate)
		if isStatusOnlyMessage(candidate, status, awxStatus) {
			continue
		}
		errorMessage = candidate
		break
	}
	if errorMessage == "" {
		errorMessage = fmt.Sprintf("Der AWX-Job wurde mit dem Status '%s' beendet.", status)
	}

	details := &strings.Builder{}
	// The common AWX fields (template name, job ID, job status, job link and owner) are
	// rendered centrally by handleAwxIncident for every AWX incident. Only fields which
	// provide information beyond those are collected here.
	// The MCMP status is only interesting when it differs from the AWX status; otherwise
	// the same value would be printed twice.
	if status != awxStatus {
		details.WriteString(fmt.Sprintf("MCMP-AWX-Status: %s\n", status))
	}
	// Only show a second AWX message when it adds information beyond the summary.
	if awxJob != nil && awxJob.AwxJobErrorMessage != nil {
		message := strings.TrimSpace(*awxJob.AwxJobErrorMessage)
		if message != "" && message != errorMessage && !isStatusOnlyMessage(message, status, awxStatus) {
			details.WriteString(fmt.Sprintf("AWX-Meldung: %s\n", message))
		}
	}
	if processErr != nil && processErr.Error() != errorMessage {
		details.WriteString(fmt.Sprintf("Verarbeitungsfehler: %v\n", processErr))
	}

	hint := "Bitte prüfen Sie den fehlgeschlagenen AWX-Job im AWX-Webinterface, beheben Sie die Fehlerursache und dokumentieren Sie die Behebung im Incident."
	return errorMessage, details.String(), hint
}

// handleAwxJobStatusIncident creates an incident when an AWX job failed or when
// processing the AWX job status returned an error.
func handleAwxJobStatusIncident(callbackURLIncident string, mcmpClient *db.Client, snowClients map[int64]*snowClient, job *db.Job, awxJob *db.AwxJob, processErr error) {

	if job == nil || !job.CreateIncidents {
		return
	}

	awxFailed := isAwxFailureStatus(job.AwxStatus)
	if !awxFailed {
		// Do not report an incident when the AWX result could not be persisted:
		// the real AWX state is unknown and the next run will read it again.
		if processErr != nil {
			logger.Warn("Failed to process AWX job result. Retrying on next run", "id", job.ID, "error", processErr)
		}
		return
	}

	summary, details, hint := describeAwxJobError(job, awxJob, processErr)
	if handleAwxIncident(callbackURLIncident, mcmpClient, snowClients, job, awxJob, summary, details, hint, workflowOwnerTeam(job, awxJob)) {
		logger.Info("  -> Incident created for failed AWX job", "id", job.ID)
	}
}

// nodeDisplayName returns a human readable name for a workflow node.
func nodeDisplayName(node db.AwxNode) string {
	if node.JobName != nil && strings.TrimSpace(*node.JobName) != "" {
		return strings.TrimSpace(*node.JobName)
	}
	if node.NodeAlias != nil && strings.TrimSpace(*node.NodeAlias) != "" {
		return strings.TrimSpace(*node.NodeAlias)
	}
	if node.TemplateName != nil && strings.TrimSpace(*node.TemplateName) != "" {
		return strings.TrimSpace(*node.TemplateName)
	}
	if node.NodeIdentifier != nil && strings.TrimSpace(*node.NodeIdentifier) != "" {
		return strings.TrimSpace(*node.NodeIdentifier)
	}
	return strconv.FormatInt(node.NodeID, 10)
}

// nodeOwnerName returns the organisation unit owning a workflow node.
func nodeOwnerName(node db.AwxNode) string {
	if node.JobOrg == nil {
		return ""
	}
	return strings.TrimSpace(*node.JobOrg)
}

// nodeFailureMessage returns the error message of a workflow node.
func nodeFailureMessage(node db.AwxNode) string {
	if node.JobErrorMessage == nil {
		return ""
	}
	return strings.TrimSpace(*node.JobErrorMessage)
}

// failedWorkflowNodes returns all nodes of a workflow run whose job actually failed.
func failedWorkflowNodes(nodes []db.AwxNode) []db.AwxNode {
	failed := make([]db.AwxNode, 0)
	for _, node := range nodes {
		if node.JobStatus == nil {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(*node.JobStatus)) {
		case "failed", "error":
			failed = append(failed, node)
		}
	}
	return failed
}

// resolveAwxIncidentOwner determines which team a ServiceNow incident for the given job
// is assigned to.
//
// Job templates: the owner of the template has to fix the error. Template jobs do not
// carry an explicit owner team, so the AWX organisation of the job is used - it names
// the organisation unit owning the template.
//
// AWX workflows: the owner of the failed node decides, because that team has to fix the
// error. The root-cause node is preferred; if AWX did not determine one (e.g. several
// parallel failures), the first failed node carrying an owner is used. The owner of the
// workflow itself is only a fallback - it is used for launch errors, where no workflow
// nodes exist at all.
func resolveAwxIncidentOwner(job *db.Job, awxJob *db.AwxJob, failedNodes []db.AwxNode, workflowOwner string) awxIncidentOwner {
	owner := awxIncidentOwner{
		team:            strings.TrimSpace(workflowOwner),
		source:          awxOwnerSourceWorkflow,
		workflowOwner:   strings.TrimSpace(workflowOwner),
		failedNodeCount: len(failedNodes),
	}

	if job == nil || job.AwxTemplateType != db.AwxTemplateTypeWorkflow {
		owner.workflowOwner = ""
		if owner.team == "" && awxJob != nil && awxJob.AwxJobOrg != nil {
			owner.team = strings.TrimSpace(*awxJob.AwxJobOrg)
		}
		return owner
	}

	if team := firstFailedNodeOwner(failedNodes, true); team != "" {
		owner.team = team
		owner.source = awxOwnerSourceRootCause
	} else if team := firstFailedNodeOwner(failedNodes, false); team != "" {
		owner.team = team
		owner.source = awxOwnerSourceFailedNode
	}

	owner.otherTeams = collectOtherNodeOwners(failedNodes, owner.team)
	return owner
}

// firstFailedNodeOwner returns the owner of the first node carrying an owner. When
// requireRootCause is set, only the root-cause node is considered.
func firstFailedNodeOwner(nodes []db.AwxNode, requireRootCause bool) string {
	for _, node := range nodes {
		if requireRootCause && !node.JobIsRootCause {
			continue
		}
		if owner := nodeOwnerName(node); owner != "" {
			return owner
		}
	}
	return ""
}

// collectOtherNodeOwners returns the owners of the given nodes which differ from
// responsibleTeam, deduplicated (case-insensitive) and sorted alphabetically.
func collectOtherNodeOwners(nodes []db.AwxNode, responsibleTeam string) []string {
	seen := make(map[string]struct{})
	teams := make([]string, 0)
	for _, node := range nodes {
		owner := nodeOwnerName(node)
		if owner == "" || strings.EqualFold(owner, responsibleTeam) {
			continue
		}
		key := strings.ToLower(owner)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		teams = append(teams, owner)
	}
	sort.Strings(teams)
	return teams
}

// loadFailedWorkflowNodes loads the failed nodes of a workflow job so the incident
// description can list them together with their owners and error messages.
func loadFailedWorkflowNodes(mcmpClient *db.Client, job *db.Job, awxJob *db.AwxJob) []db.AwxNode {
	if job == nil || job.AwxTemplateType != db.AwxTemplateTypeWorkflow || awxJob == nil || awxJob.ID == 0 {
		return nil
	}
	nodes, err := mcmpClient.FindAwxNodesByAwxJobID(awxJob.ID)
	if err != nil {
		logger.Warn("Failed to load AWX workflow nodes for the incident description",
			"jobId", job.ID, "awxJobId", awxJob.ID, "error", err)
		return nil
	}
	return failedWorkflowNodes(nodes)
}

// loadPreviousIncidentNumbers returns the ServiceNow numbers of all incidents which were
// created for the given job. At most one incident is open at any time, so all previously
// created incidents are already closed; their numbers are included in the new incident so
// the operator can relate the tickets.
func loadPreviousIncidentNumbers(mcmpClient *db.Client, jobID int64) []string {
	incidents, err := mcmpClient.FindIncidentsForJob(jobID)
	if err != nil {
		logger.Warn("Failed to load previous incidents for the job", "jobId", jobID, "error", err)
		return nil
	}

	numbers := make([]string, 0, len(incidents))
	for _, incident := range incidents {
		if incident.IncidentNumber != nil {
			if number := strings.TrimSpace(*incident.IncidentNumber); number != "" {
				numbers = append(numbers, number)
			}
		}
	}
	return numbers
}

// nonEmptyValue returns value or a German fallback if value is empty.
func nonEmptyValue(value string) string {
	if value == "" {
		return "nicht verfügbar"
	}
	return value
}

// writeAwxEscalationNote appends the escalation hint common to every AWX incident. It
// tells the operator which nodes have to be repaired and where to forward the ticket
// when the AWX error cannot be fixed by themselves.
func writeAwxEscalationNote(b *strings.Builder, templateType db.AwxTemplateType, owner awxIncidentOwner) {
	if templateType == db.AwxTemplateTypeWorkflow {
		if owner.failedNodeCount > 0 {
			// The incident is assigned to one team, but the workflow only continues
			// when every failed node is repaired. The owners of the remaining failed
			// nodes are listed in the node section above.
			b.WriteString(fmt.Sprintf("Bitte beheben Sie die Fehler aller fehlgeschlagenen Workflow-Nodes. Der Incident wurde dem Team zugewiesen, das für den %s verantwortlich ist.\n", owner.assignedNodeLabel()))
		}
		if team := strings.TrimSpace(owner.workflowOwner); team != "" {
			b.WriteString(fmt.Sprintf("Sollten Sie den Fehler nicht selbst beheben können, wenden Sie sich bitte an das Team \"%s\", das den AWX-Workflow verantwortet.\n", team))
			return
		}
		b.WriteString("Sollten Sie den Fehler nicht selbst beheben können, wenden Sie sich bitte an den Eigentümer des AWX-Workflows.\n")
		return
	}
	b.WriteString("Sollten Sie den Fehler nicht selbst beheben können, leiten Sie das Ticket bitte an das zuständige Team weiter.\n")
}

// writeAwxKbArticleReference appends the unified ServiceNow KB article reference. When the
// link is not configured, a generic fallback keeps the description readable.
func writeAwxKbArticleReference(b *strings.Builder, kbArticleLink string) {
	if kbLink := strings.TrimSpace(kbArticleLink); kbLink != "" {
		b.WriteString(fmt.Sprintf("Hinweise zur weiteren Bearbeitung finden Sie im ServiceNow KB-Artikel:\n%s\n", kbLink))
		return
	}
	b.WriteString("Bitte prüfen Sie die Fehlerursache und leiten Sie das Ticket gegebenenfalls an das zuständige Team weiter.\n")
}

// writeAwxCoreDetails appends the common AWX incident fields to b: the template name,
// the AWX job ID, the AWX job status, the link to the AWX job and the responsible team.
//
// For workflow jobs the owner of the workflow (the AWX organisation) is printed as
// context and the responsible team is printed in a separate line together with the node
// it originates from. A workflow can fail at several nodes, so the owners of the other
// failed nodes are listed additionally. For job templates a single line is printed.
func writeAwxCoreDetails(b *strings.Builder, job *db.Job, awxJob *db.AwxJob, owner awxIncidentOwner) {
	templateName := ""
	if awxJob != nil && awxJob.AwxTemplateName != nil {
		templateName = strings.TrimSpace(*awxJob.AwxTemplateName)
	}
	jobID := ""
	if awxJob != nil && awxJob.AwxJobID != nil {
		jobID = strconv.FormatInt(*awxJob.AwxJobID, 10)
	}
	status := ""
	if awxJob != nil {
		status = awxJob.AwxJobStatus.String()
	}
	link := ""
	if awxJob != nil && awxJob.AwxJobLink != nil {
		link = strings.TrimSpace(*awxJob.AwxJobLink)
	}

	b.WriteString("AWX-Template Name: ")
	b.WriteString(nonEmptyValue(templateName))
	b.WriteString("\n")
	b.WriteString("AWX-Job-ID: ")
	b.WriteString(nonEmptyValue(jobID))
	b.WriteString("\n")
	b.WriteString("AWX-Job-Status: ")
	b.WriteString(nonEmptyValue(status))
	b.WriteString("\n")
	b.WriteString("Link zum AWX-Job: ")
	b.WriteString(nonEmptyValue(link))
	b.WriteString("\n")

	if job != nil && job.AwxTemplateType == db.AwxTemplateTypeWorkflow {
		b.WriteString("Eigentümer des Workflows: ")
		b.WriteString(nonEmptyValue(owner.workflowOwner))
		b.WriteString("\n")
		b.WriteString("Zuständiges Team (")
		b.WriteString(owner.source.sourceLabel())
		b.WriteString("): ")
		b.WriteString(nonEmptyValue(owner.team))
		b.WriteString("\n")
		if len(owner.otherTeams) > 0 {
			b.WriteString("Weitere an fehlgeschlagenen Nodes beteiligte Teams: ")
			b.WriteString(strings.Join(owner.otherTeams, ", "))
			b.WriteString("\n")
		}
		b.WriteString("\n")
		return
	}

	ownerTeam := owner.team
	if ownerTeam == "" && awxJob != nil && awxJob.AwxJobOrg != nil {
		ownerTeam = strings.TrimSpace(*awxJob.AwxJobOrg)
	}
	b.WriteString("Eigentümer des Job Templates: ")
	b.WriteString(nonEmptyValue(ownerTeam))
	b.WriteString("\n\n")
}

// writeAwxWorkflowNodes renders the failed workflow nodes as a readable block. Each
// node starts with its display name on its own line, followed by the owner, an
// optional root-cause marker and the indented failure message. This keeps the often
// multi-line Ansible output readable instead of collapsing everything into one long
// line.
func writeAwxWorkflowNodes(b *strings.Builder, failedNodes []db.AwxNode) {
	if len(failedNodes) == 0 {
		return
	}

	b.WriteString("Fehlgeschlagene Workflow-Nodes:\n")
	for _, node := range failedNodes {
		b.WriteString(fmt.Sprintf("- %s\n", nodeDisplayName(node)))

		owner := nodeOwnerName(node)
		if owner == "" {
			owner = "nicht angegeben"
		}
		b.WriteString(fmt.Sprintf("  Eigentümer: %s\n", owner))

		if node.JobIsRootCause {
			b.WriteString("  Ursächlicher Node: ja\n")
		}

		b.WriteString("  Fehlermeldung:\n")
		message := nodeFailureMessage(node)
		if message == "" {
			message = "keine Fehlermeldung verfügbar"
		}
		b.WriteString(indentLines(message, "    "))
		b.WriteString("\n")
	}
}

// indentLines prefixes every non-empty line of value with indent. Empty lines are
// kept as plain blank lines so the readable structure of a multi-line message is
// preserved without trailing whitespace.
func indentLines(value, indent string) string {
	lines := strings.Split(value, "\n")
	var b strings.Builder
	for _, line := range lines {
		if line == "" {
			b.WriteString("\n")
			continue
		}
		b.WriteString(indent)
		b.WriteString(line)
		b.WriteString("\n")
	}
	return b.String()
}

// buildAwxIncidentDescription renders the structured description of an AWX incident.
// It always lists the AWX template name, the AWX job ID, the AWX job status, the AWX job
// link, the error message and the responsible owner. For workflow jobs the failed nodes
// including their owners and error messages are added. If applicable, previous incident
// numbers and the configured ServiceNow KB article link are appended.
func buildAwxIncidentDescription(
	job *db.Job,
	awxJob *db.AwxJob,
	summary, details, hint string,
	owner awxIncidentOwner,
	kbArticleLink string,
	failedNodes []db.AwxNode,
	previousIncidentNumbers []string,
	ownerMapped bool,
) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("Die %s hat für den MCMP-Job %d einen Fehler im AWX-Job festgestellt.\n\n", identifier, job.ID))

	if summary = strings.TrimSpace(summary); summary != "" {
		b.WriteString(fmt.Sprintf("Fehlermeldung:\n%s\n\n", summary))
	}

	writeAwxCoreDetails(&b, job, awxJob, owner)

	if len(failedNodes) > 0 {
		writeAwxWorkflowNodes(&b, failedNodes)
	}

	if owner.team != "" && !ownerMapped {
		b.WriteString(fmt.Sprintf("Hinweis: Für das Team %q wurde keine Zuordnungsgruppe im DEPARTMENTS-Mapping gefunden. "+
			"Der Incident wurde deshalb der Standard-Zuordnungsgruppe zugewiesen.\n\n", owner.team))
	}

	if details = strings.TrimSpace(details); details != "" {
		b.WriteString(fmt.Sprintf("Technische Details:\n%s\n\n", details))
	}
	if hint = strings.TrimSpace(hint); hint != "" {
		b.WriteString(fmt.Sprintf("Hinweis zur Behebung:\n%s\n", hint))
	}

	writeAwxEscalationNote(&b, job.AwxTemplateType, owner)
	b.WriteString("\n")

	if len(previousIncidentNumbers) > 0 {
		b.WriteString(fmt.Sprintf("Bereits zu diesem Job erstellte Incidents: %s\n\n", strings.Join(previousIncidentNumbers, ", ")))
	}

	writeAwxKbArticleReference(&b, kbArticleLink)

	return b.String()
}

// handleAwxIncident creates a ServiceNow incident for an AWX error, analog to
// handleSnowChangeIncident. On success the job waits for the incident resolution.
//
// ownerTeam is the team name passed in by the caller. For workflow jobs it is the owner
// of the AWX workflow (its AWX organisation) and only used as fallback: the incident is
// assigned to the owner of the failed node, because that team has to fix the error. For
// job templates the AWX organisation of the job - the owner of the template - is used.
// The team name is mapped to the sys_id of a ServiceNow assignment group in the
// DEPARTMENTS configuration; if there is no entry for the team, the incident is assigned
// to DefaultIncidentOwnerTeam.
func handleAwxIncident(callbackURLIncident string, mcmpClient *db.Client, snowClients map[int64]*snowClient, job *db.Job, awxJob *db.AwxJob, summary string, details string, hint string, ownerTeam string) bool {
	snowClient, err := getSnowClientForJob(snowClients, job)
	if err != nil {
		logger.Warn("Cannot create incident for AWX error", "jobId", job.ID, "error", err)
		return false
	}

	title := fmt.Sprintf("[MCMP] Job-ID %d", job.ID)
	if job.Title != nil && *job.Title != "" {
		title = fmt.Sprintf("[MCMP] Job-ID %d : %s", job.ID, *job.Title)
	}
	title = truncateString(title, maxChangeShortDescriptionLen)

	// The caller is the user who triggered the MCMP job - the originator of the error -
	// and not the owner of the AWX template or workflow. The ownership is expressed by
	// the assignment group, so the caller always stays the originator.
	callerID := resolveIncidentCallerID(job, defaultServiceNowUserSysID)

	// For AWX workflows the incident is assigned to the owner of the failed node, while
	// the owner of the workflow (passed in by the caller) is only a fallback, e.g. for
	// launch errors where no workflow nodes exist yet.
	failedNodes := loadFailedWorkflowNodes(mcmpClient, job, awxJob)
	owner := resolveAwxIncidentOwner(job, awxJob, failedNodes, ownerTeam)
	if job != nil && job.AwxTemplateType == db.AwxTemplateTypeWorkflow && owner.team != strings.TrimSpace(ownerTeam) {
		logger.Info("  -> Assigning the AWX incident to the owner of the failed workflow node",
			"id", job.ID, "ownerTeam", owner.team, "workflowOwnerTeam", strings.TrimSpace(ownerTeam))
	}

	// The responsible team is mapped to the sys_id of a ServiceNow assignment group via
	// the [DEPARTMENTS] configuration; an unknown team falls back to the configured
	// default owner team.
	assignmentGroup, ownerMapped := resolveIncidentAssignmentGroupWithMapping(departments, owner.team, defaultIncidentOwnerTeam)

	previousIncidentNumbers := loadPreviousIncidentNumbers(mcmpClient, job.ID)
	description := buildAwxIncidentDescription(job, awxJob, summary, details, hint, owner, awxIncidentKbArticleLink, failedNodes, previousIncidentNumbers, ownerMapped)
	cmdbCiSysID := getApplicationAserviceSysID(job)

	// The incident text is built centrally by buildAwxIncidentDescription, so no local
	// copy/pasted description text is needed here.
	jobIncident := db.JobIncident{
		JobID:            job.ID,
		Status:           db.IncidentStatusOpen,
		SourceType:       db.IncidentSourceTypeAwx,
		ShortDescription: &title,
		Description:      &description,
		CallerSysID:      &callerID,
		CmdbCiSysID:      &cmdbCiSysID,
		RetryOnResolve:   false,
	}
	// Remember which AWX job caused the incident. The relation job -> awx_job is 1:n,
	// so without this reference the scheduler could not tell whether the newest AWX
	// job carrying the MCMP label is still the failed run or already a new attempt.
	// awxJob is always persisted at this point (a row is created before the incident).
	if awxJob != nil && awxJob.ID != 0 {
		jobIncident.AwxJobID = new(awxJob.ID)
	}

	if err := mcmpClient.SaveJobIncident(&jobIncident); err != nil {
		logger.Error("Failed to save job incident for AWX error", "jobId", job.ID, "error", err)
		return false
	}

	incidentRequest := snow.IncidentRequest{
		CallbackUrl: fmt.Sprintf("%s%d", callbackURLIncident, jobIncident.ID),
		Incident: snow.IncidentObject{
			ShortDescription: *jobIncident.ShortDescription,
			Description:      *jobIncident.Description,
			CallerID:         callerID,
			CmdbCi:           getApplicationAserviceSysID(job),
			AssignmentGroup:  assignmentGroup,
		},
	}

	incidentResponse, err := snowClient.CreateIncident(incidentRequest)
	if err != nil {
		jobIncident.Status = db.IncidentStatusFailed
		incidentError := err.Error()
		jobIncident.ErrorMessage = &incidentError
		_ = mcmpClient.UpdateJobIncident(&jobIncident)
		logger.Error("Failed to create ServiceNow incident for AWX error", "jobId", job.ID, "error", err)
		return false
	}

	jobIncident.IncidentSysID = incidentResponse.SysID
	jobIncident.IncidentNumber = &incidentResponse.Number
	if incidentLink, linkErr := snowClient.GetIncidentURL(incidentResponse.SysID); linkErr != nil {
		logger.Warn("Cannot build ServiceNow incident link", "jobId", job.ID, "incidentSysId", incidentResponse.SysID, "error", linkErr)
	} else {
		jobIncident.IncidentLink = &incidentLink
	}
	if owner.team != "" {
		jobIncident.AssignmentGroupName = &owner.team
	}
	if assignmentGroup != "" {
		jobIncident.AssignmentGroupSysID = &assignmentGroup
	}
	if err := mcmpClient.UpdateJobIncident(&jobIncident); err != nil {
		logger.Error("Failed to update job incident with ServiceNow data", "jobId", job.ID, "error", err)
	}

	errorMessage := summary
	if awxJob != nil {
		awxJob.AwxError = &errorMessage
		if err := mcmpClient.UpdateAwxJob(awxJob); err != nil {
			logger.Error("Failed to update AWX job after incident creation", "jobId", job.ID, "error", err)
		}
	}

	job.AwxStatus = db.AwxStatusWaitingForIncidentResolution
	job.Status = db.JobStatusWaitingForIncidentResolution
	job.Title = replaceVariables(job.ActionErrorTitle, errorMessage)
	job.Description = replaceVariables(job.ActionErrorDescription, errorMessage)
	if err := mcmpClient.UpdateJob(job); err != nil {
		logger.Error("Failed to update job status after AWX incident creation", "jobId", job.ID, "error", err)
	}
	return true
}

func handleAwxRelaunchIncident(callbackURLIncident string, mcmpClient *db.Client, snowClients map[int64]*snowClient, job *db.Job) {
	labelName := mcmpLabelName(job)
	summary := "Der Incident wurde als gelöst geschlossen, aber es wurde kein neuer AWX-Job gestartet."
	details := fmt.Sprintf("Die MCMP hat nach dem gelösten Incident keinen neuen AWX-Job unter dem MCMP-Label %q gefunden. Der zuvor fehlgeschlagene Lauf bleibt daher weiterhin das aktuelle Ergebnis.", labelName)
	// The required action is documented in the KB article. No additional instructions are
	// added to the incident text, so the hint stays empty.
	hint := ""

	// Put the details of the previous failed run into the incident, so the operator has
	// the full context (template, job id, status, link and failed workflow nodes) without
	// opening the original incident.
	previousAwxJob, err := mcmpClient.GetActiveAwxJobForJob(job.ID)
	if err != nil {
		logger.Warn("Failed to load the previous AWX job for the relaunch incident", "id", job.ID, "error", err)
	}

	handleAwxIncident(callbackURLIncident, mcmpClient, snowClients, job, previousAwxJob, summary, details, hint, workflowOwnerTeam(job, previousAwxJob))
}
