package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/foreman"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/snow"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
)

// startTagging dispatches the tagging phase of a job to the implementation which
// belongs to the job's tagging action.
func startTagging(callbackURLIncident string, mcmpClient *db.Client, snowClients map[int64]*snowClient, foremanClient *foreman.Client, job *db.Job) error {
	logger.DebugPrintf("START - tagging (tagging action %v)\n", job.TaggingAction)

	if !job.HasTaggingAction() {
		logger.Info("Job has no tagging action configured. Skipping tagging.", "id", job.ID)
		job.TaggingStatus = db.TaggingStatusSkipped
		job.Status = db.JobStatusTaggingCompleted
		if err := mcmpClient.UpdateJob(job); err != nil {
			logger.Error("Failed to update job", "id", job.ID, "error", err)
			return err
		}
		return nil
	}

	switch *job.TaggingAction {
	case db.TaggingActionServer:
		return tagCI(callbackURLIncident, mcmpClient, snowClients, foremanClient, job)
	case db.TaggingActionRepository:
		return tagRepository(callbackURLIncident, mcmpClient, snowClients, job)
	case db.TaggingActionLoadbalancer:
		return tagLoadbalancer(callbackURLIncident, mcmpClient, snowClients, job)
	case db.TaggingActionKubernetesNamespace:
		return tagKubernetesNamespace(callbackURLIncident, mcmpClient, snowClients, job)
	default:
		return failTagging(mcmpClient, job, fmt.Sprintf("tagging for tagging action %q is not supported", *job.TaggingAction))
	}
}

// failTagging marks the tagging phase of a job as failed. Structural errors (missing
// appservice, missing sys_id, database errors) are not bound to a cmp.job_ci row, so
// the plain error message is kept in the job description. The job is finalized in the
// same scheduler run, which builds the final title/description from it.
func failTagging(mcmpClient *db.Client, job *db.Job, errMsg string) error {
	job.TaggingStatus = db.TaggingStatusFailed
	job.Status = db.JobStatusTaggingFailed
	job.Description = &errMsg
	if err := mcmpClient.UpdateJob(job); err != nil {
		logger.Error("Failed to update job", "id", job.ID, "error", err)
		return err
	}
	return errors.New(errMsg)
}

// maxTaggingRetries is the number of consecutive tagging failures after which a
// ServiceNow incident is created instead of retrying the tagging again.
const maxTaggingRetries = 3

// completeTagging marks the tagging phase of a job as successful, resets the retry
// counter and moves the job into the tagging-completed state.
func completeTagging(mcmpClient *db.Client, job *db.Job) error {
	job.TaggingStatus = db.TaggingStatusSuccessful
	job.Status = db.JobStatusTaggingCompleted
	if err := mcmpClient.UpdateJob(job); err != nil {
		logger.Error("Failed to update job", "id", job.ID, "error", err)
		return err
	}
	return nil
}

// handleTaggingFailure increments the tagging error counter and decides whether to
// retry the tagging on the next scheduler run or to open a ServiceNow incident once
// maxTaggingRetries is reached. While the counter is below the limit the job stays in
// the quickdiscovery-completed state, so the scheduler retries the tagging on the next
// run. After the limit is exceeded an incident is created and the job waits for its
// resolution, analog to the quick discovery failure handling.
func handleTaggingFailure(callbackURLIncident string, mcmpClient *db.Client, snowClients map[int64]*snowClient, job *db.Job, errMsg string) error {
	jobCis, err := mcmpClient.FindJobCisByJobID(job.ID)
	if err != nil {
		logger.Error("Failed to load job CIs for tagging retry decision", "id", job.ID, "error", err)
		return err
	}

	if maxTaggingAttempts(jobCis) < maxTaggingRetries {
		job.TaggingStatus = db.TaggingStatusNew
		job.Status = db.JobStatusQuickdiscoveryCompleted
		if err := mcmpClient.UpdateJob(job); err != nil {
			logger.Error("Failed to update job", "id", job.ID, "error", err)
		}
		logger.Warn("Tagging fehlgeschlagen, Wiederholung beim nächsten Scheduler-Lauf",
			"id", job.ID, "maxAttempts", maxTaggingAttempts(jobCis), "maxRetries", maxTaggingRetries, "error", errMsg)
		return errors.New(errMsg)
	}

	if job.CreateIncidents {
		if err := handleTaggingIncident(callbackURLIncident, mcmpClient, snowClients, job, jobCis); err != nil {
			// A temporary ServiceNow error or a missing client must not fail the job:
			// the job keeps its state and the incident is created on the next run.
			if isTemporarySnowError(err) || isMissingSnowClientError(err) {
				logger.Warn("Temporary error while creating tagging incident. Retrying on next run", "id", job.ID, "error", err)
				return err
			}
			logger.Error("Failed to create ServiceNow incident for tagging failure, failing job", "id", job.ID, "error", err)
			return failTagging(mcmpClient, job, errMsg)
		}
	} else {
		return failTagging(mcmpClient, job, errMsg)
	}
	return errors.New(errMsg)
}

