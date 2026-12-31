package processor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	awx "github.com/euerla/goawx/client"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/app"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
)

// The export is delivered to MCMP, which relies on the metadata holder
// interface and on the JSON field names asserted further down.
var _ app.MetadataHolder = (*AWXExport)(nil)

// testCreated is the creation timestamp of every fake AWX host.
const testCreated = "2024-05-06T07:08:09Z"

// maxFakeRequests bounds how often the fake AWX API answers for one inventory.
// A client that ignores the page parameter would otherwise loop forever.
const maxFakeRequests = 5

// validConfig returns a configuration that passes Validate.
func validConfig() Config {
	return Config{
		Enabled:                           true,
		Username:                          "user",
		Password:                          "secret",
		ApiEndpoint:                       "https://awx.example.com",
		LinuxRootPermitsInventoryId:       1,
		WindowsAdminPermitsInventoryId:    2,
		WindowsMaintenanceModeInventoryId: 3,
	}
}

func TestConfig_IsEnabled(t *testing.T) {
	if (Config{}).IsEnabled() {
		t.Fatal("an empty configuration must be disabled")
	}
	if !validConfig().IsEnabled() {
		t.Fatal("expected the configuration to be enabled")
	}
}

func TestConfig_Validate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
		want   error
	}{
		{name: "valid", mutate: func(*Config) {}},
		{
			name: "disabled entries are not validated",
			mutate: func(c *Config) {
				c.Enabled = false
				c.Username = ""
				c.Password = ""
				c.ApiEndpoint = ""
				c.LinuxRootPermitsInventoryId = 0
			},
		},
		{
			name:   "missing username",
			mutate: func(c *Config) { c.Username = "" },
			want:   ErrUsernameRequired,
		},
		{
			name:   "missing password",
			mutate: func(c *Config) { c.Password = "" },
			want:   ErrPasswordRequired,
		},
		{
			name:   "missing api endpoint",
			mutate: func(c *Config) { c.ApiEndpoint = "" },
			want:   ErrApiEndpointRequired,
		},
		{
			name:   "invalid linux inventory id",
			mutate: func(c *Config) { c.LinuxRootPermitsInventoryId = 0 },
			want:   ErrInventoryIdRequired,
		},
		{
			name:   "invalid windows admin inventory id",
			mutate: func(c *Config) { c.WindowsAdminPermitsInventoryId = -1 },
			want:   ErrInventoryIdRequired,
		},
		{
			name:   "invalid maintenance inventory id",
			mutate: func(c *Config) { c.WindowsMaintenanceModeInventoryId = 0 },
			want:   ErrInventoryIdRequired,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			tt.mutate(&cfg)

			err := cfg.Validate()
			if tt.want == nil {
				if err != nil {
					t.Fatalf("Validate() = %v, want no error", err)
				}
				return
			}
			if !errors.Is(err, tt.want) {
				t.Fatalf("Validate() = %v, want %v", err, tt.want)
			}
		})
	}
}

// The endpoint is used as a key for the export filename and in log messages, so
// surrounding whitespace and a trailing slash must not survive.
func TestNewProcessor_TrimsApiEndpoint(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	cfg := validConfig()
	cfg.ApiEndpoint = "  " + srv.URL + "/  "

	proc, err := NewProcessor(cfg, logging.NewNoOpLogger())
	if err != nil {
		t.Fatalf("NewProcessor() failed: %v", err)
	}
	if proc.cfg.ApiEndpoint != srv.URL {
		t.Fatalf("ApiEndpoint = %q, want %q", proc.cfg.ApiEndpoint, srv.URL)
	}
	if proc.client == nil {
		t.Fatal("expected an AWX client to be created")
	}
}

// A rejected client construction must be reported, not swallowed: the caller
// (newAWXSource) turns it into a setup error for this source.
func TestNewProcessor_ReportsClientError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()

	cfg := validConfig()
	cfg.ApiEndpoint = srv.URL

	if _, err := NewProcessor(cfg, logging.NewNoOpLogger()); err == nil {
		t.Fatal("expected an error when the AWX API rejects the client")
	}
}

// hostPayload builds the AWX API representation of a host. Going through JSON
// keeps the tests independent of the field names of the goawx types.
func hostPayload(t *testing.T, vars map[string]any) map[string]any {
	t.Helper()

	rawVars, err := json.Marshal(vars)
	if err != nil {
		t.Fatalf("failed to marshal host variables: %v", err)
	}

	return map[string]any{
		"id":        1,
		"created":   testCreated,
		"variables": string(rawVars),
	}
}

