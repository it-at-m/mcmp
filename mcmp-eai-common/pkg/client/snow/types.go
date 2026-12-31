package snow

import (
	"net/http"
	"sort"
	"time"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
)

// IdentifyReconcilePackageRepositoryClass is the ServiceNow class name of the package
// repository CI created by IdentifyReconcilePackageRepository.
const IdentifyReconcilePackageRepositoryClass = "x_lam_lhm_packag_0_cmdb_ci_package_repository"

// IdentifyReconcileLbServiceClass is the ServiceNow class name of the load balancer
// service CI created by IdentifyReconcileLoadBalancer.
const IdentifyReconcileLbServiceClass = "cmdb_ci_lb_service"

// IdentifyReconcileKubernetesNamespaceClass is the ServiceNow class name of the
// Kubernetes namespace CI created by IdentifyReconcileKubernetesNamespace.
const IdentifyReconcileKubernetesNamespaceClass = "cmdb_ci_kubernetes_namespace"

type (
	HttpClient interface {
		Do(req *http.Request) (res *http.Response, err error)
	}

	// ClientConfig holds the configuration for creating a new SNow client
	ClientConfig struct {
		Debug                  bool   `mapstructure:"Debug"`
		AuthServerURL          string `mapstructure:"OAuthUrl"`
		ClientID               string `mapstructure:"OAuthClientId"`
		ClientSecret           string `mapstructure:"OAuthClientSecret"`
		ApiEndpoint            string `mapstructure:"ApiEndpoint"`
		ProxyURL               string `mapstructure:"ProxyUrl"`
		EnableTLSVerify        bool   `mapstructure:"EnableTLSVerify"`
		RequestTimeout         time.Duration
		Scopes                 []string
		CiLinkTemplate         string `mapstructure:"CiLinkTemplate"`
		AppServiceLinkTemplate string `mapstructure:"AppServiceLinkTemplate"`
		ChangeLinkTemplate     string `mapstructure:"ChangeLinkTemplate"`
		IncidentLinkTemplate   string `mapstructure:"IncidentLinkTemplate"`
	}

	Client struct {
		*logging.DebugLogger
		httpClient             HttpClient
		baseUrl                string
		urlAppservice          string
		urlTag                 string
		urlCmdbCi              string
		urlGroup               string
		urlLockedShutdown      string
		urlLockedRightsize     string
		urlVMwareServer        string
		urlCmdbKeyValue        string
		urlCmdbDataTable       string
		urlIdentifyReconcile   string
		urlOraclePdbToServer   string
		urlDbInstanceToServer  string
		urlVMwareInstance      string
		urlChangeStandard      string
		urlChangeNormal        string
		urlChangeClose         string
		urlQuickDiscovery      string
		urlChangeAddCI         string
		urlIncident            string
		ciLinkTemplate         string
		appServiceLinkTemplate string
		changeLinkTemplate     string
		incidentLinkTemplate   string
		debug                  bool
	}

	GetCmdbDataTableParams struct {
		TableName            string
		Query                string
		Fields               []string
		Limit                int
		ExcludeReferenceLink bool
	}

	GetCmdbKeyValueQueryParams struct {
		Key          string
		SysClassName string
		Fields       []string
		Limit        int
	}

	User struct {
		SysID      string `json:"sys_id"`
		Name       string `json:"name"`
		Email      string `json:"email"`
		Department string `json:"department"`
		Company    string `json:"company"`
		UserID     string `json:"user_id"`
		LockedOut  bool   `json:"locked_out"`
		Active     bool   `json:"active"`
	}

	AppService struct {
		SysID                  string   `json:"sys_id"`
		Name                   string   `json:"name"`
		Number                 string   `json:"number"`
		ChangeControl          string   `json:"change_control"`
		AssignmenGroup         string   `json:"assignment_group"`
		UsedFor                string   `json:"used_for"`
		Environment            string   `json:"environment"`
		CSWEnforced            bool     `json:"csw_enforced"`
		OwnedBy                User     `json:"owned_by"`
		ServiceOwnerDelegate   User     `json:"service_owner_delegate"`
		BusinessServiceNumbers []string `json:"deprecated_do_not_use_for_new_development_business_service_number"`
	}

	AppServiceResponse struct {
		Result []AppService `json:"result"`
	}

	TagEntry struct {
		SysID string `json:"sys_id"`
		Key   string `json:"key"`
		Value string `json:"value"`
		CI    string `json:"ci"`
	}

	TagResponse struct {
		Result []TagEntry `json:"result"`
	}

	TagPostRequest struct {
		Key string `json:"key"`
		CI  string `json:"ci"`
	}

	TagPostResponse struct {
		SysID   string `json:"sys_id,omitempty"`
		Key     string `json:"key,omitempty"`
		Value   string `json:"value,omitempty"`
		CI      string `json:"ci,omitempty"`
		Message string `json:"message,omitempty"`
	}

	CmdbCi struct {
		AssetTag          string `json:"asset_tag"`
		SysId             string `json:"sys_id"`
		HardwareStatus    string `json:"hardware_status"`
		HardwareSubstatus string `json:"hardware_substatus"`
		Os                string `json:"os"`
		Fqdn              string `json:"fqdn"`
		OsVersion         string `json:"os_version"`
		SerialNumber      string `json:"serial_number"`
		LastDiscovered    string `json:"last_discovered"`
		SysClassName      string `json:"sys_class_name"`
		IpAddress         string `json:"ip_address"`
		HostName          string `json:"host_name"`
		Name              string `json:"name"`
		VmInstanceUUID    string `json:"vm_instance_uuid,omitempty"`
		MacAddress        string `json:"mac_address,omitempty"`
	}

	CmdbCiResponse struct {
		Result CmdbCi `json:"result"`
	}

	VMwareInstance struct {
		Result []CmdbCi `json:"result"`
	}

	FoundationData struct {
		Name    string `json:"name"`
		SysID   string `json:"sys_id"`
		Manager User   `json:"manager"`
		Members []User `json:"members"`
	}

	FoundationDataResponse struct {
		Result FoundationData `json:"result"`
	}

	// NormalChangeRequest represents the request structure for creating a change
	NormalChangeRequest struct {
		CallbackUrl string                `json:"callbackUrl"`
		Change      NewNormalChangeObject `json:"change"`
		Variables   ChangeVariables       `json:"variables"`
	}

	StandardChangeRequest struct {
		CallbackUrl string                  `json:"callbackUrl"`
		Change      NewStandardChangeObject `json:"change"`
	}

	ChangeCloseRequest struct {
		CloseCode       string `json:"close_code"`
		CloseNotes      string `json:"close_notes"`
		ActualStartDate string `json:"actual_start_date"`
		ActualEndDate   string `json:"actual_end_date"`
	}

	ChangeVariables struct {
		Action string `json:"action"`
	}

	// NewNormalChangeObject represents the change details for creation
	NewNormalChangeObject struct {
		CIs                []string `json:"cis"`
		ApplicationService string   `json:"application_service"`
		ShortDescription   string   `json:"short_description"`
		Description        string   `json:"description"`
		StartDate          string   `json:"start_date"`
		EndDate            string   `json:"end_date"`
		RequestedBy        string   `json:"requested_by"`
		AssignedTo         string   `json:"assigned_to,omitempty"`
		AssignmentGroup    string   `json:"assignment_group,omitempty"`
		Justification      string   `json:"justification"`
		ImplementationPlan string   `json:"implementation_plan"`
		RiskImpactAnalysis string   `json:"risk_impact_analysis"`
		BackoutPlan        string   `json:"backout_plan"`
	}

	// NewStandardChangeObject represents the change details for creation
	NewStandardChangeObject struct {
		CIs                    []string `json:"cis"`
		ApplicationService     string   `json:"application_service"`
		ShortDescription       string   `json:"short_description"`
		Description            string   `json:"description"`
		StartDate              string   `json:"start_date"`
		EndDate                string   `json:"end_date"`
		RequestedBy            string   `json:"requested_by"`
		AssignedTo             string   `json:"assigned_to,omitempty"`
		AssignmentGroup        string   `json:"assignment_group,omitempty"`
		StandardChangeTemplate string   `json:"standard_change_template"`
	}

	// ChangeResponse represents the response structure when creating a change
	ChangeResponse struct {
		SysID                  string   `json:"sys_id"`
		Number                 string   `json:"number"`
		ChangeType             string   `json:"change_type"`
		StandardChangeTemplate string   `json:"standard_change_template"`
		ShortDescription       string   `json:"short_description"`
		Description            string   `json:"description"`
		ApprovalState          string   `json:"approval_state"`
		State                  string   `json:"state"`
		Phase                  string   `json:"phase"`
		StartDate              string   `json:"start_date"`
		EndDate                string   `json:"end_date"`
		CIs                    []string `json:"cis"`
	}

	// QuickDiscoveryRequest DiscoveryWithCallback repräsentiert den Request Body für die Quick Discovery Methode
	QuickDiscoveryRequest struct {
		CallbackURL string `json:"callbackUrl" binding:"required,url"`
		DiscoveryIP string `json:"discovery_ip" binding:"required,ip"`
	}

	ChangeAddCiRequest struct {
		CI string `json:"ci"`
	}

	// IncidentRequest represents the request structure for creating an incident
	IncidentRequest struct {
		CallbackUrl string         `json:"callbackUrl"`
		Incident    IncidentObject `json:"incident"`
	}

	// IncidentObject represents the incident details for creation
	IncidentObject struct {
		ShortDescription string `json:"short_description"`
		Description      string `json:"description"`
		CallerID         string `json:"caller_id"`
		CmdbCi           string `json:"cmdb_ci,omitempty"`
		AssignmentGroup  string `json:"assignment_group,omitempty"`
		CausedBy         string `json:"caused_by,omitempty"`
	}

	// IncidentResponse represents the response structure when creating an incident
	IncidentResponse struct {
		SysID            string `json:"sys_id"`
		Number           string `json:"number"`
		ShortDescription string `json:"short_description"`
		Description      string `json:"description"`
		State            string `json:"state"`
	}

	GreenItData struct {
		CiSysID      string `json:"ci_sys_id"`
		TaskClosedAt string `json:"task_closed_at"`
	}

	GreenItResponse struct {
		Result []GreenItData `json:"result"`
	}

	Server struct {
		SysID string `json:"sys_id"`
		Name  string `json:"name"`
	}

	ServerResponse struct {
		Result Server `json:"result"`
	}

	// IdentifyReconcilePayload represents the payload for the ServiceNow Identify and Reconcile API
	IdentifyReconcilePayload struct {
		Items          []IdentifyReconcileItem          `json:"items"`
		Relations      []IdentifyReconcileRelation      `json:"relations,omitempty"`
		ReferenceItems []IdentifyReconcileReferenceItem `json:"referenceItems,omitempty"`
	}

	IdentifyReconcileItem struct {
		ClassName           string               `json:"className"`
		Lookup              []any                `json:"lookup"`
		Values              map[string]any       `json:"values"`
		InternalID          string               `json:"internal_id,omitempty"`
		SysObjectSourceInfo *SysObjectSourceInfo `json:"sys_object_source_info,omitempty"`
	}

	SysObjectSourceInfo struct {
		SourceName             string `json:"source_name"`
		SourceRecencyTimestamp string `json:"source_recency_timestamp"`
	}

	// IdentifyReconcileLookupEntry represents a single lookup entry used to identify an
	// existing record (e.g. by serial number) before creating or updating a CI.
	IdentifyReconcileLookupEntry struct {
		ClassName           string               `json:"className"`
		Values              map[string]any       `json:"values"`
		SysObjectSourceInfo *SysObjectSourceInfo `json:"sys_object_source_info,omitempty"`
	}

	// IdentifyReconcileRelation represents a relation between two items. ParentID and
	// ChildID reference the internal_id of the corresponding payload items.
	IdentifyReconcileRelation struct {
		Type     string `json:"type"`
		ParentID string `json:"parent_id"`
		ChildID  string `json:"child_id"`
	}

	// IdentifyReconcileReferenceItem represents a reference between two items.
	IdentifyReconcileReferenceItem struct {
		ReferenceField   string            `json:"referenceField"`
		Referenced       string            `json:"referenced"`
		ReferencedBy     string            `json:"referencedBy"`
		SysRelSourceInfo *SysRelSourceInfo `json:"sys_rel_source_info,omitempty"`
	}

	// SysRelSourceInfo represents the source information for a relation.
	SysRelSourceInfo struct {
		SourceName string `json:"source_name"`
	}

	// IdentifyReconcileResponse represents the response from the Identify and Reconcile API
	IdentifyReconcileResponse struct {
		Result struct {
			Items      []IdentifyReconcileResultItem `json:"items"`
			HasError   bool                          `json:"hasError"`
			HasWarning bool                          `json:"hasWarning"`
		} `json:"result"`
	}

	IdentifyReconcileResultItem struct {
		ClassName            string `json:"className"`
		Operation            string `json:"operation"` // INSERT, UPDATE, NO_CHANGE
		SysId                string `json:"sysId"`
		IdentifierEntrySysId string `json:"identifierEntrySysId"`
		ErrorCount           int    `json:"errorCount"`
		WarningCount         int    `json:"warningCount"`
		InputIndices         []int  `json:"inputIndices"`
	}

	// IdentifyReconcileCiResult is a normalized result for a single CI. It decouples
	// the EAI processors from the raw ServiceNow response format and only contains
	// the fields relevant for the discovery.
	IdentifyReconcileCiResult struct {
		ClassName    string `json:"class_name"`
		Operation    string `json:"operation"`
		SysId        string `json:"sys_id"`
		ErrorCount   int    `json:"error_count"`
		WarningCount int    `json:"warning_count"`
	}

	OraclePdbToServer struct {
		OraPdbSysID      string `json:"orapdb_sys_id"`
		OraInstanceSysID string `json:"orainstance_sys_id"`
		ServerSysID      string `json:"server_sys_id"`
	}

	OraclePdbToServerResponse struct {
		Result []OraclePdbToServer `json:"result"`
	}

	DbInstanceToServer struct {
		DbInstanceSysID string `json:"dbinstance_sys_id"`
		ServerSysID     string `json:"server_sys_id"`
	}

	DbInstanceToServerResponse struct {
		Result []DbInstanceToServer `json:"result"`
	}
)

