package db

type KubernetesNamespaceHasAppservice struct {
	KubernetesNamespaceID int64 `gorm:"column:kubernetes_namespace_id;primaryKey;not null" json:"kubernetes_namespace_id"`
	AppserviceID          int64 `gorm:"column:appservice_id;primaryKey;not null" json:"appservice_id"`
}

func (KubernetesNamespaceHasAppservice) TableName() string {
	return "cmp.kubernetes_namespace_has_appservices"
}
