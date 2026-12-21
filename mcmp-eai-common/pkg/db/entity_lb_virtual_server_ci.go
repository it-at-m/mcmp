package db

import "time"

// LbVirtualServerCi mirrors the table cmp.lb_virtual_server_ci.
type LbVirtualServerCi struct {
	ID                 int64      `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Version            int64      `gorm:"column:version;not null;default:0" json:"version"`
	CreatedAt          time.Time  `gorm:"column:created_at;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt          time.Time  `gorm:"column:updated_at;default:CURRENT_TIMESTAMP" json:"updated_at"`
	LbVirtualServerID  int64      `gorm:"column:lb_virtual_server_id;not null;constraint:fk_lb_virtual_server_ci,OnDelete:CASCADE" json:"lb_virtual_server_id"`
	SnowName           string     `gorm:"column:snow_name;type:text;not null" json:"snow_name"`
	SnowSysID          string     `gorm:"column:snow_sys_id;type:text;not null;uniqueIndex" json:"snow_sys_id"`
	SnowSysClass       string     `gorm:"column:snow_sys_class;type:text;not null" json:"snow_sys_class"`
	SnowLastDiscovered *time.Time `gorm:"column:snow_last_discovered" json:"snow_last_discovered"`

	LbVirtualServer *LbVirtualServer `gorm:"foreignKey:LbVirtualServerID" json:"lb_virtual_server,omitempty"`
}

func (LbVirtualServerCi) TableName() string {
	return "cmp.lb_virtual_server_ci"
}
