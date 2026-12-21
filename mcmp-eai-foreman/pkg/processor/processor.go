package processor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	foreman2 "github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/foreman"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/utils"
)

// PatchnightInfo represents information about patchnight scheduling for a host.
// It contains the group assignment and start time for maintenance windows.
type PatchnightInfo struct {
	Group     string // Patchnight group identifier (e.g., "p4", "p1")
	StartTime string // Formatted start time in HH:MM format (e.g., "02:00")
}

const (
	// requestTimeout bounds a single Foreman API request (listing and details).
	requestTimeout = 60 * time.Second
	// maxRetries is the number of retries for transient Foreman API errors.
	maxRetries = 5
	// retryDelay is the base delay between retries (exponential backoff).
	retryDelay = 3 * time.Second
	// hostRequestTimeout bounds the detail request for a single host. It is higher
	// than requestTimeout because a detail response is considerably larger.
	hostRequestTimeout = 2 * time.Minute
)

var (
	// ErrUsernameRequired is reported for an enabled instance without a user.
	ErrUsernameRequired = errors.New("Foreman username is required")
	// ErrPasswordRequired is reported for an enabled instance without a password.
	ErrPasswordRequired = errors.New("Foreman password is required")
	// ErrApiEndpointRequired is reported for an enabled instance without an endpoint.
	ErrApiEndpointRequired = errors.New("Foreman API endpoint is required")
	// ErrNoActiveInstance is the last line of defence against an export without a
	// single source. The runner normally filters earlier via foremanSources.IsEnabled.
	ErrNoActiveInstance = errors.New("no active Foreman instance configured")

	// patchnightPattern matches host collections named "Patchnight_<group>_<HHMM>".
	patchnightPattern = regexp.MustCompile(`^Patchnight_([^_]+)_(\d{4})$`)
	// mountpointPattern matches facts of the form "mountpoints::<path>::<field>".
	mountpointPattern = regexp.MustCompile(`^mountpoints::([^:]+)::(.+)$`)
	// partitionsPattern matches facts of the form "partitions::<path>::<field>".
	partitionsPattern = regexp.MustCompile(`^partitions::([^:]+)::(.+)$`)
	// logicalVolumesPattern matches facts of the form "logical_volumes::<name>::<field>".
	logicalVolumesPattern = regexp.MustCompile(`^logical_volumes::([^:]+)::(.+)$`)

	// virtWhoHostPrefix identifies hosts created by virt-who (case-insensitive).
	// Those are hypervisor artifacts and not managed servers.
	virtWhoHostPrefix = "virt-who-"

	// twoCharEnvSuffixes lists the valid two character environment suffixes of the
	// naming schema. They occupy two positions where the other environments use one.
	twoCharEnvSuffixes = []string{"tl", "px", "kx"}
)

// Config describes one Foreman instance. Every field carries an explicit mapstructure
// tag so that a rename in Go cannot silently break existing TOML files.
type Config struct {
	Enabled         bool   `mapstructure:"Enabled"`
	Username        string `mapstructure:"Username"`
	Password        string `mapstructure:"Password"`
	ApiEndpoint     string `mapstructure:"ApiEndpoint"`
	ParallelQueries int    `mapstructure:"ParallelQueries"`

	// InsecureSkipVerify disables TLS certificate verification for this instance.
	// The zero value keeps verification enabled, so neither a missing nor a
	// misspelled key can downgrade the connection.
	InsecureSkipVerify bool `mapstructure:"InsecureSkipVerify"`
}

// IsEnabled and Validate use value receivers so Config itself satisfies the runner's
// source config contract on a plain []Config. Pointer receiver methods would not be
// reachable through the generic filtering helpers.
func (c Config) IsEnabled() bool { return c.Enabled }

func (c Config) Validate() error {
	if !c.Enabled {
		return nil
	}
	if strings.TrimSpace(c.Username) == "" {
		return ErrUsernameRequired
	}
	if strings.TrimSpace(c.Password) == "" {
		return ErrPasswordRequired
	}
	if strings.TrimSpace(c.ApiEndpoint) == "" {
		return ErrApiEndpointRequired
	}
	return nil
}

// instance bundles one configured Foreman instance with its client and the settings
// derived from its configuration. The Config itself is not retained: endpoint and worker
// count are copied into the client and into the fields below at construction time.
type instance struct {
	client  *foreman2.Client
	name    string // host name of ApiEndpoint, written to Host.Source
	workers int    // concurrent detail requests for this instance
}

// Processor aggregates the inventory of every enabled Foreman instance into the single
// export document the MCMP import endpoint expects.
type Processor struct {
	instances []instance
	logger    logging.Logger
}

