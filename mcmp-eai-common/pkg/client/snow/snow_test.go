package snow

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
)

// errTestHTTPClient ist der zugrunde liegende Transportfehler aller
// "http client error"-Testfälle. Als Sentinel auf Paketebene erlaubt er,
// die Fehlerkette mit errors.Is zu prüfen, statt Fehlertexte zu vergleichen.
var errTestHTTPClient = errors.New("http client error")

// MockHttpClient provides a mock implementation of HTTP client for testing purposes.
// This mock allows unit tests to simulate various HTTP response scenarios without
// making actual network requests to external services.
//
// The mock uses a function field (DoFunc) that can be configured by test cases
// to return specific responses or errors, enabling comprehensive testing of
// HTTP client interactions and error handling paths.
type MockHttpClient struct {
	// DoFunc is a configurable function that simulates the http.Client.Do method.
	// Test cases can set this function to return specific HTTP responses or errors
	// to test different scenarios such as successful responses, network errors,
	// invalid JSON, or various HTTP status codes.
	DoFunc func(req *http.Request) (*http.Response, error)
}

// wantNetworkError describes the expected properties of a *NetworkError.
type wantNetworkError struct {
	Method      string // expected HTTP method
	URLContains string // substring the request URL must contain
	ErrIs       error  // sentinel the wrapped transport error must match
}

// wantAPIError describes the expected properties of an *APIError.
type wantAPIError struct {
	StatusCode int    // expected HTTP status code
	Message    string // expected ServiceNow message (empty = don't check)
}

// Do executes the configured DoFunc to simulate an HTTP request.
// This method satisfies the HTTP client interface used by the ServiceNow client.
//
// Parameters:
//   - req: The HTTP request to be executed (typically ignored in mock scenarios)
//
// Returns:
//   - *http.Response: The HTTP response as configured by the test case
//   - error: Any error as configured by the test case
func (m *MockHttpClient) Do(req *http.Request) (*http.Response, error) {
	return m.DoFunc(req)
}

// TestGetAppServices validates the GetAppServices method functionality across multiple scenarios.
// This comprehensive test suite covers both successful operations and various error conditions
// to ensure robust error handling and proper data parsing.
//
// Test scenarios covered:
// - Valid JSON response with complete application service data
// - Invalid/malformed JSON response handling
// - Non-200 HTTP status code handling
// - HTTP client network errors
// - Empty response handling
//
// Each test case verifies both the returned data structure and error conditions
// to ensure the method behaves correctly in all situations.
func TestGetAppServices(t *testing.T) {
	// Define comprehensive test cases covering success and failure scenarios
	tests := []struct {
		name           string            // Descriptive name for the test case
		httpResponse   *http.Response    // Mock HTTP response to return
		httpError      error             // Mock HTTP error to return
		expectedResult []AppService      // Expected parsed application services
		expectedError  error             // Expected error condition
		wantNetwork    *wantNetworkError // Expected *NetworkError in the error chain
		wantAPI        *wantAPIError     // Expected *APIError in the error chain
	}{
		{
			// Test case: Valid response with complete application service data
			// This tests the happy path where ServiceNow returns well-formed JSON
			// containing all required fields for application services
			name: "valid response",
			httpResponse: &http.Response{
				StatusCode: http.StatusOK,
				Body: io.NopCloser(strings.NewReader(`
{
  "result": [{
    "sys_id": "00000000000000000000000000000001",
    "name": "Service P",
    "number": "SNSVC0000001",
    "change_control": "00000000000000000000000000000002",
    "assignment_group": "00000000000000000000000000000003",
    "used_for": "Production",
    "environment": "Production",
    "owned_by": {
      "sys_id": "00000000000000000000000000000004",
      "name": "Anonymized User A",
      "email": "anonymized.user.a@example.com",
      "department": "Team 1",
      "company": "Example Corp",
      "user_id": "anonymized.user.a",
      "source": null,
      "locked_out": true,
      "active": false
    },
    "service_owner_delegate": {
      "sys_id": "00000000000000000000000000000005",
      "name": "Anonymized User B",
      "email": "anonymized.user.b@example.com",
      "department": "Team 2",
      "company": "Example Corp",
      "user_id": "anonymized.user.b",
      "source": null,
      "locked_out": false,
      "active": true
    },
    "csw_enforced": false,
    "deprecated_do_not_use_for_new_development_business_service_number": [
      "BSN0000001",
      "BSN0000002"
    ]
  }]
}
`)),
			},
			expectedResult: []AppService{
				{
					SysID:          "00000000000000000000000000000001",
					Name:           "Service P",
					Number:         "SNSVC0000001",
					ChangeControl:  "00000000000000000000000000000002",
					AssignmenGroup: "00000000000000000000000000000003",
					UsedFor:        "Production",
					Environment:    "Production",
					CSWEnforced:    false,
					OwnedBy: User{
						SysID:      "00000000000000000000000000000004",
						Name:       "Anonymized User A",
						Email:      "anonymized.user.a@example.com",
						Department: "Team 1",
						Company:    "Example Corp",
						UserID:     "anonymized.user.a",
						LockedOut:  true,
						Active:     false,
					},
					ServiceOwnerDelegate: User{
						SysID:      "00000000000000000000000000000005",
						Name:       "Anonymized User B",
						Email:      "anonymized.user.b@example.com",
						Department: "Team 2",
						Company:    "Example Corp",
						UserID:     "anonymized.user.b",
						LockedOut:  false,
						Active:     true,
					},
					BusinessServiceNumbers: []string{
						"BSN0000001",
						"BSN0000002",
					},
				},
			},
			expectedError: nil,
		},
		{
			// Test case: Invalid JSON response handling
			// This tests the error handling when ServiceNow returns malformed JSON
			// ensuring the application doesn't crash on parsing errors
			name: "invalid JSON response",
			httpResponse: &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"result":[{`)),
			},
			expectedResult: nil,
			expectedError:  errors.New("unexpected end of JSON input"),
		},
		{
			// Test case: Non-200 HTTP status code handling
			// This tests the error handling when ServiceNow API returns server errors
			// ensuring proper error propagation for debugging
			name: "non-200 status code",
			httpResponse: &http.Response{
				StatusCode: http.StatusInternalServerError,
				Body:       io.NopCloser(strings.NewReader(``)),
			},
			expectedResult: nil,
			expectedError:  errors.New("HTTP status code: 500"),
			wantAPI:        &wantAPIError{StatusCode: http.StatusInternalServerError},
		},
		{
			// Test case: HTTP client network error handling
			// This tests the error handling when network connectivity issues occur
			// ensuring graceful handling of connection failures
			name:           "http client error",
			httpResponse:   nil,
			httpError:      errTestHTTPClient,
			expectedResult: nil,
			expectedError:  errTestHTTPClient,
			wantNetwork: &wantNetworkError{
				Method:      http.MethodGet,
				URLContains: "http://example.com/appservices",
				ErrIs:       errTestHTTPClient,
			},
		},
		{
			// Test case: Empty result set handling
			// This tests the handling of valid responses that contain no data
			// ensuring the method returns an empty slice rather than nil
			name: "empty result",
			httpResponse: &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"result":[]}`)),
			},
			expectedResult: []AppService{},
			expectedError:  nil,
		},
	}

	// Execute each test case individually to ensure isolation
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create mock HTTP client with configured response behavior
			// Each test case defines its own response/error behavior
			mockHttpClient := &MockHttpClient{
				DoFunc: func(req *http.Request) (*http.Response, error) {
					return tt.httpResponse, tt.httpError
				},
			}

			// Create ServiceNow client instance with mock HTTP client
			// This ensures all HTTP calls go through our mock instead of real network
			client := &Client{
				httpClient:    mockHttpClient,
				urlAppservice: "http://example.com/appservices",
				DebugLogger:   logging.NewDebugLogger(nil),
				debug:         false,
			}

			// Execute the method under test
			result, err := client.GetAppServices()

			// Validate error handling behavior: message baseline plus strict
			// checks on the typed error chain (*NetworkError / *APIError)
			assertClientError(t, tt.expectedError, tt.wantNetwork, tt.wantAPI, err)

			// Validate result length to ensure correct parsing
			if len(result) != len(tt.expectedResult) {
				t.Errorf("expected result length %d, got %d", len(tt.expectedResult), len(result))
			}

			// Validate specific fields in the result data
			// This ensures the JSON unmarshaling worked correctly
			for i, appService := range result {
				if appService.Name != tt.expectedResult[i].Name {
					t.Errorf("expected service name '%s', got '%s'", tt.expectedResult[i].Name, appService.Name)
				}
			}
		})
	}
}

