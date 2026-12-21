package main

import (
	"testing"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
	"github.com/stretchr/testify/assert"
)

// awxTestNode builds a workflow node with the given owner and root-cause flag.
func awxTestNode(nodeID int64, org string, rootCause bool) db.AwxNode {
	node := db.AwxNode{
		NodeID:         nodeID,
		JobIsRootCause: rootCause,
	}
	if org != "" {
		node.JobOrg = new(org)
	}
	return node
}

func TestResolveAwxIncidentOwner_RootCauseWins(t *testing.T) {
	job := &db.Job{AwxTemplateType: db.AwxTemplateTypeWorkflow}
	nodes := []db.AwxNode{
		awxTestNode(1, "Team B", false),
		awxTestNode(2, "Team A", true),
		awxTestNode(3, "Team B", false),
	}

	owner := resolveAwxIncidentOwner(job, &db.AwxJob{}, nodes, "Workflow Team")

	assert.Equal(t, "Team A", owner.team)
	assert.Equal(t, awxOwnerSourceRootCause, owner.source)
	assert.Equal(t, "Workflow Team", owner.workflowOwner)
	assert.Equal(t, []string{"Team B"}, owner.otherTeams)
	assert.Equal(t, 3, owner.failedNodeCount)
}

func TestResolveAwxIncidentOwner_FirstFailedNodeFallback(t *testing.T) {
	job := &db.Job{AwxTemplateType: db.AwxTemplateTypeWorkflow}
	nodes := []db.AwxNode{
		awxTestNode(1, "", false),
		awxTestNode(2, "Team B", false),
		awxTestNode(3, "Team A", false),
	}

	owner := resolveAwxIncidentOwner(job, &db.AwxJob{}, nodes, "Workflow Team")

	assert.Equal(t, "Team B", owner.team)
	assert.Equal(t, awxOwnerSourceFailedNode, owner.source)
	assert.Equal(t, []string{"Team A"}, owner.otherTeams)
}

func TestResolveAwxIncidentOwner_WorkflowOwnerFallback(t *testing.T) {
	job := &db.Job{AwxTemplateType: db.AwxTemplateTypeWorkflow}

	owner := resolveAwxIncidentOwner(job, &db.AwxJob{}, nil, "Workflow Team")

	assert.Equal(t, "Workflow Team", owner.team)
	assert.Equal(t, awxOwnerSourceWorkflow, owner.source)
	assert.Empty(t, owner.otherTeams)
	assert.Equal(t, 0, owner.failedNodeCount)
}

func TestResolveAwxIncidentOwner_TemplateUsesAwxOrganisation(t *testing.T) {
	job := &db.Job{AwxTemplateType: db.AwxTemplateTypeTemplate}
	awxJob := &db.AwxJob{AwxJobOrg: new("Template Org")}

	owner := resolveAwxIncidentOwner(job, awxJob, nil, "")

	assert.Equal(t, "Template Org", owner.team)
	assert.Empty(t, owner.workflowOwner)
}

func TestResolveAwxIncidentOwner_ExplicitTeamKeptForTemplate(t *testing.T) {
	job := &db.Job{AwxTemplateType: db.AwxTemplateTypeTemplate}
	awxJob := &db.AwxJob{AwxJobOrg: new("Template Org")}

	owner := resolveAwxIncidentOwner(job, awxJob, nil, "Explicit Team")

	assert.Equal(t, "Explicit Team", owner.team)
}