// NewProcessor creates one client per enabled instance. Disabled blocks are skipped
// here as well, because the aggregate source config hands over the complete list.
func NewProcessor(configs []Config, logger logging.Logger) (*Processor, error) {
	if logger == nil {
		logger = logging.NewNoOpLogger()
	}

	instances := make([]instance, 0, len(configs))
	for i := range configs {
		cfg := configs[i]
		if !cfg.IsEnabled() {
			logger.Debug("Skipping disabled Foreman instance",
				logging.KeyIndex, i, logging.KeyEndpoint, cfg.ApiEndpoint)
			continue
		}

		// A trailing slash would produce "//hosts" in the request URL.
		cfg.ApiEndpoint = strings.TrimRight(strings.TrimSpace(cfg.ApiEndpoint), "/")

		// The instance name attributes a host to its origin inside the aggregated
		// document. It falls back to the full endpoint if the URL is not parsable.
		name := cfg.ApiEndpoint
		if u, err := url.Parse(cfg.ApiEndpoint); err == nil && u.Hostname() != "" {
			name = u.Hostname()
		}

		client, err := foreman2.NewClient(foreman2.ClientConfig{
			Username:           cfg.Username,
			Password:           cfg.Password,
			ApiEndpoint:        cfg.ApiEndpoint,
			InsecureSkipVerify: cfg.InsecureSkipVerify,
			RequestTimeout:     requestTimeout,
			MaxRetries:         maxRetries,
			RetryDelay:         retryDelay,
		}, logger)
		if err != nil {
			return nil, fmt.Errorf("failed to create Foreman client for %s: %w", cfg.ApiEndpoint, err)
		}

		instances = append(instances, instance{
			client:  client,
			name:    name,
			workers: utils.ClampConcurrency(cfg.ParallelQueries, foreman2.DefaultParallelQueries, foreman2.MaxParallelQueries),
		})
	}

	if len(instances) == 0 {
		return nil, ErrNoActiveInstance
	}

	return &Processor{instances: instances, logger: logger}, nil
}

// Fetch loads the inventory of every instance and returns the aggregated export
// document. It is the fetcher handed to runner.NewJSONSource, so the shared runner
// writes one file and delivers it to each configured MCMP backend.
//
// Two failure classes are handled differently on purpose:
//
//   - A failed inventory listing aborts the run. Continuing would deliver a document
//     that silently lacks a whole Foreman instance, and downstream nobody could tell
//     that apart from "this instance currently has no hosts".
//   - A failed detail request only degrades the affected host: it is exported with the
//     data from the listing and a warning is logged. Aborting the complete run because
//     a single host is unreachable would be disproportionate.
func (sp *Processor) Fetch(ctx context.Context) (*ForemanData, error) {
	sp.logger.Info("Starting Foreman inventory discovery", "instances", len(sp.instances))

	// The listing of all instances is collected first, because the total host count is
	// needed to size the result channels and to log a meaningful summary.
	perInstance := make([][]foreman2.Host, len(sp.instances))
	total := 0
	for i := range sp.instances {
		inst := &sp.instances[i]

		allHosts, err := inst.client.GetAllHostsWithContext(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to retrieve hosts from %s: %w", inst.name, err)
		}

		hosts := filterVirtWhoHosts(allHosts)
		sp.logger.Debug("Retrieved hosts",
			logging.KeyEndpoint, inst.name,
			"total", len(allHosts),
			"virt_who_filtered", len(allHosts)-len(hosts))

		perInstance[i] = hosts
		total += len(hosts)
	}

	export := &ForemanData{Hosts: make([]Host, 0, total)}
	if total == 0 {
		sp.logger.Info("No hosts found in any Foreman instance")
		return export, nil
	}

	sp.logger.Debug("Starting host workers", "total_hosts", total)

	processedHosts, failed := sp.processInstances(ctx, perInstance, total)
	export.Hosts = processedHosts

	// The workers deliver in completion order and the fact extraction iterates over
	// maps. Sorting here makes the exported JSON reproducible for an unchanged
	// inventory, so a diff only shows real changes.
	sortExportData(export)

	if failed > 0 {
		sp.logger.Warn("Some hosts could only be exported with inventory data",
			"failed", failed, "hosts", len(processedHosts))
	}

	sp.logger.Info("Foreman inventory discovery completed",
		"instances", len(sp.instances), "hosts", len(processedHosts))
	return export, nil
}

// processInstances runs one worker pool per instance. A single shared pool would
// distribute the hosts of all instances over one ParallelQueries budget and thereby
// put the load of every instance onto the same number of connections, which is exactly
// what the per-instance setting is meant to avoid.
//
// It returns the aggregated hosts and the number of hosts whose detail request failed
// (those hosts are still part of the result, using the data from the listing).
func (sp *Processor) processInstances(ctx context.Context, perInstance [][]foreman2.Host, total int) ([]Host, int) {
	resultChan := make(chan Host, total)
	failedChan := make(chan struct{}, total)

	var waitGroup sync.WaitGroup
	for i := range sp.instances {
		hosts := perInstance[i]
		if len(hosts) == 0 {
			continue
		}

		inst := &sp.instances[i]

		// The channel is buffered and filled up front, so the producer never blocks and
		// no extra goroutine is required.
		hostChan := make(chan foreman2.Host, len(hosts))
		for _, host := range hosts {
			hostChan <- host
		}
		close(hostChan)

		sp.logger.Debug("Starting host workers for instance",
			logging.KeyEndpoint, inst.name, "workers", inst.workers, "hosts", len(hosts))

		for w := 0; w < inst.workers; w++ {
			waitGroup.Add(1)
			go func(inst *instance, hChan <-chan foreman2.Host) {
				defer waitGroup.Done()
				for host := range hChan {
					if ctx.Err() != nil {
						// A cancellation is not a host failure; counting it would
						// produce a misleading warning in the summary of a run that is
						// being aborted anyway.
						return
					}
					mcmpHost, ok := sp.processHost(ctx, inst, host)
					if !ok {
						failedChan <- struct{}{}
					}
					resultChan <- mcmpHost
				}
			}(inst, hostChan)
		}
	}

	go func() {
		waitGroup.Wait()
		close(resultChan)
		close(failedChan)
	}()

	// The result order depends on the completion order of the workers, so it is not
	// stable. Fetch sorts the aggregated document afterwards (sortExportData), which
	// keeps this hot path free of an extra sort.
	results := make([]Host, 0, total)
	for mcmpHost := range resultChan {
		results = append(results, mcmpHost)
	}

	failed := 0
	for range failedChan {
		failed++
	}
	return results, failed
}

