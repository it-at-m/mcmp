package de.muenchen.mcmp.job;

import de.muenchen.mcmp.appservice.Appservice;
import de.muenchen.mcmp.appservice.AppserviceService;
import de.muenchen.mcmp.clients.awx.AwxOrgTeamService;
import de.muenchen.mcmp.exception.BusinessValidationException;
import de.muenchen.mcmp.job.awx.JobAwxDetailsDTO;
import de.muenchen.mcmp.job.incident.JobIncidentSummary;
import de.muenchen.mcmp.kubernetes.KubernetesCluster;
import de.muenchen.mcmp.kubernetes.KubernetesNamespaceRepository;
import de.muenchen.mcmp.kubernetes.KubernetesNamespaceService;
import de.muenchen.mcmp.loadbalancer.LoadbalancerService;
import de.muenchen.mcmp.loadbalancer.UnifiedLoadbalancer;
import de.muenchen.mcmp.loadbalancer.UnifiedLoadbalancerMemberDTO;
import de.muenchen.mcmp.loadbalancer.UnifiedLoadbalancerPoolDTO;
import de.muenchen.mcmp.mountPoint.MountPointDTO;
import de.muenchen.mcmp.mountPoint.MountPointService;
import de.muenchen.mcmp.network.NetworkService;
import de.muenchen.mcmp.repository.PaketshopEnvironmentRule;
import de.muenchen.mcmp.repository.Repository;
import de.muenchen.mcmp.repository.RepositoryLockStatus;
import de.muenchen.mcmp.repository.RepositoryNameEnvironmentRule;
import de.muenchen.mcmp.repository.RepositoryService;
import de.muenchen.mcmp.security.AuthUtils;
import de.muenchen.mcmp.security.HasSpecialRole;
import de.muenchen.mcmp.security.HasUserOrSpecialRole;
import de.muenchen.mcmp.security.IsAdmin;
import de.muenchen.mcmp.server.Server;
import de.muenchen.mcmp.server.ServerFullDTO;
import de.muenchen.mcmp.server.ServerService;
import de.muenchen.mcmp.snapshot.SnapshotService;
import de.muenchen.mcmp.storage.StorageCategory;
import de.muenchen.mcmp.storage.StorageType;
import de.muenchen.mcmp.storage.UnifiedStorageItemDto;
import de.muenchen.mcmp.storage.UnifiedStorageService;
import de.muenchen.mcmp.types.CloudType;
import de.muenchen.mcmp.types.EnvironmentType;
import de.muenchen.mcmp.user.User;
import de.muenchen.mcmp.user.UserService;
import lombok.AllArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.data.domain.Page;
import org.springframework.security.access.AccessDeniedException;
import org.springframework.web.bind.annotation.*;

import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.format.DateTimeFormatter;
import java.time.format.DateTimeParseException;
import java.time.format.ResolverStyle;
import java.util.*;
import java.util.regex.Pattern;

@RestController
@AllArgsConstructor
@Slf4j
@RequestMapping("/job")
public class JobController {

    private final JobService jobService;
    private final ServerService serverService;
    private final AppserviceService appserviceService;
    private final NetworkService networkService;
    private final MountPointService mountPointService;
    private final SnapshotService snapshotService;
    private final UnifiedStorageService unifiedStorageService;
    private final UserService userService;
    private final LoadbalancerService loadbalancerService;
    private final RepositoryService repositoryService;
    private final KubernetesNamespaceService kubernetesNamespaceService;
    private final AwxOrgTeamService awxOrgTeamService;
    private final JobRepository jobRepository;
    private final KubernetesNamespaceRepository kubernetesNamespaceRepository;

    public static final String START_SERVER = "START_SERVER";
    public static final String STOP_SERVER = "STOP_SERVER";
    public static final String RESTART_SERVER = "RESTART_SERVER";
    public static final String CHANGE_CPU_RAM = "CHANGE_CPU_RAM";
    public static final String CREATE_SNAPSHOT = "CREATE_SNAPSHOT";
    public static final String DELETE_SNAPSHOT = "DELETE_SNAPSHOT";
    public static final String REVERT_SNAPSHOT = "REVERT_SNAPSHOT";

    public static final String CHECKMK_SET_DOWNTIME = "CHECKMK_SET_DOWNTIME";
    public static final String CHECKMK_SERVICE_DISCOVERY = "CHECKMK_SERVICE_DISCOVERY";

    public static final String LINUX_DELETE_SERVER = "LINUX_DELETE_SERVER";
    public static final String LINUX_PATCHNIGHT_TIME_CHANGE = "LINUX_PATCHNIGHT_TIME_CHANGE";
    public static final String LINUX_TEMP_ROOT = "LINUX_TEMP_ROOT";
    public static final String LINUX_MOUNTPOINT_CHANGE = "LINUX_MOUNTPOINT_CHANGE";
    public static final String LINUX_RHEL10_SERVER = "LINUX_RHEL10_SERVER";
    public static final String LINUX_RHEL9_SERVER = "LINUX_RHEL9_SERVER";
    public static final String LINUX_ALMA10_SERVER = "LINUX_ALMA10_SERVER";
    public static final String LINUX_ALMA9_SERVER = "LINUX_ALMA9_SERVER";

    public static final String WINDOWS_DELETE_SERVER = "WINDOWS_DELETE_SERVER";
    public static final String WINDOWS_PARTITION_CHANGE = "WINDOWS_PARTITION_CHANGE";
    public static final String WINDOWS_MAINTENANCE_MODE = "WINDOWS_MAINTENANCE_MODE";
    public static final String WINDOWS_MAINTENANCE_MODE_END = "WINDOWS_MAINTENANCE_MODE_END";
    public static final String WINDOWS_TEMP_ADMIN = "WINDOWS_TEMP_ADMIN";
    public static final String WINDOWS_SERVER_2025 = "WINDOWS_SERVER_2025";
    public static final String WINDOWS_SERVER_2022 = "WINDOWS_SERVER_2022";

    public static final String DB_ORACLE_CREATE_BACKUP = "DB_ORACLE_CREATE_BACKUP";

    public static final String ANSIBLE_USER_ADD = "ANSIBLE_USER_ADD";
    public static final String ANSIBLE_USER_REMOVE = "ANSIBLE_USER_REMOVE";

    public static final String AWX_ORG_TEAM = "AWX_ORG_TEAM";

    public static final String LOADBALANCER_F5 = "LOADBALANCER_F5";
    public static final String LOADBALANCER_F5_CHANGE_POOL_MEMBERS = "LOADBALANCER_F5_CHANGE_POOL_MEMBERS";
    public static final String LOADBALANCER_F5_DELETE = "LOADBALANCER_F5_DELETE";

    public static final String GREEN_IT_VMWARE_SHUTDOWN = "GREEN_IT_VMWARE_SHUTDOWN";
    public static final String GREEN_IT_VMWARE_RIGHTSIZE = "GREEN_IT_VMWARE_RIGHTSIZE";

    public static final String STORAGE_MODIFY_NFS = "STORAGE_MODIFY_NFS";
    public static final String STORAGE_MODIFY_CIFS = "STORAGE_MODIFY_CIFS";
    //    public static final String STORAGE_DELETE_NFS = "STORAGE_DELETE_NFS";
//    public static final String STORAGE_DELETE_CIFS = "STORAGE_DELETE_CIFS";
    public static final String STORAGE_CHANGE_NFS_EXPORT_POLICY = "STORAGE_CHANGE_NFS_EXPORT_POLICY";
    public static final String STORAGE_CHANGE_CIFS_PERMISSIONS = "STORAGE_CHANGE_CIFS_PERMISSIONS";
    public static final String STORAGE_CREATE_SNAPSHOT_NFS = "STORAGE_CREATE_SNAPSHOT_NFS";
    public static final String STORAGE_CREATE_SNAPSHOT_CIFS = "STORAGE_CREATE_SNAPSHOT_CIFS";
    public static final String STORAGE_DELETE_SNAPSHOT_NFS = "STORAGE_DELETE_SNAPSHOT_NFS";
    public static final String STORAGE_DELETE_SNAPSHOT_CIFS = "STORAGE_DELETE_SNAPSHOT_CIFS";
    public static final String STORAGE_CHANGE_SNAPSHOT_POLICY_NFS = "STORAGE_CHANGE_SNAPSHOT_POLICY_NFS";
    public static final String STORAGE_CHANGE_SNAPSHOT_POLICY_CIFS = "STORAGE_CHANGE_SNAPSHOT_POLICY_CIFS";
    public static final String LINUX_DISK_UPGRADE = "LINUX_DISK_UPGRADE";
    public static final String WINDOWS_DISK_UPGRADE = "WINDOWS_DISK_UPGRADE";
    public static final String VM_RESOURCE_UPGRADE = "VM_RESOURCE_UPGRADE";

    public static final String OPENSHIFT_NAMESPACE_ORDER = "OPENSHIFT_NAMESPACE_ORDER";
    public static final String OPENSHIFT_NAMESPACE_DELETE = "OPENSHIFT_NAMESPACE_DELETE";

    public static final String PAKETSHOP_REPO_CREATE = "PAKETSHOP_REPO_CREATE";
    public static final String PAKETSHOP_REPO_COPY = "PAKETSHOP_REPO_COPY";
    public static final String PAKETSHOP_REPO_DELETE = "PAKETSHOP_REPO_DELETE";
    public static final String PAKETSHOP_REPO_ATTACH_NOT_OWNED_REPO = "PAKETSHOP_REPO_ATTACH_NOT_OWNED_REPO";
    public static final String PAKETSHOP_REPO_ATTACH_OWNED_REPO = "PAKETSHOP_REPO_ATTACH_OWNED_REPO";
    public static final String PAKETSHOP_REPO_DETACH = "PAKETSHOP_REPO_DETACH";

    @HasUserOrSpecialRole
    @GetMapping("/{jobId}/awx-jobs")
    public JobAwxDetailsDTO getAwxJobs(@PathVariable("jobId") final Long jobId) {
        return jobService.getAwxJobs(jobId);
    }

    @HasUserOrSpecialRole
    @GetMapping("/{jobId}/incidents")
    public List<JobIncidentSummary> getJobIncidents(@PathVariable("jobId") final Long jobId) {
        return jobService.getIncidentSummariesByJobId(jobId);
    }

    @HasUserOrSpecialRole
    @GetMapping("/{jobId}/cis")
    public List<JobCiDetails> getJobCis(@PathVariable("jobId") final Long jobId) {
        return jobService.getJobCisByJobId(jobId);
    }

    @HasSpecialRole
    @GetMapping("/search")
    public Page<? extends JobListBasic> searchJobs(
            @RequestParam(value = "page", defaultValue = "1") int page,
            @RequestParam(value = "itemsPerPage", defaultValue = "10") int itemsPerPage,
            @RequestParam(value = "sortBy", required = false) final String sortBy,
            @RequestParam(value = "sortDesc", defaultValue = "false") final boolean sortDesc,
            @RequestParam(value = "jobId", required = false) final Long jobId,
            @RequestParam(value = "awxJobId", required = false) final Long awxJobId,
            @RequestParam(value = "createdFrom", required = false) final String createdFrom,
            @RequestParam(value = "createdTo", required = false) final String createdTo,
            @RequestParam(value = "changeStartFrom", required = false) final String changeStartFrom,
            @RequestParam(value = "changeStartTo", required = false) final String changeStartTo,
            @RequestParam(value = "userId", required = false) final Long userId,
            @RequestParam(value = "serverId", required = false) final Long serverId,
            @RequestParam(value = "appserviceId", required = false) final Long appserviceId,
            @RequestParam(value = "lbVirtualServerId", required = false) final Long lbVirtualServerId,
            @RequestParam(value = "storageType", required = false) final StorageType storageType,
            @RequestParam(value = "storageUuid", required = false) final String storageUuid,
            @RequestParam(value = "kubernetesNamespaceId", required = false) final Long kubernetesNamespaceId,
            @RequestParam(value = "actionIdentifier", required = false) final List<String> actionIdentifier,
            @RequestParam(value = "statusIdentifier", required = false) final String statusIdentifier,
            @RequestParam(value = "awxVariables", required = false) final String awxVariables,
            @RequestParam(value = "searchText", required = false) final String searchText
    ) {
        if (page < 1) {
            page = 1;
        }
        if (itemsPerPage < 1 || itemsPerPage > 100) {
            itemsPerPage = 10;
        }
        final Instant createdFromInstant = createdFrom != null && !createdFrom.isBlank() ? Instant.parse(createdFrom) : null;
        final Instant createdToInstant = createdTo != null && !createdTo.isBlank() ? Instant.parse(createdTo) : null;
        final Instant changeStartFromInstant = changeStartFrom != null && !changeStartFrom.isBlank() ? Instant.parse(changeStartFrom) : null;
        final Instant changeStartToInstant = changeStartTo != null && !changeStartTo.isBlank() ? Instant.parse(changeStartTo) : null;

        final Long storageEntityId = (storageType != null && storageUuid != null)
                ? unifiedStorageService.resolveStorageEntityId(storageUuid, storageType)
                : null;
        final Long ontapVolumeId = (storageType == StorageType.NFS || storageType == StorageType.CIFS) ? storageEntityId : null;
        final Long ontapQtreeId = storageType == StorageType.QTREE ? storageEntityId : null;
        final Long storagegridBucketId = storageType == StorageType.S3 ? storageEntityId : null;

        return jobService.findAllJobsByRole(page, itemsPerPage, sortBy, sortDesc, jobId, awxJobId, createdFromInstant, createdToInstant, changeStartFromInstant, changeStartToInstant, userId, serverId, appserviceId, lbVirtualServerId, ontapVolumeId, ontapQtreeId, storagegridBucketId, kubernetesNamespaceId, actionIdentifier, statusIdentifier, awxVariables, searchText);
    }

    @HasSpecialRole
    @GetMapping("/actions")
    public List<String> getAllActionIdentifiers() {
        return jobService.findAllActionIdentifiers();
    }

    @HasSpecialRole
    @GetMapping("/status")
    public List<String> getAllAStatusIdentifiers() {
        return jobService.findAllStatusIdentifiers();
    }

    @HasUserOrSpecialRole
    @GetMapping("/server/{serverId}")
    public Page<? extends JobListBasic> getJobsByServerId(
            @RequestParam(value = "page", defaultValue = "1") int page,
            @RequestParam(value = "itemsPerPage", defaultValue = "10") int itemsPerPage,
            @RequestParam(value = "sortBy", required = false) final String sortBy,
            @RequestParam(value = "sortDesc", defaultValue = "false") final boolean sortDesc,
            @PathVariable("serverId") final Long serverId
    ) {
        if (page < 1) {
            page = 1;
        }
        if (itemsPerPage < 1 || itemsPerPage > 100) {
            itemsPerPage = 10;
        }
        return jobService.findAllJobsByRole(page, itemsPerPage, sortBy, sortDesc, null, null, null, null, null, null, null, serverId, null, null, null, null);
    }

    @HasUserOrSpecialRole
    @GetMapping("/appservice/{appserviceId}")
    public Page<? extends JobListBasic> getJobsByAppServiceId(
            @RequestParam(value = "page", defaultValue = "1") int page,
            @RequestParam(value = "itemsPerPage", defaultValue = "10") int itemsPerPage,
            @RequestParam(value = "sortBy", required = false) final String sortBy,
            @RequestParam(value = "sortDesc", defaultValue = "false") final boolean sortDesc,
            @RequestParam(value = "jobId", required = false) final Long jobId,
            @RequestParam(value = "searchText", required = false) final String searchText,
            @RequestParam(value = "createdFrom", required = false) final String createdFrom,
            @RequestParam(value = "createdTo", required = false) final String createdTo,
            @PathVariable final Long appserviceId
    ) {
        if (page < 1) {
            page = 1;
        }
        if (itemsPerPage < 1 || itemsPerPage > 100) {
            itemsPerPage = 10;
        }
        final Instant createdFromInstant = createdFrom != null && !createdFrom.isBlank() ? Instant.parse(createdFrom) : null;
        final Instant createdToInstant = createdTo != null && !createdTo.isBlank() ? Instant.parse(createdTo) : null;
        if (jobId != null
                && (sortBy == null || sortBy.isBlank())
                && (searchText == null || searchText.isBlank())
                && createdFromInstant == null
                && createdToInstant == null) {
            page = jobService.getAppserviceJobPage(appserviceId, jobId, itemsPerPage);
        }
        return jobService.findAllJobsByRole(page, itemsPerPage, sortBy, sortDesc, null, null, createdFromInstant, createdToInstant,
                null, null, null, null, appserviceId, null, null, null, null, null, null, null, null, searchText);
    }

    @HasUserOrSpecialRole
    @GetMapping("/loadbalancer/{lbVirtualServerId}")
    public Page<? extends JobListBasic> getJobsByLoadbalancerId(
            @RequestParam(value = "page", defaultValue = "1") int page,
            @RequestParam(value = "itemsPerPage", defaultValue = "10") int itemsPerPage,
            @RequestParam(value = "sortBy", required = false) final String sortBy,
            @RequestParam(value = "sortDesc", defaultValue = "false") final boolean sortDesc,
            @PathVariable("lbVirtualServerId") final Long lbVirtualServerId
    ) {
        if (page < 1) {
            page = 1;
        }
        if (itemsPerPage < 1 || itemsPerPage > 100) {
            itemsPerPage = 10;
        }
        return jobService.findAllJobsByRole(page, itemsPerPage, sortBy, sortDesc, null, null, null, null, null, null, null, null, null, lbVirtualServerId, null, null, null, null, null, null, null, null);
    }

