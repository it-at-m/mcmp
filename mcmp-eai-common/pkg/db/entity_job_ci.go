package db

import (
	"strings"
	"time"
)

// PendingSnowSysID marks a CI row which is registered before its ServiceNow CI is
// known. The SERVER quick discovery creates such a row before it starts, so the
// attempt counter and the error of the discovery are stored per CI. The unique key
// (job_id, snow_sys_id) guarantees at most one pending row per job.
const PendingSnowSysID = ""

type JobCi struct {
	ID        int64     `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Version   int64     `gorm:"column:version;not null;default:0" json:"version"`
	CreatedAt time.Time `gorm:"column:created_at;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at;default:CURRENT_TIMESTAMP" json:"updated_at"`

	JobID         int64         `gorm:"column:job_id;not null;uniqueIndex:uq_job_ci_job_sys_id,priority:1;constraint:fk_job_ci_job_id,OnDelete:CASCADE" json:"job_id"`
	TaggingAction TaggingAction `gorm:"column:tagging_action;not null" json:"tagging_action"`

	SnowName     *string `gorm:"column:snow_name;type:text" json:"snow_name"`
	SnowSysID    string  `gorm:"column:snow_sys_id;type:text;not null;uniqueIndex:uq_job_ci_job_sys_id,priority:2" json:"snow_sys_id"`
	SnowSysClass *string `gorm:"column:snow_sys_class;type:text" json:"snow_sys_class"`
	SnowLink     *string `gorm:"column:snow_link;type:text" json:"snow_link"`

	TaggingStatus   TaggingStatus `gorm:"column:tagging_status;not null;default:'new'" json:"tagging_status"`
	TaggingAttempts int           `gorm:"column:tagging_attempts;not null;default:0" json:"tagging_attempts"`
	TaggingError    *string       `gorm:"column:tagging_error;type:text" json:"tagging_error"`
	TaggedAt        *time.Time    `gorm:"column:tagged_at" json:"tagged_at"`

	DiscoveryStatus   DiscoveryStatus `gorm:"column:discovery_status;not null;default:'new'" json:"discovery_status"`
	DiscoveryAttempts int             `gorm:"column:discovery_attempts;not null;default:0" json:"discovery_attempts"`
	DiscoveryError    *string         `gorm:"column:discovery_error;type:text" json:"discovery_error"`
	DiscoveredAt      *time.Time      `gorm:"column:discovered_at" json:"discovered_at"`

	AppserviceNumber *string `gorm:"column:appservice_number;type:text" json:"appservice_number"`

	Job *Job `gorm:"foreignKey:JobID" json:"job,omitempty"`
}

func (JobCi) TableName() string {
	return "cmp.job_ci"
}

// IsPending reports whether the CI has not been discovered yet (no sys_id).
func (j *JobCi) IsPending() bool {
	return j == nil || strings.TrimSpace(j.SnowSysID) == PendingSnowSysID
}
