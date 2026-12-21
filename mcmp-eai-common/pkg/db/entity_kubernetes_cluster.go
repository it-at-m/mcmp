package db

import "time"

type KubernetesCluster struct {
	ID             int64            `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Version        int64            `gorm:"column:version;not null;default:0" json:"version"`
	CreatedAt      time.Time        `gorm:"column:created_at;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt      time.Time        `gorm:"column:updated_at;default:CURRENT_TIMESTAMP" json:"updated_at"`
	Name           *string          `gorm:"column:name;type:text" json:"name"`
	SysID          string           `gorm:"column:sys_id;type:text;not null;uniqueIndex" json:"sys_id"`
	SysClass       *string          `gorm:"column:sys_class;type:text" json:"sys_class"`
	LastDiscovered *time.Time       `gorm:"column:last_discovered" json:"last_discovered"`
	K8sUID         *string          `gorm:"column:k8s_uid;type:text;uniqueIndex" json:"k8s_uid"`
	Environment    *EnvironmentType `gorm:"column:environment" json:"environment"`
	WebConsoleURL  *string          `gorm:"column:web_console_url;type:text" json:"web_console_url"`

	Namespaces []KubernetesNamespace `gorm:"foreignKey:ClusterID" json:"kubernetes_namespaces,omitempty"`
}

func (KubernetesCluster) TableName() string {
	return "cmp.kubernetes_cluster"
}
