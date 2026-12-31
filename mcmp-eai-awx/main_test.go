package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/it-at-m/mcmp/mcmp-eai-awx/pkg/processor"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/mcmp"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/oauth2client"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/datasource"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/runner"
)

// The runner only accepts configuration objects implementing this interface.
// The assertion fails to compile if a method receiver is changed to a value
// receiver (or vice versa) by accident.
var _ runner.AppConfig[processor.Config] = (*Config)(nil)

func validAwxConfig() processor.Config {
	return processor.Config{
		Enabled:                           true,
		Username:                          "user",
		Password:                          "secret",
		ApiEndpoint:                       "https://awx.example.com",
		LinuxRootPermitsInventoryId:       1,
		WindowsAdminPermitsInventoryId:    2,
		WindowsMaintenanceModeInventoryId: 3,
	}
}

// The accessors are part of runner.AppConfig; a swap (e.g. returning MCMP where
// the sources are expected) would otherwise only surface at runtime.
func TestConfig_Accessors(t *testing.T) {
	awx := validAwxConfig()
	cfg := &Config{
		GENERAL: runner.GeneralConfig{TimeoutSeconds: 42, ExportDir: "/tmp/exports"},
		AWX:     []processor.Config{awx},
	}

	if got := cfg.General().TimeoutSeconds; got != 42 {
		t.Fatalf("General().TimeoutSeconds = %d, want 42", got)
	}
	if got := cfg.General().ExportDir; got != "/tmp/exports" {
		t.Fatalf("General().ExportDir = %q, want %q", got, "/tmp/exports")
	}

	sources := cfg.SourceConfigs()
	if len(sources) != 1 {
		t.Fatalf("SourceConfigs() returned %d entries, want 1", len(sources))
	}
	if sources[0].ApiEndpoint != awx.ApiEndpoint {
		t.Fatalf("SourceConfigs()[0].ApiEndpoint = %q, want %q", sources[0].ApiEndpoint, awx.ApiEndpoint)
	}

	if got := len(cfg.MCMPConfigs()); got != 0 {
		t.Fatalf("MCMPConfigs() returned %d entries, want 0", got)
	}
}

func TestConfig_Validate_RequiresAwxSource(t *testing.T) {
	if err := (&Config{}).Validate(); !errors.Is(err, ErrNoAwxSource) {
		t.Fatalf("expected ErrNoAwxSource, got %v", err)
	}
}

// A disabled block must not keep the run alive: without an active source there
// is nothing to export.
func TestConfig_Validate_IgnoresDisabledAwxSources(t *testing.T) {
	cfg := &Config{AWX: []processor.Config{{Enabled: false}}}

	if err := cfg.Validate(); !errors.Is(err, ErrNoAwxSource) {
		t.Fatalf("expected ErrNoAwxSource, got %v", err)
	}
}

// RequireMCMPEndpoint defaults to true, so a configuration without any MCMP
// backend is rejected.
func TestConfig_Validate_RequiresMCMPByDefault(t *testing.T) {
	cfg := &Config{AWX: []processor.Config{validAwxConfig()}}

	if err := cfg.Validate(); !errors.Is(err, ErrNoMCMPBackend) {
		t.Fatalf("expected ErrNoMCMPBackend, got %v", err)
	}
}

// Only an explicit false allows a file-only run.
func TestConfig_Validate_AllowsMissingMCMPWhenNotRequired(t *testing.T) {
	disabled := false
	cfg := &Config{
		GENERAL: runner.GeneralConfig{RequireMCMPEndpoint: &disabled},
		AWX:     []processor.Config{validAwxConfig()},
	}

	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() = %v, want no error", err)
	}
}

func TestConfig_Validate_ReportsAwxIndex(t *testing.T) {
	broken := validAwxConfig()
	broken.Password = ""

	cfg := &Config{AWX: []processor.Config{validAwxConfig(), broken}}

	err := cfg.Validate()
	if !errors.Is(err, processor.ErrPasswordRequired) {
		t.Fatalf("expected ErrPasswordRequired, got %v", err)
	}
	if !strings.Contains(err.Error(), "AWX[1]") {
		t.Fatalf("error message must name the broken block, got %q", err.Error())
	}
}

