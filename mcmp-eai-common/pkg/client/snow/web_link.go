package snow

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Default UI link templates. Each template is formatted with the base URL first
// and then filled with the record values, so the templates stored on the client
// contain the base URL already.
//
// The URLs point to the ServiceNow workspaces:
//   - Service Operation Workspace (sow) for change requests and incidents
//   - Service Gateway Workspace (sgw) for CMDB configuration items
const (
	defaultCiLinkTemplate         = "%s/now/sgw/record/%s/%s/"
	defaultAppServiceLinkTemplate = "%s/now/sgw/record/cmdb_ci_service/%s/"
	defaultChangeLinkTemplate     = "%s/now/sow/record/change_request/%s"
	defaultIncidentLinkTemplate   = "%s/now/sow/record/incident/%s"
)

// uiLinkTemplate returns the configured template or the default template with
// the client's base URL already filled in. The remaining placeholders stay as
// "%s" and are filled later by buildUiLink with the record values.
func uiLinkTemplate(configured, defaultTemplate, baseURL string, placeholders int) string {
	if configured != "" {
		return configured
	}
	args := make([]any, 0, placeholders+1)
	args = append(args, baseURL)
	for range placeholders {
		args = append(args, "%s")
	}
	return fmt.Sprintf(defaultTemplate, args...)
}

// buildUiLink fills a UI link template. The number of placeholders must match
// the number of values, otherwise the template is misconfigured.
func buildUiLink(template string, values ...string) (string, error) {
	if strings.TrimSpace(template) == "" {
		return "", errors.New("link template must not be empty")
	}
	if placeholders := strings.Count(template, "%s"); placeholders != len(values) {
		return "", fmt.Errorf("link template %q expects %d value(s), got %d", template, placeholders, len(values))
	}

	escaped := make([]any, 0, len(values))
	for _, value := range values {
		escaped = append(escaped, url.PathEscape(strings.TrimSpace(value)))
	}
	return fmt.Sprintf(template, escaped...), nil
}

// requireSysID validates the mandatory sys_id parameter of a UI link.
func requireSysID(sysID string) error {
	if strings.TrimSpace(sysID) == "" {
		return errors.New("sysId parameter cannot be empty")
	}
	return nil
}

// GetCIURL returns the web UI link of a CI in the ServiceNow Service Gateway
// (sgw) Workspace. sysClass is the ServiceNow table of the CI
// (e.g. "cmdb_ci_linux_server"); it defaults to "cmdb_ci" if not set.
func (c *Client) GetCIURL(sysClass, sysID string) (string, error) {
	if err := requireSysID(sysID); err != nil {
		return "", err
	}
	table := strings.TrimSpace(sysClass)
	if table == "" {
		table = "cmdb_ci"
	}
	return buildUiLink(c.ciLinkTemplate, table, sysID)
}

// GetAppServiceURL returns the web UI link of an appservice in the ServiceNow
// Service Gateway (sgw) Workspace.
func (c *Client) GetAppServiceURL(sysID string) (string, error) {
	if err := requireSysID(sysID); err != nil {
		return "", err
	}
	return buildUiLink(c.appServiceLinkTemplate, sysID)
}

// GetChangeURL returns the web UI link of a change request in the ServiceNow
// Service Operation Workspace (sow).
func (c *Client) GetChangeURL(sysID string) (string, error) {
	if err := requireSysID(sysID); err != nil {
		return "", err
	}
	return buildUiLink(c.changeLinkTemplate, sysID)
}

// GetIncidentURL returns the web UI link of an incident in the ServiceNow
// Service Operation Workspace (sow).
func (c *Client) GetIncidentURL(sysID string) (string, error) {
	if err := requireSysID(sysID); err != nil {
		return "", err
	}
	return buildUiLink(c.incidentLinkTemplate, sysID)
}
