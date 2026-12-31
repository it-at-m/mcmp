package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRetryStopsOnPermanentError(t *testing.T) {
	calls := 0
	err := retry(context.Background(), 3, time.Millisecond, time.Millisecond, func() error {
		calls++
		return errors.New("could not decode response body: json: cannot unmarshal object into Go struct field .results.0.extra_data of type string")
	})

	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if calls != 1 {
		t.Errorf("permanent error must not be retried, got %d attempts", calls)
	}
	if !isPermanentAwxClientError(err) {
		t.Errorf("wrapped error should still be classified as permanent: %v", err)
	}
}

func TestRetryRetriesTransientError(t *testing.T) {
	calls := 0
	err := retry(context.Background(), 3, time.Millisecond, time.Millisecond, func() error {
		calls++
		if calls < 2 {
			return errors.New("connection reset by peer")
		}
		return nil
	})

	if err != nil {
		t.Fatalf("expected no error after a successful retry, got %v", err)
	}
	if calls != 2 {
		t.Errorf("expected 2 attempts, got %d", calls)
	}
}
