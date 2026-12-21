package processor

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/snow"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
)

// SnowClientInterface defines the contract for ServiceNow client operations.
// This interface abstracts the ServiceNow API calls to enable dependency injection
// and facilitate unit testing with mock implementations.
type SnowClientInterface interface {
	// GetAppServices retrieves all application services from ServiceNow
	GetAppServices() ([]snow.AppService, error)
	// GetFoundationData fetches foundation data including group information by system ID
	GetFoundationData(sysId string) (snow.FoundationData, error)
	// GetCIsForTag retrieves configuration items associated with a specific tag
	GetCIsForTag(tag string) ([]snow.TagEntry, error)
	// GetCmdbCI fetches detailed configuration item data from CMDB by system ID
	GetCmdbCI(sysId string) (snow.CmdbCi, error)
	// GetVMwareInstances retrieves a list of VMware instances from the ServiceNow CMDB. Returns a slice of CmdbCi and an error.
	//	GetVMwareInstances() ([]snow.CmdbCi, error)
	GetLockedShutdown() (map[string]string, error)
	GetLockedRightsize() (map[string]string, error)
	GetServerForVMwareInstance(vmInstanceSysID string) (snow.Server, error)
	GetKubernetesNamespaceData() ([]snow.ConfigurationItemWithAppServices, error)
	GetStorageServerData() ([]snow.ConfigurationItemWithAppServices, error)
	GetStorageVolumeData() ([]snow.ConfigurationItemWithAppServices, error)
	GetStorageQTreeData() ([]snow.ConfigurationItemWithAppServices, error)
	GetCmdbCiCloudServiceAccountData() ([]snow.ConfigurationItemWithAppServices, error)
	GetCmdbCiCloudObjectStorageData() ([]snow.ConfigurationItemWithAppServices, error)
	GetLbServiceData() ([]snow.ConfigurationItemWithAppServices, error)
	GetVMwareInstanceData() ([]snow.ConfigurationItemWithAppServices, error)
	GetCmdbCiServerData() ([]snow.ConfigurationItemWithAppServices, error)
	GetPackageRepositoryData() ([]snow.ConfigurationItemWithAppServices, error)
	GetCmdbCiDbOraPdbInstance() ([]snow.ConfigurationItemWithAppServices, error)
	GetCmdbCiDbOraInstance() ([]snow.ConfigurationItemWithAppServices, error)
	GetCmdbCiDbMySQLInstance() ([]snow.ConfigurationItemWithAppServices, error)
	GetCmdbCiDbPostgreSQLInstance() ([]snow.ConfigurationItemWithAppServices, error)
	GetCmdbCiDbMongoDbInstance() ([]snow.ConfigurationItemWithAppServices, error)
	GetCmdbCiDbMSSQLInstance() ([]snow.ConfigurationItemWithAppServices, error)
	GetDbInstanceToServerMapping() (map[string]map[string]struct{}, error)
	GetOraclePdbToServerMapping() (map[string]map[string]struct{}, map[string]map[string]struct{}, error)
}

const defaultRequestTimeout = 300 * time.Second

var (
	ErrOAuthUrlRequired          = fmt.Errorf("ServiceNow OAuth URL is required")
	ErrOAuthClientIdRequired     = fmt.Errorf("ServiceNow OAuth client ID is required")
	ErrOAuthClientSecretRequired = fmt.Errorf("ServiceNow OAuth client secret is required")
	ErrApiEndpointRequired       = fmt.Errorf("ServiceNow API endpoint is required")
	ErrProxyUrlRequired          = fmt.Errorf("ServiceNow proxy URL is required")
)

// Config describes one ServiceNow source and implements runner.SourceConfig.
// The mapstructure tags keep the historical TOML layout of the [SERVICENOW] section.
type Config struct {
	Enabled               *bool  `mapstructure:"Enabled"`
	Debug                 bool   `mapstructure:"Debug"`
	OAuthUrl              string `mapstructure:"OAuthUrl"`
	OAuthClientId         string `mapstructure:"OAuthClientId"`
	OAuthClientSecret     string `mapstructure:"OAuthClientSecret"`
	ApiEndpoint           string `mapstructure:"ApiEndpoint"`
	ProxyUrl              string `mapstructure:"ProxyUrl"`
	RequestTimeoutSeconds int    `mapstructure:"RequestTimeoutSeconds"`
}

// IsEnabled returns true when Enabled is not set (nil) or explicitly true, so
// existing TOMLs without an Enabled key keep working as before.
func (c Config) IsEnabled() bool { return c.Enabled == nil || *c.Enabled }

func (c Config) Validate() error {
	if !c.IsEnabled() {
		return nil
	}
	switch {
	case c.OAuthUrl == "":
		return ErrOAuthUrlRequired
	case c.OAuthClientId == "":
		return ErrOAuthClientIdRequired
	case c.OAuthClientSecret == "":
		return ErrOAuthClientSecretRequired
	case c.ApiEndpoint == "":
		return ErrApiEndpointRequired
	case c.ProxyUrl == "":
		return ErrProxyUrlRequired
	}
	if c.RequestTimeoutSeconds < 0 {
		return fmt.Errorf("SERVICENOW.RequestTimeoutSeconds must not be negative")
	}
	return nil
}

// ToSnowClientConfig converts the TOML configuration into the common snow client config.
func (c Config) ToSnowClientConfig() snow.ClientConfig {
	timeout := time.Duration(c.RequestTimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = defaultRequestTimeout
	}
	return snow.ClientConfig{
		Debug:           c.Debug,
		AuthServerURL:   c.OAuthUrl,
		ClientID:        c.OAuthClientId,
		ClientSecret:    c.OAuthClientSecret,
		ApiEndpoint:     c.ApiEndpoint,
		ProxyURL:        c.ProxyUrl,
		EnableTLSVerify: true,
		RequestTimeout:  timeout,
		Scopes:          []string{},
	}
}

type (
	// ServiceProcessor orchestrates the processing of ServiceNow data into MCMP format.
	// It maintains internal maps to prevent duplicate processing and ensure data consistency.
	// The processor handles complex relationships between users, groups, CIs and app services.
	ServiceProcessor struct {
		// snowClient provides access to ServiceNow API operations
		snowClient SnowClientInterface

		// userMap stores processed users indexed by their system ID to prevent duplicates
		userMap map[string]*User

		// groupMap stores processed groups indexed by their system ID to prevent duplicates
		groupMap map[string]*Group

		// ciMap stores processed configuration items indexed by their system ID to prevent duplicates
		ciMap map[string]*ServerCI

		// appServices holds the final list of processed application services
		appServices []AppService

		k8sClusters         map[string]*KubernetesClusterCI
		storageServers      map[string]*ServerCI
		storageVolumes      map[string]*StorageCI
		storageQTrees       map[string]*StorageCI
		storageAccounts     map[string]*CloudObjectCI
		storageBuckets      map[string]*CloudObjectCI
		lbServices          map[string]*LbServiceCI
		packageRepositories map[string]*PackageRepositoryCI
		dbInstances         map[string]*DatabaseCI
		dbPdbInstances      map[string]*DatabaseCI
		lockedShutdownMap   map[string]string
		lockedRightsizeMap  map[string]string
		// logger carries the structured logger shared with the runner
		logger logging.Logger
	}
)

