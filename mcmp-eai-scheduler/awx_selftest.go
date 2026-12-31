package main

import (
	"errors"
	"fmt"
	"time"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
)

var (
	awxSelfTestInitialWait  = 4 * time.Second
	awxSelfTestPollInterval = 2 * time.Second
	awxSelfTestTimeout      = 2 * time.Minute
)

// selfTestRunner abstracts launching and polling of a self-test template, so the
// self-test logic is independent of whether the template is a job template or a
// workflow job template.
type selfTestRunner struct {
	launch func(templateID int) (int, error)
	poll   func(jobID int) (string, error)
}

// effectiveSelfTestTemplateType returns the template type of the self-test. An empty
// value defaults to a job template, matching the DB default of
// cmp.config_awx.self_test_template_type ('template').
func (c *awxClientConfig) effectiveSelfTestTemplateType() db.AwxTemplateType {
	if c.selfTestTemplateType == "" {
		return db.AwxTemplateTypeTemplate
	}
	return c.selfTestTemplateType
}

// selfTestTemplateLabel returns a human readable name of the configured self-test
// template kind for log and error messages.
func (c *awxClientConfig) selfTestTemplateLabel() string {
	if c.effectiveSelfTestTemplateType() == db.AwxTemplateTypeWorkflow {
		return "workflow job template"
	}
	return "job template"
}

var newSelfTestRunner = func(c *awxClientConfig) (*selfTestRunner, error) {
	templateType := c.effectiveSelfTestTemplateType()
	switch templateType {
	case db.AwxTemplateTypeTemplate, db.AwxTemplateTypeWorkflow:
	default:
		return nil, fmt.Errorf("unsupported AWX self-test template type %q", c.selfTestTemplateType)
	}

	client, err := c.Client()
	if err != nil {
		return nil, err
	}

	if templateType == db.AwxTemplateTypeWorkflow {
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
				if workflowJob == nil {
					return "", fmt.Errorf("AWX returned no workflow job for ID %d", jobID)
				}
				return workflowJob.Status, nil
			},
		}, nil
	}

	return &selfTestRunner{
		launch: func(templateID int) (int, error) {
			jobResult, err := client.JobTemplateService.Launch(templateID, map[string]interface{}{}, map[string]string{})
			if err != nil {
				return 0, err
			}
			return jobResult.JobID(), nil
		},
		poll: func(jobID int) (string, error) {
			jobDetails, err := client.JobService.GetJob(jobID, nil)
			if err != nil {
				return "", err
			}
			if jobDetails == nil {
				return "", fmt.Errorf("AWX returned no job for ID %d", jobID)
			}
			return jobDetails.Status, nil
		},
	}, nil
}

// runSelfTest launches the configured self-test template (job template or workflow
// job template, depending on the configured self-test template type) and waits until
// it finishes. It returns nil only when the job completed successfully.
func (c *awxClientConfig) runSelfTest() error {
	if c.selfTestTemplateID == nil || *c.selfTestTemplateID <= 0 {
		return errors.New("AWX self-test template ID is not configured")
	}

	switch c.effectiveSelfTestTemplateType() {
	case db.AwxTemplateTypeTemplate, db.AwxTemplateTypeWorkflow:
	default:
		return fmt.Errorf("unsupported AWX self-test template type %q", c.selfTestTemplateType)
	}

	runner, err := newSelfTestRunner(c)
	if err != nil {
		return fmt.Errorf("failed to create AWX client for self-test: %w", err)
	}

	kind := c.selfTestTemplateLabel()
	templateID := *c.selfTestTemplateID
	awxJobID, err := runner.launch(int(templateID))
	if err != nil {
		// A failed launch means there is nothing to poll, so abort immediately.
		return fmt.Errorf("failed to launch AWX self-test %s %d: %w", kind, templateID, err)
	}
	if awxJobID <= 0 {
		return fmt.Errorf("AWX self-test %s launch returned no job ID", kind)
	}

	logger.Info("  -> AWX self-test launched",
		"awxId", c.id,
		"templateType", c.effectiveSelfTestTemplateType(),
		"templateId", templateID,
		"awxJobId", awxJobID)

	time.Sleep(awxSelfTestInitialWait)

	deadline := time.After(awxSelfTestTimeout)

	for {
		status, err := runner.poll(awxJobID)
		if err != nil {
			return fmt.Errorf("failed to poll AWX self-test %s job %d: %w", kind, awxJobID, err)
		}

		switch status {
		case "successful":
			return nil
		case "failed", "error", "canceled", "timeout":
			return fmt.Errorf("AWX self-test %s job %d finished with status %q", kind, awxJobID, status)
		}

		logger.DebugPrintf("AWX self-test %s job %d is still running: status=%s", kind, awxJobID, status)

		select {
		case <-deadline:
			return fmt.Errorf("AWX self-test %s job %d timed out after %s", kind, awxJobID, awxSelfTestTimeout)
		case <-time.After(awxSelfTestPollInterval):
		}
	}
}

// ensureSelfTest runs the self-test at most once per scheduler run.
// It is only called on the launch path, so instances without a job in this run
// do not start a self-test job. A nil return means launching is allowed.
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
