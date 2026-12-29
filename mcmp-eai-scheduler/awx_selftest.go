package main

import (
	"errors"
	"fmt"
	"time"
)

var (
	awxSelfTestInitialWait  = 4 * time.Second
	awxSelfTestPollInterval = 2 * time.Second
	awxSelfTestTimeout      = 2 * time.Minute
)

type selfTestRunner struct {
	launch func(templateID int) (int, error)
	poll   func(jobID int) (string, error)
}

var newSelfTestRunner = func(c *awxClientConfig) (*selfTestRunner, error) {
	client, err := c.Client()
	if err != nil {
		return nil, err
	}
	return &selfTestRunner{
		launch: func(templateID int) (int, error) {
			jobResult, err := client.WorkflowJobTemplateService.Launch(templateID, map[string]interface{}{}, map[string]string{})
			if err != nil {
				return 0, err
			}
			return jobResult.JobID(), nil
		},
		poll: func(jobID int) (string, error) {
			workflowJob, err := client.WorkflowJobService.GetWorkflowJob(jobID, nil)
			if err != nil {
				return "", err
			}
			return workflowJob.Status, nil
		},
	}, nil
}

// runSelfTest launches the configured self-test workflow and waits until it
// finishes. It returns nil only when the workflow completed successfully.
func (c *awxClientConfig) runSelfTest() error {
	if c.selfTestWorkflowTemplateID == nil || *c.selfTestWorkflowTemplateID <= 0 {
		return errors.New("AWX self-test workflow template ID is not configured")
	}

	runner, err := newSelfTestRunner(c)
	if err != nil {
		return fmt.Errorf("failed to create AWX client for self-test: %w", err)
	}

	templateID := *c.selfTestWorkflowTemplateID
	awxJobID, err := runner.launch(int(templateID))
	if err != nil {
		// A failed launch means there is nothing to poll, so abort immediately.
		return fmt.Errorf("failed to launch AWX self-test workflow %d: %w", templateID, err)
	}
	if awxJobID <= 0 {
		return errors.New("AWX self-test workflow launch returned no job ID")
	}

	logger.Info("  -> AWX self-test workflow launched",
		"awxId", c.id, "templateId", templateID, "awxJobId", awxJobID)

	time.Sleep(awxSelfTestInitialWait)

	deadline := time.After(awxSelfTestTimeout)

	for {
		status, err := runner.poll(awxJobID)
		if err != nil {
			return fmt.Errorf("failed to poll AWX self-test workflow %d: %w", awxJobID, err)
		}

		switch status {
		case "successful":
			return nil
		case "failed", "error", "canceled", "timeout":
			return fmt.Errorf("AWX self-test workflow %d finished with status %q", awxJobID, status)
		}

		logger.DebugPrintf("AWX self-test workflow %d is still running: status=%s", awxJobID, status)

		select {
		case <-deadline:
			return fmt.Errorf("AWX self-test workflow %d timed out after %s", awxJobID, awxSelfTestTimeout)
		case <-time.After(awxSelfTestPollInterval):
		}
	}
}

// ensureSelfTest runs the self-test workflow at most once per scheduler run.
// It is only called on the launch path, so instances without a job in this run
// do not start a self-test workflow. A nil return means launching is allowed.
func (c *awxClientConfig) ensureSelfTest() error {
	if !c.selfTestEnabled {
		return nil
	}
	c.selfTestOnce.Do(func() {
		c.selfTestErr = c.runSelfTest()
		if c.selfTestErr != nil {
			logger.Error("AWX self-test failed", "awxId", c.id, "error", c.selfTestErr)
		}
	})
	return c.selfTestErr
}
