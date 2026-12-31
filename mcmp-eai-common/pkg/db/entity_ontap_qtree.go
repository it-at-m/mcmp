package db

import "time"

// OntapQtree mirrors the table cmp.ontap_qtree.
type OntapQtree struct {
	ID                 int64      `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Version            int64      `gorm:"column:version;not null;default:0" json:"version"`
	CreatedAt          time.Time  `gorm:"column:created_at;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt          time.Time  `gorm:"column:updated_at;default:CURRENT_TIMESTAMP" json:"updated_at"`
	VolumeID           int64      `gorm:"column:volume_id;not null" json:"volume_id"`
	QtreeID            *int64     `gorm:"column:qtree_id" json:"qtree_id"`
	Name               *string    `gorm:"column:name;type:text" json:"name"`
	Path               *string    `gorm:"column:path;type:text" json:"path"`
	MountPathNFS       *string    `gorm:"column:mount_path_nfs;type:text" json:"mount_path_nfs"`
	SecurityStyle      *string    `gorm:"column:security_style;type:text" json:"security_style"`
	ExportPolicyID     *int64     `gorm:"column:export_policy_id" json:"export_policy_id"`
	QuotaIndex         *int64     `gorm:"column:quota_index" json:"quota_index"`
	QuotaType          *string    `gorm:"column:quota_type;type:text" json:"quota_type"`
	QuotaHardLimit     *int64     `gorm:"column:quota_hard_limit" json:"quota_hard_limit"`
	QuotaUsedBytes     *int64     `gorm:"column:quota_used_bytes" json:"quota_used_bytes"`
	QuotaUsedPercent   *int32     `gorm:"column:quota_used_percent" json:"quota_used_percent"`
	StorageCategory    *string    `gorm:"column:storage_category;size:50" json:"storage_category"`
	SnowName           *string    `gorm:"column:snow_name;type:text" json:"snow_name"`
	SnowSysID          *string    `gorm:"column:snow_sys_id;type:text;uniqueIndex" json:"snow_sys_id"`
	SnowSysClass       *string    `gorm:"column:snow_sys_class;type:text" json:"snow_sys_class"`
	SnowLastDiscovered *time.Time `gorm:"column:snow_last_discovered" json:"snow_last_discovered"`
}

func (OntapQtree) TableName() string {
	return "cmp.ontap_qtree"
}
