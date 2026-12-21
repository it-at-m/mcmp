package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/snow"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
	"gorm.io/gorm"
)

// resolveFQDNToIP resolves an FQDN (Fully Qualified Domain Name) to an IP address
// The function uses DNS resolution to determine the IP address
//
// Parameters:
//   - fqdn: The fully qualified domain name (e.g., "server.example.com")
//
// Returns:
//   - string: The resolved IP address as a string
//   - error: Error if resolution fails or no IP was found
func resolveFQDNToIP(fqdn string) (string, error) {
	if fqdn == "" {
		return "", fmt.Errorf("FQDN must not be empty")
	}

	// Perform DNS resolution
	ips, err := net.LookupIP(fqdn)
	if err != nil {
		return "", fmt.Errorf("DNS resolution for '%s' failed: %v", fqdn, err)
	}

	// Check if at least one IP address was found
	if len(ips) == 0 {
		return "", fmt.Errorf("no IP address found for '%s'", fqdn)
	}

	// Return the first IP address found
	return ips[0].String(), nil
}

// startQuickDiscovery starts the ServiceNow quick discovery for a job with tagging
// action SERVER. ServiceNow creates the cmdb_ci_server CI and reports the result via
// the quick discovery callback.
//
// Before the discovery is started a pending cmp.job_ci row is registered, so every
// failed attempt (DNS, permanent start error, failed callback) is counted on that row.
// Temporary ServiceNow errors are not counted; the job keeps its state and the start
// is retried on the next scheduler run.
func startQuickDiscovery(mcmpCallbackURLQuickDiscovery string, mcmpClient *db.Client, snowClients map[int64]*snowClient, job *db.Job) error {
	logger.DebugPrintf("START - quick discovery\n")

	// 1. Only process jobs in "new" status
	if job.QuickDiscoveryStatus != db.QuickdiscoveryStatusNew {
		return nil
	}

	// 2. Hostname validation. A missing hostname cannot be fixed by a retry or in
	//    ServiceNow, so the phase is closed with an error immediately.
	if job.Hostname == nil || strings.TrimSpace(*job.Hostname) == "" {
		logger.DebugPrintf("quick discovery hostname not set\n")
		return failDiscovery(mcmpClient, job, "hostname not set")
	}
	hostname := strings.TrimSpace(*job.Hostname)
	logger.DebugPrintf("quick discovery hostname %s\n", hostname)

	// 3. Register the pending server CI. Without it no attempt could be counted, so
	//    a database error keeps the job state and the start is retried.
	var appserviceNumber *string
	if job.Appservice != nil {
		appserviceNumber = stringPtrOrNil(job.Appservice.Number)
	}
	if _, err := mcmpClient.EnsurePendingJobCi(job.ID, db.TaggingActionServer, snowClassServer, appserviceNumber); err != nil {
		logger.Error("Failed to register pending server CI. Retrying on next run", "id", job.ID, "error", err)
		return err
	}

	// 4. DNS resolution. A missing DNS entry is often only not yet propagated, so the
	//    failure is counted and retried.
	ip, err := resolveFQDNToIP(hostname)
	if err != nil {
		logger.DebugPrintf("DNS resolution error: %v\n", err)
		return recordQuickDiscoveryFailure(mcmpClient, job, err.Error())
	}
	logger.DebugPrintf("IP-Address: %s\n", ip)

	// 5. Get ServiceNow client. A missing client is temporary (see startDiscovery).
	snowClient, err := getSnowClientForJob(snowClients, job)
	if err != nil {
		return err
	}

	// 6. Start the quick discovery
	quickDiscoveryRequest := snow.QuickDiscoveryRequest{
		CallbackURL: fmt.Sprintf("%s%d", mcmpCallbackURLQuickDiscovery, job.ID),
		DiscoveryIP: ip,
	}
	if err := snowClient.QuickDiscovery(quickDiscoveryRequest); err != nil {
		if isTemporarySnowError(err) {
			logger.Info("  -> Temporary ServiceNow error while starting quick discovery. Retrying on next run", "id", job.ID, "error", err)
			return nil
		}
		logger.Warn("Failed to start quick discovery for job ID", "id", job.ID, "error", err)
		return recordQuickDiscoveryFailure(mcmpClient, job, fmt.Sprintf("Quick Discovery konnte nicht gestartet werden: %v", err))
	}

	// 7. Wait for the callback
	job.IP = &ip
	job.QuickDiscoveryStatus = db.QuickdiscoveryStatusWaiting
	job.Status = db.JobStatusWaitingForQuickdiscovery
	if err := mcmpClient.UpdateJob(job); err != nil {
		logger.Error("Failed to update job", "id", job.ID, "error", err)
		return err
	}

	logger.DebugPrintf("END - quick discovery\n")
	return nil
}

