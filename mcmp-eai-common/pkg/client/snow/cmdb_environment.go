package snow

import "fmt"

// CMDBEnvironment describes the "environment" field of a CMDB CI in ServiceNow.
// It is intentionally named after the target domain instead of plain
// "Environment" so it cannot be confused with db.EnvironmentType (C/D/K/P/S/T);
// the translation between both vocabularies happens explicitly at the caller.
type CMDBEnvironment string

const (
	CMDBEnvironmentProduction CMDBEnvironment = "Production"
	CMDBEnvironmentTest       CMDBEnvironment = "Test"
)

// validCmdbEnvironments holds all allowed values. A map keeps the lookup O(1)
// and adding a value a one-line change.
var validCMDBEnvironments = map[CMDBEnvironment]struct{}{
	CMDBEnvironmentProduction: {},
	CMDBEnvironmentTest:       {},
}

// IsValid reports whether the value is one of the allowed environments.
func (e CMDBEnvironment) IsValid() bool {
	_, ok := validCMDBEnvironments[e]
	return ok
}

// Validate returns an error if the value is empty or not allowed.
func (e CMDBEnvironment) Validate() error {
	if e == "" {
		return fmt.Errorf("environment is required")
	}
	if !e.IsValid() {
		return fmt.Errorf("invalid environment %q, allowed values are %q and %q",
			e, CMDBEnvironmentProduction, CMDBEnvironmentTest)
	}
	return nil
}

// String returns the string representation of the environment.
func (e CMDBEnvironment) String() string { return string(e) }

// ParseCMDBEnvironment converts a string into a validated CMDBEnvironment.
// Use it whenever the value comes from an untyped source (config, CLI input).
func ParseCMDBEnvironment(s string) (CMDBEnvironment, error) {
	env := CMDBEnvironment(s)
	if err := env.Validate(); err != nil {
		return "", err
	}
	return env, nil
}