// handleTaggingIncident creates a ServiceNow incident after the tagging retry limit
// has been exceeded and puts the job into the waiting-for-incident-resolution state.
// The incident is flagged with retry_on_resolve = true, so resolving the incident
// restarts the tagging with a reset retry counter.
func handleTaggingIncident(callbackURLIncident string, mcmpClient *db.Client, snowClients map[int64]*snowClient, job *db.Job, jobCis []db.JobCi) error {
	snowClient, err := getSnowClientForJob(snowClients, job)
	if err != nil {
		logger.Warn("Cannot create incident for tagging failure", "jobId", job.ID, "error", err)
		return err
	}

	callerID := resolveIncidentCallerID(job, defaultServiceNowUserSysID)

	title := fmt.Sprintf("[MCMP] Job-ID %d", job.ID)
	if job.Title != nil && *job.Title != "" {
		title = fmt.Sprintf("[MCMP] %d : %s", job.ID, *job.Title)
	}
	title = truncateString(title, maxChangeShortDescriptionLen)

	summary := "Das Tagging der CIs ist nach mehreren Versuchen fehlgeschlagen."
	if joined := joinJobCiTaggingErrors(jobCis); strings.TrimSpace(joined) != "" {
		summary = joined
	}

	descriptionBuilder := &strings.Builder{}
	descriptionBuilder.WriteString(fmt.Sprintf("Die MCMP (%s) konnte das Tagging der CIs für den Job mit der ID %d nach %d Versuchen nicht abschließen.\n\n", identifier, job.ID, maxTaggingAttempts(jobCis)))
	descriptionBuilder.WriteString(fmt.Sprintf("\nFehlermeldung:\n%s\n", summary))
	descriptionBuilder.WriteString("\nBitte prüfen Sie die Fehlerursache und beheben Sie das Tagging-Problem in ServiceNow (CI-Tagging zum Anwendungsservice).\n")
	descriptionBuilder.WriteString("\nHinweise zur weiteren Verarbeitung:\n")
	descriptionBuilder.WriteString("- Wird dieser Incident mit dem Status 'Gelöst' geschlossen, startet die MCMP das Tagging erneut.\n")
	descriptionBuilder.WriteString("- Wird der Incident mit dem Status 'Nicht gelöst' geschlossen, wird der zugehörige Job in der MCMP endgültig mit einem Fehler abgebrochen.")
	description := descriptionBuilder.String()

	cmdbCiSysID := getApplicationAserviceSysID(job)
	jobIncident := db.JobIncident{
		JobID:            job.ID,
		Status:           db.IncidentStatusOpen,
		SourceType:       db.IncidentSourceTypeTagging,
		ShortDescription: &title,
		Description:      &description,
		CallerSysID:      &callerID,
		CmdbCiSysID:      &cmdbCiSysID,
		RetryOnResolve:   true,
	}

	if err := mcmpClient.SaveJobIncident(&jobIncident); err != nil {
		logger.Error("Failed to save job incident for tagging failure", "jobId", job.ID, "error", err)
		return err
	}

	incidentRequest := snow.IncidentRequest{
		CallbackUrl: fmt.Sprintf("%s%d", callbackURLIncident, jobIncident.ID),
		Incident: snow.IncidentObject{
			ShortDescription: *jobIncident.ShortDescription,
			Description:      *jobIncident.Description,
			CallerID:         callerID,
			CmdbCi:           cmdbCiSysID,
		},
	}

	incidentResponse, err := snowClient.CreateIncident(incidentRequest)
	if err != nil {
		jobIncident.Status = db.IncidentStatusFailed
		errMsg := err.Error()
		jobIncident.ErrorMessage = &errMsg
		_ = mcmpClient.UpdateJobIncident(&jobIncident)
		logger.Error("Failed to create ServiceNow incident for tagging failure", "jobId", job.ID, "error", err)
		return err
	}

	jobIncident.IncidentSysID = incidentResponse.SysID
	jobIncident.IncidentNumber = &incidentResponse.Number
	if err := mcmpClient.UpdateJobIncident(&jobIncident); err != nil {
		logger.Error("Failed to update job incident with ServiceNow data", "jobId", job.ID, "error", err)
	}

	// Reset the per-CI retry counters so the tagging starts with a clean state
	// after the incident has been resolved.
	if err := mcmpClient.ResetJobCiTaggingForRetry(job.ID); err != nil {
		logger.Error("Failed to reset tagging attempts after incident", "jobId", job.ID, "error", err)
	}
	job.TaggingStatus = db.TaggingStatusWaitingForIncidentResolution
	job.Status = db.JobStatusWaitingForIncidentResolution
	if err := mcmpClient.UpdateJob(job); err != nil {
		logger.Error("Failed to update job status after tagging incident", "jobId", job.ID, "error", err)
	}

	logger.Info("  -> Incident created for tagging failure", "id", job.ID)
	return nil
}