// handleQuickDiscoveryFailed processes a job in status quickdiscovery_failed. Only the
// SERVER quick discovery uses this state: the other discoveries create their CIs
// directly and close the phase immediately (see failDiscovery).
//
// The attempt counter of the pending server CI decides how the job continues:
//   - below maxQuickDiscoveryRetries a new quick discovery is started at once,
//   - at the limit an incident is created (or the job is finalized when incidents
//     are disabled or the incident cannot be created permanently).
func handleQuickDiscoveryFailed(callbackURLQuickDiscovery, callbackURLIncident string, mcmpClient *db.Client, snowClients map[int64]*snowClient, job *db.Job) {
	if !job.HasTaggingActionOfType(db.TaggingActionServer) {
		finalizeQuickDiscoveryFailure(mcmpClient, job)
		return
	}

	pending, err := mcmpClient.FindPendingJobCi(job.ID)
	if err != nil {
		logger.Error("Failed to load pending server CI for retry decision. Retrying on next run", "id", job.ID, "error", err)
		return
	}
	attempts := 0
	if pending != nil {
		attempts = pending.DiscoveryAttempts
	}

	if attempts < maxQuickDiscoveryRetries {
		logger.Info("  -> Restarting quick discovery", "id", job.ID, "attempts", attempts, "maxAttempts", maxQuickDiscoveryRetries)
		// The job keeps the status quickdiscovery_failed until the start succeeded.
		// A temporary ServiceNow error therefore leads back into this block on the
		// next run instead of leaving the job in waiting_for_quickdiscovery without
		// a running discovery.
		job.QuickDiscoveryStatus = db.QuickdiscoveryStatusNew
		if err := mcmpClient.UpdateJob(job); err != nil {
			logger.Error("Failed to update job", "id", job.ID, "error", err)
			return
		}
		if err := startDiscovery(callbackURLQuickDiscovery, mcmpClient, snowClients, job); err != nil {
			logger.Error("Failed to start Discovery for job ID", "id", job.ID, "error", err)
		}
		return
	}

	if !job.CreateIncidents {
		logger.Info("  -> Quick discovery retry limit reached, incidents disabled. Finalizing job", "id", job.ID)
		finalizeQuickDiscoveryFailure(mcmpClient, job)
		return
	}

	if err := handleQuickDiscoveryIncident(callbackURLIncident, mcmpClient, snowClients, job); err != nil {
		if isTemporarySnowError(err) || isMissingSnowClientError(err) {
			logger.Warn("Temporary error while creating quick discovery incident. Retrying on next run", "id", job.ID, "error", err)
			return
		}
		logger.Error("Failed to create quick discovery incident. Finalizing job", "id", job.ID, "error", err)
		finalizeQuickDiscoveryFailure(mcmpClient, job)
	}
}

// recordQuickDiscoveryFailure counts a failed quick discovery attempt on the pending
// server CI and moves the job into quickdiscovery_failed. processJobs then decides
// whether the quick discovery is retried or an incident is opened (see
// handleQuickDiscoveryFailed). If the attempt cannot be recorded, the job state is
// left unchanged so the attempt is repeated on the next run.
func recordQuickDiscoveryFailure(mcmpClient *db.Client, job *db.Job, errMsg string) error {
	attempts, err := mcmpClient.RecordPendingJobCiDiscoveryFailure(job.ID, db.TaggingActionServer, snowClassServer, errMsg)
	if err != nil {
		logger.Error("Failed to record quick discovery failure. Retrying on next run", "id", job.ID, "error", err)
		return err
	}
	logger.Warn("Quick Discovery fehlgeschlagen", "id", job.ID, "attempts", attempts, "maxAttempts", maxQuickDiscoveryRetries, "error", errMsg)

	job.QuickDiscoveryStatus = db.QuickdiscoveryStatusFailed
	job.Status = db.JobStatusQuickdiscoveryFailed
	job.Title = replaceVariables(job.ActionErrorTitle, errMsg)
	job.Description = replaceVariables(job.ActionErrorDescription, errMsg)
	if err := mcmpClient.UpdateJob(job); err != nil {
		logger.Error("Failed to update job", "id", job.ID, "error", err)
		return err
	}
	return errors.New(errMsg)
}

// startDiscovery dispatches the discovery phase of a job to the implementation which
// belongs to the job's tagging action.
func startDiscovery(discoveryCallbackURL string, mcmpClient *db.Client, snowClients map[int64]*snowClient, job *db.Job) error {
	logger.DebugPrintf("START - discovery (tagging action %v)\n", job.TaggingAction)

	if !job.HasTaggingAction() {
		logger.Info("Job has no tagging action configured. Skipping discovery.", "id", job.ID)
		job.QuickDiscoveryStatus = db.QuickdiscoveryStatusSkipped
		job.Status = db.JobStatusQuickdiscoveryCompleted
		if err := mcmpClient.UpdateJob(job); err != nil {
			logger.Error("Failed to update job", "id", job.ID, "error", err)
			return err
		}
		return nil
	}
	// Every discovery reconciles CIs in ServiceNow or starts a ServiceNow discovery,
	// so it must not run without a usable client. A missing or disabled configuration
	// is temporary: the job keeps its state and the discovery is retried on the next
	// run (no write happens without a client).
	if _, err := getSnowClientForJob(snowClients, job); err != nil {
		logger.Info("  -> ServiceNow client is not available for discovery. Retrying on next run", "id", job.ID, "error", err)
		return nil
	}

	switch *job.TaggingAction {
	case db.TaggingActionServer:
		return startQuickDiscovery(discoveryCallbackURL, mcmpClient, snowClients, job)
	case db.TaggingActionRepository:
		return startRepositoryDiscovery(mcmpClient, snowClients, job)
	case db.TaggingActionLoadbalancer:
		return startLoadbalancerDiscovery(mcmpClient, snowClients, job)
	case db.TaggingActionKubernetesNamespace:
		return startKubernetesNamespaceDiscovery(mcmpClient, snowClients, job)
	default:
		return failDiscovery(mcmpClient, job, fmt.Sprintf("discovery for tagging action %q is not supported", *job.TaggingAction))
	}
}

// failDiscovery marks the discovery phase of a job as permanently failed. Unlike
// per-CI discovery failures there is nothing to retry on the job level, so the
// phase is closed with an error immediately.
func failDiscovery(mcmpClient *db.Client, job *db.Job, errMsg string) error {
	job.QuickDiscoveryStatus = db.QuickdiscoveryStatusFailed
	job.Status = db.JobStatusQuickdiscoveryCompleted
	job.Title = replaceVariables(job.ActionErrorTitle, errMsg)
	job.Description = replaceVariables(job.ActionErrorDescription, errMsg)
	if err := mcmpClient.UpdateJob(job); err != nil {
		logger.Error("Failed to update job", "id", job.ID, "error", err)
		return err
	}
	return errors.New(errMsg)
}

