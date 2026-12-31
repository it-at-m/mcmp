package main

import (
	"errors"
	"testing"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func init() {
	var err error
	logger, err = logging.SetupGlobalLogger(logging.LogConfig{
		Level:  "DEBUG",
		Output: "console",
		Format: "plain",
	})
	if err != nil {
		panic(err)
	}
}

// MockJobUpdater is a mock for the JobUpdater interface
type MockJobUpdater struct {
	mock.Mock
}

func (m *MockJobUpdater) UpdateJob(job *db.Job) error {
	args := m.Called(job)
	return args.Error(0)
}

func (m *MockJobUpdater) SaveAwxJob(awxJob *db.AwxJob) error {
	args := m.Called(awxJob)
	return args.Error(0)
}

func (m *MockJobUpdater) UpdateAwxJob(awxJob *db.AwxJob) error {
	args := m.Called(awxJob)
	return args.Error(0)
}

func (m *MockJobUpdater) SaveAwxNode(node *db.AwxNode) error {
	args := m.Called(node)
	return args.Error(0)
}

func TestProcessAwxJobStatusTemplate(t *testing.T) {
	// Helper functions for pointers
	strPtr := func(s string) *string { return &s }
	boolPtr := func(b bool) *bool { return &b }

	tests := []struct {
		name             string
		job              *db.Job
		awxJob           *db.AwxJob
		updateErr        error
		expectedStatus   db.JobStatus
		expectedAwx      db.AwxStatus
		expectedAwxError string
		wantErr          bool
	}{
		{
			name: "Success - Status 'successful' without artifacts",
			job:  &db.Job{ID: 1},
			awxJob: &db.AwxJob{
				AwxJobStatus:          db.AwxStatusSuccessful,
				AwxJobReturnCompleted: nil,
			},
			expectedStatus: db.JobStatusAwxCompleted,
			expectedAwx:    db.AwxStatusSuccessful,
			wantErr:        false,
		},
		{
			name: "Failed - Status 'canceled' without artifacts",
			job:  &db.Job{ID: 2},
			awxJob: &db.AwxJob{
				AwxJobStatus:          db.AwxStatusCanceled,
				AwxJobReturnCompleted: nil,
			},
			expectedStatus:   db.JobStatusAwxCompleted,
			expectedAwx:      db.AwxStatusCanceled,
			expectedAwxError: "AWX-Status: canceled",
			wantErr:          false,
		},
		{
			name: "Failed - Status 'error' without artifacts",
			job:  &db.Job{ID: 3},
			awxJob: &db.AwxJob{
				AwxJobStatus:          db.AwxStatusError,
				AwxJobReturnCompleted: nil,
			},
			expectedStatus:   db.JobStatusAwxCompleted,
			expectedAwx:      db.AwxStatusError,
			expectedAwxError: "AWX-Status: error",
			wantErr:          false,
		},
		{
			name: "Failed - Status 'failed' without artifacts",
			job:  &db.Job{ID: 4},
			awxJob: &db.AwxJob{
				AwxJobStatus:          db.AwxStatusFailed,
				AwxJobReturnCompleted: nil,
			},
			expectedStatus:   db.JobStatusAwxCompleted,
			expectedAwx:      db.AwxStatusFailed,
			expectedAwxError: "AWX-Status: failed",
			wantErr:          false,
		},
		{
			name: "Success - Artifacts (completed=true)",
			job:  &db.Job{ID: 5},
			awxJob: &db.AwxJob{
				AwxJobReturnCompleted: boolPtr(true),
			},
			expectedStatus: db.JobStatusAwxCompleted,
			expectedAwx:    db.AwxStatusSuccessful,
			wantErr:        false,
		},
		{
			name: "Failed - Artifacts (completed=false) with message",
			job:  &db.Job{ID: 6},
			awxJob: &db.AwxJob{
				AwxJobReturnCompleted: boolPtr(false),
				AwxJobReturnMessage:   strPtr("Ansible task 'Setup' failed"),
			},
			expectedStatus:   db.JobStatusAwxCompleted,
			expectedAwx:      db.AwxStatusLogicalFailed,
			expectedAwxError: "Ansible task 'Setup' failed",
			wantErr:          false,
		},
		{
			name: "Failed - Artifacts (completed=false) without message (fallback)",
			job:  &db.Job{ID: 7},
			awxJob: &db.AwxJob{
				AwxJobReturnCompleted: boolPtr(false),
				AwxJobReturnMessage:   nil,
			},
			expectedStatus:   db.JobStatusAwxCompleted,
			expectedAwx:      db.AwxStatusLogicalFailed,
			expectedAwxError: "AWX job completed but reported logical failure",
			wantErr:          false,
		},
		{
			name: "Failed - Artifacts (completed=false) empty string message (fallback)",
			job:  &db.Job{ID: 8},
			awxJob: &db.AwxJob{
				AwxJobReturnCompleted: boolPtr(false),
				AwxJobReturnMessage:   strPtr(""),
			},
			expectedStatus:   db.JobStatusAwxCompleted,
			expectedAwx:      db.AwxStatusLogicalFailed,
			expectedAwxError: "AWX job completed but reported logical failure",
			wantErr:          false,
		},
		{
			name: "Error - Database update fails",
			job:  &db.Job{ID: 9},
			awxJob: &db.AwxJob{
				AwxJobStatus: db.AwxStatusSuccessful,
			},
			updateErr: errors.New("database connection lost"),
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockClient := new(MockJobUpdater)

			if tt.updateErr != nil {
				mockClient.On("UpdateAwxJob", mock.AnythingOfType("*db.AwxJob")).Return(tt.updateErr)
			} else {
				mockClient.On("UpdateAwxJob", mock.AnythingOfType("*db.AwxJob")).Return(nil)
				mockClient.On("UpdateJob", mock.AnythingOfType("*db.Job")).Return(nil)
			}

			err := processAwxJobStatusTemplate(mockClient, tt.job, tt.awxJob)

			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expectedStatus, tt.job.Status)
				assert.Equal(t, tt.expectedAwx, tt.job.AwxStatus)

				if tt.expectedAwxError != "" {
					assert.NotNil(t, tt.awxJob.AwxError)
					assert.Equal(t, tt.expectedAwxError, *tt.awxJob.AwxError)
				}
			}
			mockClient.AssertExpectations(t)
		})
	}
}

