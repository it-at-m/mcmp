package db

import "database/sql/driver"

// DiscoveryStatus represents the per-CI status of the discovery phase,
// defined as a string value. It is stored in cmp.job_ci.discovery_status.
type DiscoveryStatus string

const (
	DiscoveryStatusNew                          DiscoveryStatus = "new"
	DiscoveryStatusSkipped                      DiscoveryStatus = "skipped"
	DiscoveryStatusSuccessful                   DiscoveryStatus = "successful"
	DiscoveryStatusFailed                       DiscoveryStatus = "failed"
	DiscoveryStatusWaitingForIncidentResolution DiscoveryStatus = "waiting_for_incident_resolution"
)

// Scan converts a database value into a DiscoveryStatus.
func (s *DiscoveryStatus) Scan(value interface{}) error {
	return ScanString(s, value)
}

// Value returns the database value for the status.
// noinspection GoMixedReceiverTypes
func (s DiscoveryStatus) Value() (driver.Value, error) {
	return ValueString(s)
}

// String returns the string representation of the status.
// noinspection GoMixedReceiverTypes
func (s DiscoveryStatus) String() string {
	return string(s)
}

// GormDataType specifies the custom Gorm data type.
// noinspection GoMixedReceiverTypes
func (DiscoveryStatus) GormDataType() string {
	return "discovery_status"
}
