package main

// awxIncidentOwner bundles the team a ServiceNow incident is assigned to together with
// the information where that team originates from.
//
// A workflow can fail at several nodes which may belong to different teams. The incident
// is assigned to the team of the root-cause node, but all failed nodes still have to be
// repaired - the owners of the other failed nodes are therefore kept in otherTeams.
type awxIncidentOwner struct {
	// team is the team name used for the DEPARTMENTS lookup. It may be empty when
	// neither a failed node nor the AWX template provides an owner.
	team string
	// source describes how team was determined.
	source awxOwnerSource
	// workflowOwner is the AWX organisation of the workflow job. It is only set for
	// workflow jobs and keeps the workflow owner visible when the incident is assigned
	// to the owner of a failed node.
	workflowOwner string
	// otherTeams contains the owners of failed nodes which differ from team,
	// deduplicated and sorted alphabetically.
	otherTeams []string
	// failedNodeCount is the number of failed nodes the resolution was based on.
	failedNodeCount int
}

// assignedNodeLabel returns the German phrase for the node the assignment is based on,
// used in running incident text.
func (o awxIncidentOwner) assignedNodeLabel() string {
	switch o.source {
	case awxOwnerSourceRootCause:
		return "ursächlichen Node"
	case awxOwnerSourceFailedNode:
		return "ersten fehlgeschlagenen Node"
	default:
		return "Workflow"
	}
}