type ConfigurationItemWithAppServices struct {
	RawCI              map[string]any
	AppServicesNumbers map[string]struct{}
}

func NewConfigurationItemWithAppServices(rawCI map[string]any) ConfigurationItemWithAppServices {
	return ConfigurationItemWithAppServices{
		RawCI:              rawCI,
		AppServicesNumbers: make(map[string]struct{}),
	}
}

func (c *ConfigurationItemWithAppServices) GetSysID() string {
	if val, ok := c.RawCI["sys_id"].(string); ok && val != "" {
		return val
	}
	if val, ok := c.RawCI["configuration_item.sys_id"].(string); ok && val != "" {
		return val
	}
	return ""
}

func (c *ConfigurationItemWithAppServices) GetName() string {
	if val, ok := c.RawCI["name"].(string); ok {
		return val
	}
	return ""
}

func (c *ConfigurationItemWithAppServices) GetSysClassName() string {
	if val, ok := c.RawCI["sys_class_name"].(string); ok {
		return val
	}
	return ""
}

func (c *ConfigurationItemWithAppServices) GetLastDiscovered() string {
	if val, ok := c.RawCI["last_discovered"].(string); ok {
		return val
	}
	return ""
}

func (c *ConfigurationItemWithAppServices) GetLifeCycleStage() string {
	if val, ok := c.RawCI["life_cycle_stage"].(string); ok {
		return val
	}
	return ""
}