// NewServiceProcessor creates a ServiceProcessor for an already constructed client.
// It is the injection point for tests; production code uses NewProcessor.
func NewServiceProcessor(snowClient SnowClientInterface, logger logging.Logger) *ServiceProcessor {
	if logger == nil {
		logger = logging.NewNoOpLogger()
	}
	return &ServiceProcessor{
		snowClient:          snowClient,
		userMap:             make(map[string]*User),
		groupMap:            make(map[string]*Group),
		ciMap:               make(map[string]*ServerCI),
		k8sClusters:         make(map[string]*KubernetesClusterCI),
		storageServers:      make(map[string]*ServerCI),
		storageVolumes:      make(map[string]*StorageCI),
		storageQTrees:       make(map[string]*StorageCI),
		storageAccounts:     make(map[string]*CloudObjectCI),
		storageBuckets:      make(map[string]*CloudObjectCI),
		lbServices:          make(map[string]*LbServiceCI),
		packageRepositories: make(map[string]*PackageRepositoryCI),
		dbInstances:         make(map[string]*DatabaseCI),
		dbPdbInstances:      make(map[string]*DatabaseCI),
		appServices:         make([]AppService, 0),
		logger:              logger,
	}
}

// NewProcessor builds the ServiceNow client from the configuration and returns a Processor.
func NewProcessor(cfg Config, logger logging.Logger) (*ServiceProcessor, error) {
	snowClient, err := snow.NewClient(cfg.ToSnowClientConfig())
	if err != nil {
		return nil, fmt.Errorf("failed to create ServiceNow client: %w", err)
	}
	return NewServiceProcessor(snowClient, logger), nil
}

// ProcessAppServices is the main orchestration method that processes all ServiceNow application services.
// It fetches app services from ServiceNow and processes their associated users, groups, and CIs.
// The method maintains referential integrity by processing dependencies before the main entities.
//
// Processing workflow:
// 1. Fetch all VMware instances from ServiceNow
// 2. Fetch all app services from ServiceNow
// 3. For each app service:
//   - Process owner and delegate users
//   - Process assignment groups (including their managers and members)
//   - Process associated configuration items
//   - Convert to MCMP format and store
//
// 4. Log processing statistics
//
// Returns:
//   - error: nil on success, or an error describing what went wrong
func (sp *ServiceProcessor) ProcessAppServices(ctx context.Context) error {
	var err error
	err = sp.ProcessKubernetesNamespaces()
	if err != nil {
		return fmt.Errorf("error processing Kubernetes namespaces: %w", err)
	}
	err = sp.ProcessLbServices()
	if err != nil {
		return fmt.Errorf("error processing load balancer services: %w", err)
	}
	err = sp.ProcessStorageServers()
	if err != nil {
		return fmt.Errorf("error processing storage server: %w", err)
	}
	err = sp.ProcessStorageVolumes()
	if err != nil {
		return fmt.Errorf("error processing storage volumes: %w", err)
	}
	err = sp.ProcessStorageQTree()
	if err != nil {
		return fmt.Errorf("error processing storage QTrees: %w", err)
	}
	err = sp.ProcessStorageS3Accounts()
	if err != nil {
		return fmt.Errorf("error processing storage S3 accounts: %w", err)
	}
	err = sp.ProcessStorageS3Buckets()
	if err != nil {
		return fmt.Errorf("error processing storage S3 buckets: %w", err)
	}
	err = sp.ProcessDatabaseInstances()
	if err != nil {
		return fmt.Errorf("error processing database instances: %w", err)
	}
	err = sp.ProcessDatabasePdbInstances()
	if err != nil {
		return fmt.Errorf("error processing database pdb instances: %w", err)
	}
	err = sp.ProcessPackageRepositories()
	if err != nil {
		return fmt.Errorf("error processing package repositories: %w", err)
	}

	sp.lockedShutdownMap, err = sp.snowClient.GetLockedShutdown()
	if err != nil {
		sp.logger.Warn("Error loading locked shutdown data", logging.KeyError, err)
	}
	sp.lockedRightsizeMap, err = sp.snowClient.GetLockedRightsize()
	if err != nil {
		sp.logger.Warn("Error loading locked rightsizing data", logging.KeyError, err)
	}

	snowVMwareInstances, err := sp.snowClient.GetVMwareInstanceData()
	if err != nil {
		return fmt.Errorf("error loading cmdb_ci_vmware_instance services: %w", err)
	}
	for _, snowVMwareInstance := range snowVMwareInstances {

		// Convert ServiceNow CI format to MCMP format and cache
		mcmpCI := sp.convertConfigurationItemWithAppServicesToMcmoCI(snowVMwareInstance)
		server, err := sp.snowClient.GetServerForVMwareInstance(snowVMwareInstance.GetSysID())
		if err != nil {
			sp.debugPrintf("Warning: could not fetch server for VMware instance %s: %v", snowVMwareInstance.GetName(), err)
		} else if server.SysID != "" {
			mcmpCI.ServerSysID = server.SysID
		} else {
			sp.debugPrintf("Info: No server relation found for VMware instance %s", snowVMwareInstance.GetName())
		}
		sp.ciMap[snowVMwareInstance.GetSysID()] = &mcmpCI
		sp.debugPrintf("CI %s stored in ciMap", snowVMwareInstance.GetName())
	}

	snowServers, err := sp.snowClient.GetCmdbCiServerData()
	if err != nil {
		return fmt.Errorf("error loading cmdb_ci_server services: %w", err)
	}
	for _, snowServer := range snowServers {

		// Convert ServiceNow CI format to MCMP format and cache
		mcmpCI := sp.convertConfigurationItemWithAppServicesToMcmoCI(snowServer)
		sp.ciMap[snowServer.GetSysID()] = &mcmpCI
		sp.debugPrintf("CI %s stored in ciMap", snowServer.GetName())
	}

	// Fetch all application services from ServiceNow
	snowAppServices, err := sp.snowClient.GetAppServices()
	if err != nil {
		return fmt.Errorf("error loading app services: %w", err)
	}

	sp.debugPrintf("Processing %d app services", len(snowAppServices))

	// Process each application service and its dependencies
	for _, snowAppService := range snowAppServices {
		if err := ctx.Err(); err != nil {
			return err
		}
		sp.debugPrintf("Processing app service: %s (Number: %s)", snowAppService.Name, snowAppService.Number)

		// Process the service owner user if present
		// This ensures user data is available when converting the app service
		if snowAppService.OwnedBy.SysID != "" {
			sp.processUser(snowAppService.OwnedBy)
		}

		// Process the service owner delegate user if present
		// Delegates can perform owner functions and need to be tracked
		if snowAppService.ServiceOwnerDelegate.SysID != "" {
			sp.processUser(snowAppService.ServiceOwnerDelegate)
		}

		// Process the assignment group including its manager and members
		// Groups are essential for understanding service ownership structure
		if snowAppService.AssignmenGroup != "" {
			if err := sp.processAssignmentGroup(snowAppService.AssignmenGroup); err != nil {
				sp.debugPrintf("Error processing assignment group %s: %v", snowAppService.AssignmenGroup, err)
			}
		}

		// Process configuration items associated with this app service
		// CIs represent the technical infrastructure supporting the service
		var ciSysIDs []string
		if snowAppService.Number != "" {
			ciSysIDs, err = sp.processCIsForAppService(snowAppService.Number)
			if err != nil {
				sp.debugPrintf("Error processing CIs for app service %s: %v", snowAppService.Number, err)
			}
		}

		// Convert ServiceNow format to MCMP format and store
		mcmpAppService := sp.convertSnowAppServiceToMcmpAppService(snowAppService, ciSysIDs)
		sp.appServices = append(sp.appServices, mcmpAppService)
	}

	// Log final processing statistics for monitoring and debugging
	sp.debugPrintf("Processing completed. UserMap: %d, GroupMap: %d, CIMap: %d, AppServices: %d",
		len(sp.userMap), len(sp.groupMap), len(sp.ciMap), len(sp.appServices))

	return nil
}

