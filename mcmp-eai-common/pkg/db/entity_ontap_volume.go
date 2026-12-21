package db

import "time"

type OntapVolume struct {
	ID                          int64      `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Version                     int64      `gorm:"column:version;not null;default:0" json:"version"`
	CreatedAt                   time.Time  `gorm:"column:created_at;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt                   time.Time  `gorm:"column:updated_at;default:CURRENT_TIMESTAMP" json:"updated_at"`
	SvmID                       int64      `gorm:"column:svm_id;not null" json:"svm_id"`
	OntapClusterID              int64      `gorm:"column:ontap_cluster_id;not null" json:"ontap_cluster_id"`
	VolumeUUID                  string     `gorm:"column:volume_uuid;type:uuid;not null" json:"volume_uuid"`
	Name                        string     `gorm:"column:name;type:text;not null" json:"name"`
	Size                        *int64     `gorm:"column:size" json:"size"`
	State                       *string    `gorm:"column:state;type:text" json:"state"`
	Type                        *string    `gorm:"column:type;type:text" json:"type"`
	Style                       *string    `gorm:"column:style;type:text" json:"style"`
	SnapshotPolicy              *string    `gorm:"column:snapshot_policy;type:text" json:"snapshot_policy"`
	NasPath                     *string    `gorm:"column:nas_path;type:text" json:"nas_path"`
	MountPathNFS                *string    `gorm:"column:mount_path_nfs;type:text" json:"mount_path_nfs"`
	IsFlexClone                 *bool      `gorm:"column:is_flex_clone" json:"is_flex_clone"`
	IsSplitInitiated            *bool      `gorm:"column:is_split_initiated" json:"is_split_initiated"`
	SpaceAvailablePercent       *int32     `gorm:"column:space_available_percent" json:"space_available_percent"`
	SpaceAfsTotal               *int64     `gorm:"column:space_afs_total" json:"space_afs_total"`
	SpaceLogicalUsed            *int64     `gorm:"column:space_logical_used" json:"space_logical_used"`
	SpaceLogicalAvailable       *int64     `gorm:"column:space_logical_available" json:"space_logical_available"`
	SpaceLogicalUsedPercent     *int32     `gorm:"column:space_logical_used_percent" json:"space_logical_used_percent"`
	SpaceLogicalUsedByAfs       *int64     `gorm:"column:space_logical_used_by_afs" json:"space_logical_used_by_afs"`
	SpaceSnapshotReservePercent *int32     `gorm:"column:space_snapshot_reserve_percent" json:"space_snapshot_reserve_percent"`
	SpaceSnapshotReserveSize    *int64     `gorm:"column:space_snapshot_reserve_size" json:"space_snapshot_reserve_size"`
	SpaceSnapshotUsed           *int64     `gorm:"column:space_snapshot_used" json:"space_snapshot_used"`
	SnaplockAppendModeEnabled   *bool      `gorm:"column:snaplock_append_mode_enabled" json:"snaplock_append_mode_enabled"`
	SnaplockAutocommitPeriod    *string    `gorm:"column:snaplock_autocommit_period;type:text" json:"snaplock_autocommit_period"`
	SnaplockRetentionDefault    *string    `gorm:"column:snaplock_retention_default;type:text" json:"snaplock_retention_default"`
	SnaplockRetentionMinimum    *string    `gorm:"column:snaplock_retention_minimum;type:text" json:"snaplock_retention_minimum"`
	SnaplockRetentionMaximum    *string    `gorm:"column:snaplock_retention_maximum;type:text" json:"snaplock_retention_maximum"`
	ExportPolicyID              *int64     `gorm:"column:export_policy_id" json:"export_policy_id"`
	SnaplockType                *string    `gorm:"column:snaplock_type;type:text" json:"snaplock_type"`
	ParentVolumeID              *int64     `gorm:"column:parent_volume_id" json:"parent_volume_id"`
	ParentSnapshotID            *int64     `gorm:"column:parent_snapshot_id" json:"parent_snapshot_id"`
	ParentSvmID                 *int64     `gorm:"column:parent_svm_id" json:"parent_svm_id"`
	StorageCategory             *string    `gorm:"column:storage_category;size:50" json:"storage_category"`
	SnowName                    *string    `gorm:"column:snow_name;type:text" json:"snow_name"`
	SnowSysID                   *string    `gorm:"column:snow_sys_id;type:text;uniqueIndex" json:"snow_sys_id"`
	SnowSysClass                *string    `gorm:"column:snow_sys_class;type:text" json:"snow_sys_class"`
	SnowLastDiscovered          *time.Time `gorm:"column:snow_last_discovered" json:"snow_last_discovered"`
}

func (OntapVolume) TableName() string {
	return "cmp.ontap_volume"
}
