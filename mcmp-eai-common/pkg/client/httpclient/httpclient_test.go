package httpclient

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// tlsConfigOf extracts the effective TLS configuration from the transport chain.
func tlsConfigOf(t *testing.T, c *Client) *tls.Config {
	t.Helper()

	auth, ok := c.httpClient.Transport.(*authTransport)
	if !ok {
		t.Fatalf("unexpected transport type %T", c.httpClient.Transport)
	}
	transport, ok := auth.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("unexpected inner transport type %T", auth.Transport)
	}
	return transport.TLSClientConfig
}

// The zero value must never disable certificate verification: only an explicit
// InsecureSkipVerify may do that.
func TestNewClient_TLSVerificationEnabledByDefault(t *testing.T) {
	c, err := NewClient(Config{}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	tlsConfig := tlsConfigOf(t, c)
	if tlsConfig.InsecureSkipVerify {
		t.Fatal("certificate verification must stay enabled by default")
	}
	if tlsConfig.MinVersion != tls.VersionTLS12 {
		t.Fatalf("expected TLS 1.2 as minimum version, got %x", tlsConfig.MinVersion)
	}
}

func TestNewClient_InsecureSkipVerifyIsOptIn(t *testing.T) {
	c, err := NewClient(Config{InsecureSkipVerify: true}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !tlsConfigOf(t, c).InsecureSkipVerify {
		t.Fatal("expected certificate verification to be disabled")
	}
}

// A non-retryable error ends the loop after the first request. The closing error
// must report that number and not the configured maximum - the previous version
// always printed MaxRetries+1 and made a DNS failure look like a network hang.
func TestDoWithRetry_ReportsActualAttempts(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	c, err := NewClient(Config{MaxRetries: 5, RetryDelay: time.Millisecond}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// An already canceled context is classified as non-retryable, so the loop
	// breaks after exactly one request.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatalf("creating request: %v", err)
	}

	if _, _, err := c.DoWithRetry(ctx, req); err == nil {
		t.Fatal("expected an error for a canceled request")
	} else if !strings.Contains(err.Error(), "after 1 of 6 attempts") {
		t.Fatalf("error does not report the real number of attempts: %v", err)
	}
}

func TestDoWithRetry_SucceedsOnFirstAttempt(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	c, err := NewClient(Config{}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	body, status, err := c.Get(context.Background(), server.URL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != http.StatusOK {
		t.Fatalf("status = %d, want %d", status, http.StatusOK)
	}
	if string(body) != `{"ok":true}` {
		t.Fatalf("unexpected body: %q", body)
	}
}
