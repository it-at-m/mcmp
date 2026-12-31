package main

// awxOwnerSource describes how the team an AWX incident is assigned to was determined.
type awxOwnerSource int

const (
	// awxOwnerSourceWorkflow means that no failed workflow node could be evaluated, so
	// the owner of the AWX workflow (its AWX organisation) is responsible. This is the
	// case for launch errors and for workflows without a failed node carrying an owner.
	awxOwnerSourceWorkflow awxOwnerSource = iota
	// awxOwnerSourceRootCause means that the owner of the root-cause node is responsible.
	awxOwnerSourceRootCause
	// awxOwnerSourceFailedNode means that AWX did not determine a root cause, so the
	// owner of the first failed node is responsible.
	awxOwnerSourceFailedNode
)

// sourceLabel returns the German label which describes whose owner the assignment is
// based on, for example "Eigentümer des ursächlichen Nodes".
func (s awxOwnerSource) sourceLabel() string {
	switch s {
	case awxOwnerSourceRootCause:
		return "Eigentümer des ursächlichen Nodes"
	case awxOwnerSourceFailedNode:
		return "Eigentümer des ersten fehlgeschlagenen Nodes"
	default:
		return "Eigentümer des Workflows"
	}
}
