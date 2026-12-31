package db

import "database/sql/driver"

// TaggingStatus represents the status of a tagging process, defined as a string value.
type TaggingAction string

const (
	TaggingActionServer              TaggingAction = "SERVER"
	TaggingActionRepository          TaggingAction = "REPOSITORY"
	TaggingActionLoadbalancer        TaggingAction = "LOADBALANCER"
	TaggingActionKubernetesNamespace TaggingAction = "KUBERNETES_NAMESPACE"
)

// Scan converts a database value into a TaggingStatus. It handles nil, string, and []byte types, returning an error otherwise.
func (s *TaggingAction) Scan(value interface{}) error {
	return ScanString(s, value)
}

// Value returns the database value for the status.
// Mixed receivers are intentional here: Scan needs a pointer, Value/String are better as values for string types.
// noinspection GoMixedReceiverTypes
func (s TaggingAction) Value() (driver.Value, error) {
	return ValueString(s)
}

// String returns the string representation of the status.
// Mixed receivers are intentional here: Scan needs a pointer, Value/String are better as values for string types.
// noinspection GoMixedReceiverTypes
func (s TaggingAction) String() string {
	return string(s)
}

// GormDataType specifies the custom Gorm data type for the TaggingStatus type as "tagging_status".
// Mixed receivers are intentional here: Scan needs a pointer, Value/String are better as values for string types.
// noinspection GoMixedReceiverTypes
func (TaggingAction) GormDataType() string {
	return "tagging_action"
}