    @HasUserOrSpecialRole
    @GetMapping("/storage/{storageType}/{uuid}")
    public Page<? extends JobListBasic> getJobsByStorageId(
            @RequestParam(value = "page", defaultValue = "1") int page,
            @RequestParam(value = "itemsPerPage", defaultValue = "10") int itemsPerPage,
            @RequestParam(value = "sortBy", required = false) final String sortBy,
            @RequestParam(value = "sortDesc", defaultValue = "false") final boolean sortDesc,
            @PathVariable("storageType") final StorageType storageType,
            @PathVariable("uuid") final String uuid
    ) {
        if (page < 1) {
            page = 1;
        }
        if (itemsPerPage < 1 || itemsPerPage > 100) {
            itemsPerPage = 10;
        }
        final Long storageEntityId = unifiedStorageService.resolveStorageEntityId(uuid, storageType);
        final Long ontapVolumeId = (storageType == StorageType.NFS || storageType == StorageType.CIFS) ? storageEntityId : null;
        final Long ontapQtreeId = storageType == StorageType.QTREE ? storageEntityId : null;
        final Long storagegridBucketId = storageType == StorageType.S3 ? storageEntityId : null;
        return jobService.findAllJobsByRole(page, itemsPerPage, sortBy, sortDesc, null, null, null, null, null, null, null, null, null, null, ontapVolumeId, ontapQtreeId, storagegridBucketId, null, null, null, null, null);
    }

    @HasUserOrSpecialRole
    @GetMapping("/openshift/{kubernetesNamespaceId}")
    public Page<? extends JobListBasic> getJobsByOpenshiftNamespaceId(
            @RequestParam(value = "page", defaultValue = "1") int page,
            @RequestParam(value = "itemsPerPage", defaultValue = "10") int itemsPerPage,
            @RequestParam(value = "sortBy", required = false) final String sortBy,
            @RequestParam(value = "sortDesc", defaultValue = "false") final boolean sortDesc,
            @PathVariable("kubernetesNamespaceId") final Long kubernetesNamespaceId
    ) {
        if (page < 1) {
            page = 1;
        }
        if (itemsPerPage < 1 || itemsPerPage > 100) {
            itemsPerPage = 10;
        }
        return jobService.findAllJobsByRole(page, itemsPerPage, sortBy, sortDesc, null, null, null, null, null, null, null, null, null, null, null, null, null, kubernetesNamespaceId, null, null, null, null);
    }

    @HasUserOrSpecialRole
    @GetMapping("/repository/{repositoryId}")
    public Page<? extends JobListBasic> getJobsByRepositoryId(
            @RequestParam(value = "page", defaultValue = "1") int page,
            @RequestParam(value = "itemsPerPage", defaultValue = "10") int itemsPerPage,
            @RequestParam(value = "sortBy", required = false) final String sortBy,
            @RequestParam(value = "sortDesc", defaultValue = "false") final boolean sortDesc,
            @PathVariable("repositoryId") final Long repositoryId
    ) {
        if (page < 1) {
            page = 1;
        }
        if (itemsPerPage < 1 || itemsPerPage > 100) {
            itemsPerPage = 10;
        }
        return jobService.findAllJobsByRole(page, itemsPerPage, sortBy, sortDesc, null, null, null, null, null, null, null, null, null, null, null, null, null, null, repositoryId, null, null, null, null);
    }

    @HasUserOrSpecialRole
    @GetMapping("/user")
    public Page<? extends JobListBasic> getJobsByUser(
            @RequestParam(value = "page", defaultValue = "1") int page,
            @RequestParam(value = "itemsPerPage", defaultValue = "10") int itemsPerPage,
            @RequestParam(value = "sortBy", required = false) final String sortBy,
            @RequestParam(value = "sortDesc", defaultValue = "false") final boolean sortDesc
    ) {
        if (page < 1) {
            page = 1;
        }
        if (itemsPerPage < 1 || itemsPerPage > 100) {
            itemsPerPage = 10;
        }
        final String username = AuthUtils.getUsername();
        final Optional<User> user = userService.findByUsername(username);
        if (user.isPresent()) {
            return jobService.findAllJobsByRole(page, itemsPerPage, sortBy, sortDesc, null, null, null, null, null, null, user.get().getId(), null, null, null, null, null);
        }
        log.warn("User {} is not authorized to view jobs", username);
        throw new AccessDeniedException("You are not allowed to access this users jobs.");
    }

    @HasUserOrSpecialRole
    @GetMapping("/user/notification")
    public long getJobNotificationsByUsername() {
        final String username = AuthUtils.getUsername();
        return jobService.getJobNotificationsByUsername(username);
    }

    @HasUserOrSpecialRole
    @PutMapping("/user/notification")
    public void resetJobNotificationsByUsername() {
        final String username = AuthUtils.getUsername();
        jobService.resetJobNotificationsByUsername(username);
    }

    @IsAdmin
    @GetMapping("/statistics")
    public List<JobStatistics> getJobStatistics(@RequestParam final LocalDate startDate, @RequestParam final LocalDate endDate) {
        return jobService.getJobStatistics(startDate, endDate);
    }

    // -----------------------------------------------------------------------------------------------------------------
    // VM Operation JOBs
    // -----------------------------------------------------------------------------------------------------------------
    @PostMapping("/create/" + START_SERVER)
    public void vmwareStartServer(@RequestParam(name = "serverId") final Long serverId,
                                  @RequestBody final Map<String, Object> awxExtraVars) {
        if (!serverService.canUserEditServer(serverId)) {
            logTriedToCreateJob(START_SERVER, serverId);
            throw new AccessDeniedException("You are not allowed to create a job for this server.");
        }

        Instant scheduleTime = parseOptionalScheduleTime(awxExtraVars.get("scheduleTime"));

        logCreatedJob(START_SERVER, serverId);
        jobService.startServer(serverId, START_SERVER, scheduleTime);
    }

    @PostMapping("/create/" + STOP_SERVER)
    public void vmwareStopServer(@RequestParam(name = "serverId") final Long serverId,
                                 @RequestBody final Map<String, Object> awxExtraVars) {
        if (!serverService.canUserEditServer(serverId)) {
            logTriedToCreateJob(STOP_SERVER, serverId);
            throw new AccessDeniedException("You are not allowed to create a job for this server.");
        }

        Instant scheduleTime = parseOptionalScheduleTime(awxExtraVars.get("scheduleTime"));

        logCreatedJob(STOP_SERVER, serverId);
        jobService.stopServer(serverId, STOP_SERVER, scheduleTime);
    }

    @PostMapping("/create/" + RESTART_SERVER)
    public void vmwareRestartServer(@RequestParam(name = "serverId") final Long serverId,
                                    @RequestBody final Map<String, Object> awxExtraVars) {
        if (!serverService.canUserEditServer(serverId)) {
            logTriedToCreateJob(RESTART_SERVER, serverId);
            throw new AccessDeniedException("You are not allowed to create a job for this server.");
        }

        Instant scheduleTime = parseOptionalScheduleTime(awxExtraVars.get("scheduleTime"));

        logCreatedJob(RESTART_SERVER, serverId);
        jobService.restartServer(serverId, RESTART_SERVER, scheduleTime);
    }

