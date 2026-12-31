package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/lock"
)

// Exit codes used by Bootstrap. They are part of the contract with the
// surrounding cron job or systemd unit, so they are named.
const (
	// exitTempFail (EX_TEMPFAIL) marks a run that was skipped because another
	// instance holds the single-instance lock. Exit 1 would make a harmless
	// skip indistinguishable from a crash in cron and monitoring.
	exitTempFail = 75

	// exitFailure marks a run that failed for a real reason.
	exitFailure = 1
)

// RunFunc defines the signature for the main application entry point
type RunFunc func(ctx context.Context) error

// Bootstrap handles the standard application lifecycle:
//  1. Creates a cancellable context.
//  2. Sets up signal handling (SIGINT, SIGTERM).
//  3. Executes the provided run function.
//  4. Handles the exit code based on the error returned.
func Bootstrap(run RunFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Signal handler for graceful shutdown
	signalChan := make(chan os.Signal, 1)
	signal.Notify(signalChan, os.Interrupt, syscall.SIGTERM)
	// Stop notifying once this function returns, so a later signal falls back
	// to the default behaviour (immediate termination) instead of being queued
	// into an unread channel.
	defer signal.Stop(signalChan)

	go func() {
		sig, ok := <-signalChan
		if !ok {
			return
		}
		// We use stderr here because the logger might not be initialized yet
		// or might be local to the run function.
		_, _ = fmt.Fprintf(os.Stderr, "\nReceived signal: %v. Shutting down...\n", sig)
		cancel()
	}()

	if err := run(ctx); err != nil {
		// Only a pure cancellation (SIGINT/SIGTERM) counts as a clean shutdown.
		// errors.Is would be far too lenient: RunEAI joins the errors of all
		// data sources, so a joined error containing one cancellation and one
		// real failure would otherwise exit with status 0.
		if isOnlyCanceled(err) {
			return
		}

		// A lock conflict is not a failure. Depending on the EAI the lock is
		// acquired before a logger exists (runner.Run) or right after it was set
		// up (RunEAI), so this message on stderr is the reliable common place.
		// Without this branch a skipped run counts as a crash, and the real cause
		// - unexpected lock path, missing permission, stale PID - stays hidden in
		// the cron mail.
		if errors.Is(err, lock.ErrAlreadyRunning) {
			_, _ = fmt.Fprintf(os.Stderr,
				"%s [WARN] Skipping run, another instance is already running app=%s error=%v\n",
				time.Now().Format("2006/01/02 15:04:05"), executableName(), err)
			os.Exit(exitTempFail)
		}

		_, _ = fmt.Fprintf(os.Stderr, "Application error: %v\n", err)
		os.Exit(exitFailure)
	}
}

// executableName returns the name of the running binary for messages emitted
// before a logger exists. It never panics, so an empty os.Args (e.g. in a test
// binary) cannot turn an error message into a crash.
func executableName() string {
	if len(os.Args) == 0 || os.Args[0] == "" {
		return "unknown"
	}
	return filepath.Base(os.Args[0])
}

// isOnlyCanceled reports whether err consists exclusively of context.Canceled
// errors. context.DeadlineExceeded deliberately does NOT count: a timeout is a
// real failure and must produce a non-zero exit code.
func isOnlyCanceled(err error) bool {
	if err == nil {
		return false
	}

	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		children := joined.Unwrap()
		if len(children) == 0 {
			return false
		}
		for _, child := range children {
			if !isOnlyCanceled(child) {
				return false
			}
		}
		return true
	}

	// A plain wrapper (fmt.Errorf("...: %w", err)) is classified by its child,
	// otherwise errors.Is below would already merge sibling errors.
	if single, ok := err.(interface{ Unwrap() error }); ok {
		if next := single.Unwrap(); next != nil {
			return isOnlyCanceled(next)
		}
	}

	return errors.Is(err, context.Canceled)
}
