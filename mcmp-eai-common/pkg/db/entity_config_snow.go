package db

// ConfigSnow represents a row of cmp.config_snow.
// The client secret is stored encrypted (pgp_sym_encrypt) in
// api_client_secret_encrypted; ApiClientSecret only holds the decrypted value and
// is therefore never persisted through GORM (gorm:"-").
type ConfigSnow struct {
	ID               int64   `gorm:"primaryKey;autoIncrement" json:"id"`
	ApiDescription   *string `gorm:"size:100" json:"api_description"`
	ApiClientID      string  `gorm:"size:100;not null;default:''" json:"api_client_id"`
	ApiClientSecret  string  `gorm:"-" json:"api_client_secret"`
	ApiClientAuthUrl string  `gorm:"size:100;not null;default:''" json:"api_client_auth_url"`
	ApiEndpoint      string  `gorm:"size:500;not null;uniqueIndex:unique_config_snow_api_endpoint" json:"api_endpoint"`
	Enabled          bool    `gorm:"not null;default:false" json:"enabled"`
	Proxy            string  `gorm:"size:500;not null" json:"proxy"`
	UseProxy         bool    `gorm:"not null;default:false" json:"use_proxy"`

	// IsDefault marks the configuration used if a job does not select one
	// explicitly. A partial unique index guarantees at most one default row.
	IsDefault bool `gorm:"not null;default:false" json:"is_default"`

	// MaxJobsPerMinute limits the number of SNow jobs started per minute
	// (DB check constraint: 1..1000).
	MaxJobsPerMinute int `gorm:"not null;default:20" json:"max_jobs_per_minute"`
}

func (ConfigSnow) TableName() string {
	return "cmp.config_snow"
}
