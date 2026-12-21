package datasource

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
)

type testData struct {
	Value string `json:"value"`
}

// recordingSender counts calls and optionally fails, simulating a backend
// that is unreachable (e.g. during a deployment).
type recordingSender struct {
	calls atomic.Int32
	err   error
}

func (s *recordingSender) SendJSON(_ context.Context, _ string, _ []byte) error {
	s.calls.Add(1)
	return s.err
}

func newTestSource(t *testing.T, targets []SendTarget) *JsonFileSource[*testData] {
	t.Helper()
	return &JsonFileSource[*testData]{
		Hostname:       "test",
		Enabled:        true,
		ExportFilename: filepath.Join(t.TempDir(), "export.json"),
		Fetcher: func(_ context.Context) (*testData, error) {
			return &testData{Value: "hello"}, nil
		},
		Logger:  logging.NewNoOpLogger(),
		Targets: targets,
	}
}

// A failing backend must not abort the run: the file is written, the healthy
// backend receives the payload, and ProcessData returns nil.
func TestJsonFileSource_ProcessData_ToleratesSendErrors(t *testing.T) {
	failing := &recordingSender{err: errors.New("backend down")}
	healthy := &recordingSender{}

	src := newTestSource(t, []SendTarget{
		{Sender: failing, Endpoint: "https://backend-a"},
		{Sender: healthy, Endpoint: "https://backend-b"},
	})

	if err := src.ProcessData(context.Background(), &testData{Value: "hello"}); err != nil {
		t.Fatalf("ProcessData must not fail on delivery errors, got: %v", err)
	}

	if got := failing.calls.Load(); got != 1 {
		t.Errorf("failing sender called %d times, want 1", got)
	}
	if got := healthy.calls.Load(); got != 1 {
		t.Errorf("healthy sender called %d times, want 1", got)
	}

	if _, err := os.Stat(src.ExportFilename); err != nil {
		t.Errorf("export file was not written: %v", err)
	}
}

// Even if every backend is down, the payload is persisted and the run succeeds.
func TestJsonFileSource_ProcessData_AllBackendsDown(t *testing.T) {
	first := &recordingSender{err: errors.New("backend down")}
	second := &recordingSender{err: errors.New("backend down")}

	src := newTestSource(t, []SendTarget{
		{Sender: first, Endpoint: "https://backend-a"},
		{Sender: second, Endpoint: "https://backend-b"},
	})

	if err := src.ProcessData(context.Background(), &testData{Value: "hello"}); err != nil {
		t.Fatalf("ProcessData must not fail when all backends are down, got: %v", err)
	}
	if _, err := os.Stat(src.ExportFilename); err != nil {
		t.Errorf("export file was not written: %v", err)
	}
}

// Without targets the payload is still written to disk.
func TestJsonFileSource_ProcessData_NoTargets(t *testing.T) {
	src := newTestSource(t, nil)

	if err := src.ProcessData(context.Background(), &testData{Value: "hello"}); err != nil {
		t.Fatalf("ProcessData must not fail without targets, got: %v", err)
	}
	if _, err := os.Stat(src.ExportFilename); err != nil {
		t.Errorf("export file was not written: %v", err)
	}
}

// Incomplete targets are skipped instead of panicking.
func TestJsonFileSource_ProcessData_SkipsIncompleteTargets(t *testing.T) {
	withoutEndpoint := &recordingSender{}
	healthy := &recordingSender{}

	src := newTestSource(t, []SendTarget{
		{Sender: nil, Endpoint: "https://backend-a"},
		{Sender: withoutEndpoint, Endpoint: ""},
		{Sender: healthy, Endpoint: "https://backend-c"},
	})

	if err := src.ProcessData(context.Background(), &testData{Value: "hello"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := withoutEndpoint.calls.Load(); got != 0 {
		t.Errorf("sender without endpoint must not be called, got %d calls", got)
	}
	if got := healthy.calls.Load(); got != 1 {
		t.Errorf("healthy sender called %d times, want 1", got)
	}
}

func TestJsonFileSource_FetchData_WithoutFetcher(t *testing.T) {
	src := &JsonFileSource[*testData]{}

	if _, err := src.FetchData(context.Background()); err == nil {
		t.Fatal("expected an error when no fetcher is configured")
	}
}
