package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/app"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/mcmp"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/datasource"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/lock"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
)

// TestMain replaces the single-instance lock for the whole package. Run takes it
// before anything else, so every test reaching that point would otherwise create
// a real PID file under /var/run/user/<uid>.
func TestMain(m *testing.M) {
	acquireLock = func(string) (func(), error) { return func() {}, nil }
	os.Exit(m.Run())
}

type testExport struct {
	app.EaiMetadata `json:"metadata"`
}

func (e *testExport) SetEaiMetadata(m app.EaiMetadata) { e.EaiMetadata = m }
func (e *testExport) GetEaiMetadata() app.EaiMetadata  { return e.EaiMetadata }

type testSourceConfig struct {
	enabled bool
	valid   error
}

func (c testSourceConfig) IsEnabled() bool { return c.enabled }
func (c testSourceConfig) Validate() error { return c.valid }

type testAppConfig struct {
	general GeneralConfig
	sources []testSourceConfig
	mcmp    []mcmp.Config
}

func (c testAppConfig) General() GeneralConfig            { return c.general }
func (c testAppConfig) LoggingConfig() logging.LogConfig  { return logging.LogConfig{} }
func (c testAppConfig) MCMPConfigs() []mcmp.Config        { return c.mcmp }
func (c testAppConfig) SourceConfigs() []testSourceConfig { return c.sources }
func (c testAppConfig) Validate() error                   { return nil }

func failingFactory(
	_ testSourceConfig, _ GeneralConfig, _ []datasource.SendTarget, _ logging.Logger,
) (app.DataSource[*testExport], error) {
	return nil, errors.New("boom")
}

func TestRun_TimeoutRequired(t *testing.T) {
	cfg := testAppConfig{general: GeneralConfig{TimeoutSeconds: 0}}
	if err := Run(context.Background(), "mcmp-eai-test", cfg, failingFactory); !errors.Is(err, ErrTimeoutRequired) {
		t.Fatalf("expected ErrTimeoutRequired, got %v", err)
	}
}

func TestRun_NegativeMaxWorkers(t *testing.T) {
	cfg := testAppConfig{general: GeneralConfig{TimeoutSeconds: 1, MaxWorkers: -1}}
	if err := Run(context.Background(), "mcmp-eai-test", cfg, failingFactory); !errors.Is(err, ErrNegativeMaxWorkers) {
		t.Fatalf("expected ErrNegativeMaxWorkers, got %v", err)
	}
}

func TestRun_NoUsableSource(t *testing.T) {
	cfg := testAppConfig{
		general: GeneralConfig{TimeoutSeconds: 1},
		sources: []testSourceConfig{{enabled: true}},
		mcmp: []mcmp.Config{{
			OAuthUrl:          "https://idp.example.com",
			OAuthRealm:        "realm",
			OAuthClientId:     "client",
			OAuthClientSecret: "secret",
			ApiEndpoint:       "https://mcmp.example.com/api",
		}},
	}
	if err := Run(context.Background(), "mcmp-eai-test", cfg, failingFactory); !errors.Is(err, ErrNoUsableSource) {
		t.Fatalf("expected ErrNoUsableSource, got %v", err)
	}
}

func TestActive(t *testing.T) {
	in := []testSourceConfig{{enabled: true}, {enabled: false}, {enabled: true}}
	if got := Active(in); len(got) != 2 {
		t.Fatalf("expected 2 active entries, got %d", len(got))
	}
}

// Regression for the incident that started this change: a held lock must abort the
// run before any data source is constructed - and above all before the log file of
// the running instance is opened.
func TestRun_FailsOnLockConflict(t *testing.T) {
	original := acquireLock
	acquireLock = func(string) (func(), error) {
		return nil, fmt.Errorf("wrapped: %w", lock.ErrAlreadyRunning)
	}
	t.Cleanup(func() { acquireLock = original })

	sourceCreated := false
	factory := func(
		_ testSourceConfig, _ GeneralConfig, _ []datasource.SendTarget, _ logging.Logger,
	) (app.DataSource[*testExport], error) {
		sourceCreated = true
		return nil, errors.New("boom")
	}

	cfg := testAppConfig{
		general: GeneralConfig{TimeoutSeconds: 1},
		sources: []testSourceConfig{{enabled: true}},
	}

	err := Run(context.Background(), "mcmp-eai-test", cfg, factory)
	if !errors.Is(err, lock.ErrAlreadyRunning) {
		t.Fatalf("expected the lock error to be propagated, got %v", err)
	}
	if sourceCreated {
		t.Fatal("no data source may be created while another instance holds the lock")
	}
}