func hostFromPayload(t *testing.T, payload map[string]any) *awx.Host {
	t.Helper()

	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("failed to marshal test host: %v", err)
	}

	var host awx.Host
	if err := json.Unmarshal(raw, &host); err != nil {
		t.Fatalf("failed to decode test host: %v", err)
	}
	return &host
}

func testAWXHost(t *testing.T, vars map[string]any) *awx.Host {
	t.Helper()
	return hostFromPayload(t, hostPayload(t, vars))
}

// hostVars returns variables of a complete host.
func hostVars(fqdn string) map[string]any {
	return map[string]any{
		"fqdn":        fqdn,
		"user":        "user",
		"valid_until": "2025-01-01",
	}
}

func TestProcessor_ProcessHosts_FiltersIncompleteHosts(t *testing.T) {
	hosts := []*awx.Host{
		nil,
		testAWXHost(t, nil), // no variables at all
		testAWXHost(t, map[string]any{"user": "alice", "valid_until": "2025-01-01"}),
		testAWXHost(t, map[string]any{"fqdn": "a.example.com", "valid_until": "2025-01-01"}),
		testAWXHost(t, map[string]any{"fqdn": "b.example.com", "user": "bob"}),
		testAWXHost(t, hostVars("c.example.com")),
	}

	var target []InventoryHost
	proc := &Processor{logger: logging.NewNoOpLogger()}
	proc.processHosts(hosts, &target, "Linux Root Permits")

	if len(target) != 1 {
		t.Fatalf("expected 1 host, got %d: %+v", len(target), target)
	}
	if target[0].FQDN != "c.example.com" || target[0].User != "user" || target[0].ValidUntil != "2025-01-01" {
		t.Fatalf("unexpected host: %+v", target[0])
	}

	wantCreated, err := time.Parse(time.RFC3339, testCreated)
	if err != nil {
		t.Fatalf("failed to parse the expected timestamp: %v", err)
	}
	if !target[0].Created.Equal(wantCreated) {
		t.Fatalf("Created = %v, want %v", target[0].Created, wantCreated)
	}
}

// Old inventories only carry requester_username; a "user" value of a different
// type must also fall back instead of being dropped.
func TestProcessor_ProcessHosts_UsesRequesterUsernameFallback(t *testing.T) {
	hosts := []*awx.Host{
		testAWXHost(t, map[string]any{
			"fqdn":               "a.example.com",
			"requester_username": "fallback",
			"valid_until":        "2025-01-01",
		}),
		testAWXHost(t, map[string]any{
			"fqdn":               "b.example.com",
			"user":               42,
			"requester_username": "fallback",
			"valid_until":        "2025-01-01",
		}),
	}

	var target []InventoryHost
	proc := &Processor{logger: logging.NewNoOpLogger()}
	proc.processHosts(hosts, &target, "Linux Root Permits")

	if len(target) != 2 {
		t.Fatalf("expected 2 hosts, got %d", len(target))
	}
	for _, host := range target {
		if host.User != "fallback" {
			t.Fatalf("%s: User = %q, want %q", host.FQDN, host.User, "fallback")
		}
	}
}

func TestProcessor_ProcessHosts_SortsCaseInsensitivelyThenExactly(t *testing.T) {
	hosts := []*awx.Host{
		testAWXHost(t, hostVars("delta.example.com")),
		testAWXHost(t, hostVars("Alpha.example.com")),
		testAWXHost(t, hostVars("beta.example.com")),
		testAWXHost(t, hostVars("alpha.example.com")),
	}

	var target []InventoryHost
	proc := &Processor{logger: logging.NewNoOpLogger()}
	proc.processHosts(hosts, &target, "Linux Root Permits")

	want := []string{"Alpha.example.com", "alpha.example.com", "beta.example.com", "delta.example.com"}
	if len(target) != len(want) {
		t.Fatalf("expected %d hosts, got %d", len(want), len(target))
	}
	for i, fqdn := range want {
		if target[i].FQDN != fqdn {
			t.Fatalf("position %d: got %q, want %q", i, target[i].FQDN, fqdn)
		}
	}
}

func TestProcessor_ProcessHosts_AppendsToExistingTarget(t *testing.T) {
	target := []InventoryHost{{FQDN: "existing.example.com"}}

	proc := &Processor{logger: logging.NewNoOpLogger()}
	proc.processHosts([]*awx.Host{testAWXHost(t, hostVars("new.example.com"))}, &target, "Linux Root Permits")

	if len(target) != 2 {
		t.Fatalf("expected 2 hosts, got %d", len(target))
	}
}