// processAssignmentGroup processes a ServiceNow assignment group and its related entities.
// It fetches foundation data which includes group details, manager, and member information.
// The method uses caching to avoid reprocessing the same group multiple times.
//
// Processing steps:
// 1. Check if group is already processed (cached)
// 2. Fetch foundation data from ServiceNow
// 3. Process group manager user
// 4. Process all group member users
// 5. Create and cache MCMP group structure
//
// Parameters:
//   - assignmentGroup: System ID of the assignment group to process
//
// Returns:
//   - error: nil on success, or an error if foundation data cannot be retrieved
func (sp *ServiceProcessor) processAssignmentGroup(assignmentGroup string) error {
	// Check cache to avoid duplicate processing
	if _, exists := sp.groupMap[assignmentGroup]; exists {
		sp.debugPrintf("Assignment group %s already exists in groupMap", assignmentGroup)
		return nil
	}

	// Fetch comprehensive group data from ServiceNow
	foundationData, err := sp.snowClient.GetFoundationData(assignmentGroup)
	if err != nil {
		return fmt.Errorf("error loading foundation data for %s: %w", assignmentGroup, err)
	}

	// Process group manager if present
	// Managers have special privileges and must be tracked as users
	var managerSysID string
	if foundationData.Manager.SysID != "" {
		sp.processUser(foundationData.Manager)
		managerSysID = foundationData.Manager.SysID
	}

	// Process all group members
	// Pre-allocate slice for efficiency when member count is known
	memberSysIDs := make([]string, 0, len(foundationData.Members))
	for _, member := range foundationData.Members {
		sp.processUser(member)
		memberSysIDs = append(memberSysIDs, member.SysID)
	}

	// Create MCMP group structure with processed data
	group := Group{
		SysID:   foundationData.SysID,
		Name:    foundationData.Name,
		Manager: managerSysID,
		Members: memberSysIDs,
	}

	// Cache the processed group to prevent duplicate processing
	sp.groupMap[assignmentGroup] = &group
	sp.debugPrintf("Assignment group %s stored in groupMap", assignmentGroup)

	return nil
}

// processUser processes a ServiceNow user and converts it to MCMP format.
// It uses caching to ensure each user is only processed once, improving performance
// and preventing duplicate entries in the final dataset.
//
// Parameters:
//   - user: ServiceNow user object to process
func (sp *ServiceProcessor) processUser(user snow.User) {
	// Skip processing if user has no system ID (invalid user)
	if user.SysID == "" {
		return
	}

	// Check cache to avoid duplicate processing
	if _, exists := sp.userMap[user.SysID]; exists {
		sp.debugPrintf("User %s already exists in userMap", user.Name)
		return
	}

	// Convert ServiceNow user format to MCMP format
	mcmpUser := sp.convertSnowUserToMcmpUser(user)
	// Cache the processed user
	sp.userMap[user.SysID] = &mcmpUser
	sp.debugPrintf("User %s stored in userMap", user.Name)
}

// processCIsForAppService processes all configuration items associated with an application service.
// It uses the app service number as a tag to find related CIs in ServiceNow's tagging system.
// The method fetches detailed CI information and caches it to prevent duplicate processing.
//
// Processing workflow:
// 1. Fetch tag entries for the app service number
// 2. For each tag entry containing a CI reference:
//   - Add CI system ID to the result list
//   - Check if CI is already processed (cached)
//   - Fetch detailed CI data from CMDB
//   - Convert to MCMP format and cache
//
// Parameters:
//   - appServiceNumber: The application service number used as a tag identifier
//
// Returns:
//   - []string: List of CI system IDs associated with the app service
//   - error: nil on success, or an error if tag entries cannot be retrieved
func (sp *ServiceProcessor) processCIsForAppService(appServiceNumber string) ([]string, error) {
	var ciSysIDs []string

	// Fetch tag entries using app service number as tag
	tagEntries, err := sp.snowClient.GetCIsForTag(appServiceNumber)
	if err != nil {
		return ciSysIDs, fmt.Errorf("error loading tag entries for %s: %w", appServiceNumber, err)
	}

	sp.debugPrintf("Found tag entries for %s: %d", appServiceNumber, len(tagEntries))

	// Process each tag entry that contains a CI reference
	for _, tagEntry := range tagEntries {
		// Skip entries without CI reference
		if tagEntry.CI == "" {
			continue
		}

		// Add CI system ID to result list (always done, even if CI is cached)
		ciSysIDs = append(ciSysIDs, tagEntry.CI)

		// Check cache to avoid duplicate CI processing
		if _, exists := sp.ciMap[tagEntry.CI]; exists {
			sp.debugPrintf("CI %s already exists in ciMap", tagEntry.CI)
			continue
		}

		// Fetch detailed CI data from ServiceNow CMDB
		cmdbCI, err := sp.snowClient.GetCmdbCI(tagEntry.CI)
		if err != nil {
			// Log error but continue processing other CIs
			sp.debugPrintf("Error loading CI %s: %v", tagEntry.CI, err)
			continue
		}

		// Convert ServiceNow CI format to MCMP format and cache
		mcmpCI := sp.convertSnowCIToMcmpCI(cmdbCI)
		sp.ciMap[tagEntry.CI] = &mcmpCI
		sp.debugPrintf("CI %s stored in ciMap", cmdbCI.Name)
	}

	return ciSysIDs, nil
}