// TestGetCISysIDs verifies that all CI sys_ids attached to a job – including the
// subordinate CIs of a load balancer virtual server – are collected for the
// ServiceNow change request.
func TestGetCISysIDs(t *testing.T) {
	strPtr := func(value string) *string { return &value }

	tests := []struct {
		name     string
		job      *db.Job
		expected []string
	}{
		{
			name:     "Job ohne CIs liefert eine leere Liste",
			job:      &db.Job{},
			expected: []string{},
		},
		{
			name: "Server-CIs werden uebernommen",
			job: &db.Job{
				Server: &db.Server{
					SnowInstanceSysID: strPtr("vmware-instance-sys-id"),
					SnowServerSysID:   strPtr("server-sys-id"),
				},
			},
			expected: []string{"vmware-instance-sys-id", "server-sys-id"},
		},
		{
			name: "Leere und nur aus Leerzeichen bestehende sys_ids werden ignoriert",
			job: &db.Job{
				Server: &db.Server{
					SnowInstanceSysID: strPtr(""),
					SnowServerSysID:   strPtr("   "),
				},
				OntapVolume: &db.OntapVolume{},
				Repository:  &db.Repository{},
			},
			expected: []string{},
		},
		{
			name: "Alle untergeordneten CIs des virtuellen Servers werden uebernommen",
			job: &db.Job{
				LbVirtualServer: &db.LbVirtualServer{
					ID:   42,
					Name: "vs-example",
					CIs: []db.LbVirtualServerCi{
						{SnowSysID: "lb-ci-1", SnowName: "vs-example-443", SnowSysClass: "cmdb_ci_lb_service"},
						{SnowSysID: "lb-ci-2", SnowName: "vs-example-80", SnowSysClass: "cmdb_ci_lb_service"},
						{SnowSysID: "   ", SnowName: "ci-ohne-sys-id", SnowSysClass: "cmdb_ci_lb_service"},
					},
				},
			},
			expected: []string{"lb-ci-1", "lb-ci-2"},
		},
		{
			name: "Virtueller Server ohne CIs liefert nichts",
			job: &db.Job{
				LbVirtualServer: &db.LbVirtualServer{ID: 7, Name: "vs-leer"},
			},
			expected: []string{},
		},
		{
			name: "Storage-, Kubernetes- und Repository-CIs werden uebernommen",
			job: &db.Job{
				OntapVolume:         &db.OntapVolume{SnowSysID: strPtr("ontap-volume-sys-id")},
				OntapQtree:          &db.OntapQtree{SnowSysID: strPtr("ontap-qtree-sys-id")},
				StoragegridBucket:   &db.StoragegridBucket{SnowSysID: strPtr("storagegrid-bucket-sys-id")},
				KubernetesNamespace: &db.KubernetesNamespace{SysID: "kubernetes-namespace-sys-id"},
				Repository:          &db.Repository{SnowSysID: strPtr("repository-sys-id")},
				KubernetesCluster:   &db.KubernetesCluster{SysID: "kubernetes-cluster-sys-id"},
			},
			expected: []string{
				"ontap-volume-sys-id",
				"ontap-qtree-sys-id",
				"storagegrid-bucket-sys-id",
				"kubernetes-namespace-sys-id",
				"repository-sys-id",
				"kubernetes-cluster-sys-id",
			},
		},
		{
			name: "Objekte ohne Snow-SysID tragen nichts bei",
			job: &db.Job{
				OntapVolume:         &db.OntapVolume{},
				OntapQtree:          &db.OntapQtree{SnowSysID: strPtr(" ")},
				StoragegridBucket:   &db.StoragegridBucket{},
				KubernetesNamespace: &db.KubernetesNamespace{},
				Repository:          &db.Repository{},
				KubernetesCluster:   &db.KubernetesCluster{},
			},
			expected: []string{},
		},
		{
			name: "Identische sys_ids werden nur einmal zurueckgegeben",
			job: &db.Job{
				Server: &db.Server{
					SnowInstanceSysID: strPtr("duplicate-sys-id"),
					SnowServerSysID:   strPtr("duplicate-sys-id"),
				},
				Repository:        &db.Repository{SnowSysID: strPtr("duplicate-sys-id")},
				KubernetesCluster: &db.KubernetesCluster{SysID: "duplicate-sys-id"},
				LbVirtualServer: &db.LbVirtualServer{
					CIs: []db.LbVirtualServerCi{{SnowSysID: "duplicate-sys-id"}},
				},
			},
			expected: []string{"duplicate-sys-id"},
		},
		{
			name: "Kombination aller Quellen",
			job: &db.Job{
				Server: &db.Server{
					SnowInstanceSysID: strPtr("vmware-instance-sys-id"),
					SnowServerSysID:   strPtr("server-sys-id"),
				},
				LbVirtualServer: &db.LbVirtualServer{
					CIs: []db.LbVirtualServerCi{
						{SnowSysID: "lb-ci-1"},
						{SnowSysID: "lb-ci-2"},
					},
				},
				OntapVolume:       &db.OntapVolume{SnowSysID: strPtr("ontap-volume-sys-id")},
				Repository:        &db.Repository{SnowSysID: strPtr("repository-sys-id")},
				KubernetesCluster: &db.KubernetesCluster{SysID: "kubernetes-cluster-sys-id"},
			},
			expected: []string{
				"vmware-instance-sys-id",
				"server-sys-id",
				"lb-ci-1",
				"lb-ci-2",
				"ontap-volume-sys-id",
				"repository-sys-id",
				"kubernetes-cluster-sys-id",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, getCISysIDs(tt.job))
		})
	}
}
