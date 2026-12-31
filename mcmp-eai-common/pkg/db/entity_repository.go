package db

import "time"

type Repository struct {
	ID                 int64      `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Version            int64      `gorm:"column:version;not null;default:0" json:"version"`
	CreatedAt          time.Time  `gorm:"column:created_at;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt          time.Time  `gorm:"column:updated_at;default:CURRENT_TIMESTAMP" json:"updated_at"`
	Name               string     `gorm:"column:name;type:text;not null;uniqueIndex:uq_repository_name" json:"name"`
	SnowName           *string    `gorm:"column:snow_name;type:text" json:"snow_name"`
	SnowSysID          *string    `gorm:"column:snow_sys_id;type:text" json:"snow_sys_id"`
	SnowSysClass       *string    `gorm:"column:snow_sys_class;type:text" json:"snow_sys_class"`
	SnowLastDiscovered *time.Time `gorm:"column:snow_last_discovered" json:"snow_last_discovered"`
	RepositoryURL      *string    `gorm:"column:repository_url;type:text" json:"repository_url"`
	LockStatus         string     `gorm:"column:lock_status;type:text;not null;default:'LOCKED'" json:"lock_status"`
}

func (Repository) TableName() string {
	return "cmp.repository"
}