// convertSnowUserToMcmpUser converts a ServiceNow user object to MCMP user format.
// This conversion focuses on essential user attributes needed for MCMP integration.
//
// Parameters:
//   - snowUser: ServiceNow user object to convert
//
// Returns:
//   - mcmp.User: Converted user in MCMP format
func (sp *ServiceProcessor) convertSnowUserToMcmpUser(snowUser snow.User) User {
	return User{
		SysID:      snowUser.SysID,
		UserID:     snowUser.UserID,
		Department: snowUser.Department,
		Name:       snowUser.Name,
		Email:      snowUser.Email,
	}
}

func (sp *ServiceProcessor) convertConfigurationItemWithAppServicesToMcmoCI(configurationItemWithAppServices snow.ConfigurationItemWithAppServices) ServerCI {
	rawCI := configurationItemWithAppServices.RawCI
	sysID := configurationItemWithAppServices.GetSysID()
	mcmpCI := ServerCI{
		Name:           configurationItemWithAppServices.GetName(),
		SysID:          sysID,
		SysClassName:   configurationItemWithAppServices.GetSysClassName(),
		LastDiscovered: configurationItemWithAppServices.GetLastDiscovered(),
		IPAddress:      sp.getStringValue(rawCI, "ip_address"),
		FQDN:           sp.getStringValue(rawCI, "fqdn"),
		VmInstanceUUID: sp.getStringValue(rawCI, "vm_instance_uuid"),

		SerialNumber:   sp.getStringValue(rawCI, "serial_number"),
		OS:             sp.getStringValue(rawCI, "os"),
		OSVersion:      sp.getStringValue(rawCI, "os_version"),
		OsDomain:       sp.getStringValue(rawCI, "os_domain"),
		HardwareStatus: sp.getStringValue(rawCI, "hardware_status"),
		MacAddress:     sp.getStringValue(rawCI, "mac_address"),

		Company:              sp.getStringValue(rawCI, "company"),
		DefaultGateway:       sp.getStringValue(rawCI, "default_gateway"),
		DnsDomain:            sp.getStringValue(rawCI, "dns_domain"),
		Environment:          sp.getStringValue(rawCI, "environment"),
		HostName:             sp.getStringValue(rawCI, "host_name"),
		InstallDate:          sp.getStringValue(rawCI, "install_date"),
		InstallStatus:        sp.getStringValue(rawCI, "install_status"),
		LifeCycleStage:       configurationItemWithAppServices.GetLifeCycleStage(),
		LifeCycleStageStatus: configurationItemWithAppServices.GetLifeCycleStageStatus(),
		Manufacturer:         sp.getStringValue(rawCI, "manufacturer"),
		ModelID:              sp.getStringValue(rawCI, "model_id"),
		OperationalStatus:    sp.getStringValue(rawCI, "operational_status"),
		Virtual:              sp.getStringValue(rawCI, "virtual"),

		BiosUUID:    sp.getStringValue(rawCI, "bios_uuid"),
		ObjectID:    sp.getStringValue(rawCI, "object_id"),
		VcenterUUID: sp.getStringValue(rawCI, "vcenter_uuid"),
		Template:    sp.getStringValue(rawCI, "template"),

		AppServiceNumbers: configurationItemWithAppServices.GetAppServiceNumbers(),
	}
	// Check for locked shutdown status
	if closedAt, exists := sp.lockedShutdownMap[sysID]; exists {
		mcmpCI.ShutdownTaskClosedAt = closedAt
		// If closedAt is empty, the change is still open and the CI is locked
		mcmpCI.LockedShutdown = closedAt == ""
	}

	// Check for locked rightsize status
	if closedAt, exists := sp.lockedRightsizeMap[sysID]; exists {
		mcmpCI.RightsizeTaskClosedAt = closedAt
		// If closedAt is empty, the change is still open and the CI is locked
		mcmpCI.LockedRightsize = closedAt == ""
	}

	return mcmpCI
}

// convertSnowCIToMcmpCI converts a ServiceNow configuration item to MCMP CI format.
// This conversion maps ServiceNow CMDB fields to their MCMP equivalents, preserving
// essential infrastructure information for asset management and monitoring.
// It also enriches the CI with locked status information for Shutdown and Rightsizing.
func (sp *ServiceProcessor) convertSnowCIToMcmpCI(snowCI snow.CmdbCi) ServerCI {
	mcmpCI := ServerCI{
		Name:           snowCI.Name,
		SysID:          snowCI.SysId,
		SerialNumber:   snowCI.SerialNumber,
		SysClassName:   snowCI.SysClassName,
		IPAddress:      snowCI.IpAddress,
		FQDN:           snowCI.Fqdn,
		OS:             snowCI.Os,
		OSVersion:      snowCI.OsVersion,
		HardwareStatus: snowCI.HardwareStatus,
		LastDiscovered: snowCI.LastDiscovered,
		VmInstanceUUID: snowCI.VmInstanceUUID,
		MacAddress:     snowCI.MacAddress,
	}

	// Check for locked shutdown status
	if closedAt, exists := sp.lockedShutdownMap[snowCI.SysId]; exists {
		mcmpCI.ShutdownTaskClosedAt = closedAt
		// If closedAt is empty, the change is still open and the CI is locked
		mcmpCI.LockedShutdown = closedAt == ""
	}

	// Check for locked rightsize status
	if closedAt, exists := sp.lockedRightsizeMap[snowCI.SysId]; exists {
		mcmpCI.RightsizeTaskClosedAt = closedAt
		// If closedAt is empty, the change is still open and the CI is locked
		mcmpCI.LockedRightsize = closedAt == ""
	}

	return mcmpCI
}

