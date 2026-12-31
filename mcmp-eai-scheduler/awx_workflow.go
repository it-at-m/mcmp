package main

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	awx "github.com/euerla/goawx/client"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
)

func syncWorkflowNodes(ctx context.Context, awxClient *awx.AWX, mcmpClient JobUpdater, job *db.Job, awxJob *db.AwxJob, previousWorkflowJobIDs []int64) error {
	if job.AwxTemplateType != db.AwxTemplateTypeWorkflow || awxJob.AwxJobID == nil {
		return nil
	}
	nodes, err := collectAllWorkflowNodes(ctx, awxClient, job.Awx.ApiEndpoint, *awxJob.AwxJobID, *awxJob.AwxJobID, 1)
	if err != nil {
		return err
	}

	// A relaunched workflow ("Relaunch from failed") only executes the nodes that
	// failed before; all other nodes are skipped and reference their last successful
	// execution. Reconstruct that history from the older runs of the same label.
	if len(previousWorkflowJobIDs) > 0 {
		if err := enrichSkippedNodesFromPreviousRuns(ctx, awxClient, job.Awx.ApiEndpoint, previousWorkflowJobIDs, nodes); err != nil {
			logger.Warn("Failed to enrich skipped workflow nodes", "error", err)
		}
	}

	determineRootCause(nodes)

	for _, node := range nodes {
		node.AwxJobID = awxJob.ID
		if err := mcmpClient.SaveAwxNode(&node); err != nil {
			logger.Warn("Failed to save job node", "nodeId", node.NodeID, "awxJobId", awxJob.ID, "error", err)
		}
	}
	return nil
}

// enrichSkippedNodesFromPreviousRuns fills the nodes of a relaunched workflow that
// did not execute in the current run with the data of their last real execution.
//
// A "Relaunch from failed" run skips every node which already succeeded before (the
// node has no job and "prior_run_succeeded" is set). The last successful execution
// of such a node may lie several runs back, because a job can fail at multiple nodes
// and the operator relaunches until every node has succeeded. The runs are therefore
// processed in ascending ID order and the newest real execution wins.
//
// Matching uses a path key (the sequence of node identifiers from the root of the
// workflow graph to the node), because a single identifier such as "MAIN" can occur
// in several parallel branches of the same workflow.
func enrichSkippedNodesFromPreviousRuns(ctx context.Context, awxClient *awx.AWX, apiEndpoint string, previousWorkflowJobIDs []int64, nodes []db.AwxNode) error {
	if len(previousWorkflowJobIDs) == 0 || len(nodes) == 0 {
		return nil
	}

	history := make([][]db.AwxNode, 0, len(previousWorkflowJobIDs))
	for _, workflowJobID := range previousWorkflowJobIDs {
		runNodes, err := collectAllWorkflowNodes(ctx, awxClient, apiEndpoint, workflowJobID, workflowJobID, 1)
		if err != nil {
			// A single broken historical run must not abort the whole import.
			logger.Warn("Failed to read workflow nodes of a previous run, skipping it for enrichment",
				"workflowJobId", workflowJobID, "error", err)
			continue
		}
		history = append(history, runNodes)
	}

	applyNodeHistory(nodes, history)
	return nil
}

