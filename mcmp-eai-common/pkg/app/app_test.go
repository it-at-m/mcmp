package app

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestIsOnlyCanceled(t *testing.T) {
	realErr := errors.New("boom")

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"plain canceled", context.Canceled, true},
		{"wrapped canceled", fmt.Errorf("shutdown: %w", context.Canceled), true},
		{"deadline is a real error", context.DeadlineExceeded, false},
		{"real error", realErr, false},
		{"joined only canceled", errors.Join(context.Canceled, fmt.Errorf("x: %w", context.Canceled)), true},
		{"joined with real error", errors.Join(context.Canceled, realErr), false},
		{"wrapped join with real error", fmt.Errorf("run: %w", errors.Join(context.Canceled, realErr)), false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isOnlyCanceled(tc.err); got != tc.want {
				t.Fatalf("isOnlyCanceled(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}