// convertSnowAppServiceToMcmpAppService converts a ServiceNow application service to MCMP format.
// This conversion creates the final app service structure with references to processed users,
// groups, and CIs using their system IDs for referential integrity.
//
// Parameters:
//   - snowAppService: ServiceNow application service object to convert
//   - ciSysIDs: List of CI system IDs associated with this app service
//
// Returns:
//   - mcmp.AppService: Converted application service in MCMP format
func (sp *ServiceProcessor) convertSnowAppServiceToMcmpAppService(snowAppService snow.AppService, ciSysIDs []string) AppService {
	return AppService{
		SysID:                  snowAppService.SysID,
		Name:                   snowAppService.Name,
		Number:                 snowAppService.Number,
		Group:                  snowAppService.AssignmenGroup,
		UsedFor:                snowAppService.UsedFor,
		Environment:            snowAppService.Environment,
		CSWEnforced:            snowAppService.CSWEnforced,
		OwnedBy:                snowAppService.OwnedBy.SysID,
		ServiceOwnerDelegate:   snowAppService.ServiceOwnerDelegate.SysID,
		BusinessServiceNumbers: snowAppService.BusinessServiceNumbers,
		ServerCIs:              ciSysIDs,
	}
}

// debugPrintf provides conditional debug logging functionality.
// Messages are only logged when debug mode is enabled, reducing noise in production.
//
// Parameters:
//   - format: Printf-style format string
//   - a: Variable arguments for format string substitution
func (sp *ServiceProcessor) debugPrintf(format string, a ...any) {
	sp.logger.Debug(fmt.Sprintf(format, a...))
}

// GetSnowData aggregates all processed data into a single MCMP SnowData structure.
// This method converts the internal maps to slices for JSON serialization and export.
// It's the primary method for retrieving the complete processed dataset.
//
// The result is sorted deterministically (users by user_id, everything else by
// name) so that two exports can be compared with a plain diff.
//
// Returns:
//   - mcmp.SnowData: Complete dataset containing all processed users, groups, CIs, and app services
func (sp *ServiceProcessor) GetSnowData() SnowData {
	data := SnowData{
		Users:                  mapToSlice(sp.userMap),
		Groups:                 mapToSlice(sp.groupMap),
		CmdbCIs:                mapToSlice(sp.ciMap),
		AppServices:            sp.appServices,
		KubernetesClusterCIs:   mapToSlice(sp.k8sClusters),
		StorageServerCIs:       mapToSlice(sp.storageServers),
		StorageVolumeCIs:       mapToSlice(sp.storageVolumes),
		StorageQTreeCIs:        mapToSlice(sp.storageQTrees),
		StorageAccountCIs:      mapToSlice(sp.storageAccounts),
		StorageBucketCIs:       mapToSlice(sp.storageBuckets),
		LbServiceCI:            mapToSlice(sp.lbServices),
		PackageRepositoryCIs:   mapToSlice(sp.packageRepositories),
		DatabaseInstanceCIs:    mapToSlice(sp.dbInstances),
		DatabasePdbInstanceCIs: mapToSlice(sp.dbPdbInstances),
	}
	sortSnowData(&data)
	return data
}

// Fetch loads all ServiceNow data and returns it as a single export document.
// The common runner injects the metadata and hands the payload to the file/HTTP
// datasource, so the processor no longer serializes or writes anything itself.
func (sp *ServiceProcessor) Fetch(ctx context.Context) (*SnowData, error) {
	if err := sp.ProcessAppServices(ctx); err != nil {
		return nil, err
	}
	data := sp.GetSnowData()
	return &data, nil
}

// GetAppServices returns the list of processed application services.
// This method provides access to the final processed app services list.
//
// Returns:
//   - []mcmp.AppService: List of processed application services
func (sp *ServiceProcessor) GetAppServices() []AppService {
	return sp.appServices
}

func (sp *ServiceProcessor) GetUserMap() map[string]*User {
	return sp.userMap
}

func (sp *ServiceProcessor) GetGroupMap() map[string]*Group {
	return sp.groupMap
}

func (sp *ServiceProcessor) GetCIMap() map[string]*ServerCI {
	return sp.ciMap
}

// ProcessKubernetesNamespaces fetches and transforms Kubernetes namespace data from ServiceNow.
func (sp *ServiceProcessor) ProcessKubernetesNamespaces() error {
	dataList, err := sp.snowClient.GetKubernetesNamespaceData()
	if err != nil {
		return fmt.Errorf("error loading kubernetes namespaces: %w", err)
	}

	for _, data := range dataList {
		res := data.RawCI
		sysID := data.GetSysID()
		if sysID == "" {
			continue
		}

		// Check if the cluster has the correct sys_class
		clusterClass := sp.getStringValue(res, "cluster.sys_class_name")
		if clusterClass != "cmdb_ci_kubernetes_cluster" {
			sp.debugPrintf("Skipping namespace %s because cluster class is %s", data.GetName(), clusterClass)
			continue
		}

		clusterSysID := sp.getStringValue(res, "cluster.sys_id")
		if clusterSysID == "" {
			continue
		}

		cluster, exists := sp.k8sClusters[clusterSysID]
		if !exists {
			cluster = &KubernetesClusterCI{
				Name:                 sp.getStringValue(res, "cluster.name"),
				SysID:                sp.getStringValue(res, "cluster.sys_id"),
				SysClass:             sp.getStringValue(res, "cluster.sys_class_name"),
				LastDiscovered:       sp.getStringValue(res, "cluster.last_discovered"),
				LifeCycleStage:       sp.getNestedValue(res, "cluster.life_cycle_stage"),
				LifeCycleStageStatus: sp.getNestedValue(res, "cluster.life_cycle_stage_status"),
				K8SUID:               sp.getStringValue(res, "cluster.k8s_uid"),
				Environment:          sp.getStringValue(res, "cluster.environment"),
			}
			sp.k8sClusters[clusterSysID] = cluster
		}

		k8sUID := sp.getStringValue(res, "k8s_uid")
		if k8sUID != "" {
			parts := strings.Split(k8sUID, " ")
			k8sUID = parts[0]
		}
		ns := KubernetesNamespaceCI{
			Name:                 data.GetName(),
			SysID:                sysID,
			SysClass:             data.GetSysClassName(),
			LastDiscovered:       data.GetLastDiscovered(),
			LifeCycleStage:       data.GetLifeCycleStage(),
			LifeCycleStageStatus: data.GetLifeCycleStageStatus(),
			K8sUID:               k8sUID,
			Environment:          sp.getStringValue(res, "environment"),
			AppServiceNumbers:    data.GetAppServiceNumbers(),
		}
		cluster.KubernetesNamespaceCIs = append(cluster.KubernetesNamespaceCIs, ns)

	}
	return nil
}

