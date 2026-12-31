package main

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/snow"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/utils"
)

// snowClassServer is the ServiceNow class of the server hardware CI which the
// quick discovery creates.
const snowClassServer = "cmdb_ci_server"

// getCISysIDs extracts the CI sys_ids of a job from its master data. It is used when
// the change ticket is created.
func getCISysIDs(job *db.Job) []string {
	collector := utils.NewStringCollector()

	// Server: VMware instance CI and server hardware CI
	if job.Server != nil {
		collector.AddPtr(job.Server.SnowInstanceSysID)
		collector.AddPtr(job.Server.SnowServerSysID)
	}

	// Loadbalancer: the job only references the virtual server, so all subordinate
	// CIs of the virtual server have to be added. The CIs must be preloaded by the
	// database client (Preload("LbVirtualServer.CIs")); without the preload the
	// slice is empty and no LB CI would be passed to ServiceNow.
	if job.LbVirtualServer != nil {
		for _, ci := range job.LbVirtualServer.CIs {
			collector.Add(ci.SnowSysID)
		}
	}

	// Storage: NetApp ONTAP volume/qtree and StorageGRID bucket
	if job.OntapVolume != nil {
		collector.AddPtr(job.OntapVolume.SnowSysID)
	}
	if job.OntapQtree != nil {
		collector.AddPtr(job.OntapQtree.SnowSysID)
	}
	if job.StoragegridBucket != nil {
		collector.AddPtr(job.StoragegridBucket.SnowSysID)
	}

	// Kubernetes and repository. Note: these entities use SysID (without the
	// "Snow" prefix) instead of SnowSysID.
	if job.KubernetesNamespace != nil {
		collector.Add(job.KubernetesNamespace.SysID)
	}
	if job.Repository != nil {
		collector.AddPtr(job.Repository.SnowSysID)
	}
	if job.KubernetesCluster != nil {
		collector.Add(job.KubernetesCluster.SysID)
	}

	return collector.Values()
}

// getChangeCiSysIDs returns the sys_ids of the CIs which have to be added to the
// change ticket when it is closed. The CIs depend on the tagging action of the job:
//
//	SERVER               -> the CI discovered by the quick discovery
//	LOADBALANCER         -> all CIs of the referenced virtual server
//	REPOSITORY           -> the repository CI
//	KUBERNETES_NAMESPACE -> the CI of the referenced namespace
//
// CIs which are not known yet are skipped silently, because the discovery of the new
// tagging actions does not attach CIs to the job at the moment.
func getChangeCiSysIDs(job *db.Job) []string {
	collector := utils.NewStringCollector()

	switch {
	case job.HasTaggingActionOfType(db.TaggingActionServer):
		for i := range job.JobCis {
			jobCi := &job.JobCis[i]
			// The pending row of a running quick discovery has no sys_id yet.
			if jobCi.IsPending() {
				continue
			}
			if jobCi.SnowSysClass != nil && strings.TrimSpace(*jobCi.SnowSysClass) == snowClassServer {
				collector.Add(jobCi.SnowSysID)
			}
		}
	case job.HasTaggingActionOfType(db.TaggingActionLoadbalancer):
		// The CIs of a virtual server are not part of the virtual server itself but
		// are stored in cmp.lb_virtual_server_ci, so they have to be read from the
		// CIs slice (requires Preload("LbVirtualServer.CIs")).
		if job.LbVirtualServer != nil {
			for _, ci := range job.LbVirtualServer.CIs {
				collector.Add(ci.SnowSysID)
			}
		}
	case job.HasTaggingActionOfType(db.TaggingActionRepository):
		if job.Repository != nil {
			collector.AddPtr(job.Repository.SnowSysID)
		}
	case job.HasTaggingActionOfType(db.TaggingActionKubernetesNamespace):
		if job.KubernetesNamespace != nil {
			collector.Add(job.KubernetesNamespace.SysID)
		}
	}

	return collector.Values()
}