// applyNodeHistory fills the skipped nodes of a relaunched workflow (nodes without
// their own job, marked "successful" because of "prior_run_succeeded") with the
// data of their last real execution. It is extracted from
// enrichSkippedNodesFromPreviousRuns so the matching logic can be unit tested
// without an AWX client.
//
// history contains the nodes of the older runs of the same label, in ascending
// workflow job ID order. Runs are processed oldest first and every real execution
// overwrites the previous one, so the newest run wins.
func applyNodeHistory(nodes []db.AwxNode, history [][]db.AwxNode) {
	latestByPath := make(map[string]db.AwxNode)

	for _, runNodes := range history {
		paths := buildWorkflowNodePaths(runNodes)
		for i := range runNodes {
			if runNodes[i].JobAwxID == nil || paths[i] == "" {
				continue
			}
			latestByPath[paths[i]] = runNodes[i]
		}
	}

	paths := buildWorkflowNodePaths(nodes)
	for i := range nodes {
		if nodes[i].JobAwxID != nil || paths[i] == "" {
			continue
		}
		// Only nodes skipped because they succeeded before (marked "successful"
		// during collection) are enriched. Nodes skipped because a predecessor
		// failed ("do_not_run") remain "not executed".
		if nodes[i].JobStatus == nil || *nodes[i].JobStatus != "successful" {
			continue
		}
		if latest, ok := latestByPath[paths[i]]; ok {
			copySkippedNodeData(&nodes[i], latest)
		}
	}
}

// buildWorkflowNodePaths computes a stable path key for every node of a workflow run.
// The key is the sequence of node identifiers from the root of the workflow graph down
// to the node. It is stable across "Relaunch from failed" runs - unlike the node ID or
// the job ID, which change on every run - and remains unique even when the same
// identifier occurs in several parallel branches.
//
// The returned slice is parallel to the input nodes slice; every element contains the
// path key of the node at the same index.
func buildWorkflowNodePaths(nodes []db.AwxNode) []string {
	// Map node IDs to their index in the nodes slice. AWX node IDs are globally
	// unique, so this also works across nested workflows.
	idToIndex := make(map[int64]int, len(nodes))
	for i := range nodes {
		idToIndex[nodes[i].NodeID] = i
	}

	// Resolve the parent of every node from two sources:
	// 1. The edges (success/failure/always) inside the same workflow job.
	// 2. The ParentJobID of nested workflow nodes, which links them to the
	//    workflow node whose JobAwxID equals that ParentJobID.
	parent := make([]int, len(nodes))
	for i := range parent {
		parent[i] = -1
	}

	for i := range nodes {
		node := &nodes[i]
		children := make([]int, 0, len(node.SuccessNodes)+len(node.FailureNodes)+len(node.AlwaysNodes))
		children = append(children, node.SuccessNodes...)
		children = append(children, node.FailureNodes...)
		children = append(children, node.AlwaysNodes...)
		for _, childID := range children {
			childIndex, ok := idToIndex[int64(childID)]
			if !ok {
				continue
			}
			// Only edges inside the same workflow job belong to the same graph;
			// otherwise parallel branches or nested workflows could be mixed up.
			if nodes[childIndex].ParentJobID == node.ParentJobID {
				parent[childIndex] = i
			}
		}
	}

	// Link the root nodes of a nested workflow to the workflow node of the parent
	// workflow. Only nodes without a resolved parent are considered.
	jobAwxIDToIndex := make(map[int64]int, len(nodes))
	for i := range nodes {
		if nodes[i].JobAwxID != nil {
			jobAwxIDToIndex[*nodes[i].JobAwxID] = i
		}
	}
	for i := range nodes {
		node := &nodes[i]
		if parent[i] != -1 || node.ParentJobID == 0 {
			continue
		}
		if parentIndex, ok := jobAwxIDToIndex[node.ParentJobID]; ok && parentIndex != i {
			parent[i] = parentIndex
		}
	}

	paths := make([]string, len(nodes))
	var build func(i int) string
	build = func(i int) string {
		if paths[i] != "" {
			return paths[i]
		}
		label := ""
		if nodes[i].NodeIdentifier != nil {
			label = *nodes[i].NodeIdentifier
		}
		if parent[i] == -1 {
			paths[i] = label
			return paths[i]
		}
		paths[i] = build(parent[i]) + "\x00" + label
		return paths[i]
	}
	for i := range nodes {
		build(i)
	}
	return paths
}

