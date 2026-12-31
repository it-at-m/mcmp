package db

type LbVirtualServerHasAppservice struct {
	LbVirtualServerID int64 `gorm:"column:lb_virtual_server_id;primaryKey;not null" json:"lb_virtual_server_id"`
	AppserviceID      int64 `gorm:"column:appservice_id;primaryKey;not null" json:"appservice_id"`
}

func (LbVirtualServerHasAppservice) TableName() string {
	return "cmp.lb_virtual_server_has_appservices"
}