// TestGetCIsForTag validates the GetCIsForTag method functionality across multiple scenarios.
// This comprehensive test suite ensures proper handling of tag-based CI retrieval operations
// and validates error conditions for robustness.
//
// Test scenarios covered:
// - Valid JSON response with tag entry data
// - Invalid/malformed JSON response handling
// - Non-200 HTTP status code handling
// - HTTP client network errors
// - Empty result set handling
//
// The method retrieves Configuration Items (CIs) associated with specific tags,
// which is essential for linking application services to their underlying infrastructure.
func TestGetCIsForTag(t *testing.T) {
	// Define comprehensive test cases for tag-based CI retrieval
	tests := []struct {
		name           string            // Descriptive name for the test case
		tag            string            // Input tag parameter for the method
		httpResponse   *http.Response    // Mock HTTP response to return
		httpError      error             // Mock HTTP error to return
		expectedResult []TagEntry        // Expected parsed tag entries
		expectedError  error             // Expected error condition
		wantNetwork    *wantNetworkError // Expected *NetworkError in the error chain
		wantAPI        *wantAPIError     // Expected *APIError in the error chain
	}{
		{
			// Test case: Valid response with tag entry data
			// This tests successful retrieval of CIs associated with a service tag
			name: "valid response",
			tag:  "SNSVC0000001",
			httpResponse: &http.Response{
				StatusCode: http.StatusOK,
				Body: io.NopCloser(strings.NewReader(`
{
  "result": [
    {
      "sys_id": "00000000000000000000000000000006",
      "key": "serviceid",
      "value": "SNSVC0000001",
      "ci": "00000000000000000000000000000007"
    },
    {
      "sys_id": "00000000000000000000000000000008",
      "key": "serviceid",
      "value": "SNSVC0000001",
      "ci": "00000000000000000000000000000009"
    }
  ]
}
`)),
			},
			expectedResult: []TagEntry{
				{
					SysID: "00000000000000000000000000000006",
					Key:   "CI1",
					Value: "CI0001",
					CI:    "00000000000000000000000000000007",
				},
				{
					SysID: "00000000000000000000000000000008",
					Key:   "CI1",
					Value: "CI0001",
					CI:    "00000000000000000000000000000009",
				},
			},
			expectedError: nil,
		},
		{
			// Test case: Invalid JSON response handling
			name: "invalid JSON response",
			tag:  "tag2",
			httpResponse: &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"result":[{`)),
			},
			expectedResult: nil,
			expectedError:  errors.New("unexpected end of JSON input"),
		},
		{
			// Test case: Non-200 HTTP status code handling
			name: "non-200 status code",
			tag:  "tag3",
			httpResponse: &http.Response{
				StatusCode: http.StatusInternalServerError,
				Body:       io.NopCloser(strings.NewReader(``)),
			},
			expectedResult: nil,
			expectedError:  errors.New("HTTP status code: 500"),
			wantAPI:        &wantAPIError{StatusCode: http.StatusInternalServerError},
		},
		{
			// Test case: HTTP client network error handling
			name:           "http client error",
			tag:            "tag4",
			httpResponse:   nil,
			httpError:      errTestHTTPClient,
			expectedResult: nil,
			expectedError:  errTestHTTPClient,
			wantNetwork: &wantNetworkError{
				Method:      http.MethodGet,
				URLContains: "http://example.com/tag/tag4",
				ErrIs:       errTestHTTPClient,
			},
		},
		{
			// Test case: Empty result set handling
			name: "empty result",
			tag:  "tag5",
			httpResponse: &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"result":[]}`)),
			},
			expectedResult: []TagEntry{},
			expectedError:  nil,
		},
	}

	// Execute each test case with proper isolation
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create mock HTTP client for this specific test case
			mockHttpClient := &MockHttpClient{
				DoFunc: func(req *http.Request) (*http.Response, error) {
					return tt.httpResponse, tt.httpError
				},
			}

			// Create ServiceNow client with mock HTTP client
			client := &Client{
				httpClient:  mockHttpClient,
				urlTag:      "http://example.com/tag/",
				DebugLogger: logging.NewDebugLogger(nil),
				debug:       false,
			}

			// Execute the method under test with the specified tag
			result, err := client.GetCIsForTag(tt.tag)

			// Validate error handling behavior
			assertClientError(t, tt.expectedError, tt.wantNetwork, tt.wantAPI, err)

			// Validate result structure and content
			if len(result) != len(tt.expectedResult) {
				t.Errorf("expected result length %d, got %d", len(tt.expectedResult), len(result))
			}

			// Validate specific fields in the tag entries
			for i, entry := range result {
				if entry.CI != tt.expectedResult[i].CI {
					t.Errorf("expected entry ci '%s', got '%s'", tt.expectedResult[i].CI, entry.CI)
				}
			}
		})
	}
}