    @PostMapping({
            "/create/{cloudPrefix}" + CHANGE_CPU_RAM,
            "/create/{cloudPrefix}" + VM_RESOURCE_UPGRADE
    })
    public void vmwareChangeCpuRam(@PathVariable(name = "cloudPrefix") final String cloudPrefix,
                                   @RequestParam(name = "serverId") final Long serverId,
                                   @RequestBody final Map<String, Object> awxExtraVars) {

        // 1. Rechteprüfung zwingend an erster Stelle
        if (!serverService.canUserEditServer(serverId)) {
            logTriedToCreateJob(cloudPrefix + CHANGE_CPU_RAM, serverId);
            throw new AccessDeniedException("You are not allowed to create a job for this server.");
        }

        // 2. Server- & Patchnight-Prüfung
        ServerFullDTO server = serverService.getServerById(serverId);

        Instant scheduleTime = parseOptionalScheduleTime(awxExtraVars.get("scheduleTime"));
        Object schedulePatchnightObj = awxExtraVars.get("schedulePatchnight");
        boolean schedulePatchnight = schedulePatchnightObj != null && Boolean.parseBoolean(schedulePatchnightObj.toString());

        if (schedulePatchnight && (server == null || !Boolean.TRUE.equals(server.patchnightIncluded()))) {
            log.warn("Schedule request by user: {} for serverId: {} can't be accomplished because no participation in the patchnight.", AuthUtils.getUsername(), serverId);
            throw new IllegalArgumentException("Can't set a schedule because no participation in the patchnight.");
        }

        // 3. Parameter auslesen und validieren
        Object cpuObj = awxExtraVars.get("cpu");
        Object ramObj = awxExtraVars.get("ram");
        if (cpuObj == null || ramObj == null) {
            log.info("CPU or RAM values not provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new IllegalArgumentException("CPU and RAM values must be provided.");
        }

        int cpu = Integer.parseInt(cpuObj.toString());
        int ram = Integer.parseInt(ramObj.toString());

        if (cpu < 1 || ram < 2) {
            log.warn("Invalid CPU or RAM values provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new IllegalArgumentException("CPU must be at least 1, RAM must be at least 2 GB.");
        }

        // 4. Nur das von den Schwellenwerten abhängige Suffix ermitteln (unter Berücksichtigung des Ist-Zustands)
        int currentCpu = (server != null && server.numCpu() != null) ? server.numCpu() : 0;
        int currentRamGb = (server != null && server.memoryMb() != null) ? (server.memoryMb() / 1024) : 0;

        boolean isCpuUpgrade = cpu > 72 && cpu > currentCpu;
        boolean isRamUpgrade = ram > 100 && ram > currentRamGb;

        String actionSuffix = (isCpuUpgrade || isRamUpgrade) ? VM_RESOURCE_UPGRADE : CHANGE_CPU_RAM;

        // 5. Job anlegen – Der JobService ermittelt die Cloud des Servers und baut den vollständigen Action-Namen
        logCreatedJob(actionSuffix, serverId);
        jobService.changeCpuRam(serverId, actionSuffix, cpu, ram, scheduleTime, schedulePatchnight);
    }

    @PostMapping("/create/" + CREATE_SNAPSHOT)
    public void vmwareCreateSnapshot(@RequestParam(name = "serverId") final Long serverId,
                                     @RequestBody final Map<String, Object> awxExtraVars){
        if (!serverService.canUserEditServer(serverId) && !serverService.canStorageManageSnapshots(serverId)) {
            logTriedToCreateJob(CREATE_SNAPSHOT, serverId);
            throw new AccessDeniedException("You are not allowed to create a job for this server.");
        }

        // Validate awxExtraVars
        Object durationObj = awxExtraVars.get("duration");
        Object descriptionObj = awxExtraVars.get("description");
        Object withShutdownObj = awxExtraVars.get("withShutdown");

        if (durationObj == null) {
            log.info("Duration value not provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new MissingFormatArgumentException("Duration value must be provided.");
        }
        int duration = Integer.parseInt(durationObj.toString());
        if (duration < 1 || duration > 10) {
            log.warn("Invalid duration value provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new IllegalArgumentException("Duration must be between 1 and 10 days.");
        }

        String description = (descriptionObj == null) ? "" : descriptionObj.toString();
        if (description.length() > 50) {
            log.warn("User {} provided a snapshot description that is too long.", AuthUtils.getUsername());
            throw new IllegalArgumentException("The description must not exceed 50 characters.");
        }

        boolean withShutdown = true;
        if (withShutdownObj != null) {
            withShutdown = Boolean.parseBoolean(withShutdownObj.toString());
        }

        logCreatedJob(CREATE_SNAPSHOT, serverId);
        jobService.createSnapshot(serverId, duration*24, description, withShutdown, CREATE_SNAPSHOT);
    }

    @PostMapping("/create/" + DELETE_SNAPSHOT)
    public void vmwareDeleteSnapshot(@RequestParam(name = "serverId") final Long serverId,
                                     @RequestBody final Map<String, Object> awxExtraVars) {
        if (!serverService.canUserEditServer(serverId) && !serverService.canStorageManageSnapshots(serverId)) {
            logTriedToCreateJob(DELETE_SNAPSHOT, serverId);
            throw new AccessDeniedException("You are not allowed to create a job for this server.");
        }

        ServerFullDTO server = serverService.getServerById(serverId);

        // Validate awxExtraVars
        Object snapshotIdObj = awxExtraVars.get("snapshotId");
        Object snapshotNameObj = awxExtraVars.get("snapshotName");
        if (server.cloud().getCloudType() == CloudType.VMWARE && snapshotIdObj == null) {
            log.info("Snapshot ID not provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new MissingFormatArgumentException("Snapshot ID must be provided.");
        }
        if (server.cloud().getCloudType() == CloudType.PROXMOX && snapshotNameObj == null) {
            log.info("Snapshot Name not provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new MissingFormatArgumentException("Snapshot Name must be provided.");
        }

        Long snapshotId = snapshotIdObj != null ? Long.parseLong(snapshotIdObj.toString()) : null;
        String snapshotName = snapshotNameObj != null ? snapshotNameObj.toString() : null;

        logCreatedJob(DELETE_SNAPSHOT, serverId);
        jobService.deleteSnapshot(serverId, snapshotId, snapshotName, DELETE_SNAPSHOT);
    }

    @PostMapping("/create/" + REVERT_SNAPSHOT)
    public void vmwareRevertSnapshot(@RequestParam(name = "serverId") final Long serverId,
                                     @RequestBody final Map<String, Object> awxExtraVars) {
        if (!serverService.canUserEditServer(serverId) && !serverService.canStorageManageSnapshots(serverId)) {
            logTriedToCreateJob(REVERT_SNAPSHOT, serverId);
            throw new AccessDeniedException("You are not allowed to create a job for this server.");
        }

        ServerFullDTO server = serverService.getServerById(serverId);

        // Validate awxExtraVars
        Object snapshotIdObj = awxExtraVars.get("snapshotId");
        Object snapshotNameObj = awxExtraVars.get("snapshotName");
        if (server.cloud().getCloudType() == CloudType.VMWARE && snapshotIdObj == null) {
            log.info("Snapshot ID not provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new MissingFormatArgumentException("Snapshot ID must be provided.");
        }
        if (server.cloud().getCloudType() == CloudType.PROXMOX && snapshotNameObj == null) {
            log.info("Snapshot Name not provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new MissingFormatArgumentException("Snapshot Name must be provided.");
        }

        Long snapshotId = snapshotIdObj != null ? Long.parseLong(snapshotIdObj.toString()) : null;
        String snapshotName = snapshotNameObj != null ? snapshotNameObj.toString() : null;

        logCreatedJob(REVERT_SNAPSHOT, serverId);
        jobService.revertSnapshot(serverId, snapshotId, snapshotName, REVERT_SNAPSHOT);
    }

    // -----------------------------------------------------------------------------------------------------------------
    // CHECKMK JOBs
    // -----------------------------------------------------------------------------------------------------------------
    @PostMapping("/create/" + CHECKMK_SET_DOWNTIME)
    public void checkmkSetDowntime(@RequestParam(name = "serverId") final Long serverId,
                                   @RequestBody final Map<String, Object> awxExtraVars){
        if (!serverService.canUserEditServer(serverId)) {
            logTriedToCreateJob(CHECKMK_SET_DOWNTIME, serverId);
            throw new AccessDeniedException("You are not allowed to create a job for this server.");
        }

        // Validate awxExtraVars
        Object startDateObj = awxExtraVars.get("startDate");
        Object durationObj = awxExtraVars.get("duration");

        if (startDateObj == null) {
            log.info("Start Date not provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new MissingFormatArgumentException("Start Date must be provided.");
        }
        String startDate = startDateObj.toString();
        DateTimeFormatter formatter = DateTimeFormatter.ofPattern("dd.MM.uuuu HH:mm:ss").withResolverStyle(ResolverStyle.STRICT);

        try {
            LocalDateTime.parse(startDate, formatter);
        } catch (DateTimeParseException e) {
            log.info("Start Date not provided by user in the right Format (DD.MM.YYYY HH:MM:SS): {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new IllegalArgumentException("Duration value must be provided in the right format (DD.MM.YYYY HH:MM:SS).");
        }

        if (durationObj == null) {
            log.info("Duration value not provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new MissingFormatArgumentException("Duration value must be provided.");
        }
        int duration = Integer.parseInt(durationObj.toString());

        logCreatedJob(CHECKMK_SET_DOWNTIME, serverId);

        jobService.checkmkSetDowntime(serverId, startDate, duration, CHECKMK_SET_DOWNTIME);
    }

    @PostMapping("/create/" + CHECKMK_SERVICE_DISCOVERY)
    public void checkmkServiceDiscovery(@RequestParam(name = "serverId") final Long serverId,
                                        @RequestBody final Map<String, Object> awxExtraVars){
        if (!serverService.canUserEditServer(serverId)) {
            logTriedToCreateJob(CHECKMK_SERVICE_DISCOVERY, serverId);
            throw new AccessDeniedException("You are not allowed to create a job for this server.");
        }

        // Validate awxExtraVars
        Object actionObj = awxExtraVars.get("action");

        if (actionObj == null) {
            log.info("Action Value not provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new MissingFormatArgumentException("Action value must be provided.");
        }
        String action = actionObj.toString();
        if (!List.of("new", "remove", "fix_all").contains(action)) {
            log.warn("Invalid discovery action provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new IllegalArgumentException("Invalid discovery action: " + action);
        }

        logCreatedJob(CHECKMK_SERVICE_DISCOVERY, serverId);

        jobService.checkmkServiceDiscovery(serverId, action, CHECKMK_SERVICE_DISCOVERY);
    }

    // -----------------------------------------------------------------------------------------------------------------
    // LINUX JOBs
    // -----------------------------------------------------------------------------------------------------------------
    @PostMapping("/create/" + LINUX_PATCHNIGHT_TIME_CHANGE)
    public void linuxPatchnightTimeChange(@RequestParam(name = "serverId") final Long serverId,
                                          @RequestBody final Map<String, Object> awxExtraVars) {
        if (!serverService.canUserEditServer(serverId)) {
            logTriedToCreateJob(LINUX_PATCHNIGHT_TIME_CHANGE, serverId);
            throw new AccessDeniedException("You are not allowed to create a job for this server.");
        }

        // Validate awxExtraVars for time
        Object timeObj = awxExtraVars.get("time");
        if (timeObj == null) {
            log.info("Time values not provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new MissingFormatArgumentException("Time values must be provided.");
        }
        String time = timeObj.toString();
        Server server = serverService.findById(serverId)
                .orElseThrow(() -> new IllegalArgumentException("Server not found: " + serverId));
        boolean isProd = server.getAppservices().stream()
                .map(Appservice::getEnvironment)
                .anyMatch(env -> env == EnvironmentType.P);

        if (isProd) {
            if (!List.of("2000", "2200", "2400", "0200", "0400").contains(time)) {
                log.warn("Invalid time provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
                throw new IllegalArgumentException("Time must be a value of: 2000, 2200, 2400, 0200, 0400");
            }
        } else {
            if (!List.of("1500", "1700", "1900", "2100", "2300").contains(time)) {
                log.warn("Invalid time provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
                throw new IllegalArgumentException("Time must be a value of: 1500, 1700, 1900, 2100, 2300");
            }
        }

        logCreatedJob(LINUX_PATCHNIGHT_TIME_CHANGE, serverId);

        jobService.linuxPatchnightTimeChange(serverId, LINUX_PATCHNIGHT_TIME_CHANGE, time);
    }

    @PostMapping("/create/" + LINUX_DELETE_SERVER)
    public void linuxDeleteServer(@RequestParam(name = "serverId") final Long serverId,
                                  @RequestBody final Map<String, Object> awxExtraVars) {
        if (!serverService.canUserEditServer(serverId)) {
            logTriedToCreateJob(LINUX_DELETE_SERVER, serverId);
            throw new AccessDeniedException("You are not allowed to create a job for this server.");
        }

        Instant scheduleTime = parseOptionalScheduleTime(awxExtraVars.get("scheduleTime"));

        logCreatedJob(LINUX_DELETE_SERVER, serverId);
        jobService.linuxDeleteServer(serverId, LINUX_DELETE_SERVER, scheduleTime);

    }

    @PostMapping("/create/" + LINUX_TEMP_ROOT)
    public void linuxTempRoot(@RequestParam(name = "serverId") final Long serverId,
                              @RequestBody final Map<String, Object> awxExtraVars) {
        if (!AuthUtils.getCurrentUserRoles().hasOperatorRole() && !serverService.canUserEditServer(serverId)) {
            logTriedToCreateJob(LINUX_TEMP_ROOT, serverId);
            throw new AccessDeniedException("You are not allowed to create a job for this server.");
        }
        Object durationObj = awxExtraVars.get("duration");
        Object otherUsernameObj = awxExtraVars.get("other_username");

        String duration;
        if (durationObj == null) {
            duration = "3 days"; // set default duration
        } else {
            duration = durationObj.toString().trim();
        }

        // only check for 3 days for now
        if (!duration.equals("3 days")) {
            log.warn("Invalid duration provided by user: {} for serverId: {} for job {} with duration: {}",
                    AuthUtils.getUsername(), serverId, LINUX_TEMP_ROOT, duration);
            throw new IllegalArgumentException("Duration must be '3 days'.");
        }

        String otherUsername = null;
        if (otherUsernameObj != null) {
            otherUsername = otherUsernameObj.toString().trim();
            if (otherUsername.isBlank() || !otherUsername.matches("^[a-zA-Z0-9][a-zA-Z0-9-_.]*$")) {
                log.info("Invalid other username provided by user: {} for serverId: {} for job {}",
                        AuthUtils.getUsername(), serverId, LINUX_TEMP_ROOT);
                throw new IllegalArgumentException("Provided Username is invalid.");
            }
        }


        /*
        // duration check format e.g. "3 days" | for future use
        if (!duration.matches("\\d+\\s+(days|hours)")) {
            log.warn("Invalid duration format provided by user: {} for serverId: {} for job {} with duration: {}",
                    AuthUtils.getUsername(), serverId, LINUX_TEMP_ROOT, duration);
           throw new IllegalArgumentException("Duration must be in format '3 days' or '72 hours'.");
        }
         */

        logCreatedJob(LINUX_TEMP_ROOT, serverId);
        jobService.linuxTempRootOneServerOnly(serverId, LINUX_TEMP_ROOT, duration, otherUsername);
    }

    @PostMapping({"/create/" + LINUX_MOUNTPOINT_CHANGE, "/create/" + LINUX_DISK_UPGRADE})
    public void linuxMountpointChange(@RequestParam(name = "serverId") final Long serverId,
                                      @RequestBody final Map<String, Object> awxExtraVars) {

        // 1. Validate awxExtraVars
        Object mountPointObj = awxExtraVars.get("mountPoint");
        Object newSizeObj = awxExtraVars.get("newSize");
        Object volumeGroupObj = awxExtraVars.get("volumeGroup");

        if (mountPointObj == null || newSizeObj == null) {
            log.info("Mountpoint Path or new Size for the Mountpoint is not provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new MissingFormatArgumentException("Mountpoint and new size must be provided.");
        }

        String mountPointPath = mountPointObj.toString();
        int newSize = Integer.parseInt(newSizeObj.toString());
        String logicalName = "";
        String volumeGroup = volumeGroupObj != null ? volumeGroupObj.toString() : "";

        // Action Name dynamisch anhand der Größe bestimmen
        String actionName = newSize > 2000 ? LINUX_DISK_UPGRADE : LINUX_MOUNTPOINT_CHANGE;

        // 2. Rechteprüfung
        if (!serverService.canUserEditServer(serverId)) {
            logTriedToCreateJob(actionName, serverId);
            throw new AccessDeniedException("You are not allowed to create a job for this server.");
        }

        // 3. Pfad & VolumeGroup Validierung
        if (mountPointPath.length() > 50) {
            log.warn("Invalid lenth of Mountpoint path lengs had provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new AccessDeniedException("New Mountpoint path is too long (max 50 characters).");
        }

        if (!mountPointPath.equals("/") && (!mountPointPath.matches("^/[a-zA-Z0-9_./-]*[a-zA-Z0-9_-]$") || mountPointPath.contains("//"))) {
            log.warn("Invalid Mountpoint path provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new IllegalArgumentException("Mountpoint path must be an absolute path without '//' or a trailing '/', using only letters, digits, '.', '_' and '-'.");
        }

        if (!volumeGroup.isEmpty() && !volumeGroup.matches("^[a-zA-Z0-9_.-]{1,50}$")) {
            log.warn("Invalid volume group name provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new IllegalArgumentException("Volume group name may only contain letters, digits, '.', '_' and '-' (max 50 characters).");
        }

        if (!snapshotService.getSnapshotsByServerId(serverId).isEmpty()) {
            log.warn("Mountpoint can't be changed with snapshot for serverId: {} by user: {}", AuthUtils.getUsername(), serverId);
            throw new AccessDeniedException("Can't change size of mountpoint. Please remove the snapshot first and try it again.");
        }

        MountPointDTO existingMountPoint = mountPointService.getMountPointByServerIdAndPath(serverId, mountPointPath);
        if (existingMountPoint != null && !Boolean.TRUE.equals(existingMountPoint.editable())) {
            log.warn("User {} tried to change non-editable mountpoint {} for serverId: {}", AuthUtils.getUsername(), mountPointPath, serverId);
            throw new AccessDeniedException("This mountpoint is not editable and cannot be changed.");
        }

        // 4. Größenvalidierung (Obergrenze >2000 entfernt)
        if (!volumeGroup.isEmpty()) {
            logicalName = mountPointPath.substring(mountPointPath.lastIndexOf('/') + 1);
            if (newSize < 1) {
                log.warn("Invalid size provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
                throw new IllegalArgumentException("New Size must be at least 1 GB.");
            }
        }
        else {
            if (existingMountPoint == null) {
                log.warn("Mountpoint {} not found for serverId: {} requested by user: {}", mountPointPath, serverId, AuthUtils.getUsername());
                throw new IllegalArgumentException("Mountpoint not found.");
            }
            if (newSize < (existingMountPoint.capacityInBytes() / (1024 * 1024 * 1024))) {
                log.warn("Invalid size provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
                throw new IllegalArgumentException("New Size could not be smaller then the old size.");
            }
        }

        logCreatedJob(actionName, serverId);

        jobService.linuxMountpointChange(serverId, actionName, mountPointPath, newSize, logicalName, volumeGroup);
    }


    @PostMapping("/create/" + LINUX_RHEL10_SERVER)
    public void linuxRhel10Server(@RequestBody final Map<String, Object> vars) {
        linuxServer(LINUX_RHEL10_SERVER, vars);
    }

    @PostMapping("/create/" + LINUX_ALMA10_SERVER)
    public void linuxAlma10Server(@RequestBody final Map<String, Object> vars) {
        linuxServer(LINUX_ALMA10_SERVER, vars);
    }

    @PostMapping("/create/" + LINUX_RHEL9_SERVER)
    public void linuxRhel9Server(@RequestBody final Map<String, Object> vars) {
        linuxServer(LINUX_RHEL9_SERVER, vars);
    }

    @PostMapping("/create/" + LINUX_ALMA9_SERVER)
    public void linuxAlma9Server(@RequestBody final Map<String, Object> vars) {
        linuxServer(LINUX_ALMA9_SERVER, vars);
    }

    private void linuxServer(final String action, final Map<String, Object> vars) {
        // Custom servers get to bypass our sanity checks
        if (Boolean.parseBoolean(vars.getOrDefault("linux_custom", "false").toString())) {
            jobService.linuxCustomServer(action, vars);
            logCreatedJob(action, -1L);
            return;
        }

        // Parse & validate extra variables
        var data = getAndCheckLinuxRhelVars(vars);
        boolean middlewareUser = false;

        // Check for permissions
        checkServerInstallCanUserEditAppservice(data.applicationServiceId());

        // RHEL/ALMA 10 only checks
        if (LINUX_RHEL10_SERVER.equals(action) || LINUX_ALMA10_SERVER.equals(action)) {
            var middlewareUserValue = vars.get("middleware_user");

            if (middlewareUserValue == null) {
                log.info("Middleware user not provided by user: {} to order a RHEL 10 server.", AuthUtils.getUsername());
                throw new MissingFormatArgumentException("Middleware user must be provided.");
            }

            if (!(middlewareUserValue instanceof Boolean)) {
                log.warn("Invalid middleware user value provided by user: {} to order a RHEL 10 server.", AuthUtils.getUsername());
                throw new IllegalArgumentException("Middleware user must be a boolean value.");
            }

            middlewareUser = (Boolean) middlewareUserValue;

            if (Objects.equals(data.categoryType, "DB") && middlewareUser) {
                log.info("Middleware user cannot be set for database servers by user: {} to order a RHEL 10 server.", AuthUtils.getUsername());
                throw new IllegalArgumentException("Middleware user cannot be set for database servers.");
            }
        }

        jobService.linuxServer(action,
                               data.fqdnBuildingBlocks(),
                               data.categoryType(),
                               data.serverTypeMap(),
                               data.applications(),
                               data.ram(),
                               data.cpu(),
                               data.networkGroupId(),
                               data.applicationServiceId(),
                               data.dbParams(),
                               data.nonPostgresReason(),
                               middlewareUser);
        logCreatedJob(action, -1L);
    }

    private linuxRecord getAndCheckLinuxRhelVars(Map<String, Object> awxExtraVars) {
        // Validate awxExtraVars
        Object fqdnObj = awxExtraVars.get("fqdn");
        Object categoryTypeObj = awxExtraVars.get("categoryType");
        Object serverTypeObj = awxExtraVars.get("serverType");
        Object applicationsObj = awxExtraVars.get("applications");
        Object ramObj = awxExtraVars.get("ram");
        Object cpuObj = awxExtraVars.get("cpu");
        Object networkGroupIdObj = awxExtraVars.get("network_group_id");
        Object applicationServiceIdObj = awxExtraVars.get("application_service_id");
        Object dbParamsObj = awxExtraVars.get("db_params");
        Object nonPostgresReasonObj = awxExtraVars.get("non_postgres_reason");

        if (fqdnObj == null
                || categoryTypeObj == null
                || ramObj == null
                || cpuObj == null
                || networkGroupIdObj == null
                || applicationServiceIdObj == null) {
            log.info("Not all needed parameter provided by user: {} to order a server.", AuthUtils.getUsername());
            throw new MissingFormatArgumentException("Not all needed parameter are provided.");
        }

        Map<?, ?> fqdnBuildingBlocks = requireFqdn(fqdnObj);
        Map<String, Map<?, ?>> dbParams = null;


        String categoryType = categoryTypeObj.toString();
        if ((categoryType.equals("DB") || categoryType.equals("Mixed")) && dbParamsObj == null) {
            log.info("DB Parameters not provided by user: {} to order a database server.", AuthUtils.getUsername());
            throw new MissingFormatArgumentException("DB Parameters must be provided for database servers.");
        } else if (dbParamsObj != null) {
            dbParams = requireStringMapOfMap(dbParamsObj, "DB Parameters");
        }

        int ram = Integer.parseInt(ramObj.toString());
        int cpu = Integer.parseInt(cpuObj.toString());
        if (cpu < 1 || cpu > 8 || ram < 2 || ram > 64) {
            log.warn("Invalid CPU or RAM provided by user: {} for new RHEL10 Server Install", AuthUtils.getUsername());
            throw new IllegalArgumentException("CPU must be between 1 and 8, RAM must be between 2 and 64 GB.");
        }

        long applicationServiceId = Integer.parseInt(applicationServiceIdObj.toString());
        if (appserviceService.getVisibleAppservice(applicationServiceId) == null){
            throw new AccessDeniedException("You are not allowed to order a server for this application service.");
        }

        Map<?, ?> serverTypeMap = null;
        if (!categoryType.equals("Standard") && !categoryType.equals("App")) {
            serverTypeMap = requireMap(serverTypeObj, "Server type");
        }
        Set<LinuxServerApplication> applications = Set.of();
        if (categoryType.equals("App") || categoryType.equals("Mixed")) {
            applications = LinuxServerApplication.parseSelection(requireList(applicationsObj, "Applications"));
        }
        String nonPostgresReason = null;
        if (categoryType.equals("DB") || categoryType.equals("Mixed")) {
            if (!serverTypeMap.get("label").toString().contains("PostgreSQL")) {
                if (nonPostgresReasonObj == null) {
                    log.info("Non-Postgres reason not provided by user: {} to order a database server.", AuthUtils.getUsername());
                    throw new MissingFormatArgumentException("Non-Postgres reason must be provided for non-Postgres database servers.");
                } else {
                    nonPostgresReason = nonPostgresReasonObj.toString();
                    checkNonPostgresReason(nonPostgresReason);
                }
            }
        }

        long networkGroupId = Integer.parseInt(networkGroupIdObj.toString());
        if (!networkService.isAllowedNetworkGroupForAppservice(networkGroupId, applicationServiceId, categoryType.equals("DB"))) {
            throw new AccessDeniedException("You are not allowed to order a server for this combination of application service and network group.");
        }
        return new linuxRecord(fqdnBuildingBlocks, dbParams, categoryType, ram, cpu, applicationServiceId, serverTypeMap, applications, nonPostgresReason, networkGroupId);
    }

    private record linuxRecord(Map<?,?> fqdnBuildingBlocks,
                               Map<String, Map<?,?>> dbParams,
                               String categoryType,
                               int ram, int cpu,
                               long applicationServiceId,
                               Map<?,?> serverTypeMap,
                               Set<LinuxServerApplication> applications,
                               String nonPostgresReason,
                               long networkGroupId) {
    }

    // -----------------------------------------------------------------------------------------------------------------
    // WINDOWS JOBs
    // -----------------------------------------------------------------------------------------------------------------
    @PostMapping("/create/" + WINDOWS_DELETE_SERVER)
    public void windowsDeleteServer(@RequestParam(name = "serverId") final Long serverId,
                                    @RequestBody final Map<String, Object> awxExtraVars) {
        if (!serverService.canUserEditServer(serverId)) {
            logTriedToCreateJob(WINDOWS_DELETE_SERVER, serverId);
            throw new AccessDeniedException("You are not allowed to create a job for this server.");
        }

        Instant scheduleTime = parseOptionalScheduleTime(awxExtraVars.get("scheduleTime"));

        logCreatedJob(WINDOWS_DELETE_SERVER, serverId);
        jobService.windowsDeleteServer(serverId, WINDOWS_DELETE_SERVER, scheduleTime);

    }

    @PostMapping("/create/" + WINDOWS_TEMP_ADMIN)
    public void windowsTempAdmin(@RequestParam(name = "serverId") final Long serverId,
                                 @RequestBody final Map<String, Object> awxExtraVars) {
        if (!serverService.canUserEditServer(serverId)) {
            logTriedToCreateJob(WINDOWS_TEMP_ADMIN, serverId);
            throw new AccessDeniedException("You are not allowed to create a job for this server.");
        }

        Object otherUsernameObj = awxExtraVars.get("other_username");

        String otherUsername = null;
        if (otherUsernameObj != null) {
            otherUsername = otherUsernameObj.toString().trim();
            if (otherUsername.isBlank() || !otherUsername.matches("^[a-zA-Z0-9][a-zA-Z0-9-_.]*$")) {
                log.info("Invalid other username provided by user: {} for serverId: {} for job {}",
                        AuthUtils.getUsername(), serverId, LINUX_TEMP_ROOT);
                throw new IllegalArgumentException("Provided Username is invalid.");
            }
        }

        logCreatedJob(WINDOWS_TEMP_ADMIN, serverId);
        jobService.windowsTempAdminOneServerOnly(serverId, WINDOWS_TEMP_ADMIN, otherUsername);
    }

    @PostMapping({"/create/" + WINDOWS_PARTITION_CHANGE, "/create/" + WINDOWS_DISK_UPGRADE})
    public void windowsPartitionChange(@RequestParam(name = "serverId") final Long serverId,
                                       @RequestBody final Map<String, Object> awxExtraVars) {

        // 1. Validate awxExtraVars
        Object partitionObj = awxExtraVars.get("partition");
        Object newSizeObj = awxExtraVars.get("newSize");

        if (partitionObj == null || newSizeObj == null) {
            log.info("Partition or new Size for the Partition is not provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new MissingFormatArgumentException("Partition and new size must be provided.");
        }

        String partition = partitionObj.toString();
        int newSize = Integer.parseInt(newSizeObj.toString());

        // Action Name dynamisch anhand der Größe bestimmen
        String actionName = newSize > 2000 ? WINDOWS_DISK_UPGRADE : WINDOWS_PARTITION_CHANGE;

        // 2. Rechteprüfung
        if (!serverService.canUserEditServer(serverId)) {
            logTriedToCreateJob(actionName, serverId);
            throw new AccessDeniedException("You are not allowed to create a job for this server.");
        }

        // 3. Partition Prüfungen
        MountPointDTO existingPartition = mountPointService.getMountPointByServerIdAndPath(serverId, partition);
        if (existingPartition == null) {
            log.warn("Partition {} not found for serverId: {} requested by user: {}", partition, serverId, AuthUtils.getUsername());
            throw new IllegalArgumentException("Partition not found.");
        }
        if (!Boolean.TRUE.equals(existingPartition.editable())) {
            log.warn("User {} tried to change non-editable partition {} for serverId: {}", AuthUtils.getUsername(), partition, serverId);
            throw new AccessDeniedException("This partition is not editable and cannot be changed.");
        }

        long minFreeBytes = 2L * 1024 * 1024 * 1024; // 2 GB in Bytes
        if (existingPartition.freeSpaceInBytes() == null || existingPartition.freeSpaceInBytes() < minFreeBytes) {
            log.warn("Not enough free space on partition {} for serverId: {}. User: {}", partition, serverId, AuthUtils.getUsername());
            throw new IllegalArgumentException("There must be at least 2 GB of free space on the partition to initiate a change.");
        }

        long currentCapacityGb = existingPartition.capacityInBytes() / (1024 * 1024 * 1024);
        if (newSize <= currentCapacityGb) {
            log.warn("Invalid size provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new IllegalArgumentException("New Size must be greater than current size.");
        }

        if (!snapshotService.getSnapshotsByServerId(serverId).isEmpty()) {
            log.warn("Partition can't be changed with snapshot for serverId: {} by user: {}", AuthUtils.getUsername(), serverId);
            throw new AccessDeniedException("Can't change size of partition. Please remove the snapshot first and try it again.");
        }

        logCreatedJob(actionName, serverId);

        jobService.windowsPartitionChange(serverId, actionName, partition, newSize);
    }

    @PostMapping("/create/" + WINDOWS_MAINTENANCE_MODE)
    public void winMaintenaceMode(@RequestParam(name = "serverId") final Long serverId,
                                  @RequestBody final Map<String, Object> awxExtraVars) {
        if (!serverService.canUserEditServer(serverId)) {
            logTriedToCreateJob(WINDOWS_MAINTENANCE_MODE, serverId);
            throw new AccessDeniedException("You are not allowed to create a job for this server.");
        }

        // Validate awxExtraVars
        Object maintenanceModeEndObj = awxExtraVars.get("wartungsmodus_ende");

        if (maintenanceModeEndObj == null) {
            log.info("Maintenance Mode end date and time not provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new MissingFormatArgumentException("Maintenance Mode end date and time value must be provided.");
        }
        String maintenanceModeEnd = maintenanceModeEndObj.toString();
        DateTimeFormatter formatter = DateTimeFormatter.ofPattern("dd.MM.uuuu HH:mm:ss").withResolverStyle(ResolverStyle.STRICT);

        try {
            LocalDateTime.parse(maintenanceModeEnd, formatter);
        } catch (DateTimeParseException e) {
            log.info("Maintenance Mode end date and time not provided by user in the right format (DD.MM.YYYY HH:MM:SS): {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new IllegalArgumentException("Maintenance Mode end date and time value must be provided in right format.");
        }

        logCreatedJob(WINDOWS_MAINTENANCE_MODE, serverId);

        jobService.windowsMaintenaceMode(serverId, maintenanceModeEnd, WINDOWS_MAINTENANCE_MODE);
    }

    @PostMapping("/create/" + WINDOWS_MAINTENANCE_MODE_END)
    public void winMaintenaceModeEnd(@RequestParam(name = "serverId") final Long serverId) {
        if (!serverService.canUserEditServer(serverId)) {
            logTriedToCreateJob(WINDOWS_MAINTENANCE_MODE_END, serverId);
            throw new AccessDeniedException("You are not allowed to create a job for this server.");
        }

        logCreatedJob(WINDOWS_MAINTENANCE_MODE_END, serverId);
        jobService.windowsMaintenaceModeEnd(serverId, WINDOWS_MAINTENANCE_MODE_END);
    }

    // ==========================================
// WINDOWS SERVER 2025
// ==========================================
    @PostMapping("/create/" + WINDOWS_SERVER_2025)
    public void windowsServer2025(@RequestParam(name = "serverId") final Long serverId,
                                  @RequestBody final Map<String, Object> awxExtraVars) {
        // Validate awxExtraVars
        Object fqdnObj = awxExtraVars.get("fqdn");
        Object categoryTypeObj = awxExtraVars.get("categoryType");
        Object serverTypeObj = awxExtraVars.get("serverType");
        Object ramObj = awxExtraVars.get("ram");
        Object cpuObj = awxExtraVars.get("cpu");
        Object disksObj = awxExtraVars.get("disks");
        Object networkGroupIdObj = awxExtraVars.get("network_group_id");
        Object applicationServiceIdObj = awxExtraVars.get("application_service_id");
        Object osVersionObj = awxExtraVars.get("osVersion");
        Object nonPostgresReasonObj = awxExtraVars.get("non_postgres_reason");
        Object dbParamsObj = awxExtraVars.get("db_params");

        if (fqdnObj == null
                || categoryTypeObj == null
                || ramObj == null
                || cpuObj == null
                || disksObj == null
                || networkGroupIdObj == null
                || applicationServiceIdObj == null
                || osVersionObj == null) {
            log.info("Not all needed parameter provided by user: {} to order a server.", AuthUtils.getUsername());
            throw new MissingFormatArgumentException("Not all needed parameter are provided.");
        }

        Map<?, ?> fqdnBuildingBlocks = requireFqdn(fqdnObj);
        List<Map<String, Object>> disks = requireListOfMap(disksObj, "Disks");
        validateWinDiskSizes(disks);

        int ram = Integer.parseInt(ramObj.toString());
        int cpu = Integer.parseInt(cpuObj.toString());
        if (cpu < 1 || cpu > 8 || ram < 2 || ram > 64) {
            log.warn("Invalid CPU or RAM provided by user: {} for new Windows Server Install", AuthUtils.getUsername());
            throw new IllegalArgumentException("CPU must be between 1 and 8, RAM must be between 2 and 64 GB.");
        }

        String osVersion = osVersionObj.toString();
        // Prüft, ob die Version zu Windows 2025 passt (als String oder Enum-Wert)
        if (!osVersion.equals("Windows Server 2025") && !osVersion.equals("WIN2025")) {
            log.warn("Invalid OS Version provided by user: {} for new Windows Server 2025 Install", AuthUtils.getUsername());
            throw new IllegalArgumentException("OS Version is invalid for this endpoint.");
        }

        String categoryType = categoryTypeObj.toString();
        String nonPostgresReason = null;
        Map<?, ?> serverTypeMap = null;
        if (!categoryType.equals("Standard")) {
            serverTypeMap = requireMap(serverTypeObj, "Server Type");
        }
        if (categoryType.equals("DB")) {
            if (nonPostgresReasonObj == null) {
                log.info("Non-Postgres reason not provided by user: {} to order a database server.", AuthUtils.getUsername());
                throw new MissingFormatArgumentException("Non-Postgres reason must be provided for non-Postgres database servers.");
            } else {
                nonPostgresReason = nonPostgresReasonObj.toString();
                checkNonPostgresReason(nonPostgresReason);
            }
        }
        Map<String, Map<?, ?>> dbParams = null;
        if ((categoryType.equals("DB") || categoryType.equals("Mixed")) && dbParamsObj == null) {
            log.info("DB Parameters not provided by user: {} to order a database server.", AuthUtils.getUsername());
            throw new MissingFormatArgumentException("DB Parameters must be provided for database servers.");
        } else if (dbParamsObj != null) {
            dbParams = requireStringMapOfMap(dbParamsObj, "DB Parameters");
        }
        validateMssqlOsVersion(osVersion, serverTypeMap, dbParams);

        long applicationServiceId = Integer.parseInt(applicationServiceIdObj.toString());
        checkServerInstallCanUserEditAppservice(applicationServiceId);

        long networkGroupId = Integer.parseInt(networkGroupIdObj.toString());
        if (!networkService.isAllowedNetworkGroupForAppservice(networkGroupId, applicationServiceId, categoryTypeObj.toString().equals("DB"))) {
            throw new AccessDeniedException("You are not allowed to order a server for this combination of application service and network group.");
        }

        // Übergabe der spezifischen WINDOWS_SERVER_2025 Konstante an den Service
        jobService.windowsServer(fqdnBuildingBlocks, serverTypeMap, categoryType, ram, cpu,
                disks, networkGroupId, applicationServiceId, osVersion, nonPostgresReason, dbParams, WINDOWS_SERVER_2025);
    }

    // ==========================================
// WINDOWS SERVER 2022
// ==========================================
    @PostMapping("/create/" + WINDOWS_SERVER_2022)
    public void windowsServer2022(@RequestParam(name = "serverId") final Long serverId,
                                  @RequestBody final Map<String, Object> awxExtraVars) {
        // Validate awxExtraVars
        Object fqdnObj = awxExtraVars.get("fqdn");
        Object categoryTypeObj = awxExtraVars.get("categoryType");
        Object serverTypeObj = awxExtraVars.get("serverType");
        Object ramObj = awxExtraVars.get("ram");
        Object cpuObj = awxExtraVars.get("cpu");
        Object disksObj = awxExtraVars.get("disks");
        Object networkGroupIdObj = awxExtraVars.get("network_group_id");
        Object applicationServiceIdObj = awxExtraVars.get("application_service_id");
        Object osVersionObj = awxExtraVars.get("osVersion");
        Object nonPostgresReasonObj = awxExtraVars.get("non_postgres_reason");
        Object dbParamsObj = awxExtraVars.get("db_params");

        if (fqdnObj == null
                || categoryTypeObj == null
                || ramObj == null
                || cpuObj == null
                || disksObj == null
                || networkGroupIdObj == null
                || applicationServiceIdObj == null
                || osVersionObj == null) {
            log.info("Not all needed parameter provided by user: {} to order a server.", AuthUtils.getUsername());
            throw new MissingFormatArgumentException("Not all needed parameter are provided.");
        }

        Map<?, ?> fqdnBuildingBlocks = requireFqdn(fqdnObj);
        List<Map<String, Object>> disks = requireListOfMap(disksObj, "Disks");
        validateWinDiskSizes(disks);

        int ram = Integer.parseInt(ramObj.toString());
        int cpu = Integer.parseInt(cpuObj.toString());
        if (cpu < 1 || cpu > 8 || ram < 2 || ram > 64) {
            log.warn("Invalid CPU or RAM provided by user: {} for new Windows Server Install", AuthUtils.getUsername());
            throw new IllegalArgumentException("CPU must be between 1 and 8, RAM must be between 2 and 64 GB.");
        }

        String osVersion = osVersionObj.toString();
        // Prüft, ob die Version zu Windows 2022 passt (als String oder Enum-Wert)
        if (!osVersion.equals("Windows Server 2022") && !osVersion.equals("WIN2022")) {
            log.warn("Invalid OS Version provided by user: {} for new Windows Server 2022 Install", AuthUtils.getUsername());
            throw new IllegalArgumentException("OS Version is invalid for this endpoint.");
        }

        String categoryType = categoryTypeObj.toString();
        String nonPostgresReason = null;
        Map<?, ?> serverTypeMap = null;
        if (!categoryType.equals("Standard")) {
            serverTypeMap = requireMap(serverTypeObj, "Server Type");
        }
        if (categoryType.equals("DB")) {
            if (nonPostgresReasonObj == null) {
                log.info("Non-Postgres reason not provided by user: {} to order a database server.", AuthUtils.getUsername());
                throw new MissingFormatArgumentException("Non-Postgres reason must be provided for non-Postgres database servers.");
            } else {
                nonPostgresReason = nonPostgresReasonObj.toString();
                checkNonPostgresReason(nonPostgresReason);
            }
        }
        Map<String, Map<?, ?>> dbParams = null;
        if ((categoryType.equals("DB") || categoryType.equals("Mixed")) && dbParamsObj == null) {
            log.info("DB Parameters not provided by user: {} to order a database server.", AuthUtils.getUsername());
            throw new MissingFormatArgumentException("DB Parameters must be provided for database servers.");
        } else if (dbParamsObj != null) {
            dbParams = requireStringMapOfMap(dbParamsObj, "DB Parameters");
        }
        validateMssqlOsVersion(osVersion, serverTypeMap, dbParams);

        long applicationServiceId = Integer.parseInt(applicationServiceIdObj.toString());
        checkServerInstallCanUserEditAppservice(applicationServiceId);

        long networkGroupId = Integer.parseInt(networkGroupIdObj.toString());
        if (!networkService.isAllowedNetworkGroupForAppservice(networkGroupId, applicationServiceId, categoryTypeObj.toString().equals("DB"))) {
            throw new AccessDeniedException("You are not allowed to order a server for this combination of application service and network group.");
        }

        // Übergabe der spezifischen WINDOWS_SERVER_2022 Konstante an den Service
        jobService.windowsServer(fqdnBuildingBlocks, serverTypeMap, categoryType, ram, cpu,
                disks, networkGroupId, applicationServiceId, osVersion, nonPostgresReason, dbParams, WINDOWS_SERVER_2022);
    }

    // -----------------------------------------------------------------------------------------------------------------
    // DB JOBs
    // -----------------------------------------------------------------------------------------------------------------
    @PostMapping("/create/" + DB_ORACLE_CREATE_BACKUP)
    public void createOracleBackup(@RequestParam(name = "serverId") final Long serverId,
                                   @RequestBody final Map<String, Object> awxExtraVars) {
        if (!serverService.canUserEditServer(serverId)) {
            logTriedToCreateJob(DB_ORACLE_CREATE_BACKUP, serverId);
            throw new AccessDeniedException("You are not allowed to create a job for this server.");
        }

        ServerFullDTO server = serverService.getServerById(serverId);
        if (server.roleOracle() != true) {
            log.warn("User: {} tried to create an Oracle backup job for non-Oracle serverId: {}", AuthUtils.getUsername(), serverId);
            throw new IllegalArgumentException("Server is not an Oracle server.");
        }

        Object flagObj = awxExtraVars.get("flag");
        if (flagObj == null) {
            log.info("Flag value not provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new MissingFormatArgumentException("Flag value must be provided.");
        }
        List<String> allowedFlags = List.of("inkrementelle_Sicherung", "volle_Sicherung"); //"offline_Sicherung");
        String flag = flagObj.toString();
        if (!allowedFlags.contains(flag)) {
            log.warn("Invalid flag value provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new IllegalArgumentException("Flag value is invalid.");
        }

        logCreatedJob(DB_ORACLE_CREATE_BACKUP, serverId);
        jobService.createOracleBackup(serverId, flag, DB_ORACLE_CREATE_BACKUP);
    }

    // -----------------------------------------------------------------------------------------------------------------
    // ANSIBLE JOBs
    // -----------------------------------------------------------------------------------------------------------------
    @PostMapping("/create/" + ANSIBLE_USER_ADD)
    public void ansibleUserAdd(@RequestParam(name = "serverId") final Long serverId,
                               @RequestBody final Map<String, Object> awxExtraVars) {

        final AnsibleUserAddDTO dto = AnsibleUserAddDTO.fromMap(awxExtraVars, ANSIBLE_USER_ADD);

        // check for each server if user has permission
        for (final Long srvId : dto.getServerIds()) {
            if (!serverService.canUserEditServer(srvId)) {
                logTriedToCreateJob(ANSIBLE_USER_ADD, srvId);
                throw new AccessDeniedException("You are not allowed to create a job for server ID: " + srvId);
            }
        }

        for (final Long currentServerId : dto.getServerIds()) {
            logCreatedJob(ANSIBLE_USER_ADD, currentServerId);
            jobService.ansibleUserAdd(dto.getAccountName(), currentServerId, ANSIBLE_USER_ADD);
        }
    }

    @PostMapping("/create/" + ANSIBLE_USER_REMOVE)
    public void ansibleUserRemove(@RequestParam(name = "serverId") final Long serverId,
                                  @RequestBody final Map<String, Object> awxExtraVars) {
        Object account_nameObj = awxExtraVars.get("account_name");
        if (account_nameObj == null) {
            log.info("Account name or server IDs not provided by user: {} for job {}", AuthUtils.getUsername(), ANSIBLE_USER_REMOVE);
            throw new MissingFormatArgumentException("Account name and server IDs must be provided.");
        }

        String account_name = account_nameObj.toString();
        if (account_name.isBlank() || !account_name.matches("^svc-ans-[a-z0-9-]{1,12}$")) {
            log.info("Invalid account name provided by user: {} for job {}", AuthUtils.getUsername(), ANSIBLE_USER_REMOVE);
            throw new IllegalArgumentException("Account name is invalid.");
        }

        logCreatedJob(ANSIBLE_USER_REMOVE, serverId);
        jobService.ansibleUserRemove(account_name, ANSIBLE_USER_REMOVE);
    }

    // -----------------------------------------------------------------------------------------------------------------
    // AWX ORG/TEAM JOBs
    // -----------------------------------------------------------------------------------------------------------------
    private static final Pattern AWX_NAME_PATTERN = Pattern.compile("^[A-Za-z0-9._-]{1,64}$");
    private static final Pattern AWX_STATIC_USER_PATTERN = Pattern.compile("^[A-Za-z0-9._-]{1,64}$");
    private static final Pattern AWX_LDAP_GROUP_PATTERN = Pattern.compile("^[^\\p{Cntrl}{}]{1,512}$");

    @HasUserOrSpecialRole
    @PostMapping("/create/" + AWX_ORG_TEAM)
    public void awxEnsureOrg(@RequestBody final Map<String, Object> awxExtraVars) {
        final String orgOrTeam = requireNonBlankString(awxExtraVars.get("orgOrTeam"), "Org or team").trim();
        final String action = requireNonBlankString(awxExtraVars.get("action"), "Action").trim();
        final boolean isOrg = switch (orgOrTeam) {
            case "org" -> true;
            case "team" -> false;
            default -> throw new IllegalArgumentException("Org or team must be 'org' or 'team'.");
        };
        if (!List.of("create", "edit", "rename").contains(action)) {
            throw new IllegalArgumentException("Action must be 'create', 'edit' or 'rename'.");
        }

        final String name = requireAwxName(awxExtraVars.get("name"), isOrg ? "Organization name" : "Team name");
        final AwxOrgTeamService.AwxNameCheckDTO check = isOrg
                ? awxOrgTeamService.checkOrganization(name)
                : awxOrgTeamService.checkTeam(name);

        // Existing orgs/teams (edit, rename, or create of an existing name) may only be changed by their admins.
        if (!"create".equals(action) && !check.exists()) {
            throw new IllegalArgumentException((isOrg ? "Organization " : "Team ") + name + " does not exist.");
        }
        if (check.exists() && !check.allowed()) {
            logTriedToCreateJob(AWX_ORG_TEAM, null);
            throw new AccessDeniedException("You are not allowed to " + action + " this " + (isOrg ? "organization." : "team."));
        }

        if ("rename".equals(action)) {
            final String newName = requireAwxName(awxExtraVars.get("newName"), "New name");
            if (isOrg ? awxOrgTeamService.checkOrganization(newName).exists() : awxOrgTeamService.checkTeam(newName).exists()) {
                throw new IllegalArgumentException("The new name " + newName + " already exists.");
            }
            logCreatedJob(AWX_ORG_TEAM, null);
            if (isOrg) {
                jobService.awxRenameOrg(AWX_ORG_TEAM, name, newName);
            } else {
                jobService.awxRenameTeam(AWX_ORG_TEAM, name, newName);
            }
            return;
        }

        final List<String> staticMembers = requireAwxMembers(awxExtraVars.get("static"), AWX_STATIC_USER_PATTERN, "Static members");
        final List<String> ldapMembers = requireAwxMembers(awxExtraVars.get("ldap"), AWX_LDAP_GROUP_PATTERN, "LDAP groups");

        if (isOrg) {
            logCreatedJob(AWX_ORG_TEAM, null);
            jobService.awxCreateOrEditOrg(AWX_ORG_TEAM, name, staticMembers, ldapMembers, check.exists());
            return;
        }

        // A team belongs to an organization and the user must be admin of that organization.
        final String teamOrg = requireAwxName(awxExtraVars.get("organization"), "Organization name");
        final AwxOrgTeamService.AwxNameCheckDTO orgCheck = awxOrgTeamService.checkOrganization(teamOrg);
        if (!orgCheck.exists()) {
            throw new IllegalArgumentException("Organization " + teamOrg + " does not exist.");
        }
        if (!orgCheck.allowed()) {
            logTriedToCreateJob(AWX_ORG_TEAM, null);
            throw new AccessDeniedException("You are not allowed to manage teams of this organization.");
        }
        logCreatedJob(AWX_ORG_TEAM, null);
        jobService.awxCreateOrEditTeam(AWX_ORG_TEAM, name, teamOrg, staticMembers, ldapMembers, check.exists());
    }

    private String requireAwxName(final Object nameObj, final String fieldName) {
        final String name = requireNonBlankString(nameObj, fieldName).trim();
        if (!AWX_NAME_PATTERN.matcher(name).matches()) {
            throw new IllegalArgumentException(fieldName + " is invalid.");
        }
        return name;
    }

    private List<String> requireAwxMembers(final Object listObj, final Pattern pattern, final String fieldName) {
        final List<String> result = new ArrayList<>();
        for (final Object item : requireList(listObj, fieldName)) {
            final String value = item == null ? "" : item.toString().trim();
            if (!pattern.matcher(value).matches()) {
                throw new IllegalArgumentException(fieldName + " contains an invalid entry.");
            }
            result.add(value);
        }
        return result;
    }

    // -----------------------------------------------------------------------------------------------------------------
    // Loadbalancer JOBs
    // -----------------------------------------------------------------------------------------------------------------

    @PostMapping("/create/" + LOADBALANCER_F5)
    public void createLoadbalancer(@RequestParam(name = "serverId") final Long serverId,
                                   @RequestBody final Map<String, Object> awxExtraVars) {
        if (!awxExtraVars.containsKey("appservice") || awxExtraVars.get("appservice") == null) {
            throw new MissingFormatArgumentException("Appservice must be provided.");
        }

        final Object appserviceObj = awxExtraVars.get("appservice");
        if (!(appserviceObj instanceof Map<?, ?> appserviceMap)) {
            throw new IllegalArgumentException("Appservice must be provided in the correct format.");
        }
        final Object appserviceIdObj = appserviceMap.get("id");
        if (appserviceIdObj == null) {
            throw new MissingFormatArgumentException("Appservice ID must be provided.");
        }

        final long appserviceId;
        try {
            appserviceId = Long.parseLong(appserviceIdObj.toString());
        } catch (NumberFormatException e) {
            throw new IllegalArgumentException("Appservice ID is invalid.");
        }

        if (appserviceService.getAppservice(appserviceId) == null) {
            throw new AccessDeniedException("You are not allowed to order a loadbalancer for this appservice.");
        }

        if (!awxExtraVars.containsKey("dns") || awxExtraVars.get("dns") == null) {
            throw new MissingFormatArgumentException("DNS entry must be provided.");
        }
        String dns = awxExtraVars.get("dns").toString();
        validateDnsEntry(dns);

        if (!awxExtraVars.containsKey("listener")) {
            throw new MissingFormatArgumentException("Listener configuration must be provided.");
        }
        List<Map<String, Object>> listenerList = requireListOfMap(awxExtraVars.get("listener"), "Listener configuration");
        if (listenerList.isEmpty()) {
            throw new IllegalArgumentException("At least one listener is required.");
        }
        Map<String, Object> listener = listenerList.getFirst();
        Object portObj = listener.get("port");
        if (portObj == null) {
            throw new IllegalArgumentException("Port must be provided.");
        }
        int port;
        try {
            port = Integer.parseInt(portObj.toString());
        } catch (NumberFormatException e) {
            throw new IllegalArgumentException("Port must be between 1 and 65535.");
        }
        if (port < 1 || port > 65535) {
            throw new IllegalArgumentException("Port must be between 1 and 65535.");
        }
        listener.put("port", port);
        Object listenerTypeObj = listener.get("listener_type");
        if (!(listenerTypeObj instanceof String listenerType)) {
            throw new IllegalArgumentException("Listener type must be provided.");
        }
        if (!List.of("http", "tcp", "fast-tcp").contains(listenerType)) {
            throw new IllegalArgumentException("Invalid listener type: " + listenerType);
        }

        if (!awxExtraVars.containsKey("server_pools")) {
            throw new MissingFormatArgumentException("Server pools configuration must be provided.");
        }
        List<Map<String, Object>> serverPools = requireListOfMap(awxExtraVars.get("server_pools"), "Server pools configuration");
        if (serverPools.isEmpty()) {
            throw new IllegalArgumentException("At least one server pool is required.");
        }
        Map<String, Object> serverPool = serverPools.getFirst();
        List<Map<String, Object>> memberList = requireListOfMap(serverPool.get("member"), "Server member");
        if (memberList.isEmpty()) {
            throw new IllegalArgumentException("At least one server member is required.");
        }
        for (Map<String, Object> member : memberList) {
            Object ipObj = member.get("ip");
            if (ipObj == null || ipObj.toString().isBlank()) {
                throw new IllegalArgumentException("Member IP is required.");
            }
            final String memberIp = ipObj.toString().trim();
            final List<Server> matchingServers = serverService.findServersByIpAddress(memberIp);
            if (matchingServers.isEmpty()) {
                throw new IllegalArgumentException("No server found for member IP: " + memberIp);
            }
            for (Server matchingServer : matchingServers) {
                if (!serverService.canUserEditServer(matchingServer.getId())) {
                    logTriedToCreateJob(LOADBALANCER_F5, matchingServer.getId());
                    throw new AccessDeniedException("You are not allowed to create a job for all selected member servers.");
                }
            }

            List<?> memberPorts = requireList(member.get("ports"), "Member ports");
            if (memberPorts.isEmpty()) {
                throw new IllegalArgumentException("At least one member port is required.");
            }
            if (memberPorts.size() > 10) {
                throw new IllegalArgumentException("A member may have at most 10 ports.");
            }
            for (Object memberPortObj : memberPorts) {
                int memberPort;
                try {
                    memberPort = Integer.parseInt(memberPortObj.toString());
                } catch (NumberFormatException e) {
                    throw new IllegalArgumentException("Invalid port format: " + memberPortObj);
                }

                if (memberPort < 1 || memberPort > 65535) {
                    throw new IllegalArgumentException("Member port must be between 1 and 65535.");
                }
            }
        }
        Object lbModeObj = serverPool.get("loadbalancing_mode");
        if (!(lbModeObj instanceof String lbMode)) {
            throw new IllegalArgumentException("Invalid loadbalancing mode: " + lbModeObj);
        }
        if (!List.of("round-robin", "least-connections-member").contains(lbMode)) {
            throw new IllegalArgumentException("Invalid loadbalancing mode: " + lbMode);
        }

        List<?> monitors = serverPool.get("monitors") instanceof List<?> m ? m : List.of();
        if (monitors.isEmpty()) {
            throw new IllegalArgumentException("At least one monitor is required.");
        }
        Pattern monitorPathPattern = Pattern.compile("^/(?!/)[^?#\\s]*(?:\\?[^#\\s]*)?(?:#\\S*)?$");
        for (Object monitorObj : monitors) {
            if (monitorObj instanceof Map<?, ?> monitor) {
                String monitorType = monitor.get("type") != null ? monitor.get("type").toString() : "";
                if (!List.of("http", "https").contains(monitorType)) {
                    throw new IllegalArgumentException("Invalid monitor type: " + monitorType);
                }
                Object path = monitor.get("path");
                if (path == null || path.toString().isBlank()) {
                    throw new IllegalArgumentException("Monitor path is required.");
                }
                if (!monitorPathPattern.matcher(path.toString()).matches()) {
                    throw new IllegalArgumentException("Monitor path is invalid: " + path);
                }
                Object method = monitor.get("method");
                if (!List.of("GET", "HEAD", "OPTIONS").contains(method != null ? method.toString() : "")) {
                    throw new IllegalArgumentException("Invalid monitor method: " + method);
                }
                Object receiveString = monitor.get("receive_string");
                if (receiveString != null && receiveString.toString().length() > 255) {
                    throw new IllegalArgumentException("Monitor receive string must not exceed 255 characters.");
                }
            } else if (!(monitorObj instanceof String s && "tcp".equals(s))) {
                throw new IllegalArgumentException("Invalid monitor entry: " + monitorObj);
            }
        }

        if (jobRepository.existsActiveDnsCreation(LOADBALANCER_F5, dns)) {
            throw new IllegalArgumentException("An active job already reserves DNS name: " + dns);
        }

        logCreatedJob(LOADBALANCER_F5, serverId);
        jobService.loadbalancerF5(awxExtraVars, LOADBALANCER_F5);
    }

    @PostMapping("/create/" + LOADBALANCER_F5_CHANGE_POOL_MEMBERS)
    public void loadbalancerF5ChangePoolMembers(@RequestParam(name = "serverId") final Long serverId,
                                                @RequestBody final Map<String, Object> awxExtraVars) {
        Object lbVirtualServerIdObj = awxExtraVars.get("lb_virtual_server_id");
        if (lbVirtualServerIdObj == null) {
            throw new MissingFormatArgumentException("Loadbalancer ID must be provided.");
        }
        final long lbVirtualServerId;
        try {
            lbVirtualServerId = Long.parseLong(lbVirtualServerIdObj.toString());
        } catch (NumberFormatException e) {
            throw new IllegalArgumentException("Loadbalancer ID is invalid.");
        }

        if (!loadbalancerService.canUserEditLoadbalancer(lbVirtualServerId)) {
            logTriedToCreateJob(LOADBALANCER_F5_CHANGE_POOL_MEMBERS, serverId);
            throw new AccessDeniedException("You are not allowed to change pool members for this loadbalancer.");
        }

        Object poolNameObj = awxExtraVars.get("pool_name");
        if (poolNameObj == null || poolNameObj.toString().isBlank()) {
            throw new MissingFormatArgumentException("Pool name must be provided.");
        }
        String poolName = poolNameObj.toString().trim();

        final UnifiedLoadbalancer loadbalancer = loadbalancerService.getLoadbalancerById(lbVirtualServerId);
        if (loadbalancer.wafEnabled()) {
            logTriedToCreateJob(LOADBALANCER_F5_CHANGE_POOL_MEMBERS, serverId);
            throw new AccessDeniedException("Pool members cannot be changed for a loadbalancer with WAF enabled.");
        }
        final UnifiedLoadbalancerPoolDTO pool = loadbalancer.pools().stream()
                .filter(p -> poolName.equals(p.name()))
                .findFirst()
                .orElseThrow(() -> new IllegalArgumentException("Pool not found: " + poolName));
        if (isCapPool(pool)) {
            logTriedToCreateJob(LOADBALANCER_F5_CHANGE_POOL_MEMBERS, serverId);
            throw new AccessDeniedException("Pool members cannot be changed for a pool with CAP members.");
        }
        final boolean allMembersResolved = pool.members() != null
                && pool.members().stream().allMatch(this::memberMatchesServerInDb);
        if (!allMembersResolved) {
            logTriedToCreateJob(LOADBALANCER_F5_CHANGE_POOL_MEMBERS, serverId);
            throw new AccessDeniedException(
                    "Pool members cannot be changed because not all pool members are fully resolved (name and IP must match a known server).");
        }

        List<Map<String, Object>> addedList = awxExtraVars.get("added") != null
                ? requireListOfMap(awxExtraVars.get("added"), "Added members")
                : List.of();
        List<Map<String, Object>> removedList = awxExtraVars.get("removed") != null
                ? requireListOfMap(awxExtraVars.get("removed"), "Removed members")
                : List.of();

        if (addedList.isEmpty() && removedList.isEmpty()) {
            throw new IllegalArgumentException("At least one member change must be provided.");
        }
        if (addedList.size() > 50 || removedList.size() > 50) {
            throw new IllegalArgumentException("At most 50 members may be changed at once.");
        }

        for (Map<String, Object> added : addedList) {
            Object addedServerIdObj = added.get("server_id");
            Object portObj = added.get("port");
            if (addedServerIdObj == null || portObj == null) {
                throw new MissingFormatArgumentException("Server ID and port must be provided for added members.");
            }
            final long addedServerId;
            final int port;
            try {
                addedServerId = Long.parseLong(addedServerIdObj.toString());
                port = Integer.parseInt(portObj.toString());
            } catch (NumberFormatException e) {
                throw new IllegalArgumentException("Server ID and port must be valid numbers.");
            }
            if (port < 1 || port > 65535) {
                throw new IllegalArgumentException("Port must be between 1 and 65535.");
            }
            if (!serverService.canUserEditServer(addedServerId)) {
                logTriedToCreateJob(LOADBALANCER_F5_CHANGE_POOL_MEMBERS, addedServerId);
                throw new AccessDeniedException("You are not allowed to add one of the selected servers as a pool member.");
            }
        }

        for (Map<String, Object> removed : removedList) {
            Object ipObj = removed.get("ip");
            Object portObj = removed.get("port");
            if (ipObj == null || ipObj.toString().isBlank() || portObj == null) {
                throw new MissingFormatArgumentException("IP and port must be provided for removed members.");
            }
            try {
                Integer.parseInt(portObj.toString());
            } catch (NumberFormatException e) {
                throw new IllegalArgumentException("Port must be a valid number.");
            }
        }

        final long currentMemberCount = pool.members().size();
        final long removedMatchingCount = pool.members().stream()
                .filter(m -> removedList.stream().anyMatch(removed ->
                        m.ip() != null
                                && m.ip().equals(removed.get("ip").toString())
                                && m.port() == Integer.parseInt(removed.get("port").toString())))
                .count();
        final long remainingMemberCount = currentMemberCount - removedMatchingCount + addedList.size();
        if (remainingMemberCount < 1) {
            logTriedToCreateJob(LOADBALANCER_F5_CHANGE_POOL_MEMBERS, serverId);
            throw new IllegalArgumentException("At least one member must remain in the pool.");
        }

        logCreatedJob(LOADBALANCER_F5_CHANGE_POOL_MEMBERS, serverId);
        jobService.loadbalancerF5ChangePoolMembers(lbVirtualServerId, poolName, addedList, removedList, LOADBALANCER_F5_CHANGE_POOL_MEMBERS);
    }

    @PostMapping("/create/" + LOADBALANCER_F5_DELETE)
    public void loadbalancerF5Delete(@RequestParam(name = "serverId") final Long serverId,
                                     @RequestBody final Map<String, Object> awxExtraVars) {
        Object lbVirtualServerIdObj = awxExtraVars.get("lb_virtual_server_id");
        if (lbVirtualServerIdObj == null) {
            throw new MissingFormatArgumentException("Loadbalancer ID must be provided.");
        }
        final long lbVirtualServerId;
        try {
            lbVirtualServerId = Long.parseLong(lbVirtualServerIdObj.toString());
        } catch (NumberFormatException e) {
            throw new IllegalArgumentException("Loadbalancer ID is invalid.");
        }

        if (!loadbalancerService.canUserEditLoadbalancer(lbVirtualServerId)) {
            logTriedToCreateJob(LOADBALANCER_F5_DELETE, serverId);
            throw new AccessDeniedException("You are not allowed to delete this loadbalancer.");
        }

        final UnifiedLoadbalancer loadbalancer = loadbalancerService.getLoadbalancerById(lbVirtualServerId);
        if (loadbalancer.wafEnabled()) {
            logTriedToCreateJob(LOADBALANCER_F5_DELETE, serverId);
            throw new AccessDeniedException("A loadbalancer with WAF enabled cannot be deleted.");
        }

        logCreatedJob(LOADBALANCER_F5_DELETE, serverId);
        jobService.loadbalancerF5Delete(lbVirtualServerId, LOADBALANCER_F5_DELETE);
    }

    // Mirrors the CAP-Ingress port ranges used by the frontend (isCapPool in loadbalancerPool.ts)
    private static final List<int[]> CAP_PORT_RANGES = List.of(
            new int[]{32201, 32207},
            new int[]{32301, 32307},
            new int[]{32401, 32407}
    );

    private static boolean isCapPort(final int port) {
        return CAP_PORT_RANGES.stream().anyMatch(range -> port >= range[0] && port <= range[1]);
    }

    private boolean memberMatchesServerInDb(final UnifiedLoadbalancerMemberDTO member) {
        if (member.serverId() == null || member.serverName() == null || member.serverName().isBlank()
                || member.ip() == null || member.ip().isBlank()) {
            return false;
        }
        final Server server = serverService.findById(member.serverId()).orElse(null);
        if (server == null || !member.serverName().equals(server.getName())) {
            return false;
        }
        return serverService.findServersByIpAddress(member.ip()).stream()
                .anyMatch(s -> s.getId().equals(server.getId()));
    }

    private static boolean isCapPool(final UnifiedLoadbalancerPoolDTO pool) {
        final List<UnifiedLoadbalancerMemberDTO> members = pool.members();
        return members != null && !members.isEmpty()
                && members.stream().allMatch(m -> m.serverId() == null)
                && members.stream().allMatch(m -> isCapPort(m.port()));
    }

    // -----------------------------------------------------------------------------------------------------------------
    // Storage JOBs
    // -----------------------------------------------------------------------------------------------------------------


    @PostMapping("/create/" + STORAGE_MODIFY_NFS)
    public void storageModifyNfs(@RequestParam(name = "serverId") final Long serverId,
                                 @RequestBody final Map<String, Object> awxExtraVars) {
        handleStorageModifyShare(
                awxExtraVars,
                serverId,
                StorageType.NFS,
                "NFS",
                STORAGE_MODIFY_NFS
        );
    }

    @PostMapping("/create/" + STORAGE_MODIFY_CIFS)
    public void storageModifyCifs(@RequestParam(name = "serverId") final Long serverId,
                                  @RequestBody final Map<String, Object> awxExtraVars) {
        handleStorageModifyShare(
                awxExtraVars,
                serverId,
                StorageType.CIFS,
                "CIFS",
                STORAGE_MODIFY_CIFS
        );
    }

    private void handleStorageModifyShare(Map<String, Object> awxExtraVars,
                                          Long serverId,
                                          StorageType storageType,
                                          String storageLabel,
                                          String jobIdentifier) {
        Object storageUuidObj = awxExtraVars.get("uuid");
        Object newSizeObj = awxExtraVars.get("new_size");
        Object newSnapshotPercentObj = awxExtraVars.get("new_snapshot_percent");

        if (newSizeObj == null || newSnapshotPercentObj == null || storageUuidObj == null) {
            log.info("{} UUID, new size or new snapshot percentage not provided by user: {} for serverId: {}", storageLabel, AuthUtils.getUsername(), serverId);
            throw new MissingFormatArgumentException(storageLabel + " UUID, new size and new snapshot percentage must be provided.");
        }

        final UnifiedStorageItemDto storageItem;
        try {
            storageItem = unifiedStorageService.getUnifiedStorageItem(storageUuidObj.toString(), storageType);
        } catch (IllegalArgumentException e) {
            log.info("{} UUID provided by user: {} for serverId: {} is invalid.", storageLabel, AuthUtils.getUsername(), serverId);
            throw new IllegalArgumentException(storageLabel + " UUID is invalid.");
        }

        final int newSize;
        final int newSnapshotPercent;
        try {
            newSize = Integer.parseInt(newSizeObj.toString());
            newSnapshotPercent = Integer.parseInt(newSnapshotPercentObj.toString());
        } catch (NumberFormatException e) {
            log.warn("Invalid {} or {} provided by user: {} for serverId: {} for job {}",
                    "new size", "new snapshot percentage", AuthUtils.getUsername(), serverId, jobIdentifier);
            throw new IllegalArgumentException("The new size and new snapshot percentage must be whole numbers.");
        }

        if (!isEditableStorageCategoryNfsCifs(storageType, storageItem.getStorageCategory())) {
            logTriedToCreateJob(jobIdentifier, null);
            throw new AccessDeniedException("You are not allowed to create a job for this " + storageLabel + " share.");
        }

        if (!unifiedStorageService.canUserEditStorage(storageItem.getUuid(), storageType)) {
            logTriedToCreateJob(jobIdentifier, null);
            throw new AccessDeniedException("You are not allowed to create a job for this " + storageLabel + " share.");
        }

        long oldSize = storageItem.getSize() / (1024 * 1024 * 1024);
        long spaceLogicalUsed = storageItem.getSpaceLogicalUsed() == null ? 0L : storageItem.getSpaceLogicalUsed();
        long spaceSnapshotUsed = storageItem.getSpaceSnapshotUsed() == null ? 0L : storageItem.getSpaceSnapshotUsed();
        long spaceLogicalUsedByAfs = storageItem.getSpaceLogicalUsedByAfs() == null ? 0L : storageItem.getSpaceLogicalUsedByAfs();
        if (newSize < 1 || newSize > 2048 ||
                (newSize < oldSize && (
                        spaceLogicalUsed > newSize * 1024L * 1024L * 1024L ||
                                spaceSnapshotUsed > newSize * 1024L * 1024L * 1024L ||
                                spaceLogicalUsedByAfs > newSize * 1024L * 1024L * 1024L)) ||
                newSize > ((3L * oldSize + 1L) / 2L)) {
            log.warn("Invalid new size provided by user: {} for serverId: {} for job {}", AuthUtils.getUsername(), serverId, jobIdentifier);
            throw new IllegalArgumentException("New size must be between 1 and 2048 GB, and can only be smaller than the old size if the used size including snapshots and AFS is smaller than the new size, and can only be bigger than the old size with max 50%.");
        }

        if (newSnapshotPercent < 0 || newSnapshotPercent > 60) {
            log.warn("Invalid new snapshot percentage provided by user: {} for serverId: {} for job {}", AuthUtils.getUsername(), serverId, jobIdentifier);
            throw new IllegalArgumentException("New snapshot percentage must be between 0 and 60.");
        }

        logCreatedJob(jobIdentifier, serverId);
        if (storageType == StorageType.NFS) {
            jobService.storageModifyNfs(storageItem, newSize, newSnapshotPercent);
        } else {
            jobService.storageModifyCifs(storageItem, newSize, newSnapshotPercent);
        }
    }

    @PostMapping("/create/" + STORAGE_CREATE_SNAPSHOT_NFS)
    public void storageCreateSnapshotNfs(@RequestParam(name = "serverId") final Long serverId,
                                         @RequestBody final Map<String, Object> awxExtraVars) {
        handleStorageCreateSnapshotShare(
                awxExtraVars,
                serverId,
                StorageType.NFS,
                "NFS",
                STORAGE_CREATE_SNAPSHOT_NFS
        );
    }

    @PostMapping("/create/" + STORAGE_CREATE_SNAPSHOT_CIFS)
    public void storageCreateSnapshotCifs(@RequestParam(name = "serverId") final Long serverId,
                                          @RequestBody final Map<String, Object> awxExtraVars) {
        handleStorageCreateSnapshotShare(
                awxExtraVars,
                serverId,
                StorageType.CIFS,
                "CIFS",
                STORAGE_CREATE_SNAPSHOT_CIFS
        );
    }

    private void handleStorageCreateSnapshotShare(Map<String, Object> awxExtraVars,
                                                  Long serverId,
                                                  StorageType storageType,
                                                  String storageLabel,
                                                  String jobIdentifier) {
        Object storageUuidObj = awxExtraVars.get("uuid");
        Object descriptionObj = awxExtraVars.get("description");

        if (storageUuidObj == null || descriptionObj == null) {
            log.info("{} UUID or description not provided by user: {} for serverId: {}", storageLabel, AuthUtils.getUsername(), serverId);
            throw new MissingFormatArgumentException(storageLabel + " UUID and description must be provided.");
        }

        String description = descriptionObj.toString();
        if (!description.matches("^[a-z0-9]{3,20}$")) {
            log.info("Invalid description provided by user: {} for serverId: {} for job {}", AuthUtils.getUsername(), serverId, jobIdentifier);
            throw new IllegalArgumentException("Description must be 3 to 20 characters (only a-z and 0-9).");
        }

        final UnifiedStorageItemDto storageItem;
        try {
            storageItem = unifiedStorageService.getUnifiedStorageItem(storageUuidObj.toString(), storageType);
        } catch (IllegalArgumentException e) {
            log.info("{} UUID provided by user: {} for serverId: {} is invalid.", storageLabel, AuthUtils.getUsername(), serverId);
            throw new IllegalArgumentException(storageLabel + " UUID is invalid.");
        }

        if (!isEditableStorageCategoryNfsCifs(storageType, storageItem.getStorageCategory())) {
            logTriedToCreateJob(jobIdentifier, null);
            throw new AccessDeniedException("You are not allowed to create a job for this " + storageLabel + " share.");
        }

        if (!unifiedStorageService.canUserEditStorage(storageItem.getUuid(), storageType)) {
            logTriedToCreateJob(jobIdentifier, null);
            throw new AccessDeniedException("You are not allowed to create a job for this " + storageLabel + " share.");
        }

        logCreatedJob(jobIdentifier, serverId);
        if (storageType == StorageType.NFS) {
            jobService.storageCreateSnapshotNfs(storageItem, description);
        } else {
            jobService.storageCreateSnapshotCifs(storageItem, description);
        }
    }

    @PostMapping("/create/" + STORAGE_DELETE_SNAPSHOT_NFS)
    public void storageDeleteSnapshotNfs(@RequestParam(name = "serverId") final Long serverId,
                                         @RequestBody final Map<String, Object> awxExtraVars) {
        handleStorageDeleteSnapshotShare(
                awxExtraVars,
                serverId,
                StorageType.NFS,
                "NFS",
                STORAGE_DELETE_SNAPSHOT_NFS
        );
    }

    @PostMapping("/create/" + STORAGE_DELETE_SNAPSHOT_CIFS)
    public void storageDeleteSnapshotCifs(@RequestParam(name = "serverId") final Long serverId,
                                          @RequestBody final Map<String, Object> awxExtraVars) {
        handleStorageDeleteSnapshotShare(
                awxExtraVars,
                serverId,
                StorageType.CIFS,
                "CIFS",
                STORAGE_DELETE_SNAPSHOT_CIFS
        );
    }

    private void handleStorageDeleteSnapshotShare(Map<String, Object> awxExtraVars,
                                                  Long serverId,
                                                  StorageType storageType,
                                                  String storageLabel,
                                                  String jobIdentifier) {
        final String snapshotNameRegex = "^[a-z0-9_.-]{3,60}$";
        Object storageUuidObj = awxExtraVars.get("uuid");
        Object snapshotNameObj = awxExtraVars.get("snapshotName");

        if (storageUuidObj == null || snapshotNameObj == null) {
            log.info("{} UUID or snapshotName not provided by user: {} for serverId: {}", storageLabel, AuthUtils.getUsername(), serverId);
            throw new MissingFormatArgumentException(storageLabel + " UUID and snapshotName must be provided.");
        }

        String snapshotName = snapshotNameObj.toString();
        if (!snapshotName.matches(snapshotNameRegex)) {
            log.info("Invalid snapshotName provided by user: {} for serverId: {} for job {}", AuthUtils.getUsername(), serverId, jobIdentifier);
            throw new IllegalArgumentException("Snapshot name must be 3 to 60 characters (only a-z and 0-9 or ._-).");
        }

        final UnifiedStorageItemDto storageItem;
        try {
            storageItem = unifiedStorageService.getUnifiedStorageItem(storageUuidObj.toString(), storageType);
        } catch (IllegalArgumentException e) {
            log.info("{} UUID provided by user: {} for serverId: {} is invalid.", storageLabel, AuthUtils.getUsername(), serverId);
            throw new IllegalArgumentException(storageLabel + " UUID is invalid.");
        }

        if (!isEditableStorageCategoryNfsCifs(storageType, storageItem.getStorageCategory())) {
            logTriedToCreateJob(jobIdentifier, null);
            throw new AccessDeniedException("You are not allowed to create a job for this " + storageLabel + " share.");
        }

        if (!unifiedStorageService.canUserEditStorage(storageItem.getUuid(), storageType)) {
            logTriedToCreateJob(jobIdentifier, null);
            throw new AccessDeniedException("You are not allowed to create a job for this " + storageLabel + " share.");
        }

        logCreatedJob(jobIdentifier, serverId);
        if (storageType == StorageType.NFS) {
            jobService.storageDeleteSnapshotNfs(storageItem, snapshotName);
        } else {
            jobService.storageDeleteSnapshotCifs(storageItem, snapshotName);
        }
    }

    @PostMapping("/create/" + STORAGE_CHANGE_SNAPSHOT_POLICY_NFS)
    public void storageChangeSnapshotPolicyNfs(@RequestParam(name = "serverId") final Long serverId,
                                               @RequestBody final Map<String, Object> awxExtraVars) {
        handleStorageChangeSnapshotPolicyShare(
                awxExtraVars,
                serverId,
                StorageType.NFS,
                "NFS",
                STORAGE_CHANGE_SNAPSHOT_POLICY_NFS
        );
    }

    @PostMapping("/create/" + STORAGE_CHANGE_SNAPSHOT_POLICY_CIFS)
    public void storageChangeSnapshotPolicyCifs(@RequestParam(name = "serverId") final Long serverId,
                                                @RequestBody final Map<String, Object> awxExtraVars) {
        handleStorageChangeSnapshotPolicyShare(
                awxExtraVars,
                serverId,
                StorageType.CIFS,
                "CIFS",
                STORAGE_CHANGE_SNAPSHOT_POLICY_CIFS
        );
    }

    @PostMapping("/create/" + STORAGE_CHANGE_NFS_EXPORT_POLICY)
    public void storageChangeNfsExportPolicy(@RequestParam(name = "serverId") final Long serverId,
                                             @RequestBody final Map<String, Object> awxExtraVars) {
        Object storageUuidObj = awxExtraVars.get("uuid");
        Object fqdnObj = awxExtraVars.get("fqdn");
        Object permissionObj = awxExtraVars.get("permission");

        if (storageUuidObj == null || fqdnObj == null || permissionObj == null) {
            log.info("NFS UUID, fqdn or permission not provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new MissingFormatArgumentException("NFS UUID, fqdn and permission must be provided.");
        }

        String fqdn = fqdnObj.toString();
        String permission = permissionObj.toString();

        if (fqdn.isBlank()) {
            log.info("FQDN is blank provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new IllegalArgumentException("FQDN must not be blank.");
        }

        if (!permission.equals("rw") && !permission.equals("ro")) {
            throw new IllegalArgumentException("Permission must be either 'rw' or 'ro'.");
        }

        final UnifiedStorageItemDto storageItem;
        try {
            storageItem = unifiedStorageService.getUnifiedStorageItem(storageUuidObj.toString(), StorageType.NFS);
        } catch (IllegalArgumentException e) {
            log.info("NFS UUID provided by user: {} for serverId: {} is invalid.", AuthUtils.getUsername(), serverId);
            throw new IllegalArgumentException("NFS UUID is invalid.");
        }

        if (!isEditableStorageCategoryNfsCifs(StorageType.NFS, storageItem.getStorageCategory())) {
            logTriedToCreateJob(STORAGE_CHANGE_NFS_EXPORT_POLICY, null);
            throw new AccessDeniedException("You are not allowed to create a job for this NFS share.");
        }

        if (!unifiedStorageService.canUserEditStorage(storageItem.getUuid(), StorageType.NFS)) {
            logTriedToCreateJob(STORAGE_CHANGE_NFS_EXPORT_POLICY, null);
            throw new AccessDeniedException("You are not allowed to create a job for this NFS share.");
        }

        boolean fqdnAlreadyInExportPolicy = storageItem.getNfs_export_policy() != null
                && storageItem.getNfs_export_policy().getOntapExportPolicyRules() != null
                && storageItem.getNfs_export_policy().getOntapExportPolicyRules().stream()
                .anyMatch(rule -> rule.getClients() != null && rule.getClients().contains(fqdn));
        if (!fqdnAlreadyInExportPolicy) {
            log.info("FQDN provided by user: {} for serverId: {} is not part of the existing export policy.", AuthUtils.getUsername(), serverId);
            throw new IllegalArgumentException("FQDN is not part of the existing export policy.");
        }

        logCreatedJob(STORAGE_CHANGE_NFS_EXPORT_POLICY, serverId);
        jobService.storageChangeNfsExportPolicy(storageItem, fqdn, permission);
    }

    @PostMapping("/create/" + STORAGE_CHANGE_CIFS_PERMISSIONS)
    public void storageChangeCifsPermissions(@RequestParam(name = "serverId") final Long serverId,
                                             @RequestBody final Map<String, Object> awxExtraVars) {
        Object storageUuidObj = awxExtraVars.get("uuid");
        Object adObj = awxExtraVars.get("ad");
        Object permissionObj = awxExtraVars.get("permission");

        if (storageUuidObj == null || adObj == null || permissionObj == null) {
            log.info("CIFS UUID, ad or permission not provided by user: {} for serverId: {}",
                    AuthUtils.getUsername(), serverId);
            throw new MissingFormatArgumentException("CIFS UUID, ad and permission must be provided.");
        }

        String ad = adObj.toString();
        String permission = permissionObj.toString();

        if (ad.isBlank()) {
            log.info("AD object is blank provided by user: {} for serverId: {}", AuthUtils.getUsername(), serverId);
            throw new IllegalArgumentException("AD object must not be blank.");
        }

        if (!List.of("full_control", "change", "read", "no_access").contains(permission)) {
            log.info("Invalid permission provided by user: {} for serverId: {} for job {}",
                    AuthUtils.getUsername(), serverId, STORAGE_CHANGE_CIFS_PERMISSIONS);
            throw new IllegalArgumentException("Permission must be one of: full_control, change, read, no_access.");
        }

        final UnifiedStorageItemDto storageItem;
        try {
            storageItem = unifiedStorageService.getUnifiedStorageItem(storageUuidObj.toString(), StorageType.CIFS);
        } catch (IllegalArgumentException e) {
            log.info("CIFS UUID provided by user: {} for serverId: {} is invalid.", AuthUtils.getUsername(), serverId);
            throw new IllegalArgumentException("CIFS UUID is invalid.");
        }
        if (!isEditableStorageCategoryNfsCifs(StorageType.CIFS, storageItem.getStorageCategory())) {
            logTriedToCreateJob(STORAGE_CHANGE_CIFS_PERMISSIONS, null);
            throw new AccessDeniedException("You are not allowed to create a job for this CIFS share.");
        }

        if (storageItem.getCifs_share_acl_list() == null
                || storageItem.getCifs_share_acl_list().stream().noneMatch(acl -> ad.equals(acl.getUserOrGroup()))) {
            log.info("Provided AD '{}' is not part of CIFS ACL list for UUID {} by user {} (serverId: {})",
                    ad, storageItem.getUuid(), AuthUtils.getUsername(), serverId);
            throw new IllegalArgumentException("AD object is not part of the CIFS ACL list.");
        }

        if (!unifiedStorageService.canUserEditStorage(storageItem.getUuid(), StorageType.CIFS)) {
            logTriedToCreateJob(STORAGE_CHANGE_CIFS_PERMISSIONS, null);
            throw new AccessDeniedException("You are not allowed to create a job for this CIFS share.");
        }

        logCreatedJob(STORAGE_CHANGE_CIFS_PERMISSIONS, serverId);
        jobService.storageChangeCifsPermissions(storageItem, ad, permission);
    }

    private void handleStorageChangeSnapshotPolicyShare(Map<String, Object> awxExtraVars,
                                                        Long serverId,
                                                        StorageType storageType,
                                                        String storageLabel,
                                                        String jobIdentifier) {
        Object storageUuidObj = awxExtraVars.get("uuid");
        Object newPolicyObj = awxExtraVars.get("newPolicy");

        if (storageUuidObj == null || newPolicyObj == null) {
            log.info("{} UUID or newPolicy not provided by user: {} for serverId: {}", storageLabel, AuthUtils.getUsername(), serverId);
            throw new MissingFormatArgumentException(storageLabel + " UUID and newPolicy must be provided.");
        }

        String newPolicy = String.valueOf(newPolicyObj);
        if (!"none".equals(newPolicy) && !newPolicy.matches("dc[cn]-(6h|24h|24h4d|24h7d)")) {
            log.info("Invalid newPolicy provided by user: {} for serverId: {} for job {}", AuthUtils.getUsername(), serverId, jobIdentifier);
            throw new IllegalArgumentException("Snapshot policy must be a valid predefined value.");
        }

        final UnifiedStorageItemDto storageItem;
        try {
            storageItem = unifiedStorageService.getUnifiedStorageItem(storageUuidObj.toString(), storageType);
        } catch (IllegalArgumentException e) {
            log.info("{} UUID provided by user: {} for serverId: {} is invalid.", storageLabel, AuthUtils.getUsername(), serverId);
            throw new IllegalArgumentException(storageLabel + " UUID is invalid.");
        }

        if (!isEditableStorageCategoryNfsCifs(storageType, storageItem.getStorageCategory())) {
            logTriedToCreateJob(jobIdentifier, null);
            throw new AccessDeniedException("You are not allowed to create a job for this " + storageLabel + " share.");
        }

        if (!unifiedStorageService.canUserEditStorage(storageItem.getUuid(), storageType)) {
            logTriedToCreateJob(jobIdentifier, null);
            throw new AccessDeniedException("You are not allowed to create a job for this " + storageLabel + " share.");
        }

        logCreatedJob(jobIdentifier, serverId);
        if (storageType == StorageType.NFS) {
            jobService.storageChangeSnapshotPolicyNfs(storageItem, newPolicy);
        } else {
            jobService.storageChangeSnapshotPolicyCifs(storageItem, newPolicy);
        }
    }

    // ----
    // OPENSHIFT JOBs
    // ----

    @GetMapping("/namespace-name-available")
    public ResourceNameAvailabilityDTO namespaceNameAvailable(@RequestParam final String name,
                                                               @RequestParam final Long appserviceId) {
        final Appservice appservice = appserviceService.getAppservice(appserviceId);
        if (appservice == null || !appserviceService.canUserEditAppservice(appserviceId)) {
            throw new AccessDeniedException("You are not allowed to order an Openshift Namespace for this appservice.");
        }
        final String namespaceName = requireNamespaceName(name);
        final KubernetesCluster cluster = jobService.findOpenshiftClusterForAppservice(appservice);
        final boolean available = !isNamespaceNameUnavailable(namespaceName, cluster);
        return new ResourceNameAvailabilityDTO(available, available ? null
                : "Ein Namespace mit diesem Namen existiert im Zielcluster bereits oder ist bereits vorgemerkt.");
    }

    @PostMapping("/create/" + OPENSHIFT_NAMESPACE_ORDER)
    public void openshiftNamespaceOrder(@RequestParam(name = "serverId") final Long serverId,
                                        @RequestBody final Map<String, Object> awxExtraVars) {
        final Object appserviceIdObj = awxExtraVars.get("appserviceId");
        if (appserviceIdObj == null) {
            throw new MissingFormatArgumentException("Appservice ID must be provided.");
        }
        final long appserviceId;
        try {
            appserviceId = Long.parseLong(appserviceIdObj.toString());
        } catch (NumberFormatException e) {
            throw new IllegalArgumentException("Appservice ID is invalid.");
        }
        final Appservice appservice = appserviceService.getAppservice(appserviceId);
        if (appservice == null) {
            logTriedToCreateJob(OPENSHIFT_NAMESPACE_ORDER, serverId);
            throw new AccessDeniedException("You are not allowed to order an Openshift Namespace for this appservice.");
        }
        if (!appserviceService.canUserEditAppservice(appserviceId)) {
            logTriedToCreateJob(OPENSHIFT_NAMESPACE_ORDER, serverId);
            throw new AccessDeniedException("You are not allowed to order an Openshift Namespace for this appservice.");
        }

        final String namespaceName = requireNamespaceName(awxExtraVars.get("namespaceName"));

        final Object descriptionObj = awxExtraVars.get("description");
        final String description = descriptionObj != null ? descriptionObj.toString() : "";
        if (description.length() > 1024) {
            throw new IllegalArgumentException("Project description must be less than 1024 characters.");
        }

        final String nodeSelector = requireNonBlankString(awxExtraVars.get("nodeSelector"), "Node selector");
        if (!List.of("worker", "stargate", "holyplace").contains(nodeSelector)) {
            throw new IllegalArgumentException("Invalid node selector: " + nodeSelector);
        }

        final String ingress = requireNonBlankString(awxExtraVars.get("ingress"), "Ingress");
        if (!List.of("web2tier", "eai", "sysadm", "swvt", "monitor").contains(ingress)) {
            throw new IllegalArgumentException("Invalid ingress: " + ingress);
        }

        final String memoryLimit = requireNonBlankString(awxExtraVars.get("memoryLimit"), "Memory limit");
        validateMemoryLimit(memoryLimit);

        final Object pvLimitObj = awxExtraVars.get("pvLimit");
        if (pvLimitObj == null) {
            throw new MissingFormatArgumentException("Persistent volume limit must be provided.");
        }
        final int pvLimit;
        try {
            pvLimit = Integer.parseInt(pvLimitObj.toString());
        } catch (NumberFormatException e) {
            throw new IllegalArgumentException("Persistent volume limit is invalid.");
        }
        if (pvLimit < 0 || pvLimit > 9) {
            throw new IllegalArgumentException("Persistent volume limit must be between 0 and 9.");
        }

        final Object podLimitObj = awxExtraVars.get("podLimit");
        if (podLimitObj == null) {
            throw new MissingFormatArgumentException("Pod limit must be provided.");
        }
        final int podLimit;
        try {
            podLimit = Integer.parseInt(podLimitObj.toString());
        } catch (NumberFormatException e) {
            throw new IllegalArgumentException("Pod limit is invalid.");
        }
        if (podLimit < 2 || podLimit > 128) {
            throw new IllegalArgumentException("Pod limit must be between 2 and 128.");
        }

        final Object loggingObj = awxExtraVars.get("logging");
        final String logging = loggingObj != null ? loggingObj.toString() : "no";
        if (!List.of("no", "yes", "jsonparsing").contains(logging)) {
            throw new IllegalArgumentException("Invalid logging value: " + logging);
        }

        final Object quayOrgaObj = awxExtraVars.get("quayOrga");
        final String quayOrga = quayOrgaObj != null ? quayOrgaObj.toString() : "";
        if (!quayOrga.isBlank()) {
            if (quayOrga.length() > 1024) {
                throw new IllegalArgumentException("Quay Orga must be less than 1024 characters, or empty.");
            }
            if (!quayOrga.matches("^[a-z0-9-]+$")) {
                throw new IllegalArgumentException("Quay Orga contains invalid characters.");
            }
        }

        final KubernetesCluster cluster = jobService.findOpenshiftClusterForAppservice(appservice);
        if (isNamespaceNameUnavailable(namespaceName, cluster)) {
            throw new IllegalArgumentException(
                    "Namespace already exists or is reserved by an active job: " + namespaceName);
        }

        logCreatedJob(OPENSHIFT_NAMESPACE_ORDER, serverId);
        jobService.openshiftNamespaceOrder(awxExtraVars, OPENSHIFT_NAMESPACE_ORDER, appservice, cluster);
    }

    private boolean isNamespaceNameUnavailable(final String namespaceName, final KubernetesCluster cluster) {
        return kubernetesNamespaceRepository.existsByCluster_IdAndNameIgnoreCase(cluster.getId(), namespaceName)
                || jobRepository.existsActiveNamespaceCreation(
                        OPENSHIFT_NAMESPACE_ORDER, namespaceName, cluster.getId());
    }

    private String requireNamespaceName(final Object nameObj) {
        final String namespaceName = requireNonBlankString(nameObj, "Namespace name");
        if (namespaceName.isEmpty() || namespaceName.length() > 64) {
            throw new IllegalArgumentException("Namespace name must be between 1 and 64 characters.");
        }
        if (!namespaceName.matches("^[a-z0-9-]+$")) {
            throw new IllegalArgumentException("Namespace name contains invalid characters.");
        }
        return namespaceName;
    }

    @PostMapping("/create/" + OPENSHIFT_NAMESPACE_DELETE)
    public void openshiftNamespaceDelete(@RequestParam(name = "serverId") final Long serverId,
                                         @RequestBody final Map<String, Object> awxExtraVars) {
        Object kubernetesNamespaceIdObj = awxExtraVars.get("kubernetes_namespace_id");
        if (kubernetesNamespaceIdObj == null) {
            throw new MissingFormatArgumentException("Openshift Namespace ID must be provided.");
        }
        final long kubernetesNamespaceId;
        try {
            kubernetesNamespaceId = Long.parseLong(kubernetesNamespaceIdObj.toString());
        } catch (NumberFormatException e) {
            throw new IllegalArgumentException("Openshift Namespace ID is invalid.");
        }

        if (!kubernetesNamespaceService.canUserEditNamespace(kubernetesNamespaceId)) {
            logTriedToCreateJob(OPENSHIFT_NAMESPACE_DELETE, serverId);
            throw new AccessDeniedException("You are not allowed to delete this Openshift Namespace.");
        }

        logCreatedJob(OPENSHIFT_NAMESPACE_DELETE, serverId);
        jobService.openshiftNamespaceDelete(kubernetesNamespaceId, OPENSHIFT_NAMESPACE_DELETE);
    }

    private void validateMemoryLimit(final String memoryLimit) {
        if (!memoryLimit.matches("^[0-9]+Gi$")) {
            throw new IllegalArgumentException("Invalid memory limit format: " + memoryLimit);
        }
        final int gibibytes = Integer.parseInt(memoryLimit.substring(0, memoryLimit.length() - 2));
        if (gibibytes < 1 || gibibytes > 32) {
            throw new IllegalArgumentException("Memory limit must be between 1Gi and 32Gi.");
        }
    }


    // ----
    // PAKETSHOP JOBs
    // ----

    @GetMapping("/repository-name-available")
    public ResourceNameAvailabilityDTO repositoryNameAvailable(@RequestParam final String name,
                                                               @RequestParam(required = false) final Long appserviceId,
                                                               @RequestParam(required = false) final String copyFrom) {
        final EnvironmentType environment;
        if (appserviceId != null) {
            final Appservice appservice = appserviceService.getAppservice(appserviceId);
            if (appservice == null || !appserviceService.canUserEditAppservice(appserviceId)) {
                throw new AccessDeniedException("You are not allowed to create a repository for this appservice.");
            }
            environment = appservice.getEnvironment();
        } else if (copyFrom != null) {
            final Repository source = requireEditableRepository(copyFrom, PAKETSHOP_REPO_COPY);
            environment = source.getAppservices().iterator().next().getEnvironment();
        } else {
            throw new IllegalArgumentException("Appservice ID or copy source must be provided.");
        }

        final String validName = requireValidNewRepositoryName(name);
        if (!RepositoryNameEnvironmentRule.isAllowed(validName, environment)) {
            return new ResourceNameAvailabilityDTO(false,
                    RepositoryNameEnvironmentRule.errorMessage(validName));
        }
        final boolean available = !repositoryService.existsByName(validName)
                && !isRepositoryNameReserved(validName);
        return new ResourceNameAvailabilityDTO(available, available ? null
                : "Ein Repository mit diesem Namen existiert bereits oder ist bereits vorgemerkt.");
    }

    @PostMapping("/create/" + PAKETSHOP_REPO_CREATE)
    public void paketshopRepoCreate(@RequestBody final Map<String, Object> awxExtraVars) {
        final long appserviceId = requireLong(awxExtraVars.get("appserviceId"), "Appservice ID");
        final Appservice appservice = appserviceService.getAppservice(appserviceId);
        if (appservice == null || !appserviceService.canUserEditAppservice(appserviceId)) {
            logTriedToCreateJob(PAKETSHOP_REPO_CREATE, null);
            throw new AccessDeniedException("You are not allowed to create a repository for this appservice.");
        }

        final String name = requireNewRepositoryName(awxExtraVars.get("name"));
        requireRepositoryNameEnvironment(name, appservice.getEnvironment());

        final String upstreamUrl = optionalString(awxExtraVars.get("upstream-url"));
        if (upstreamUrl != null && !upstreamUrl.matches("^https?://\\S+$")) {
            throw new IllegalArgumentException("Upstream URL must be a valid http(s) URL.");
        }
        final Boolean upstreamAllPackages = awxExtraVars.get("upstream-all-packages") == null
                ? null
                : requireBoolean(awxExtraVars.get("upstream-all-packages"), "Upstream all packages");
        final String upstreamUser = optionalString(awxExtraVars.get("upstream-user"));
        final String upstreamPassword = optionalString(awxExtraVars.get("upstream-password"));
        final String gpgkeyLocation = optionalString(awxExtraVars.get("gpgkey-location"));
        final boolean selfOnly = awxExtraVars.get("self_only") != null
                && requireBoolean(awxExtraVars.get("self_only"), "Self only");

        requireNoActiveRepositoryCreation(name);
        logCreatedJob(PAKETSHOP_REPO_CREATE, null);
        jobService.paketshopRepoCreate(PAKETSHOP_REPO_CREATE, name, appserviceId, upstreamUrl, upstreamAllPackages,
                upstreamUser, upstreamPassword, gpgkeyLocation, selfOnly);
    }

    @PostMapping("/create/" + PAKETSHOP_REPO_COPY)
    public void paketshopRepoCopy(@RequestBody final Map<String, Object> awxExtraVars) {
        final String name = requireNewRepositoryName(awxExtraVars.get("name"));
        final Repository copyFrom = requireEditableRepository(awxExtraVars.get("copy-from"), PAKETSHOP_REPO_COPY);
        final Appservice appservice = copyFrom.getAppservices().iterator().next();
        requireRepositoryNameEnvironment(name, appservice.getEnvironment());
        requireNoActiveRepositoryCreation(name);

        logCreatedJob(PAKETSHOP_REPO_COPY, null);
        jobService.paketshopRepoCopy(PAKETSHOP_REPO_COPY, name, copyFrom);
    }

    private void requireRepositoryNameEnvironment(final String name, final EnvironmentType environment) {
        if (!RepositoryNameEnvironmentRule.isAllowed(name, environment)) {
            throw new IllegalArgumentException(RepositoryNameEnvironmentRule.errorMessage(name));
        }
    }

    private void requireNoActiveRepositoryCreation(final String name) {
        if (isRepositoryNameReserved(name)) {
            throw new IllegalArgumentException("An active job already reserves repository: " + name);
        }
    }

    private boolean isRepositoryNameReserved(final String name) {
        return jobRepository.existsActiveResourceCreation(
                List.of(PAKETSHOP_REPO_CREATE, PAKETSHOP_REPO_COPY), name);
    }

    @PostMapping("/create/" + PAKETSHOP_REPO_DELETE)
    public void paketshopRepoDelete(@RequestBody final Map<String, Object> awxExtraVars) {
        final Object namesObject = awxExtraVars.get("names");
        final List<?> names;
        if (namesObject == null) {
            names = Collections.singletonList(awxExtraVars.get("name"));
        } else if (namesObject instanceof List<?> list && !list.isEmpty() && awxExtraVars.get("name") == null) {
            names = list;
        } else {
            throw new IllegalArgumentException("Provide a non-empty list of repository names.");
        }
        final List<Repository> repositories = names.stream()
                .map(name -> requireNonBlankString(name, "Repository name").trim())
                .distinct()
                .map(name -> requireEditableRepository(name, PAKETSHOP_REPO_DELETE))
                .toList();
        final List<String> mountedNames = repositoryService.findMountedRepositoryNames(
                repositories.stream().map(Repository::getId).toList());
        if (!mountedNames.isEmpty()) {
            throw new BusinessValidationException("Abbau nicht möglich, solange das Repo an einem oder mehreren Servern gemountet ist: "
                    + String.join(", ", mountedNames));
        }

        logCreatedJob(PAKETSHOP_REPO_DELETE, null);
        jobService.paketshopReposDelete(PAKETSHOP_REPO_DELETE, repositories);
    }

    @PostMapping("/create/" + PAKETSHOP_REPO_ATTACH_OWNED_REPO)
    public void paketshopRepoAttachOwnedRepo(@RequestBody final Map<String, Object> awxExtraVars) {
        paketshopRepoAttach(PAKETSHOP_REPO_ATTACH_OWNED_REPO, awxExtraVars, true);
    }

    @PostMapping("/create/" + PAKETSHOP_REPO_ATTACH_NOT_OWNED_REPO)
    public void paketshopRepoAttachNotOwnedRepo(@RequestBody final Map<String, Object> awxExtraVars) {
        paketshopRepoAttach(PAKETSHOP_REPO_ATTACH_NOT_OWNED_REPO, awxExtraVars, false);
    }

    private void paketshopRepoAttach(final String identifier, final Map<String, Object> awxExtraVars, final boolean ownedRepo) {
        final Repository repository = requireUnlockedRepository(awxExtraVars.get("name"));
        final boolean canEditRepository = repositoryService.canUserEditRepository(repository.getId());
        if (ownedRepo && !canEditRepository) {
            logTriedToCreateJob(identifier, null);
            throw new AccessDeniedException("You are not allowed to edit this repository. Use " + PAKETSHOP_REPO_ATTACH_NOT_OWNED_REPO + " instead.");
        }
        if (!ownedRepo && canEditRepository) {
            throw new IllegalArgumentException("You are allowed to edit this repository. Use " + PAKETSHOP_REPO_ATTACH_OWNED_REPO + " instead.");
        }
        if (!ownedRepo && repository.getLockStatus() == RepositoryLockStatus.SELF_ONLY) {
            logTriedToCreateJob(identifier, null);
            throw new AccessDeniedException("Repository " + repository.getName() + " can only be attached by its owners.");
        }
        final boolean enabled = requireBoolean(awxExtraVars.get("enabled"), "Enabled");
        final boolean gpgcheck = requireBoolean(awxExtraVars.get("gpgcheck"), "GPG check");
        final List<Server> servers = requireEditableServers(awxExtraVars.get("control_paketshop_repos_systems"), "Systems", identifier);
        requireCompatibleEnvironments(repository, servers, identifier);

        servers.forEach(server -> logCreatedJob(identifier, server.getId()));
        jobService.paketshopRepoAttach(identifier, repository, enabled, gpgcheck, servers);
    }

    @PostMapping("/create/" + PAKETSHOP_REPO_DETACH)
    public void paketshopRepoDetach(@RequestBody final Map<String, Object> awxExtraVars) {
        final Repository repository = requireUnlockedRepository(awxExtraVars.get("name"));
        final List<Server> servers = requireEditableServers(awxExtraVars.get("control_paketshop_repos_systems"), "Systems", PAKETSHOP_REPO_DETACH);

        servers.forEach(server -> logCreatedJob(PAKETSHOP_REPO_DETACH, server.getId()));
        jobService.paketshopRepoDetach(PAKETSHOP_REPO_DETACH, repository, servers);
    }

    /**
     * See {@link PaketshopEnvironmentRule}.
     */
    private void requireCompatibleEnvironments(final Repository repository, final List<Server> servers, final String jobIdentifier) {
        final EnvironmentType repoEnvironment = repository.getAppservices().iterator().next().getEnvironment();
        for (Server server : servers) {
            final Long serverAppserviceId = appserviceService.getAppservicesByServerId(server.getId()).getFirst().getId();
            final EnvironmentType serverEnvironment = appserviceService.getAppservice(serverAppserviceId).getEnvironment();
            if (!PaketshopEnvironmentRule.isCompatible(serverEnvironment, repoEnvironment)) {
                logTriedToCreateJob(jobIdentifier, server.getId());
                throw new IllegalArgumentException("Server " + server.getFqdn() + " (environment " + serverEnvironment
                        + ") cannot be attached to repository " + repository.getName() + " (environment " + repoEnvironment + ").");
            }
        }
    }

    private String requireNewRepositoryName(final Object nameObj) {
        final String name = requireValidNewRepositoryName(nameObj);
        if (repositoryService.existsByName(name)) {
            throw new IllegalArgumentException("Repository " + name + " already exists.");
        }
        return name;
    }

    private String requireValidNewRepositoryName(final Object nameObj) {
        final String name = requireNonBlankString(nameObj, "Repository name").trim();
        if (!name.matches("^[A-Za-z0-9._/!-]+$")) {
            throw new IllegalArgumentException("Repository name contains invalid characters.");
        }
        if (!name.endsWith("-test") && !name.endsWith("-prod")) {
            throw new IllegalArgumentException("Repository name must end with \"-test\" or \"-prod\".");
        }
        return name;
    }

    private Repository requireEditableRepository(final Object nameObj, final String jobIdentifier) {
        final Repository repository = requireUnlockedRepository(nameObj);
        if (!repositoryService.canUserEditRepository(repository.getId())) {
            logTriedToCreateJob(jobIdentifier, null);
            throw new AccessDeniedException("You are not allowed to create a job for this repository.");
        }
        return repository;
    }

    private Repository requireUnlockedRepository(final Object nameObj) {
        final String name = requireNonBlankString(nameObj, "Repository name").trim();
        final Repository repository = repositoryService.findByNameWithAppservices(name)
                .orElseThrow(() -> new IllegalArgumentException("Repository " + name + " does not exist."));
        if (repository.isLocked()) {
            throw new IllegalArgumentException("Repository " + name + " is locked.");
        }
        if (repository.getAppservices() == null || repository.getAppservices().size() != 1) {
            throw new AccessDeniedException("Repository " + name + " must be assigned to exactly one Application Service.");
        }
        return repository;
    }

    // -----------------------------------------------------------------------------------------------------------------
    // Helper Methods
    // -----------------------------------------------------------------------------------------------------------------

    private void validateWinDiskSizes(List<Map<String, Object>> disks) {
        for (Map<String, Object> disk : disks) {
            Object sizeObj = disk.get("size");
            int size;
            try {
                size = Integer.parseInt(String.valueOf(sizeObj));
            } catch (NumberFormatException e) {
                throw new IllegalArgumentException("Disk size must be a whole number.");
            }
            if (size < 1 || size > 500) {
                log.warn("Invalid disk size provided by user: {}", AuthUtils.getUsername());
                throw new IllegalArgumentException("Disk size must be between 1 and 500 GB.");
            }
        }
    }

    private void checkNonPostgresReason(String reason) {
        if (reason == null || reason.isBlank()) {
            log.warn("User {} tried to create a non-Postgres job without providing a reason.", AuthUtils.getUsername());
            throw new IllegalArgumentException("A reason must be provided for non-Postgres jobs.");
        } else if (reason.length() > 500) {
            log.warn("User {} provided a reason that is too long for a non-Postgres job.", AuthUtils.getUsername());
            throw new IllegalArgumentException("The reason must not exceed 500 characters.");
        } else if (reason.length() < 50) {
            log.warn("User {} provided a reason that is too short for a non-Postgres job.", AuthUtils.getUsername());
            throw new IllegalArgumentException("The reason must be at least 50 characters long.");
        }
    }

    private void validateMssqlOsVersion(
            String osVersion, Map<?, ?> serverTypeMap, Map<String, Map<?, ?>> dbParams) {
        boolean isMssql = (serverTypeMap != null && "MSSQL".equals(serverTypeMap.get("label")))
                || (dbParams != null && dbParams.containsKey("mssql"));
        if (isMssql && !"Windows Server 2025".equals(osVersion)) {
            log.warn("User {} tried to order MSSQL on unsupported OS version {}.", AuthUtils.getUsername(), osVersion);
            throw new IllegalArgumentException("MSSQL is only available for Windows Server 2025.");
        }
    }

    private Instant parseOptionalScheduleTime(Object scheduleTimeObj) {
        if (scheduleTimeObj == null) {
            return null;
        }
        try {
            return Instant.parse(scheduleTimeObj.toString());
        } catch (DateTimeParseException e) {
            throw new IllegalArgumentException("Schedule time must be a valid ISO-8601 instant.");
        }
    }

    private void logCreatedJob(String jobIdentifier, Long serverId) {
        log.info("Job {} created by user: {} for serverId: {}", jobIdentifier, AuthUtils.getUsername(), serverId);
    }

    private void logTriedToCreateJob(String jobIdentifier, Long serverId) {
        log.warn("User {} tried to create a job {} for serverId: {} without permission.", AuthUtils.getUsername(), jobIdentifier, serverId);
    }

    private boolean isEditableStorageCategoryNfsCifs(StorageType storageType, StorageCategory category) {
        if (storageType == StorageType.NFS) {
            return category == StorageCategory.NFS_STANDARD_SHARE
                    || category == StorageCategory.NFS_CLONE
                    || category == StorageCategory.NFS_WORM;
        }
        if (storageType == StorageType.CIFS) {
            return category == StorageCategory.CIFS_STANDARD_SHARE
                    || category == StorageCategory.CIFS_CLONE
                    || category == StorageCategory.CIFS_WORM;
        }
        return false;
    }

    private Map<?, ?> requireMap(Object obj, String fieldLabel) {
        if (!(obj instanceof Map<?, ?> map)) {
            throw new IllegalArgumentException(fieldLabel + " must be provided in the correct format.");
        }
        return map;
    }

    private Map<?, ?> requireFqdn(Object fqdnObj) {
        Map<?, ?> fqdnBuildingBlocks = requireMap(fqdnObj, "FQDN");
        if (fqdnBuildingBlocks.get("prefix") == null || fqdnBuildingBlocks.get("application") == null
                || fqdnBuildingBlocks.get("domain") == null) {
            log.info("FQDN not provided by user: {} in the right format.", AuthUtils.getUsername());
            throw new IllegalArgumentException("FQDN must contain prefix, application and domain.");
        }
        Object customNumberObj = fqdnBuildingBlocks.get("customNumber");
        if (customNumberObj != null && !(customNumberObj instanceof Integer)) {
            log.info("FQDN custom number not provided by user: {} in the right format.", AuthUtils.getUsername());
            throw new IllegalArgumentException("FQDN custom number must be a whole number.");
        }
        return fqdnBuildingBlocks;
    }

    private List<?> requireList(Object obj, String fieldLabel) {
        if (!(obj instanceof List<?> list)) {
            throw new IllegalArgumentException(fieldLabel + " must be provided in the correct format.");
        }
        return list;
    }

    private List<Map<String, Object>> requireListOfMap(Object obj, String fieldLabel) {
        List<?> list = requireList(obj, fieldLabel);
        List<Map<String, Object>> result = new ArrayList<>(list.size());
        for (Object item : list) {
            if (!(item instanceof Map<?, ?> map)) {
                throw new IllegalArgumentException(fieldLabel + " must be provided in the correct format.");
            }
            result.add((Map<String, Object>) map);
        }
        return result;
    }

    private Map<String, Map<?, ?>> requireStringMapOfMap(Object obj, String fieldLabel) {
        Map<?, ?> raw = requireMap(obj, fieldLabel);
        Map<String, Map<?, ?>> result = new HashMap<>();
        for (Map.Entry<?, ?> entry : raw.entrySet()) {
            if (!(entry.getKey() instanceof String key) || !(entry.getValue() instanceof Map<?, ?> value)) {
                throw new IllegalArgumentException(fieldLabel + " must be provided in the correct format.");
            }
            result.put(key, value);
        }
        return result;
    }

    /**
     * Validate a DNS entry in linear time without using complex regular expressions
     * to avoid ReDoS issues. Enforces lowercase a-z, digits and hyphen, labels
     * separated by dots, first label length 3..64 and overall length <= 255.
     * Throws IllegalArgumentException on invalid input.
     */
    private void validateDnsEntry(String dns) {
        if (dns == null) {
            throw new IllegalArgumentException("Invalid DNS entry.");
        }

        // overall length bounds
        if (dns.length() < 3 || dns.length() > 255) {
            throw new IllegalArgumentException("Invalid DNS entry.");
        }

        // fast fail for obvious bad inputs
        if (dns.charAt(0) == '-' || dns.charAt(dns.length() - 1) == '-') {
            throw new IllegalArgumentException("Invalid DNS entry.");
        }

        String[] labels = dns.split("\\.");
        if (labels.length < 2) {
            throw new IllegalArgumentException("Invalid DNS entry.");
        }

        String first = labels[0];
        if (first.length() < 3 || first.length() > 64) {
            throw new IllegalArgumentException("Invalid DNS entry.");
        }

        for (String label : labels) {
            if (label.isEmpty() || label.length() > 64) {
                throw new IllegalArgumentException("Invalid DNS entry.");
            }
            // label must not start or end with hyphen
            if (label.charAt(0) == '-' || label.charAt(label.length() - 1) == '-') {
                throw new IllegalArgumentException("Invalid DNS entry.");
            }
            // only allow a-z, 0-9 and '-'
            for (int i = 0; i < label.length(); i++) {
                char c = label.charAt(i);
                if (!((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-')) {
                    throw new IllegalArgumentException("Invalid DNS entry.");
                }
            }
        }
    }

    private void checkServerInstallCanUserEditAppservice(final Long appserviceId) {
        if (!appserviceService.canUserEditAppservice(appserviceId)) {
            throw new AccessDeniedException("You are not allowed to create a Server for this Application Service.");
        }
    }

    private String requireNonBlankString(final Object value, final String fieldName) {
        if (value == null || value.toString().isBlank()) {
            throw new MissingFormatArgumentException(fieldName + " must be provided.");
        }
        return value.toString();
    }

    private String optionalString(final Object value) {
        return value == null || value.toString().isBlank() ? null : value.toString().trim();
    }

    private long requireLong(final Object value, final String fieldName) {
        final String str = requireNonBlankString(value, fieldName);
        try {
            return Long.parseLong(str);
        } catch (NumberFormatException e) {
            throw new IllegalArgumentException(fieldName + " is invalid.");
        }
    }

    private boolean requireBoolean(final Object value, final String fieldName) {
        if (value instanceof Boolean bool) {
            return bool;
        }
        if (value != null && ("true".equalsIgnoreCase(value.toString()) || "false".equalsIgnoreCase(value.toString()))) {
            return Boolean.parseBoolean(value.toString());
        }
        throw new IllegalArgumentException(fieldName + " must be true or false.");
    }

    /**
     * Resolves a list of FQDNs to servers. Every FQDN must belong to an existing server that the
     * current user can edit, that is assigned to exactly one Application Service and that is powered on.
     * In sync with {@code ServerRepository.REPO_TARGET_SERVER_CONDITION}.
     *
     * @return List of distinct servers
     */
    private List<Server> requireEditableServers(final Object fqdnsObj, final String fieldLabel, final String jobIdentifier) {
        final List<?> rawFqdns = requireList(fqdnsObj, fieldLabel);
        if (rawFqdns.isEmpty()) {
            throw new IllegalArgumentException("At least one server is required.");
        }
        final Set<String> fqdns = new LinkedHashSet<>();
        for (Object fqdnObj : rawFqdns) {
            if (!(fqdnObj instanceof String fqdn) || fqdn.isBlank()) {
                throw new IllegalArgumentException(fieldLabel + " must be provided as a list of FQDNs.");
            }
            fqdns.add(fqdn.trim());
        }
        final List<Server> servers = serverService.findByFqdnIn(new ArrayList<>(fqdns));
        final Set<String> foundFqdns = new HashSet<>();
        final Map<Long, Server> distinctServers = new LinkedHashMap<>();
        for (Server server : servers) {
            if (!serverService.canUserEditServer(server.getId())) {
                logTriedToCreateJob(jobIdentifier, server.getId());
                throw new AccessDeniedException("You are not allowed to create a job for server " + server.getFqdn()
                        + " (server is locked, in maintenance mode or not editable by you).");
            }
            if (appserviceService.getAppservicesByServerId(server.getId()).size() != 1) {
                logTriedToCreateJob(jobIdentifier, server.getId());
                throw new AccessDeniedException("Server " + server.getFqdn() + " must be assigned to exactly one Application Service.");
            }
            if (!"poweredOn".equals(server.getPowerState())) {
                logTriedToCreateJob(jobIdentifier, server.getId());
                throw new BusinessValidationException("Server " + server.getFqdn() + " ist nicht eingeschaltet.");
            }
            final CloudType cloudType = server.getCloud() == null ? null : server.getCloud().getCloudType();
            if (cloudType != CloudType.VMWARE && cloudType != CloudType.PROXMOX) {
                logTriedToCreateJob(jobIdentifier, server.getId());
                throw new IllegalArgumentException("Server " + server.getFqdn() + " (cloud type " + cloudType
                        + ") does not support repository actions.");
            }
            foundFqdns.add(server.getFqdn().toUpperCase(Locale.ROOT));
            distinctServers.putIfAbsent(server.getId(), server);
        }
        for (String fqdn : fqdns) {
            if (!foundFqdns.contains(fqdn.toUpperCase(Locale.ROOT))) {
                throw new IllegalArgumentException("No server found for FQDN: " + fqdn);
            }
        }
        return new ArrayList<>(distinctServers.values());
    }
}