// startRepositoryDiscovery performs the discovery phase for a job with tagging
// action REPOSITORY.
//
// In contrast to the server action, this discovery does not start a quick
// discovery in ServiceNow which reports back through a callback. The repository
// CI is identified or reconciled in ServiceNow directly inside this function and
// the resulting identity is persisted on the existing cmp.repository row
// afterwards. The repository row itself is usually already present, because new
// repositories are imported into the MCMP database by mcmp-eai-repo once per
// minute, while the nightly mcmp-eai-snow-repo-discovery runs a complete
// discovery. The discovery is therefore already finished when the function
// returns, so the job is set to successful / quickdiscovery_completed instead of
// waiting for an external callback.
func startRepositoryDiscovery(mcmpClient *db.Client, snowClients map[int64]*snowClient, job *db.Job) error {
	logger.DebugPrintf("START - repository discovery\n")

	// 1. Determine the repository name from the AWX return data.
	awxReturnData, err := mcmpClient.GetAwxJobReturnData(job.ID, job.AwxTemplateType)
	if err != nil {
		return failDiscovery(mcmpClient, job, fmt.Sprintf("AWX-Rückgabewert konnte nicht ermittelt werden: %v", err))
	}
	repoName, err := extractRepoName(awxReturnData)
	if err != nil {
		return failDiscovery(mcmpClient, job, err.Error())
	}

	// 2. Load the repository from the MCMP database by its name. The repository
	//    normally already exists because it is imported by mcmp-eai-repo once per
	//    minute. If it is missing, retry on the next scheduler run instead of
	//    failing permanently, so the import has time to create the row.
	repository, err := mcmpClient.FindRepositoryByName(repoName)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		errMsg := fmt.Sprintf("Repository %q ist noch nicht in der MCMP-Datenbank vorhanden", repoName)
		job.QuickDiscoveryStatus = db.QuickdiscoveryStatusWaitingForDataImport
		job.Status = db.JobStatusWaitingForDataImport
		if err := mcmpClient.UpdateJob(job); err != nil {
			logger.Error("Failed to update job", "id", job.ID, "error", err)
			return err
		}
		logger.Warn("Repository ist noch nicht in der MCMP-Datenbank vorhanden, Wiederholung beim nächsten Scheduler-Lauf", "repo", repoName, "jobId", job.ID)
		return errors.New(errMsg)
	}
	if err != nil {
		return failDiscovery(mcmpClient, job, fmt.Sprintf("Repository %q konnte nicht geladen werden: %v", repoName, err))
	}

	// 3. Get the ServiceNow client and run the identify-reconcile call, which
	//    creates or updates the package repository CI in ServiceNow.
	snowClient, err := getSnowClientForJob(snowClients, job)
	if err != nil {
		return err
	}
	repositoryCI, err := snowClient.IdentifyReconcilePackageRepository(context.Background(), repoName)
	if err != nil {
		if isTemporarySnowError(err) {
			logger.Info("  -> Temporary ServiceNow error during repository discovery. Retrying on next run", "id", job.ID, "error", err)
			return nil
		}
		return failDiscovery(mcmpClient, job, fmt.Sprintf("IdentifyReconcilePackageRepository ist fehlgeschlagen: %v", err))
	}
	if repositoryCI.HasErrors() {
		return failDiscovery(mcmpClient, job, "ServiceNow Identify-Reconcile meldet einen Fehler")
	}

	repository, err = mcmpClient.UpdateRepositorySnowIdentity(repository.ID, repoName, repositoryCI.SysId, repositoryCI.ClassName)
	if err != nil {
		return failDiscovery(mcmpClient, job, fmt.Sprintf("SNow-Identität des Repository konnte nicht gespeichert werden: %v", err))
	}
	jobCi, err := registerJobCi(mcmpClient, snowClient, job, repositoryCI.SysId, repoName, repositoryCI.ClassName)
	if err != nil {
		return failDiscovery(mcmpClient, job, err.Error())
	}
	if err := mcmpClient.MarkJobCiDiscovered(jobCi.ID); err != nil {
		logger.Error("Failed to record discovery success on job CI", "jobCiId", jobCi.ID, "error", err)
	}

	// 5. Link the job to the repository. The CI already exists in ServiceNow and
	//    the identity is already stored in the database, so the discovery is
	//    complete at this point. The job is therefore marked as successful and
	//    must not wait for an external callback; it continues with the tagging
	//    phase on the next scheduler run.
	job.RepositoryID = &repository.ID
	job.Repository = repository
	job.QuickDiscoveryStatus = db.QuickdiscoveryStatusSuccessful
	job.Status = db.JobStatusQuickdiscoveryCompleted
	if err := mcmpClient.UpdateJob(job); err != nil {
		return failDiscovery(mcmpClient, job, fmt.Sprintf("Job konnte nicht aktualisiert werden: %v", err))
	}

	logger.DebugPrintf("END - repository discovery\n")
	return nil
}

// maxQuickDiscoveryRetries is the number of failed SERVER quick discovery attempts
// after which no further attempt is started automatically. When the limit is reached
// a ServiceNow incident is created and the job waits for its resolution; resolving
// the incident starts the quick discovery again with a reset counter.
const maxQuickDiscoveryRetries = 10

