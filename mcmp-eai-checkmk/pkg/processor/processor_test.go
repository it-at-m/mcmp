package processor

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/it-at-m/mcmp/mcmp-eai-checkmk/pkg/client/checkmk"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
)

// fakeFetcher replaces the CheckMK client. It returns canned items, so the
// aggregation and the ordering can be tested without an HTTP server.
type fakeFetcher struct {
	items []checkmk.PerformanceItem
	err   error
}

func (f fakeFetcher) FetchPerformanceData(context.Context) ([]checkmk.PerformanceItem, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.items, nil
}

// perfItem keeps the Extensions nesting out of the individual tests.
func perfItem(host, description string, data map[string]float64) checkmk.PerformanceItem {
	return checkmk.PerformanceItem{Extensions: checkmk.Extensions{
		HostName:        host,
		Description:     description,
		PerformanceData: data,
	}}
}

func cpuItem(host string, util float64) checkmk.PerformanceItem {
	return perfItem(host, descriptionCPU, map[string]float64{"util": util})
}

func memItem(host string, percent float64) checkmk.PerformanceItem {
	return perfItem(host, descriptionMemory, map[string]float64{"mem_used_percent": percent})
}

func filesystemItem(host, path string, size, free float64) checkmk.PerformanceItem {
	// The client builds the description as "Filesystem <mount point>".
	return perfItem(host, "Filesystem "+path, map[string]float64{
		"fs_size": size,
		"fs_free": free,
	})
}

func pathsOf(metrics []FilesystemMetrics) []string {
	paths := make([]string, 0, len(metrics))
	for _, m := range metrics {
		paths = append(paths, m.Path)
	}
	return paths
}

func newTestProcessor(fetcher performanceFetcher) *Processor {
	return newProcessor(fetcher, logging.NewNoOpLogger())
}

// --- constructor ----------------------------------------------------------

func TestNewProcessor_RejectsNilClient(t *testing.T) {
	if _, err := NewProcessor(nil, nil); !errors.Is(err, ErrNilClient) {
		t.Fatalf("expected ErrNilClient, got %v", err)
	}
}

func TestNewProcessor_DefaultsLogger(t *testing.T) {
	// AggregateData logs every skipped item, so logger must never stay nil.
	if got := newProcessor(fakeFetcher{}, nil); got.logger == nil {
		t.Fatal("a nil logger must be replaced by a no-op logger")
	}
}

// --- aggregation ----------------------------------------------------------

func TestAggregateData_CombinesMetricsPerHost(t *testing.T) {
	processor := newTestProcessor(fakeFetcher{items: []checkmk.PerformanceItem{
		cpuItem("host-a", 42.5),
		memItem("host-a", 61),
		filesystemItem("host-a", "/", 100, 20),
		cpuItem("host-b", 7),
	}})

	data, err := processor.AggregateData(context.Background())
	if err != nil {
		t.Fatalf("AggregateData: %v", err)
	}

	if len(data.Hosts) != 2 {
		t.Fatalf("expected 2 hosts, got %d", len(data.Hosts))
	}

	a := data.Hosts["host-a"]
	if a.CPUUtil != 42.5 || a.MemUsedPercent != 61 {
		t.Errorf("host-a cpu/mem = %v/%v, want 42.5/61", a.CPUUtil, a.MemUsedPercent)
	}
	if len(a.FilesystemMetrics) != 1 {
		t.Fatalf("expected 1 filesystem, got %d", len(a.FilesystemMetrics))
	}
	if fs := a.FilesystemMetrics[0]; fs.Size != 100 || fs.Free != 20 {
		t.Errorf("filesystem = %+v, want size 100 and free 20", fs)
	}

	b := data.Hosts["host-b"]
	if b.CPUUtil != 7 {
		t.Errorf("host-b cpu = %v, want 7", b.CPUUtil)
	}
	if len(b.FilesystemMetrics) != 0 {
		t.Errorf("host-b must not report filesystems, got %+v", b.FilesystemMetrics)
	}
}