// processHost fetches the detailed record of a single host and transforms it.
// ok is false when the detail request failed and the fallback data was used.
func (sp *Processor) processHost(ctx context.Context, inst *instance, host foreman2.Host) (mcmpHost Host, ok bool) {
	// Each request gets its own deadline so one hanging host cannot consume the budget
	// of the whole run.
	requestCtx, cancel := context.WithTimeout(ctx, hostRequestTimeout)
	defer cancel()

	detailedHost, err := inst.client.GetHostWithContext(requestCtx, strconv.Itoa(host.ID))
	if err != nil {
		sp.logger.Warn("Failed to load host details, using inventory data",
			logging.KeyEndpoint, inst.name,
			logging.KeyHostname, host.Name,
			logging.KeyError, err)
		detailedHost = &host
		return sp.transformForemanHostToMCMP(detailedHost, inst.name), false
	}
	return sp.transformForemanHostToMCMP(detailedHost, inst.name), true
}

// debugPrintf writes a debug line. Whether it is emitted is decided by the level of the
// injected logger; the previous local debug flag is gone.
func (sp *Processor) debugPrintf(format string, args ...interface{}) {
	sp.logger.DebugPrintf(format, args...)
}

// transformForemanHostToMCMP transforms a Foreman host into the standardized MCMP host
// structure. It covers four blocks:
//
//  1. Basic field mapping: identifiers, operating system, timestamps, hardware and
//     network configuration.
//  2. Interface transformation: every Foreman interface is copied with all of its
//     network properties (IP, IPv6, MAC, FQDN, MTU, subnet).
//  3. Facts extraction: FQDN and serial number, patchnight status, Tetration agent,
//     database versions and SIDs, mountpoints, partitions and logical volumes.
//  4. Enrichment: database and operating system type, patchnight schedule, repositories
//     and the list of managed services.
//
// The method is null-safe: a nil host yields an empty Host, and missing or wrongly
// typed facts simply stay unset instead of aborting the run.
//
// source identifies the Foreman instance the host was read from. The MCMP backend
// receives all instances in one document and needs this value to attribute a host to
// its origin.
func (sp *Processor) transformForemanHostToMCMP(foremanHost *foreman2.Host, source string) Host {
	if foremanHost == nil {
		return Host{}
	}

	// Transform interfaces if they exist.
	var interfaces []Interface
	if foremanHost.Interfaces != nil {
		for _, networkInterface := range foremanHost.Interfaces {
			mcmpInterface := Interface{
				CreatedAt:  networkInterface.CreatedAt,
				DomainName: networkInterface.DomainName,
				Execution:  networkInterface.Execution,
				FQDN:       networkInterface.FQDN,
				ID:         networkInterface.ID,
				Identifier: networkInterface.Identifier,
				IP:         networkInterface.IP,
				IP6:        networkInterface.IP6,
				Mac:        networkInterface.Mac,
				MTU:        networkInterface.MTU,
				Managed:    networkInterface.Managed,
				Name:       networkInterface.Name,
				Primary:    networkInterface.Primary,
				Provision:  networkInterface.Provision,
				SubnetName: networkInterface.SubnetName,
				Type:       networkInterface.Type,
				UpdatedAt:  networkInterface.UpdatedAt,
				Virtual:    networkInterface.Virtual,
			}
			interfaces = append(interfaces, mcmpInterface)
		}
	}

	// Create the comprehensive MCMP host structure with all mapped data.
	var hostNamePtr *string
	if source != "" {
		hostNamePtr = &source
	}

	mcmpHost := Host{
		ID:                        foremanHost.ID,
		Name:                      foremanHost.Name,
		Hostname:                  sp.extractStringValueFromFacts(foremanHost.Facts, "network::hostname"),
		DisplayName:               &foremanHost.DisplayName,
		IP:                        foremanHost.IP,
		Mac:                       &foremanHost.Mac,
		ArchitectureName:          &foremanHost.ArchitectureName,
		OperatingsystemName:       &foremanHost.OperatingSystemName,
		OperatingsystemFamily:     &foremanHost.OperatingSystemFamily,
		OperatingsystemMajor:      &foremanHost.OperatingSystemMajor,
		SubnetName:                &foremanHost.SubnetName,
		CreatedAt:                 &foremanHost.CreatedAt,
		InitiatedAt:               foremanHost.InitiatedAt,
		InstalledAt:               foremanHost.InstalledAt,
		UUID:                      &foremanHost.UUID,
		DMIProductSerialNumber:    sp.extractStringValueFromFacts(foremanHost.Facts, "dmi::product::serial_number"),
		DMIProductUUID:            sp.extractStringValueFromFacts(foremanHost.Facts, "dmi::product::uuid"),
		ComputeResourceName:       &foremanHost.ComputeResourceName,
		Interfaces:                interfaces,
		LhmPnExitcode:             sp.extractStringValueFromFacts(foremanHost.Facts, "lhm_pn_exitcode"),
		LhmPnExitstring:           sp.extractStringValueFromFacts(foremanHost.Facts, "lhm_pn_exitstring"),
		TetrationAgentIsInstalled: sp.extractBooleanValueFromFacts(foremanHost.Facts, "tetration_agent_is_installed"),
		ServerInfosOwnerMail:      sp.extractStringValueFromFacts(foremanHost.Facts, "server_infos_owner_mail"),
		ServerInfosTicketnr:       sp.extractStringValueFromFacts(foremanHost.Facts, "server_infos_ticketnr"),
		Source:                    hostNamePtr,
	}

	// Apply advanced processing for database and OS type determination. The facts take
	// precedence over the hostname schema inside determineDatabaseAndOSType.
	sp.determineDatabaseAndOSType(&mcmpHost,
		sp.extractBooleanValueFromFacts(foremanHost.Facts, "lhm_managed_postgresql"),
		sp.extractBooleanValueFromFacts(foremanHost.Facts, "lhm_managed_mariadb"),
		sp.extractBooleanValueFromFacts(foremanHost.Facts, "lhm_managed_mysql"),
		sp.extractBooleanValueFromFacts(foremanHost.Facts, "lhm_managed_mongodb"),
		sp.extractBooleanValueFromFacts(foremanHost.Facts, "lhm_managed_oracledb"),
	)

	// Process patchnight scheduling information.
	sp.processPatchnightInformation(&mcmpHost, foremanHost)

	// Extract database version information based on the detected database types. This
	// must run after the type determination, otherwise the flags would still be false.
	if mcmpHost.MysqlDB {
		mcmpHost.MysqlDBVersion = sp.extractStringValueFromFacts(foremanHost.Facts, "mysql_version")
	}
	if mcmpHost.MariaDB {
		mcmpHost.MariaDBVersion = sp.extractStringValueFromFacts(foremanHost.Facts, "mysql_version")
	}
	if mcmpHost.OracleDB {
		mcmpHost.OracleDBVersion = sp.extractStringValueFromFacts(foremanHost.Facts, "lhm_ora::DB_VERSION")
		mcmpHost.OracleSID = sp.extractStringValueFromFacts(foremanHost.Facts, "lhm_ora::ORACLE_SID")
		mcmpHost.OracleSIDs = sp.extractStringArrayValueFromFacts(foremanHost.Facts, "lhm_ora_sid_list", ",")
	}

	// Extract filesystem information.
	mcmpHost.Mountpoints = sp.extractMountpointsFromFacts(foremanHost.Facts)
	mcmpHost.Partitions = sp.extractPartitionsFromFacts(foremanHost.Facts)
	mcmpHost.LogicalVolumes = sp.extractLogicalVolumesFromFacts(foremanHost.Facts)

	// Extract repository information.
	mcmpHost.Repositories = sp.extractRepositoriesFromFacts(foremanHost.Facts)

	// Extract all lhm_managed_ facts that are true.
	mcmpHost.LhmManaged = sp.extractLhmManagedFromFacts(foremanHost.Facts)

	return mcmpHost
}

