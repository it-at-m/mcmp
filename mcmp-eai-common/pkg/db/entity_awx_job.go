package db

import "time"

type AwxJob struct {
	ID                    int64      `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Version               int64      `gorm:"column:version;default:0" json:"version"`
	CreatedAt             time.Time  `gorm:"column:created_at;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt             time.Time  `gorm:"column:updated_at;default:CURRENT_TIMESTAMP" json:"updated_at"`
	JobID                 int64      `gorm:"column:job_id;not null;constraint:fk_awx_job_job_id,OnDelete:CASCADE" json:"job_id"`
	AwxJobID              *int64     `gorm:"column:awx_job_id" json:"awx_job_id"`
	AwxJobLink            *string    `gorm:"column:awx_job_link;type:text" json:"awx_job_link"`
	AwxJobName            *string    `gorm:"column:awx_job_name" json:"awx_job_name"`
	AwxJobStatus          AwxStatus  `gorm:"column:awx_job_status;not null;default:'new'" json:"awx_job_status"`
	AwxJobFailed          *bool      `gorm:"column:awx_job_failed" json:"awx_job_failed"`
	AwxJobReturnCompleted *bool      `gorm:"column:awx_job_return_completed" json:"awx_job_return_completed"`
	AwxJobReturnMessage   *string    `gorm:"column:awx_job_return_message" json:"awx_job_return_message"`
	AwxJobReturnData      *string    `gorm:"column:awx_job_return_data" json:"awx_job_return_data"`
	AwxJobOrg             *string    `gorm:"column:awx_job_org" json:"awx_job_org"`
	AwxJobErrorMessage    *string    `gorm:"column:awx_job_error_message" json:"awx_job_error_message"`
	AwxJobArtifacts       *string    `gorm:"column:awx_job_artifacts;type:text" json:"awx_job_artifacts"`
	AwxArtifacts          *string    `gorm:"column:awx_artifacts;type:text" json:"awx_artifacts"`
	AwxTemplateName       *string    `gorm:"column:awx_template_name" json:"awx_template_name"`
	AwxTemplateLink       *string    `gorm:"column:awx_template_link" json:"awx_template_link"`
	AwxStartDate          *time.Time `gorm:"column:awx_start_date" json:"awx_start_date"`
	AwxEndDate            *time.Time `gorm:"column:awx_end_date" json:"awx_end_date"`
	AwxDuration           *string    `gorm:"column:awx_duration;->;type:interval" json:"awx_duration"`
	AwxError              *string    `gorm:"column:awx_error;type:text" json:"awx_error"`
}

func (AwxJob) TableName() string {
	return "cmp.awx_job"
}