func TestConfig_LoggingConfig(t *testing.T) {
	cfg := &Config{LOGGING: logging.LogConfig{Level: logging.LevelDebug, Output: logging.OutputConsole}}

	got := cfg.LoggingConfig()
	if got.Level != logging.LevelDebug || got.Output != logging.OutputConsole {
		t.Fatalf("LoggingConfig() = %+v, want the configured LOGGING block", got)
	}
}

func boolPtr(value bool) *bool { return &value }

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

func TestConfig_Validate_WithValidMCMP(t *testing.T) {
	cfg := &Config{
		AWX:  []processor.Config{validAwxConfig()},
		MCMP: []mcmp.Config{validMCMPConfig()},
	}

	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() = %v, want no error", err)
	}
}

// A broken backend must name its index, exactly like the AWX blocks.
func TestConfig_Validate_ReportsMCMPIndex(t *testing.T) {
	broken := validMCMPConfig()
	broken.ApiEndpoint = ""

	cfg := &Config{
		AWX:  []processor.Config{validAwxConfig()},
		MCMP: []mcmp.Config{validMCMPConfig(), broken},
	}

	err := cfg.Validate()
	if err == nil {
		t.Fatal("expected an error for the missing MCMP API endpoint")
	}
	if !strings.Contains(err.Error(), "MCMP[1]") {
		t.Fatalf("error message must name the broken block, got %q", err.Error())
	}
	if !strings.Contains(err.Error(), "MCMP API endpoint is required") {
		t.Fatalf("unexpected error: %v", err)
	}
}

// A disabled backend is skipped, so it neither provides a target nor satisfies
// the default RequireMCMPEndpoint=true.
func TestConfig_Validate_IgnoresDisabledMCMP(t *testing.T) {
	disabled := false
	cfg := &Config{
		AWX:  []processor.Config{validAwxConfig()},
		MCMP: []mcmp.Config{{Enabled: &disabled}},
	}

	if err := cfg.Validate(); !errors.Is(err, ErrNoMCMPBackend) {
		t.Fatalf("expected ErrNoMCMPBackend, got %v", err)
	}

	optional := false
	cfg.GENERAL.RequireMCMPEndpoint = &optional
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() = %v, want no error with an optional backend", err)
	}
}

// fakeAWXForSource answers the constructor probe of the AWX client and returns one
// host per inventory, so newAWXSource can be tested without a real AWX.
func fakeAWXForSource(t *testing.T) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		if !strings.Contains(r.URL.Path, "hosts") {
			// Serves the version and ping probes issued by awx.NewAWX.
			_, _ = w.Write([]byte(`{"version":"24.6.1","ping":"pong",` +
				`"count":0,"next":null,"previous":null,"results":[]}`))
			return
		}

		_, _ = w.Write([]byte(`{"count":1,"next":null,"previous":null,"results":[` +
			`{"id":1,"created":"2024-05-06T07:08:09Z",` +
			`"variables":"{\"fqdn\":\"a.example.com\",\"user\":\"alice\",\"valid_until\":\"2025-01-01\"}"}]}`))
	}))
	t.Cleanup(srv.Close)

	return srv
}

