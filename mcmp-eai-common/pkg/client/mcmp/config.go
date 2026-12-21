package mcmp

import (
	"fmt"
	"strings"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/oauth2client"
)

// Config embeds the base OAuth2 configuration and adds MCMP-specific fields.
//
// Every field carries an explicit mapstructure tag: with implicit matching a
// rename in Go would silently break the TOML compatibility.
type Config struct {
	oauth2client.Config    `mapstructure:",squash"`
	Enabled                *bool  `mapstructure:"Enabled"`
	DiscoveryBackend       bool   `mapstructure:"DiscoveryBackend"`
	DatabaseServerEndpoint string `mapstructure:"DatabaseServerEndpoint"`
}

// IsEnabled returns true when Enabled is not set (nil) or explicitly true.
// This keeps existing TOMLs without an Enabled key working as before.
func (c *Config) IsEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// ClientConfig holds runtime configuration for the MCMP client.
type ClientConfig struct {
	oauth2client.ClientConfig
	DiscoveryBackend       bool
	DatabaseServerEndpoint string
}

// ToClientConfig converts Config to ClientConfig.
func (c *Config) ToClientConfig() ClientConfig {
	return ClientConfig{
		ClientConfig:           c.Config.ToClientConfig(),
		DiscoveryBackend:       c.DiscoveryBackend,
		DatabaseServerEndpoint: c.DatabaseServerEndpoint,
	}
}

// Validate checks the inherited OAuth2 configuration and additionally requires the
// MCMP API endpoint, which is mandatory for every configured backend.
//
// This method shadows oauth2client.Config.Validate() for mcmp.Config, so all EAIs
// automatically validate the endpoint without having to duplicate the check.
func (c *Config) Validate() error {
	if !c.IsEnabled() {
		return nil
	}
	if err := c.Config.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(c.ApiEndpoint) == "" {
		return fmt.Errorf("MCMP API endpoint is required")
	}
	// Without this check a discovery backend runs until the first API call and
	// then fails deep inside the data source construction.
	if c.DiscoveryBackend && strings.TrimSpace(c.DatabaseServerEndpoint) == "" {
		return fmt.Errorf("MCMP DatabaseServerEndpoint is required when DiscoveryBackend is enabled")
	}
	return nil
}