// TestGetCmdbCI validates the GetCmdbCI method functionality for retrieving detailed configuration item data.
// This test ensures proper handling of CMDB CI retrieval operations and validates comprehensive error scenarios.
//
// Test scenarios covered:
// - Valid JSON response with complete CMDB CI data
// - Invalid/malformed JSON response handling
// - Non-200 HTTP status code handling
// - HTTP client network errors
// - Empty response handling
// - Empty system ID parameter validation
//
// CMDB CIs contain detailed technical information about infrastructure components
// and are critical for understanding the technical foundation of application services.
func TestGetCmdbCI(t *testing.T) {
	// Define comprehensive test cases for CMDB CI retrieval operations
	tests := []struct {
		name           string            // Descriptive name for the test case
		sysID          string            // Input system ID parameter
		httpResponse   *http.Response    // Mock HTTP response to return
		httpError      error             // Mock HTTP error to return
		expectedResult CmdbCi            // Expected parsed CMDB CI data
		expectedError  error             // Expected error condition
		wantNetwork    *wantNetworkError // Expected *NetworkError in the error chain
		wantAPI        *wantAPIError     // Expected *APIError in the error chain
	}{
		{
			// Test case: Valid response with complete CMDB CI data
			// This tests successful retrieval of detailed configuration item information
			name:  "valid response",
			sysID: "00000000000000000000000000000010",
			httpResponse: &http.Response{
				StatusCode: http.StatusOK,
				Body: io.NopCloser(strings.NewReader(`
{
  "result": {
    "firewall_status": "Intranet",
    "os_address_width": "64",
    "attested_date": "",
    "operational_status": "6",
    "os_service_pack": "",
    "cpu_core_thread": "1",
    "cpu_manufacturer": {
      "link": "https://snow.example.com/api/now/table/core_company/00000000000000000000000000000011",
      "value": "00000000000000000000000000000011"
    },
    "sys_updated_on": "2025-04-12 07:51:06",
    "allotted_electric_power_unit": "",
    "discovery_source": "VR-Qualys",
    "first_discovered": "2020-09-14 10:51:40",
    "due_in": "",
    "used_for": "Production",
    "gl_account": "",
    "invoice_number": "",
    "sys_created_by": "mid.user",
    "ram": "4096",
    "warranty_expiration": "",
    "cpu_name": "Intel(R) Xeon(R) CPU E5-2698 v3 @ 2.30GHz",
    "cpu_speed": "2295",
    "owned_by": "",
    "checked_out": "",
    "classification": "Production",
    "disk_space": "420",
    "sys_domain_path": "/",
    "business_unit": "",
    "object_id": "AQUAAAAAAAUVAAAAFFKfpdAwM8xbt9EJGesFAA==",
    "maintenance_schedule": "",
    "created_by_qualys": "false",
    "cost_center": "",
    "attested_by": "",
    "dns_domain": "example.com",
    "assigned": "",
    "life_cycle_stage": {
      "link": "https://snow.example.com/api/now/table/life_cycle_stage?name=End+of+Life",
      "value": "End of Life"
    },
    "purchase_date": "",
    "cd_speed": "",
    "short_description": "",
    "floppy": "",
    "managed_by": "",
    "allotted_electric_power": "",
    "os_domain": "",
    "can_print": "false",
    "last_discovered": "2025-04-12 07:51:06",
    "sys_class_name": "cmdb_ci_win_server",
    "cpu_count": "2",
    "manufacturer": {
      "link": "https://snow.example.com/api/now/table/core_company/00000000000000000000000000000012",
      "value": "00000000000000000000000000000012"
    },
    "life_cycle_stage_status": {
      "link": "https://snow.example.com/api/now/table/life_cycle_stage_status?name=Retired",
      "value": "Retired"
    },
    "vendor": "",
    "model_number": "",
    "assigned_to": "",
    "start_date": "",
    "os_version": "10.0.14393",
    "serial_number": "VMware-00 00 11 22 33 44 55 66-77 88 99 00 aa bb cc dd",
    "cd_rom": "false",
    "support_group": "",
    "correlation_id": "",
    "unverified": "false",
    "attributes": "",
    "asset": {
      "link": "https://snow.example.com/api/now/table/alm_asset/00000000000000000000000000000013",
      "value": "00000000000000000000000000000013"
    },
    "cpu_core_count": "1",
    "form_factor": "",
    "skip_sync": "false",
    "product_instance_id": "",
    "u_internet_facing_desired": "false",
    "most_frequent_user": "",
    "attestation_score": "",
    "sys_updated_by": "VR.System",
    "sys_created_on": "2020-09-15 01:37:00",
    "x_lam_lhm_charging_exclude_from_billing": "false",
    "cpu_type": "GenuineIntel",
    "sys_domain": {
      "link": "https://snow.example.com/api/now/table/sys_user_group/global",
      "value": "global"
    },
    "install_date": "",
    "asset_tag": "12345678",
    "dr_backup": "",
    "hardware_substatus": "",
    "u_work_notes": "",
    "fqdn": "linuxk001.example.com",
    "sn_vul_qualys_id": "131233004",
    "change_control": {
      "link": "https://snow.example.com/api/now/table/sys_user_group/00000000000000000000000000000014",
      "value": "00000000000000000000000000000014"
    },
    "internet_facing": "false",
    "delivery_date": "",
    "hardware_status": "retired",
    "install_status": "7",
    "supported_by": "",
    "sn_vul_qualys_host_id": "585be2d3-0ce8-4b1e-9dd3-3979793f2b85",
    "name": "linuxk001",
    "subcategory": "Computer",
    "default_gateway": "10.165.17.1",
    "chassis_type": "Other",
    "virtual": "true",
    "assignment_group": "",
    "u_account": "",
    "managed_by_group": {
      "link": "https://snow.example.com/api/now/table/sys_user_group/00000000000000000000000000000015",
      "value": "00000000000000000000000000000015"
    },
    "sys_id": "00000000000000000000000000000016",
    "cluster_id": "",
    "po_number": "",
    "checked_in": "2025-01-18 00:05:46",
    "sys_class_path": "/!!/!2/!(/!!/!#",
    "mac_address": "",
    "company": "",
    "justification": "",
    "department": "",
    "cluster_name": "",
    "comments": "Status changes initiated by remediation for staleness",
    "cost": "",
    "os": "Windows 2016 Datacenter",
    "attestation_status": "Not Yet Reviewed",
    "sys_mod_count": "209",
    "x_seon_threat_sentinelone_agent_id": "",
    "monitor": "false",
    "ip_address": "10.165.17.147",
    "model_id": {
      "link": "https://snow.example.com/api/now/table/cmdb_model/00000000000000000000000000000017",
      "value": "00000000000000000000000000000017"
    },
    "duplicate_of": "",
    "sys_tags": "",
    "cost_cc": "USD",
    "order_date": "",
    "schedule": "",
    "environment": "",
    "due": "",
    "u_customer_account": {
      "link": "https://snow.example.com/api/now/table/customer_account/00000000000000000000000000000018",
      "value": "00000000000000000000000000000018"
    },
    "attested": "false",
    "location": "",
    "u_exclude_from_sam": "false",
    "category": "CN=Computer,CN=Schema,CN=Configuration,D",
    "fault_count": "0",
    "host_name": "linuxk001",
    "lease_id": ""
  }
}
`)),
			},
			expectedResult: CmdbCi{
				AssetTag:       "12345678",
				SysId:          "00000000000000000000000000000016",
				HardwareStatus: "retired",
				Os:             "Windows 2016 Datacenter",
				Fqdn:           "linuxk001.example.com",
				OsVersion:      "10.0.14393",
				SerialNumber:   "VMware-00 00 11 22 33 44 55 66-77 88 99 00 aa bb cc dd",
				LastDiscovered: "2025-04-12 07:51:06",
				SysClassName:   "cmdb_ci_win_server",
				IpAddress:      "10.165.17.147",
				HostName:       "linuxk001",
				Name:           "linuxk001",
			},
			expectedError: nil,
		},
		{
			// Test case: Invalid JSON response handling
			name:  "invalid JSON response",
			sysID: "00000000000000000000000000000011",
			httpResponse: &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"result":{`)),
			},
			expectedResult: CmdbCi{},
			expectedError:  errors.New("unexpected end of JSON input"),
		},
		{
			// Test case: Non-200 HTTP status code handling
			name:  "non-200 status code",
			sysID: "00000000000000000000000000000012",
			httpResponse: &http.Response{
				StatusCode: http.StatusInternalServerError,
				Body:       io.NopCloser(strings.NewReader(``)),
			},
			expectedResult: CmdbCi{},
			expectedError:  errors.New("HTTP status code: 500"),
			wantAPI:        &wantAPIError{StatusCode: http.StatusInternalServerError},
		},
		{
			// Test case: HTTP client network error handling
			name:           "http client error",
			sysID:          "00000000000000000000000000000013",
			httpResponse:   nil,
			httpError:      errTestHTTPClient,
			expectedResult: CmdbCi{},
			expectedError:  errTestHTTPClient,
			wantNetwork: &wantNetworkError{
				Method:      http.MethodGet,
				URLContains: "http://example.com/cmdbci/00000000000000000000000000000013",
				ErrIs:       errTestHTTPClient,
			},
		},
		{
			// Test case: Empty response handling
			name:  "empty response",
			sysID: "00000000000000000000000000000014",
			httpResponse: &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(``)),
			},
			expectedResult: CmdbCi{},
			expectedError:  nil,
		},
		{
			// Test case: Empty system ID parameter validation
			// This ensures the method validates input parameters properly
			name:           "empty sysId",
			sysID:          "",
			httpResponse:   nil,
			httpError:      nil,
			expectedResult: CmdbCi{},
			expectedError:  errors.New("sysId parameter cannot be empty"),
		},
	}

	// Execute each test case with proper isolation
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create mock HTTP client for this specific test case
			mockHttpClient := &MockHttpClient{
				DoFunc: func(req *http.Request) (*http.Response, error) {
					return tt.httpResponse, tt.httpError
				},
			}

			// Create ServiceNow client with mock HTTP client
			client := &Client{
				httpClient:  mockHttpClient,
				urlCmdbCi:   "http://example.com/cmdbci/",
				DebugLogger: logging.NewDebugLogger(nil),
				debug:       false,
			}

			// Execute the method under test with the specified system ID
			result, err := client.GetCmdbCI(tt.sysID)

			// Validate error handling behavior
			assertClientError(t, tt.expectedError, tt.wantNetwork, tt.wantAPI, err)

			// Validate the complete result structure
			if result != tt.expectedResult {
				t.Errorf("expected result %+v, got %+v", tt.expectedResult, result)
			}
		})
	}
}

// TestGetFoundationData validates the GetFoundationData method functionality for retrieving group information.
// This comprehensive test ensures proper handling of foundation data retrieval and validates error scenarios.
//
// Test scenarios covered:
// - Valid JSON response with complete foundation data including manager and members
// - Invalid/malformed JSON response handling
// - Non-200 HTTP status code handling
// - HTTP client network errors
// - Empty response handling
// - Empty system ID parameter validation
//
// Foundation data contains group information including managers and members, which is essential
// for understanding organizational structure and service ownership relationships.
func TestGetFoundationData(t *testing.T) {
	// Define comprehensive test cases for foundation data retrieval
	tests := []struct {
		name           string            // Descriptive name for the test case
		sysId          string            // Input system ID parameter
		httpResponse   *http.Response    // Mock HTTP response to return
		httpError      error             // Mock HTTP error to return
		expectedResult FoundationData    // Expected parsed foundation data
		expectedError  error             // Expected error condition
		wantNetwork    *wantNetworkError // Expected *NetworkError in the error chain
		wantAPI        *wantAPIError     // Expected *APIError in the error chain
	}{
		{
			// Test case: Valid response with complete foundation data
			// This tests successful retrieval of group information including manager and members
			name:  "valid response",
			sysId: "00000000000000000000000000000019",
			httpResponse: &http.Response{
				StatusCode: http.StatusOK,
				Body: io.NopCloser(strings.NewReader(`
{
  "result": {
    "name": "Service: Test",
    "sys_id": "00000000000000000000000000000020",
    "manager": {
		"sys_id": "00000000000000000000000000000005",
		"name": "Anonymized User A",
		"email": "anonymized.user.a@example.com",
		"department": "Team 1",
		"company": "Example Corp",
		"user_id": "anonymized.user.a",
		"source": null,
		"locked_out": true,
		"active": false
    },
    "members": [
      {
		"sys_id": "00000000000000000000000000000006",
		"name": "Anonymized User B",
		"email": "anonymized.user.b@example.com",
		"department": "Team 2",
		"company": "Example Corp",
		"user_id": "anonymized.user.b",
		"source": null,
		"locked_out": true,
		"active": true
      },
      {
		"sys_id": "00000000000000000000000000000007",
		"name": "Anonymized User C",
		"email": "anonymized.user.c@example.com",
		"department": "Team 3",
		"company": "Example Corp",
		"user_id": "anonymized.user.c",
		"source": null,
		"locked_out": false,
		"active": false
      }
    ]
  }
}`)),
			},
			expectedResult: FoundationData{
				Name:  "Service: Test",
				SysID: "00000000000000000000000000000020",
				Manager: User{
					SysID:      "00000000000000000000000000000005",
					Name:       "Anonymized User A",
					Email:      "anonymized.user.a@example.com",
					Department: "Team 1",
					Company:    "Example Corp",
					UserID:     "anonymized.user.a",
					LockedOut:  true,
					Active:     false,
				},
				Members: []User{
					{
						SysID:      "00000000000000000000000000000006",
						Name:       "Anonymized User B",
						Email:      "anonymized.user.b@example.com",
						Department: "Team 2",
						Company:    "Example Corp",
						UserID:     "anonymized.user.b",
						LockedOut:  true,
						Active:     true,
					}, {
						SysID:      "00000000000000000000000000000007",
						Name:       "Anonymized User C",
						Email:      "anonymized.user.c@example.com",
						Department: "Team 3",
						Company:    "Example Corp",
						UserID:     "anonymized.user.c",
						LockedOut:  false,
						Active:     false,
					},
				},
			},
			expectedError: nil,
		},
		{
			// Test case: Invalid JSON response handling
			name:  "invalid JSON response",
			sysId: "00000000000000000000000000000020",
			httpResponse: &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"result":[{`)),
			},
			expectedResult: FoundationData{},
			expectedError:  errors.New("unexpected end of JSON input"),
		},
		{
			// Test case: Non-200 HTTP status code handling
			name:  "non-200 status code",
			sysId: "00000000000000000000000000000021",
			httpResponse: &http.Response{
				StatusCode: http.StatusInternalServerError,
				Body:       io.NopCloser(strings.NewReader("")),
			},
			expectedResult: FoundationData{},
			expectedError:  errors.New("HTTP status code: 500"),
			wantAPI:        &wantAPIError{StatusCode: http.StatusInternalServerError},
		},
		{
			// Test case: HTTP client network error handling
			name:           "http client error",
			sysId:          "00000000000000000000000000000022",
			httpResponse:   nil,
			httpError:      errTestHTTPClient,
			expectedResult: FoundationData{},
			expectedError:  errTestHTTPClient,
			wantNetwork: &wantNetworkError{
				Method:      http.MethodGet,
				URLContains: "http://example.com/foundationdata/00000000000000000000000000000022",
				ErrIs:       errTestHTTPClient,
			},
		},
		{
			// Test case: Empty response handling
			name:  "empty response",
			sysId: "00000000000000000000000000000023",
			httpResponse: &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader("")),
			},
			expectedResult: FoundationData{},
			expectedError:  nil,
		},
		{
			// Test case: Empty system ID parameter validation
			name:           "empty sysId",
			sysId:          "",
			httpResponse:   nil,
			httpError:      nil,
			expectedResult: FoundationData{},
			expectedError:  errors.New("sysId parameter cannot be empty"),
		},
	}

	// Execute each test case with proper isolation
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create mock HTTP client for this specific test case
			mockHttpClient := &MockHttpClient{
				DoFunc: func(req *http.Request) (*http.Response, error) {
					return tt.httpResponse, tt.httpError
				},
			}

			// Create ServiceNow client with mock HTTP client
			client := &Client{
				httpClient:  mockHttpClient,
				urlGroup:    "http://example.com/foundationdata/",
				DebugLogger: logging.NewDebugLogger(nil),
				debug:       false,
			}

			// Execute the method under test with the specified system ID
			result, err := client.GetFoundationData(tt.sysId)

			// Validate error handling behavior
			assertClientError(t, tt.expectedError, tt.wantNetwork, tt.wantAPI, err)

			// Validate basic result structure fields
			if result.Name != tt.expectedResult.Name {
				t.Errorf("expected Name '%s', got '%s'", tt.expectedResult.Name, result.Name)
			}
			if result.SysID != tt.expectedResult.SysID {
				t.Errorf("expected SysID '%s', got '%s'", tt.expectedResult.SysID, result.SysID)
			}

			// Validate manager user information using helper function
			if !compareUsers(result.Manager, tt.expectedResult.Manager) {
				t.Errorf("expected Manager %+v, got %+v", tt.expectedResult.Manager, result.Manager)
			}

			// Validate members list structure and content
			if len(result.Members) != len(tt.expectedResult.Members) {
				t.Errorf("expected %d members, got %d", len(tt.expectedResult.Members), len(result.Members))
				return
			}

			// Validate each member's information individually
			for i, member := range result.Members {
				if !compareUsers(member, tt.expectedResult.Members[i]) {
					t.Errorf("member at index %d differs: expected %+v, got %+v", i, tt.expectedResult.Members[i], member)
				}
			}
		})
	}
}