func (sp *ServiceProcessor) ProcessStorageServers() error {
	dataList, err := sp.snowClient.GetStorageServerData()
	if err != nil {
		return fmt.Errorf("error loading storage server: %w", err)
	}

	for _, data := range dataList {
		res := data.RawCI
		sysID := data.GetSysID()
		if sysID == "" {
			continue
		}
		storageServerCI := &ServerCI{
			Name:                 data.GetName(),
			SysID:                sysID,
			SysClassName:         data.GetSysClassName(),
			LifeCycleStage:       data.GetLifeCycleStage(),
			LifeCycleStageStatus: data.GetLifeCycleStageStatus(),
			LastDiscovered:       data.GetLastDiscovered(),
			SerialNumber:         sp.getStringValue(res, "serial_number"),
			AppServiceNumbers:    data.GetAppServiceNumbers(),
		}
		sp.storageServers[sysID] = storageServerCI
	}
	return nil
}

// ProcessStorageVolumes fetches and transforms Storage Volume data from ServiceNow.
func (sp *ServiceProcessor) ProcessStorageVolumes() error {
	dataList, err := sp.snowClient.GetStorageVolumeData()
	if err != nil {
		return fmt.Errorf("error loading storage volumes: %w", err)
	}

	for _, data := range dataList {
		res := data.RawCI
		sysID := data.GetSysID()
		if sysID == "" {
			continue
		}
		storageType := sp.getStringValue(res, "storage_type")
		volumeID := sp.getStringValue(res, "volume_id")
		qTreeID := ""
		if storageType == "QTree" && volumeID != "" {
			parts := strings.Split(volumeID, "/")
			volumeID = parts[0]
			if len(parts) > 1 {
				qTreeID = parts[1]
			}
			if len(parts) < 2 {
				sp.logger.Warn("Invalid volume ID format", "volume_id", volumeID, "sys_id", sysID)
			}
		}

		// Skip invalid volume IDs that are not a valid UUID
		if _, err := uuid.Parse(volumeID); err != nil {
			sp.debugPrintf("Skipping volume %s because volumeID %s is not a valid UUID, sys_id %s", data.GetName(), volumeID, sysID)
			continue
		}

		storageVolumeCI := &StorageCI{
			Name:                 data.GetName(),
			SysID:                sysID,
			SysClass:             data.GetSysClassName(),
			LifeCycleStage:       data.GetLifeCycleStage(),
			LifeCycleStageStatus: data.GetLifeCycleStageStatus(),
			LastDiscovered:       data.GetLastDiscovered(),
			StorageType:          storageType,
			ClusterID:            sp.getStringValue(res, "cluster_id"),
			VolumeID:             volumeID,
			QTreeID:              qTreeID,
			ObjectID:             sp.getStringValue(res, "object_id"),
			SvmUUID:              sp.getStringValue(res, "computer.serial_number"),
			AppServiceNumbers:    data.GetAppServiceNumbers(),
		}
		sp.storageVolumes[sysID] = storageVolumeCI
	}
	return nil
}

// ProcessStorageVolumes fetches and transforms Storage Volume data from ServiceNow.
func (sp *ServiceProcessor) ProcessStorageQTree() error {
	dataList, err := sp.snowClient.GetStorageQTreeData()
	if err != nil {
		return fmt.Errorf("error loading storage volumes: %w", err)
	}

	for _, data := range dataList {
		res := data.RawCI
		sysID := data.GetSysID()
		if sysID == "" {
			continue
		}
		storageType := sp.getStringValue(res, "storage_type")
		volumeID := sp.getStringValue(res, "volume_id")
		qTreeID := ""
		if storageType == "QTree" && volumeID != "" {
			parts := strings.Split(volumeID, "/")
			volumeID = parts[0]
			if len(parts) > 1 {
				qTreeID = parts[1]
			}
			if len(parts) < 2 {
				sp.logger.Warn("Invalid volume ID format", "volume_id", volumeID, "sys_id", sysID)
			}
		}

		// Skip invalid volume IDs that are not a valid UUID
		if _, err := uuid.Parse(volumeID); err != nil {
			sp.debugPrintf("Skipping QTree %s because volumeID %s is not a valid UUID, sys_id %s", data.GetName(), volumeID, sysID)
			continue
		}

		storageQTreeCI := &StorageCI{
			Name:                 data.GetName(),
			SysID:                sysID,
			SysClass:             data.GetSysClassName(),
			LifeCycleStage:       data.GetLifeCycleStage(),
			LifeCycleStageStatus: data.GetLifeCycleStageStatus(),
			LastDiscovered:       data.GetLastDiscovered(),
			StorageType:          storageType,
			ClusterID:            sp.getStringValue(res, "cluster_id"),
			VolumeID:             volumeID,
			QTreeID:              qTreeID,
			ObjectID:             sp.getStringValue(res, "object_id"),
			SvmUUID:              sp.getStringValue(res, "computer.serial_number"),
			AppServiceNumbers:    data.GetAppServiceNumbers(),
		}
		sp.storageQTrees[sysID] = storageQTreeCI
	}
	return nil
}

func (sp *ServiceProcessor) ProcessStorageS3Accounts() error {
	dataList, err := sp.snowClient.GetCmdbCiCloudServiceAccountData()
	if err != nil {
		return fmt.Errorf("failed to fetch cloud service account for table cmdb_ci_cloud_service_account: %w", err)
	}
	for _, data := range dataList {
		res := data.RawCI
		sysID := sp.getStringValue(res, "configuration_item.sys_id")
		if sysID == "" {
			continue
		}
		tenant := &CloudObjectCI{
			SysID:             sysID,
			Name:              sp.getStringValue(res, "configuration_item.name"),
			SysClass:          sp.getStringValue(res, "configuration_item.sys_class_name"),
			AccountId:         sp.getStringValue(res, "value"),
			AppServiceNumbers: data.GetAppServiceNumbers(),
		}
		sp.storageAccounts[sysID] = tenant
	}
	return nil
}

func (sp *ServiceProcessor) ProcessStorageS3Buckets() error {
	dataList, err := sp.snowClient.GetCmdbCiCloudObjectStorageData()
	if err != nil {
		return fmt.Errorf("failed to fetch cloud object storage for table cmdb_ci_cloud_object_storage: %w", err)
	}
	for _, data := range dataList {
		res := data.RawCI
		sysID := sp.getStringValue(res, "configuration_item.sys_id")
		if sysID == "" {
			continue
		}
		bucket := &CloudObjectCI{
			SysID:             sysID,
			Name:              sp.getStringValue(res, "configuration_item.name"),
			SysClass:          sp.getStringValue(res, "configuration_item.sys_class_name"),
			AccountId:         sp.getStringValue(res, "value"),
			AppServiceNumbers: data.GetAppServiceNumbers(),
		}
		sp.storageBuckets[sysID] = bucket
	}
	return nil
}