// finalizeQuickDiscoveryFailure marks the discovery phase as completed with an
// error and stores a generic error title/description on the job. It is used when
// the discovery retry limit is exceeded and no incident handling takes place.
func finalizeQuickDiscoveryFailure(mcmpClient *db.Client, job *db.Job) {
	job.Status = db.JobStatusQuickdiscoveryCompleted
	if job.Title == nil || strings.TrimSpace(*job.Title) == "" {
		job.Title = replaceVariables(job.ActionErrorTitle, "Quick Discovery failed")
	}
	if job.Description == nil || strings.TrimSpace(*job.Description) == "" {
		job.Description = replaceVariables(job.ActionErrorDescription, "Quick Discovery failed")
	}
	if err := mcmpClient.UpdateJob(job); err != nil {
		logger.Error("Failed to update job", "id", job.ID, "error", err)
	}
}

// handleQuickDiscoveryIncident creates a ServiceNow incident after the SERVER quick
// discovery failed maxQuickDiscoveryRetries times and puts the job into the
// waiting-for-incident-resolution state. The incident is flagged with
// retry_on_resolve = true, so resolving the incident starts the quick discovery
// again with a reset retry counter.
func handleQuickDiscoveryIncident(callbackURLIncident string, mcmpClient *db.Client, snowClients map[int64]*snowClient, job *db.Job) error {
	snowClient, err := getSnowClientForJob(snowClients, job)
	if err != nil {
		logger.Warn("Cannot create incident for discovery failure", "jobId", job.ID, "error", err)
		return err
	}

	callerID := resolveIncidentCallerID(job, defaultServiceNowUserSysID)

	title := fmt.Sprintf("[MCMP] Job-ID %d", job.ID)
	if job.Title != nil && *job.Title != "" {
		title = fmt.Sprintf("[MCMP] %d : %s", job.ID, *job.Title)
	}
	title = truncateString(title, maxChangeShortDescriptionLen)

	discoveryLabel := "Quick Discovery"
	checkHint := fmt.Sprintf("Bitte prüfen Sie, warum die ServiceNow Quick Discovery für den Server %s (IP %s) nicht erfolgreich ist (z. B. DNS-Eintrag, Erreichbarkeit, Discovery-Credentials, MID-Server).\n", derefString(job.Hostname), derefString(job.IP))
	summary := fmt.Sprintf("Die %s ist nach mehreren Versuchen fehlgeschlagen.", discoveryLabel)
	jobCis, loadErr := mcmpClient.FindJobCisByJobID(job.ID)
	if loadErr == nil {
		if joined := joinJobCiDiscoveryErrors(jobCis); strings.TrimSpace(joined) != "" {
			summary = joined
		}
	}

	descriptionBuilder := &strings.Builder{}
	descriptionBuilder.WriteString(fmt.Sprintf("Die MCMP (%s) konnte die %s für den Job mit der ID %d nach mehreren Versuchen nicht abschließen.\n\n", identifier, discoveryLabel, job.ID))
	descriptionBuilder.WriteString(fmt.Sprintf("\nFehlermeldung:\n%s\n", summary))
	descriptionBuilder.WriteString("\n" + checkHint)
	descriptionBuilder.WriteString("\nHinweise zur weiteren Verarbeitung:\n")
	descriptionBuilder.WriteString(fmt.Sprintf("- Wird dieser Incident mit dem Status 'Gelöst' geschlossen, startet die MCMP die %s erneut.\n", discoveryLabel))
	descriptionBuilder.WriteString("- Wird der Incident mit dem Status 'Nicht gelöst' geschlossen, wird der zugehörige Job in der MCMP endgültig mit einem Fehler abgebrochen.")
	description := descriptionBuilder.String()

	cmdbCiSysID := getApplicationAserviceSysID(job)
	jobIncident := db.JobIncident{
		JobID:            job.ID,
		Status:           db.IncidentStatusOpen,
		SourceType:       db.IncidentSourceTypeQuickdiscovery,
		ShortDescription: &title,
		Description:      &description,
		CallerSysID:      &callerID,
		CmdbCiSysID:      &cmdbCiSysID,
		RetryOnResolve:   true,
	}

	if err := mcmpClient.SaveJobIncident(&jobIncident); err != nil {
		logger.Error("Failed to save job incident for discovery failure", "jobId", job.ID, "error", err)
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
		logger.Error("Failed to create ServiceNow incident for discovery failure", "jobId", job.ID, "error", err)
		return err
	}

	jobIncident.IncidentSysID = incidentResponse.SysID
	jobIncident.IncidentNumber = &incidentResponse.Number
	if err := mcmpClient.UpdateJobIncident(&jobIncident); err != nil {
		logger.Error("Failed to update job incident with ServiceNow data", "jobId", job.ID, "error", err)
	}

	// Reset the per-CI retry counters so the discovery starts with a clean state
	// after the incident has been resolved.
	if err := mcmpClient.ResetJobCiDiscoveryForRetry(job.ID); err != nil {
		logger.Error("Failed to reset discovery attempts after incident", "jobId", job.ID, "error", err)
	}
	job.QuickDiscoveryStatus = db.QuickdiscoveryStatusWaitingForIncidentResolution
	job.Status = db.JobStatusWaitingForIncidentResolution
	if err := mcmpClient.UpdateJob(job); err != nil {
		logger.Error("Failed to update job status after quick discovery incident", "jobId", job.ID, "error", err)
	}

	logger.Info("  -> Incident created for discovery failure", "id", job.ID)
	return nil
}

// lbCmdbEntry is a single loadbalancer service entry returned by AWX in the
// cmdb_result_list field.
type lbCmdbEntry struct {
	Name         string `json:"name"`
	HostName     string `json:"host_name"`
	IP           string `json:"ip"`
	Port         string `json:"port"`
	LoadBalancer struct {
		Name         string `json:"name"`
		SerialNumber string `json:"serial_number"`
	} `json:"loadbalancer"`
}

