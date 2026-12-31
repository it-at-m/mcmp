package main

import (
	"testing"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
	"github.com/stretchr/testify/assert"
)

func int64Ptr(v int64) *int64 { return &v }

type workflowNodeSpec struct {
	nodeID     int64
	identifier string
	parentID   int64
	jobAwxID   *int64
	jobStatus  string
	success    []int
	failure    []int
	always     []int
}

func buildWorkflowNode(s workflowNodeSpec) db.AwxNode {
	return db.AwxNode{
		NodeID:         s.nodeID,
		NodeIdentifier: &s.identifier,
		ParentJobID:    s.parentID,
		JobAwxID:       s.jobAwxID,
		JobStatus:      &s.jobStatus,
		SuccessNodes:   s.success,
		FailureNodes:   s.failure,
		AlwaysNodes:    s.always,
	}
}

func TestBuildWorkflowNodePaths(t *testing.T) {
	parentID := int64(59651)

	nodes := []db.AwxNode{
		buildWorkflowNode(workflowNodeSpec{nodeID: 10509, identifier: "PRE", parentID: parentID, jobAwxID: int64Ptr(59652), jobStatus: "failed", failure: []int{10511}, always: []int{10508}}),
		buildWorkflowNode(workflowNodeSpec{nodeID: 10508, identifier: "MAIN", parentID: parentID, jobStatus: "successful", success: []int{10510}}),
		buildWorkflowNode(workflowNodeSpec{nodeID: 10510, identifier: "POST", parentID: parentID, jobStatus: "successful"}),
		buildWorkflowNode(workflowNodeSpec{nodeID: 10511, identifier: "Fehlerbehandlung", parentID: parentID, jobStatus: "successful", success: []int{10512}}),
		buildWorkflowNode(workflowNodeSpec{nodeID: 10512, identifier: "Nachgelagert 1", parentID: parentID, jobAwxID: int64Ptr(59653), jobStatus: "failed", success: []int{10513}}),
		buildWorkflowNode(workflowNodeSpec{nodeID: 10513, identifier: "Nachgelagert 2", parentID: parentID, jobStatus: "not executed"}),
	}

	paths := buildWorkflowNodePaths(nodes)

	byIdentifier := make(map[string]string, len(nodes))
	for i, node := range nodes {
		byIdentifier[*node.NodeIdentifier] = paths[i]
	}

	assert.Equal(t, "PRE", byIdentifier["PRE"])
	assert.Equal(t, "PRE\x00MAIN", byIdentifier["MAIN"])
	assert.Equal(t, "PRE\x00MAIN\x00POST", byIdentifier["POST"])
	assert.Equal(t, "PRE\x00Fehlerbehandlung", byIdentifier["Fehlerbehandlung"])
	assert.Equal(t, "PRE\x00Fehlerbehandlung\x00Nachgelagert 1", byIdentifier["Nachgelagert 1"])
	assert.Equal(t, "PRE\x00Fehlerbehandlung\x00Nachgelagert 1\x00Nachgelagert 2", byIdentifier["Nachgelagert 2"])
}

func TestBuildWorkflowNodePaths_DuplicateIdentifiers(t *testing.T) {
	parentID := int64(100)

	nodes := []db.AwxNode{
		buildWorkflowNode(workflowNodeSpec{nodeID: 1, identifier: "start-a", parentID: parentID, jobStatus: "successful", success: []int{3}}),
		buildWorkflowNode(workflowNodeSpec{nodeID: 2, identifier: "start-b", parentID: parentID, jobStatus: "successful", success: []int{4}}),
		buildWorkflowNode(workflowNodeSpec{nodeID: 3, identifier: "cleanup", parentID: parentID, jobStatus: "successful"}),
		buildWorkflowNode(workflowNodeSpec{nodeID: 4, identifier: "cleanup", parentID: parentID, jobStatus: "successful"}),
	}

	paths := buildWorkflowNodePaths(nodes)

	byNodeID := make(map[int64]string, len(nodes))
	for i, node := range nodes {
		byNodeID[node.NodeID] = paths[i]
	}

	assert.Equal(t, "start-a", byNodeID[1])
	assert.Equal(t, "start-b", byNodeID[2])
	assert.Equal(t, "start-a\x00cleanup", byNodeID[3])
	assert.Equal(t, "start-b\x00cleanup", byNodeID[4])
	assert.NotEqual(t, byNodeID[3], byNodeID[4])
}

func TestCopySkippedNodeData(t *testing.T) {
	target := buildWorkflowNode(workflowNodeSpec{nodeID: 10, identifier: "MAIN", parentID: 1, jobStatus: "successful"})

	jobName := "awx-tools/workflow_node"
	jobStatus := "successful"
	jobOrg := "IBS48"
	source := db.AwxNode{
		NodeID:      99,
		ParentJobID: 2,
		JobAwxID:    int64Ptr(59634),
		JobName:     &jobName,
		JobStatus:   &jobStatus,
		JobOrg:      &jobOrg,
	}

	copySkippedNodeData(&target, source)

	// Job execution fields are copied.
	assert.Equal(t, int64(59634), *target.JobAwxID)
	assert.Equal(t, "awx-tools/workflow_node", *target.JobName)
	assert.Equal(t, "successful", *target.JobStatus)
	assert.Equal(t, "IBS48", *target.JobOrg)

	// Run-specific fields are preserved.
	assert.Equal(t, int64(10), target.NodeID)
	assert.Equal(t, int64(1), target.ParentJobID)
	assert.Equal(t, "MAIN", *target.NodeIdentifier)
}