// ProcessLbServices fetches and transforms Loadbalancer Service data from ServiceNow.
func (sp *ServiceProcessor) ProcessLbServices() error {
	dataList, err := sp.snowClient.GetLbServiceData()
	if err != nil {
		return fmt.Errorf("error loading lb services: %w", err)
	}

	for _, data := range dataList {
		sysID := data.GetSysID()
		lbServiceCI := &LbServiceCI{
			Name:                 data.GetName(),
			SysID:                sysID,
			SysClass:             data.GetSysClassName(),
			LifeCycleStage:       data.GetLifeCycleStage(),
			LifeCycleStageStatus: data.GetLifeCycleStageStatus(),
			LastDiscovered:       data.GetLastDiscovered(),
			AppServiceNumbers:    data.GetAppServiceNumbers(),
		}
		sp.lbServices[sysID] = lbServiceCI
	}
	return nil
}

// ProcessLbServices fetches and transforms Loadbalancer Service data from ServiceNow.
func (sp *ServiceProcessor) ProcessPackageRepositories() error {
	dataList, err := sp.snowClient.GetPackageRepositoryData()
	if err != nil {
		return fmt.Errorf("error loading package repositories: %w", err)
	}

	for _, data := range dataList {
		sysID := data.GetSysID()
		packageRepositoryCI := &PackageRepositoryCI{
			Name:                 data.GetName(),
			SysID:                sysID,
			SysClass:             data.GetSysClassName(),
			LifeCycleStage:       data.GetLifeCycleStage(),
			LifeCycleStageStatus: data.GetLifeCycleStageStatus(),
			LastDiscovered:       data.GetLastDiscovered(),
			AppServiceNumbers:    data.GetAppServiceNumbers(),
		}
		sp.packageRepositories[sysID] = packageRepositoryCI
	}
	return nil
}

func (sp *ServiceProcessor) ProcessDatabaseInstances() error {
	dbToServers, err := sp.snowClient.GetDbInstanceToServerMapping()
	if err != nil {
		return fmt.Errorf("error loading db instance mapping: %w", err)
	}

	fetchFuncs := []func() ([]snow.ConfigurationItemWithAppServices, error){
		sp.snowClient.GetCmdbCiDbOraInstance,
		sp.snowClient.GetCmdbCiDbMySQLInstance,
		sp.snowClient.GetCmdbCiDbPostgreSQLInstance,
		sp.snowClient.GetCmdbCiDbMongoDbInstance,
		sp.snowClient.GetCmdbCiDbMSSQLInstance,
	}

	for _, fetch := range fetchFuncs {
		dataList, err := fetch()
		if err != nil {
			return err
		}

		for _, data := range dataList {
			sysID := data.GetSysID()
			if sysID == "" {
				continue
			}

			dbInstance := sp.createDatabaseCI(data)

			if servers, ok := dbToServers[sysID]; ok {
				for srvID := range servers {
					dbInstance.ServerSysID = append(dbInstance.ServerSysID, srvID)
				}
				sort.Strings(dbInstance.ServerSysID)
			}

			sp.dbInstances[sysID] = dbInstance
		}
	}
	return nil
}

// ProcessDatabasePdbInstances fetches and transforms Oracle PDB data from ServiceNow.
func (sp *ServiceProcessor) ProcessDatabasePdbInstances() error {
	pdbToInstance, pdbToServer, err := sp.snowClient.GetOraclePdbToServerMapping()
	if err != nil {
		return fmt.Errorf("error loading oracle pdb mapping: %w", err)
	}

	dataList, err := sp.snowClient.GetCmdbCiDbOraPdbInstance()
	if err != nil {
		return err
	}

	for _, data := range dataList {
		sysID := data.GetSysID()
		if sysID == "" {
			continue
		}

		dbInstance := sp.createDatabaseCI(data)

		if instances, ok := pdbToInstance[sysID]; ok {
			for instID := range instances {
				dbInstance.DBInstanceSysID = append(dbInstance.DBInstanceSysID, instID)
			}
			sort.Strings(dbInstance.DBInstanceSysID)
		}

		if servers, ok := pdbToServer[sysID]; ok {
			for srvID := range servers {
				dbInstance.ServerSysID = append(dbInstance.ServerSysID, srvID)
			}
			sort.Strings(dbInstance.ServerSysID)
		}

		sp.dbPdbInstances[sysID] = dbInstance
	}
	return nil
}

func (sp *ServiceProcessor) createDatabaseCI(data snow.ConfigurationItemWithAppServices) *DatabaseCI {
	res := data.RawCI
	dbInstance := &DatabaseCI{
		Name:                  data.GetName(),
		SysID:                 data.GetSysID(),
		SysClass:              data.GetSysClassName(),
		LastDiscovered:        data.GetLastDiscovered(),
		LifeCycleStage:        data.GetLifeCycleStage(),
		LifeCycleStageStatus:  data.GetLifeCycleStageStatus(),
		InstallDirectory:      sp.getStringValue(res, "install_directory"),
		RunningProcessCommand: sp.getStringValue(res, "running_process_command"),
		TcpPort:               sp.getStringValue(res, "tcp_port"),
		Version:               sp.getStringValue(res, "version"),
		Sid:                   sp.getStringValue(res, "sid"),
		ConfigFile:            sp.getStringValue(res, "config_file"),
		InstanceName:          sp.getStringValue(res, "instance_name"),
		AppServiceNumbers:     data.GetAppServiceNumbers(),
	}

	if dbInstance.PFile != "" {
		sp.parseOraclePFile(dbInstance)
	}
	return dbInstance
}

// parseOraclePFile extracts protocol, host and port from an Oracle pfile/connection descriptor string.
func (sp *ServiceProcessor) parseOraclePFile(db *DatabaseCI) {
	// Common Oracle descriptor patterns: (PROTOCOL=tcp), (HOST=myhost), (PORT=1521)
	protocolRegex := regexp.MustCompile(`(?i)PROTOCOL\s*=\s*([^)\s]+)`)
	hostRegex := regexp.MustCompile(`(?i)HOST\s*=\s*([^)\s]+)`)
	portRegex := regexp.MustCompile(`(?i)PORT\s*=\s*([^)\s]+)`)

	if match := protocolRegex.FindStringSubmatch(db.PFile); len(match) > 1 {
		db.PFileProtocol = strings.ToLower(match[1])
	}
	if match := hostRegex.FindStringSubmatch(db.PFile); len(match) > 1 {
		db.PFileHost = match[1]
	}
	if match := portRegex.FindStringSubmatch(db.PFile); len(match) > 1 {
		db.PFilePort = match[1]
	}
}

