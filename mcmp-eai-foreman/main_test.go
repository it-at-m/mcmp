package main

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/mcmp"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/runner"
	"github.com/it-at-m/mcmp/mcmp-eai-foreman/pkg/processor"
)

func enabledConfig() processor.Config {
	return processor.Config{
		Enabled:     true,
		Username:    "u",
		Password:    "p",
		ApiEndpoint: "https://foreman.example.com/api",
	}
}

func validBackend() mcmp.Config {
	var cfg mcmp.Config
	cfg.OAuthUrl = "https://keycloak.example.com/auth"
	cfg.OAuthRealm = "mcmp"
	cfg.OAuthClientId = "client"
	cfg.OAuthClientSecret = "secret"
	cfg.ApiEndpoint = "https://mcmp.example.com/api/import"
	return cfg
}

func TestForemanSources_IsEnabled(t *testing.T) {
	tests := []struct {
		name    string
		sources foremanSources
		want    bool
	}{
		{"empty", nil, false},
		{"only disabled", foremanSources{{Enabled: false}}, false},
		{"one enabled", foremanSources{{Enabled: false}, enabledConfig()}, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.sources.IsEnabled(); got != tc.want {
				t.Fatalf("IsEnabled() = %v, want %v", got, tc.want)
			}
		})
	}
}

