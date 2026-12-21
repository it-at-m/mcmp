package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// awxLinkFunc is the shared signature of the four AWX link builders.
type awxLinkFunc func(awxURL string, jobID int) (*string, error)

type awxLinkCase struct {
	name   string
	fn     awxLinkFunc
	suffix string // formatted with the job ID
}

func awxLinkCases() []awxLinkCase {
	return []awxLinkCase{
		{name: "getAwxTemplateURL", fn: getAwxTemplateURL, suffix: "/#/templates/job_template/%d/details"},
		{name: "getAwxWorkflowTemplateURL", fn: getAwxWorkflowTemplateURL, suffix: "/#/templates/workflow_job_template/%d/details"},
		{name: "getAwxJobURL", fn: getAwxJobURL, suffix: "/#/jobs/playbook/%d/output"},
		{name: "getAwxWorkflowJobURL", fn: getAwxWorkflowJobURL, suffix: "/#/jobs/workflow/%d/output"},
	}
}

func TestExtractBaseURL(t *testing.T) {
	tests := []struct {
		name       string
		fullURL    string
		want       string
		wantErrMsg string
	}{
		{
			name:    "einfache URL ohne Pfad",
			fullURL: "https://awx.example.com",
			want:    "https://awx.example.com",
		},
		{
			name:    "URL mit API-Pfad",
			fullURL: "https://awx.example.com/api/v2/job_templates/7/",
			want:    "https://awx.example.com",
		},
		{
			name:    "URL mit Port",
			fullURL: "https://127.0.0.1:8043/api/",
			want:    "https://127.0.0.1:8043",
		},
		{
			name:    "http wird auf https angehoben",
			fullURL: "http://127.0.0.1:8043/api/",
			want:    "https://127.0.0.1:8043",
		},
		{
			name:    "URL mit IPv6-Host und Port",
			fullURL: "https://[::1]:8043/api/",
			want:    "https://[::1]:8043",
		},
		{
			name:    "URL mit Query und Fragment",
			fullURL: "https://awx.example.com/api?foo=bar#frag",
			want:    "https://awx.example.com",
		},
		{
			name:    "URL mit Userinfo",
			fullURL: "https://user:pass@awx.example.com/api/",
			want:    "https://awx.example.com",
		},
		{
			name:       "leere URL",
			fullURL:    "",
			wantErrMsg: "AWX URL must not be empty",
		},
		{
			name:       "URL ohne Schema",
			fullURL:    "awx.example.com/api",
			wantErrMsg: "missing host in AWX endpoint",
		},
		{
			name:       "URL ohne Host",
			fullURL:    "/api/v2/job_templates/",
			wantErrMsg: "missing host in AWX endpoint",
		},
		{
			name:       "ungueltige Escape-Sequenz",
			fullURL:    "https://awx.example.com/%zz",
			wantErrMsg: "error parsing AWX endpoint",
		},
		{
			name:       "ungueltiger Port",
			fullURL:    "https://awx.example.com:abc/api",
			wantErrMsg: "error parsing AWX endpoint",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := extractBaseURL(tt.fullURL)

			if tt.wantErrMsg != "" {
				if err == nil {
					t.Fatalf("extractBaseURL(%q): Fehler erwartet, erhalten %q", tt.fullURL, got)
				}
				if got != "" {
					t.Errorf("extractBaseURL(%q): Ergebnis muss leer sein, war %q", tt.fullURL, got)
				}
				if !strings.Contains(err.Error(), tt.wantErrMsg) {
					t.Errorf("extractBaseURL(%q): Fehlermeldung %q enthaelt nicht %q",
						tt.fullURL, err.Error(), tt.wantErrMsg)
				}
				return
			}

			if err != nil {
				t.Fatalf("extractBaseURL(%q): unerwarteter Fehler: %v", tt.fullURL, err)
			}
			if got != tt.want {
				t.Errorf("extractBaseURL(%q) = %q, want %q", tt.fullURL, got, tt.want)
			}
		})
	}
}