func TestNewAWXSource_BuildsReusableExportSource(t *testing.T) {
	srv := fakeAWXForSource(t)

	cfg := validAwxConfig()
	cfg.ApiEndpoint = srv.URL

	exportDir := t.TempDir()
	src, err := newAWXSource(cfg, runner.GeneralConfig{ExportDir: exportDir}, nil, logging.NewNoOpLogger())
	if err != nil {
		t.Fatalf("newAWXSource() failed: %v", err)
	}

	// The identifier is the bare hostname: it becomes part of the export filename,
	// so a scheme, port or path must not leak into it.
	if got := src.Name(); got != "127.0.0.1" {
		t.Fatalf("Name() = %q, want %q", got, "127.0.0.1")
	}
	if !src.IsEnabled() {
		t.Fatal("expected the source to be enabled")
	}

	js, ok := src.(*datasource.JsonFileSource[*processor.AWXExport])
	if !ok {
		t.Fatalf("unexpected data source type %T", src)
	}
	wantFilename := filepath.Join(exportDir, "export_awx_127.0.0.1.json")
	if js.ExportFilename != wantFilename {
		t.Fatalf("ExportFilename = %q, want %q", js.ExportFilename, wantFilename)
	}

	// The processor's Fetch must be wired as the fetcher of the data source.
	data, err := src.FetchData(context.Background())
	if err != nil {
		t.Fatalf("FetchData() failed: %v", err)
	}
	if len(data.LinuxHosts) != 1 || data.LinuxHosts[0].FQDN != "a.example.com" {
		t.Fatalf("unexpected Linux hosts: %+v", data.LinuxHosts)
	}
	if len(data.WindowsHosts) != 1 {
		t.Fatalf("unexpected Windows hosts: %+v", data.WindowsHosts)
	}
	if len(data.WindowsMaintenanceModeHosts) != 1 {
		t.Fatalf("unexpected maintenance hosts: %+v", data.WindowsMaintenanceModeHosts)
	}
}

// A source that cannot be built must fail the setup instead of being skipped
// silently, otherwise its export would be missing without any indication.
func TestNewAWXSource_ReportsProcessorError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()

	cfg := validAwxConfig()
	cfg.ApiEndpoint = srv.URL

	if _, err := newAWXSource(cfg, runner.GeneralConfig{}, nil, logging.NewNoOpLogger()); err == nil {
		t.Fatal("expected an error when the AWX API rejects the client")
	}
}

// isolateConfigSearch makes the working directory and the home directory empty and
// switches into a fresh one. config.LoadConfig searches $HOME/.<app> first and the
// working directory second, so isolating both keeps a real TOML on a developer
// machine from shadowing the fixture.
func isolateConfigSearch(t *testing.T) string {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)
	// Viper resolves $HOME through the platform home directory; on Windows that
	// can be HOMEDRIVE+HOMEPATH or USERPROFILE, so all of them are pinned.
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOMEDRIVE", "")
	t.Setenv("HOMEPATH", "")

	dir := t.TempDir()
	original, err := os.Getwd()
	if err != nil {
		t.Fatalf("cannot determine the working directory: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("cannot switch to the temporary directory: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(original); err != nil {
			t.Fatalf("cannot restore the working directory: %v", err)
		}
	})

	return dir
}

// writeAwxToml places the given TOML in an isolated working directory and returns
// that directory.
func writeAwxToml(t *testing.T, content string) string {
	t.Helper()

	dir := isolateConfigSearch(t)
	if err := os.WriteFile(filepath.Join(dir, appName+".toml"), []byte(content), 0o644); err != nil {
		t.Fatalf("cannot write the configuration: %v", err)
	}
	return dir
}

// runFakeMCMP hands out an OAuth2 token and records every payload delivered to
// the MCMP import endpoint.
type runFakeMCMP struct {
	*httptest.Server

	mu       sync.Mutex
	payloads [][]byte
	auths    []string
}