func TestGetVMwareInstanceData(t *testing.T) {
	tests := []struct {
		name           string
		httpResponse   *http.Response
		expectedResult []ConfigurationItemWithAppServices
		expectedError  error
	}{
		{
			name: "success with pagination stop",
			httpResponse: &http.Response{
				StatusCode: http.StatusOK,
				Body: io.NopCloser(strings.NewReader(`
        {
          "result": [{
            "name": "vm1",
            "sys_id": "sys1",
            "ip_address": "10.0.0.1",
            "sys_class_name": "cmdb_ci_vmware_instance"
          }]
        }
        `)),
			},
			expectedResult: []ConfigurationItemWithAppServices{
				NewConfigurationItemWithAppServices(map[string]any{
					"name":           "vm1",
					"sys_id":         "sys1",
					"ip_address":     "10.0.0.1",
					"sys_class_name": "cmdb_ci_vmware_instance",
				}),
			},
		},
		{
			name: "empty response",
			httpResponse: &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"result": []}`)),
			},
			expectedResult: []ConfigurationItemWithAppServices{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			callCount := 0
			mockHttpClient := &MockHttpClient{
				DoFunc: func(req *http.Request) (*http.Response, error) {
					// Mock für die Key-Value Abfrage
					if strings.Contains(req.URL.Path, "cmdb_key_value") {
						return &http.Response{
							StatusCode: http.StatusOK,
							Body:       io.NopCloser(strings.NewReader(`{"result": []}`)),
						}, nil
					}

					callCount++

					if callCount == 1 && tt.httpResponse != nil {
						// Erster Aufruf liefert die Testdaten
						return tt.httpResponse, nil
					}

					return &http.Response{
						StatusCode: http.StatusOK,
						Body:       io.NopCloser(strings.NewReader(`{"result": []}`)),
					}, nil
				},
			}
			client := &Client{
				httpClient:       mockHttpClient,
				urlCmdbDataTable: "http://example.com/%s",
				urlCmdbKeyValue:  "http://example.com/cmdb_key_value",
				DebugLogger:      logging.NewDebugLogger(nil),
			}
			res, err := client.GetVMwareInstanceData()
			if err != nil && tt.expectedError == nil {
				t.Errorf("unexpected error: %v", err)
			}
			if len(res) != len(tt.expectedResult) {
				t.Errorf("expected %d results, got %d", len(tt.expectedResult), len(res))
			}
		})
	}
}

func TestGetGreenItMethods(t *testing.T) {
	mockJSON := `{"result": [{"ci_sys_id": "ci1", "task_closed_at": "2024-01-01"}]}`

	tests := []struct {
		name   string
		method func(*Client) (map[string]string, error)
	}{
		{"GetLockedShutdown", func(c *Client) (map[string]string, error) { return c.GetLockedShutdown() }},
		{"GetLockedRightsize", func(c *Client) (map[string]string, error) { return c.GetLockedRightsize() }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockHttpClient := &MockHttpClient{
				DoFunc: func(req *http.Request) (*http.Response, error) {
					return &http.Response{
						StatusCode: http.StatusOK,
						Body:       io.NopCloser(strings.NewReader(mockJSON)),
					}, nil
				},
			}
			client := &Client{httpClient: mockHttpClient, DebugLogger: logging.NewDebugLogger(nil)}
			res, err := tt.method(client)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if res["ci1"] != "2024-01-01" {
				t.Errorf("expected 2024-01-01, got %s", res["ci1"])
			}
		})
	}
}

func TestGetServerForVMwareInstance(t *testing.T) {
	mockHttpClient := &MockHttpClient{
		DoFunc: func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"result": {"sys_id": "srv1", "name": "server1"}}`)),
			}, nil
		},
	}
	client := &Client{httpClient: mockHttpClient, urlVMwareServer: "http://example.com/%s", DebugLogger: logging.NewDebugLogger(nil)}
	res, err := client.GetServerForVMwareInstance("vm1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.SysID != "srv1" {
		t.Errorf("expected srv1, got %s", res.SysID)
	}
}

func TestGetDataTableMethods(t *testing.T) {
	tests := []struct {
		name   string
		method func(*Client) ([]ConfigurationItemWithAppServices, error)
	}{
		{"Kubernetes", func(c *Client) ([]ConfigurationItemWithAppServices, error) { return c.GetKubernetesNamespaceData() }},
		{"Storage", func(c *Client) ([]ConfigurationItemWithAppServices, error) { return c.GetStorageVolumeData() }},
		{"LB", func(c *Client) ([]ConfigurationItemWithAppServices, error) { return c.GetLbServiceData() }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			callCount := 0
			mockHttpClient := &MockHttpClient{
				DoFunc: func(req *http.Request) (*http.Response, error) {
					if strings.Contains(req.URL.Path, "cmdb_key_value") {
						return &http.Response{
							StatusCode: http.StatusOK,
							Body:       io.NopCloser(strings.NewReader(`{"result": [{"configuration_item.sys_id": "id1", "value": "APP1"}]}`)),
						}, nil
					}

					callCount++
					if callCount == 1 {
						return &http.Response{
							StatusCode: http.StatusOK,
							Body:       io.NopCloser(strings.NewReader(`{"result": [{"sys_id": "id1", "name": "item1"}]}`)),
						}, nil
					}

					return &http.Response{
						StatusCode: http.StatusOK,
						Body:       io.NopCloser(strings.NewReader(`{"result": []}`)),
					}, nil
				},
			}
			client := &Client{
				httpClient:       mockHttpClient,
				urlCmdbDataTable: "http://example.com/%s",
				urlCmdbKeyValue:  "http://example.com/cmdb_key_value",
				DebugLogger:      logging.NewDebugLogger(nil),
			}

			res, err := tt.method(client)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(res) != 1 {
				t.Fatalf("expected 1 result, got %d", len(res))
			}
			if res[0].GetSysID() != "id1" {
				t.Errorf("expected id1, got %s", res[0].GetSysID())
			}
			if res[0].GetAppServiceNumbers()[0] != "APP1" {
				t.Errorf("expected APP1, got %v", res[0].GetAppServiceNumbers())
			}
		})
	}
}

func TestIdentifyReconcilePackageRepository(t *testing.T) {
	tests := []struct {
		name           string
		repositoryName string
		httpResponse   string
		expectedOp     string
		expectedSysId  string
	}{
		{
			name:           "new repository (INSERT)",
			repositoryName: "test1",
			httpResponse: `{
				"result": {
					"items": [
						{
							"className": "x_lam_lhm_packag_0_cmdb_ci_package_repository",
							"operation": "INSERT",
							"sysId": "123",
							"identifierEntrySysId": "Unknown",
							"errorCount": 0,
							"warningCount": 0,
							"inputIndices": [0]
						}
					],
					"hasError": false,
					"hasWarning": false
				}
			}`,
			expectedOp:    "INSERT",
			expectedSysId: "123",
		},
		{
			name:           "existing repository (NO_CHANGE)",
			repositoryName: "test2",
			httpResponse: `{
				"result": {
					"items": [
						{
							"className": "x_lam_lhm_packag_0_cmdb_ci_package_repository",
							"operation": "NO_CHANGE",
							"sysId": "456",
							"identifierEntrySysId": "789",
							"errorCount": 0,
							"warningCount": 0,
							"inputIndices": [0]
						}
					],
					"hasError": false,
					"hasWarning": false
				}
			}`,
			expectedOp:    "NO_CHANGE",
			expectedSysId: "456",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockHttpClient := &MockHttpClient{
				DoFunc: func(req *http.Request) (*http.Response, error) {
					// 1. Grundlegende HTTP-Prüfungen
					if req.Method != http.MethodPost {
						t.Errorf("expected POST request, got %s", req.Method)
					}
					if req.URL.String() != "http://example.com/identify" {
						t.Errorf("expected URL http://example.com/identify, got %s", req.URL.String())
					}
					if req.Header.Get("Content-Type") != "application/json" {
						t.Errorf("expected application/json content-type, got %s", req.Header.Get("Content-Type"))
					}

					// 2. Request Payload detailliert prüfen
					body, _ := io.ReadAll(req.Body)
					var payload IdentifyReconcilePayload
					if err := json.Unmarshal(body, &payload); err != nil {
						t.Errorf("failed to unmarshal request body: %v", err)
					}

					if len(payload.Items) != 1 {
						t.Fatalf("expected 1 item in payload, got %d", len(payload.Items))
					}

					item := payload.Items[0]
					// Prüfung der ClassName
					if item.ClassName != "x_lam_lhm_packag_0_cmdb_ci_package_repository" {
						t.Errorf("wrong className: expected x_lam_lhm_packag_0_cmdb_ci_package_repository, got %s", item.ClassName)
					}
					// Prüfung der InternalID
					if item.InternalID != "package_repo" {
						t.Errorf("wrong internal_id: expected package_repo, got %s", item.InternalID)
					}
					// Prüfung der Values (name, life_cycle_stage, etc.)
					if item.Values["name"] != tt.repositoryName {
						t.Errorf("wrong value 'name': expected %s, got %v", tt.repositoryName, item.Values["name"])
					}
					if item.Values["life_cycle_stage"] != "Operational" {
						t.Errorf("wrong value 'life_cycle_stage': expected Operational, got %v", item.Values["life_cycle_stage"])
					}
					if item.Values["life_cycle_stage_status"] != "In Use" {
						t.Errorf("wrong value 'life_cycle_stage_status': expected In Use, got %v", item.Values["life_cycle_stage_status"])
					}
					// Prüfung der Source Info
					if item.SysObjectSourceInfo == nil {
						t.Fatal("sys_object_source_info is missing in request")
					}
					if item.SysObjectSourceInfo.SourceName != "MCMP" {
						t.Errorf("wrong source_name: expected MCMP, got %s", item.SysObjectSourceInfo.SourceName)
					}
					// Prüfung des Zeitstempel-Formats (YYYY-MM-DD HH:MM:SS)
					_, err := time.Parse("2006-01-02 15:04:05", item.SysObjectSourceInfo.SourceRecencyTimestamp)
					if err != nil {
						t.Errorf("wrong timestamp format: %s", item.SysObjectSourceInfo.SourceRecencyTimestamp)
					}

					return &http.Response{
						StatusCode: http.StatusOK,
						Body:       io.NopCloser(strings.NewReader(tt.httpResponse)),
					}, nil
				},
			}

			client := &Client{
				httpClient:           mockHttpClient,
				urlIdentifyReconcile: "http://example.com/identify",
				DebugLogger:          logging.NewDebugLogger(nil),
			}

			ci, err := client.IdentifyReconcilePackageRepository(context.Background(), tt.repositoryName)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			// 3. Verify response processing
			if ci.Operation != tt.expectedOp {
				t.Errorf("expected operation %s, got %s", tt.expectedOp, ci.Operation)
			}
			if ci.SysId != tt.expectedSysId {
				t.Errorf("expected sysId %s, got %s", tt.expectedSysId, ci.SysId)
			}
		})
	}
}

