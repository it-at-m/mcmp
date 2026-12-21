package snow

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
)

// NetworkError represents a transport level error (DNS, TCP, TLS, timeout, ...)
// that occurred while talking to ServiceNow or to the OAuth token endpoint.
type NetworkError struct {
	Method string // HTTP method, e.g. "POST"
	URL    string // request URL
	Err    error  // underlying transport error
}

// Error returns a compact, readable description of the transport error.
func (e *NetworkError) Error() string {
	return fmt.Sprintf("%s %s failed: %v", e.Method, e.URL, e.Err)
}

// Unwrap returns the underlying transport error, so errors.As/errors.Is
// (e.g. for *net.DNSError or context.DeadlineExceeded) keep working.
func (e *NetworkError) Unwrap() error { return e.Err }

// IsDNSError reports whether the request failed because the host could not be resolved.
func (e *NetworkError) IsDNSError() bool {
	var dnsErr *net.DNSError
	return errors.As(e.Err, &dnsErr)
}

// IsTimeout reports whether the request failed because of a timeout.
func (e *NetworkError) IsTimeout() bool {
	if errors.Is(e.Err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	if errors.As(e.Err, &netErr) {
		return netErr.Timeout()
	}
	return false
}

// IsTemporary reports whether the request failed with a (potentially) temporary
// transport error that may succeed on a retry.
func (e *NetworkError) IsTemporary() bool {
	return e.IsTimeout() || e.IsDNSError()
}

// newNetworkError builds a *NetworkError and unwraps the *url.Error chain created
// by http.Client.Do. This keeps the error message short and makes errors.As
// (e.g. for *net.DNSError) work on the underlying transport error.
func newNetworkError(method, requestURL string, err error) *NetworkError {
	netErr := &NetworkError{
		Method: method,
		URL:    requestURL,
		Err:    err,
	}

	for {
		var urlErr *url.Error
		if !errors.As(netErr.Err, &urlErr) || urlErr.Err == nil {
			break
		}
		netErr.Err = urlErr.Err
	}

	return netErr
}
