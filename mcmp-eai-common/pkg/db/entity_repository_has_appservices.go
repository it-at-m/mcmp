package db

type RepositoryHasAppservice struct {
	RepositoryID int64 `gorm:"column:repository_id;primaryKey;not null" json:"repository_id"`
	AppserviceID int64 `gorm:"column:appservice_id;primaryKey;not null" json:"appservice_id"`
}

func (RepositoryHasAppservice) TableName() string {
	return "cmp.repository_has_appservices"
}