// copySkippedNodeData copies the job execution fields from an older run into a node
// which was skipped in the current run. Run-specific fields (NodeID, ParentJobID,
// parent link, depth) are deliberately not copied.
func copySkippedNodeData(target *db.AwxNode, source db.AwxNode) {
	target.JobAwxID = source.JobAwxID
	target.JobAwxLink = source.JobAwxLink
	target.JobName = source.JobName
	target.JobStatus = source.JobStatus
	target.JobFailed = source.JobFailed
	target.JobReturnCompleted = source.JobReturnCompleted
	target.JobReturnMessage = source.JobReturnMessage
	target.JobReturnData = source.JobReturnData
	target.JobOrg = source.JobOrg
	target.JobStarted = source.JobStarted
	target.JobFinished = source.JobFinished
	target.JobErrorMessage = source.JobErrorMessage
	target.JobExtraVars = source.JobExtraVars
	target.JobArtifacts = source.JobArtifacts
	target.JobType = source.JobType
}

// collectAllWorkflowNodes recursively collects all job details from a workflow job and its nested workflow jobs concurrently.
func collectAllWorkflowNodes(ctx context.Context, awxClient *awx.AWX, apiEndpoint string, workflowJobID int64, parentWorkflowJobID int64, depth int) ([]db.AwxNode, error) {
	var nodes []*awx.WorkflowJobNode
	err := retry(ctx, 3, 1*time.Second, 10*time.Second, func() error {
		var listErr error
		nodes, _, listErr = awxClient.WorkflowJobNodeService.ListWorkflowJobNodes(map[string]string{
			"workflow_job": strconv.FormatInt(workflowJobID, 10),
		})
		return listErr
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get workflow job nodes for workflow ID %d: %w", workflowJobID, err)
	}

	results := make([][]db.AwxNode, len(nodes))
	var wg sync.WaitGroup
	var errOnce sync.Once
	var firstErr error

	for i := range nodes {
		node := nodes[i]

		wg.Go(func() {

			// Check context cancellation
			if ctx.Err() != nil {
				errOnce.Do(func() { firstErr = ctx.Err() })
				return
			}

			jobInfos, err := processNode(ctx, awxClient, apiEndpoint, node, parentWorkflowJobID, depth)
			if err != nil {
				logger.Warn("processNode Error", "error", err)
				errOnce.Do(func() { firstErr = err })
				return
			}
			results[i] = jobInfos
		})
	}

	wg.Wait()

	if firstErr != nil {
		return nil, firstErr
	}

	var collectedJobs []db.AwxNode
	for _, res := range results {
		collectedJobs = append(collectedJobs, res...)
	}

	return sortJobNodesHierarchically(collectedJobs, parentWorkflowJobID), nil
}

// processNode handles the extraction and formatting of a single workflow node.
func processNode(ctx context.Context, awxClient *awx.AWX, apiEndpoint string, node *awx.WorkflowJobNode, parentWorkflowJobID int64, depth int) ([]db.AwxNode, error) {
	jobInfo := db.AwxNode{
		NodeID:         int64(node.ID),
		NodeIdentifier: &node.Identifier,
		ParentJobID:    parentWorkflowJobID,
		ParentJobLink:  new(fmt.Sprintf("%s/#/jobs/workflow/%d", apiEndpoint, parentWorkflowJobID)),
		JobStatus:      new("not executed"),
		JobAwxID:       nil,
		JobStarted:     nil,
		JobFinished:    nil,
		JobDepth:       &depth,
		SuccessNodes:   node.SuccessNodes,
		FailureNodes:   node.FailureNodes,
		AlwaysNodes:    node.AlwaysNodes,
	}

	// After "Relaunch from failed" AWX skips every node which already succeeded.
	// Such a node carries "prior_run_succeeded": true and has no job of its own in
	// this run. Mark it as successful here so it is not shown as "not executed";
	// the concrete execution data is copied later from the run history.
	if node.PriorRunSucceeded {
		jobInfo.JobStatus = new("successful")
	}

	if node.SummaryFields != nil && node.SummaryFields.UnifiedJobTemplate != nil {
		id := node.SummaryFields.UnifiedJobTemplate.ID
		jobInfo.TemplateID = new(int64(id))
		jobInfo.TemplateName = new(node.SummaryFields.UnifiedJobTemplate.Name)
		jobInfo.TemplateType = new(node.SummaryFields.UnifiedJobTemplate.UnifiedJobType)
		templateType := ""
		if jobInfo.TemplateType != nil {
			templateType = *jobInfo.TemplateType
		}

		switch templateType {
		case "job":
			link, err := getAwxTemplateURL(apiEndpoint, id)
			if err != nil {
				logger.Warn("failed to get AWX template URL", "id", id, "error", err)
			} else {
				jobInfo.TemplateLink = link
			}
		case "workflow_job":
			link, err := getAwxWorkflowTemplateURL(apiEndpoint, id)
			if err != nil {
				logger.Warn("failed to get AWX template URL", "id", id, "error", err)
			} else {
				jobInfo.TemplateLink = link
			}
		}
	}

	nodeIdentifierOutput := ""
	if jobInfo.TemplateName != nil {
		nodeIdentifierOutput = *jobInfo.TemplateName
	}
	if isUUID(*jobInfo.NodeIdentifier) {
		if jobInfo.TemplateName == nil {
			nodeIdentifierOutput = *jobInfo.NodeIdentifier
		}
	} else {
		nodeIdentifierOutput = *jobInfo.NodeIdentifier
	}
	jobInfo.NodeAlias = &nodeIdentifierOutput

	templateType := ""
	if jobInfo.TemplateType != nil {
		templateType = *jobInfo.TemplateType
	}

	var collectedJobs []db.AwxNode

	if isStandardJob(templateType) {
		if node.SummaryFields != nil && node.SummaryFields.Job != nil {
			jobID := int64(node.SummaryFields.Job.ID)

			jobDetails, link, err := fetchJobDetailsAndLink(ctx, awxClient, apiEndpoint, templateType, int(jobID))
			if err != nil {
				logger.DebugPrintf("Warning: failed to get details for %s ID %d (node ID %d): %v\n", templateType, jobID, node.ID, err)
				jobInfo.JobAwxID = &jobID
				jobInfo.JobStatus = new("UNKNOWN (details error)")
			} else {
				populateJobDetails(ctx, &jobInfo, jobDetails, link, awxClient, templateType)
			}
		}
		collectedJobs = append(collectedJobs, jobInfo)

	} else if templateType == "workflow_job" {
		if node.SummaryFields != nil && node.SummaryFields.Job != nil {
			jobID := node.SummaryFields.Job.ID
			var wfJobDetails *awx.WorkflowJob
			err := retry(ctx, 3, 1*time.Second, 10*time.Second, func() error {
				var getErr error
				wfJobDetails, getErr = awxClient.WorkflowJobService.GetWorkflowJob(jobID, nil)
				return getErr
			})

			if err != nil {
				logger.DebugPrintf("Warning: failed to get workflow job details for WF ID %d (node ID %d): %v\n", jobID, node.ID, err)
				jobInfo.JobAwxID = new(int64(jobID))
				if jobInfo.TemplateName != nil {
					jobInfo.JobName = jobInfo.TemplateName // Use template name as fallback
				}
				jobInfo.JobStatus = new("unknown")
				jobInfo.JobAwxLink = new(fmt.Sprintf("%s/#/jobs/workflow/%d", apiEndpoint, jobID))
			} else {
				jobInfo.JobAwxID = new(int64(wfJobDetails.ID))
				jobInfo.JobName = &wfJobDetails.Name
				jobInfo.JobType = &wfJobDetails.Type
				jobInfo.JobStatus = &wfJobDetails.Status
				jobInfo.JobStarted = &wfJobDetails.Started
				jobInfo.JobFinished = &wfJobDetails.Finished
				jobInfo.JobFailed = &wfJobDetails.Failed

				if wfJobDetails.SummaryFields != nil && wfJobDetails.SummaryFields.Organization != nil {
					jobInfo.JobOrg = new(wfJobDetails.SummaryFields.Organization.Name)
				}
				jobInfo.JobErrorMessage = new(stripANSI(wfJobDetails.JobExplanation))
				jobInfo.JobAwxLink = new(fmt.Sprintf("%s/#/jobs/workflow/%d", apiEndpoint, wfJobDetails.ID))
			}
		} else {
			if node.PriorRunSucceeded {
				jobInfo.JobStatus = new("successful")
			} else {
				jobInfo.JobStatus = new("not executed")
			}
			if jobInfo.TemplateName != nil {
				jobInfo.JobName = jobInfo.TemplateName
			}
		}
		collectedJobs = append(collectedJobs, jobInfo)

		// Recurse for children
		if node.SummaryFields != nil && node.SummaryFields.Job != nil {
			nestedWorkflowJobID := int64(node.SummaryFields.Job.ID)
			nestedJobs, err := collectAllWorkflowNodes(ctx, awxClient, apiEndpoint, nestedWorkflowJobID, *jobInfo.JobAwxID, depth+1)
			if err != nil {
				logger.DebugPrintf("Warning: error collecting nested workflow jobs for workflow ID %d (node ID %d): %v\n", nestedWorkflowJobID, node.ID, err)
			}
			collectedJobs = append(collectedJobs, nestedJobs...)
		}
	} else {
		collectedJobs = append(collectedJobs, jobInfo)
	}

	return collectedJobs, nil
}

func sortJobNodesHierarchically(nodes []db.AwxNode, rootParentID int64) []db.AwxNode {
	byParent := make(map[int64][]db.AwxNode)
	for _, node := range nodes {
		byParent[node.ParentJobID] = append(byParent[node.ParentJobID], node)
	}

	for parentID := range byParent {
		sort.Slice(byParent[parentID], func(i, j int) bool {
			nodeI := byParent[parentID][i]
			nodeJ := byParent[parentID][j]

			// If both IDs are nil (not executed), sort by NodeID ascending
			if nodeI.JobAwxID == nil && nodeJ.JobAwxID == nil {
				return nodeI.NodeID < nodeJ.NodeID
			}
			// If only nodeI is nil, it belongs at the end
			if nodeI.JobAwxID == nil {
				return false
			}
			// If only nodeJ is nil, nodeI comes first
			if nodeJ.JobAwxID == nil {
				return true
			}

			// If both IDs are present, sort by JobAwxID
			return *nodeI.JobAwxID < *nodeJ.JobAwxID
		})
	}

	var result []db.AwxNode
	var walk func(int64)
	walk = func(pID int64) {
		for _, node := range byParent[pID] {
			result = append(result, node)
			// If this node was a workflow, it might be a parent for other nodes in the list
			if node.JobAwxID != nil {
				walk(*node.JobAwxID)
			}
		}
	}

	walk(rootParentID)

	return result
}

// determineRootCause identifies the root cause of a failed workflow by evaluating
// if a failed node's error was caught by a failure path or had successful descendants.
func determineRootCause(nodes []db.AwxNode) {
	nodeMap := make(map[int64]*db.AwxNode)
	for i := range nodes {
		nodes[i].JobIsRootCause = false // Initialize for all
		nodeMap[nodes[i].NodeID] = &nodes[i]
	}

	var potentialRootCauses []*db.AwxNode

	for i := range nodes {
		node := &nodes[i]
		if node.JobStatus != nil && (*node.JobStatus == "failed" || *node.JobStatus == "error") {
			// Check if this failure was "caught" or followed by a successful node
			if !hasSuccessfulPath(node, nodeMap) {
				potentialRootCauses = append(potentialRootCauses, node)
			}
		}
	}

	// In case of multiple potential root causes (e.g., parallel paths),
	// select the one that finished earliest.
	if len(potentialRootCauses) > 0 {
		var rootCause *db.AwxNode
		for _, cause := range potentialRootCauses {
			if rootCause == nil {
				rootCause = cause
			} else if cause.JobFinished != nil && rootCause.JobFinished != nil && cause.JobFinished.Before(*rootCause.JobFinished) {
				rootCause = cause
			}
		}
		if rootCause != nil {
			rootCause.JobIsRootCause = true
		}
	}
}

// hasSuccessfulPath recursively checks if there is any successful node
// in the downstream paths (success, failure, always).
func hasSuccessfulPath(node *db.AwxNode, nodeMap map[int64]*db.AwxNode) bool {
	var nextNodes []int
	nextNodes = append(nextNodes, node.SuccessNodes...)
	nextNodes = append(nextNodes, node.FailureNodes...)
	nextNodes = append(nextNodes, node.AlwaysNodes...)

	for _, nextID := range nextNodes {
		nextNode, exists := nodeMap[int64(nextID)]
		if !exists {
			continue
		}
		if nextNode.JobStatus != nil && *nextNode.JobStatus == "successful" {
			return true
		}
		if hasSuccessfulPath(nextNode, nodeMap) {
			return true
		}
	}
	return false
}

// isStandardJob checks if the template type corresponds to a typical executeable AWX job.
func isStandardJob(templateType string) bool {
	return templateType == "job" ||
		templateType == "project_update" ||
		templateType == "inventory_update" ||
		templateType == "system_job" ||
		templateType == "workflow_approval"
}

// fetchJobDetailsAndLink retrieves the generic job details and constructs the corresponding AWX link.
func fetchJobDetailsAndLink(ctx context.Context, awxClient *awx.AWX, apiEndpoint string, templateType string, jobID int) (*awx.Job, *string, error) {
	var jobDetails *awx.Job
	var link string

	err := retry(ctx, 3, 1*time.Second, 10*time.Second, func() error {
		var getErr error
		switch templateType {
		case "job":
			jobDetails, getErr = awxClient.JobService.GetJob(jobID, nil)
			link = fmt.Sprintf("%s/#/jobs/playbook/%d", apiEndpoint, jobID)
		case "project_update":
			jobDetails, getErr = awxClient.ProjectUpdatesService.ProjectUpdateGet(jobID)
			link = fmt.Sprintf("%s/#/jobs/project/%d", apiEndpoint, jobID)
		case "inventory_update":
			jobDetails, getErr = awxClient.InventoryUpdatesService.GetInventoryUpdate(jobID)
			link = fmt.Sprintf("%s/#/jobs/inventory/%d", apiEndpoint, jobID)
		case "system_job":
			jobDetails, getErr = awxClient.SystemJobsService.GetSystemJob(jobID)
			link = fmt.Sprintf("%s/#/jobs/management/%d", apiEndpoint, jobID)
		case "workflow_approval":
			jobDetails, getErr = awxClient.WorkflowApprovalsService.GetWorkflowApproval(jobID)
			link = fmt.Sprintf("%s/#/workflow_approvals/%d", apiEndpoint, jobID)
		default:
			return fmt.Errorf("unsupported template type: %s", templateType)
		}
		return getErr
	})
	if err != nil {
		// Check if the error is due to the unsupported type, which is not a network error.
		if strings.Contains(err.Error(), "unsupported template type") {
			return nil, nil, err
		}
		return nil, nil, fmt.Errorf("failed to fetch details for %s ID %d: %w", templateType, jobID, err)
	}
	return jobDetails, &link, nil
}

// populateJobDetails maps the API response to our DisplayJobInfo struct.
func populateJobDetails(ctx context.Context, jobInfo *db.AwxNode, jobDetails *awx.Job, link *string, awxClient *awx.AWX, templateType string) {
	jobInfo.JobAwxID = new(int64(jobDetails.ID))
	jobInfo.JobName = &jobDetails.Name
	jobInfo.JobType = &jobDetails.Type
	jobInfo.JobStatus = &jobDetails.Status
	jobInfo.JobStarted = &jobDetails.Started
	jobInfo.JobFinished = &jobDetails.Finished
	jobInfo.JobAwxLink = link
	jobInfo.JobExtraVars = sortExtraVars(jobDetails.ExtraVars)

	if jobDetails.SummaryFields != nil && jobDetails.SummaryFields.Organization != nil {
		jobInfo.JobOrg = new(jobDetails.SummaryFields.Organization.Name)
	}
	jobInfo.JobErrorMessage = new(stripANSI(jobDetails.JobExplanation))

	// If the job failed, fetch detailed error events and append to explanation
	if (jobDetails.Status == "failed" || jobDetails.Status == "error") && templateType == "job" {
		detailedExplanation := getFailedJobEventsExplanation(ctx, awxClient, jobDetails.ID)
		if detailedExplanation != "" {
			if jobInfo.JobErrorMessage != nil && *jobInfo.JobErrorMessage != "" {
				jobInfo.JobErrorMessage = new(*jobInfo.JobErrorMessage + " | " + detailedExplanation)
			} else {
				jobInfo.JobErrorMessage = &detailedExplanation
			}
		}
	}

	jobInfo.JobFailed = new(jobDetails.Failed)

	completed, message, data := checkJobArtifacts(jobDetails.Artifacts)
	jobInfo.JobReturnCompleted = completed
	jobInfo.JobReturnMessage = message

	if data != nil {
		jobInfo.JobReturnData = sortExtraVars(*data)
	} else {
		jobInfo.JobReturnData = nil
	}

	if jobDetails.Artifacts != nil {
		jobInfo.JobArtifacts = sortExtraVarsFromMap(jobDetails.Artifacts)
	}
}

// getFailedJobEventsExplanation fetches and formats error events for a given job.
func getFailedJobEventsExplanation(ctx context.Context, awxClient *awx.AWX, jobID int) string {
	params := map[string]string{
		"event__in": "error,runner_on_async_failed,runner_on_failed,runner_on_error,runner_item_on_failed",
		"order_by":  "created", // Order by creation time to get chronological events
	}

	var events []awx.JobEvent
	err := retry(ctx, 3, 1*time.Second, 10*time.Second, func() error {
		var getErr error
		events, _, getErr = awxClient.JobService.GetJobEvents(jobID, params)
		return getErr
	})
	if err != nil {
		// The AWX client decodes event_data.res.cmd as a string, but AWX returns an
		// array for modules like ansible.builtin.command. Such a decode error must not
		// replace the actual job explanation with a generic JSON error text.
		if isPermanentAwxClientError(err) {
			logger.Warn("Cannot read job events because the AWX response does not match the client schema. Keeping the existing job explanation.",
				"jobId", jobID, "error", err)
			return ""
		}
		return fmt.Sprintf("Error fetching job events: %v", err)
	}

	if len(events) == 0 {
		return "No specific error events found."
	}

	var sb strings.Builder
	first := true

	for _, event := range events {
		if !first {
			sb.WriteString("\n")
		}
		first = false

		// Prioritize stdout for detailed error messages
		if event.Stdout != "" {
			cleanStdout := stripANSI(event.Stdout)
			cleanStdout = strings.ReplaceAll(cleanStdout, "\n", " ")
			sb.WriteString(fmt.Sprintf("[%s] Host: %s, Msg: %s", event.Event, event.HostName, cleanStdout))
		} else if event.EventDisplay != "" {
			cleanDisplay := stripANSI(event.EventDisplay)
			cleanDisplay = strings.ReplaceAll(cleanDisplay, "\n", " ")
			sb.WriteString(fmt.Sprintf("[%s] %s", event.Event, cleanDisplay))
		} else {
			sb.WriteString(fmt.Sprintf("[%s] (no details)", event.Event))
		}
	}
	return sb.String()
}
