package db

import "time"

type StoragegridBucket struct {
	ID                   int64     `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Version              int64     `gorm:"column:version;not null;default:0" json:"version"`
	CreatedAt            time.Time `gorm:"column:created_at;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt            time.Time `gorm:"column:updated_at;default:CURRENT_TIMESTAMP" json:"updated_at"`
	StoragegridAccountID int64     `gorm:"column:storagegrid_account_id;not null" json:"storagegrid_account_id"`
	Name                 string    `gorm:"column:name;type:text;not null" json:"name"`
	ObjectCount          *int64    `gorm:"column:object_count" json:"object_count"`
	DataBytes            *int64    `gorm:"column:data_bytes" json:"data_bytes"`
	QuotaObjectBytes     *int64    `gorm:"column:quota_object_bytes" json:"quota_object_bytes"`
	Region               *string   `gorm:"column:region;type:text" json:"region"`
	StorageCategory      *string   `gorm:"column:storage_category;size:50" json:"storage_category"`
	SnowName             *string   `gorm:"column:snow_name;type:text" json:"snow_name"`
	SnowSysID            *string   `gorm:"column:snow_sys_id;type:text;uniqueIndex" json:"snow_sys_id"`
	SnowSysClass         *string   `gorm:"column:snow_sys_class;type:text" json:"snow_sys_class"`
}

func (StoragegridBucket) TableName() string {
	return "cmp.storagegrid_buckets"
}