func (c *ConfigurationItemWithAppServices) GetLifeCycleStageStatus() string {
	if val, ok := c.RawCI["life_cycle_stage_status"].(string); ok {
		return val
	}
	return ""
}

func (c *ConfigurationItemWithAppServices) GetAppServiceNumbers() []string {
	numbers := make([]string, 0, len(c.AppServicesNumbers))
	for num := range c.AppServicesNumbers {
		numbers = append(numbers, num)
	}
	sort.Strings(numbers)
	return numbers
}

func (c *ConfigurationItemWithAppServices) AddAppServiceNumber(number string) {
	if number != "" {
		if c.AppServicesNumbers == nil {
			c.AppServicesNumbers = make(map[string]struct{})
		}
		c.AppServicesNumbers[number] = struct{}{}
	}
}

func (c *ConfigurationItemWithAppServices) IsSysClassName(className string) bool {
	return c.GetSysClassName() == className
}

// IsError prüft, ob die Response einen Fehler enthält
func (r *TagPostResponse) IsError() bool {
	return r.Message != ""
}

// findByClassName returns the first result item matching the given className.
// The second return value indicates whether a matching item was found.
func (r *IdentifyReconcileResponse) findByClassName(className string) (IdentifyReconcileCiResult, bool) {
	if r == nil {
		return IdentifyReconcileCiResult{}, false
	}
	for _, item := range r.Result.Items {
		if item.ClassName == className {
			return IdentifyReconcileCiResult{
				ClassName:    item.ClassName,
				Operation:    item.Operation,
				SysId:        item.SysId,
				ErrorCount:   item.ErrorCount,
				WarningCount: item.WarningCount,
			}, true
		}
	}
	return IdentifyReconcileCiResult{}, false
}

// HasErrors reports whether the CI result contains item-level errors.
func (r IdentifyReconcileCiResult) HasErrors() bool {
	return r.ErrorCount > 0
}

// HasWarnings reports whether the CI result contains item-level warnings.
func (r IdentifyReconcileCiResult) HasWarnings() bool {
	return r.WarningCount > 0
}