// tagRepository performs the tagging phase for a job with tagging action REPOSITORY.
// The sys_id of the repository CI was stored on cmp.repository during the discovery
// phase; here it is tagged to the appservice of the job in ServiceNow.
//
// Structural errors (missing appservice, missing repository sys_id, registering the
// CI or storing the appservice relation) fail the job immediately, because they
// cannot be fixed by re-tagging the CI. Only a failed ServiceNow tag is retried on
// the per-CI counter (see handleTaggingFailure).
func tagRepository(callbackURLIncident string, mcmpClient *db.Client, snowClients map[int64]*snowClient, job *db.Job) error {
	snowClient, err := getSnowClientForJob(snowClients, job)
	if err != nil {
		return err
	}
	if job.Appservice == nil || job.Appservice.Number == "" {
		return failTagging(mcmpClient, job, "AppService Number ist nicht gesetzt")
	}
	if job.Repository == nil || job.Repository.SnowSysID == nil || *job.Repository.SnowSysID == "" {
		return failTagging(mcmpClient, job, "Repository sys_id ist nicht gesetzt")
	}

	jobCi, err := registerJobCi(mcmpClient, snowClient, job, *job.Repository.SnowSysID,
		derefString(job.Repository.SnowName), derefString(job.Repository.SnowSysClass))
	if err != nil {
		return failTagging(mcmpClient, job, err.Error())
	}

	if err := tagJobCi(mcmpClient, snowClient, job, jobCi); err != nil {
		return handleTaggingFailure(callbackURLIncident, mcmpClient, snowClients, job, err.Error())
	}

	// Store the appservice relation in cmp.repository_has_appservices after the
	// ServiceNow tag succeeded, so the database stays in sync with ServiceNow.
	if err := mcmpClient.AssignAppserviceToRepository(job.Repository.ID, job.Appservice.ID); err != nil {
		return failTagging(mcmpClient, job, fmt.Sprintf("Appservice-Zuordnung des Repository konnte nicht gespeichert werden: %v", err))
	}
	return completeTagging(mcmpClient, job)
}

