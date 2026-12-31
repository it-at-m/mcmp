package db

import "time"

// LbVirtualServer mirrors the table cmp.lb_virtual_server.
// Addresses/Domains sind jsonb-Spalten und werden als Roh-JSON gehalten.
type LbVirtualServer struct {
	ID          int64     `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Version     int64     `gorm:"column:version;not null;default:0" json:"version"`
	CreatedAt   time.Time `gorm:"column:created_at;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at;default:CURRENT_TIMESTAMP" json:"updated_at"`
	Name        string    `gorm:"column:name;size:512;not null;uniqueIndex" json:"name"`
	Listen      string    `gorm:"column:listen;size:32;not null" json:"listen"`
	Forward     string    `gorm:"column:forward;size:32;not null" json:"forward"`
	Port        int       `gorm:"column:port;not null" json:"port"`
	Persistence string    `gorm:"column:persistence;size:64;not null" json:"persistence"`
	WafEnabled  bool      `gorm:"column:waf_enabled;not null;default:false" json:"waf_enabled"`
	WafStatus   *string   `gorm:"column:waf_status;size:32" json:"waf_status"`
	Redirect80  bool      `gorm:"column:redirect80;not null;default:false" json:"redirect80"`
	Addresses   *string   `gorm:"column:addresses;type:jsonb" json:"addresses"`
	Domains     *string   `gorm:"column:domains;type:jsonb" json:"domains"`

	CIs []LbVirtualServerCi `gorm:"foreignKey:LbVirtualServerID" json:"lb_virtual_server_cis,omitempty"`
}

func (LbVirtualServer) TableName() string {
	return "cmp.lb_virtual_server"
}