// parseLbCmdbResultList parses the AWX return data and returns the loadbalancer
// CI entries from the cmdb_result_list field.
func parseLbCmdbResultList(awxReturnData *string) ([]lbCmdbEntry, error) {
	if awxReturnData == nil {
		return nil, errors.New("AWX-Rückgabewert ist nicht vorhanden")
	}

	var data struct {
		CmdbResultList []lbCmdbEntry `json:"cmdb_result_list"`
	}
	if err := json.Unmarshal([]byte(*awxReturnData), &data); err != nil {
		return nil, fmt.Errorf("AWX-Rückgabewert konnte nicht geparst werden: %w", err)
	}
	return data.CmdbResultList, nil
}

// deriveVirtualServerName reduces an AWX CI name to the MCMP virtual server name
// by cutting off everything after the "_vs" suffix. Redirect and HA variants
// (e.g. "..._https_vs-Redirect-") therefore resolve to the same parent
// "..._https_vs".
func deriveVirtualServerName(cmdbName string) string {
	if idx := strings.LastIndex(cmdbName, "_vs"); idx >= 0 {
		return cmdbName[:idx+len("_vs")]
	}
	return cmdbName
}

// validateAwxReturnDataForDiscovery checks that the AWX return data contains all
// fields required by the downstream discovery phase for the job's tagging action.
// It is used during the AWX phase so an incomplete AWX result opens an incident
// immediately instead of only failing later during discovery.
func validateAwxReturnDataForDiscovery(mcmpClient *db.Client, job *db.Job) error {
	if job == nil || !job.RequiresDiscovery() {
		return nil
	}

	if job.HasTaggingActionOfType(db.TaggingActionServer) {
		return nil
	}

	awxReturnData, err := mcmpClient.GetAwxJobReturnData(job.ID, job.AwxTemplateType)
	if err != nil {
		return fmt.Errorf("Der AWX-Rückgabewert konnte nicht geladen werden: %w", err)
	}
	if awxReturnData == nil || strings.TrimSpace(*awxReturnData) == "" {
		return errors.New("Der AWX-Job hat keinen Rückgabewert geliefert; die Discovery kann nicht durchgeführt werden")
	}

	switch {
	case job.HasTaggingActionOfType(db.TaggingActionRepository):
		repoName, parseErr := extractRepoName(awxReturnData)
		if parseErr != nil {
			return fmt.Errorf(
				"Das Feld \"reponame\" ist im AWX-Rückgabewert nicht vorhanden oder ungültig. Erwartet wird ein JSON-Objekt mit dem Feld \"reponame\", z. B. {\"reponame\":\"repo-xxx\"}. Ursache: %w",
				parseErr,
			)
		}
		if strings.TrimSpace(repoName) == "" {
			return errors.New("Das Feld \"reponame\" im AWX-Rückgabewert ist leer; für die Repository-Discovery wird ein Repository-Name benötigt")
		}

	case job.HasTaggingActionOfType(db.TaggingActionLoadbalancer):
		entries, parseErr := parseLbCmdbResultList(awxReturnData)
		if parseErr != nil {
			return fmt.Errorf(
				"Das Feld \"cmdb_result_list\" ist im AWX-Rückgabewert nicht vorhanden oder kein gültiges JSON-Array. Erwartet wird ein JSON-Objekt mit dem Feld \"cmdb_result_list\". Ursache: %w",
				parseErr,
			)
		}
		if len(entries) == 0 {
			return errors.New(
				"Das Feld \"cmdb_result_list\" im AWX-Rückgabewert ist leer; für die Loadbalancer-Discovery werden mindestens ein Eintrag mit name, host_name, ip, port, loadbalancer.name und loadbalancer.serial_number benötigt",
			)
		}

		for i, entry := range entries {
			var missing []string
			if strings.TrimSpace(entry.Name) == "" {
				missing = append(missing, "name")
			}
			if strings.TrimSpace(entry.HostName) == "" {
				missing = append(missing, "host_name")
			}
			if strings.TrimSpace(entry.IP) == "" {
				missing = append(missing, "ip")
			}
			if strings.TrimSpace(entry.Port) == "" {
				missing = append(missing, "port")
			} else if _, convErr := strconv.Atoi(strings.TrimSpace(entry.Port)); convErr != nil {
				return fmt.Errorf("Das Feld \"port\" des Eintrags %d in \"cmdb_result_list\" ist keine gültige Zahl: %q", i, entry.Port)
			}
			if strings.TrimSpace(entry.LoadBalancer.Name) == "" {
				missing = append(missing, "loadbalancer.name")
			}
			if strings.TrimSpace(entry.LoadBalancer.SerialNumber) == "" {
				missing = append(missing, "loadbalancer.serial_number")
			}
			if len(missing) > 0 {
				return fmt.Errorf("Der Loadbalancer-Eintrag %d in \"cmdb_result_list\" ist unvollständig. Es fehlen folgende Felder: %s", i, strings.Join(missing, ", "))
			}
		}

	case job.HasTaggingActionOfType(db.TaggingActionKubernetesNamespace):
		k8sUID, parseErr := extractK8sUID(awxReturnData)
		if parseErr != nil {
			return fmt.Errorf(
				"Das Feld \"k8s_uid\" ist im AWX-Rückgabewert nicht vorhanden oder ungültig. Erwartet wird ein JSON-Objekt mit dem Feld \"k8s_uid\", z. B. {\"k8s_uid\":\"<Namespace-UID>\"}. Ursache: %w",
				parseErr,
			)
		}
		if strings.TrimSpace(k8sUID) == "" {
			return errors.New("Das Feld \"k8s_uid\" im AWX-Rückgabewert ist leer; für die Kubernetes-Namespace-Discovery wird die Namespace-UID benötigt")
		}
	}

	return nil
}