func newRunFakeMCMP(t *testing.T) *runFakeMCMP {
	t.Helper()

	fake := &runFakeMCMP{}

	fake.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		switch {
		case strings.Contains(r.URL.Path, "protocol/openid-connect/token"):
			_, _ = w.Write([]byte(`{"access_token":"test-token","token_type":"Bearer","expires_in":3600}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/awx/import"):
			body, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, "cannot read the request body", http.StatusInternalServerError)
				return
			}
			fake.mu.Lock()
			fake.payloads = append(fake.payloads, body)
			fake.auths = append(fake.auths, r.Header.Get("Authorization"))
			fake.mu.Unlock()
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(fake.Close)

	return fake
}

func (f *runFakeMCMP) delivered() ([][]byte, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	payloads := make([][]byte, len(f.payloads))
	copy(payloads, f.payloads)
	auths := make([]string, len(f.auths))
	copy(auths, f.auths)
	return payloads, auths
}

// The whole path through run(): config file, AWX discovery, export file and
// delivery to the configured MCMP backend.
func TestRun_ExportsAndDeliversData(t *testing.T) {
	awxSrv := fakeAWXForSource(t)
	mcmpSrv := newRunFakeMCMP(t)

	exportDir := filepath.Join(t.TempDir(), "exports")

	// Every value is quoted with %q, which produces a valid TOML basic string for
	// URLs and paths.
	writeAwxToml(t, fmt.Sprintf(`
[GENERAL]
TimeoutSeconds = 30
LockEnabled = false
ExportDir = %q

[LOGGING]
Level = "ERROR"
Output = "console"
Format = "plain"

[[AWX]]
Enabled = true
Username = "user"
Password = "secret"
ApiEndpoint = %q
LinuxRootPermitsInventoryId = 1
WindowsAdminPermitsInventoryId = 2
WindowsMaintenanceModeInventoryId = 3

[[MCMP]]
Enabled = true
OAuthUrl = %q
OAuthRealm = "realm"
OAuthClientId = "client"
OAuthClientSecret = "secret"
ApiEndpoint = %q
`, exportDir, awxSrv.URL, mcmpSrv.URL, mcmpSrv.URL+"/awx/import"))

	if err := run(context.Background()); err != nil {
		t.Fatalf("run() failed: %v", err)
	}

	// The export file is named after the hostname of the AWX endpoint.
	exportFile := filepath.Join(exportDir, "export_awx_127.0.0.1.json")
	raw, err := os.ReadFile(exportFile)
	if err != nil {
		t.Fatalf("the export file was not written: %v", err)
	}

	var exported processor.AWXExport
	if err := json.Unmarshal(raw, &exported); err != nil {
		t.Fatalf("the export file is not valid JSON: %v", err)
	}
	if len(exported.LinuxHosts) != 1 || exported.LinuxHosts[0].FQDN != "a.example.com" {
		t.Fatalf("unexpected Linux hosts in the export file: %+v", exported.LinuxHosts)
	}
	if len(exported.WindowsHosts) != 1 {
		t.Fatalf("unexpected Windows hosts in the export file: %+v", exported.WindowsHosts)
	}
	if len(exported.WindowsMaintenanceModeHosts) != 1 {
		t.Fatalf("unexpected maintenance hosts in the export file: %+v", exported.WindowsMaintenanceModeHosts)
	}
	// Delivery succeeded, so the persisted status must not be downgraded.
	if got := exported.GetEaiMetadata().Status; got != "SUCCESS" {
		t.Fatalf("metadata.status = %q, want %q", got, "SUCCESS")
	}

	payloads, auths := mcmpSrv.delivered()
	if len(payloads) != 1 {
		t.Fatalf("expected exactly one delivery, got %d", len(payloads))
	}
	if auths[0] != "Bearer test-token" {
		t.Fatalf("Authorization header = %q, want %q", auths[0], "Bearer test-token")
	}

	var delivered processor.AWXExport
	if err := json.Unmarshal(payloads[0], &delivered); err != nil {
		t.Fatalf("the delivered payload is not valid JSON: %v", err)
	}
	if len(delivered.LinuxHosts) != 1 || delivered.LinuxHosts[0].FQDN != "a.example.com" {
		t.Fatalf("unexpected Linux hosts in the delivered payload: %+v", delivered.LinuxHosts)
	}
}

// A missing configuration must be reported as a load error, not as a run error.
func TestRun_ReportsMissingConfig(t *testing.T) {
	isolateConfigSearch(t)

	err := run(context.Background())
	if err == nil {
		t.Fatal("expected an error without a configuration file")
	}
	if !strings.Contains(err.Error(), "failed to load config") {
		t.Fatalf("unexpected error: %v", err)
	}
}

// Errors of the runner must reach the caller unchanged, so Bootstrap can classify
// them (e.g. lock conflicts, timeouts).
func TestRun_PropagatesRunnerErrors(t *testing.T) {
	// GENERAL.TimeoutSeconds is missing, so the runner rejects the run before any
	// file is opened or any source is created.
	writeAwxToml(t, `
[LOGGING]
Level = "ERROR"
Output = "console"
Format = "plain"
`)

	err := run(context.Background())
	if !errors.Is(err, runner.ErrTimeoutRequired) {
		t.Fatalf("expected runner.ErrTimeoutRequired, got %v", err)
	}
}