// determineDatabaseAndOSType analyzes the hostname and several Foreman facts to
// determine the database type and operating system of a host.
//
// Stage 1 - hostname schema: .*[da|dm|db|dp|dy|ds|wi][c|d|k|p|s|tl][0-9][0-9][0-9]
//   - da = MariaDB, dm = MongoDB, db = Oracle, dp = PostgreSQL, dy = MySQL
//   - ds = MSSQL (always Windows), wi = Windows without a specific database
//   - la/lm/lp/ly are treated as the respective Linux variants
//
// Stage 2 - operating system: wi* and ds* are Windows, everything else is Linux.
// The Suse family additionally marks the host as an Adabas database.
//
// Stage 3 - facts override: the lhm_managed_* facts set the matching database flag
// regardless of the hostname. Hosts whose name does not follow the schema default to
// Linux, which is the common case in this environment.
func (sp *Processor) determineDatabaseAndOSType(host *Host, factLhmManagedPostgresql bool, factLhmManagedMariaDB bool, factLhmManagedMySQLDB bool, factLhmManagedMongoDB bool, factLhmManagedOracleDB bool) {
	if host == nil || host.Name == "" {
		return
	}

	// Extract the hostname from Name (everything before the first dot).
	hostname := host.Name
	if dotIndex := strings.Index(host.Name, "."); dotIndex != -1 {
		hostname = host.Name[:dotIndex]
	}

	sp.debugPrintf("Analyzing hostname: %s", hostname)

	if host.OperatingsystemFamily != nil && strings.EqualFold(*host.OperatingsystemFamily, "Suse") {
		host.AdabasDB = true
		sp.debugPrintf("Operatingsystem Family == *Suse* -> Set AdabasDB=true for host %s", hostname)
	}
	if factLhmManagedPostgresql {
		host.PostgresDB = true
		sp.debugPrintf("Fact lhm_managed_postgresql == true -> Set PostgresDB=true for host %s", hostname)
	}
	if factLhmManagedMariaDB {
		host.MariaDB = true
		sp.debugPrintf("Fact lhm_managed_mariadb == true -> Set MariaDB=true for host %s", hostname)
	}
	if factLhmManagedMySQLDB {
		host.MysqlDB = true
		sp.debugPrintf("Fact lhm_managed_mysql == true -> Set MysqlDB=true for host %s", hostname)
	}
	if factLhmManagedMongoDB {
		host.MongoDB = true
		sp.debugPrintf("Fact lhm_managed_mongodb == true -> Set MongoDB=true for host %s", hostname)
	}
	if factLhmManagedOracleDB {
		host.OracleDB = true
		sp.debugPrintf("Fact lhm_managed_oracledb == true -> Set OracleDB=true for host %s", hostname)
	}

	// Search for the naming schema from the end of the hostname.
	if !sp.matchesNamingSchema(hostname) {
		sp.debugPrintf("Hostname %s does not match naming schema", hostname)
		// Default: Linux for unknown schemas.
		host.Linux = true
		return
	}

	// Extract the schema components.
	dbPrefix, envSuffix := sp.extractSchemaComponents(hostname)

	if dbPrefix == "" {
		sp.debugPrintf("No valid database prefix found for hostname %s", hostname)
		// Default: Linux for unknown schemas.
		host.Linux = true
		return
	}

	sp.debugPrintf("Detected schema for host %s: db_prefix=%s, env=%s", hostname, dbPrefix, envSuffix)

	// Set the operating system based on the prefix.
	switch dbPrefix {
	case "wi":
		// Windows Server without a specific database type.
		host.Windows = true
		sp.debugPrintf("Set Windows=true for host %s", hostname)
	case "ds":
		// MSSQL Server is always Windows.
		host.Windows = true
		host.MssqlDB = true
		sp.debugPrintf("Set Windows=true and MssqlDB=true for host %s", hostname)
	default:
		// All other prefixes are Linux servers.
		host.Linux = true
		sp.debugPrintf("Set Linux=true for host %s", hostname)

		switch dbPrefix {
		case "da", "la":
			host.MariaDB = true
			sp.debugPrintf("Set MariaDB=true for host %s", hostname)
		case "db":
			host.OracleDB = true
			sp.debugPrintf("Set OracleDB=true for host %s", hostname)
		case "dm", "lm":
			host.MongoDB = true
			sp.debugPrintf("Set MongoDB=true for host %s", hostname)
		case "dp", "lp":
			host.PostgresDB = true
			sp.debugPrintf("Set PostgresDB=true for host %s", hostname)
		case "dy", "ly":
			host.MysqlDB = true
			sp.debugPrintf("Set MysqlDB=true for host %s", hostname)
		default:
			sp.debugPrintf("Unknown database prefix '%s' for host %s", dbPrefix, hostname)
		}
	}
}