// tagLoadbalancer performs the tagging phase for a job with tagging action
// LOADBALANCER.
//
// The job references exactly one logical cmp.lb_virtual_server. Because the F5 is
// redundant, ServiceNow models one cmp.lb_virtual_server_ci (cmdb_ci_lb_service)
// per loadbalancer and per data center; these were created and attached to the
// virtual server during the discovery phase (see startLoadbalancerDiscovery).
//
// Every one of these CIs has to be tagged to the appservice of the job both in
// ServiceNow (PostTag) and in the MCMP database
// (cmp.lb_virtual_server_ci_has_appservices). The database relation is written
// only after the ServiceNow tag succeeded for that CI, so the database remains a
// consistent mirror of ServiceNow. A failing CI does not abort the remaining
// ones; all per-CI failures are collected and passed to handleTaggingFailure so
// the retry decision is taken on the per-CI counters.
func tagLoadbalancer(callbackURLIncident string, mcmpClient *db.Client, snowClients map[int64]*snowClient, job *db.Job) error {
	snowClient, err := getSnowClientForJob(snowClients, job)
	if err != nil {
		return err
	}
	if job.Appservice == nil || job.Appservice.Number == "" {
		return failTagging(mcmpClient, job, "AppService Number ist nicht gesetzt")
	}
	if job.LbVirtualServer == nil || len(job.LbVirtualServer.CIs) == 0 {
		return failTagging(mcmpClient, job, "keine Loadbalancer-CIs vorhanden")
	}

	var tagErrors []string
	for _, ci := range job.LbVirtualServer.CIs {
		// Registering the CI is a database operation which cannot be fixed by tagging
		// again. It is not counted on a CI, so it would otherwise be retried forever.
		jobCi, regErr := registerJobCi(mcmpClient, snowClient, job, ci.SnowSysID, ci.SnowName, ci.SnowSysClass)
		if regErr != nil {
			return failTagging(mcmpClient, job, regErr.Error())
		}
		// Each CI is tagged and recorded on its own row, so a single failing CI
		// does not hide the result of the other (redundant) CIs.
		if tagErr := tagJobCi(mcmpClient, snowClient, job, jobCi); tagErr != nil {
			tagErrors = append(tagErrors, tagErr.Error())
			continue
		}
		// Store the appservice relation in cmp.lb_virtual_server_ci_has_appservices
		// after the ServiceNow tag succeeded, so the database stays in sync. A failure
		// is counted on the CI row, so the retry limit and the incident still apply.
		if err := mcmpClient.AssignAppserviceToLbVirtualServerCi(ci.ID, job.Appservice.ID); err != nil {
			errMsg := fmt.Sprintf("Anwendungservice-Zuordnung des Loadbalancer-CI %q konnte nicht gespeichert werden: %v", ci.SnowName, err)
			if markErr := mcmpClient.MarkJobCiTaggingFailed(jobCi.ID, errMsg); markErr != nil {
				logger.Error("Failed to record tagging failure on job CI", "jobCiId", jobCi.ID, "error", markErr)
			}
			tagErrors = append(tagErrors, errMsg)
		}
	}
	if len(tagErrors) > 0 {
		return handleTaggingFailure(callbackURLIncident, mcmpClient, snowClients, job, strings.Join(tagErrors, "; "))
	}
	// Store the appservice relation of the logical virtual server in
	// cmp.lb_virtual_server_has_appservices. It is written only after ServiceNow
	// accepted the tag for every CI of the virtual server, so the database remains
	// a consistent mirror of ServiceNow.
	if err := mcmpClient.AssignAppserviceToLbVirtualServer(job.LbVirtualServer.ID, job.Appservice.ID); err != nil {
		return failTagging(mcmpClient, job,
			fmt.Sprintf("Appservice-Zuordnung des Loadbalancers %q konnte nicht gespeichert werden: %v", job.LbVirtualServer.Name, err))
	}
	return completeTagging(mcmpClient, job)
}

