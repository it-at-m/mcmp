package processor

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/app"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/foreman"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
)

func newTestProcessor() *Processor {
	return &Processor{logger: logging.NewNoOpLogger()}
}

// newForemanServer serves a minimal Foreman API. detailStatus allows simulating a
// detail endpoint that rejects a specific host, which is what the fallback path
// has to survive.
func newForemanServer(t *testing.T, hosts []foreman.Host, detailStatus map[int]int) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/api/hosts", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(foreman.HostResponse{Total: len(hosts), Results: hosts})
	})
	mux.HandleFunc("/api/hosts/", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/api/hosts/"))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if status, ok := detailStatus[id]; ok && status != 0 {
			w.WriteHeader(status)
			return
		}
		for _, host := range hosts {
			if host.ID == id {
				_ = json.NewEncoder(w).Encode(host)
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
	})

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func enabledConfig(endpoint string) Config {
	return Config{Enabled: true, Username: "u", Password: "p", ApiEndpoint: endpoint}
}

// --- configuration ---------------------------------------------------------

func TestConfig_Validate(t *testing.T) {
	tests := []struct {
		name    string
		config  Config
		wantErr error
	}{
		{
			name:   "disabled block is always valid",
			config: Config{Enabled: false},
		},
		{
			name:    "missing username",
			config:  Config{Enabled: true, Password: "p", ApiEndpoint: "https://foreman.example.com/api"},
			wantErr: ErrUsernameRequired,
		},
		{
			name:    "missing password",
			config:  Config{Enabled: true, Username: "u", ApiEndpoint: "https://foreman.example.com/api"},
			wantErr: ErrPasswordRequired,
		},
		{
			name:    "missing endpoint",
			config:  Config{Enabled: true, Username: "u", Password: "p"},
			wantErr: ErrApiEndpointRequired,
		},
		{
			name:   "valid",
			config: enabledConfig("https://foreman.example.com/api"),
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

func TestIsEnabled(t *testing.T) {
	if (Config{}).IsEnabled() {
		t.Fatal("a block without Enabled must be inactive")
	}
	if !(Config{Enabled: true}).IsEnabled() {
		t.Fatal("Enabled=true must be active")
	}
}

func TestNewProcessor_RequiresAnActiveInstance(t *testing.T) {
	if _, err := NewProcessor(nil, nil); !errors.Is(err, ErrNoActiveInstance) {
		t.Fatalf("expected ErrNoActiveInstance for an empty list, got %v", err)
	}

	if _, err := NewProcessor([]Config{{Enabled: false, ApiEndpoint: "https://foreman.example.com/api"}}, nil); !errors.Is(err, ErrNoActiveInstance) {
		t.Fatalf("expected ErrNoActiveInstance for disabled instances, got %v", err)
	}
}

// --- fetch -----------------------------------------------------------------

func TestFetch_AggregatesAllInstances(t *testing.T) {
	serverA := newForemanServer(t, []foreman.Host{
		{ID: 1, Name: "a1.example.com"},
		{ID: 2, Name: "a2.example.com"},
	}, nil)
	serverB := newForemanServer(t, []foreman.Host{
		{ID: 3, Name: "b1.example.com"},
	}, nil)

	proc, err := NewProcessor([]Config{
		enabledConfig(serverA.URL + "/api"),
		enabledConfig(serverB.URL + "/api"),
		{Enabled: false, ApiEndpoint: "https://disabled.invalid/api"},
	}, nil)
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}

	export, err := proc.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}

	if len(export.Hosts) != 3 {
		t.Fatalf("got %d hosts, want 3 (all instances in one document)", len(export.Hosts))
	}

	seen := make(map[int]bool, len(export.Hosts))
	for _, host := range export.Hosts {
		seen[host.ID] = true
		if host.Source == nil || *host.Source == "" {
			t.Errorf("host %d has no source", host.ID)
		}
	}
	for _, id := range []int{1, 2, 3} {
		if !seen[id] {
			t.Errorf("host %d is missing from the aggregated export", id)
		}
	}
}

func TestFetch_FallsBackWhenDetailRequestFails(t *testing.T) {
	server := newForemanServer(t, []foreman.Host{
		{ID: 1, Name: "ok.example.com"},
		{ID: 2, Name: "broken.example.com"},
	}, map[int]int{2: http.StatusBadRequest})

	proc, err := NewProcessor([]Config{enabledConfig(server.URL + "/api")}, nil)
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}

	export, err := proc.Fetch(context.Background())
	if err != nil {
		t.Fatalf("a failed detail request must not abort the run: %v", err)
	}
	if len(export.Hosts) != 2 {
		t.Fatalf("got %d hosts, want 2 (the broken host keeps its listing data)", len(export.Hosts))
	}

	var broken *Host
	for i := range export.Hosts {
		if export.Hosts[i].ID == 2 {
			broken = &export.Hosts[i]
		}
	}
	if broken == nil {
		t.Fatal("the host with the failed detail request is missing")
	}
	if broken.Name != "broken.example.com" {
		t.Fatalf("fallback lost the listing data: %+v", broken)
	}
}

