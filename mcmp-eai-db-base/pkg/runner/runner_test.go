package runner

import (
	"context"
	"errors"
	"log"
	"os"
	"strings"
	"testing"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/app"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/mcmp"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/datasource"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
	commonrunner "github.com/it-at-m/mcmp/mcmp-eai-common/pkg/runner"
	"github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/processor"
	"github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/source"
)

// stubConfig is the test double for AppConfig. Every field defaults to the zero
// value, so a test only sets what its path needs.
type stubConfig struct {
	general     commonrunner.GeneralConfig
	logging     logging.LogConfig
	mcmp        []mcmp.Config
	validateErr error
}

func (c stubConfig) General() commonrunner.GeneralConfig { return c.general }
func (c stubConfig) LoggingConfig() logging.LogConfig    { return c.logging }
func (c stubConfig) MCMPConfigs() []mcmp.Config          { return c.mcmp }
func (c stubConfig) ProcessorConfig() struct{}           { return struct{}{} }
func (c stubConfig) Validate() error                     { return c.validateErr }

// quietLogging is a valid logging config that writes nothing: Run creates a real
// logger, and tests should not pollute the output.
func quietLogging() logging.LogConfig {
	return logging.LogConfig{Level: logging.LevelError, Output: logging.OutputConsole, Format: logging.FormatPlain}
}

// keepGlobalLogger restores the stdlib logger that logging.SetupGlobalLogger
// redirects. Used by every test that gets past the validation.
//
// Like the runEAI seam (see swapRunEAI), this modifies process-global state and
// therefore conflicts with t.Parallel().
func keepGlobalLogger(t *testing.T) {
	t.Helper()
	previous := log.Writer()
	t.Cleanup(func() { log.SetOutput(previous) })
}

// swapRunEAI replaces the app.RunEAI seam for the duration of the test and restores
// the previous value afterwards.
//
// Tests using this helper must not call t.Parallel(): runEAI is a package-level
// variable, so a parallel test would swap it while another test is still running.
// keepGlobalLogger has the same constraint because it redirects the global stdlib
// logger. Run both sequentially or not at all.
func swapRunEAI(t *testing.T, fn runEAIFunc) {
	t.Helper()
	previous := runEAI
	runEAI = fn
	t.Cleanup(func() { runEAI = previous })
}

// validBackend builds an MCMP config that mcmp.NewClient accepts. mcmp documents
// that token acquisition is lazy, so client construction performs no network
// access; the only failure mode is an invalid configuration. The fields are set
// through selectors because the OAuth fields live in the embedded config.
func validBackend(endpoint string, discovery bool) mcmp.Config {
	var cfg mcmp.Config
	cfg.OAuthUrl = "https://keycloak.example.com/auth"
	cfg.OAuthRealm = "mcmp"
	cfg.OAuthClientId = "client"
	cfg.OAuthClientSecret = "secret"
	cfg.ApiEndpoint = endpoint
	cfg.DiscoveryBackend = discovery
	cfg.DatabaseServerEndpoint = "https://mcmp.example.com/api/databaseservers"
	return cfg
}

// panicSource documents that none of these tests may reach source creation.
func panicSource(
	_ struct{},
	_ *mcmp.Client,
	_ commonrunner.GeneralConfig,
	_ []datasource.SendTarget,
	_ logging.Logger,
) (app.DataSource[*processor.Export], error) {
	panic("source factory must not be called")
}

// TestMain replaces the single-instance lock for the whole package. Run takes it
// before the logger exists, so a test would otherwise create a real PID file under
// /var/run/user/<uid>.
func TestMain(m *testing.M) {
	acquireLock = func(string) (func(), error) { return func() {}, nil }
	os.Exit(m.Run())
}

func TestRun_RequiresTimeout(t *testing.T) {
	cfg := stubConfig{general: commonrunner.GeneralConfig{TimeoutSeconds: 0}}

	err := Run(context.Background(), "test", cfg, panicSource)
	if !errors.Is(err, commonrunner.ErrTimeoutRequired) {
		t.Fatalf("expected ErrTimeoutRequired, got %v", err)
	}
}

func TestRun_RejectsNegativeMaxWorkers(t *testing.T) {
	cfg := stubConfig{general: commonrunner.GeneralConfig{
		TimeoutSeconds: 60,
		MaxWorkers:     -1,
	}}

	err := Run(context.Background(), "test", cfg, panicSource)
	if !errors.Is(err, commonrunner.ErrNegativeMaxWorkers) {
		t.Fatalf("expected ErrNegativeMaxWorkers, got %v", err)
	}
}

// A database EAI needs exactly one discovery backend; without any backend the
// run must fail instead of silently analysing nothing.
func TestNewClients_RequiresDiscoveryBackend(t *testing.T) {
	_, _, err := newClients(context.Background(), nil, logging.NewNoOpLogger())
	if !errors.Is(err, ErrNoDiscoveryBackend) {
		t.Fatalf("expected ErrNoDiscoveryBackend, got %v", err)
	}
}

