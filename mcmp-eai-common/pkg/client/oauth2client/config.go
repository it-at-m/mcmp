package oauth2client

import (
	"fmt"
	"strings"
	"time"
)

const (
	defaultRequestTimeout        = 30 * time.Second
	defaultConnectTimeout        = 60 * time.Second
	defaultReadTimeout           = 60 * time.Second
	defaultRetryDelay            = 2 * time.Second
	defaultIdleConnTimeout       = 90 * time.Second
	defaultTLSHandshakeTimeout   = 10 * time.Second
	defaultExpectContinueTimeout = 1 * time.Second

	defaultMaxRetries          = 3
	defaultMaxIdleConns        = 100
	defaultMaxIdleConnsPerHost = 10
)

// Grant types accepted by Validate.
const (
	GrantTypeClientCredentials = "client_credentials"
	GrantTypePassword          = "password"
)

// secondsOrDefault converts a number of seconds into a duration, falling back to
// def when the value is not positive.
func secondsOrDefault(seconds int, def time.Duration) time.Duration {
	if seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	return def
}

// intOrDefault returns v if it is positive, def otherwise.
func intOrDefault(v, def int) int {
	if v > 0 {
		return v
	}
	return def
}

// Config contains settings for an OAuth2-enabled API client.
// This struct is designed to be embedded in application configuration files (TOML)
// and provides all necessary OAuth2 and API endpoint settings.
// Resource Owner Password Credentials (ROPC) Flow : OAuthUsername + OAuthPassword + OAuthGrantType = "password"
// Client Credentials Flow : OAuthClientId + OAuthClientSecret + OAuthGrantType = "" or "client_credentials"
type Config struct {
	OAuthUrl                     string // OAuth2 authentication server base URL
	OAuthRealm                   string // OAuth2 realm name where the client is configured
	OAuthClientId                string // OAuth2 client identifier
	OAuthClientSecret            string // OAuth2 client secret for authentication
	OAuthUsername                string // Username for password grant flow
	OAuthPassword                string // Password for password grant flow
	OAuthGrantType               string // Grant type: "client_credentials" or "password"
	OAuthScope                   string // OAuth2 scope (optional, for password grant or client credentials)
	OAuthTokenUrl                string
	ApiEndpoint                  string // Optional API endpoint URL for requests (can be empty if not needed)
	RequestTimeoutSeconds        int    // HTTP request timeout in seconds (default: 30)
	ConnectTimeoutSeconds        int    // Connection establishment timeout in seconds (default: 60)
	ReadTimeoutSeconds           int    // Response header read timeout in seconds (default: 60)
	MaxRetries                   int    // Retries for transient errors: 0 = default (3), >0 = exactly that many, <0 = disabled
	RetryDelaySeconds            int    // Delay between retries in seconds (default: 2)
	MaxIdleConns                 int    // Maximum idle connections (default: 100)
	IdleConnTimeoutSeconds       int    // Idle connection timeout in seconds (default: 90)
	TLSHandshakeTimeoutSeconds   int    // TLS handshake timeout in seconds (default: 10)
	ExpectContinueTimeoutSeconds int    // Expect continue timeout in seconds (default: 1)
	MaxIdleConnsPerHost          int    // Maximum idle connections per host (default: 10)
	MaxConnsPerHost              int    // Maximum connections per host (default: 0, unlimited)

	// InsecureSkipVerify disables TLS certificate verification.
	// The zero value (false) keeps verification enabled; this is the only way to
	// turn it off, so a missing or misspelled TOML key can never silently
	// downgrade the connection.
	InsecureSkipVerify bool

	// EnableTLSVerify is deprecated and no longer evaluated: verification is
	// always enabled unless InsecureSkipVerify is set. The field is retained so
	// existing struct literals keep compiling.
	//
	// Deprecated: use InsecureSkipVerify.
	EnableTLSVerify bool
}

// grantType returns the configured grant type, defaulting to client credentials.
func (c *Config) grantType() string {
	if gt := strings.TrimSpace(c.OAuthGrantType); gt != "" {
		return gt
	}
	return GrantTypeClientCredentials
}

