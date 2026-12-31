package main

import (
	"testing"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
	"github.com/stretchr/testify/assert"
)

// stringPointer returns a pointer to value and is used to build nullable db fields.
func stringPointer(value string) *string {
	return &value
}

func TestResolveIncidentAssignmentGroup(t *testing.T) {
	const defaultOwnerTeam = "000000000000000000000000000000ff"

	departments := map[string]string{
		"IT":    "00000000000000000000000000000001",
		"MITSP": "  00000000000000000000000000000002  ",
		"LEER":  "   ",
		"hr3":   "003",
	}

	tests := []struct {
		name      string
		ownerTeam string
		expected  string
	}{
		{
			name:      "bekanntes Team wird aufgeloest",
			ownerTeam: "IT",
			expected:  "00000000000000000000000000000001",
		},
		{
			name:      "Teamname wird getrimmt",
			ownerTeam: "  IT  ",
			expected:  "00000000000000000000000000000001",
		},
		{
			name:      "sys_id aus der Config wird getrimmt",
			ownerTeam: "MITSP",
			expected:  "00000000000000000000000000000002",
		},
		{
			name:      "unbekanntes Team faellt auf den Default zurueck",
			ownerTeam: "Vertrieb",
			expected:  defaultOwnerTeam,
		},
		{
			name:      "leerer Teamname faellt auf den Default zurueck",
			ownerTeam: "",
			expected:  defaultOwnerTeam,
		},
		{
			name:      "Teamname aus Leerzeichen faellt auf den Default zurueck",
			ownerTeam: "   ",
			expected:  defaultOwnerTeam,
		},
		{
			name:      "Eintrag ohne sys_id faellt auf den Default zurueck",
			ownerTeam: "LEER",
			expected:  defaultOwnerTeam,
		},
		{
			// Viper normalises all configuration keys to lower case, so the map
			// contains "ibs48" while the owner team is "IBS48".
			name:      "gross geschriebener Teamname findet klein geschriebenen Key",
			ownerTeam: "HR3",
			expected:  "003",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, resolveIncidentAssignmentGroup(departments, tt.ownerTeam, defaultOwnerTeam))
		})
	}
}

func TestResolveIncidentAssignmentGroupWithoutDepartments(t *testing.T) {
	const defaultOwnerTeam = "000000000000000000000000000000ff"

	assert.Equal(t, defaultOwnerTeam, resolveIncidentAssignmentGroup(nil, "IT", defaultOwnerTeam))
}

func TestResolveIncidentAssignmentGroupWithoutAnyConfiguration(t *testing.T) {
	assert.Empty(t, resolveIncidentAssignmentGroup(nil, "IT", ""))
}

func TestWorkflowOwnerTeam(t *testing.T) {
	tests := []struct {
		name     string
		job      *db.Job
		awxJob   *db.AwxJob
		expected string
	}{
		{
			name:     "Workflow mit AWX-Organisation",
			job:      &db.Job{AwxTemplateType: db.AwxTemplateTypeWorkflow},
			awxJob:   &db.AwxJob{AwxJobOrg: stringPointer(" IT ")},
			expected: "IT",
		},
		{
			name:     "Workflow ohne AWX-Organisation",
			job:      &db.Job{AwxTemplateType: db.AwxTemplateTypeWorkflow},
			awxJob:   &db.AwxJob{},
			expected: "",
		},
		{
			name:     "Template-Job hat kein Owner-Team",
			job:      &db.Job{AwxTemplateType: db.AwxTemplateTypeTemplate},
			awxJob:   &db.AwxJob{AwxJobOrg: stringPointer("IT")},
			expected: "",
		},
		{
			name:     "fehlender AWX-Job",
			job:      &db.Job{AwxTemplateType: db.AwxTemplateTypeWorkflow},
			awxJob:   nil,
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, workflowOwnerTeam(tt.job, tt.awxJob))
		})
	}
}