// matchesNamingSchema checks the end of the hostname against the naming schema
// .*[da|dm|db|dp|dy|ds|wi][c|d|k|p|s|tl|px|kx][0-9][0-9][0-9].
func (sp *Processor) matchesNamingSchema(hostname string) bool {
	if len(hostname) < 6 { // Minimum length of the schema.
		return false
	}

	// The last three characters must be digits.
	suffix := hostname[len(hostname)-3:]
	for _, char := range suffix {
		if char < '0' || char > '9' {
			return false
		}
	}

	// For the two character environments ("tl", "px", "kx").
	if len(hostname) >= 7 {
		envSuffix := hostname[len(hostname)-5 : len(hostname)-3]
		if isTwoCharEnvSuffix(envSuffix) {
			return sp.isValidPrefix(hostname[len(hostname)-7 : len(hostname)-5])
		}
	}

	// For the single character environment suffixes.
	envChar := string(hostname[len(hostname)-4])
	validEnvSuffixes := []string{"c", "d", "k", "p", "s", "t"}
	if slices.Contains(validEnvSuffixes, envChar) {
		return sp.isValidPrefix(hostname[len(hostname)-6 : len(hostname)-4])
	}

	return false
}

func (sp *Processor) extractSchemaComponents(hostname string) (string, string) {
	if len(hostname) < 6 {
		return "", ""
	}

	// Check for the two character environments ("tl", "px", "kx") first.
	if len(hostname) >= 7 {
		envSuffix := hostname[len(hostname)-5 : len(hostname)-3]
		if isTwoCharEnvSuffix(envSuffix) {
			dbPrefix := hostname[len(hostname)-7 : len(hostname)-5]
			if sp.isValidPrefix(dbPrefix) {
				return dbPrefix, envSuffix
			}
		}
	}

	// Check the single character environment suffixes.
	envChar := string(hostname[len(hostname)-4])
	validEnvSuffixes := []string{"c", "d", "k", "p", "s", "t"}
	for _, validSuffix := range validEnvSuffixes {
		if envChar == validSuffix {
			dbPrefix := hostname[len(hostname)-6 : len(hostname)-4]
			if sp.isValidPrefix(dbPrefix) {
				return dbPrefix, envChar
			}
		}
	}

	return "", ""
}

// isValidPrefix reports whether prefix is a known database or system prefix.
func (sp *Processor) isValidPrefix(prefix string) bool {
	validPrefixes := []string{"da", "dm", "db", "dp", "dy", "ds", "wi", "la", "lm", "lp", "ly"}
	return slices.Contains(validPrefixes, prefix)
}

// isTwoCharEnvSuffix reports whether suffix is a known two character environment suffix
// of the naming schema.
func isTwoCharEnvSuffix(suffix string) bool {
	return slices.Contains(twoCharEnvSuffixes, suffix)
}

// extractStringValueFromFacts returns a pointer to the string value of the given fact,
// or nil if the fact is missing, not a string or the map itself is nil.
func (sp *Processor) extractStringValueFromFacts(facts map[string]interface{}, key string) *string {
	if facts == nil {
		return nil
	}

	if value, exists := facts[key]; exists {
		if str, ok := value.(string); ok {
			return &str
		}
	}

	return nil
}

