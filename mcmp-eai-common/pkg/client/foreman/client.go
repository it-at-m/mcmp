package foreman

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/httpclient"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
)

// URL constants for Foreman API endpoints
const (
	urlHosts               = "%s/hosts"
	urlHost                = "%s/hosts/%s"
	MaxParallelQueries     = 5
	DefaultParallelQueries = 3
	MaxHostsPerPage        = 100000
	DefaultTimeout         = 120 * time.Second
	MaxRetries             = 3
	DefaultRetryDelay      = 5 * time.Second
)

// NewClient creates and initializes a new Foreman client instance with Basic
// Authentication. The logger is injected by the caller so the whole EAI writes
// into one log; the client no longer builds its own DebugLogger.
func NewClient(config ClientConfig, logger logging.Logger) (*Client, error) {
	// Validate required configuration parameters
	if config.Username == "" {
		return nil, fmt.Errorf("username is required")
	}
	if config.Password == "" {
		return nil, fmt.Errorf("password is required")
	}
	if config.ApiEndpoint == "" {
		return nil, fmt.Errorf("API endpoint is required")
	}
	if config.RequestTimeout == 0 {
		config.RequestTimeout = DefaultTimeout
	}
	if config.MaxRetries == 0 {
		config.MaxRetries = MaxRetries
	}
	if config.RetryDelay == 0 {
		config.RetryDelay = DefaultRetryDelay
	}
	if logger == nil {
		logger = logging.NewNoOpLogger()
	}

	c := &Client{
		logger: logger,
		config: config,
	}

	// Format all API endpoint URLs with the provided endpoint
	c.urlHosts = fmt.Sprintf(urlHosts, config.ApiEndpoint)
	c.urlHost = fmt.Sprintf(urlHost, config.ApiEndpoint, "%s") // %s placeholder für ID

	httpclientConfig := httpclient.Config{
		Username:           config.Username,
		Password:           config.Password,
		InsecureSkipVerify: config.InsecureSkipVerify,
		RequestTimeout:     config.RequestTimeout,
		MaxRetries:         config.MaxRetries,
		RetryDelay:         config.RetryDelay,
		ProxyURL:           config.ProxyURL,
	}

	client, err := httpclient.NewClient(httpclientConfig, logger)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize http client: %w", err)
	}

	c.httpClient = client
	return c, nil
}

// buildQueryString erstellt Query-String aus QueryParams
func (c *Client) buildQueryString(params QueryParams) string {
	values := url.Values{}

	if params.Page > 0 {
		values.Set("page", strconv.Itoa(params.Page))
	}
	if params.PerPage > 0 {
		values.Set("per_page", strconv.Itoa(params.PerPage))
	}
	if params.Search != "" {
		values.Set("search", params.Search)
	}
	if params.OrderBy != "" {
		values.Set("order", params.OrderBy)
		if params.OrderDir != "" {
			values.Set("order", params.OrderBy+" "+params.OrderDir)
		}
	}
	if params.ThinResults {
		values.Set("thin", "true")
	}

	if len(values) > 0 {
		return "?" + values.Encode()
	}
	return ""
}

// GetAllHostsWithContext retrieves all hosts with context support
func (c *Client) GetAllHostsWithContext(ctx context.Context) ([]Host, error) {
	params := DefaultQueryParams()
	params.PerPage = MaxHostsPerPage
	return c.GetHostsWithParams(ctx, params)
}

func (c *Client) GetHostsWithParams(ctx context.Context, params QueryParams) ([]Host, error) {
	queryString := c.buildQueryString(params)
	requestURL := c.urlHosts + queryString

	var hostResponse HostResponse
	if err := c.httpClient.GetJSON(ctx, requestURL, &hostResponse); err != nil {
		return nil, fmt.Errorf("getting hosts failed: %w", err)
	}

	return hostResponse.Results, nil
}

// GetHostWithContext retrieves a specific host with context support and robust JSON parsing
func (c *Client) GetHostWithContext(ctx context.Context, id string) (*Host, error) {
	requestURL := fmt.Sprintf(c.urlHost, id)

	var host Host
	if err := c.httpClient.GetJSON(ctx, requestURL, &host); err != nil {
		return nil, fmt.Errorf("getting host %s failed: %w", id, err)
	}

	return &host, nil
}

// GetHostByNameWithContext retrieves a host by name with context support
func (c *Client) GetHostByNameWithContext(ctx context.Context, name string) (*Host, error) {
	params := DefaultQueryParams()
	params.Search = "name = " + name
	params.PerPage = 1

	hosts, err := c.GetHostsWithParams(ctx, params)
	if err != nil {
		return nil, err
	}

	if len(hosts) == 0 {
		return nil, nil
	}

	return &hosts[0], nil
}

// GetHostByName retrieves a host by name using search.
func (c *Client) GetHostByName(name string) (*Host, error) {
	return c.GetHostByNameWithContext(context.Background(), name)
}