// The main contract of the processor: the filesystem metrics of every host are
// ordered by path, independent of the order the CheckMK API returns them in.
func TestAggregateData_SortsFilesystemMetricsByPath(t *testing.T) {
	processor := newTestProcessor(fakeFetcher{items: []checkmk.PerformanceItem{
		filesystemItem("host-a", "/var", 40, 4),
		filesystemItem("host-a", "/home", 100, 50),
		filesystemItem("host-a", "/", 20, 2),
		filesystemItem("host-a", "/boot", 1, 0),
		filesystemItem("host-b", "/srv", 10, 1),
		filesystemItem("host-b", "/etc", 5, 0),
	}})

	data, err := processor.AggregateData(context.Background())
	if err != nil {
		t.Fatalf("AggregateData: %v", err)
	}

	want := map[string][]string{
		"host-a": {"/", "/boot", "/home", "/var"},
		"host-b": {"/etc", "/srv"},
	}
	for host, wantPaths := range want {
		if got := pathsOf(data.Hosts[host].FilesystemMetrics); !slices.Equal(got, wantPaths) {
			t.Errorf("%s paths = %v, want %v", host, got, wantPaths)
		}
	}
}

// Regression: the first implementation sorted inside the aggregation loop, so a
// trailing item that was skipped (empty hostname, unknown description) left the
// filesystem metrics unsorted.
func TestAggregateData_SortsAfterSkippedTrailingItem(t *testing.T) {
	processor := newTestProcessor(fakeFetcher{items: []checkmk.PerformanceItem{
		filesystemItem("host-a", "/var", 40, 4),
		filesystemItem("host-a", "/", 20, 2),
		// An item without a hostname is skipped before the booking.
		cpuItem("", 1),
		// A description that is neither CPU, memory nor a filesystem is skipped too.
		perfItem("host-a", "Uptime", map[string]float64{}),
	}})

	data, err := processor.AggregateData(context.Background())
	if err != nil {
		t.Fatalf("AggregateData: %v", err)
	}

	want := []string{"/", "/var"}
	if got := pathsOf(data.Hosts["host-a"].FilesystemMetrics); !slices.Equal(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}
}

// The sort is stable, so two entries with the same mount point keep the order of
// the API response.
func TestAggregateData_KeepsAPIOrderForEqualPaths(t *testing.T) {
	processor := newTestProcessor(fakeFetcher{items: []checkmk.PerformanceItem{
		filesystemItem("host-a", "/data", 10, 1),
		filesystemItem("host-a", "/data", 20, 2),
	}})

	data, err := processor.AggregateData(context.Background())
	if err != nil {
		t.Fatalf("AggregateData: %v", err)
	}

	metrics := data.Hosts["host-a"].FilesystemMetrics
	if len(metrics) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(metrics))
	}
	if metrics[0].Size != 10 || metrics[1].Size != 20 {
		t.Errorf("equal paths must keep the API order, got sizes %v and %v",
			metrics[0].Size, metrics[1].Size)
	}
}

func TestAggregateData_IgnoresNegativeValues(t *testing.T) {
	processor := newTestProcessor(fakeFetcher{items: []checkmk.PerformanceItem{
		cpuItem("host-a", -1),
		memItem("host-a", -5),
	}})

	data, err := processor.AggregateData(context.Background())
	if err != nil {
		t.Fatalf("AggregateData: %v", err)
	}

	if got := data.Hosts["host-a"]; got.CPUUtil != 0 || got.MemUsedPercent != 0 {
		t.Errorf("negative values must be ignored, got %+v", got)
	}
}

func TestAggregateData_WrapsFetcherError(t *testing.T) {
	wantErr := errors.New("checkmk unreachable")
	processor := newTestProcessor(fakeFetcher{err: wantErr})

	if _, err := processor.AggregateData(context.Background()); !errors.Is(err, wantErr) {
		t.Fatalf("expected the fetcher error to be wrapped, got %v", err)
	}
}

// --- sortAggregatedData ---------------------------------------------------

func TestSortAggregatedData_NilAndShortSlices(t *testing.T) {
	sortAggregatedData(nil) // must not panic

	data := &CheckmkAggregatedData{Hosts: map[string]HostMetrics{
		"empty":  {},
		"single": {FilesystemMetrics: []FilesystemMetrics{{Path: "/"}}},
	}}
	sortAggregatedData(data)

	if len(data.Hosts["empty"].FilesystemMetrics) != 0 {
		t.Error("an empty host must stay empty")
	}
	if got, want := pathsOf(data.Hosts["single"].FilesystemMetrics), []string{"/"}; !slices.Equal(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}
}
