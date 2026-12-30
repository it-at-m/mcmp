package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
)

func awxSelfTestIntPtr(v int) *int {
	return &v
}

func stubAwxSelfTestRunner(t *testing.T, runner *selfTestRunner) {
	t.Helper()
	oldRunner := newSelfTestRunner
	newSelfTestRunner = func(_ *awxClientConfig) (*selfTestRunner, error) {
		return runner, nil
	}
	t.Cleanup(func() {
		newSelfTestRunner = oldRunner
	})
}

func stubAwxSelfTestRunnerError(t *testing.T, err error) {
	t.Helper()
	oldRunner := newSelfTestRunner
	newSelfTestRunner = func(_ *awxClientConfig) (*selfTestRunner, error) {
		return nil, err
	}
	t.Cleanup(func() {
		newSelfTestRunner = oldRunner
	})
}

func stubAwxSelfTestTimings(t *testing.T, initial, poll, timeout time.Duration) {
	t.Helper()
	oldInitial := awxSelfTestInitialWait
	oldPoll := awxSelfTestPollInterval
	oldTimeout := awxSelfTestTimeout
	awxSelfTestInitialWait = initial
	awxSelfTestPollInterval = poll
	awxSelfTestTimeout = timeout
	t.Cleanup(func() {
		awxSelfTestInitialWait = oldInitial
		awxSelfTestPollInterval = oldPoll
		awxSelfTestTimeout = oldTimeout
	})
}

