package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/mcmp"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/oauth2client"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/repo"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/runner"
)

// The runner only accepts configuration objects implementing this interface.
// The assertion fails to compile if a method receiver is changed by accident.
var _ runner.AppConfig[repo.Config] = (*Config)(nil)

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

func TestConfig_Validate_RequiresRepoSource(t *testing.T) {
	if err := (&Config{}).Validate(); !errors.Is(err, ErrNoRepoSource) {
		t.Fatalf("expected ErrNoRepoSource, got %v", err)
	}
}

func TestConfig_Validate_RequiresMCMPByDefault(t *testing.T) {
	cfg := &Config{REPO: []repo.Config{{Enabled: true, RepoUrl: "https://repo.example.com"}}}

	if err := cfg.Validate(); !errors.Is(err, ErrNoMCMPBackend) {
		t.Fatalf("expected ErrNoMCMPBackend, got %v", err)
	}
}

func TestConfig_Validate_ValidWithMCMP(t *testing.T) {
	cfg := &Config{
		REPO: []repo.Config{{Enabled: true, RepoUrl: "https://repo.example.com"}},
		MCMP: []mcmp.Config{validMCMPConfig()},
	}

	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() = %v, want no error", err)
	}
}

func TestConfig_Validate_ReportsRepoIndex(t *testing.T) {
	cfg := &Config{
		REPO: []repo.Config{{Enabled: true, RepoUrl: "https://ok.example.com"}, {Enabled: true}},
		MCMP: []mcmp.Config{validMCMPConfig()},
	}

	err := cfg.Validate()
	if !errors.Is(err, repo.ErrRepoUrlRequired) {
		t.Fatalf("expected ErrRepoUrlRequired, got %v", err)
	}
	if !strings.Contains(err.Error(), "REPO[1]") {
		t.Fatalf("error message must name the broken block, got %q", err.Error())
	}
}
