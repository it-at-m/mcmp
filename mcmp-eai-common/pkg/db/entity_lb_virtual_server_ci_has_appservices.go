package db

type LbVirtualServerCiHasAppservice struct {
	LbVirtualServerCiID int64 `gorm:"column:lb_virtual_server_ci_id;primaryKey;not null" json:"lb_virtual_server_ci_id"`
	AppserviceID        int64 `gorm:"column:appservice_id;primaryKey;not null" json:"appservice_id"`
}

func (LbVirtualServerCiHasAppservice) TableName() string {
	return "cmp.lb_virtual_server_ci_has_appservices"
}