// Validate checks if all required configuration fields are set.
//
// Validate deliberately has no side effects. The previous implementation wrote
// the default grant type back into the receiver, which silently lost the
// default as soon as a caller iterated over a slice of values
// (for _, c := range cfgs { c.Validate() } validates a copy).
func (c *Config) Validate() error {
	grantType := c.grantType()

	if grantType != GrantTypeClientCredentials && grantType != GrantTypePassword {
		return fmt.Errorf("OAuth grant type must be '%s' or '%s'", GrantTypeClientCredentials, GrantTypePassword)
	}
	if c.OAuthUrl == "" {
		return fmt.Errorf("OAuth2 URL is required")
	}

	if grantType == GrantTypeClientCredentials {
		if c.OAuthRealm == "" {
			return fmt.Errorf("OAuth2 realm is required for client credentials")
		}
		if c.OAuthClientId == "" {
			return fmt.Errorf("OAuth2 client ID is required")
		}
		if c.OAuthClientSecret == "" {
			return fmt.Errorf("OAuth2 client secret is required")
		}
	} else {
		if c.OAuthUsername == "" {
			return fmt.Errorf("OAuth2 username is required for password grant")
		}
		if c.OAuthPassword == "" {
			return fmt.Errorf("OAuth2 password is required for password grant")
		}
	}

	var problems []string
	if c.RequestTimeoutSeconds < 0 {
		problems = append(problems, "request timeout seconds cannot be negative")
	}
	if c.ConnectTimeoutSeconds < 0 {
		problems = append(problems, "connect timeout seconds cannot be negative")
	}
	if c.ReadTimeoutSeconds < 0 {
		problems = append(problems, "read timeout seconds cannot be negative")
	}
	if c.RetryDelaySeconds < 0 {
		problems = append(problems, "retry delay seconds cannot be negative")
	}
	if c.MaxIdleConns < 0 {
		problems = append(problems, "max idle connections cannot be negative")
	}
	if c.IdleConnTimeoutSeconds < 0 {
		problems = append(problems, "idle connection timeout seconds cannot be negative")
	}
	if c.TLSHandshakeTimeoutSeconds < 0 {
		problems = append(problems, "TLS handshake timeout seconds cannot be negative")
	}
	if c.ExpectContinueTimeoutSeconds < 0 {
		problems = append(problems, "expect continue timeout seconds cannot be negative")
	}
	if c.MaxIdleConnsPerHost < 0 {
		problems = append(problems, "max idle connections per host cannot be negative")
	}
	if c.MaxConnsPerHost < 0 {
		problems = append(problems, "max connections per host cannot be negative")
	}

	if len(problems) > 0 {
		return fmt.Errorf("invalid OAuth2 configuration: %s", strings.Join(problems, "; "))
	}
	return nil
}

// ToClientConfig converts the Config to a ClientConfig for creating a new OAuth2 client.
//
// It returns a new value instead of mutating the receiver, and all repeated
// "use the value or fall back to the default" blocks are delegated to the
// secondsOrDefault / intOrDefault helpers.
func (c *Config) ToClientConfig() ClientConfig {
	clientConfig := ClientConfig{
		AuthServerURL:      c.OAuthUrl,
		Realm:              c.OAuthRealm,
		ClientID:           c.OAuthClientId,
		ClientSecret:       c.OAuthClientSecret,
		Username:           c.OAuthUsername,
		Password:           c.OAuthPassword,
		GrantType:          c.grantType(),
		TokenURL:           c.OAuthTokenUrl,
		ApiEndpoint:        c.ApiEndpoint,
		InsecureSkipVerify: c.InsecureSkipVerify,
	}

	// Set Scopes if OAuthScope is provided
	if scope := strings.TrimSpace(c.OAuthScope); scope != "" {
		clientConfig.Scopes = []string{scope}
	}

	clientConfig.RequestTimeout = secondsOrDefault(c.RequestTimeoutSeconds, defaultRequestTimeout)
	clientConfig.ConnectTimeout = secondsOrDefault(c.ConnectTimeoutSeconds, defaultConnectTimeout)
	clientConfig.ReadTimeout = secondsOrDefault(c.ReadTimeoutSeconds, defaultReadTimeout)
	clientConfig.RetryDelay = secondsOrDefault(c.RetryDelaySeconds, defaultRetryDelay)
	clientConfig.IdleConnTimeout = secondsOrDefault(c.IdleConnTimeoutSeconds, defaultIdleConnTimeout)
	clientConfig.TLSHandshakeTimeout = secondsOrDefault(c.TLSHandshakeTimeoutSeconds, defaultTLSHandshakeTimeout)
	clientConfig.ExpectContinueTimeout = secondsOrDefault(c.ExpectContinueTimeoutSeconds, defaultExpectContinueTimeout)

	// MaxRetries: 0 keeps the historical "use the default" meaning so existing
	// TOMLs without the key do not silently lose their retries. A negative value
	// disables retries explicitly, which was previously impossible.
	switch {
	case c.MaxRetries < 0:
		clientConfig.MaxRetries = 0
	case c.MaxRetries > 0:
		clientConfig.MaxRetries = c.MaxRetries
	default:
		clientConfig.MaxRetries = defaultMaxRetries
	}

	clientConfig.MaxIdleConns = intOrDefault(c.MaxIdleConns, defaultMaxIdleConns)
	clientConfig.MaxIdleConnsPerHost = intOrDefault(c.MaxIdleConnsPerHost, defaultMaxIdleConnsPerHost)

	// 0 disables the per-host limit, so only negative values fall back.
	if c.MaxConnsPerHost < 0 {
		clientConfig.MaxConnsPerHost = 0
	} else {
		clientConfig.MaxConnsPerHost = c.MaxConnsPerHost
	}

	return clientConfig
}