// startLoadbalancerDiscovery performs the discovery phase for a job with tagging
// action LOADBALANCER.
//
// Domain model: cmp.lb_virtual_server holds the logical virtual server imported
// from the F5 configuration by mcmp-eai-loadbalancer (one row per virtual
// server). The F5 is redundant and is operated once per data center. ServiceNow
// does not recognize that several cmdb_ci_lb_service CIs belong to the same
// logical virtual server, so its discovery creates one cmp.lb_virtual_server_ci
// row per loadbalancer and per data center.
//
// The nightly ServiceNow discovery would eventually create these CIs too, but
// right after a loadbalancer was created they do not exist yet. Therefore the
// AWX return data (cmdb_result_list) reports exactly the CIs the ServiceNow
// discovery will find as well. Only these cmp.lb_virtual_server_ci CIs can be
// linked to an appservice in ServiceNow.
//
// This discovery:
//  1. reconciles every entry of the AWX cmdb_result_list in ServiceNow
//     (IdentifyReconcileLoadBalancer), creating or updating one
//     cmdb_ci_lb_service CI per entry,
//  2. stores each resulting CI in cmp.lb_virtual_server_ci,
//  3. links the CIs to their parent cmp.lb_virtual_server.
//
// The parent is looked up by name: the entry name is shortened to everything
// before and including the "_vs" suffix, because HA, redirect and data center
// variants all belong to the same logical virtual server. The parent virtual
// servers are usually already present, because mcmp-eai-loadbalancer imports them
// into the MCMP database once per minute. If a parent is missing the discovery is
// retried on the next scheduler run instead of failing permanently.
//
// The discovery is complete when the function returns, so the job is set to
// quickdiscovery_completed instead of waiting for an external callback. The
// appservice relation is deliberately NOT written here: the CIs are tagged to the
// appservice in the tagging phase (see tagLoadbalancer) right after ServiceNow
// accepted the tag, so the database stays in sync with ServiceNow.
func startLoadbalancerDiscovery(mcmpClient *db.Client, snowClients map[int64]*snowClient, job *db.Job) error {
	logger.DebugPrintf("START - loadbalancer discovery\n")

	// 1. Determine the loadbalancer CI entries from the AWX return data.
	awxReturnData, err := mcmpClient.GetAwxJobReturnData(job.ID, job.AwxTemplateType)
	if err != nil {
		return failDiscovery(mcmpClient, job, fmt.Sprintf("AWX-Rückgabewert konnte nicht ermittelt werden: %v", err))
	}
	entries, err := parseLbCmdbResultList(awxReturnData)
	if err != nil {
		return failDiscovery(mcmpClient, job, err.Error())
	}
	if len(entries) == 0 {
		return failDiscovery(mcmpClient, job, "AWX-Rückgabewert enthält keine Loadbalancer-CI-Liste")
	}

	snowClient, err := getSnowClientForJob(snowClients, job)
	if err != nil {
		return err
	}

	// 2. Group the entries by their parent virtual server name. In the common
	//    case all entries (HTTPS service and its redirect) resolve to the same
	//    parent.
	type vsGroup struct {
		serverName string
		entries    []lbCmdbEntry
	}
	groups := make(map[string]*vsGroup)
	var orderedNames []string

	for _, entry := range entries {
		serverName := strings.TrimSpace(deriveVirtualServerName(entry.Name))
		if serverName == "" {
			return failDiscovery(mcmpClient, job, fmt.Sprintf("Virtual-Server-Name konnte für %q nicht ermittelt werden", entry.Name))
		}
		group, ok := groups[serverName]
		if !ok {
			group = &vsGroup{serverName: serverName}
			groups[serverName] = group
			orderedNames = append(orderedNames, serverName)
		}
		group.entries = append(group.entries, entry)
	}

	// 3. Load parents and reconcile every CI in ServiceNow. Only memory is
	//    changed here; database writes happen after all lookups succeeded, so a
	//    missing parent does not leave partial state.
	serverByID := make(map[int64]*db.LbVirtualServer)
	cisByServer := make(map[int64][]db.LbVirtualServerCi)
	var primaryServer *db.LbVirtualServer

	for _, serverName := range orderedNames {
		group := groups[serverName]

		server, err := mcmpClient.FindLbVirtualServerByName(serverName)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			errMsg := fmt.Sprintf("LbVirtualServer %q ist noch nicht in der MCMP-Datenbank vorhanden", serverName)
			job.QuickDiscoveryStatus = db.QuickdiscoveryStatusWaitingForDataImport
			job.Status = db.JobStatusWaitingForDataImport
			if updateErr := mcmpClient.UpdateJob(job); updateErr != nil {
				logger.Error("Failed to update job", "id", job.ID, "error", updateErr)
				return updateErr
			}
			logger.Warn("LbVirtualServer ist noch nicht in der MCMP-Datenbank vorhanden, Wiederholung beim nächsten Scheduler-Lauf", "server", serverName, "jobId", job.ID)
			return errors.New(errMsg)
		}
		if err != nil {
			return failDiscovery(mcmpClient, job, fmt.Sprintf("LbVirtualServer %q konnte nicht geladen werden: %v", serverName, err))
		}

		serverByID[server.ID] = server
		if primaryServer == nil {
			primaryServer = server
		}

		for _, entry := range group.entries {
			port, err := strconv.Atoi(strings.TrimSpace(entry.Port))
			if err != nil {
				return failDiscovery(mcmpClient, job, fmt.Sprintf("Port %q konnte nicht geparst werden: %v", entry.Port, err))
			}

			ci, err := snowClient.IdentifyReconcileLoadBalancer(
				context.Background(),
				entry.Name,
				entry.HostName,
				entry.IP,
				port,
				entry.LoadBalancer.SerialNumber,
				entry.LoadBalancer.Name,
			)
			if err != nil {
				if isTemporarySnowError(err) {
					logger.Info("  -> Temporary ServiceNow error during loadbalancer discovery. Retrying on next run", "id", job.ID, "error", err)
					return nil
				}
				return failDiscovery(mcmpClient, job, fmt.Sprintf("IdentifyReconcileLoadBalancer für %q ist fehlgeschlagen: %v", entry.Name, err))
			}
			if ci.HasErrors() {
				return failDiscovery(mcmpClient, job, fmt.Sprintf("ServiceNow Identify-Reconcile meldet einen Fehler für %q", entry.Name))
			}

			now := time.Now().In(berlinLocation)
			cisByServer[server.ID] = append(cisByServer[server.ID], db.LbVirtualServerCi{
				SnowName:           entry.Name,
				SnowSysID:          ci.SysId,
				SnowSysClass:       ci.ClassName,
				SnowLastDiscovered: &now,
			})
		}
	}

	if primaryServer == nil {
		return failDiscovery(mcmpClient, job, "kein LbVirtualServer für die CI-Verknüpfung gefunden")
	}

	// 4. Persist the CIs grouped by parent.
	for serverID, cis := range cisByServer {
		server := serverByID[serverID]
		if err := mcmpClient.UpsertLbVirtualServerCIs(serverID, cis); err != nil {
			return failDiscovery(mcmpClient, job, fmt.Sprintf("LbVirtualServerCIs für %q konnten nicht gespeichert werden: %v", server.Name, err))
		}

		for _, ci := range cis {
			jobCi, regErr := registerJobCi(mcmpClient, snowClient, job, ci.SnowSysID, ci.SnowName, ci.SnowSysClass)
			if regErr != nil {
				return failDiscovery(mcmpClient, job, regErr.Error())
			}
			if markErr := mcmpClient.MarkJobCiDiscovered(jobCi.ID); markErr != nil {
				logger.Error("Failed to record discovery success on job CI", "jobCiId", jobCi.ID, "error", markErr)
			}
		}
	}

	// 5. Link the job to the primary virtual server.
	if err := mcmpClient.UpdateJobReferenceID(job.ID, db.JobReferenceLbVirtualServer, primaryServer.ID); err != nil {
		return failDiscovery(mcmpClient, job, fmt.Sprintf("Job konnte nicht mit LbVirtualServer %q verknüpft werden: %v", primaryServer.Name, err))
	}

	// 6. Mark the discovery as successful; it continues with tagging on the next
	//    scheduler run.
	job.LbVirtualServerID = &primaryServer.ID
	job.LbVirtualServer = primaryServer
	job.QuickDiscoveryStatus = db.QuickdiscoveryStatusSuccessful
	job.Status = db.JobStatusQuickdiscoveryCompleted
	if err := mcmpClient.UpdateJob(job); err != nil {
		return failDiscovery(mcmpClient, job, fmt.Sprintf("Job konnte nicht aktualisiert werden: %v", err))
	}

	logger.DebugPrintf("END - loadbalancer discovery\n")
	return nil
}

