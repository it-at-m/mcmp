package main

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
)

// UI path fragments of the AWX web frontend. They are used as format
// strings, so the job ID placeholder must stay a single %d.
const (
	pathJobTemplate      = "templates/job_template/%d/details"
	pathWorkflowTemplate = "templates/workflow_job_template/%d/details"
	pathJobOutput        = "jobs/playbook/%d/output"
	pathWorkflowOutput   = "jobs/workflow/%d/output"
)

// awxScheme is the only scheme AWX is reachable through. Generated links
// always use it, regardless of the scheme configured for the API endpoint.
const awxScheme = "https"

var (
	// errEmptyAwxURL is returned when no AWX endpoint was configured.
	errEmptyAwxURL = errors.New("AWX URL must not be empty")
	// errNoAwxHost is returned when the endpoint does not carry a host.
	errNoAwxHost = errors.New("missing host in AWX endpoint")
)

// extractBaseURL validates fullURL and returns it reduced to "https://<host>",
// dropping userinfo, path, query and fragment. AWX is only reachable via
// HTTPS, so any other scheme is normalised away instead of being rejected.
func extractBaseURL(fullURL string) (string, error) {
	if fullURL == "" {
		return "", errEmptyAwxURL
	}

	parsed, err := url.Parse(fullURL)
	if err != nil {
		return "", fmt.Errorf("error parsing AWX endpoint: %w", err)
	}
	if parsed.Host == "" {
		return "", errNoAwxHost
	}

	return fmt.Sprintf("%s://%s", awxScheme, parsed.Host), nil
}

// ptr converts a (value, error) pair into a (pointer, error) pair.
func ptr[T any](value T, err error) (*T, error) {
	if err != nil {
		return nil, err
	}
	return &value, nil
}

// awxDeepLink builds a link to a job-scoped page of the AWX web UI.
func awxDeepLink(awxURL, pathFormat string, jobID int) (string, error) {
	if jobID <= 0 {
		return "", fmt.Errorf("invalid job ID %d", jobID)
	}

	base, err := extractBaseURL(awxURL)
	if err != nil {
		return "", fmt.Errorf("no AWX URL for job ID %d found: %w", jobID, err)
	}

	return fmt.Sprintf("%s/#/%s", base, fmt.Sprintf(pathFormat, jobID)), nil
}

// getAwxTemplateURL links to a job template.
func getAwxTemplateURL(awxURL string, jobID int) (*string, error) {
	return ptr(awxDeepLink(awxURL, pathJobTemplate, jobID))
}

// getAwxWorkflowTemplateURL links to a workflow job template.
func getAwxWorkflowTemplateURL(awxURL string, jobID int) (*string, error) {
	return ptr(awxDeepLink(awxURL, pathWorkflowTemplate, jobID))
}

// getAwxJobURL links to the output of a playbook job.
func getAwxJobURL(awxURL string, jobID int) (*string, error) {
	return ptr(awxDeepLink(awxURL, pathJobOutput, jobID))
}

// getAwxWorkflowJobURL links to the output of a workflow job.
func getAwxWorkflowJobURL(awxURL string, jobID int) (*string, error) {
	return ptr(awxDeepLink(awxURL, pathWorkflowOutput, jobID))
}

// buildAwxMcmpLabelLink builds a link that lists all jobs of the given
// template carrying the given label.
func buildAwxMcmpLabelLink(awxURL, labelName string, templateID int64) (string, error) {
	if labelName == "" {
		return "", errors.New("label name must not be empty")
	}

	base, err := extractBaseURL(awxURL)
	if err != nil {
		return "", err
	}

	query := url.Values{
		"job.labels__name__exact":         {labelName},
		"job.unified_job_template__exact": {strconv.FormatInt(templateID, 10)},
	}

	return fmt.Sprintf("%s/#/jobs?%s", base, query.Encode()), nil
}