// A disabled backend must not become a send target - not even as discovery source.
func TestNewClients_SkipsDisabledBackends(t *testing.T) {
	disabled := false
	off := validBackend("https://disabled.example.com/api/import", true)
	off.Enabled = &disabled
	on := validBackend("https://mcmp.example.com/api/import", true)

	targets, discovery, err := newClients(context.Background(), []mcmp.Config{off, on}, logging.NewNoOpLogger())
	if err != nil {
		t.Fatalf("newClients: %v", err)
	}
	if len(targets) != 1 {
		t.Fatalf("expected exactly one target, got %d", len(targets))
	}
	if targets[0].Endpoint != on.ApiEndpoint {
		t.Errorf("Endpoint = %q, want %q", targets[0].Endpoint, on.ApiEndpoint)
	}
	if discovery == nil || !discovery.IsDiscoveryBackend() {
		t.Fatal("the enabled discovery backend must be selected")
	}
}

// Every enabled backend becomes a target, and the target keeps its endpoint.
func TestNewClients_KeepsEndpointMapping(t *testing.T) {
	first := validBackend("https://mcmp-a.example.com/api/import", false)
	second := validBackend("https://mcmp-b.example.com/api/import", true)

	targets, discovery, err := newClients(context.Background(), []mcmp.Config{first, second}, logging.NewNoOpLogger())
	if err != nil {
		t.Fatalf("newClients: %v", err)
	}
	if len(targets) != 2 {
		t.Fatalf("expected 2 targets, got %d", len(targets))
	}
	for i, want := range []string{first.ApiEndpoint, second.ApiEndpoint} {
		if targets[i].Endpoint != want {
			t.Errorf("targets[%d].Endpoint = %q, want %q", i, targets[i].Endpoint, want)
		}
	}
	if discovery == nil {
		t.Fatal("no discovery backend selected")
	}
}

// Two discovery backends are a configuration error: the run would otherwise use an
// arbitrary one of them.
func TestNewClients_RejectsMultipleDiscoveryBackends(t *testing.T) {
	a := validBackend("https://a.example.com/api/import", true)
	b := validBackend("https://b.example.com/api/import", true)

	_, _, err := newClients(context.Background(), []mcmp.Config{a, b}, logging.NewNoOpLogger())
	if err == nil || !strings.Contains(err.Error(), "already enabled") {
		t.Fatalf("expected a duplicate discovery backend error, got %v", err)
	}
}

// A broken backend must be reported with index and endpoint instead of being
// dropped, because that would silently lose all its exports.
func TestNewClients_ReportsInvalidBackend(t *testing.T) {
	bad := validBackend("", true) // empty API endpoint

	targets, discovery, err := newClients(context.Background(), []mcmp.Config{bad}, logging.NewNoOpLogger())
	if err == nil || !strings.Contains(err.Error(), "MCMP backend #0") {
		t.Fatalf("expected an error naming the backend, got %v", err)
	}
	if targets != nil || discovery != nil {
		t.Error("a failed client must not produce targets or a discovery backend")
	}
}

// --- Run validation order -------------------------------------------------

func TestRun_RejectsInvalidLoggingConfig(t *testing.T) {
	cfg := stubConfig{
		general: commonrunner.GeneralConfig{TimeoutSeconds: 60},
		logging: logging.LogConfig{Format: "jsno"},
	}

	err := Run(context.Background(), "test", cfg, panicSource)
	if err == nil || !strings.Contains(err.Error(), "invalid logging configuration") {
		t.Fatalf("expected a logging configuration error, got %v", err)
	}
}

func TestRun_RejectsInvalidAppConfig(t *testing.T) {
	cfg := stubConfig{
		general:     commonrunner.GeneralConfig{TimeoutSeconds: 60},
		logging:     quietLogging(),
		validateErr: errors.New("PROCESSOR: User is required"),
	}

	err := Run(context.Background(), "test", cfg, panicSource)
	if err == nil || !strings.Contains(err.Error(), "invalid configuration") {
		t.Fatalf("expected a configuration error, got %v", err)
	}
}

// SetupGlobalLogger redirects the global stdlib logger, so it must not run before
// the configuration was accepted.
func TestRun_DoesNotTouchGlobalLoggerOnInvalidConfig(t *testing.T) {
	previous := log.Writer()
	cfg := stubConfig{
		general: commonrunner.GeneralConfig{TimeoutSeconds: 60},
		logging: logging.LogConfig{Format: "jsno"},
	}

	if err := Run(context.Background(), "test", cfg, panicSource); err == nil {
		t.Fatal("expected an error")
	}
	if log.Writer() != previous {
		t.Error("the global logger must not be redirected for an invalid config")
	}
}