// startKubernetesNamespaceDiscovery performs the discovery phase for a job with
// tagging action KUBERNETES_NAMESPACE.
//
// In contrast to the server action, this discovery does not start a quick discovery in
// ServiceNow which reports back through a callback. The namespace CI is identified or
// reconciled in ServiceNow directly inside this function (see step 4) and the resulting
// namespace is persisted in cmp.kubernetes_namespace afterwards (see step 5). The
// discovery is therefore already finished when the function returns, so the job is set
// to successful / quickdiscovery_completed instead of waiting for an external callback.
func startKubernetesNamespaceDiscovery(mcmpClient *db.Client, snowClients map[int64]*snowClient, job *db.Job) error {
	logger.DebugPrintf("START - kubernetes namespace discovery\n")

	// 1. Determine the namespace name from the hostname of the job.
	if job.Hostname == nil || strings.TrimSpace(*job.Hostname) == "" {
		return failDiscovery(mcmpClient, job, "hostname ist nicht gesetzt")
	}
	namespaceName := strings.TrimSpace(*job.Hostname)

	// 2. Determine the k8s_uid from the AWX return data.
	awxReturnData, err := mcmpClient.GetAwxJobReturnData(job.ID, job.AwxTemplateType)
	if err != nil {
		return failDiscovery(mcmpClient, job, fmt.Sprintf("AWX-Rückgabewert konnte nicht ermittelt werden: %v", err))
	}
	k8sUID, err := extractK8sUID(awxReturnData)
	if err != nil {
		return failDiscovery(mcmpClient, job, err.Error())
	}

	// 3. Load the Kubernetes cluster from the job relation.
	clusterID := int64(0)
	if job.KubernetesClusterID != nil {
		clusterID = *job.KubernetesClusterID
	}
	if clusterID == 0 && job.KubernetesCluster != nil {
		clusterID = job.KubernetesCluster.ID
	}
	if clusterID == 0 {
		return failDiscovery(mcmpClient, job, "kubernetes_cluster_id ist nicht gesetzt")
	}
	cluster, err := mcmpClient.FindKubernetesClusterByID(clusterID)
	if err != nil {
		return failDiscovery(mcmpClient, job, fmt.Sprintf("Kubernetes-Cluster %d konnte nicht geladen werden: %v", clusterID, err))
	}
	if cluster.K8sUID == nil || strings.TrimSpace(*cluster.K8sUID) == "" {
		return failDiscovery(mcmpClient, job, fmt.Sprintf("Kubernetes-Cluster %d hat keine k8s_uid", clusterID))
	}
	clusterK8sUID := strings.TrimSpace(*cluster.K8sUID)

	// The CMDB environment is derived from the parent cluster: a namespace
	// always inherits the environment of the cluster it belongs to.
	if cluster.Environment == nil {
		return failDiscovery(mcmpClient, job, fmt.Sprintf("Kubernetes-Cluster %d hat keine Umgebung", clusterID))
	}
	environment, err := mapEnvironmentToCmdb(*cluster.Environment)
	if err != nil {
		return failDiscovery(mcmpClient, job, fmt.Sprintf("Umgebung des Kubernetes-Clusters %d konnte nicht ermittelt werden: %v", clusterID, err))
	}

	// 4. Get the ServiceNow client and run the identify-reconcile call, which creates
	//    or updates the namespace CI in ServiceNow.
	snowClient, err := getSnowClientForJob(snowClients, job)
	if err != nil {
		return err
	}
	namespaceCI, err := snowClient.IdentifyReconcileKubernetesNamespace(context.Background(), k8sUID, namespaceName, clusterK8sUID, environment)
	if err != nil {
		if isTemporarySnowError(err) {
			logger.Info("  -> Temporary ServiceNow error during kubernetes namespace discovery. Retrying on next run", "id", job.ID, "error", err)
			return nil
		}
		return failDiscovery(mcmpClient, job, fmt.Sprintf("IdentifyReconcileKubernetesNamespace ist fehlgeschlagen: %v", err))
	}
	if namespaceCI.HasErrors() {
		return failDiscovery(mcmpClient, job, "ServiceNow Identify-Reconcile meldet einen Fehler")
	}

	// 5. Insert a new record in cmp.kubernetes_namespace for the CI created in
	//    ServiceNow.
	now := time.Now().In(berlinLocation)
	namespace := &db.KubernetesNamespace{
		ClusterID:      cluster.ID,
		Name:           namespaceName,
		SysID:          namespaceCI.SysId,
		SysClass:       &namespaceCI.ClassName,
		LastDiscovered: &now,
		K8sUID:         &k8sUID,
		Environment:    cluster.Environment,
	}
	if err := mcmpClient.CreateKubernetesNamespace(namespace); err != nil {
		return failDiscovery(mcmpClient, job, fmt.Sprintf("Kubernetes-Namespace konnte nicht angelegt werden: %v", err))
	}

	jobCi, err := registerJobCi(mcmpClient, snowClient, job, namespaceCI.SysId, namespaceName, namespaceCI.ClassName)
	if err != nil {
		return failDiscovery(mcmpClient, job, err.Error())
	}
	if err := mcmpClient.MarkJobCiDiscovered(jobCi.ID); err != nil {
		logger.Error("Failed to record discovery success on job CI", "jobCiId", jobCi.ID, "error", err)
	}

	// 6. Link the job to the new Kubernetes namespace. The CI already exists in
	//    ServiceNow and the namespace is already stored in the database, so the
	//    discovery is complete at this point. The job is therefore marked as
	//    successful and must not wait for an external callback; it continues with the
	//    tagging phase on the next scheduler run.
	job.KubernetesNamespaceID = &namespace.ID
	job.KubernetesNamespace = namespace
	job.QuickDiscoveryStatus = db.QuickdiscoveryStatusSuccessful
	job.Status = db.JobStatusQuickdiscoveryCompleted
	if err := mcmpClient.UpdateJob(job); err != nil {
		return failDiscovery(mcmpClient, job, fmt.Sprintf("Job konnte nicht aktualisiert werden: %v", err))
	}
	logger.DebugPrintf("END - kubernetes namespace discovery\n")
	return nil
}

