package mcmp

import (
	"testing"
)

func TestConfigValidate_RequiresApiEndpoint(t *testing.T) {
	cfg := Config{
		OAuthUrl:          "https://keycloak.example.com/auth",
		OAuthRealm:        "mcmp",
		OAuthClientId:     "client",
		OAuthClientSecret: "secret",
	}

	if err := cfg.Validate(); err == nil {
		t.Fatal("expected an error for the missing API endpoint")
	}
}

func TestConfigValidate_ValidBackend(t *testing.T) {
	cfg := Config{
		OAuthUrl:          "https://keycloak.example.com/auth",
		OAuthRealm:        "mcmp",
		OAuthClientId:     "client",
		OAuthClientSecret: "secret",
		ApiEndpoint:       "https://mcmp.example.com/api/import",
	}

	if err := cfg.Validate(); err != nil {
		t.Fatalf("unexpected error for a valid backend: %v", err)
	}
}

func TestConfig_IsEnabledDefaultsToTrue(t *testing.T) {
	cfg := Config{}
	if !cfg.IsEnabled() {
		t.Fatal("expected a config without Enabled to be enabled by default")
	}
}

func TestConfig_IsEnabledExplicitFalse(t *testing.T) {
	disabled := false
	cfg := Config{Enabled: &disabled}
	if cfg.IsEnabled() {
		t.Fatal("expected a config with Enabled=false to be disabled")
	}
}

func TestConfigValidate_DisabledBackendSkipsValidation(t *testing.T) {
	disabled := false
	cfg := Config{Enabled: &disabled}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("disabled backend must not require fields: %v", err)
	}
}