func TestGetConfigurationItemsWithAppServices_CloudObjectStorage(t *testing.T) {
	mockHttpClient := &MockHttpClient{
		DoFunc: func(req *http.Request) (*http.Response, error) {
			queryParam := req.URL.Query().Get("sysparm_query")

			// Mock für die Abfrage von getCmdbKeyValueServiceId
			if strings.Contains(queryParam, "key=serviceid") {
				body := `{
					"result": [
						{
							"configuration_item.sys_id": "af8a83bba923f61444eaa7ef2f18136d",
							"value": "SNSVC0012345"
						}
					]
				}`
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(body)),
				}, nil
			}

			// Mock für die Abfrage von getCmdbStoragegridTenantId
			if strings.Contains(queryParam, "key=storagegrid-tenant-id") {
				body := `{
					"result": [
						{
							"name": "ent-test",
							"sys_id": "af8a83bba923f61444eaa7ef2f18136d",
							"sys_class": "cmdb_ci_cloud_object_storage",
							"account_id": "1234567890"
						}
					]
				}`
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(body)),
				}, nil
			}

			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"result": []}`)),
			}, nil
		},
	}

	client := &Client{
		httpClient:      mockHttpClient,
		urlCmdbKeyValue: "http://example.com/cmdb_key_value",
		DebugLogger:     logging.NewDebugLogger(nil),
	}

	results, err := client.GetCmdbCiCloudObjectStorageData()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}

	ci := results[0]
	if ci.GetSysID() != "af8a83bba923f61444eaa7ef2f18136d" {
		t.Errorf("expected sys_id 'af8a83bba923f61444eaa7ef2f18136d', got '%s'", ci.GetSysID())
	}

	appServiceNumbers := ci.GetAppServiceNumbers()
	if len(appServiceNumbers) != 1 || appServiceNumbers[0] != "SNSVC0012345" {
		t.Errorf("expected appServiceNumber ['SNSVC0012345'], got %v", appServiceNumbers)
	}
}

// TestQuickDiscovery validates the QuickDiscovery method functionality for triggering discovery operations.
// This test ensures proper handling of quick discovery requests and validates response scenarios.
//
// Test scenarios covered:
// - Valid request with IP address returning status 200
// - Invalid request with domain name returning status 400
func TestQuickDiscovery(t *testing.T) {
	// Define test cases for quick discovery operations
	tests := []struct {
		name          string                // Descriptive name for the test case
		request       QuickDiscoveryRequest // Input quick discovery request
		httpResponse  *http.Response        // Mock HTTP response to return
		httpError     error                 // Mock HTTP error to return
		expectedError error                 // Expected error condition
		wantNetwork   *wantNetworkError     // Expected *NetworkError in the error chain
		wantAPI       *wantAPIError         // Expected *APIError in the error chain
	}{
		{
			// Test case 1: Valid request with IP address returning status 200
			name: "valid request with IP address - status 200",
			request: QuickDiscoveryRequest{
				CallbackURL: "https://localhost/callback/quickdiscovery/55",
				DiscoveryIP: "192.168.192.5",
			},
			httpResponse: &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"status": "success"}`)),
			},
			httpError:     nil,
			expectedError: nil,
		},
		{
			// Test case 2: Invalid request with domain name returning status 400
			name: "invalid request with domain name - status 400",
			request: QuickDiscoveryRequest{
				CallbackURL: "https://localhost/callback/quickdiscovery/56",
				DiscoveryIP: "www.example.org",
			},
			httpResponse: &http.Response{
				StatusCode: http.StatusBadRequest,
				Body:       io.NopCloser(strings.NewReader(`{"error": "invalid IP address"}`)),
			},
			httpError:     nil,
			expectedError: errors.New("failed to post quick discovery request: invalid IP address"),
			wantAPI: &wantAPIError{
				StatusCode: http.StatusBadRequest,
				Message:    "invalid IP address",
			},
		},
		{
			// Test case 3: Transport error while posting the request
			name: "http client error",
			request: QuickDiscoveryRequest{
				CallbackURL: "https://localhost/callback/quickdiscovery/57",
				DiscoveryIP: "192.168.192.6",
			},
			httpResponse:  nil,
			httpError:     errTestHTTPClient,
			expectedError: errTestHTTPClient,
			wantNetwork: &wantNetworkError{
				Method:      http.MethodPost,
				URLContains: "https://localhost/cmdb/quickdiscovery",
				ErrIs:       errTestHTTPClient,
			},
		},
	}

	// Execute each test case with proper isolation
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockHttpClient := &MockHttpClient{
				DoFunc: func(req *http.Request) (*http.Response, error) {
					// Validate request body
					if req.Body != nil {
						bodyBytes, err := io.ReadAll(req.Body)
						if err != nil {
							t.Errorf("failed to read request body: %v", err)
						}

						// Parse the request body
						var quickDiscoveryRequest QuickDiscoveryRequest
						err = json.Unmarshal(bodyBytes, &quickDiscoveryRequest)
						if err != nil {
							t.Errorf("failed to unmarshal request body: %v", err)
						}

						// Validate the request body fields
						if quickDiscoveryRequest.CallbackURL != tt.request.CallbackURL {
							t.Errorf("expected callbackUrl '%s', got '%s'", tt.request.CallbackURL, quickDiscoveryRequest.CallbackURL)
						}
						if quickDiscoveryRequest.DiscoveryIP != tt.request.DiscoveryIP {
							t.Errorf("expected discovery_ip '%s', got '%s'", tt.request.DiscoveryIP, quickDiscoveryRequest.DiscoveryIP)
						}
					}
					return tt.httpResponse, tt.httpError
				},
			}
			/*
				// Create mock HTTP client for this specific test case
				mockHttpClient := &MockHttpClient{
					DoFunc: func(req *http.Request) (*http.Response, error) {
						return tt.httpResponse, tt.httpError
					},
				}*/

			// Create ServiceNow client with mock HTTP client
			client := &Client{
				httpClient:        mockHttpClient,
				urlQuickDiscovery: "https://localhost/cmdb/quickdiscovery",
				DebugLogger:       logging.NewDebugLogger(nil),
				debug:             false,
			}

			// Execute the method under test with the specified request
			err := client.QuickDiscovery(tt.request)

			// Validate error handling behavior
			assertClientError(t, tt.expectedError, tt.wantNetwork, tt.wantAPI, err)
		})
	}
}

