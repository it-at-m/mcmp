package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/mcmp"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/oauth2client"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/runner"
	"github.com/it-at-m/mcmp/mcmp-eai-ucs/pkg/client/ucs"
)

// The runner only accepts configuration objects implementing this interface;
// the assertion fails to compile if a method receiver is changed by accident.
var _ runner.AppConfig[sourceConfig] = (*Config)(nil)

// sourceConfig embeds ucs.Config whose value-receiver methods have to be promoted
// for sourceConfig itself to satisfy runner.SourceConfig.
var _ runner.SourceConfig = sourceConfig{}

func boolPtr(v bool) *bool { return &v }

func validMCMPConfig() mcmp.Config {
	return mcmp.Config{
		Enabled: boolPtr(true),
		Config: oauth2client.Config{
			OAuthUrl:          "https://idp.example.com/auth",
			OAuthRealm:        "realm",
			OAuthClientId:     "client",
			OAuthClientSecret: "secret",
			ApiEndpoint:       "https://mcmp.example.com/api/import",
		},
	}
}

func validUcsConfig() ucs.Config {
	return ucs.Config{
		Enabled:  true,
		Hostname: "ucsm.example.com",
		Username: "user",
		Password: "secret",
	}
}

func TestConfig_Validate_RequiresUcsSource(t *testing.T) {
	if err := (&Config{}).Validate(); !errors.Is(err, ErrNoUCSSource) {
		t.Fatalf("expected ErrNoUCSSource, got %v", err)
	}
}

func TestConfig_Validate_RequiresMCMPByDefault(t *testing.T) {
	cfg := &Config{UCSM: []ucs.Config{validUcsConfig()}}

	if err := cfg.Validate(); !errors.Is(err, ErrNoMCMPBackend) {
		t.Fatalf("expected ErrNoMCMPBackend, got %v", err)
	}
}

func TestConfig_Validate_ValidWithMCMP(t *testing.T) {
	cfg := &Config{
		UCSM: []ucs.Config{validUcsConfig()},
		MCMP: []mcmp.Config{validMCMPConfig()},
	}

	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() = %v, want no error", err)
	}
}

func TestConfig_Validate_ReportsUCSMIndex(t *testing.T) {
	broken := validUcsConfig()
	broken.Password = ""

	cfg := &Config{
		UCSM: []ucs.Config{validUcsConfig(), broken},
		MCMP: []mcmp.Config{validMCMPConfig()},
	}

	err := cfg.Validate()
	if !errors.Is(err, ucs.ErrPasswordRequired) {
		t.Fatalf("expected ErrPasswordRequired, got %v", err)
	}
	if !strings.Contains(err.Error(), "UCSM[1]") {
		t.Fatalf("error message must name the broken block, got %q", err.Error())
	}
}

func TestConfig_Validate_ReportsCIMCIndex(t *testing.T) {
	broken := validUcsConfig()
	broken.Hostname = ""

	cfg := &Config{
		CIMC: []ucs.Config{validUcsConfig(), broken},
		MCMP: []mcmp.Config{validMCMPConfig()},
	}

	err := cfg.Validate()
	if !errors.Is(err, ucs.ErrHostnameRequired) {
		t.Fatalf("expected ErrHostnameRequired, got %v", err)
	}
	if !strings.Contains(err.Error(), "CIMC[1]") {
		t.Fatalf("error message must name the broken block, got %q", err.Error())
	}
}

func TestConfig_SourceConfigsMergesAndMarks(t *testing.T) {
	cfg := &Config{
		UCSM: []ucs.Config{{Hostname: "u1"}},
		CIMC: []ucs.Config{{Hostname: "c1"}},
	}

	sources := cfg.SourceConfigs()
	if len(sources) != 2 {
		t.Fatalf("SourceConfigs() returned %d entries, want 2", len(sources))
	}
	if sources[0].isCIMC || sources[0].Hostname != "u1" {
		t.Fatalf("first source must be the UCSM entry, got %+v", sources[0])
	}
	if !sources[1].isCIMC || sources[1].Hostname != "c1" {
		t.Fatalf("second source must be the CIMC entry, got %+v", sources[1])
	}
}