func addCiToChange(snowClients map[int64]*snowClient, job *db.Job) error {
	logger.DebugPrintf("add ci to change %+v\n", job)

	if !job.ChangeRequired {
		return nil
	}

	ciSysIDs := getChangeCiSysIDs(job)
	if len(ciSysIDs) == 0 {
		logger.DebugPrintf(" - No CI available for change ticket of job %d (tagging action %v)\n", job.ID, job.TaggingAction)
		return nil
	}
	if job.ChangeSysId == nil || *job.ChangeSysId == "" {
		return fmt.Errorf("change sys_id is not set for job %d, CIs cannot be added", job.ID)
	}

	snowClient, err := getSnowClientForJob(snowClients, job)
	if err != nil {
		return err
	}

	// Every CI belonging to the tagging action is added to the change ticket. A
	// failing CI must not prevent the remaining CIs from being added, so the errors
	// are collected and returned as a single error.
	errParts := make([]string, 0, len(ciSysIDs))
	for _, ciSysID := range ciSysIDs {
		addCi := snow.ChangeAddCiRequest{
			CI: ciSysID,
		}
		if err := snowClient.AddCiToChangeTicket(*job.ChangeSysId, addCi); err != nil {
			errParts = append(errParts, fmt.Sprintf("failed to add CI '%s': %v", ciSysID, err))
			continue
		}
		logger.DebugPrintf(" - Added CI sys_id = '%s' to change ticket '%s'\n", ciSysID, *job.ChangeSysId)
	}

	if len(errParts) > 0 {
		return fmt.Errorf("failed to add %d of %d CI(s) to change ticket %s: %s",
			len(errParts), len(ciSysIDs), *job.ChangeSysId, strings.Join(errParts, "; "))
	}
	return nil
}

// derefString returns the value of p or an empty string for a nil pointer.
func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// stringPtrOrNil returns nil for empty or whitespace-only values.
func stringPtrOrNil(value string) *string {
	if trimmed := strings.TrimSpace(value); trimmed != "" {
		return &trimmed
	}
	return nil
}

// registerJobCi stores a CI which was created or reconciled during the discovery
// phase in cmp.job_ci. The write is idempotent (job_id + snow_sys_id), so it also
// works when the discovery is retried. tag_* fields are left at their default so
// the tagging phase can fill them. The ServiceNow UI link is built by the client,
// so the scheduler does not keep its own link template.
func registerJobCi(mcmpClient *db.Client, snowClient *snow.Client, job *db.Job, sysID, snowName, sysClass string) (*db.JobCi, error) {
	if mcmpClient == nil {
		return nil, errors.New("MCMP client is not set")
	}
	if job == nil {
		return nil, errors.New("job must not be nil")
	}
	if strings.TrimSpace(sysID) == "" {
		return nil, errors.New("sys_id must not be empty")
	}

	action := db.TaggingActionServer
	if job.TaggingAction != nil {
		action = *job.TaggingAction
	}

	now := time.Now().In(berlinLocation)
	jobCi := &db.JobCi{
		JobID:         job.ID,
		TaggingAction: action,
		SnowSysID:     strings.TrimSpace(sysID),
		SnowName:      stringPtrOrNil(snowName),
		SnowSysClass:  stringPtrOrNil(sysClass),
		TaggingStatus: db.TaggingStatusNew,
		DiscoveredAt:  &now,
	}

	// The link is derived from the configured ServiceNow endpoint. A failing link
	// must not abort the discovery: the CI row matters more than its URL.
	if snowClient != nil {
		link, linkErr := snowClient.GetCIURL(sysClass, sysID)
		if linkErr != nil {
			logger.Warn("Failed to build the ServiceNow link of the CI",
				"sysId", sysID, "sysClass", sysClass, "error", linkErr)
		} else {
			jobCi.SnowLink = &link
		}
	}

	if job.Appservice != nil {
		jobCi.AppserviceNumber = stringPtrOrNil(job.Appservice.Number)
	}

	if err := mcmpClient.UpsertJobCi(jobCi); err != nil {
		return nil, fmt.Errorf("failed to register CI %q in cmp.job_ci: %w", sysID, err)
	}
	return jobCi, nil
}