func TestAWXExport_JSONContract(t *testing.T) {
	created := time.Date(2024, 5, 6, 7, 8, 9, 0, time.UTC)

	export := &AWXExport{
		LinuxHosts: []InventoryHost{
			{Created: created, FQDN: "linux.example.com", User: "alice", ValidUntil: "2025-01-01"},
		},
		WindowsHosts:                []InventoryHost{},
		WindowsMaintenanceModeHosts: []InventoryHost{},
	}
	export.SetEaiMetadata(app.NewEaiMetadata("mcmp-eai-awx", created))

	if got := export.GetEaiMetadata().Name; got != "mcmp-eai-awx" {
		t.Fatalf("GetEaiMetadata().Name = %q, want %q", got, "mcmp-eai-awx")
	}

	raw, err := json.Marshal(export)
	if err != nil {
		t.Fatalf("failed to marshal the export: %v", err)
	}

	var decoded struct {
		Metadata                    map[string]any   `json:"metadata"`
		LinuxHosts                  []map[string]any `json:"linux_hosts"`
		WindowsHosts                []any            `json:"windows_hosts"`
		WindowsMaintenanceModeHosts []any            `json:"windows_maintenance_mode_hosts"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("failed to unmarshal the export: %v", err)
	}

	if decoded.Metadata["name"] != "mcmp-eai-awx" {
		t.Fatalf("metadata.name = %v, want %q", decoded.Metadata["name"], "mcmp-eai-awx")
	}
	if len(decoded.LinuxHosts) != 1 {
		t.Fatalf("expected 1 Linux host, got %d", len(decoded.LinuxHosts))
	}
	for _, key := range []string{"created", "fqdn", "user", "valid_until"} {
		if _, ok := decoded.LinuxHosts[0][key]; !ok {
			t.Errorf("linux host is missing the field %q", key)
		}
	}
	// Empty inventories must be delivered as [] and not as null, so MCMP can
	// distinguish "no hosts" from "not reported".
	if decoded.WindowsHosts == nil {
		t.Error("windows_hosts must be an empty array, not null")
	}
	if decoded.WindowsMaintenanceModeHosts == nil {
		t.Error("windows_maintenance_mode_hosts must be an empty array, not null")
	}
}

// A cancelled context must abort before the first AWX request; the client is
// therefore not needed here.
func TestProcessor_Fetch_CanceledContext(t *testing.T) {
	proc := &Processor{logger: logging.NewNoOpLogger()}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := proc.Fetch(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

// inventoryIDForRequest extracts the inventory of an AWX host list request. The
// primary route is /api/v2/inventories/<id>/hosts/; the query parameter is only
// a fallback so the fake keeps working if the client changes its URL layout.
func inventoryIDForRequest(r *http.Request) (string, bool) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	for i := 0; i+2 < len(parts); i++ {
		if parts[i] == "inventories" && parts[i+2] == "hosts" {
			return parts[i+1], true
		}
	}
	if id := r.URL.Query().Get("inventory"); id != "" {
		return id, true
	}
	return "", false
}

// genericAWXDocument answers every request the fake does not model - above all
// the version and ping probes awx.NewAWX issues while the client is constructed.
// It combines the fields of the AWX root, ping and an empty paginated result, so
// it decodes successfully regardless of which of them the client expects.
const genericAWXDocument = `{"version":"24.6.1","ping":"pong","active_node":"awx",` +
	`"count":0,"next":null,"previous":null,"results":[]}`

// fakeAWX serves the AWX host list API. All other routes are answered with
// genericAWXDocument; the requested paths are recorded so a failing test can
// name the routes this fake does not model.
type fakeAWX struct {
	*httptest.Server

	mu      sync.Mutex
	served  map[string]int
	unknown []string
}

func (f *fakeAWX) unknownPaths() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.unknown))
	copy(out, f.unknown)
	return out
}

// hint explains a host count mismatch: as soon as it is non-empty, the client
// queried the inventory hosts under a route this fake does not model.
func (f *fakeAWX) hint() string {
	paths := f.unknownPaths()
	if len(paths) == 0 {
		return ""
	}
	return fmt.Sprintf(" (the client requested unmodelled API paths: %s)", strings.Join(paths, ", "))
}

// newFakeAWX starts a fake that answers every inventory successfully. pages maps
// an inventory ID to its pages, each page being the list of hosts it contains.
func newFakeAWX(t *testing.T, pages map[string][][]map[string]any) *fakeAWX {
	t.Helper()
	return startFakeAWX(t, pages, nil, 0)
}

// failingAWX starts a fake that answers every hosts request of the given
// inventories with the given HTTP status.
func failingAWX(t *testing.T, pages map[string][][]map[string]any, failures map[string]int) *fakeAWX {
	t.Helper()
	return startFakeAWX(t, pages, failures, 0)
}

// countOverrideAWX starts a fake that reports the given count for every inventory
// instead of the number of hosts it actually serves. AWX reporting a larger total
// than it delivers is exactly the situation the mismatch warning exists for.
func countOverrideAWX(t *testing.T, pages map[string][][]map[string]any, count int) *fakeAWX {
	t.Helper()
	return startFakeAWX(t, pages, nil, count)
}

// startFakeAWX is the shared constructor of all fakes above.
func startFakeAWX(
	t *testing.T,
	pages map[string][][]map[string]any,
	failures map[string]int,
	countOverride int,
) *fakeAWX {
	t.Helper()

	fake := &fakeAWX{served: map[string]int{}}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		inventoryID, ok := inventoryIDForRequest(r)
		if !ok {
			fake.mu.Lock()
			fake.unknown = append(fake.unknown, r.Method+" "+r.URL.Path)
			fake.mu.Unlock()
			_, _ = w.Write([]byte(genericAWXDocument))
			return
		}

		if status, ok := failures[inventoryID]; ok {
			// Fetch must wrap this into an inventory specific error instead of
			// returning an empty inventory.
			http.Error(w, "inventory unavailable", status)
			return
		}

		page := 1
		if raw := r.URL.Query().Get("page"); raw != "" {
			parsed, err := strconv.Atoi(raw)
			if err != nil {
				http.Error(w, "invalid page parameter", http.StatusBadRequest)
				return
			}
			page = parsed
		}

		fake.mu.Lock()
		fake.served[inventoryID]++
		attempts := fake.served[inventoryID]
		fake.mu.Unlock()

		inventoryPages := pages[inventoryID]
		total := 0
		for _, p := range inventoryPages {
			total += len(p)
		}
		if countOverride > 0 {
			total = countOverride
		}

		results := []map[string]any{}
		if page >= 1 && page <= len(inventoryPages) {
			results = inventoryPages[page-1]
		}

		var next any
		if page < len(inventoryPages) {
			// Shaped like the real AWX response, so it also works if the client
			// resolves the next link on its own instead of trusting the page
			// parameter.
			next = fmt.Sprintf("%s/api/v2/inventories/%s/hosts/?page=%d", fake.Server.URL, inventoryID, page+1)
		}

		// Safety net: a client that ignores the page parameter would loop
		// forever and hang the test instead of failing it.
		if attempts > maxFakeRequests {
			next = nil
			results = []map[string]any{}
		}

		_ = json.NewEncoder(w).Encode(map[string]any{
			"count":    total,
			"next":     next,
			"previous": nil,
			"results":  results,
		})
	})

	fake.Server = httptest.NewServer(handler)
	t.Cleanup(fake.Close)

	return fake
}

func newTestProcessor(t *testing.T, endpoint string) *Processor {
	t.Helper()
	return newTestProcessorWithLogger(t, endpoint, logging.NewNoOpLogger())
}

// newTestProcessorWithLogger allows asserting on the processor's log output.
func newTestProcessorWithLogger(t *testing.T, endpoint string, logger logging.Logger) *Processor {
	t.Helper()

	cfg := validConfig()
	cfg.ApiEndpoint = endpoint

	proc, err := NewProcessor(cfg, logger)
	if err != nil {
		t.Fatalf("NewProcessor() failed: %v", err)
	}
	return proc
}

func TestProcessor_Fetch_AggregatesInventories(t *testing.T) {
	srv := newFakeAWX(t, map[string][][]map[string]any{
		"1": {{
			hostPayload(t, hostVars("delta.example.com")),
			hostPayload(t, hostVars("Alpha.example.com")),
		}},
		"2": {{
			hostPayload(t, hostVars("win-b.example.com")),
		}},
		"3": {{
			hostPayload(t, hostVars("maint.example.com")),
		}},
	})

	proc := newTestProcessor(t, srv.URL)

	export, err := proc.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch() failed: %v", err)
	}

	if len(export.LinuxHosts) != 2 {
		t.Fatalf("expected 2 Linux hosts, got %d: %+v%s", len(export.LinuxHosts), export.LinuxHosts, srv.hint())
	}
	if export.LinuxHosts[0].FQDN != "Alpha.example.com" || export.LinuxHosts[1].FQDN != "delta.example.com" {
		t.Fatalf("unexpected Linux host order: %+v%s", export.LinuxHosts, srv.hint())
	}
	if len(export.WindowsHosts) != 1 || export.WindowsHosts[0].FQDN != "win-b.example.com" {
		t.Fatalf("unexpected Windows hosts: %+v%s", export.WindowsHosts, srv.hint())
	}
	if len(export.WindowsMaintenanceModeHosts) != 1 ||
		export.WindowsMaintenanceModeHosts[0].FQDN != "maint.example.com" {
		t.Fatalf("unexpected maintenance hosts: %+v%s", export.WindowsMaintenanceModeHosts, srv.hint())
	}
}

func TestProcessor_Fetch_FollowsPagination(t *testing.T) {
	srv := newFakeAWX(t, map[string][][]map[string]any{
		"1": {
			{hostPayload(t, hostVars("a.example.com"))},
			{hostPayload(t, hostVars("b.example.com"))},
		},
	})

	proc := newTestProcessor(t, srv.URL)

	export, err := proc.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch() failed: %v", err)
	}

	if len(export.LinuxHosts) != 2 {
		t.Fatalf("expected hosts of both pages, got %d: %+v%s", len(export.LinuxHosts), export.LinuxHosts, srv.hint())
	}
	if export.LinuxHosts[0].FQDN != "a.example.com" || export.LinuxHosts[1].FQDN != "b.example.com" {
		t.Fatalf("unexpected host order: %+v%s", export.LinuxHosts, srv.hint())
	}
}

// Every inventory is fetched separately, so a failure must be attributed to the
// inventory it happened in - otherwise an operator cannot tell whether Linux or
// one of the Windows inventories is broken.
func TestProcessor_Fetch_ReportsInventoryErrors(t *testing.T) {
	pages := map[string][][]map[string]any{
		"1": {{hostPayload(t, hostVars("linux.example.com"))}},
		"2": {{hostPayload(t, hostVars("win.example.com"))}},
		"3": {{hostPayload(t, hostVars("maint.example.com"))}},
	}

	tests := []struct {
		name      string
		inventory string
		want      string
	}{
		{"linux", "1", "failed to get Linux inventory"},
		{"windows admin", "2", "failed to get Windows admin inventory"},
		{"windows maintenance", "3", "failed to get Windows maintenance inventory"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := failingAWX(t, pages, map[string]int{tt.inventory: http.StatusInternalServerError})
			proc := newTestProcessor(t, srv.URL)

			export, err := proc.Fetch(context.Background())
			if err == nil {
				t.Fatalf("expected an error, got export %+v", export)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error %q does not name the failing inventory (%q)", err.Error(), tt.want)
			}
		})
	}
}

// AWX reporting more hosts than it actually delivers is a data problem, not a
// hard failure: the delivered hosts are still exported, but the mismatch is
// logged so it does not go unnoticed.
func TestProcessor_Fetch_WarnsOnHostCountMismatch(t *testing.T) {
	srv := countOverrideAWX(t, map[string][][]map[string]any{
		"1": {{hostPayload(t, hostVars("a.example.com"))}},
	}, 5)

	logger := &recordingLogger{}
	proc := newTestProcessorWithLogger(t, srv.URL, logger)

	export, err := proc.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch() failed: %v", err)
	}
	if len(export.LinuxHosts) != 1 {
		t.Fatalf("expected the delivered host, got %+v", export.LinuxHosts)
	}
	if !logger.hasWarning("Host count mismatch") {
		t.Fatalf("expected a mismatch warning, recorded warnings: %v", logger.warnings())
	}
}

// recordingLogger keeps the warnings emitted by the processor so tests can assert
// on conditions that are only logged instead of being returned as an error.
type recordingLogger struct {
	mu    sync.Mutex
	warns []string
}

var _ logging.Logger = (*recordingLogger)(nil)

func (l *recordingLogger) Printf(string, ...interface{})      {}
func (l *recordingLogger) Info(string, ...any)                {}
func (l *recordingLogger) Error(string, ...any)               {}
func (l *recordingLogger) Debug(string, ...any)               {}
func (l *recordingLogger) DebugPrintf(string, ...interface{}) {}

func (l *recordingLogger) Warn(msg string, _ ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.warns = append(l.warns, msg)
}

func (l *recordingLogger) warnings() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.warns...)
}

func (l *recordingLogger) hasWarning(substring string) bool {
	for _, msg := range l.warnings() {
		if strings.Contains(msg, substring) {
			return true
		}
	}
	return false
}
