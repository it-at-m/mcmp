package main

import "github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/foreman"

// createForemanClient initializes and returns a configured Foreman API client or an error if the initialization fails.
// It securely configures the client with authentication, TLS verification, retry logic, and performance settings.
func createForemanClient(cfg *Config) (*foreman.Client, error) {
	// TLS certificate verification stays enabled: InsecureSkipVerify is false by
	// the zero value, which matches the former EnableTLSVerify=true.
	foremanConfig := foreman.ClientConfig{
		Username:    cfg.FOREMAN.Username, // Basic authentication username
		Password:    cfg.FOREMAN.Password, // Basic authentication password
		ApiEndpoint: cfg.FOREMAN.APIEndpoint,
	}

	// The logger is injected so the whole EAI writes into one log.
	foremanClient, err := foreman.NewClient(foremanConfig, logger)
	if err != nil {
		return nil, err
	}
	return foremanClient, nil
}