func newSelfTestAWXTestServer(t *testing.T, launchStatus int, launchBody string, pollStatus int, pollBody string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.Path, "launch"):
			w.WriteHeader(launchStatus)
			if launchBody != "" {
				fmt.Fprint(w, launchBody)
			}
		case strings.Contains(r.URL.Path, "workflow_jobs"), strings.Contains(r.URL.Path, "/jobs/"):
			w.WriteHeader(pollStatus)
			if pollBody != "" {
				fmt.Fprint(w, pollBody)
			}
		default:
			// The goawx client pings the AWX endpoint while it is being
			// constructed (GET /api/v2/ping/). Respond with 200 so the client
			// creation succeeds instead of returning a 404.
			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, `{"pong":true}`)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestNewSelfTestRunnerClientError(t *testing.T) {
	c := &awxClientConfig{}
	c.once.Do(func() {})
	c.clientErr = errors.New("client boom")

	runner, err := newSelfTestRunner(c)
	if err == nil {
		t.Fatal("expected client error")
	}
	if runner != nil {
		t.Fatalf("expected nil runner, got %v", runner)
	}
	if !strings.Contains(err.Error(), "client boom") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestNewSelfTestRunnerLaunchAndPoll(t *testing.T) {
	srv := newSelfTestAWXTestServer(t,
		http.StatusOK, `{"id":7,"job":7}`,
		http.StatusOK, `{"id":7,"status":"pending"}`,
	)
	c := &awxClientConfig{
		id:       1,
		endpoint: srv.URL,
		username: "user",
		password: "pass",
	}

	runner, err := newSelfTestRunner(c)
	if err != nil {
		t.Fatalf("failed to create runner: %v", err)
	}
	if runner == nil {
		t.Fatal("expected runner")
	}

	jobID, err := runner.launch(42)
	if err != nil {
		t.Fatalf("expected launch success, got %v", err)
	}
	if jobID != 7 {
		t.Fatalf("expected job ID 7, got %d", jobID)
	}

	status, err := runner.poll(7)
	if err != nil {
		t.Fatalf("expected poll success, got %v", err)
	}
	if status != "pending" {
		t.Fatalf("expected status pending, got %q", status)
	}
}

func TestNewSelfTestRunnerLaunchError(t *testing.T) {
	srv := newSelfTestAWXTestServer(t,
		http.StatusInternalServerError, `{"detail":"boom"}`,
		http.StatusOK, "",
	)
	c := &awxClientConfig{endpoint: srv.URL, username: "user", password: "pass"}

	runner, err := newSelfTestRunner(c)
	if err != nil {
		t.Fatalf("failed to create runner: %v", err)
	}

	jobID, err := runner.launch(42)
	if err == nil {
		t.Fatal("expected launch error")
	}
	if jobID != 0 {
		t.Fatalf("expected zero job ID, got %d", jobID)
	}
}

func TestNewSelfTestRunnerPollError(t *testing.T) {
	srv := newSelfTestAWXTestServer(t,
		http.StatusOK, `{"id":7,"job":7}`,
		http.StatusInternalServerError, `{"detail":"boom"}`,
	)
	c := &awxClientConfig{endpoint: srv.URL, username: "user", password: "pass"}

	runner, err := newSelfTestRunner(c)
	if err != nil {
		t.Fatalf("failed to create runner: %v", err)
	}

	status, err := runner.poll(7)
	if err == nil {
		t.Fatal("expected poll error")
	}
	if status != "" {
		t.Fatalf("expected empty status, got %q", status)
	}
}

func TestNewSelfTestRunnerWorkflowLaunchAndPoll(t *testing.T) {
	srv := newSelfTestAWXTestServer(t,
		http.StatusOK, `{"id":7,"job":7}`,
		http.StatusOK, `{"id":7,"status":"pending"}`,
	)
	c := &awxClientConfig{
		endpoint: srv.URL,
		username: "user",
		password: "pass",
	}
	c.selfTestTemplateType = db.AwxTemplateTypeWorkflow

	runner, err := newSelfTestRunner(c)
	if err != nil {
		t.Fatalf("failed to create runner: %v", err)
	}
	if runner == nil {
		t.Fatal("expected runner")
	}

	jobID, err := runner.launch(42)
	if err != nil {
		t.Fatalf("expected launch success, got %v", err)
	}
	if jobID != 7 {
		t.Fatalf("expected job ID 7, got %d", jobID)
	}

	status, err := runner.poll(7)
	if err != nil {
		t.Fatalf("expected poll success, got %v", err)
	}
	if status != "pending" {
		t.Fatalf("expected status pending, got %q", status)
	}
}

func TestNewSelfTestRunnerUnsupportedTemplateType(t *testing.T) {
	c := &awxClientConfig{}
	c.selfTestTemplateType = db.AwxTemplateType("job-template")

	runner, err := newSelfTestRunner(c)
	if err == nil {
		t.Fatal("expected error for unsupported template type")
	}
	if runner != nil {
		t.Fatalf("expected nil runner, got %v", runner)
	}
	if !strings.Contains(err.Error(), "unsupported AWX self-test template type") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunSelfTestWorkflowTemplate(t *testing.T) {
	stubAwxSelfTestTimings(t, 0, time.Millisecond, time.Second)
	var launchedTemplateID int
	stubAwxSelfTestRunner(t, &selfTestRunner{
		launch: func(templateID int) (int, error) {
			launchedTemplateID = templateID
			return 11, nil
		},
		poll: func(jobID int) (string, error) {
			if jobID != 11 {
				t.Fatalf("unexpected job ID: %d", jobID)
			}
			return "successful", nil
		},
	})
	c := &awxClientConfig{}
	c.id = 1
	c.selfTestTemplateID = awxSelfTestIntPtr(42)
	c.selfTestTemplateType = db.AwxTemplateTypeWorkflow

	if err := c.runSelfTest(); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if launchedTemplateID != 42 {
		t.Fatalf("expected template ID 42, got %d", launchedTemplateID)
	}
}

func TestRunSelfTestUnsupportedTemplateType(t *testing.T) {
	c := &awxClientConfig{}
	c.selfTestTemplateID = awxSelfTestIntPtr(42)
	c.selfTestTemplateType = db.AwxTemplateType("job-template")

	err := c.runSelfTest()
	if err == nil {
		t.Fatal("expected error for unsupported template type")
	}
	if !strings.Contains(err.Error(), "unsupported AWX self-test template type") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunSelfTestTemplateIDNotConfigured(t *testing.T) {
	tests := []struct {
		name string
		id   *int
	}{
		{name: "nil", id: nil},
		{name: "zero", id: awxSelfTestIntPtr(0)},
		{name: "negative", id: awxSelfTestIntPtr(-1)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &awxClientConfig{selfTestTemplateID: tt.id}
			err := c.runSelfTest()
			if err == nil {
				t.Fatal("expected error for unconfigured template ID")
			}
			if !strings.Contains(err.Error(), "not configured") {
				t.Fatalf("expected 'not configured' error, got %v", err)
			}
		})
	}
}

func TestRunSelfTestClientCreationError(t *testing.T) {
	stubAwxSelfTestRunnerError(t, errors.New("client boom"))
	c := &awxClientConfig{
		id:                 1,
		selfTestTemplateID: awxSelfTestIntPtr(42),
	}

	err := c.runSelfTest()
	if err == nil {
		t.Fatal("expected client creation error")
	}
	if !strings.Contains(err.Error(), "failed to create AWX client for self-test") ||
		!strings.Contains(err.Error(), "client boom") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunSelfTestLaunchError(t *testing.T) {
	stubAwxSelfTestRunner(t, &selfTestRunner{
		launch: func(templateID int) (int, error) {
			return 0, errors.New("launch boom")
		},
	})
	c := &awxClientConfig{
		id:                 1,
		selfTestTemplateID: awxSelfTestIntPtr(42),
	}

	err := c.runSelfTest()
	if err == nil {
		t.Fatal("expected launch error")
	}
	if !strings.Contains(err.Error(), "failed to launch") ||
		!strings.Contains(err.Error(), "launch boom") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunSelfTestNoJobID(t *testing.T) {
	stubAwxSelfTestRunner(t, &selfTestRunner{
		launch: func(templateID int) (int, error) {
			return 0, nil
		},
	})
	c := &awxClientConfig{
		id:                 1,
		selfTestTemplateID: awxSelfTestIntPtr(42),
	}

	err := c.runSelfTest()
	if err == nil {
		t.Fatal("expected no job ID error")
	}
	if !strings.Contains(err.Error(), "no job ID") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunSelfTestPollingError(t *testing.T) {
	stubAwxSelfTestTimings(t, 0, time.Millisecond, time.Second)
	stubAwxSelfTestRunner(t, &selfTestRunner{
		launch: func(templateID int) (int, error) {
			return 7, nil
		},
		poll: func(jobID int) (string, error) {
			if jobID != 7 {
				t.Fatalf("unexpected job ID: %d", jobID)
			}
			return "", errors.New("poll boom")
		},
	})
	c := &awxClientConfig{
		id:                 1,
		selfTestTemplateID: awxSelfTestIntPtr(42),
	}

	err := c.runSelfTest()
	if err == nil {
		t.Fatal("expected polling error")
	}
	if !strings.Contains(err.Error(), "failed to poll") ||
		!strings.Contains(err.Error(), "poll boom") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunSelfTestSuccessful(t *testing.T) {
	stubAwxSelfTestTimings(t, 0, time.Millisecond, time.Second)
	var pollCount int
	stubAwxSelfTestRunner(t, &selfTestRunner{
		launch: func(templateID int) (int, error) {
			return 7, nil
		},
		poll: func(jobID int) (string, error) {
			if jobID != 7 {
				t.Fatalf("unexpected job ID: %d", jobID)
			}
			pollCount++
			if pollCount == 1 {
				return "pending", nil
			}
			return "successful", nil
		},
	})
	c := &awxClientConfig{
		id:                 1,
		selfTestTemplateID: awxSelfTestIntPtr(42),
	}

	if err := c.runSelfTest(); err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if pollCount != 2 {
		t.Fatalf("expected 2 polls, got %d", pollCount)
	}
}

func TestRunSelfTestFailureStatus(t *testing.T) {
	for _, status := range []string{"failed", "error", "canceled", "timeout"} {
		t.Run(status, func(t *testing.T) {
			stubAwxSelfTestTimings(t, 0, time.Millisecond, time.Second)
			stubAwxSelfTestRunner(t, &selfTestRunner{
				launch: func(templateID int) (int, error) {
					return 7, nil
				},
				poll: func(jobID int) (string, error) {
					return status, nil
				},
			})
			c := &awxClientConfig{
				id:                 1,
				selfTestTemplateID: awxSelfTestIntPtr(42),
			}

			err := c.runSelfTest()
			if err == nil {
				t.Fatalf("expected error for status %q", status)
			}
			if !strings.Contains(err.Error(), "finished with status") ||
				!strings.Contains(err.Error(), status) {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestRunSelfTestTimeout(t *testing.T) {
	stubAwxSelfTestTimings(t, 0, time.Millisecond, time.Millisecond)
	stubAwxSelfTestRunner(t, &selfTestRunner{
		launch: func(templateID int) (int, error) {
			return 7, nil
		},
		poll: func(jobID int) (string, error) {
			return "pending", nil
		},
	})
	c := &awxClientConfig{
		id:                 1,
		selfTestTemplateID: awxSelfTestIntPtr(42),
	}

	err := c.runSelfTest()
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if !strings.Contains(err.Error(), "timed out after") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEnsureSelfTestDisabled(t *testing.T) {
	c := &awxClientConfig{selfTestEnabled: false}
	if err := c.ensureSelfTest(); err != nil {
		t.Fatalf("expected nil for disabled self-test, got %v", err)
	}
}

func TestEnsureSelfTestOnlyOnce(t *testing.T) {
	var launchCalls int
	stubAwxSelfTestRunner(t, &selfTestRunner{
		launch: func(templateID int) (int, error) {
			launchCalls++
			return 0, errors.New("launch boom")
		},
	})
	c := &awxClientConfig{
		id:                 1,
		selfTestEnabled:    true,
		selfTestTemplateID: awxSelfTestIntPtr(42),
	}

	err1 := c.ensureSelfTest()
	if err1 == nil {
		t.Fatal("expected error from first ensureSelfTest call")
	}

	err2 := c.ensureSelfTest()
	if err2 == nil {
		t.Fatal("expected cached error from second ensureSelfTest call")
	}
	if launchCalls != 1 {
		t.Fatalf("expected launch to be called once, got %d", launchCalls)
	}
}