// tagKubernetesNamespace performs the tagging phase for a job with tagging action
// KUBERNETES_NAMESPACE. The namespace CI (SysID) was stored on
// cmp.kubernetes_namespace during the discovery phase; here it is tagged to the
// appservice of the job in ServiceNow.
//
// Structural errors (missing appservice, missing namespace sys_id, registering the
// CI or storing the appservice relation) fail the job immediately, because they
// cannot be fixed by re-tagging the CI. Only a failed ServiceNow tag is retried on
// the per-CI counter (see handleTaggingFailure).
func tagKubernetesNamespace(callbackURLIncident string, mcmpClient *db.Client, snowClients map[int64]*snowClient, job *db.Job) error {
	snowClient, err := getSnowClientForJob(snowClients, job)
	if err != nil {
		return err
	}
	if job.Appservice == nil || job.Appservice.Number == "" {
		return failTagging(mcmpClient, job, "AppService Number ist nicht gesetzt")
	}
	if job.KubernetesNamespace == nil || job.KubernetesNamespace.SysID == "" {
		return failTagging(mcmpClient, job, "Kubernetes-Namespace sys_id ist nicht gesetzt")
	}

	jobCi, err := registerJobCi(mcmpClient, snowClient, job, job.KubernetesNamespace.SysID,
		job.KubernetesNamespace.Name, derefString(job.KubernetesNamespace.SysClass))
	if err != nil {
		return failTagging(mcmpClient, job, err.Error())
	}

	if err := tagJobCi(mcmpClient, snowClient, job, jobCi); err != nil {
		return handleTaggingFailure(callbackURLIncident, mcmpClient, snowClients, job, err.Error())
	}

	// Store the appservice relation in cmp.kubernetes_namespace_has_appservices
	// after the ServiceNow tag succeeded, so the database stays in sync.
	if err := mcmpClient.AssignAppserviceToKubernetesNamespace(job.KubernetesNamespace.ID, job.Appservice.ID); err != nil {
		return failTagging(mcmpClient, job, fmt.Sprintf("Appservice-Zuordnung des Kubernetes-Namespace konnte nicht gespeichert werden: %v", err))
	}
	return completeTagging(mcmpClient, job)
}

// findServerJobCi returns the job CI which represents the discovered server
// (snow_sys_class = 'cmdb_ci_server'). It returns nil if the quick discovery
// has not yet delivered a server CI sys_id; the pending row registered before the
// quick discovery is ignored.
func findServerJobCi(job *db.Job) *db.JobCi {
	if job == nil {
		return nil
	}
	for i := range job.JobCis {
		jobCi := &job.JobCis[i]
		if jobCi.IsPending() {
			continue
		}
		if jobCi.SnowSysClass != nil && strings.TrimSpace(*jobCi.SnowSysClass) == snowClassServer {
			return jobCi
		}
	}
	return nil
}