func TestApplyNodeHistory(t *testing.T) {
	currentRun := int64(59651)
	previousRun := int64(59631)

	// Current run after "Relaunch from failed": MAIN, POST and Fehlerbehandlung were
	// skipped (prior_run_succeeded), PRE and Nachgelagert 1 were executed again.
	currentNodes := []db.AwxNode{
		buildWorkflowNode(workflowNodeSpec{nodeID: 10509, identifier: "PRE", parentID: currentRun, jobAwxID: int64Ptr(59652), jobStatus: "failed", failure: []int{10511}, always: []int{10508}}),
		buildWorkflowNode(workflowNodeSpec{nodeID: 10508, identifier: "MAIN", parentID: currentRun, jobStatus: "successful", success: []int{10510}}),
		buildWorkflowNode(workflowNodeSpec{nodeID: 10510, identifier: "POST", parentID: currentRun, jobStatus: "successful"}),
		buildWorkflowNode(workflowNodeSpec{nodeID: 10511, identifier: "Fehlerbehandlung", parentID: currentRun, jobStatus: "successful", success: []int{10512}}),
		buildWorkflowNode(workflowNodeSpec{nodeID: 10512, identifier: "Nachgelagert 1", parentID: currentRun, jobAwxID: int64Ptr(59653), jobStatus: "failed", success: []int{10513}}),
		buildWorkflowNode(workflowNodeSpec{nodeID: 10513, identifier: "Nachgelagert 2", parentID: currentRun, jobStatus: "not executed"}),
	}

	// Previous run: MAIN, POST and Fehlerbehandlung succeeded and carry concrete jobs.
	previousNodes := []db.AwxNode{
		buildWorkflowNode(workflowNodeSpec{nodeID: 10503, identifier: "PRE", parentID: previousRun, jobAwxID: int64Ptr(59632), jobStatus: "failed", failure: []int{10505}, always: []int{10502}}),
		buildWorkflowNode(workflowNodeSpec{nodeID: 10502, identifier: "MAIN", parentID: previousRun, jobAwxID: int64Ptr(59634), jobStatus: "successful", success: []int{10504}}),
		buildWorkflowNode(workflowNodeSpec{nodeID: 10504, identifier: "POST", parentID: previousRun, jobAwxID: int64Ptr(59635), jobStatus: "successful"}),
		buildWorkflowNode(workflowNodeSpec{nodeID: 10505, identifier: "Fehlerbehandlung", parentID: previousRun, jobAwxID: int64Ptr(59633), jobStatus: "successful", success: []int{10506}}),
		buildWorkflowNode(workflowNodeSpec{nodeID: 10506, identifier: "Nachgelagert 1", parentID: previousRun, jobAwxID: int64Ptr(59636), jobStatus: "failed", success: []int{10507}}),
		buildWorkflowNode(workflowNodeSpec{nodeID: 10507, identifier: "Nachgelagert 2", parentID: previousRun, jobStatus: "not executed"}),
	}

	applyNodeHistory(currentNodes, [][]db.AwxNode{previousNodes})

	byIdentifier := make(map[string]db.AwxNode, len(currentNodes))
	for _, node := range currentNodes {
		byIdentifier[*node.NodeIdentifier] = node
	}

	// Skipped nodes are enriched from the previous run.
	assert.Equal(t, int64(59634), *byIdentifier["MAIN"].JobAwxID)
	assert.Equal(t, int64(59635), *byIdentifier["POST"].JobAwxID)
	assert.Equal(t, int64(59633), *byIdentifier["Fehlerbehandlung"].JobAwxID)

	// Nodes which were executed again keep their own job.
	assert.Equal(t, int64(59652), *byIdentifier["PRE"].JobAwxID)
	assert.Equal(t, int64(59653), *byIdentifier["Nachgelagert 1"].JobAwxID)

	// A node skipped because a predecessor failed stays "not executed".
	assert.Nil(t, byIdentifier["Nachgelagert 2"].JobAwxID)
	assert.Equal(t, "not executed", *byIdentifier["Nachgelagert 2"].JobStatus)
}

func TestApplyNodeHistory_NewestRunWins(t *testing.T) {
	// Run 1: "start" succeeded, "work" failed.
	run1 := []db.AwxNode{
		buildWorkflowNode(workflowNodeSpec{nodeID: 1, identifier: "start", parentID: 100, jobAwxID: int64Ptr(10), jobStatus: "successful", success: []int{2}}),
		buildWorkflowNode(workflowNodeSpec{nodeID: 2, identifier: "work", parentID: 100, jobAwxID: int64Ptr(11), jobStatus: "failed"}),
	}
	// Run 2 (relaunch): "start" skipped, "work" succeeded.
	run2 := []db.AwxNode{
		buildWorkflowNode(workflowNodeSpec{nodeID: 11, identifier: "start", parentID: 200, jobStatus: "successful", success: []int{12}}),
		buildWorkflowNode(workflowNodeSpec{nodeID: 12, identifier: "work", parentID: 200, jobAwxID: int64Ptr(21), jobStatus: "successful"}),
	}
	// Current run 3 (relaunch): both skipped.
	current := []db.AwxNode{
		buildWorkflowNode(workflowNodeSpec{nodeID: 21, identifier: "start", parentID: 300, jobStatus: "successful", success: []int{22}}),
		buildWorkflowNode(workflowNodeSpec{nodeID: 22, identifier: "work", parentID: 300, jobStatus: "successful"}),
	}

	applyNodeHistory(current, [][]db.AwxNode{run1, run2})

	byIdentifier := make(map[string]db.AwxNode, len(current))
	for _, node := range current {
		byIdentifier[*node.NodeIdentifier] = node
	}

	// "start" only ever executed in run 1.
	assert.Equal(t, int64(10), *byIdentifier["start"].JobAwxID)
	// "work" executed in both runs; the newest run wins.
	assert.Equal(t, int64(21), *byIdentifier["work"].JobAwxID)
}
