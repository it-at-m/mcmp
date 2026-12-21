package main

import (
	"context"
	"fmt"
	"time"
)

// isPermanentError reports whether repeating the failed operation cannot fix the
// error. Such errors (for example an AWX response which does not match the
// expected API schema) must not be retried.
func isPermanentError(err error) bool {
	if err == nil {
		return false
	}
	return isPermanentAwxClientError(err)
}

// retry is a helper function to retry a function call with exponential backoff.
// Errors for which isPermanentError reports true are returned immediately,
// because they would reoccur unchanged on every attempt.
func retry(ctx context.Context, maxRetries int, initialBackoff time.Duration, maxBackoff time.Duration, f func() error) error {
	var err error
	backoff := initialBackoff

	for i := range maxRetries {
		if i > 0 {
			fmt.Printf("Retrying after error: %v. Attempt %d/%d\n", err, i+1, maxRetries)
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return ctx.Err()
			}
			backoff *= 2
			if backoff > maxBackoff {
				backoff = maxBackoff
			}
		}

		err = f()
		if err == nil {
			return nil // Success
		}
		if isPermanentError(err) {
			return fmt.Errorf("permanent error on attempt %d/%d: %w", i+1, maxRetries, err)
		}
	}
	return fmt.Errorf("failed after %d attempts: %w", maxRetries, err)
}