// tagCI processes the tagging phase for a job with tagging action SERVER.
//
// The phase tags two CIs: the server hardware CI delivered by the quick
// discovery (cmp.job_ci row with snow_sys_class = 'cmdb_ci_server') and the
// VMware instance CI. Both CIs are tagged independently; the per-CI result is
// recorded on the corresponding cmp.job_ci row. The phase succeeds when at
// least one CI was tagged; otherwise handleTaggingFailure takes the retry
// decision on the per-CI counters (one incident per job after the limit).
func tagCI(callbackURLIncident string, mcmpClient *db.Client, snowClients map[int64]*snowClient, foremanClient *foreman.Client, job *db.Job) error {
	var snowClient *snow.Client
	logger.DebugPrintf("**************************************************")
	logger.DebugPrintf("* JobID %d : START - tagging (SERVER)", job.ID)
	logger.DebugPrintf("**************************************************")

	// Validation
	errorMsg := ""
	if mcmpClient == nil {
		return fmt.Errorf("MCMP-Client ist not set.\n")
	}
	if snowClients == nil {
		errorMsg += "snowClients is not set.\n"
	}
	if foremanClient == nil {
		errorMsg += "foremanClient is not set.\n"
	}
	if job.SnowID == nil || *job.SnowID == 0 {
		errorMsg += "Snow ID is not set.\n"
	} else {
		// The client is created on first use, so a broken cmp.config_snow row is
		// reported here instead of aborting the whole scheduler run at startup.
		client, clientErr := getSnowClientForJob(snowClients, job)
		if clientErr != nil {
			logger.Info("  -> ServiceNow client is not available for tagging. Retrying on next run", "id", job.ID, "error", clientErr)
			return nil
		}
		snowClient = client
	}
	if findServerJobCi(job) == nil {
		errorMsg += "Quick Discovery CI sys_id is not set.\n"
	}
	if job.Appservice == nil || job.Appservice.Number == "" {
		errorMsg += "AppService Number is not set.\n"
	}
	if job.Hostname == nil || *job.Hostname == "" {
		errorMsg += "Hostname is not set.\n"
	}
	if !job.HasTaggingActionOfType(db.TaggingActionServer) {
		errorMsg += "Tagging Action is not set to 'SERVER'.\n"
	}

	if snowClient == nil || errorMsg != "" {
		logger.Info("  -> Tagging validation failed", "error", errorMsg)
		return failTagging(mcmpClient, job, errorMsg)
	}

	// Error storage
	var collectedErrors []string
	serverCiError := false
	vmwareCiError := false

	// 1) Tag Quick Discovery CI (server hardware CI)
	if err := tagQuickDiscoveryCI(mcmpClient, snowClient, job); err != nil {
		collectedErrors = append(collectedErrors, err.Error())
		serverCiError = true
	}

	// 2) Tag VMWare Instance CI
	if err := tagVmwareInstanceCI(mcmpClient, snowClient, foremanClient, job); err != nil {
		collectedErrors = append(collectedErrors, err.Error())
		vmwareCiError = true
	}

	if len(collectedErrors) > 0 {
		logger.Info("  -> Tagging errors occurred", "errors", strings.Join(collectedErrors, "\n"))
	}

	// Status update based on errors. Only when both CIs failed the tagging is
	// treated as failed and the per-CI retry decision is taken below. One
	// successful CI keeps the phase successful, matching the former behaviour.
	if serverCiError && vmwareCiError {
		return handleTaggingFailure(callbackURLIncident, mcmpClient, snowClients, job, strings.Join(collectedErrors, "\n"))
	}

	logger.DebugPrintf("**************************************************")
	logger.DebugPrintf("* JobID %d : END - tagging (SERVER)", job.ID)
	logger.DebugPrintf("**************************************************")
	return completeTagging(mcmpClient, job)
}

// tagQuickDiscoveryCI tags the server hardware CI, which was delivered by the
// quick discovery. The sys_id is read from the cmp.job_ci row with
// snow_sys_class = 'cmdb_ci_server'.
func tagQuickDiscoveryCI(mcmpClient *db.Client, snowClient *snow.Client, job *db.Job) error {
	serverJobCi := findServerJobCi(job)
	if serverJobCi == nil {
		return fmt.Errorf("Quick Discovery CI sys_id is not set")
	}

	jobCi, err := registerJobCi(mcmpClient, snowClient, job, serverJobCi.SnowSysID,
		derefString(serverJobCi.SnowName), "cmdb_ci_server")
	if err != nil {
		return err
	}
	return tagJobCi(mcmpClient, snowClient, job, jobCi)
}