// jobCiLabel returns a readable name for log and error messages.
func jobCiLabel(jobCi *db.JobCi) string {
	if jobCi == nil {
		return "<nil>"
	}
	if name := strings.TrimSpace(derefString(jobCi.SnowName)); name != "" {
		return name
	}
	return jobCi.SnowSysID
}

// tagJobCi tags a single CI to the appservice of the job in ServiceNow and
// records the result on the cmp.job_ci row.
func tagJobCi(mcmpClient *db.Client, snowClient *snow.Client, job *db.Job, jobCi *db.JobCi) error {
	if jobCi == nil {
		return errors.New("job CI must not be nil")
	}
	// A CI which ServiceNow already accepted is not tagged again, so a retry after a
	// partial failure or an incident only repeats the failed CIs.
	if jobCi.TaggingStatus == db.TaggingStatusSuccessful {
		logger.DebugPrintf(" - CI (%s) is already tagged, skipping\n", jobCiLabel(jobCi))
		return nil
	}
	if snowClient == nil {
		return errors.New("snowClient is not set")
	}
	appserviceNumber := ""
	if job != nil && job.Appservice != nil {
		appserviceNumber = job.Appservice.Number
	}
	if strings.TrimSpace(appserviceNumber) == "" {
		return errors.New("AppService Number ist nicht gesetzt")
	}

	logger.DebugPrintf(" - Tag CI (%s) sys_id = '%s' to AppService Number '%s'\n",
		jobCiLabel(jobCi), jobCi.SnowSysID, appserviceNumber)

	if err := snowClient.PostTag(appserviceNumber, jobCi.SnowSysID); err != nil {
		errMsg := fmt.Sprintf("Tagging des CI %q ist fehlgeschlagen: %v", jobCiLabel(jobCi), err)
		if markErr := mcmpClient.MarkJobCiTaggingFailed(jobCi.ID, errMsg); markErr != nil {
			logger.Error("Failed to record tagging failure on job CI", "jobCiId", jobCi.ID, "error", markErr)
		}
		return errors.New(errMsg)
	}

	if err := mcmpClient.MarkJobCiTagged(jobCi.ID); err != nil {
		return fmt.Errorf("Tagging des CI %q war erfolgreich, konnte aber nicht gespeichert werden: %w", jobCiLabel(jobCi), err)
	}
	return nil
}

// maxTaggingAttempts returns the highest tagging attempt counter of the job CIs.
func maxTaggingAttempts(jobCis []db.JobCi) int {
	max := 0
	for _, jobCi := range jobCis {
		if jobCi.TaggingAttempts > max {
			max = jobCi.TaggingAttempts
		}
	}
	return max
}

// joinJobCiDiscoveryErrors collects the discovery error messages of all job CIs.
func joinJobCiDiscoveryErrors(jobCis []db.JobCi) string {
	collector := utils.NewStringCollector()
	for _, jobCi := range jobCis {
		if jobCi.DiscoveryError != nil && strings.TrimSpace(*jobCi.DiscoveryError) != "" {
			collector.Add(*jobCi.DiscoveryError)
		}
	}
	return strings.Join(collector.Values(), "\n")
}

// joinJobCiTaggingErrors collects the tagging error messages of all job CIs.
func joinJobCiTaggingErrors(jobCis []db.JobCi) string {
	collector := utils.NewStringCollector()
	for _, jobCi := range jobCis {
		if jobCi.TaggingError != nil && strings.TrimSpace(*jobCi.TaggingError) != "" {
			collector.Add(*jobCi.TaggingError)
		}
	}
	return strings.Join(collector.Values(), "\n")
}