// extractStringArrayValueFromFacts splits the string value of a fact into a slice.
//
//   - A missing map, a missing key, a non-string value or an empty string yield nil.
//   - The value is split by the separator; "," is used when none is given.
//   - Every element is trimmed and empty elements are dropped.
func (sp *Processor) extractStringArrayValueFromFacts(facts map[string]interface{}, key string, separator ...string) []string {
	if facts == nil {
		return nil
	}

	value, exists := facts[key]
	if !exists {
		return nil
	}

	str, ok := value.(string)
	if !ok || str == "" {
		return nil
	}

	sep := ","
	if len(separator) > 0 && separator[0] != "" {
		sep = separator[0]
	}

	parts := strings.Split(str, sep)
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		values = append(values, trimmed)
	}

	if len(values) == 0 {
		return nil
	}

	return values
}

// extractRepositoriesFromFacts extracts the repository list from the facts. The fact is
// expected to be a JSON encoded string array; the result is sorted case-insensitively.
func (sp *Processor) extractRepositoriesFromFacts(facts map[string]interface{}) []string {
	if facts == nil {
		return nil
	}

	repoData, ok := facts["repositories"]
	if !ok || repoData == nil {
		return nil
	}

	repoStr, ok := repoData.(string)
	if !ok || repoStr == "" {
		return nil
	}

	var repositories []string
	if err := json.Unmarshal([]byte(repoStr), &repositories); err != nil {
		sp.debugPrintf("Warning: Failed to parse repositories JSON string: %v", err)
		return nil
	}

	sort.Slice(repositories, func(i, j int) bool {
		return strings.ToLower(repositories[i]) < strings.ToLower(repositories[j])
	})

	return repositories
}

// extractLhmManagedFromFacts returns all lhm_managed_ facts that are true, sorted
// alphabetically. The fact names themselves are kept, because the consuming side
// expects the original keys.
func (sp *Processor) extractLhmManagedFromFacts(facts map[string]interface{}) []string {
	if facts == nil {
		return nil
	}

	var managed []string
	for key := range facts {
		if strings.HasPrefix(strings.ToLower(key), "lhm_managed_") {
			if sp.extractBooleanValueFromFacts(facts, key) {
				managed = append(managed, key)
			}
		}
	}

	sort.Slice(managed, func(i, j int) bool {
		return strings.ToLower(managed[i]) < strings.ToLower(managed[j])
	})

	return managed
}

// extractBooleanValueFromFacts extracts a boolean fact with a tolerant conversion:
//
//   - bool is returned as-is
//   - "true", "1", "yes", "on" (case-insensitive) are true
//   - numbers are true when non-zero
//   - everything else, including a missing fact, is false
func (sp *Processor) extractBooleanValueFromFacts(facts map[string]interface{}, key string) bool {
	if facts == nil {
		return false
	}

	value, exists := facts[key]
	if !exists || value == nil {
		return false
	}

	switch v := value.(type) {
	case bool:
		return v
	case string:
		val := strings.ToLower(v)
		return val == "true" || val == "1" || val == "yes" || val == "on"
	case int:
		return v != 0
	case int64:
		return v != 0
	case float64:
		return v != 0.0
	case float32:
		return v != 0.0
	default:
		sp.debugPrintf("Unable to convert fact '%s' of type %T to boolean, defaulting to false", key, v)
		return false
	}
}

// processPatchnightInformation extracts the patchnight group and start time of a host
// from its host collections and stores them in the MCMP host.
func (sp *Processor) processPatchnightInformation(mcmpHost *Host, foremanHost *foreman2.Host) {
	patchnightInfo := sp.extractPatchnightInfoFromHostCollections(foremanHost.HostCollections)
	if patchnightInfo == nil {
		sp.debugPrintf("No patchnight info found for host %s", foremanHost.Name)
		return
	}

	mcmpHost.PatchnightGroup = &patchnightInfo.Group
	mcmpHost.PatchnightStartTime = &patchnightInfo.StartTime
	sp.debugPrintf("Set patchnight info for host %s: Group=%s, StartTime=%s",
		foremanHost.Name, patchnightInfo.Group, patchnightInfo.StartTime)
}

// extractPatchnightInfoFromHostCollections searches the host collections for a name of
// the form "Patchnight_<group>_<HHMM>" and returns the parsed information, or nil when
// no matching collection exists.
//
// It deliberately returns no error: a collection that does not match (or carries an
// invalid time) is skipped, not reported - a host simply has no patchnight in that case.
func (sp *Processor) extractPatchnightInfoFromHostCollections(hostCollections []foreman2.HostCollection) *PatchnightInfo {
	if len(hostCollections) == 0 {
		sp.debugPrintf("No host collections found")
		return nil
	}

	for _, collection := range hostCollections {
		sp.debugPrintf("Analyzing host collection: %s", collection.Name)

		matches := patchnightPattern.FindStringSubmatch(collection.Name)
		if len(matches) != 3 {
			continue
		}

		group := matches[1]
		timeStr := matches[2]

		// Convert "0200" into "02:00".
		formattedTime, err := sp.formatPatchnightTime(timeStr)
		if err != nil {
			sp.debugPrintf("Failed to format time %s: %v", timeStr, err)
			continue
		}

		patchnightInfo := &PatchnightInfo{
			Group:     group,
			StartTime: formattedTime,
		}

		sp.debugPrintf("Found Patchnight info - Group: %s, StartTime: %s",
			patchnightInfo.Group, patchnightInfo.StartTime)

		return patchnightInfo
	}

	sp.debugPrintf("No Patchnight collection found in %d host collections", len(hostCollections))
	return nil
}