// Configured logging but no backend: the run must fail before the source factory.
func TestRun_PropagatesMissingDiscoveryBackend(t *testing.T) {
	keepGlobalLogger(t)
	cfg := stubConfig{
		general: commonrunner.GeneralConfig{TimeoutSeconds: 60},
		logging: quietLogging(),
	}

	err := Run(context.Background(), "test", cfg, panicSource)
	if !errors.Is(err, ErrNoDiscoveryBackend) {
		t.Fatalf("expected ErrNoDiscoveryBackend, got %v", err)
	}
}

// The source factory receives the discovery client and every send target; a
// factory error must abort the run.
func TestRun_PropagatesSourceError(t *testing.T) {
	keepGlobalLogger(t)
	wantErr := errors.New("cannot build source")
	cfg := stubConfig{
		general: commonrunner.GeneralConfig{TimeoutSeconds: 60},
		logging: quietLogging(),
		mcmp:    []mcmp.Config{validBackend("https://mcmp.example.com/api/import", true)},
	}

	var gotDiscovery *mcmp.Client
	var gotTargets []datasource.SendTarget
	failingSource := func(
		_ struct{}, discovery *mcmp.Client, _ commonrunner.GeneralConfig,
		targets []datasource.SendTarget, _ logging.Logger,
	) (app.DataSource[*processor.Export], error) {
		gotDiscovery, gotTargets = discovery, targets
		return nil, wantErr
	}

	err := Run(context.Background(), "test", cfg, failingSource)
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
	if gotDiscovery == nil || !gotDiscovery.IsDiscoveryBackend() {
		t.Error("the factory must receive the discovery backend")
	}
	if len(gotTargets) != 1 || gotTargets[0].Endpoint != cfg.mcmp[0].ApiEndpoint {
		t.Errorf("unexpected targets: %+v", gotTargets)
	}
}

// --- Run success path -----------------------------------------------------

// newTestSource builds a real data source for the source factory. Stubbing
// app.DataSource by hand would duplicate an interface owned by the common package.
func newTestSource() (app.DataSource[*processor.Export], error) {
	return source.NewDatabaseSource[*processor.Export]("test", "", nil, nil, nil), nil
}

// Without the runEAI seam this path was unreachable: no test ever let Run finish.
func TestRun_HappyPath(t *testing.T) {
	keepGlobalLogger(t)

	var gotEAIConfig app.EAIConfig
	var gotSources int
	swapRunEAI(t, func(_ context.Context, cfg app.EAIConfig, sources []app.DataSource[*processor.Export], _ *logging.StructuredLogger) error {
		gotEAIConfig = cfg
		gotSources = len(sources)
		return nil
	})

	cfg := stubConfig{
		general: commonrunner.GeneralConfig{TimeoutSeconds: 60, MaxWorkers: 3},
		logging: quietLogging(),
		mcmp:    []mcmp.Config{validBackend("https://mcmp.example.com/api/import", true)},
	}

	if err := Run(context.Background(), "mcmp-eai-db-test", cfg, func(
		_ struct{}, _ *mcmp.Client, _ commonrunner.GeneralConfig,
		_ []datasource.SendTarget, _ logging.Logger,
	) (app.DataSource[*processor.Export], error) {
		return newTestSource()
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if gotEAIConfig.AppName != "mcmp-eai-db-test" {
		t.Errorf("AppName = %q, want mcmp-eai-db-test", gotEAIConfig.AppName)
	}
	if gotEAIConfig.MaxWorkers != 3 {
		t.Errorf("MaxWorkers = %d, want the configured 3", gotEAIConfig.MaxWorkers)
	}
	// Regression: Run holds the lock itself, so RunEAI must not acquire it again.
	// Passing general.IsLockEnabled() here made every DB EAI fail with
	// ErrAlreadyRunning against its own PID.
	if gotEAIConfig.LockEnabled {
		t.Error("RunEAI must not acquire the lock a second time")
	}
	// A database EAI always exports exactly one aggregated document.
	if gotSources != 1 {
		t.Errorf("RunEAI got %d data sources, want exactly 1", gotSources)
	}
}

func TestRun_PropagatesRunEAIError(t *testing.T) {
	keepGlobalLogger(t)

	wantErr := errors.New("lock could not be acquired")
	swapRunEAI(t, func(context.Context, app.EAIConfig, []app.DataSource[*processor.Export], *logging.StructuredLogger) error {
		return wantErr
	})

	cfg := stubConfig{
		general: commonrunner.GeneralConfig{TimeoutSeconds: 60},
		logging: quietLogging(),
		mcmp:    []mcmp.Config{validBackend("https://mcmp.example.com/api/import", true)},
	}

	err := Run(context.Background(), "test", cfg, func(
		_ struct{}, _ *mcmp.Client, _ commonrunner.GeneralConfig,
		_ []datasource.SendTarget, _ logging.Logger,
	) (app.DataSource[*processor.Export], error) {
		return newTestSource()
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
}