// Every enabled instance must be validated, so a config with two broken entries
// reports both problems instead of only the first one.
func TestForemanSources_Validate_JoinsErrors(t *testing.T) {
	sources := foremanSources{
		{Enabled: true, Password: "p", ApiEndpoint: "https://foreman.example.com/api"},
		{Enabled: true, Username: "u", ApiEndpoint: "https://foreman.example.com/api"},
	}

	err := sources.Validate()
	if err == nil {
		t.Fatal("expected validation errors")
	}
	for _, want := range []string{"FOREMAN[0]", "FOREMAN[1]"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}

func TestConfig_SourceConfigs_IsOneAggregate(t *testing.T) {
	cfg := Config{FOREMAN: []processor.Config{enabledConfig(), enabledConfig()}}

	sources := cfg.SourceConfigs()
	if len(sources) != 1 {
		t.Fatalf("got %d source configs, want exactly 1 aggregate", len(sources))
	}
	if len(sources[0]) != 2 {
		t.Fatalf("the aggregate must contain both instances, got %d", len(sources[0]))
	}
}

func TestConfig_Validate(t *testing.T) {
	tests := []struct {
		name    string
		config  Config
		wantErr error
	}{
		{
			name:    "no source",
			config:  Config{MCMP: []mcmp.Config{validBackend()}},
			wantErr: ErrNoForemanSource,
		},
		{
			name:    "only disabled source",
			config:  Config{FOREMAN: []processor.Config{{Enabled: false}}, MCMP: []mcmp.Config{validBackend()}},
			wantErr: ErrNoForemanSource,
		},
		{
			name:    "no backend and MCMP required",
			config:  Config{FOREMAN: []processor.Config{enabledConfig()}},
			wantErr: ErrNoMCMPBackend,
		},
		{
			name:   "valid",
			config: Config{FOREMAN: []processor.Config{enabledConfig()}, MCMP: []mcmp.Config{validBackend()}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.config.Validate()
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Validate() = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestConfig_Validate_MCMPOptional(t *testing.T) {
	disabled := false
	cfg := Config{
		GENERAL: runner.GeneralConfig{RequireMCMPEndpoint: &disabled},
		FOREMAN: []processor.Config{enabledConfig()},
	}

	if err := cfg.Validate(); err != nil {
		t.Fatalf("MCMP must be optional when RequireMCMPEndpoint=false: %v", err)
	}
}

// A disabled block must be skipped, not validated: otherwise a leftover entry in the TOML
// would block a run that does not use it.
func TestForemanSources_Validate_SkipsDisabledInstances(t *testing.T) {
	sources := foremanSources{
		{Enabled: false},
		enabledConfig(),
	}

	if err := sources.Validate(); err != nil {
		t.Fatalf("a disabled instance must be ignored: %v", err)
	}
}

func TestConfig_Validate_SkipsDisabledBackends(t *testing.T) {
	disabled := false
	cfg := Config{
		FOREMAN: []processor.Config{enabledConfig()},
		MCMP: []mcmp.Config{
			{Enabled: &disabled},
			validBackend(),
		},
	}

	if err := cfg.Validate(); err != nil {
		t.Fatalf("a disabled backend must be skipped: %v", err)
	}
}

// The aggregate validation from TestForemanSources_Validate_JoinsErrors must also reach
// callers of Config.Validate, including the FOREMAN index in the message.
func TestConfig_Validate_ReportsBrokenForemanInstance(t *testing.T) {
	cfg := Config{
		FOREMAN: []processor.Config{
			{Enabled: true, Password: "p", ApiEndpoint: "https://foreman.example.com/api"},
		},
		MCMP: []mcmp.Config{validBackend()},
	}

	err := cfg.Validate()
	if err == nil {
		t.Fatal("expected a validation error for an instance without a username")
	}
	if !strings.Contains(err.Error(), "FOREMAN[0]") {
		t.Errorf("error %q does not name the instance index", err)
	}
}

// The error must name the broken backend, otherwise an operator cannot tell which
// [[MCMP]] block is invalid in a multi-backend file.
func TestConfig_Validate_NamesTheBrokenBackend(t *testing.T) {
	// mcmp.Config.Enabled is a *bool: nil means "not set", so an explicitly enabled
	// backend has to point at a real variable.
	enabled := true
	cfg := Config{
		FOREMAN: []processor.Config{enabledConfig()},
		MCMP:    []mcmp.Config{{Enabled: &enabled}},
	}

	err := cfg.Validate()
	if err == nil {
		t.Fatal("expected a validation error for an enabled backend without data")
	}
	if !strings.Contains(err.Error(), "MCMP[0]") {
		t.Errorf("error %q does not name the backend index", err)
	}
}

func TestConfig_Getters(t *testing.T) {
	general := runner.GeneralConfig{ExportDir: "/tmp/export"}
	loggingCfg := logging.LogConfig{}
	backend := validBackend()

	cfg := &Config{GENERAL: general, LOGGING: loggingCfg, MCMP: []mcmp.Config{backend}}

	if !reflect.DeepEqual(cfg.General(), general) {
		t.Errorf("General() = %+v, want %+v", cfg.General(), general)
	}
	if !reflect.DeepEqual(cfg.LoggingConfig(), loggingCfg) {
		t.Errorf("LoggingConfig() = %+v, want %+v", cfg.LoggingConfig(), loggingCfg)
	}
	if got := cfg.MCMPConfigs(); len(got) != 1 || !reflect.DeepEqual(got[0], backend) {
		t.Errorf("MCMPConfigs() = %+v, want the configured backend", got)
	}
}

func TestNewForemanSource_RejectsAnInactiveAggregate(t *testing.T) {
	_, err := newForemanSource(
		foremanSources{{Enabled: false}},
		runner.GeneralConfig{},
		nil,
		logging.NewNoOpLogger(),
	)
	if !errors.Is(err, processor.ErrNoActiveInstance) {
		t.Fatalf("got %v, want processor.ErrNoActiveInstance", err)
	}
}

func TestNewForemanSource_BuildsTheAggregatedSource(t *testing.T) {
	source, err := newForemanSource(
		foremanSources{enabledConfig()},
		runner.GeneralConfig{ExportDir: t.TempDir()},
		nil,
		logging.NewNoOpLogger(),
	)
	if err != nil {
		t.Fatalf("newForemanSource: %v", err)
	}
	if source == nil {
		t.Fatal("expected a data source")
	}
}