func TestGetAwxURLs(t *testing.T) {
	const (
		baseURL = "https://awx.example.com"
		jobID   = 42
		apiURL  = baseURL + "/api/v2/job_templates/"
	)

	for _, tc := range awxLinkCases() {
		t.Run(tc.name+"_gueltige_URL", func(t *testing.T) {
			got, err := tc.fn(apiURL, jobID)
			if err != nil {
				t.Fatalf("unerwarteter Fehler: %v", err)
			}
			if got == nil {
				t.Fatal("Ergebnis ist nil, erwartet wurde ein gesetzter Pointer")
			}

			want := baseURL + fmt.Sprintf(tc.suffix, jobID)
			if *got != want {
				t.Errorf("%s() = %q, want %q", tc.name, *got, want)
			}
		})

		t.Run(tc.name+"_http_wird_zu_https", func(t *testing.T) {
			got, err := tc.fn("http://awx.example.com/api/v2/", jobID)
			if err != nil {
				t.Fatalf("unerwarteter Fehler: %v", err)
			}
			if got == nil {
				t.Fatal("Ergebnis ist nil, erwartet wurde ein gesetzter Pointer")
			}

			want := baseURL + fmt.Sprintf(tc.suffix, jobID)
			if *got != want {
				t.Errorf("%s() = %q, want %q", tc.name, *got, want)
			}
		})

		t.Run(tc.name+"_leere_URL", func(t *testing.T) {
			got, err := tc.fn("", jobID)
			if err == nil {
				t.Fatalf("Fehler erwartet, erhalten %q", deref(got))
			}
			if got != nil {
				t.Errorf("Ergebnis muss nil sein, war %q", *got)
			}
			if !errors.Is(err, errEmptyAwxURL) {
				t.Errorf("unerwartete Fehlermeldung: %q", err.Error())
			}
		})

		t.Run(tc.name+"_URL_ohne_Host", func(t *testing.T) {
			got, err := tc.fn("/api/v2/job_templates/", jobID)
			if err == nil {
				t.Fatalf("Fehler erwartet, erhalten %q", deref(got))
			}
			if got != nil {
				t.Errorf("Ergebnis muss nil sein, war %q", *got)
			}
			if !errors.Is(err, errNoAwxHost) {
				t.Errorf("unerwartete Fehlermeldung: %q", err.Error())
			}
		})

		t.Run(tc.name+"_ungueltige_URL", func(t *testing.T) {
			got, err := tc.fn("https://awx.example.com/%zz", jobID)
			if err == nil {
				t.Fatalf("Fehler erwartet, erhalten %q", deref(got))
			}
			if got != nil {
				t.Errorf("Ergebnis muss nil sein, war %q", *got)
			}

			want := fmt.Sprintf("no AWX URL for job ID %d found", jobID)
			if !strings.Contains(err.Error(), want) {
				t.Errorf("unerwartete Fehlermeldung: %q, erwartet Teil %q", err.Error(), want)
			}
		})

		t.Run(tc.name+"_ungueltige_jobID", func(t *testing.T) {
			got, err := tc.fn(apiURL, 0)
			if err == nil {
				t.Fatalf("Fehler erwartet, erhalten %q", deref(got))
			}
			if got != nil {
				t.Errorf("Ergebnis muss nil sein, war %q", *got)
			}
			if !strings.Contains(err.Error(), "invalid job ID 0") {
				t.Errorf("unerwartete Fehlermeldung: %q", err.Error())
			}
		})
	}
}

func TestBuildAwxMcmpLabelLink(t *testing.T) {
	tests := []struct {
		name       string
		awxURL     string
		labelName  string
		templateID int64
		want       string
		wantErrMsg string
	}{
		{
			name:       "gueltige URL",
			awxURL:     "https://awx.example.com/api/v2/job_templates/",
			labelName:  "mcmp",
			templateID: 7,
			want:       "https://awx.example.com/#/jobs?job.labels__name__exact=mcmp&job.unified_job_template__exact=7",
		},
		{
			name:       "URL mit Port",
			awxURL:     "https://awx.example.com:8043/api/v2/",
			labelName:  "mcmp",
			templateID: 7,
			want:       "https://awx.example.com:8043/#/jobs?job.labels__name__exact=mcmp&job.unified_job_template__exact=7",
		},
		{
			name:       "http wird immer zu https",
			awxURL:     "http://awx.example.com/api/v2/",
			labelName:  "mcmp",
			templateID: 123,
			want:       "https://awx.example.com/#/jobs?job.labels__name__exact=mcmp&job.unified_job_template__exact=123",
		},
		{
			name:       "Label wird URL-kodiert",
			awxURL:     "https://awx.example.com/api/v2/",
			labelName:  "a&b",
			templateID: 1,
			want:       "https://awx.example.com/#/jobs?job.labels__name__exact=a%26b&job.unified_job_template__exact=1",
		},
		{
			name:       "leere AWX-URL",
			awxURL:     "",
			labelName:  "mcmp",
			templateID: 7,
			wantErrMsg: "AWX URL must not be empty",
		},
		{
			name:       "URL ohne Host",
			awxURL:     "/api/v2/job_templates/",
			labelName:  "mcmp",
			templateID: 7,
			wantErrMsg: "missing host in AWX endpoint",
		},
		{
			name:       "ungueltige URL",
			awxURL:     "https://[::1",
			labelName:  "mcmp",
			templateID: 7,
			wantErrMsg: "error parsing AWX endpoint",
		},
		{
			name:       "leerer Label-Name",
			awxURL:     "https://awx.example.com/api/v2/",
			labelName:  "",
			templateID: 7,
			wantErrMsg: "label name must not be empty",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := buildAwxMcmpLabelLink(tt.awxURL, tt.labelName, tt.templateID)

			if tt.wantErrMsg != "" {
				if err == nil {
					t.Fatalf("Fehler erwartet, erhalten %q", got)
				}
				if got != "" {
					t.Errorf("Ergebnis muss leer sein, war %q", got)
				}
				if !strings.Contains(err.Error(), tt.wantErrMsg) {
					t.Errorf("unerwartete Fehlermeldung: %q, erwartet Teil %q", err.Error(), tt.wantErrMsg)
				}
				return
			}

			if err != nil {
				t.Fatalf("unerwarteter Fehler: %v", err)
			}
			if got != tt.want {
				t.Errorf("buildAwxMcmpLabelLink() = %q, want %q", got, tt.want)
			}
		})
	}
}

// deref returns the value of a string pointer, or "" for nil (only used in
// failure messages).
func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