func extractK8sUID(awxReturnData *string) (string, error) {
	if awxReturnData == nil {
		return "", errors.New("AWX-Rückgabewert ist nicht vorhanden")
	}

	var data struct {
		K8sUID string `json:"k8s_uid"`
	}
	if err := json.Unmarshal([]byte(*awxReturnData), &data); err != nil {
		return "", fmt.Errorf("AWX-Rückgabewert konnte nicht geparst werden: %w", err)
	}
	if strings.TrimSpace(data.K8sUID) == "" {
		return "", errors.New("k8s_uid fehlt im AWX-Rückgabewert")
	}
	return data.K8sUID, nil
}

// extractRepoName returns the repository name from the AWX return data. The
// return data is a JSON document containing the "reponame" field, e.g.
// {"reponame": "repo-xxx"}.
func extractRepoName(awxReturnData *string) (string, error) {
	if awxReturnData == nil {
		return "", errors.New("AWX-Rückgabewert ist nicht vorhanden")
	}

	var data struct {
		RepoName string `json:"reponame"`
	}
	if err := json.Unmarshal([]byte(*awxReturnData), &data); err != nil {
		return "", fmt.Errorf("AWX-Rückgabewert konnte nicht geparst werden: %w", err)
	}
	if strings.TrimSpace(data.RepoName) == "" {
		return "", errors.New("reponame fehlt im AWX-Rückgabewert")
	}
	return strings.TrimSpace(data.RepoName), nil
}

// mapEnvironmentToCmdb translates the DB environment type into the value
// ServiceNow expects in the "environment" field. Unsupported types return an
// error so no silent empty value is sent to ServiceNow.
func mapEnvironmentToCmdb(t db.EnvironmentType) (snow.CMDBEnvironment, error) {
	switch t {
	case db.EnvironmentTypeC, db.EnvironmentTypeK:
		return snow.CMDBEnvironmentTest, nil
	case db.EnvironmentTypeP, db.EnvironmentTypeS:
		return snow.CMDBEnvironmentProduction, nil
	default:
		return "", fmt.Errorf("unsupported environment type %q for CMDB", t)
	}
}
