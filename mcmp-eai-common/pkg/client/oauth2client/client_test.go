package oauth2client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// NewClient must not contact the token endpoint during construction.
// Otherwise a backend that is briefly unavailable (e.g. during a rolling
// deployment) could not be used for the whole run.
func TestNewClient_DoesNotFetchTokenEagerly(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"token","token_type":"Bearer","expires_in":3600}`))
	}))
	defer srv.Close()

	cfg := ClientConfig{
		AuthServerURL: srv.URL,
		Realm:         "test-realm",
		ClientID:      "test-client",
		ClientSecret:  "test-secret",
		TokenURL:      srv.URL + "/protocol/openid-connect/token",
	}

	if _, err := NewClient(context.Background(), cfg, nil); err != nil {
		t.Fatalf("NewClient must not fail without contacting the token endpoint: %v", err)
	}

	if got := hits.Load(); got != 0 {
		t.Errorf("NewClient performed %d token request(s) during construction, want 0", got)
	}
}

// A misconfigured client must still fail fast, without any network traffic.
func TestNewClient_InvalidConfigFailsFast(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	cfg := ClientConfig{
		AuthServerURL: srv.URL,
		Realm:         "test-realm",
		ClientID:      "test-client",
		// ClientSecret intentionally missing
		TokenURL: srv.URL + "/token",
	}

	if _, err := NewClient(context.Background(), cfg, nil); err == nil {
		t.Fatal("expected a validation error for the missing client secret")
	}
	if got := hits.Load(); got != 0 {
		t.Errorf("validation failure must not issue network requests, got %d", got)
	}
}