func tagVmwareInstanceCI(mcmpClient *db.Client, snowClient *snow.Client, foremanClient *foreman.Client, job *db.Job) error {
	logger.DebugPrintf(" - Find VMWare Instance CI for Hostname '%s'\n", *job.Hostname)
	logger.DebugPrintf(" -- Determine UUID for the host '%s' using the Foreman API\n", *job.Hostname)

	host, err := foremanClient.GetHostByName(*job.Hostname)
	if err != nil {
		return fmt.Errorf("warning: Failed to find Server with UUID in foreman. Error: %v", err)
	}

	if host == nil {
		return fmt.Errorf("warning: Failed to find Server with hostname %s in foreman", *job.Hostname)
	}

	if host.UUID == "" {
		return fmt.Errorf("warning: Failed to find Server with UUID %s in foreman", host.UUID)
	}

	logger.DebugPrintf(" -- Foreman UUID = %s\n", host.UUID)
	logger.DebugPrintf(" -- Search for instance UUID %s in the database\n", host.UUID)

	servers, err := mcmpClient.FindServerByInstanceUUID(host.UUID)
	if err != nil {
		return fmt.Errorf("warning: Failed to find Server with UUID %s in the database %v", host.UUID, err)
	}

	if len(servers) != 1 {
		return fmt.Errorf("%d servers were found in the database with the instance UUID. A unique assignment is not possible", len(servers))
	}

	// Server Setup & Updates
	server := servers[0]
	job.ServerID = &server.ID

	// We update the job here temporarily to secure the ServerID connection,
	// even if errors occur later
	if err := mcmpClient.UpdateJob(job); err != nil {
		logger.Error("Failed to update job with server ID", "id", job.ID, "error", err)
	}

	serverJobCi := findServerJobCi(job)
	if serverJobCi == nil {
		return fmt.Errorf("Quick Discovery CI sys_id is not set")
	}
	server.SnowServerSysID = &serverJobCi.SnowSysID
	server.SnowServerSysClass = new("cmdb_ci_server")
	if err := mcmpClient.UpdateServer(&server); err != nil {
		logger.Error("Failed to update server", "id", server.ID, "error", err)
	}

	if job.Appservice == nil {
		return fmt.Errorf("appservice is not set for job %d", job.ID)
	}

	serverAssignment := db.ServerAssignment{
		ServerID:     server.ID,
		AppserviceID: job.Appservice.ID,
	}
	if err := mcmpClient.SaveServerAssignment(&serverAssignment); err != nil {
		logger.Error("Failed to save server assignment", "error", err)
	}

	instanceUUID := "<nil>"
	if server.InstanceUUID != nil {
		instanceUUID = *server.InstanceUUID
	}
	logger.DebugPrintf(" -- Found server with ID %d, name %s, uuid %s, instance uuid %s for host %s\n", server.ID, server.Name, server.UUID, instanceUUID, *job.Hostname)

	if server.UUID == "" {
		return fmt.Errorf("server UUID is empty for host %s", *job.Hostname)
	}
	if snowClient == nil {
		return fmt.Errorf("snowClient is nil for job %d", job.ID)
	}

	logger.DebugPrintf(" -- Determine sys_id for the VMware instance in Service Now using bios_uuid = %s\n", server.UUID)

	vmwareInstanceCIs, err := snowClient.FindVMwareInstance(server.UUID)
	if err != nil {
		return fmt.Errorf("warning: Failed to get detailed information for UUID %s from snow: %v", server.UUID, err)
	}

	if vmwareInstanceCIs == nil || len(vmwareInstanceCIs) != 1 {
		count := 0
		if vmwareInstanceCIs != nil {
			count = len(vmwareInstanceCIs)
		}
		return fmt.Errorf("%d vmware_instance CIs were found in the database with the UUID. A unique assignment is not possible", count)
	}

	vmwareInstanceCI := vmwareInstanceCIs[0]
	logger.DebugPrintf(" -- Found vmwareInstanceCI with name %s and sys_id %s and vm instance uuid %s\n", vmwareInstanceCI.Name, vmwareInstanceCI.SysId, vmwareInstanceCI.VmInstanceUUID)
	logger.DebugPrintf(" -- Tag CI sys_id = '%s' to AppService Number '%s'\n", vmwareInstanceCI.SysId, job.Appservice.Number)

	server.SnowInstanceSysID = new(vmwareInstanceCI.SysId)
	server.SnowInstanceSysClass = new("cmdb_ci_vmware_instance")
	if err := mcmpClient.UpdateServer(&server); err != nil {
		logger.Error("Failed to update server", "id", server.ID, "error", err)
	}

	jobCi, err := registerJobCi(mcmpClient, snowClient, job, vmwareInstanceCI.SysId,
		vmwareInstanceCI.Name, "cmdb_ci_vmware_instance")
	if err != nil {
		return err
	}
	if err := tagJobCi(mcmpClient, snowClient, job, jobCi); err != nil {
		return fmt.Errorf("failed to tag CI sys_id '%s' to AppService Number '%s': %w", vmwareInstanceCI.SysId, job.Appservice.Number, err)
	}

	return nil
}
