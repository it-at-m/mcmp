package db

import "database/sql/driver"

// ChangeCloseStatus represents how a change request was closed, defined as a string value.
type ChangeCloseStatus string

const (
	ChangeCloseStatusNotClosed  ChangeCloseStatus = "not_closed"
	ChangeCloseStatusSuccessful ChangeCloseStatus = "successful"
	ChangeCloseStatusFailed     ChangeCloseStatus = "failed"
	ChangeCloseStatusCanceled   ChangeCloseStatus = "canceled"
	ChangeCloseStatusRejected   ChangeCloseStatus = "rejected"
	ChangeCloseStatusSkipped    ChangeCloseStatus = "skipped"
	ChangeCloseStatusUnknown    ChangeCloseStatus = "unknown"
)

// Scan converts a database value into a ChangeCloseStatus. It handles nil, string, and []byte types, returning an error otherwise.
func (s *ChangeCloseStatus) Scan(value interface{}) error {
	return ScanString(s, value)
}

// Value returns the database value for the status.
// Mixed receivers are intentional here: Scan needs a pointer, Value/String are better as values for string types.
// noinspection GoMixedReceiverTypes
func (s ChangeCloseStatus) Value() (driver.Value, error) {
	return ValueString(s)
}

// String returns the string representation of the status.
// Mixed receivers are intentional here: Scan needs a pointer, Value/String are better as values for string types.
// noinspection GoMixedReceiverTypes
func (s ChangeCloseStatus) String() string {
	return string(s)
}

// GormDataType specifies the custom Gorm data type for the ChangeCloseStatus type as "change_close_status".
// Mixed receivers are intentional here: Scan needs a pointer, Value/String are better as values for string types.
// noinspection GoMixedReceiverTypes
func (ChangeCloseStatus) GormDataType() string {
	return "change_close_status"
}