func TestFetch_AbortsWhenListingFails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	t.Cleanup(server.Close)

	proc, err := NewProcessor([]Config{enabledConfig(server.URL + "/api")}, nil)
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}

	if _, err := proc.Fetch(context.Background()); err == nil {
		t.Fatal("a failed listing must abort the run instead of exporting a partial document")
	}
}

func TestFetch_EmptyInventory(t *testing.T) {
	server := newForemanServer(t, nil, nil)

	proc, err := NewProcessor([]Config{enabledConfig(server.URL + "/api")}, nil)
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}

	export, err := proc.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(export.Hosts) != 0 {
		t.Fatalf("expected no hosts, got %d", len(export.Hosts))
	}
}

func TestFilterVirtWhoHosts(t *testing.T) {
	hosts := []foreman.Host{
		{Name: "db01.example.com"},
		{Name: "virt-who-abc"},
		{Name: "VIRT-WHO-deadbeef"},
		{Name: "app01.example.com"},
	}

	filtered := filterVirtWhoHosts(hosts)
	if len(filtered) != 2 {
		t.Fatalf("got %d hosts, want 2", len(filtered))
	}
	for _, host := range filtered {
		if strings.HasPrefix(strings.ToLower(host.Name), "virt-who-") {
			t.Errorf("virt-who host %q survived the filter", host.Name)
		}
	}
}

// --- transformation --------------------------------------------------------

func TestTransformForemanHostToMCMP_SetsSource(t *testing.T) {
	host := newTestProcessor().transformForemanHostToMCMP(&foreman.Host{Name: "h"}, "foreman1.example.com")

	if host.Source == nil || *host.Source != "foreman1.example.com" {
		t.Fatalf("Source = %v, want foreman1.example.com", host.Source)
	}
}

func TestTransformForemanHostToMCMP_NilHost(t *testing.T) {
	// Host contains slices, so it is not comparable with ==. DeepEqual against the
	// zero value asserts that every field, including the slices, stays empty.
	if got := newTestProcessor().transformForemanHostToMCMP(nil, "any"); !reflect.DeepEqual(got, Host{}) {
		t.Fatalf("expected an empty host for nil input, got %+v", got)
	}
}

func TestTransformForemanHostToMCMP_MapsInterfaces(t *testing.T) {
	host := newTestProcessor().transformForemanHostToMCMP(&foreman.Host{
		Name: "db01.example.com",
		Interfaces: []foreman.Interface{
			{ID: 1, FQDN: "db01.example.com", Primary: true},
			{ID: 2, FQDN: "db01-bkp.example.com"},
		},
	}, "source")

	if len(host.Interfaces) != 2 {
		t.Fatalf("got %d interfaces, want 2", len(host.Interfaces))
	}
	if !host.Interfaces[0].Primary || host.Interfaces[0].FQDN != "db01.example.com" {
		t.Fatalf("interface was not mapped: %+v", host.Interfaces[0])
	}
}