// formatPatchnightTime converts a four digit time specification (e.g. "0200") into
// "HH:MM" (e.g. "02:00") and validates the ranges.
func (sp *Processor) formatPatchnightTime(timeStr string) (string, error) {
	if len(timeStr) != 4 {
		return "", fmt.Errorf("invalid time format: expected 4 digits, got %d", len(timeStr))
	}

	for _, char := range timeStr {
		if char < '0' || char > '9' {
			return "", fmt.Errorf("invalid time format: non-digit character found in %s", timeStr)
		}
	}

	hours := timeStr[:2]
	minutes := timeStr[2:]

	if hours > "23" {
		return "", fmt.Errorf("invalid hours: %s (must be 00-23)", hours)
	}
	if minutes > "59" {
		return "", fmt.Errorf("invalid minutes: %s (must be 00-59)", minutes)
	}

	formattedTime := fmt.Sprintf("%s:%s", hours, minutes)
	sp.debugPrintf("Formatted time %s to %s", timeStr, formattedTime)

	return formattedTime, nil
}

// extractMountpointsFromFacts returns all mountpoints with the filesystem "nfs" or
// "cifs". Local filesystems are intentionally not exported.
func (sp *Processor) extractMountpointsFromFacts(facts map[string]interface{}) []Mountpoint {
	return extractByPattern[Mountpoint](
		sp,
		facts,
		mountpointPattern,
		func(name string, data map[string]interface{}) *Mountpoint {
			return sp.createMountpointFromData(name, data)
		},
		func(mp *Mountpoint) string {
			return fmt.Sprintf("Extracted mountpoint: %s (filesystem: %s)", mp.MountPoint, mp.Filesystem)
		},
	)
}

// extractPartitionsFromFacts returns all partitions found in the facts.
func (sp *Processor) extractPartitionsFromFacts(facts map[string]interface{}) []Partition {
	return extractByPattern[Partition](
		sp,
		facts,
		partitionsPattern,
		func(name string, data map[string]interface{}) *Partition {
			return sp.createPartitionsFromData(name, data)
		},
		func(p *Partition) string {
			return fmt.Sprintf("Extracted partition: %s ", p.Partition)
		},
	)
}

// extractLogicalVolumesFromFacts returns all logical volumes found in the facts.
func (sp *Processor) extractLogicalVolumesFromFacts(facts map[string]interface{}) []LogicalVolume {
	return extractByPattern[LogicalVolume](
		sp,
		facts,
		logicalVolumesPattern,
		func(name string, data map[string]interface{}) *LogicalVolume {
			return sp.createLogicalVolumeFromData(name, data)
		},
		func(lv *LogicalVolume) string {
			return fmt.Sprintf("Extracted logical volume: %s ", lv.LogicalVolume)
		},
	)
}

// createMountpointFromData builds a mountpoint. It returns nil for local filesystems,
// so the caller can use the same generic helper as for the other fact groups.
func (sp *Processor) createMountpointFromData(mountPath string, data map[string]interface{}) *Mountpoint {
	filesystem := sp.getStringFromData(data, "filesystem")
	if filesystem == "" || (filesystem != "nfs" && filesystem != "cifs") {
		return nil
	}

	return &Mountpoint{
		MountPoint:     mountPath,
		Filesystem:     filesystem,
		Device:         sp.getStringFromData(data, "device"),
		Options:        sp.parseOptionsFromData(data, mountPath),
		SizeBytes:      sp.parseInt64FromData(data, "size_bytes", mountPath),
		UsedBytes:      sp.parseInt64FromData(data, "used_bytes", mountPath),
		AvailableBytes: sp.parseInt64FromData(data, "available_bytes", mountPath),
	}
}

// createPartitionsFromData builds a partition from the collected facts.
func (sp *Processor) createPartitionsFromData(partitionPath string, data map[string]interface{}) *Partition {
	return &Partition{
		Partition:  partitionPath,
		MountPoint: sp.getStringFromData(data, "mount"),
		Filesystem: sp.getStringFromData(data, "filesystem"),
		PartType:   sp.getStringFromData(data, "parttype"),
		PartUUID:   sp.getStringFromData(data, "partuuid"),
		SizeBytes:  sp.parseInt64FromData(data, "size_bytes", partitionPath),
		UUID:       sp.getStringFromData(data, "uuid"),
	}
}

// createLogicalVolumeFromData builds a logical volume from the collected facts.
func (sp *Processor) createLogicalVolumeFromData(logicalVolumePath string, data map[string]interface{}) *LogicalVolume {
	return &LogicalVolume{
		LogicalVolume: logicalVolumePath,
		Active:        sp.getStringFromData(data, "active"),
		Attr:          sp.getStringFromData(data, "attr"),
		DmPath:        sp.getStringFromData(data, "dm_path"),
		FullName:      sp.getStringFromData(data, "full_name"),
		Layout:        sp.getStringFromData(data, "layout"),
		Path:          sp.getStringFromData(data, "path"),
		Permissions:   sp.getStringFromData(data, "permissions"),
		Role:          sp.getStringFromData(data, "role"),
		Size:          sp.getStringFromData(data, "size"),
		UUID:          sp.getStringFromData(data, "uuid"),
	}
}