func (sp *ServiceProcessor) getStringValue(m map[string]any, key string) string {
	if val, ok := m[key].(string); ok {
		return val
	}
	return ""
}

func (sp *ServiceProcessor) getNestedValue(m map[string]any, key string) string {
	if val, ok := m[key].(string); ok {
		return val
	}
	if nested, ok := m[key].(map[string]any); ok {
		if v, exists := nested["value"].(string); exists {
			return v
		}
	}
	return ""
}

// mapToSlice converts a map of pointers to a slice of values.
func mapToSlice[T any](m map[string]*T) []T {
	s := make([]T, 0, len(m))
	for _, v := range m {
		if v != nil {
			s = append(s, *v)
		}
	}
	return s
}

// sortByName orders the given slice by name and falls back to the sys_id when two
// names are equal. Both keys must be deterministic to keep the exported JSON
// stable, so that a diff between two exports only shows real data changes.
func sortByName[T any](items []T, name, sysID func(T) string) {
	sort.SliceStable(items, func(i, j int) bool {
		ni, nj := name(items[i]), name(items[j])
		if ni != nj {
			return ni < nj
		}
		return sysID(items[i]) < sysID(items[j])
	})
}

// sortStrings sorts reference lists such as members or app service numbers in
// place. Those lists are sets, so a fixed order is safe and makes the JSON
// diffable.
func sortStrings(items []string) {
	sort.Strings(items)
}

// sortSnowData brings every collection of the export document into a
// deterministic order: users are sorted by user_id, all other entities by name.
// Nested collections and reference slices are sorted as well.
func sortSnowData(data *SnowData) {
	// Users are identified by their login name (user_id), not by their display name.
	sortByName(data.Users, func(u User) string { return u.UserID }, func(u User) string { return u.SysID })

	sortByName(data.Groups, func(g Group) string { return g.Name }, func(g Group) string { return g.SysID })
	sortByName(data.CmdbCIs, func(ci ServerCI) string { return ci.Name }, func(ci ServerCI) string { return ci.SysID })
	sortByName(data.StorageServerCIs, func(ci ServerCI) string { return ci.Name }, func(ci ServerCI) string { return ci.SysID })
	sortByName(data.AppServices, func(a AppService) string { return a.Name }, func(a AppService) string { return a.SysID })
	sortByName(data.KubernetesClusterCIs, func(c KubernetesClusterCI) string { return c.Name }, func(c KubernetesClusterCI) string { return c.SysID })
	sortByName(data.StorageVolumeCIs, func(s StorageCI) string { return s.Name }, func(s StorageCI) string { return s.SysID })
	sortByName(data.StorageQTreeCIs, func(s StorageCI) string { return s.Name }, func(s StorageCI) string { return s.SysID })
	sortByName(data.StorageAccountCIs, func(s CloudObjectCI) string { return s.Name }, func(s CloudObjectCI) string { return s.SysID })
	sortByName(data.StorageBucketCIs, func(s CloudObjectCI) string { return s.Name }, func(s CloudObjectCI) string { return s.SysID })
	sortByName(data.LbServiceCI, func(l LbServiceCI) string { return l.Name }, func(l LbServiceCI) string { return l.SysID })
	sortByName(data.PackageRepositoryCIs, func(p PackageRepositoryCI) string { return p.Name }, func(p PackageRepositoryCI) string { return p.SysID })
	sortByName(data.DatabaseInstanceCIs, func(d DatabaseCI) string { return d.Name }, func(d DatabaseCI) string { return d.SysID })
	sortByName(data.DatabasePdbInstanceCIs, func(d DatabaseCI) string { return d.Name }, func(d DatabaseCI) string { return d.SysID })

	// Nested collections: namespaces are sorted inside their cluster.
	for i := range data.KubernetesClusterCIs {
		sortByName(
			data.KubernetesClusterCIs[i].KubernetesNamespaceCIs,
			func(n KubernetesNamespaceCI) string { return n.Name },
			func(n KubernetesNamespaceCI) string { return n.SysID },
		)
	}

	// Reference lists are sets without an order of their own.
	for i := range data.Groups {
		sortStrings(data.Groups[i].Members)
	}
	for i := range data.AppServices {
		sortStrings(data.AppServices[i].BusinessServiceNumbers)
		sortStrings(data.AppServices[i].ServerCIs)
		sortStrings(data.AppServices[i].KubernetesNamespaceCIs)
		sortStrings(data.AppServices[i].CloudObjectStorageCI)
		sortStrings(data.AppServices[i].StorageVolumeCIs)
		sortStrings(data.AppServices[i].LbServiceCIs)
	}
	for i := range data.CmdbCIs {
		sortStrings(data.CmdbCIs[i].AppServiceNumbers)
	}
	for i := range data.StorageServerCIs {
		sortStrings(data.StorageServerCIs[i].AppServiceNumbers)
	}
	for i := range data.KubernetesClusterCIs {
		for j := range data.KubernetesClusterCIs[i].KubernetesNamespaceCIs {
			sortStrings(data.KubernetesClusterCIs[i].KubernetesNamespaceCIs[j].AppServiceNumbers)
		}
	}
	for i := range data.StorageVolumeCIs {
		sortStrings(data.StorageVolumeCIs[i].AppServiceNumbers)
	}
	for i := range data.StorageQTreeCIs {
		sortStrings(data.StorageQTreeCIs[i].AppServiceNumbers)
	}
	for i := range data.StorageAccountCIs {
		sortStrings(data.StorageAccountCIs[i].AppServiceNumbers)
	}
	for i := range data.StorageBucketCIs {
		sortStrings(data.StorageBucketCIs[i].AppServiceNumbers)
	}
	for i := range data.LbServiceCI {
		sortStrings(data.LbServiceCI[i].AppServiceNumbers)
	}
	for i := range data.PackageRepositoryCIs {
		sortStrings(data.PackageRepositoryCIs[i].AppServiceNumbers)
	}
	for i := range data.DatabaseInstanceCIs {
		sortStrings(data.DatabaseInstanceCIs[i].AppServiceNumbers)
		sortStrings(data.DatabaseInstanceCIs[i].ServerSysID)
	}
	for i := range data.DatabasePdbInstanceCIs {
		sortStrings(data.DatabasePdbInstanceCIs[i].AppServiceNumbers)
		sortStrings(data.DatabasePdbInstanceCIs[i].DBInstanceSysID)
		sortStrings(data.DatabasePdbInstanceCIs[i].ServerSysID)
	}
}
