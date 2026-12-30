package db

// ConfigAwx represents a row of cmp.config_awx.
// The password is stored encrypted (pgp_sym_encrypt) in api_password_encrypted;
// ApiPassword only holds the decrypted value and is therefore never persisted
// through GORM (gorm:"-").
type ConfigAwx struct {
	ID             int64   `gorm:"primaryKey;autoIncrement" json:"id"`
	ApiDescription *string `gorm:"size:100" json:"api_description"`
	ApiUsername    string  `gorm:"size:100;not null" json:"api_username"`
	ApiPassword    string  `gorm:"-" json:"api_password"`
	ApiEndpoint    string  `gorm:"size:500;not null;uniqueIndex:unique_config_awx_api_endpoint" json:"api_endpoint"`
	Enabled        bool    `gorm:"not null;default:false" json:"enabled"`

	// MaxJobsPerMinute limits the number of AWX jobs started per minute
	// (DB check constraint: 1..1000).
	MaxJobsPerMinute int `gorm:"not null;default:20" json:"max_jobs_per_minute"`

	// CapacityGreedinessPct defines how much of the reported capacity is used
	// (DB check constraint: 1..100).
	CapacityGreedinessPct int `gorm:"not null;default:80" json:"capacity_greediness_pct"`

	// SyntheticPerJobCapacity is the assumed capacity per job if AWX reports none
	// (DB check constraint: 1..100).
	SyntheticPerJobCapacity int `gorm:"not null;default:10" json:"synthetic_per_job_capacity"`

	// McmpAwxOrganizationID is the AWX organisation owning the templates and labels.
	// It is optional (NULL in the database) and replaces the former global config
	// value GENERAL.AwxOrganizationID.
	McmpAwxOrganizationID *int `gorm:"column:mcmp_awx_organization_id" json:"mcmp_awx_organization_id"`

	// SelfTestTemplateID references the template used for self-tests (a job template
	// or a workflow template, depending on SelfTestTemplateType). It is optional
	// (NULL in the database).
	SelfTestTemplateID *int `gorm:"column:self_test_template_id" json:"self_test_template_id"`

	// SelfTestTemplateType defines whether the self-test template is a job template
	// or a workflow template (DB enum awx_template_type, default 'template').
	SelfTestTemplateType AwxTemplateType `gorm:"column:self_test_template_type;type:awx_template_type;not null;default:'template'" json:"self_test_template_type"`

	// SelfTestEnabled enables the self-test for this AWX instance.
	SelfTestEnabled bool `gorm:"column:self_test_enabled;not null;default:false" json:"self_test_enabled"`
}

func (ConfigAwx) TableName() string {
	return "cmp.config_awx"
}