// TestPostTag validates the PostTag method functionality for tagging configuration items.
// This test ensures proper handling of tag creation requests and validates response scenarios.
//
// Test scenarios covered:
// - Valid request returning status 200 with successful tag creation
// - Invalid request returning status 400 when tag already exists
// - Request body validation to ensure correct payload is sent
func TestPostTag(t *testing.T) {
	// Define test cases for tag posting operations
	tests := []struct {
		name          string         // Descriptive name for the test case
		tag           string         // Input tag parameter
		ciSysId       string         // Configuration Item System ID
		httpResponse  *http.Response // Mock HTTP response to return
		httpError     error          // Mock HTTP error to return
		expectedError error          // Expected error condition
	}{
		{
			// Test case 1: Valid request returning status 200
			name:    "successful tag creation - status 200",
			tag:     "SNSVC0000002",
			ciSysId: "cd13985e9e44f214fa84ebc2dd623611",
			httpResponse: &http.Response{
				StatusCode: http.StatusOK,
				Body: io.NopCloser(strings.NewReader(`{
					"sys_id":"398770e5c3b87610d05cf6fe05013113",
					"key":"serviceid",
					"value":"SNSVC0000002",
					"ci":"cd13985e9e44f214fa84ebc2dd623611"
				}`)),
			},
			httpError:     nil,
			expectedError: nil,
		},
		{
			// Test case 2: Invalid request returning status 400 - tag already exists
			name:    "tag already exists - status 400",
			tag:     "SNSVC0000003",
			ciSysId: "2932d3a0ab2cf6102913e8f5bc4f0f91",
			httpResponse: &http.Response{
				StatusCode: http.StatusBadRequest,
				Body: io.NopCloser(strings.NewReader(`{
					"message":"There is already a Key Value record with the specified properties (Record: 133af8a5c33cb61046f91d73e40131de)!"
				}`)),
			},
			httpError:     nil,
			expectedError: nil,
		},
	}

	// Execute each test case with proper isolation
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create mock HTTP client for this specific test case with request body validation
			mockHttpClient := &MockHttpClient{
				DoFunc: func(req *http.Request) (*http.Response, error) {
					// Validate request body
					if req.Body != nil {
						bodyBytes, err := io.ReadAll(req.Body)
						if err != nil {
							t.Errorf("failed to read request body: %v", err)
						}

						// Parse the request body
						var tagRequest TagPostRequest
						err = json.Unmarshal(bodyBytes, &tagRequest)
						if err != nil {
							t.Errorf("failed to unmarshal request body: %v", err)
						}

						// Validate the request body fields
						if tagRequest.Key != "serviceid" {
							t.Errorf("expected key 'serviceid', got '%s'", tagRequest.Key)
						}
						if tagRequest.CI != tt.ciSysId {
							t.Errorf("expected ci '%s', got '%s'", tt.ciSysId, tagRequest.CI)
						}
					}

					return tt.httpResponse, tt.httpError
				},
			}

			// Create ServiceNow client with mock HTTP client
			client := &Client{
				httpClient:  mockHttpClient,
				urlTag:      "https://localhost/tag/",
				DebugLogger: logging.NewDebugLogger(nil),
				debug:       false,
			}

			// Execute the method under test with the specified parameters
			err := client.PostTag(tt.tag, tt.ciSysId)

			// Validate error handling behavior: PostTag swallows the
			// "already exists" API error, so no typed error is expected.
			assertClientError(t, tt.expectedError, nil, nil, err)
		})
	}
}

func TestCreateIncident(t *testing.T) {
	tests := []struct {
		name           string            // Descriptive name for the test case
		request        IncidentRequest   // Input incident request
		httpResponse   *http.Response    // Mock HTTP response to return
		httpError      error             // Mock HTTP error to return
		expectedResult IncidentResponse  // Expected parsed incident response
		expectedError  error             // Expected error condition
		wantNetwork    *wantNetworkError // Expected *NetworkError in the error chain
		wantAPI        *wantAPIError     // Expected *APIError in the error chain
	}{
		{
			name: "successful incident creation",
			request: IncidentRequest{
				CallbackUrl: "https://example.com/callback",
				Incident: IncidentObject{
					ShortDescription: "Test Incident",
					Description:      "Test Description",
					CallerID:         "caller123",
				},
			},
			httpResponse: &http.Response{
				StatusCode: http.StatusCreated,
				Body: io.NopCloser(strings.NewReader(`{
					"sys_id": "sys123",
					"number": "INC001",
					"short_description": "Test Incident",
					"description": "Test Description",
					"state": "In Progress"
				}`)),
			},
			expectedResult: IncidentResponse{
				SysID:            "sys123",
				Number:           "INC001",
				ShortDescription: "Test Incident",
				Description:      "Test Description",
				State:            "In Progress",
			},
			expectedError: nil,
		},
		{
			name: "missing required fields",
			request: IncidentRequest{
				CallbackUrl: "",
				Incident:    IncidentObject{},
			},
			httpResponse:   nil,
			expectedResult: IncidentResponse{},
			expectedError:  errors.New("callback URL is required"),
		},
		{
			name: "api error response",
			request: IncidentRequest{
				CallbackUrl: "https://example.com/callback",
				Incident: IncidentObject{
					ShortDescription: "Test",
					Description:      "Test",
					CallerID:         "caller",
				},
			},
			httpResponse: &http.Response{
				StatusCode: http.StatusBadRequest,
				Body:       io.NopCloser(strings.NewReader(`{"error": "invalid user"}`)),
			},
			expectedResult: IncidentResponse{},
			expectedError:  errors.New("failed to create incident: invalid user"),
			wantAPI: &wantAPIError{
				StatusCode: http.StatusBadRequest,
				Message:    "invalid user",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockHttpClient := &MockHttpClient{
				DoFunc: func(req *http.Request) (*http.Response, error) {
					return tt.httpResponse, tt.httpError
				},
			}

			client := &Client{
				httpClient:  mockHttpClient,
				urlIncident: "http://example.com/incident",
				DebugLogger: logging.NewDebugLogger(nil),
			}

			result, err := client.CreateIncident(tt.request)

			assertClientError(t, tt.expectedError, tt.wantNetwork, tt.wantAPI, err)

			if result != tt.expectedResult {
				t.Errorf("expected result %+v, got %+v", tt.expectedResult, result)
			}
		})
	}
}

// compareUsers is a helper function that performs deep comparison of User structures.
// This function compares all fields of two User instances to determine equality.
// It's used by test cases to validate that user data was parsed correctly from JSON responses.
//
// Parameters:
//   - a: First user to compare
//   - b: Second user to compare
//
// Returns:
//   - bool: true if all fields match exactly, false otherwise
//
// Compared fields:
// - SysID: Unique system identifier
// - Name: Full name of the user
// - Email: User's email address
// - Department: Department/organizational unit
// - Company: Company/organization name
// - UserID: Login identifier
// - LockedOut: Account lockout status
// - Active: Account active status
func compareUsers(a, b User) bool {
	return a.SysID == b.SysID &&
		a.Name == b.Name &&
		a.Email == b.Email &&
		a.Department == b.Department &&
		a.Company == b.Company &&
		a.UserID == b.UserID &&
		a.LockedOut == b.LockedOut &&
		a.Active == b.Active
}

// assertClientError validates the error returned by a ServiceNow client method.
// It combines three checks:
//  1. the expected error text (substring, so URL-heavy messages stay maintainable)
//  2. optional: the error chain contains a *NetworkError with the given properties
//  3. optional: the error chain contains an *APIError with the given properties
//
// If neither a *NetworkError nor an *APIError is expected, the test also fails
// when a typed client error is returned - validation errors must stay plain errors.
func assertClientError(t *testing.T, expected error, wantNet *wantNetworkError, wantAPI *wantAPIError, actual error) {
	t.Helper()

	assertExpectedError(t, expected, actual)

	var netErr *NetworkError
	hasNet := errors.As(actual, &netErr)
	var apiErr *APIError
	hasAPI := errors.As(actual, &apiErr)

	switch {
	case wantNet != nil:
		if !hasNet {
			t.Fatalf("expected error chain to contain *NetworkError, got %T: %v", actual, actual)
		}
		if wantNet.Method != "" && netErr.Method != wantNet.Method {
			t.Errorf("expected NetworkError.Method %q, got %q", wantNet.Method, netErr.Method)
		}
		if wantNet.URLContains != "" && !strings.Contains(netErr.URL, wantNet.URLContains) {
			t.Errorf("expected NetworkError.URL to contain %q, got %q", wantNet.URLContains, netErr.URL)
		}
		if wantNet.ErrIs != nil && !errors.Is(netErr.Err, wantNet.ErrIs) {
			t.Errorf("expected NetworkError.Err to be %v, got %v", wantNet.ErrIs, netErr.Err)
		}
		if hasAPI {
			t.Errorf("error must not contain an *APIError as well, got %v", apiErr)
		}

	case wantAPI != nil:
		if !hasAPI {
			t.Fatalf("expected error chain to contain *APIError, got %T: %v", actual, actual)
		}
		if apiErr.StatusCode != wantAPI.StatusCode {
			t.Errorf("expected APIError.StatusCode %d, got %d", wantAPI.StatusCode, apiErr.StatusCode)
		}
		if wantAPI.Message != "" && apiErr.Message != wantAPI.Message {
			t.Errorf("expected APIError.Message %q, got %q", wantAPI.Message, apiErr.Message)
		}
		if hasNet {
			t.Errorf("error must not contain a *NetworkError as well, got %v", netErr)
		}

	default:
		if hasNet || hasAPI {
			t.Errorf("expected a plain error, got typed error %T: %v", actual, actual)
		}
	}
}

// assertExpectedError verifies that actual matches expected: both nil, or actual contains expected's message.
// It reports a test failure otherwise via t.Errorf and marks itself as a test helper.
func assertExpectedError(t *testing.T, expected, actual error) {
	t.Helper()

	if expected == nil {
		if actual != nil {
			t.Errorf("expected no error, got '%v'", actual)
		}
		return
	}
	if actual == nil {
		t.Errorf("expected error '%v', got nil", expected)
		return
	}
	if !strings.Contains(actual.Error(), expected.Error()) {
		t.Errorf("expected error containing '%v', got '%v'", expected, actual)
	}
}

// checkSourceInfo validates the sys_object_source_info block of an Identify and
// Reconcile payload. It is shared by the load balancer and namespace tests.
func checkSourceInfo(t *testing.T, info *SysObjectSourceInfo) {
	t.Helper()
	if info == nil {
		t.Fatal("sys_object_source_info is missing in request")
	}
	if info.SourceName != "MCMP" {
		t.Errorf("wrong source_name: expected MCMP, got %q", info.SourceName)
	}
	if _, err := time.Parse("2006-01-02 15:04:05", info.SourceRecencyTimestamp); err != nil {
		t.Errorf("wrong timestamp format: %s", info.SourceRecencyTimestamp)
	}
}