func TestGeneralConfig_LockEnabledDefaultsToTrue(t *testing.T) {
	if !(GeneralConfig{}).IsLockEnabled() {
		t.Fatal("expected the lock to be enabled by default")
	}
}

func TestGeneralConfig_LockEnabledExplicitFalse(t *testing.T) {
	disabled := false
	if (GeneralConfig{LockEnabled: &disabled}).IsLockEnabled() {
		t.Fatal("expected LockEnabled=false to disable the lock")
	}
}

func TestGeneralConfig_LockEnabledExplicitTrue(t *testing.T) {
	enabled := true
	if !(GeneralConfig{LockEnabled: &enabled}).IsLockEnabled() {
		t.Fatal("expected LockEnabled=true to enable the lock")
	}
}

func TestGeneralConfig_MCMPRequiredDefaultsToTrue(t *testing.T) {
	if !(GeneralConfig{}).IsMCMPRequired() {
		t.Fatal("expected an MCMP backend to be required by default")
	}
}

func TestGeneralConfig_MCMPOptional(t *testing.T) {
	disabled := false
	if (GeneralConfig{RequireMCMPEndpoint: &disabled}).IsMCMPRequired() {
		t.Fatal("expected RequireMCMPEndpoint=false to make MCMP optional")
	}
}

func TestNewJSONSource_Filename(t *testing.T) {
	src := NewJSONSource[*testExport]("mcmp-eai-awx", "awx1.example.com/../bad", "", nil, nil, nil)
	js, ok := src.(*datasource.JsonFileSource[*testExport])
	if !ok {
		t.Fatal("expected *datasource.JsonFileSource")
	}

	if strings.ContainsAny(js.ExportFilename, `/\`) {
		t.Fatalf("export filename must not contain a path separator: %q", js.ExportFilename)
	}
	if !strings.HasPrefix(js.ExportFilename, "export_awx_awx1.example.com_.._bad_") {
		t.Fatalf("unexpected export filename: %q", js.ExportFilename)
	}
	if !strings.HasSuffix(js.ExportFilename, ".json") {
		t.Fatalf("unexpected export filename suffix: %q", js.ExportFilename)
	}
}

func TestNewJSONSource_KeepsCleanName(t *testing.T) {
	src := NewJSONSource[*testExport]("mcmp-eai-awx", "awx1.example.com", "/tmp/exports", nil, nil, nil)
	js, ok := src.(*datasource.JsonFileSource[*testExport])
	if !ok {
		t.Fatal("expected *datasource.JsonFileSource")
	}

	want := filepath.Join("/tmp/exports", "export_awx_awx1.example.com.json")
	if js.ExportFilename != want {
		t.Fatalf("got %q, want %q", js.ExportFilename, want)
	}
}

// Two sources whose names sanitize to the same identifier must not overwrite
// each other's export file.
func TestNewJSONSource_DistinguishesCollidingNames(t *testing.T) {
	first, ok := NewJSONSource[*testExport]("mcmp-eai-awx", "a/b", "", nil, nil, nil).(*datasource.JsonFileSource[*testExport])
	if !ok {
		t.Fatal("expected *datasource.JsonFileSource")
	}
	second, ok := NewJSONSource[*testExport]("mcmp-eai-awx", "a:b", "", nil, nil, nil).(*datasource.JsonFileSource[*testExport])
	if !ok {
		t.Fatal("expected *datasource.JsonFileSource")
	}

	if first.ExportFilename == second.ExportFilename {
		t.Fatalf("colliding names produced the same file: %q", first.ExportFilename)
	}
}

func TestNewJSONSource_TruncatesLongNames(t *testing.T) {
	long := strings.Repeat("a", 400)
	src := NewJSONSource[*testExport]("mcmp-eai-awx", long, "", nil, nil, nil)
	js, ok := src.(*datasource.JsonFileSource[*testExport])
	if !ok {
		t.Fatal("expected *datasource.JsonFileSource")
	}

	if len(filepath.Base(js.ExportFilename)) > 200 {
		t.Fatalf("export filename is too long (%d bytes)", len(js.ExportFilename))
	}
}
