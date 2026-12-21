package foreman

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// newTestClient points a real Client at a test server, so the whole path
// (query string, request, JSON decoding) is exercised instead of mocking the
// HTTP layer.
//
// The retry budget is deliberately minimal: the default backoff (5s base, exponential)
// makes any test that provokes a 5xx response take tens of seconds. Retry behaviour is
// covered by the httpclient package, not here - these tests only care about the error
// being propagated.
func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client, err := NewClient(ClientConfig{
		Username:    "u",
		Password:    "p",
		ApiEndpoint: server.URL + "/api",
		MaxRetries:  1,
		RetryDelay:  time.Millisecond,
	}, nil)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return client
}

func TestNewClient_ValidatesRequiredFields(t *testing.T) {
	tests := []struct {
		name   string
		config ClientConfig
	}{
		{"missing username", ClientConfig{Password: "p", ApiEndpoint: "https://foreman.example.com/api"}},
		{"missing password", ClientConfig{Username: "u", ApiEndpoint: "https://foreman.example.com/api"}},
		{"missing endpoint", ClientConfig{Username: "u", Password: "p"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewClient(tc.config, nil); err == nil {
				t.Fatal("expected a validation error")
			}
		})
	}
}

func TestGetAllHostsWithContext(t *testing.T) {
	var gotPath, gotQuery string

	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		_ = json.NewEncoder(w).Encode(HostResponse{
			Total:   1,
			Results: []Host{{ID: 1, Name: "host1.example.com"}},
		})
	})

	hosts, err := client.GetAllHostsWithContext(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(hosts) != 1 || hosts[0].Name != "host1.example.com" {
		t.Fatalf("unexpected hosts: %+v", hosts)
	}
	if gotPath != "/api/hosts" {
		t.Errorf("path = %q, want /api/hosts", gotPath)
	}
	// The listing must request every host in one page; a smaller value would
	// silently truncate large inventories.
	if !strings.Contains(gotQuery, "per_page=100000") {
		t.Errorf("query %q does not carry the full page size", gotQuery)
	}
}

func TestGetHostWithContext(t *testing.T) {
	var gotPath string

	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewEncoder(w).Encode(Host{
			ID:         42,
			Name:       "db01.example.com",
			Facts:      map[string]interface{}{"network::hostname": "db01"},
			Mac:        "aa:bb:cc:dd:ee:ff",
			SubnetName: "prod-net",
		})
	})

	host, err := client.GetHostWithContext(context.Background(), "42")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if host.ID != 42 || host.Name != "db01.example.com" {
		t.Fatalf("unexpected host: %+v", host)
	}
	if host.Facts["network::hostname"] != "db01" {
		t.Errorf("facts were not decoded: %+v", host.Facts)
	}
	if gotPath != "/api/hosts/42" {
		t.Errorf("path = %q, want /api/hosts/42", gotPath)
	}
}

func TestGetHostWithContext_PropagatesAPIError(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"bad request"}`))
	})

	_, err := client.GetHostWithContext(context.Background(), "1")
	if err == nil {
		t.Fatal("expected an error for a 400 response")
	}
	if !strings.Contains(err.Error(), "400") {
		t.Fatalf("error does not name the status code: %v", err)
	}
}

func TestGetHostByNameWithContext_NoMatch(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(HostResponse{Total: 0, Results: []Host{}})
	})

	host, err := client.GetHostByNameWithContext(context.Background(), "missing.example.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if host != nil {
		t.Fatalf("expected nil for an empty result, got %+v", host)
	}
}

func TestGetHostByNameWithContext_FindsHost(t *testing.T) {
	var gotQuery string

	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_ = json.NewEncoder(w).Encode(HostResponse{
			Total:   1,
			Results: []Host{{ID: 5, Name: "db01.example.com"}},
		})
	})

	host, err := client.GetHostByNameWithContext(context.Background(), "db01.example.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if host == nil || host.ID != 5 {
		t.Fatalf("unexpected host: %+v", host)
	}
	// Exactly one match is requested; more would be wasted data.
	if !strings.Contains(gotQuery, "per_page=1") {
		t.Errorf("query %q does not limit the result to one host", gotQuery)
	}
	if !strings.Contains(gotQuery, "search=name") {
		t.Errorf("query %q does not carry the name search", gotQuery)
	}
}

// A client error must not be mistaken for "no match": the caller has to be able to tell
// a network/API failure apart from an empty result.
func TestGetHostByNameWithContext_PropagatesAPIError(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	})

	host, err := client.GetHostByNameWithContext(context.Background(), "db01.example.com")
	if err == nil {
		t.Fatal("expected an error for a 400 response")
	}
	if host != nil {
		t.Fatalf("expected nil in addition to the error, got %+v", host)
	}
}

func TestGetHostsWithParams_PropagatesAPIError(t *testing.T) {
	// 500 stays on purpose: it is the retryable class, so this test also proves that a
	// response surviving the retries is still reported as an error. The helper keeps the
	// backoff at one millisecond.
	client := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"internal"}`))
	})

	if _, err := client.GetHostsWithParams(context.Background(), QueryParams{PerPage: 1}); err == nil {
		t.Fatal("expected an error for a 500 response")
	}
}

func TestBuildQueryString(t *testing.T) {
	client := &Client{}

	if got := client.buildQueryString(QueryParams{}); got != "" {
		t.Fatalf("empty params must yield an empty query, got %q", got)
	}

	got := client.buildQueryString(QueryParams{
		Page:        2,
		PerPage:     50,
		Search:      "name = db01",
		OrderBy:     "name",
		OrderDir:    "desc",
		ThinResults: true,
	})

	for _, want := range []string{"page=2", "per_page=50", "search=name", "order=name+desc", "thin=true"} {
		if !strings.Contains(got, want) {
			t.Errorf("query %q does not contain %q", got, want)
		}
	}
}