func TestIdentifyReconcileLoadBalancer(t *testing.T) {
	tests := []struct {
		name            string
		serviceName     string
		serviceHostname string
		serviceIP       string
		servicePort     int
		serialNumber    string
		lbName          string
		httpResponse    string
		expectedOp      string
		expectedSysID   string
		expectedError   error
	}{
		{
			name:            "create load balancer",
			serviceName:     "lb-svc-1",
			serviceHostname: "lb-svc-1.example.com",
			serviceIP:       "10.0.0.10",
			servicePort:     443,
			serialNumber:    "SN12345",
			lbName:          "bigip-1",
			httpResponse: `{
				"result": {
					"items": [
						{
							"className": "cmdb_ci_lb_service",
							"operation": "INSERT",
							"sysId": "100",
							"identifierEntrySysId": "Unknown",
							"errorCount": 0,
							"warningCount": 0,
							"inputIndices": [0]
						},
						{
							"className": "cmdb_ci_lb_bigip",
							"operation": "INSERT",
							"sysId": "200",
							"identifierEntrySysId": "Unknown",
							"errorCount": 0,
							"warningCount": 0,
							"inputIndices": [1]
						}
					],
					"hasError": false,
					"hasWarning": false
				}
			}`,
			expectedOp:    "INSERT",
			expectedSysID: "100",
		},
		{
			name:          "missing service name",
			serviceName:   "",
			serialNumber:  "SN12345",
			lbName:        "bigip-1",
			expectedError: errors.New("LB service name is required"),
		},
		{
			name:          "missing serial number",
			serviceName:   "lb-svc-1",
			serialNumber:  "",
			lbName:        "bigip-1",
			expectedError: errors.New("LB serial number is required"),
		},
		{
			name:          "missing LB name",
			serviceName:   "lb-svc-1",
			serialNumber:  "SN12345",
			lbName:        "",
			expectedError: errors.New("LB name is required"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requestMade := false
			mockHttpClient := &MockHttpClient{
				DoFunc: func(req *http.Request) (*http.Response, error) {
					requestMade = true

					if req.Method != http.MethodPost {
						t.Errorf("expected POST request, got %s", req.Method)
					}
					if req.URL.String() != "http://example.com/identify" {
						t.Errorf("expected URL http://example.com/identify, got %s", req.URL.String())
					}
					if req.Header.Get("Content-Type") != "application/json" {
						t.Errorf("expected application/json content-type, got %s", req.Header.Get("Content-Type"))
					}

					body, _ := io.ReadAll(req.Body)
					var payload IdentifyReconcilePayload
					if err := json.Unmarshal(body, &payload); err != nil {
						t.Errorf("failed to unmarshal request body: %v", err)
					}

					if len(payload.Items) != 2 {
						t.Fatalf("expected 2 items in payload, got %d", len(payload.Items))
					}

					// First item: cmdb_ci_lb_service
					svc := payload.Items[0]
					if svc.ClassName != "cmdb_ci_lb_service" {
						t.Errorf("wrong className: expected cmdb_ci_lb_service, got %s", svc.ClassName)
					}
					if svc.InternalID != "cmdb_ci_lb_service" {
						t.Errorf("wrong internal_id: expected cmdb_ci_lb_service, got %s", svc.InternalID)
					}
					if svc.Values["name"] != tt.serviceName {
						t.Errorf("wrong value 'name': expected %q, got %v", tt.serviceName, svc.Values["name"])
					}
					if svc.Values["host_name"] != tt.serviceHostname {
						t.Errorf("wrong value 'host_name': expected %q, got %v", tt.serviceHostname, svc.Values["host_name"])
					}
					if svc.Values["ip_address"] != tt.serviceIP {
						t.Errorf("wrong value 'ip_address': expected %q, got %v", tt.serviceIP, svc.Values["ip_address"])
					}
					port, ok := svc.Values["port"].(float64)
					if !ok || int(port) != tt.servicePort {
						t.Errorf("wrong value 'port': expected %d, got %v", tt.servicePort, svc.Values["port"])
					}
					if svc.Values["life_cycle_stage"] != "Operational" {
						t.Errorf("wrong value 'life_cycle_stage': expected Operational, got %v", svc.Values["life_cycle_stage"])
					}
					if svc.Values["life_cycle_stage_status"] != "In Use" {
						t.Errorf("wrong value 'life_cycle_stage_status': expected In Use, got %v", svc.Values["life_cycle_stage_status"])
					}
					checkSourceInfo(t, svc.SysObjectSourceInfo)

					// Second item: cmdb_ci_lb_bigip
					lb := payload.Items[1]
					if lb.ClassName != "cmdb_ci_lb_bigip" {
						t.Errorf("wrong className: expected cmdb_ci_lb_bigip, got %s", lb.ClassName)
					}
					if lb.InternalID != "cmdb_ci_lb_bigip" {
						t.Errorf("wrong internal_id: expected cmdb_ci_lb_bigip, got %s", lb.InternalID)
					}
					if lb.Values["serial_number"] != tt.serialNumber {
						t.Errorf("wrong value 'serial_number': expected %q, got %v", tt.serialNumber, lb.Values["serial_number"])
					}
					if lb.Values["name"] != tt.lbName {
						t.Errorf("wrong value 'name': expected %q, got %v", tt.lbName, lb.Values["name"])
					}
					checkSourceInfo(t, lb.SysObjectSourceInfo)

					// Lookup entry (cmdb_serial_number)
					if len(lb.Lookup) != 1 {
						t.Fatalf("expected 1 lookup entry, got %d", len(lb.Lookup))
					}
					lookup, ok := lb.Lookup[0].(map[string]any)
					if !ok {
						t.Fatalf("lookup entry has unexpected type %T", lb.Lookup[0])
					}
					if lookup["className"] != "cmdb_serial_number" {
						t.Errorf("wrong lookup className: expected cmdb_serial_number, got %v", lookup["className"])
					}
					lookupValues, ok := lookup["values"].(map[string]any)
					if !ok {
						t.Fatalf("lookup values has unexpected type %T", lookup["values"])
					}
					if lookupValues["serial_number_type"] != "chassis" {
						t.Errorf("wrong lookup serial_number_type: expected chassis, got %v", lookupValues["serial_number_type"])
					}
					if lookupValues["serial_number"] != tt.serialNumber {
						t.Errorf("wrong lookup serial_number: expected %q, got %v", tt.serialNumber, lookupValues["serial_number"])
					}

					// Relations
					if len(payload.Relations) != 1 {
						t.Fatalf("expected 1 relation, got %d", len(payload.Relations))
					}
					rel := payload.Relations[0]
					if rel.Type != "Runs on::Runs" {
						t.Errorf("wrong relation type: expected 'Runs on::Runs', got %s", rel.Type)
					}
					if rel.ParentID != "cmdb_ci_lb_service" {
						t.Errorf("wrong relation parent_id: expected cmdb_ci_lb_service, got %s", rel.ParentID)
					}
					if rel.ChildID != "cmdb_ci_lb_bigip" {
						t.Errorf("wrong relation child_id: expected cmdb_ci_lb_bigip, got %s", rel.ChildID)
					}

					// Reference items
					if len(payload.ReferenceItems) != 1 {
						t.Fatalf("expected 1 reference item, got %d", len(payload.ReferenceItems))
					}
					ref := payload.ReferenceItems[0]
					if ref.ReferenceField != "load_balancer" {
						t.Errorf("wrong referenceField: expected load_balancer, got %s", ref.ReferenceField)
					}
					if ref.Referenced != "cmdb_ci_lb_bigip" {
						t.Errorf("wrong referenced: expected cmdb_ci_lb_bigip, got %s", ref.Referenced)
					}
					if ref.ReferencedBy != "cmdb_ci_lb_service" {
						t.Errorf("wrong referencedBy: expected cmdb_ci_lb_service, got %s", ref.ReferencedBy)
					}
					if ref.SysRelSourceInfo == nil || ref.SysRelSourceInfo.SourceName != "MCMP" {
						t.Errorf("wrong sys_rel_source_info: expected MCMP, got %v", ref.SysRelSourceInfo)
					}

					return &http.Response{
						StatusCode: http.StatusOK,
						Body:       io.NopCloser(strings.NewReader(tt.httpResponse)),
					}, nil
				},
			}

			client := &Client{
				httpClient:           mockHttpClient,
				urlIdentifyReconcile: "http://example.com/identify",
				DebugLogger:          logging.NewDebugLogger(nil),
			}

			ci, err := client.IdentifyReconcileLoadBalancer(
				context.Background(),
				tt.serviceName,
				tt.serviceHostname,
				tt.serviceIP,
				tt.servicePort,
				tt.serialNumber,
				tt.lbName,
			)

			if tt.expectedError != nil {
				if err == nil || !strings.Contains(err.Error(), tt.expectedError.Error()) {
					t.Fatalf("expected error containing %q, got %v", tt.expectedError, err)
				}
				if requestMade {
					t.Errorf("expected no HTTP request for validation error")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if ci.Operation != tt.expectedOp {
				t.Errorf("expected operation %s, got %s", tt.expectedOp, ci.Operation)
			}
			if ci.SysId != tt.expectedSysID {
				t.Errorf("expected sysId %s, got %s", tt.expectedSysID, ci.SysId)
			}
		})
	}
}

func TestIdentifyReconcileKubernetesNamespace(t *testing.T) {
	tests := []struct {
		name          string
		k8sUID        string
		nsName        string
		clusterK8sUID string
		environment   CMDBEnvironment
		httpResponse  string
		expectedOp    string
		expectedSysID string
		expectedError error
	}{
		{
			name:          "create kubernetes namespace",
			k8sUID:        "ns-uid-1",
			nsName:        "my-namespace",
			clusterK8sUID: "cluster-uid-1",
			environment:   CMDBEnvironmentProduction,
			httpResponse: `{
				"result": {
					"items": [
						{
							"className": "cmdb_ci_kubernetes_namespace",
							"operation": "INSERT",
							"sysId": "300",
							"identifierEntrySysId": "Unknown",
							"errorCount": 0,
							"warningCount": 0,
							"inputIndices": [0]
						},
						{
							"className": "cmdb_ci_kubernetes_cluster",
							"operation": "NO_CHANGE",
							"sysId": "400",
							"identifierEntrySysId": "12345",
							"errorCount": 0,
							"warningCount": 0,
							"inputIndices": [1]
						}
					],
					"hasError": false,
					"hasWarning": false
				}
			}`,
			expectedOp:    "INSERT",
			expectedSysID: "300",
		},
		{
			name:          "missing environment",
			k8sUID:        "ns-uid-1",
			nsName:        "my-namespace",
			clusterK8sUID: "cluster-uid-1",
			environment:   "",
			expectedError: errors.New("environment is required"),
		},
		{
			name:          "invalid environment",
			k8sUID:        "ns-uid-1",
			nsName:        "my-namespace",
			clusterK8sUID: "cluster-uid-1",
			environment:   CMDBEnvironment("Staging"),
			expectedError: errors.New("invalid environment"),
		},
		{
			name:          "missing namespace UID",
			k8sUID:        "",
			nsName:        "my-namespace",
			clusterK8sUID: "cluster-uid-1",
			expectedError: errors.New("kubernetes namespace UID is required"),
		},
		{
			name:          "missing namespace name",
			k8sUID:        "ns-uid-1",
			nsName:        "",
			clusterK8sUID: "cluster-uid-1",
			expectedError: errors.New("kubernetes namespace name is required"),
		},
		{
			name:          "missing cluster UID",
			k8sUID:        "ns-uid-1",
			nsName:        "my-namespace",
			clusterK8sUID: "",
			expectedError: errors.New("kubernetes cluster UID is required"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requestMade := false
			mockHttpClient := &MockHttpClient{
				DoFunc: func(req *http.Request) (*http.Response, error) {
					requestMade = true

					if req.Method != http.MethodPost {
						t.Errorf("expected POST request, got %s", req.Method)
					}
					if req.URL.String() != "http://example.com/identify" {
						t.Errorf("expected URL http://example.com/identify, got %s", req.URL.String())
					}

					body, _ := io.ReadAll(req.Body)
					var payload IdentifyReconcilePayload
					if err := json.Unmarshal(body, &payload); err != nil {
						t.Errorf("failed to unmarshal request body: %v", err)
					}

					if len(payload.Items) != 2 {
						t.Fatalf("expected 2 items in payload, got %d", len(payload.Items))
					}

					// First item: cmdb_ci_kubernetes_namespace
					ns := payload.Items[0]
					if ns.ClassName != "cmdb_ci_kubernetes_namespace" {
						t.Errorf("wrong className: expected cmdb_ci_kubernetes_namespace, got %s", ns.ClassName)
					}
					if ns.InternalID != "namespace_node" {
						t.Errorf("wrong internal_id: expected namespace_node, got %s", ns.InternalID)
					}
					expectedNamespaceK8sUID := tt.k8sUID + " - " + tt.nsName
					if ns.Values["k8s_uid"] != expectedNamespaceK8sUID {
						t.Errorf("wrong value 'k8s_uid': expected %q, got %v", expectedNamespaceK8sUID, ns.Values["k8s_uid"])
					}
					if ns.Values["name"] != tt.nsName {
						t.Errorf("wrong value 'name': expected %q, got %v", tt.nsName, ns.Values["name"])
					}
					if ns.Values["environment"] != tt.environment.String() {
						t.Errorf("wrong value 'environment': expected %q, got %v", tt.environment, ns.Values["environment"])
					}
					if ns.Values["life_cycle_stage"] != "Operational" {
						t.Errorf("wrong value 'life_cycle_stage': expected Operational, got %v", ns.Values["life_cycle_stage"])
					}
					if ns.Values["life_cycle_stage_status"] != "In Use" {
						t.Errorf("wrong value 'life_cycle_stage_status': expected In Use, got %v", ns.Values["life_cycle_stage_status"])
					}
					checkSourceInfo(t, ns.SysObjectSourceInfo)

					// Second item: cmdb_ci_kubernetes_cluster
					cluster := payload.Items[1]
					if cluster.ClassName != "cmdb_ci_kubernetes_cluster" {
						t.Errorf("wrong className: expected cmdb_ci_kubernetes_cluster, got %s", cluster.ClassName)
					}
					if cluster.InternalID != "cluster_node" {
						t.Errorf("wrong internal_id: expected cluster_node, got %s", cluster.InternalID)
					}
					if cluster.Values["k8s_uid"] != tt.clusterK8sUID {
						t.Errorf("wrong value 'k8s_uid': expected %q, got %v", tt.clusterK8sUID, cluster.Values["k8s_uid"])
					}
					checkSourceInfo(t, cluster.SysObjectSourceInfo)

					// Relations
					if len(payload.Relations) != 1 {
						t.Fatalf("expected 1 relation, got %d", len(payload.Relations))
					}
					rel := payload.Relations[0]
					if rel.Type != "Contains::Contained by" {
						t.Errorf("wrong relation type: expected 'Contains::Contained by', got %s", rel.Type)
					}
					if rel.ParentID != "cluster_node" {
						t.Errorf("wrong relation parent_id: expected cluster_node, got %s", rel.ParentID)
					}
					if rel.ChildID != "namespace_node" {
						t.Errorf("wrong relation child_id: expected namespace_node, got %s", rel.ChildID)
					}

					// Reference items
					if len(payload.ReferenceItems) != 1 {
						t.Fatalf("expected 1 reference item, got %d", len(payload.ReferenceItems))
					}
					ref := payload.ReferenceItems[0]
					if ref.ReferenceField != "cluster" {
						t.Errorf("wrong referenceField: expected cluster, got %s", ref.ReferenceField)
					}
					if ref.Referenced != "cluster_node" {
						t.Errorf("wrong referenced: expected cluster_node, got %s", ref.Referenced)
					}
					if ref.ReferencedBy != "namespace_node" {
						t.Errorf("wrong referencedBy: expected namespace_node, got %s", ref.ReferencedBy)
					}
					if ref.SysRelSourceInfo == nil || ref.SysRelSourceInfo.SourceName != "MCMP" {
						t.Errorf("wrong sys_rel_source_info: expected MCMP, got %v", ref.SysRelSourceInfo)
					}

					return &http.Response{
						StatusCode: http.StatusOK,
						Body:       io.NopCloser(strings.NewReader(tt.httpResponse)),
					}, nil
				},
			}

			client := &Client{
				httpClient:           mockHttpClient,
				urlIdentifyReconcile: "http://example.com/identify",
				DebugLogger:          logging.NewDebugLogger(nil),
			}

			ci, err := client.IdentifyReconcileKubernetesNamespace(
				context.Background(),
				tt.k8sUID,
				tt.nsName,
				tt.clusterK8sUID,
				tt.environment,
			)

			if tt.expectedError != nil {
				if err == nil || !strings.Contains(err.Error(), tt.expectedError.Error()) {
					t.Fatalf("expected error containing %q, got %v", tt.expectedError, err)
				}
				if requestMade {
					t.Errorf("expected no HTTP request for validation error")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if ci.Operation != tt.expectedOp {
				t.Errorf("expected operation %s, got %s", tt.expectedOp, ci.Operation)
			}
			if ci.SysId != tt.expectedSysID {
				t.Errorf("expected sysId %s, got %s", tt.expectedSysID, ci.SysId)
			}
		})
	}
}

func TestIdentifyReconcileResponseFindByClassName(t *testing.T) {
	resp := &IdentifyReconcileResponse{}
	resp.Result.Items = []IdentifyReconcileResultItem{
		{ClassName: "cmdb_ci_lb_bigip", Operation: "UPDATE", SysId: "bigip-1"},
		{ClassName: "cmdb_ci_lb_service", Operation: "INSERT", SysId: "svc-1", ErrorCount: 2},
	}

	ci, ok := resp.findByClassName("cmdb_ci_lb_service")
	if !ok {
		t.Fatal("expected to find cmdb_ci_lb_service")
	}
	if ci.SysId != "svc-1" || ci.Operation != "INSERT" || ci.ErrorCount != 2 {
		t.Errorf("unexpected ci result: %+v", ci)
	}

	if _, ok := resp.findByClassName("cmdb_ci_unknown"); ok {
		t.Error("expected no item for unknown class name")
	}

	var nilResp *IdentifyReconcileResponse
	if _, ok := nilResp.findByClassName("cmdb_ci_lb_service"); ok {
		t.Error("expected no item for nil response")
	}
}

// TestIdentifyReconcileCI covers the error paths of the identifyReconcileCI helper:
// a response with hasError=true and a response without a matching result item.
func TestIdentifyReconcileCI(t *testing.T) {
	tests := []struct {
		name          string
		className     string
		httpResponse  string
		expectedError string
	}{
		{
			name:      "hasError true",
			className: IdentifyReconcileLbServiceClass,
			httpResponse: `{
				"result": {
					"items": [],
					"hasError": true,
					"hasWarning": false
				}
			}`,
			expectedError: "identify reconcile operation reported an error",
		},
		{
			name:      "no matching item",
			className: IdentifyReconcileLbServiceClass,
			httpResponse: `{
				"result": {
					"items": [
						{
							"className": "cmdb_ci_lb_bigip",
							"operation": "UPDATE",
							"sysId": "bigip-1",
							"identifierEntrySysId": "Unknown",
							"errorCount": 0,
							"warningCount": 0,
							"inputIndices": [1]
						}
					],
					"hasError": false,
					"hasWarning": false
				}
			}`,
			expectedError: "identify reconcile result does not contain an item of class",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockHttpClient := &MockHttpClient{
				DoFunc: func(req *http.Request) (*http.Response, error) {
					return &http.Response{
						StatusCode: http.StatusOK,
						Body:       io.NopCloser(strings.NewReader(tt.httpResponse)),
					}, nil
				},
			}

			client := &Client{
				httpClient:           mockHttpClient,
				urlIdentifyReconcile: "http://example.com/identify",
				DebugLogger:          logging.NewDebugLogger(nil),
			}

			payload := IdentifyReconcilePayload{
				Items: []IdentifyReconcileItem{
					{ClassName: tt.className},
				},
			}

			_, err := client.identifyReconcileCI(context.Background(), payload, tt.className)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tt.expectedError)
			}
			if !strings.Contains(err.Error(), tt.expectedError) {
				t.Errorf("expected error containing %q, got %q", tt.expectedError, err.Error())
			}
		})
	}
}