func TestDetermineDatabaseAndOSType(t *testing.T) {
	tests := []struct {
		name     string
		hostname string
		family   string
		check    func(t *testing.T, h *Host)
	}{
		{
			name:     "oracle prefix",
			hostname: "dbd001",
			check: func(t *testing.T, h *Host) {
				if !h.OracleDB || !h.Linux {
					t.Fatalf("expected Oracle on Linux: %+v", h)
				}
			},
		},
		{
			name:     "mariadb prefix",
			hostname: "dad001",
			check: func(t *testing.T, h *Host) {
				if !h.MariaDB || !h.Linux {
					t.Fatalf("expected MariaDB on Linux: %+v", h)
				}
			},
		},
		{
			name:     "mssql prefix implies windows",
			hostname: "dsd001",
			check: func(t *testing.T, h *Host) {
				if !h.MssqlDB || !h.Windows {
					t.Fatalf("expected MSSQL on Windows: %+v", h)
				}
			},
		},
		{
			name:     "windows prefix",
			hostname: "wid001",
			check: func(t *testing.T, h *Host) {
				if !h.Windows || h.MssqlDB {
					t.Fatalf("expected Windows without a database: %+v", h)
				}
			},
		},
		{
			name:     "two character environment",
			hostname: "dptl001",
			check: func(t *testing.T, h *Host) {
				if !h.PostgresDB || !h.Linux {
					t.Fatalf("expected PostgreSQL on Linux: %+v", h)
				}
			},
		},
		{
			name:     "unknown schema defaults to linux",
			hostname: "webserver",
			check: func(t *testing.T, h *Host) {
				if !h.Linux {
					t.Fatalf("expected the Linux default: %+v", h)
				}
			},
		},
		{
			name:     "suse family implies adabas",
			hostname: "webserver",
			family:   "Suse",
			check: func(t *testing.T, h *Host) {
				if !h.AdabasDB {
					t.Fatalf("expected Adabas for the Suse family: %+v", h)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			host := &Host{Name: tc.hostname}
			if tc.family != "" {
				family := tc.family
				host.OperatingsystemFamily = &family
			}

			newTestProcessor().determineDatabaseAndOSType(host, false, false, false, false, false)
			tc.check(t, host)
		})
	}
}

// A fact must set the database flag even when the hostname does not follow the
// schema - that is the documented override behaviour.
func TestDetermineDatabaseAndOSType_FactOverridesHostname(t *testing.T) {
	host := &Host{Name: "webserver"}
	newTestProcessor().determineDatabaseAndOSType(host, true, false, false, false, false)

	if !host.PostgresDB {
		t.Fatalf("expected the fact to set PostgresDB: %+v", host)
	}
	if !host.Linux {
		t.Fatalf("expected the Linux default in addition: %+v", host)
	}
}

func TestMatchesNamingSchema(t *testing.T) {
	sp := newTestProcessor()

	tests := []struct {
		hostname string
		want     bool
	}{
		{"dbd001", true},
		{"dptl001", true},
		{"abc123", false}, // unknown prefix
		{"dbd01", false},  // only two digits
		{"db", false},     // too short
		{"dbdx001", false},
	}

	for _, tc := range tests {
		if got := sp.matchesNamingSchema(tc.hostname); got != tc.want {
			t.Errorf("matchesNamingSchema(%q) = %v, want %v", tc.hostname, got, tc.want)
		}
	}
}

// --- patchnight ------------------------------------------------------------

func TestFormatPatchnightTime(t *testing.T) {
	sp := newTestProcessor()

	tests := []struct {
		input   string
		want    string
		wantErr bool
	}{
		{"0200", "02:00", false},
		{"2359", "23:59", false},
		{"2400", "", true},
		{"1260", "", true},
		{"02a0", "", true},
		{"200", "", true},
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			got, err := sp.formatPatchnightTime(tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, want error = %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestExtractPatchnightInfoFromHostCollections(t *testing.T) {
	collections := []foreman.HostCollection{
		{Name: "Unrelated"},
		{Name: "Patchnight_p4_0200"},
	}

	info := newTestProcessor().extractPatchnightInfoFromHostCollections(collections)
	if info == nil || info.Group != "p4" || info.StartTime != "02:00" {
		t.Fatalf("unexpected patchnight info: %+v", info)
	}
}

func TestExtractPatchnightInfoFromHostCollections_NoMatch(t *testing.T) {
	info := newTestProcessor().extractPatchnightInfoFromHostCollections([]foreman.HostCollection{{Name: "Unrelated"}})
	if info != nil {
		t.Fatalf("expected nil, got %+v", info)
	}
}

// A collection whose embedded time is out of range must be skipped, not abort the
// search - the next matching collection still wins.
func TestExtractPatchnightInfoFromHostCollections_SkipsInvalidTime(t *testing.T) {
	info := newTestProcessor().extractPatchnightInfoFromHostCollections([]foreman.HostCollection{
		{Name: "Patchnight_p4_2500"},
		{Name: "Patchnight_p1_2300"},
	})
	if info == nil || info.Group != "p1" || info.StartTime != "23:00" {
		t.Fatalf("unexpected patchnight info: %+v", info)
	}
}

// --- fact helpers ----------------------------------------------------------

func TestExtractBooleanValueFromFacts(t *testing.T) {
	sp := newTestProcessor()

	facts := map[string]interface{}{
		"bool_true":   true,
		"bool_false":  false,
		"string_yes":  "YES",
		"string_off":  "off",
		"int_one":     1,
		"float_zero":  0.0,
		"nil_value":   nil,
		"other_value": []string{"x"},
	}

	tests := map[string]bool{
		"bool_true":   true,
		"bool_false":  false,
		"string_yes":  true,
		"string_off":  false,
		"int_one":     true,
		"float_zero":  false,
		"nil_value":   false,
		"other_value": false,
		"missing":     false,
	}

	for key, want := range tests {
		if got := sp.extractBooleanValueFromFacts(facts, key); got != want {
			t.Errorf("extractBooleanValueFromFacts(%q) = %v, want %v", key, got, want)
		}
	}

	if sp.extractBooleanValueFromFacts(nil, "any") {
		t.Error("a nil facts map must never report true")
	}
}

func TestExtractStringArrayValueFromFacts(t *testing.T) {
	sp := newTestProcessor()

	facts := map[string]interface{}{
		"list":    "SID1, SID2 ,  ,SID3",
		"semi":    "A;B",
		"empty":   "",
		"not_str": 42,
	}

	if got := sp.extractStringArrayValueFromFacts(facts, "list"); len(got) != 3 ||
		got[0] != "SID1" || got[1] != "SID2" || got[2] != "SID3" {
		t.Fatalf("unexpected list: %v", got)
	}
	if got := sp.extractStringArrayValueFromFacts(facts, "semi", ";"); len(got) != 2 {
		t.Fatalf("custom separator not applied: %v", got)
	}
	if got := sp.extractStringArrayValueFromFacts(facts, "empty"); got != nil {
		t.Fatalf("expected nil for an empty string, got %v", got)
	}
	if got := sp.extractStringArrayValueFromFacts(facts, "not_str"); got != nil {
		t.Fatalf("expected nil for a non-string value, got %v", got)
	}
	if got := sp.extractStringArrayValueFromFacts(nil, "list"); got != nil {
		t.Fatalf("expected nil for a nil map, got %v", got)
	}
}

func TestCreateMountpointFromData(t *testing.T) {
	sp := newTestProcessor()

	if mp := sp.createMountpointFromData("/mnt/nfs", map[string]interface{}{"filesystem": "nfs"}); mp == nil {
		t.Fatal("nfs must be exported")
	}
	if mp := sp.createMountpointFromData("/mnt/cifs", map[string]interface{}{"filesystem": "cifs"}); mp == nil {
		t.Fatal("cifs must be exported")
	}
	if mp := sp.createMountpointFromData("/", map[string]interface{}{"filesystem": "ext4"}); mp != nil {
		t.Fatal("local filesystems must not be exported")
	}
	if mp := sp.createMountpointFromData("/x", map[string]interface{}{}); mp != nil {
		t.Fatal("a mountpoint without a filesystem must not be exported")
	}
}

func TestExtractLhmManagedFromFacts(t *testing.T) {
	facts := map[string]interface{}{
		"lhm_managed_postgresql": true,
		"lhm_managed_oracledb":   false,
		"unrelated":              true,
	}

	got := newTestProcessor().extractLhmManagedFromFacts(facts)
	if len(got) != 1 || got[0] != "lhm_managed_postgresql" {
		t.Fatalf("unexpected managed list: %v", got)
	}
}

func TestExtractLhmManagedFromFacts_NilFacts(t *testing.T) {
	if got := newTestProcessor().extractLhmManagedFromFacts(nil); got != nil {
		t.Fatalf("a nil facts map must yield nil, got %v", got)
	}
}

// The helper must cover every numeric type Foreman delivers; the default branch keeps an
// unsupported type from panicking.
func TestExtractBooleanValueFromFacts_NumericTypes(t *testing.T) {
	sp := newTestProcessor()

	facts := map[string]interface{}{
		"int64_one":    int64(1),
		"int64_zero":   int64(0),
		"float32_one":  float32(1),
		"float32_zero": float32(0),
		"slice":        []int{1},
	}

	tests := map[string]bool{
		"int64_one":    true,
		"int64_zero":   false,
		"float32_one":  true,
		"float32_zero": false,
		"slice":        false,
	}

	for key, want := range tests {
		if got := sp.extractBooleanValueFromFacts(facts, key); got != want {
			t.Errorf("extractBooleanValueFromFacts(%q) = %v, want %v", key, got, want)
		}
	}
}

func TestExtractStringArrayValueFromFacts_DefaultsAndBlank(t *testing.T) {
	sp := newTestProcessor()

	facts := map[string]interface{}{
		"comma": "A,B",
		"blank": " , , ",
	}

	// An explicitly empty separator must fall back to ",".
	if got := sp.extractStringArrayValueFromFacts(facts, "comma", ""); !reflect.DeepEqual(got, []string{"A", "B"}) {
		t.Fatalf("empty separator was not replaced by the default: %v", got)
	}
	// A value consisting only of separators and whitespace has no elements.
	if got := sp.extractStringArrayValueFromFacts(facts, "blank"); got != nil {
		t.Fatalf("expected nil for a value without elements, got %v", got)
	}
	// A missing key is not the same as an empty value and must also yield nil.
	if got := sp.extractStringArrayValueFromFacts(facts, "missing"); got != nil {
		t.Fatalf("a missing key must yield nil, got %v", got)
	}
}

// The comparator only runs once there are at least two entries, so a single true fact
// does not prove that the list is actually sorted.
func TestExtractLhmManagedFromFacts_SortsMultipleEntries(t *testing.T) {
	got := newTestProcessor().extractLhmManagedFromFacts(map[string]interface{}{
		"lhm_managed_postgresql": true,
		"lhm_managed_mariadb":    true,
	})

	want := []string{"lhm_managed_mariadb", "lhm_managed_postgresql"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// The version facts are only read after the database type was detected, so the type has
// to come from the hostname here (not from a lhm_managed_ fact).
func TestTransformForemanHostToMCMP_DatabaseVersions(t *testing.T) {
	tests := []struct {
		name        string
		hostname    string
		wantMysql   string
		wantMariaDB string
	}{
		{
			name:      "mysql host",
			hostname:  "dyd001",
			wantMysql: "8.0.36",
		},
		{
			name:        "mariadb host",
			hostname:    "dad001",
			wantMariaDB: "10.11.6",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			version := tc.wantMysql
			if version == "" {
				version = tc.wantMariaDB
			}

			host := newTestProcessor().transformForemanHostToMCMP(&foreman.Host{
				Name:  tc.hostname,
				Facts: map[string]interface{}{"mysql_version": version},
			}, "src")

			switch {
			case tc.wantMysql != "":
				if !host.MysqlDB || host.MysqlDBVersion == nil || *host.MysqlDBVersion != tc.wantMysql {
					t.Fatalf("MysqlDBVersion = %v, want %q", host.MysqlDBVersion, tc.wantMysql)
				}
			case tc.wantMariaDB != "":
				if !host.MariaDB || host.MariaDBVersion == nil || *host.MariaDBVersion != tc.wantMariaDB {
					t.Fatalf("MariaDBVersion = %v, want %q", host.MariaDBVersion, tc.wantMariaDB)
				}
			}
		})
	}
}

// An instance without hosts must be skipped by the worker setup instead of starting a
// pool that has nothing to do.
func TestFetch_SkipsInstancesWithoutHosts(t *testing.T) {
	empty := newForemanServer(t, nil, nil)
	full := newForemanServer(t, []foreman.Host{{ID: 1, Name: "a.example.com"}}, nil)

	proc, err := NewProcessor([]Config{
		enabledConfig(empty.URL + "/api"),
		enabledConfig(full.URL + "/api"),
	}, nil)
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}

	export, err := proc.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(export.Hosts) != 1 || export.Hosts[0].ID != 1 {
		t.Fatalf("unexpected hosts: %+v", export.Hosts)
	}
}

// NewProcessor does not validate the config, so the client construction is the first
// place a broken instance is reported - and the message has to name it.
func TestNewProcessor_ReportsClientCreationFailure(t *testing.T) {
	_, err := NewProcessor([]Config{
		{Enabled: true, Password: "p", ApiEndpoint: "https://foreman.example.com/api"},
	}, nil)
	if err == nil {
		t.Fatal("expected an error for an instance without a username")
	}
	if !strings.Contains(err.Error(), "https://foreman.example.com/api") {
		t.Errorf("error %q does not name the endpoint", err)
	}
}

func TestExtractSchemaComponents(t *testing.T) {
	sp := newTestProcessor()

	tests := []struct {
		hostname   string
		wantPrefix string
		wantEnv    string
	}{
		{"dbd001", "db", "d"},
		{"dptl001", "dp", "tl"},
		{"db", "", ""},      // too short for any schema
		{"abc123", "", ""},  // unknown prefix
		{"dbdx001", "", ""}, // environment suffix not allowed
	}

	for _, tc := range tests {
		prefix, env := sp.extractSchemaComponents(tc.hostname)
		if prefix != tc.wantPrefix || env != tc.wantEnv {
			t.Errorf("extractSchemaComponents(%q) = (%q, %q), want (%q, %q)",
				tc.hostname, prefix, env, tc.wantPrefix, tc.wantEnv)
		}
	}
}

func TestTransformForemanHostToMCMP_EmptySource(t *testing.T) {
	host := newTestProcessor().transformForemanHostToMCMP(&foreman.Host{Name: "h"}, "")
	if host.Source != nil {
		t.Fatalf("an empty source must leave the field unset, got %v", *host.Source)
	}
}

func TestForemanData_EaiMetadata(t *testing.T) {
	var data ForemanData
	meta := app.EaiMetadata{}

	data.SetEaiMetadata(meta)
	if !reflect.DeepEqual(data.GetEaiMetadata(), meta) {
		t.Fatalf("GetEaiMetadata() = %+v, want %+v", data.GetEaiMetadata(), meta)
	}
}

// A cancelled run must stop the workers instead of loading every remaining host. One
// worker keeps the assertion deterministic: without the ctx check all three hosts would
// be fetched one after another.
func TestFetch_StopsWorkersWhenContextIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var (
		once    sync.Once
		mu      sync.Mutex
		details int
	)

	mux := http.NewServeMux()
	mux.HandleFunc("/api/hosts", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(foreman.HostResponse{
			Total: 3,
			Results: []foreman.Host{
				{ID: 1, Name: "a.example.com"},
				{ID: 2, Name: "b.example.com"},
				{ID: 3, Name: "c.example.com"},
			},
		})
	})
	mux.HandleFunc("/api/hosts/", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		details++
		mu.Unlock()

		// Cancel while the first detail request is still open.
		once.Do(cancel)

		id, err := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/api/hosts/"))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(foreman.Host{ID: id, Name: "host.example.com"})
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	cfg := enabledConfig(server.URL + "/api")
	cfg.ParallelQueries = 1

	proc, err := NewProcessor([]Config{cfg}, nil)
	if err != nil {
		t.Fatalf("NewProcessor: %v", err)
	}

	if _, err := proc.Fetch(ctx); err != nil {
		t.Fatalf("a cancelled run must not report an error: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if details != 1 {
		t.Fatalf("got %d detail requests, want exactly 1", details)
	}
}

func TestExtractStringValueFromFacts(t *testing.T) {
	sp := newTestProcessor()

	facts := map[string]interface{}{
		"str_value": "value",
		"int_value": 42,
		"nil_value": nil,
	}

	if got := sp.extractStringValueFromFacts(facts, "str_value"); got == nil || *got != "value" {
		t.Fatalf("got %v, want a pointer to \"value\"", got)
	}
	for _, key := range []string{"int_value", "nil_value", "missing"} {
		if got := sp.extractStringValueFromFacts(facts, key); got != nil {
			t.Errorf("extractStringValueFromFacts(%q) = %v, want nil", key, got)
		}
	}
	if got := sp.extractStringValueFromFacts(nil, "str_value"); got != nil {
		t.Errorf("a nil facts map must yield nil, got %v", got)
	}
}

func TestExtractRepositoriesFromFacts(t *testing.T) {
	sp := newTestProcessor()

	got := sp.extractRepositoriesFromFacts(map[string]interface{}{
		"repositories": `["Zeta","alpha","Beta"]`,
	})
	want := []string{"alpha", "Beta", "Zeta"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v (sorted case-insensitively)", got, want)
	}

	broken := map[string]interface{}{
		"invalid json": "not-json",
		"non string":   42,
		"empty":        "",
		"nil value":    nil,
	}
	for name, value := range broken {
		t.Run(name, func(t *testing.T) {
			if got := sp.extractRepositoriesFromFacts(map[string]interface{}{"repositories": value}); got != nil {
				t.Errorf("got %v, want nil", got)
			}
		})
	}

	if got := sp.extractRepositoriesFromFacts(nil); got != nil {
		t.Errorf("a nil facts map must yield nil, got %v", got)
	}
}

func TestExtractFilesystemFacts(t *testing.T) {
	sp := newTestProcessor()

	facts := map[string]interface{}{
		"mountpoints::/mnt/nfs::filesystem":      "nfs",
		"mountpoints::/mnt/nfs::device":          "srv:/export",
		"mountpoints::/mnt/nfs::options":         `["rw","vers=4"]`,
		"mountpoints::/mnt/nfs::size_bytes":      "1024",
		"mountpoints::/mnt/nfs::used_bytes":      "512",
		"mountpoints::/mnt/nfs::available_bytes": "512",
		"mountpoints::/local::filesystem":        "ext4",

		"partitions::/dev/sda1::mount":      "/boot",
		"partitions::/dev/sda1::filesystem": "xfs",
		"partitions::/dev/sda1::parttype":   "83",
		"partitions::/dev/sda1::partuuid":   "part-uuid",
		"partitions::/dev/sda1::uuid":       "fs-uuid",
		"partitions::/dev/sda1::size_bytes": "2048",

		"logical_volumes::lv_root::active": "active",
		"logical_volumes::lv_root::size":   "10g",
		"logical_volumes::lv_root::uuid":   "lv-uuid",
	}

	mountpoints := sp.extractMountpointsFromFacts(facts)
	if len(mountpoints) != 1 {
		t.Fatalf("got %d mountpoints, want 1 (the local ext4 mount is skipped)", len(mountpoints))
	}
	mp := mountpoints[0]
	if mp.MountPoint != "/mnt/nfs" || mp.Filesystem != "nfs" || mp.Device != "srv:/export" {
		t.Errorf("unexpected mountpoint: %+v", mp)
	}
	if !reflect.DeepEqual(mp.Options, []string{"rw", "vers=4"}) {
		t.Errorf("options were not parsed: %v", mp.Options)
	}
	if mp.SizeBytes != 1024 || mp.UsedBytes != 512 || mp.AvailableBytes != 512 {
		t.Errorf("sizes were not parsed: %+v", mp)
	}

	partitions := sp.extractPartitionsFromFacts(facts)
	if len(partitions) != 1 {
		t.Fatalf("got %d partitions, want 1", len(partitions))
	}
	p := partitions[0]
	if p.Partition != "/dev/sda1" || p.MountPoint != "/boot" || p.Filesystem != "xfs" ||
		p.PartType != "83" || p.PartUUID != "part-uuid" || p.UUID != "fs-uuid" || p.SizeBytes != 2048 {
		t.Errorf("unexpected partition: %+v", p)
	}

	volumes := sp.extractLogicalVolumesFromFacts(facts)
	if len(volumes) != 1 {
		t.Fatalf("got %d logical volumes, want 1", len(volumes))
	}
	lv := volumes[0]
	if lv.LogicalVolume != "lv_root" || lv.Active != "active" || lv.Size != "10g" || lv.UUID != "lv-uuid" {
		t.Errorf("unexpected logical volume: %+v", lv)
	}

	if got := sp.extractMountpointsFromFacts(nil); got != nil {
		t.Errorf("a nil facts map must yield no mountpoints, got %v", got)
	}
	if got := sp.extractPartitionsFromFacts(nil); got != nil {
		t.Errorf("a nil facts map must yield no partitions, got %v", got)
	}
	if got := sp.extractLogicalVolumesFromFacts(nil); got != nil {
		t.Errorf("a nil facts map must yield no logical volumes, got %v", got)
	}
}

func TestParseHelpers_TolerateBrokenValues(t *testing.T) {
	sp := newTestProcessor()

	data := map[string]interface{}{
		"size_bytes": "not-a-number",
		"options":    "not-json",
		"string":     "text",
		"number":     42,
	}

	if got := sp.parseInt64FromData(data, "size_bytes", "/mnt/x"); got != 0 {
		t.Errorf("an unparsable size must yield 0, got %d", got)
	}
	if got := sp.parseInt64FromData(data, "missing", "/mnt/x"); got != 0 {
		t.Errorf("a missing size must yield 0, got %d", got)
	}
	if got := sp.parseOptionsFromData(data, "/mnt/x"); got != nil {
		t.Errorf("an unparsable option list must yield nil, got %v", got)
	}
	if got := sp.parseOptionsFromData(map[string]interface{}{}, "/mnt/x"); got != nil {
		t.Errorf("a missing option list must yield nil, got %v", got)
	}
	if got := sp.getStringFromData(data, "string"); got != "text" {
		t.Errorf("got %q, want \"text\"", got)
	}
	if got := sp.getStringFromData(data, "number"); got != "" {
		t.Errorf("a non-string value must yield an empty string, got %q", got)
	}
}

func TestProcessPatchnightInformation(t *testing.T) {
	sp := newTestProcessor()

	host := &Host{}
	sp.processPatchnightInformation(host, &foreman.Host{
		Name:            "db01.example.com",
		HostCollections: []foreman.HostCollection{{Name: "Patchnight_p4_0200"}},
	})

	if host.PatchnightGroup == nil || *host.PatchnightGroup != "p4" {
		t.Fatalf("patchnight group was not set: %+v", host)
	}
	if host.PatchnightStartTime == nil || *host.PatchnightStartTime != "02:00" {
		t.Fatalf("patchnight start time was not set: %+v", host)
	}

	withoutPatchnight := &Host{}
	sp.processPatchnightInformation(withoutPatchnight, &foreman.Host{Name: "db02.example.com"})
	if withoutPatchnight.PatchnightGroup != nil || withoutPatchnight.PatchnightStartTime != nil {
		t.Fatalf("a host without a patchnight collection must stay empty: %+v", withoutPatchnight)
	}
}

func TestTransformForemanHostToMCMP_EnrichesFromFacts(t *testing.T) {
	sp := newTestProcessor()

	host := sp.transformForemanHostToMCMP(&foreman.Host{
		ID:                    7,
		Name:                  "dbd001.example.com",
		DisplayName:           "dbd001",
		OperatingSystemFamily: "Suse",
		Facts: map[string]interface{}{
			"network::hostname":             "dbd001",
			"lhm_managed_oracledb":          true,
			"lhm_ora::DB_VERSION":           "19.19.0",
			"lhm_ora::ORACLE_SID":           "ORCL",
			"lhm_ora_sid_list":              "ORCL, ORCL2",
			"repositories":                  `["rhel-8-baseos","rhel-8-appstream"]`,
			"mountpoints::/mnt::filesystem": "nfs",
		},
		HostCollections: []foreman.HostCollection{{Name: "Patchnight_p1_2300"}},
	}, "foreman1.example.com")

	if host.Source == nil || *host.Source != "foreman1.example.com" {
		t.Fatalf("source was not set: %v", host.Source)
	}
	if !host.OracleDB || !host.Linux {
		t.Fatalf("expected Oracle on Linux: %+v", host)
	}
	if host.OracleDBVersion == nil || *host.OracleDBVersion != "19.19.0" {
		t.Errorf("oracle version missing: %v", host.OracleDBVersion)
	}
	if !reflect.DeepEqual(host.OracleSIDs, []string{"ORCL", "ORCL2"}) {
		t.Errorf("SID list was not split: %v", host.OracleSIDs)
	}
	if !reflect.DeepEqual(host.Repositories, []string{"rhel-8-appstream", "rhel-8-baseos"}) {
		t.Errorf("repositories were not parsed and sorted: %v", host.Repositories)
	}
	if len(host.Mountpoints) != 1 || host.Mountpoints[0].Filesystem != "nfs" {
		t.Errorf("mountpoints were not extracted: %+v", host.Mountpoints)
	}
	if host.PatchnightGroup == nil || *host.PatchnightGroup != "p1" {
		t.Errorf("patchnight group missing: %v", host.PatchnightGroup)
	}
	if len(host.LhmManaged) != 1 || host.LhmManaged[0] != "lhm_managed_oracledb" {
		t.Errorf("unexpected managed list: %v", host.LhmManaged)
	}
}

func TestDetermineDatabaseAndOSType_AllPrefixes(t *testing.T) {
	tests := []struct {
		hostname string
		check    func(*Host) bool
	}{
		{"dmd001", func(h *Host) bool { return h.MongoDB && h.Linux }},
		{"dyd001", func(h *Host) bool { return h.MysqlDB && h.Linux }},
		{"lad001", func(h *Host) bool { return h.MariaDB && h.Linux }},
		{"lmd001", func(h *Host) bool { return h.MongoDB && h.Linux }},
		{"lpd001", func(h *Host) bool { return h.PostgresDB && h.Linux }},
		{"lyd001", func(h *Host) bool { return h.MysqlDB && h.Linux }},
	}

	for _, tc := range tests {
		t.Run(tc.hostname, func(t *testing.T) {
			host := &Host{Name: tc.hostname}
			newTestProcessor().determineDatabaseAndOSType(host, false, false, false, false, false)
			if !tc.check(host) {
				t.Fatalf("unexpected classification for %q: %+v", tc.hostname, host)
			}
		})
	}
}

func TestDetermineDatabaseAndOSType_AllFactsSetAllFlags(t *testing.T) {
	host := &Host{Name: "dbd001"}
	newTestProcessor().determineDatabaseAndOSType(host, true, true, true, true, true)

	flags := map[string]bool{
		"PostgresDB": host.PostgresDB,
		"MariaDB":    host.MariaDB,
		"MysqlDB":    host.MysqlDB,
		"MongoDB":    host.MongoDB,
		"OracleDB":   host.OracleDB,
	}
	for name, set := range flags {
		if !set {
			t.Errorf("%s was not set by the facts", name)
		}
	}
}

func TestDetermineDatabaseAndOSType_EmptyName(t *testing.T) {
	host := &Host{}
	newTestProcessor().determineDatabaseAndOSType(host, true, true, true, true, true)

	if host.PostgresDB || host.MariaDB || host.MysqlDB || host.MongoDB || host.OracleDB ||
		host.Linux || host.Windows {
		t.Fatalf("a host without a name must not be classified: %+v", host)
	}
}

// --- export ordering -------------------------------------------------------

// The export must be reproducible: hosts arrive in worker completion order and the
// nested collections in map iteration order, so they are sorted afterwards.
func TestSortExportData_OrdersHostsAndNestedCollections(t *testing.T) {
	identifierEth0, identifierEth1 := "eth0", "eth1"

	export := &ForemanData{Hosts: []Host{
		{
			ID:   2,
			Name: "zeta.example.com",
			Interfaces: []Interface{
				{ID: 2, Identifier: &identifierEth1},
				{ID: 1, Identifier: &identifierEth0},
				{ID: 3}, // no identifier: sorts first
			},
			Mountpoints: []Mountpoint{
				{MountPoint: "/mnt/z"},
				{MountPoint: "/mnt/a"},
			},
			Partitions: []Partition{
				{Partition: "/dev/sdb1"},
				{Partition: "/dev/sda1"},
			},
			LogicalVolumes: []LogicalVolume{
				{LogicalVolume: "lv_z"},
				{LogicalVolume: "lv_a"},
			},
		},
		{ID: 1, Name: "alpha.example.com"},
	}}

	sortExportData(export)

	gotNames := []string{export.Hosts[0].Name, export.Hosts[1].Name}
	if want := []string{"alpha.example.com", "zeta.example.com"}; !reflect.DeepEqual(gotNames, want) {
		t.Fatalf("hosts are not sorted by name: got %v, want %v", gotNames, want)
	}

	zeta := &export.Hosts[1]

	gotIdentifiers := make([]string, 0, len(zeta.Interfaces))
	for _, networkInterface := range zeta.Interfaces {
		gotIdentifiers = append(gotIdentifiers, optionalStringValue(networkInterface.Identifier))
	}
	if want := []string{"", "eth0", "eth1"}; !reflect.DeepEqual(gotIdentifiers, want) {
		t.Errorf("interfaces are not sorted by identifier: got %v, want %v", gotIdentifiers, want)
	}

	gotMountpoints := make([]string, 0, len(zeta.Mountpoints))
	for _, mountpoint := range zeta.Mountpoints {
		gotMountpoints = append(gotMountpoints, mountpoint.MountPoint)
	}
	if want := []string{"/mnt/a", "/mnt/z"}; !reflect.DeepEqual(gotMountpoints, want) {
		t.Errorf("mountpoints are not sorted by mount point: got %v, want %v", gotMountpoints, want)
	}

	gotPartitions := make([]string, 0, len(zeta.Partitions))
	for _, partition := range zeta.Partitions {
		gotPartitions = append(gotPartitions, partition.Partition)
	}
	if want := []string{"/dev/sda1", "/dev/sdb1"}; !reflect.DeepEqual(gotPartitions, want) {
		t.Errorf("partitions are not sorted by partition: got %v, want %v", gotPartitions, want)
	}

	gotVolumes := make([]string, 0, len(zeta.LogicalVolumes))
	for _, volume := range zeta.LogicalVolumes {
		gotVolumes = append(gotVolumes, volume.LogicalVolume)
	}
	if want := []string{"lv_a", "lv_z"}; !reflect.DeepEqual(gotVolumes, want) {
		t.Errorf("logical volumes are not sorted by name: got %v, want %v", gotVolumes, want)
	}
}

// A host name is not unique across the aggregated instances, so the source makes the
// order reproducible as well.
func TestSortExportData_BreaksHostNameTiesBySource(t *testing.T) {
	sourceA, sourceB := "a.example.com", "b.example.com"
	export := &ForemanData{Hosts: []Host{
		{ID: 1, Name: "same.example.com", Source: &sourceB},
		{ID: 1, Name: "same.example.com", Source: &sourceA},
	}}

	sortExportData(export)

	if got := optionalStringValue(export.Hosts[0].Source); got != "a.example.com" {
		t.Fatalf("got %q as first source, want a.example.com", got)
	}
}

func TestSortExportData_NilAndEmpty(t *testing.T) {
	sortExportData(nil)            // must not panic
	sortExportData(&ForemanData{}) // must not panic
	sortHostCollections(nil)       // must not panic
}