// getStringFromData returns the string value of a field, or "" when it is missing or
// not a string.
func (sp *Processor) getStringFromData(data map[string]interface{}, key string) string {
	if value, ok := data[key]; ok {
		if str, ok := value.(string); ok {
			return str
		}
	}
	return ""
}

// parseOptionsFromData parses the JSON encoded option array of a mountpoint.
func (sp *Processor) parseOptionsFromData(data map[string]interface{}, mountPath string) []string {
	optionsStr := sp.getStringFromData(data, "options")
	if optionsStr == "" {
		return nil
	}

	var options []string
	if err := json.Unmarshal([]byte(optionsStr), &options); err != nil {
		sp.debugPrintf("Warning: Failed to parse options for mountpoint %s: %v", mountPath, err)
		return nil
	}
	return options
}

// parseInt64FromData parses a numeric field that Foreman delivers as a string. An
// unparsable value is logged and treated as 0 instead of failing the whole transfer.
func (sp *Processor) parseInt64FromData(data map[string]interface{}, key, mountPath string) int64 {
	valueStr := sp.getStringFromData(data, key)
	if valueStr == "" {
		return 0
	}

	value, err := strconv.ParseInt(valueStr, 10, 64)
	if err != nil {
		sp.debugPrintf("Warning: Failed to parse %s for mountpoint %s: %v", key, mountPath, err)
		return 0
	}
	return value
}

// groupFactsByPattern groups facts of the form "prefix::<name>::<field>" by name.
func (sp *Processor) groupFactsByPattern(facts map[string]interface{}, pattern *regexp.Regexp) map[string]map[string]interface{} {
	grouped := make(map[string]map[string]interface{})
	for key, value := range facts {
		if matches := pattern.FindStringSubmatch(key); len(matches) == 3 {
			name := matches[1]
			field := matches[2]

			if grouped[name] == nil {
				grouped[name] = make(map[string]interface{})
			}
			grouped[name][field] = value
		}
	}
	return grouped
}

// extractByPattern is the generic helper behind the mountpoint, partition and logical
// volume extraction. It groups the facts by regex, builds a typed item per group via
// the builder and drops the groups the builder rejects (e.g. local filesystems).
func extractByPattern[T any](
	sp *Processor,
	facts map[string]interface{},
	pattern *regexp.Regexp,
	build func(name string, data map[string]interface{}) *T,
	logFormatter func(*T) string,
) []T {
	if facts == nil {
		return nil
	}

	grouped := sp.groupFactsByPattern(facts, pattern)
	result := make([]T, 0, len(grouped))

	for name, data := range grouped {
		if item := build(name, data); item != nil {
			result = append(result, *item)
			if logFormatter != nil {
				sp.debugPrintf("%s", logFormatter(item))
			}
		}
	}

	return result
}

// filterVirtWhoHosts removes all hosts whose name starts with "virt-who-". The
// comparison is case-insensitive because Foreman does not normalize the case.
func filterVirtWhoHosts(hosts []foreman2.Host) []foreman2.Host {
	filtered := make([]foreman2.Host, 0, len(hosts))
	for _, host := range hosts {
		if strings.HasPrefix(strings.ToLower(host.Name), virtWhoHostPrefix) {
			continue
		}
		filtered = append(filtered, host)
	}
	return filtered
}

// optionalStringValue resolves an optional string for sorting. A nil pointer yields
// "", so entries without the field keep a deterministic position instead of
// panicking on a nil dereference.
func optionalStringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// sortExportData brings the export document into a stable order.
//
// Without it the JSON depends on the completion order of the detail workers and on
// Go's randomised map iteration, so two runs over an unchanged inventory would
// produce different files and every diff would be noise.
//
// Order criteria:
//   - hosts by name (source and ID break ties, because a name is not unique across
//     the aggregated Foreman instances)
//   - interfaces by identifier (missing identifiers sort first)
//   - mountpoints by mount point
//   - partitions by partition
//   - logical volumes by logical volume name
func sortExportData(export *ForemanData) {
	if export == nil {
		return
	}

	sort.SliceStable(export.Hosts, func(i, j int) bool {
		a, b := &export.Hosts[i], &export.Hosts[j]
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		if sourceA, sourceB := optionalStringValue(a.Source), optionalStringValue(b.Source); sourceA != sourceB {
			return sourceA < sourceB
		}
		return a.ID < b.ID
	})

	for i := range export.Hosts {
		sortHostCollections(&export.Hosts[i])
	}
}

// sortHostCollections sorts the nested collections of a single host. An interface
// without an identifier is placed before the identified ones; the ID breaks ties
// between equally named interfaces.
func sortHostCollections(host *Host) {
	if host == nil {
		return
	}

	sort.SliceStable(host.Interfaces, func(i, j int) bool {
		a, b := &host.Interfaces[i], &host.Interfaces[j]
		if identifierA, identifierB := optionalStringValue(a.Identifier), optionalStringValue(b.Identifier); identifierA != identifierB {
			return identifierA < identifierB
		}
		return a.ID < b.ID
	})

	sort.SliceStable(host.Mountpoints, func(i, j int) bool {
		return host.Mountpoints[i].MountPoint < host.Mountpoints[j].MountPoint
	})

	sort.SliceStable(host.Partitions, func(i, j int) bool {
		return host.Partitions[i].Partition < host.Partitions[j].Partition
	})

	sort.SliceStable(host.LogicalVolumes, func(i, j int) bool {
		return host.LogicalVolumes[i].LogicalVolume < host.LogicalVolumes[j].LogicalVolume
	})
}
