package de.muenchen.mcmp.job;

import de.muenchen.mcmp.common.ExceptionMessageConstants;
import de.muenchen.mcmp.common.NotFoundException;
import tools.jackson.core.JacksonException;
import tools.jackson.core.type.TypeReference;
import tools.jackson.databind.ObjectMapper;
import de.muenchen.mcmp.action.Action;
import de.muenchen.mcmp.action.ActionRepository;
import de.muenchen.mcmp.appservice.Appservice;
import de.muenchen.mcmp.appservice.AppserviceNameAndSysId;
import de.muenchen.mcmp.appservice.AppserviceRepository;
import de.muenchen.mcmp.common.OffsetBasedPageRequest;
import de.muenchen.mcmp.configuration.AppservicesProperties;
import de.muenchen.mcmp.exception.BusinessValidationException;
import de.muenchen.mcmp.exception.GreenITIllegalArgumentException;
import de.muenchen.mcmp.greenit.rightsizing.GreenItRightsizing;
import de.muenchen.mcmp.greenit.rightsizing.GreenItRightsizingRepository;
import de.muenchen.mcmp.greenit.shutdown.GreenItShutdown;
import de.muenchen.mcmp.greenit.shutdown.GreenItShutdownRepository;
import de.muenchen.mcmp.infoblox.InfobloxService;
import de.muenchen.mcmp.job.awx.AwxJobWithNodes;
import de.muenchen.mcmp.job.awx.JobAwxDetailsDTO;
import de.muenchen.mcmp.job.incident.JobIncidentSummary;
import de.muenchen.mcmp.kubernetes.KubernetesCluster;
import de.muenchen.mcmp.kubernetes.KubernetesClusterRepository;
import de.muenchen.mcmp.kubernetes.KubernetesNamespace;
import de.muenchen.mcmp.kubernetes.KubernetesNamespaceRepository;
import de.muenchen.mcmp.loadbalancer.LbPool;
import de.muenchen.mcmp.loadbalancer.LbPoolMember;
import de.muenchen.mcmp.loadbalancer.LbVirtualServer;
import de.muenchen.mcmp.loadbalancer.LbVirtualServerPoolRef;
import de.muenchen.mcmp.loadbalancer.LbVirtualServerRepository;
import de.muenchen.mcmp.network.NetworkGroup;
import de.muenchen.mcmp.network.NetworkGroupRepository;
import de.muenchen.mcmp.ontap.OntapVolume;
import de.muenchen.mcmp.ontap.OntapVolumeRepository;
import de.muenchen.mcmp.repository.Repository;
import de.muenchen.mcmp.security.AuthUtils;
import de.muenchen.mcmp.security.UserRoles;
import de.muenchen.mcmp.server.Server;
import de.muenchen.mcmp.server.ServerRepository;
import de.muenchen.mcmp.storage.UnifiedStorageItemDto;
import de.muenchen.mcmp.testenvironment.TestEnvProperties;
import de.muenchen.mcmp.types.CloudType;
import de.muenchen.mcmp.types.DbType;
import de.muenchen.mcmp.types.EmailStatus;
import de.muenchen.mcmp.types.EnvironmentType;
import de.muenchen.mcmp.user.User;
import de.muenchen.mcmp.user.UserRepository;
import lombok.AllArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.data.domain.Page;
import org.springframework.data.domain.Pageable;
import org.springframework.data.domain.Sort;
import org.springframework.security.access.AccessDeniedException;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.servlet.support.ServletUriComponentsBuilder;

import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.text.SimpleDateFormat;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.ZoneId;
import java.time.format.DateTimeFormatter;
import java.util.*;
import java.util.function.Consumer;
import java.util.regex.Pattern;
import java.util.stream.Collectors;


@Service
@AllArgsConstructor
@Slf4j
public class JobService {

    private static final String SERVICENOW_BASE_URL = "https://it-services.muenchen.de";
    private static final String MCMP_BASE_URL = "https://mcmp.muenchen.de";
    private static final Map<String, String> SORT_MAPPINGS;

    static {
        Map<String, String> mappings = new HashMap<>();
        mappings.put("id", "id");
        mappings.put("serverName", "s.name");
        mappings.put("userName", "u.name");
        mappings.put("appServiceName", "a.name");
        mappings.put("hostname", "hostname");
        mappings.put("ip", "ip");
        mappings.put("status", "status");
        mappings.put("createdAt", "created_at");
        mappings.put("changeStartDate", "change_start_date");
        mappings.put("awxStatus", "awx_status");
        mappings.put("awxEndDate", "awx_end_date");
        mappings.put("awxStartDate", "awx_start_date");
        mappings.put("changeStatus", "change_status");
        mappings.put("changeError", "change_error");
        mappings.put("taggingStatus", "tagging_status");
        mappings.put("quickdiscoveryStatus", "quickdiscovery_status");
        mappings.put("title", "title");
        mappings.put("description", "description");
        SORT_MAPPINGS = Collections.unmodifiableMap(mappings);
    }

    private final JobRepository jobRepository;
    private final ActionRepository actionRepository;
    private final UserRepository userRepository;
    private final ServerRepository serverRepository;
    private final AppserviceRepository appserviceRepository;
    private final NetworkGroupRepository networkGroupRepository;
    private final LbVirtualServerRepository lbVirtualServerRepository;
    private final OntapVolumeRepository ontapVolumeRepository;
    private final GreenItRightsizingRepository greenItRightsizingRepository;
    private final GreenItShutdownRepository greenItShutdownRepository;
    private final AppservicesProperties appservicesProperties;

    private final InfobloxService infobloxService;

    private final ActionToJobMapper actionToJobMapper;

    private final KubernetesNamespaceRepository kubernetesNamespaceRepository;
    private final KubernetesClusterRepository kubernetesClusterRepository;
    private final TestEnvProperties testEnvProperties;

    private final ObjectMapper objectMapper = new ObjectMapper();

    public List<JobIncidentSummary> getIncidentSummariesByJobId(final Long jobId) {
        return jobRepository.findIncidentSummariesByJobId(jobId);
    }

    public List<JobCiDetails> getJobCisByJobId(final Long jobId) {
        return jobRepository.findJobCisByJobId(jobId);
    }

    public JobAwxDetailsDTO getAwxJobs(final Long jobId) {
        final Job job = jobRepository.findById(jobId)
                .orElseThrow(() -> new NotFoundException(String.format(ExceptionMessageConstants.MSG_NOT_FOUND, jobId)));
        final List<AwxJobWithNodes> awxJobs = jobRepository.findAwxJobsByJobId(jobId).stream()
                .map(awxJob -> AwxJobWithNodes.of(awxJob, jobRepository.findAwxNodesByAwxJobId(awxJob.getId())))
                .toList();
        return new JobAwxDetailsDTO(job.getAwxStatus().name(), awxJobs);
    }

    public List<JobStatistics> getJobStatistics(final LocalDate startDate, final LocalDate endDate) {
        return jobRepository.findJobStatistics(startDate, endDate);
    }

    public long getJobNotificationsByUsername(final String username) {
        return jobRepository.countByUser_UsernameAndNotificationTrue(username);
    }

    public void resetJobNotificationsByUsername(final String username)  {
        jobRepository.resetNotificationsByUsername(username);
    }

    public List<String> findAllActionIdentifiers() {
        return jobRepository.findAllActionIdentifiers();
    }

    public List<String> findAllStatusIdentifiers() {
        return jobRepository.findAllStatusIdentifiers();
    }

    public int getAppserviceJobPage(final Long appserviceId, final Long jobId, final int itemsPerPage) {
        final long jobsBefore = jobRepository.countJobsBeforeAppserviceJob(appserviceId, jobId);
        return (int) (jobsBefore / itemsPerPage) + 1;
    }

    public Page<? extends JobListBasic> findAllJobsByRole(final int page, final int itemsPerPage, final String sortBy, final boolean sortDesc, final Long jobId, final Long awxJobId, final Instant createdFrom, final Instant createdTo, final Instant changeStartFrom, final Instant changeStartTo, final Long userId, final Long serverId, final Long appserviceId, final List<String> actionIdentifier, final String statusIdentifier, final String awxVariables) {
        return findAllJobsByRole(page, itemsPerPage, sortBy, sortDesc, jobId, awxJobId, createdFrom, createdTo, changeStartFrom, changeStartTo, userId, serverId, appserviceId, null, null, null, null, null, actionIdentifier, statusIdentifier, awxVariables, null);
    }

    public Page<? extends JobListBasic> findAllJobsByRole(final int page, final int itemsPerPage, final String sortBy, final boolean sortDesc, final Long jobId, final Long awxJobId, final Instant createdFrom, final Instant createdTo, final Instant changeStartFrom, final Instant changeStartTo, final Long userId, final Long serverId, final Long appserviceId, final Long lbVirtualServerId, final Long ontapVolumeId, final Long ontapQtreeId, final Long storagegridBucketId, final Long kubernetesNamespaceId, final List<String> actionIdentifier, final String statusIdentifier, final String awxVariables, final String searchText) {
        return findAllJobsByRole(page, itemsPerPage, sortBy, sortDesc, jobId, awxJobId, createdFrom, createdTo, changeStartFrom, changeStartTo, userId, serverId, appserviceId, lbVirtualServerId, ontapVolumeId, ontapQtreeId, storagegridBucketId, kubernetesNamespaceId, null, actionIdentifier, statusIdentifier, awxVariables, searchText);
    }

    public Page<? extends JobListBasic> findAllJobsByRole(final int page, final int itemsPerPage, final String sortBy, final boolean sortDesc, final Long jobId, final Long awxJobId, final Instant createdFrom, final Instant createdTo, final Instant changeStartFrom, final Instant changeStartTo, final Long userId, final Long serverId, final Long appserviceId, final Long lbVirtualServerId, final Long ontapVolumeId, final Long ontapQtreeId, final Long storagegridBucketId, final Long kubernetesNamespaceId, final Long repositoryId, final List<String> actionIdentifier, final String statusIdentifier, final String awxVariables, final String searchText) {
        final Sort sort;
        if (sortBy != null && !sortBy.isBlank()) {
            String actualSortBy = SORT_MAPPINGS.getOrDefault(sortBy, sortBy);
            sort = Sort.by(sortDesc ? Sort.Direction.DESC : Sort.Direction.ASC, actualSortBy);
        } else {
            sort = Sort.by(Sort.Direction.DESC, "id");
        }
        int offset = (page - 1) * itemsPerPage;
        final Pageable pageable = new OffsetBasedPageRequest(offset, itemsPerPage, sort);

        final boolean hasActionIdentifier = actionIdentifier != null && !actionIdentifier.isEmpty();
        final List<String> actionIdentifierParam = hasActionIdentifier ? actionIdentifier : List.of("");

        if (AuthUtils.hasSpecialRole()) {
            return jobRepository.findAllJobsComplete(pageable, jobId, awxJobId, createdFrom, createdTo, changeStartFrom, changeStartTo, userId, serverId, appserviceId, lbVirtualServerId, ontapVolumeId, ontapQtreeId, storagegridBucketId, kubernetesNamespaceId, repositoryId, hasActionIdentifier, actionIdentifierParam, statusIdentifier, awxVariables, searchText);
        }
        return jobRepository.findAllJobsBasic(pageable, userId, serverId, appserviceId, lbVirtualServerId, ontapVolumeId, ontapQtreeId, storagegridBucketId, kubernetesNamespaceId, repositoryId, searchText);
    }

    public Job createJob(final String actionIdentifier, Server server, Map<String, Object> awxExtraVars, Map<String, Object> guiVars){
        return createJob(actionIdentifier, server, awxExtraVars, guiVars, null, null);
    }

    public Job createJob(final String actionIdentifier, Server server, Appservice appservice, Map<String, Object> awxExtraVars, Map<String, Object> guiVars, Consumer<Job> jobCustomizer){
        return createJob(actionIdentifier, server, appservice, awxExtraVars, guiVars, null, null, null, null, jobCustomizer);
    }

    public Job createJob(final String actionIdentifier, Server server, Map<String, Object> awxExtraVars, Map<String, Object> guiVars, String awxJobTags, String awxSkipTags) {
        return createJob(actionIdentifier, server, awxExtraVars, guiVars,null, awxJobTags, awxSkipTags);
    }

    public Job createJob(final String actionIdentifier, Server server, Map<String, Object> awxExtraVars, Map<String, Object> guiVars, Instant scheduleTime, String awxJobTags, String awxSkipTags) {
        return createJob(actionIdentifier, server, awxExtraVars, guiVars, scheduleTime, awxJobTags, awxSkipTags, null);
    }

    public Job createJob(final String actionIdentifier, Server server, Map<String, Object> awxExtraVars, Map<String, Object> guiVars, Instant scheduleTime, String awxJobTags, String awxSkipTags, String awxInventroyId) {
        return createJob(actionIdentifier, server, awxExtraVars, guiVars, scheduleTime, awxJobTags, awxSkipTags, awxInventroyId, null);
    }

    public Job createJob(final String actionIdentifier, Server server, Map<String, Object> awxExtraVars, Map<String, Object> guiVars, Instant scheduleTime, String awxJobTags, String awxSkipTags, String awxInventroyId, Consumer<Job> jobCustomizer) {
        return createJob(actionIdentifier, server, null, awxExtraVars, guiVars, scheduleTime, awxJobTags, awxSkipTags, awxInventroyId, jobCustomizer);
    }

    public Job createJob(final String actionIdentifier, Server server, Appservice appservice, Map<String, Object> awxExtraVars, Map<String, Object> guiVars, Instant scheduleTime, String awxJobTags, String awxSkipTags, String awxInventroyId, Consumer<Job> jobCustomizer) {
        Action action = getActionOrThrow(actionIdentifier);

        checkActionEnabled(action);

        User user = getCurrentUserOrThrow();
        if (server != null) {
            guiVars.put("server.fqdn", server.getFqdn());
        }
        guiVars.put("user", user.getUsername());

        // write all fields from action to job
        Job job = new Job();

        if(action.getChangeRequired() && appservice == null){
            if (server == null) {
                throw new IllegalArgumentException("Server or Appservice must be provided for actions that require change approval.");
            }
            final List<AppserviceNameAndSysId> resolvedAppservices = appserviceRepository.findAppservicesByServerId(server.getId());
            if (resolvedAppservices.size() == 1){
                job.setAppService(appserviceRepository.findBySysId((resolvedAppservices.getFirst().getSysId())));
            } else {
                final UserRoles userRoles = AuthUtils.getCurrentUserRoles();
                if ((userRoles.hasLinuxRole() || userRoles.hasOperatorRole()) && server.getRoleLinux()) {
                    final String appServiceNumber = appservicesProperties.linux();
                    if (appServiceNumber == null || appServiceNumber.isBlank()) {
                        throw new AccessDeniedException("You are not allowed to create a job for this server because the server is assigned to an Application Service, but the linux Application Service is not configured.");
                    }
                    final Appservice linuxAppservice = appserviceRepository.findByNumber(appServiceNumber);
                    if (linuxAppservice == null) {
                        throw new AccessDeniedException("You are not allowed to create a job for this server because the server is assigned to an Application Service, but the linux Application Service is not configured.");
                    }
                    job.setAppService(linuxAppservice);
                } else if (userRoles.hasWindowsRole() && server.getRoleWindows()) {
                    final String appServiceNumber = appservicesProperties.windows();
                    if (appServiceNumber == null || appServiceNumber.isBlank()) {
                        throw new AccessDeniedException("You are not allowed to create a job for this server because the server is assigned to an Application Service, but the windows Application Service is not configured.");
                    }
                    final Appservice windowsAppservice = appserviceRepository.findByNumber(appServiceNumber);
                    if (windowsAppservice == null) {
                        throw new AccessDeniedException("You are not allowed to create a job for this server because the server is assigned to an Application Service, but the windows Application Service is not configured.");
                    }
                    job.setAppService(windowsAppservice);
                } else if (resolvedAppservices.size() > 1) {
                    throw new AccessDeniedException("You are not allowed to create a job for this server because the server is assigned to more than one Application Service.");
                } else {
                    throw new AccessDeniedException("You are not allowed to create a job for this server because the server is not assigned to an Application Service.");
                }
            }
        }
        actionToJobMapper.updateJobFromAction(action, job);
        String ActionExtraVars = replaceJobPlaceholderVars(awxExtraVars, job, action.getAwxExtraVars(), guiVars);

        if (awxJobTags != null){job.setAwxJobTags((action.getAwxJobTags().isEmpty()) ? awxJobTags : action.getAwxJobTags() + "," + awxJobTags);}
        if (awxSkipTags != null){job.setAwxSkipTags((action.getAwxSkipTags().isEmpty()) ? awxSkipTags : action.getAwxSkipTags() + "," + awxSkipTags);}
        if (awxInventroyId != null){job.setAwxInventoryId(Integer.valueOf(awxInventroyId));}

        if(scheduleTime != null){
            job.setChangeStartDate(scheduleTime);
            job.setChangeEndDate(scheduleTime.plusSeconds(1));
        }

        job.setAwxExtraVars(mergeJsonStrings(ActionExtraVars, serializeParams(awxExtraVars)));
        job.setServer(server);
        if (appservice != null) {
            job.setAppService(appservice);
        }
        job.setUser(user);
        job.setActionIdentifier(action.getIdentifier());
        job.setVersion(1L);
        if (jobCustomizer != null) {
            jobCustomizer.accept(job);
        }
        return jobRepository.save(job);
    }

    public Job createJobForNewServer(String actionIdentifier, String fqdn, Appservice appservice, Map<String, Object> awxExtraVars, String nonPostgresMailBody, boolean nonOss, DbType targetDbType) {
        Map<String, Object> guiVars = new HashMap<>();
        guiVars.put("server.fqdn", fqdn);
        return createJob(actionIdentifier, null, appservice, awxExtraVars, guiVars, job -> {
            job.setHostname(fqdn);
            if (nonPostgresMailBody != null) {
                job.setNonPostgres(true);
                job.setNonOss(nonOss);
                job.setNonPostgresJustification(nonPostgresMailBody);
                if (testEnvProperties.isEnabled()) {
                    // do not send mails in test envs
                    job.setNonPostgresEmailStatus(EmailStatus.SKIPPED);
                }
            } else {
                job.setNonPostgres(false);
                job.setNonOss(false);
            }
            job.setTargetDatabaseType(targetDbType);
        });
    }

    private void checkActionEnabled(Action action) {
        if (!action.getAwxConfig().isEnabled()){
            throw new IllegalArgumentException("⚠\uFE0F AWX Wartung ⚠\uFE0F Bitte versuche es später noch einmal.");
        }
        if(!action.getEnabled()) {
            throw new IllegalArgumentException("Die Aktion ist derzeit deaktiviert aus Wartungsgründen, oder weil ein Fehler vorliegt. Bitte versuche es später erneut.");
        }
    }

    // -----------------------------------------------------------------------------------------------------------------
    // VM Operation JOBs
    // -----------------------------------------------------------------------------------------------------------------
    public void startServer(final Long serverId, final String start_server_identifier, final Instant scheduleTime) {
        Server server = getServerOrThrow(serverId);

        Map<String, Object> params = new HashMap<>();
        params.put("vm_name", server.getName());

        CloudType cloudType = server.getCloud().getCloudType();
        if (cloudType == CloudType.VMWARE){
            params.put("vcenter_uuid", server.getCloud().getServerGui());
            params.put("vm_powerstate", "powered-on");
        }
        else if (cloudType == CloudType.PROXMOX) {
            params.put("cluster_name", server.getCluster());
            params.put("vm_powerstate", "started");
        }
        else {
            throw new IllegalArgumentException("Cloud type " + cloudType + " is not supported.");
        }

        createJob(cloudType.name() + '_'  + start_server_identifier, server, params, new HashMap<>(), scheduleTime,null,null, (server.getCloud().getAwxInventoryId() == null ? null : server.getCloud().getAwxInventoryId().toString() ));
    }

    public void stopServer(final Long serverId, final String stop_server_identifier, final Instant scheduleTime) {
        Server server = getServerOrThrow(serverId);

        Map<String, Object> params = new HashMap<>();
        params.put("vm_name", server.getName());
        params.put("turned_off_at", new SimpleDateFormat("MM/dd/yy HH:mm:ss").format(new Date()));
        params.put("turned_off_by", AuthUtils.getUsername());
        params.put("turned_off_note", "Server wurde durch den Benutzer " + AuthUtils.getUsername() + " in der MCMP gestoppt.");

        CloudType cloudType = server.getCloud().getCloudType();
        if (cloudType == CloudType.VMWARE){
            params.put("vcenter_uuid", server.getCloud().getServerGui());
            params.put("vm_powerstate", "shutdown-guest");
        }
        else if (cloudType == CloudType.PROXMOX){
            params.put("cluster_name", server.getCluster());
            params.put("vm_powerstate", "stopped");
        }
        else {
            throw new IllegalArgumentException("Cloud type " + cloudType + " is not supported.");
        }

        createJob(cloudType.name() + '_'  + stop_server_identifier, server, params, new HashMap<>(), scheduleTime,null,null, (server.getCloud().getAwxInventoryId() == null ? null : server.getCloud().getAwxInventoryId().toString() ));
    }

    public void restartServer(final Long serverId, final String restart_server_identifier, final Instant scheduleTime) {
        Server server = getServerOrThrow(serverId);

        Map<String, Object> params = new HashMap<>();
        params.put("vm_name", server.getName());
        params.put("turned_off_at", new SimpleDateFormat("MM/dd/yy HH:mm:ss").format(new Date()));
        params.put("turned_off_by", AuthUtils.getUsername());
        params.put("turned_off_note", "Server wurde durch den Benutzer " + AuthUtils.getUsername() + " in der MCMP gerestarted.");

        CloudType cloudType = server.getCloud().getCloudType();
        if (cloudType == CloudType.VMWARE){
            params.put("vcenter_uuid", server.getCloud().getServerGui());
            params.put("vm_powerstate", "reboot-guest");
        }
        else if (cloudType == CloudType.PROXMOX){
            params.put("cluster_name", server.getCluster());
            params.put("vm_powerstate", "restarted");
        }
        else {
            throw new IllegalArgumentException("Cloud type " + cloudType + " is not supported.");
        }

        createJob(cloudType.name() + '_'  + restart_server_identifier, server, params, new HashMap<>(), scheduleTime,null,null, (server.getCloud().getAwxInventoryId() == null ? null : server.getCloud().getAwxInventoryId().toString() ));
    }

    public void changeCpuRam(final Long serverId, final String change_cpu_ram_identifier, final Integer cpu, final Integer ram, final Instant scheduleTime, final boolean schedulePatchnight) {
        final Server server = getServerOrThrow(serverId);

        final Map<String, Object> params = new HashMap<>();
        params.put("vm_name", server.getName());
        params.put("cpus_new", cpu);
        params.put("memory_new", ram);

        CloudType cloudType = server.getCloud().getCloudType();
        if (cloudType == CloudType.VMWARE){
            params.put("vcenter_uuid", server.getCloud().getServerGui());
        }
        else if (cloudType == CloudType.PROXMOX){
            params.put("cluster_name", server.getCluster());
        }
        else {
            throw new IllegalArgumentException("Cloud type " + cloudType + " is not supported.");
        }

        final Map<String, Object> guiVars = new HashMap<>();
        guiVars.put("scheduled_time", "");
        guiVars.put("cpus_current", server.getNumCpu());
        guiVars.put("memory_current", server.getMemoryMb() == null ? 0 : server.getMemoryMb() / 1024);

        String tag = "run";
        if (scheduleTime != null) {
            final ZoneId zone = ZoneId.of("Europe/Berlin");

            if (schedulePatchnight) {
                tag = "schedule";
                final String date = DateTimeFormatter.ofPattern("dd.MM.yyyy").withZone(zone).format(scheduleTime);
                guiVars.put("scheduled_time", "Durchführung der Anpassung in der Patchnight am " + date);
            } else {
                final String dateTime = DateTimeFormatter.ofPattern("dd.MM.yyyy 'um' HH:mm 'Uhr'").withZone(zone).format(scheduleTime);
                guiVars.put("scheduled_time", "Geplante Durchführungszeit: " + dateTime);
            }
        }
        createJob(cloudType.name() + '_'  + change_cpu_ram_identifier, server, params, guiVars, scheduleTime, tag, null, (server.getCloud().getAwxInventoryId() == null ? null : server.getCloud().getAwxInventoryId().toString() ));
    }

    public void createSnapshot(final Long serverId, final Integer duration, final String description, final boolean withShutdown, final String create_snapshot_identifier) {
        Server server = getServerOrThrow(serverId);

        Map<String, Object> params = new HashMap<>();
        params.put("vm_name", server.getName());
        params.put("state", "present");
        params.put("TeamName", AuthUtils.getUsername().replace('.','_')); //TODO TEAMNAME nicht username (Wird nach ablöse des Snapshot Tools entfernt)
        params.put("time", duration);
        params.put("snapshot_description", description);

        CloudType cloudType = server.getCloud().getCloudType();
        if (cloudType == CloudType.VMWARE){
            params.put("vcenter_uuid", server.getCloud().getServerGui());
        }
        else if (cloudType == CloudType.PROXMOX){
            params.put("cluster_name", server.getCluster());
        }
        else {
            throw new IllegalArgumentException("Cloud type " + cloudType + " is not supported.");
        }

        String awxSkipTag = null;
        if (!withShutdown){
            awxSkipTag = "with_power_off, with_power_on";
        }

        createJob(cloudType.name() + '_'  + create_snapshot_identifier, server, params, new HashMap<>(), null, null, awxSkipTag,(server.getCloud().getAwxInventoryId() == null ? null : server.getCloud().getAwxInventoryId().toString() ));
    }

    public void deleteSnapshot(final Long serverId, final Long snapshotId, final String snapshotName, final String delete_snapshot_identifier){
        Server server = getServerOrThrow(serverId);

        Map<String, Object> params = new HashMap<>();
        params.put("vm_name", server.getName());
        params.put("state", "absent");
        params.put("TeamName", AuthUtils.getUsername()); //TODO TEAMNAME nicht username (Wird nach ablöse des Snapshot Tools entfernt)

        CloudType cloudType = server.getCloud().getCloudType();
        if (cloudType == CloudType.VMWARE){
            params.put("vcenter_uuid", server.getCloud().getServerGui());
            if (snapshotId == null) throw new MissingFormatArgumentException("Snapshot Id must be provided.");
            params.put("snapshot_id", snapshotId);
        }
        else if (cloudType == CloudType.PROXMOX){
            params.put("cluster_name", server.getCluster());
            if (snapshotName == null) throw new MissingFormatArgumentException("Snapshot Name must be provided.");
            params.put("snapname", snapshotName);
        }
        else {
            throw new IllegalArgumentException("Cloud type " + cloudType + " is not supported.");
        }

        createJob(cloudType.name() + '_'  + delete_snapshot_identifier, server, params, new HashMap<>(), null, null, null, (server.getCloud().getAwxInventoryId() == null ? null : server.getCloud().getAwxInventoryId().toString() ));
    }

    public void revertSnapshot(final Long serverId, final Long snapshotId, final String snapshotName, final String reverte_snapshot_identifier){
        Server server = getServerOrThrow(serverId);

        Map<String, Object> params = new HashMap<>();
        params.put("vm_name", server.getName());
        params.put("TeamName", AuthUtils.getUsername()); //TODO TEAMNAME nicht username (Wird nach ablöse des Snapshot Tools entfernt)

        CloudType cloudType = server.getCloud().getCloudType();
        if (cloudType == CloudType.VMWARE){
            params.put("vcenter_uuid", server.getCloud().getServerGui());
            params.put("state", "revert");
            if (snapshotId == null) throw new MissingFormatArgumentException("Snapshot Id must be provided.");
            params.put("snapshot_id", snapshotId);
        }
        else if (cloudType == CloudType.PROXMOX) {
            params.put("cluster_name", server.getCluster());
            params.put("state", "rollback");
            if (snapshotName == null) throw new MissingFormatArgumentException("Snapshot Name must be provided.");
            params.put("snapname", snapshotName);
        }
        else {
            throw new IllegalArgumentException("Cloud type " + cloudType + " is not supported.");
        }

        createJob(cloudType.name() + '_'  + reverte_snapshot_identifier, server, params, new HashMap<>(), null , null, null, (server.getCloud().getAwxInventoryId() == null ? null : server.getCloud().getAwxInventoryId().toString() ));
    }

    // -----------------------------------------------------------------------------------------------------------------
    // CHECKMK JOBs
    // -----------------------------------------------------------------------------------------------------------------
    public void checkmkSetDowntime(final Long serverId, final String startDate, final Integer duration, final String checkmk_set_downtime_identifier) {
        Server server = getServerOrThrow(serverId);

        Map<String, Object> params = new HashMap<>();
        params.put("servers", server.getFqdn());
        params.put("start_date", startDate);
        params.put("duration", duration);
        params.put("comment", "Downtime via MCMP");

        createJob(checkmk_set_downtime_identifier, server, params, new HashMap<>());
    }

    public void checkmkServiceDiscovery(final Long serverId, final String action, final String checkmk_service_discovery_identifier) {
        Server server = getServerOrThrow(serverId);

        Map<String, Object> params = new HashMap<>();
        params.put("hostname", server.getFqdn());
        params.put("discovery_action", action);

        createJob(checkmk_service_discovery_identifier, server, params, new HashMap<>());
    }

    // -----------------------------------------------------------------------------------------------------------------
    // LINUX JOBs
    // -----------------------------------------------------------------------------------------------------------------
    public void linuxPatchnightTimeChange(final Long serverId, final String linux_patchnight_change_identifier, final String time) {
        Server server = getServerOrThrow(serverId);

        Map<String, Object> params = new HashMap<>();
        params.put("time", time);

        createJob(linux_patchnight_change_identifier, server, params, new HashMap<>());
    }

    public void linuxDeleteServer(final Long serverId, final String delete_server_identifier, final Instant scheduleTime) {
        Server server = getServerOrThrow(serverId);

        Map<String, Object> params = new HashMap<>();

        if(scheduleTime != null){
            createJob(delete_server_identifier, server, params, new HashMap<>(), scheduleTime,null,null);
        } else {
            createJob(delete_server_identifier, server, params, new HashMap<>());
        }
    }

    public void linuxTempRootOneServerOnly(final Long serverId, final String linuxTempRootIdentifier, final String duration, final String otherUsername) {
        User user = getCurrentUserOrThrow();
        Server server = getServerOrThrow(serverId);

        // Normally, canUserEditServer ensures that the server cannot be edited when locked = true.
        // However, with the introduction of the new operator role, canUserEditServer can be overridden,
        // so locked must be checked again here.
        if (server.getLocked()) {
            log.warn("User {} tried to create a job {} for serverId: {} without permission. Server is locked and cannot be modified.", AuthUtils.getUsername(), linuxTempRootIdentifier, serverId);
            throw new AccessDeniedException("Server is locked and cannot be modified.");
        }

        Map<String, Object> params = new HashMap<>();
        params.put("user", user.getUsername());
        params.put("servers", Collections.singletonList(server.getFqdn()));
        params.put("duration", duration);
        if (otherUsername != null && !otherUsername.isBlank()) {
            params.put("delegate_user", otherUsername);
        }
        else{
            params.put("delegate_user", user.getUsername());
        }

        createJob(linuxTempRootIdentifier, server, params, new HashMap<>());
    }

    public void linuxMountpointChange(final Long serverId, final String linux_mountpoint_change_identifier, final String mountpointPath, final Integer newSize, final String logicalName, final String volumeGroup) {
        Server server = getServerOrThrow(serverId);

        Map<String, Object> params = new HashMap<>();
        params.put("HOSTNAME", server.getName());
        params.put("MOUNTP", mountpointPath);
        params.put("NEW_SIZE", newSize);
        params.put("LOGICAL_NAME", logicalName);
        params.put("VOLUME_GROUP", volumeGroup);

        createJob(linux_mountpoint_change_identifier, server, params, new HashMap<>());
    }

    public void linuxCustomServer(final String action, final Map<String, Object> vars) {
        final String fqdn = vars.get("fqdn").toString();
        final Appservice appservice = getAppserviceOrThrow(Long.valueOf(vars.get("appservice_id").toString()));
        vars.remove("appservice_id");
        createJobForNewServer(action,
                              fqdn,
                              appservice,
                              vars,
                              null,
                              false,
                              null);
    }

    public void linuxServer(final String action,
                            final Map<?, ?> fqdnBuildingBlocks,
                            final String categoryType,
                            final Map<?, ?> serverTypeMap,
                            final Set<LinuxServerApplication> applications,
                            final int ram,
                            final int cpu,
                            final Long networkGroupId,
                            final Long applicationServiceId,
                            final Map<String, Map<?, ?>> dbParams,
                            String nonPostgresReason,
                            final boolean middlewareUser) {
        final Appservice appservice = getAppserviceOrThrow(applicationServiceId);
        final Map<String, Object> params = new HashMap<>();
        boolean nonOss = false;

        for (LinuxServerApplication application : applications) {
            params.put(application.getAwxInstallParam(), true);
        }

        // calculate FQDN
        String serverType;
        if (serverTypeMap != null && !serverTypeMap.get("kenner").toString().isEmpty()) {
            serverType = serverTypeMap.get("kenner").toString();
        } else {
            serverType = "lx";
        }

        if (middlewareUser) {
            params.put("middleware_user_deploy", true);
        }

        String fqdn = infobloxService.calculateFqdn(fqdnBuildingBlocks.get("prefix").toString(), fqdnBuildingBlocks.get("application").toString(), serverType,
                applicationServiceId, (Integer) fqdnBuildingBlocks.get("customNumber"), fqdnBuildingBlocks.get("domain").toString(), null);

        DbType targetDbType = null;
        if ((categoryType.equals("DB") || categoryType.equals("Mixed")) && dbParams != null) {
            nonOss = handleDBParams(dbParams, params);

            final String dbType = dbParams.get("mariaPostgresMysqlOracle").get("db_type").toString();
            final Optional<DbType> dbTypeOpt = DbTypeMapper.parse(dbType);
            final String dbTypeNormalized = dbTypeOpt.map(DbType::normalizedName).orElse(DbTypeMapper.UNKNOWN);
            targetDbType = dbTypeOpt.orElse(null);

            if (nonPostgresReason != null) {
                final AuthUtils.AuthUserInfo currentUserInfo = AuthUtils.getCurrentUserInfo();
                nonPostgresReason = formatNonPostgresJustification(
                        dbTypeNormalized,
                        appservice.getName(),
                        appservice.getSysId(),
                        appservice.getId(),
                        fqdn,
                        currentUserInfo.name(),
                        currentUserInfo.username(),
                        currentUserInfo.department(),
                        currentUserInfo.email(),
                        nonPostgresReason
                );
            }
        }

        params.put("fqdn", fqdn);
        params.put("requester_username", AuthUtils.getUsername());
        params.put("memory_mb", ram * 1024);
        params.put("cpu", cpu);
        params.put("networkgroup", getNetworkGroupOrThrow(networkGroupId).getName());
        params.put("ansible_user_future_use", "");
        params.put("application_service", appservice.getName());
        params.put("application_service_environment", appservice.getEnvironment());
        params.put("is_microsegmented", appservice.getCswEnforced());
        params.put("application_service_number", appservice.getNumber());

        switch (action) {
        case "LINUX_RHEL10_SERVER":
            params.put("os_name", "rhel");
            params.put("os_version", "10");
            break;
        case "LINUX_ALMA10_SERVER":
            params.put("os_name", "alma");
            params.put("os_version", "10");
            break;
        case "LINUX_RHEL9_SERVER":
            params.put("os_name", "rhel");
            params.put("os_version", "9");
            break;
        case "LINUX_ALMA9_SERVER":
            params.put("os_name", "alma");
            params.put("os_version", "9");
            break;
        default:
            throw new IllegalArgumentException("Unknown action: %s".formatted(action));
        }

        // TODO: decide on proxmox vs vcenter.
        params.put("hypervisor", "vcenter");

        createJobForNewServer(action,
                              fqdn,
                              appservice,
                              params,
                              nonPostgresReason,
                              nonOss,
                              targetDbType);
    }

    // -----------------------------------------------------------------------------------------------------------------
    // WINDOWS JOBs
    // -----------------------------------------------------------------------------------------------------------------
    public void windowsDeleteServer(final Long serverId, final String delete_server_identifier, final Instant scheduleTime) {
        Server server = getServerOrThrow(serverId);

        Map<String, Object> params = new HashMap<>();
        params.put("db_type", server.getDbMssql() ? "mssql" : "none");
        params.put("application_service_environment",
                server.getAppservices().stream()
                        .findFirst()
                        .map(Appservice::getEnvironment)
                        .map(Enum::name)
                        .orElse("none"));

        if(scheduleTime != null){
            createJob(delete_server_identifier, server, params, new HashMap<>(), scheduleTime,null,null);
        } else {
            createJob(delete_server_identifier, server, params, new HashMap<>());
        }
    }

    public void windowsTempAdminOneServerOnly(final Long serverId, final String windows_temp_admin_identifier, final String otherUsername) {
        User user = getCurrentUserOrThrow();
        Server server = getServerOrThrow(serverId);

        Map<String, Object> params = new HashMap<>();
        params.put("servers", Collections.singletonList(server.getName()));
        if (otherUsername != null && !otherUsername.isBlank()) {
            params.put("delegate_user", otherUsername);
        }
        else{
            params.put("delegate_user", user.getUsername());
        }

        createJob(windows_temp_admin_identifier, server, params, new HashMap<>());
    }

    public void windowsPartitionChange(final Long serverId, final String windows_partition_change_identifier, final String partition, final Integer newSize) {
        Server server = getServerOrThrow(serverId);

        Map<String, Object> params = new HashMap<>();
        String[] fqdnParts = server.getFqdn().split("\\.");
        params.put("shortname", fqdnParts[0]);
        params.put("ad_domain", fqdnParts[fqdnParts.length - 2] + "." + fqdnParts[fqdnParts.length - 1]);
        params.put("drive_letter", partition.charAt(0));
        params.put("new_disk_size_gb", newSize);
        params.put("umgebung", server.getCloud().getName().split("\\.")[0].replace("vcenter",""));

        createJob(windows_partition_change_identifier, server, params, new HashMap<>());
    }

    public void windowsMaintenaceMode(final Long serverId, final String maintenanceModeEnd, final String win_maintenace_mode_identifier) {
        Server server = getServerOrThrow(serverId);

        Map<String, Object> params = new HashMap<>();
        params.put("wartungsmodus_ende", maintenanceModeEnd);
        params.put("requester_username",AuthUtils.getUsername());
        params.put("fqdn", server.getFqdn());
        String[] fqdnParts = server.getFqdn().split("\\.");
        params.put("shortname", fqdnParts[0]);
        params.put("ad_domain", fqdnParts[fqdnParts.length - 2] + "." + fqdnParts[fqdnParts.length - 1]);
        params.put("vm_name", server.getName());
        params.put("vcenter_hostname", server.getCloud().getName());

        createJob(win_maintenace_mode_identifier, server, params, new HashMap<>());
    }

    public void windowsMaintenaceModeEnd(final Long serverId, final String win_maintenace_mode_end_identifier) {
        Server server = getServerOrThrow(serverId);

        Map<String, Object> params = new HashMap<>();
        params.put("servers", server.getFqdn());

        createJob(win_maintenace_mode_end_identifier, server, params, new HashMap<>());
    }

    public void windowsServer(final Map<?, ?> fqdnBuildingBlocks, final Map<?, ?> serverTypeMap, final String categoryType, final int ram, final int cpu, final List<Map<String, Object>> disks, final Long networkGroupId, final Long applicationServiceId, final String osVersion, String nonPostgresReason, final Map<String, Map<?, ?>> dbParams, final String order_windows_server_identifier) {
        Appservice appservice = getAppserviceOrThrow(applicationServiceId);
        NetworkGroup networkGroup = getNetworkGroupOrThrow(networkGroupId);
        boolean nonOss = false;

        if (appservice.getBusinessServiceNumbers() == null || appservice.getBusinessServiceNumbers().isEmpty()) {
            throw new BusinessValidationException("Der Windows Server kann nicht bestellt werden, da dem ausgewählten Anwendungsservice kein Serviceangebot zugeordnet ist. Bitte lassen Sie das Serviceangebot in ServiceNow ergänzen.");
        }

        List<String> bsnList = List.of(appservice.getBusinessServiceNumbers().split(","));

        Map<String, Object> params = new HashMap<>();

        // calculate FQDN
        String serverType;
        if (serverTypeMap != null && !serverTypeMap.get("kenner").toString().isEmpty()) {
            serverType = serverTypeMap.get("kenner").toString();
        } else {
            serverType = "wi";
        }

        if (categoryType.equals("DB")) {
            Map<?, ?> dbTypeParams = dbParams.get("mssql");
            params.put("mssql_install", true);
            params.put("db_type", "mssql");
            params.put("mssql_serversort", dbTypeParams.get("mssql_serversort").toString());
        }

        String fqdn = infobloxService.calculateFqdn(fqdnBuildingBlocks.get("prefix").toString(), fqdnBuildingBlocks.get("application").toString(), serverType,
                applicationServiceId, (Integer) fqdnBuildingBlocks.get("customNumber"), fqdnBuildingBlocks.get("domain").toString(), null);

        final String adDomain = Objects.equals(fqdnBuildingBlocks.get("domain").toString(), "srv.muenchen.de") ?
                "muenchen.de" : Objects.equals(fqdnBuildingBlocks.get("domain").toString(), "testlhm.de") ? "testlhm.de" : "NOTVALID";

        DbType targetDbType = null;

        if ((categoryType.equals("DB") || categoryType.equals("Mixed")) && dbParams != null) {
            nonOss = true;
            targetDbType = DbType.MSSQL;
            final AuthUtils.AuthUserInfo currentUserInfo = AuthUtils.getCurrentUserInfo();
            if (nonPostgresReason != null) {
                nonPostgresReason = formatNonPostgresJustification(
                        "mssql",
                        appservice.getName(),
                        appservice.getSysId(),
                        appservice.getId(),
                        fqdn,
                        currentUserInfo.name(),
                        currentUserInfo.username(),
                        currentUserInfo.department(),
                        currentUserInfo.email(),
                        nonPostgresReason
                );
            }
        }

        params.put("fqdn", fqdn);
        params.put("service", bsnList);
        params.put("service_owner", List.of(appservice.getOwnedBy().getUsername(), appservice.getServiceOwnerDelegate() != null ? appservice.getServiceOwnerDelegate().getUsername() : ""));
        params.put("bsn_desc", appservice.getName());
        params.put("application_service_environment", appservice.getEnvironment());
        params.put("application_service_number", appservice.getNumber());
        params.put("application_service", appservice.getName());
        params.put("requester_username", AuthUtils.getUsername());
        params.put("is_microsegmented", appservice.getCswEnforced());
        params.put("check_mk_loc", "mia");
        params.put("foreman_location", "MIA");
        params.put("funktionsgruppe", networkGroup.getName());
        params.put("ad_domain", adDomain);
        params.put("operatingsystem", osVersion);
        if (osVersion.equals("Windows Server 2025")) {
            params.put("image", "w2025tmpl_latest");
        } else if (osVersion.equals("Windows Server 2022")) {
            params.put("image", "w2022tmpl_latest");
        } else {
            throw new BusinessValidationException("Unsupported operating system version: " + osVersion);
        }
        params.put("cpus", cpu);
        params.put("memory_mb", ram * 1024);
        if (categoryType.equals("Standard")) {
            params.put("disk_size_0", disks.getFirst().get("size"));
        } else if (categoryType.equals("DB")) {
            params.put("disk_size_0", 100);
            for (int i = 0; i < disks.size(); i++) {
                params.put("disk_size_" + (i + 1), disks.get(i).get("size"));
            }
        }

        createJobForNewServer(order_windows_server_identifier, fqdn, appservice, params, nonPostgresReason, nonOss, targetDbType);
    }

    // -----------------------------------------------------------------------------------------------------------------
    // DB JOBs
    // -----------------------------------------------------------------------------------------------------------------
    public void createOracleBackup(final Long serverId, final String flag, final String oracle_backup_identifier) {
        Server server = getServerOrThrow(serverId);

        Map<String, Object> params = new HashMap<>();
        params.put("server", server.getFqdn());
        params.put("user_name", AuthUtils.getUsername());
        params.put("flag", flag);
        params.put("RAC", "N");

        createJob(oracle_backup_identifier, server, params, new HashMap<>());
    }

    // -----------------------------------------------------------------------------------------------------------------
    // ANSIBLE JOBs
    // -----------------------------------------------------------------------------------------------------------------
    public void ansibleUserAdd(final String account_name, final Long serverId, final String ansible_user_add_identifier) {
        final Server server = getServerOrThrow(serverId);
        final User user = getCurrentUserOrThrow();
        if (!JobUtils.isItmDepartment(user.getDepartment())) {
            throw new AccessDeniedException("Only users from ITM are allowed to perform this action.");
        }

        // divide servers into linux and windows servers
        List<Server> linuxServers = new ArrayList<>();
        if (server.getRoleLinux()) {
            linuxServers.add(server);
        }

        List<Server> windowsServers = new ArrayList<>();
        if (server.getRoleWindows()) {
            windowsServers.add(server);
        }

        Map<String, Object> params = new HashMap<>();
        params.put("account_name", account_name);
        params.put("linux_servers", linuxServers.stream().map(Server::getFqdn).toList());
        params.put("windows_servers", windowsServers.stream().map(Server::getFqdn).toList());
        params.put("requester_username", AuthUtils.getUsername());
        params.put("requester_organization", JobUtils.removeItmPrefix(user.getDepartment()));

        createJob(ansible_user_add_identifier, server, params, new HashMap<>());
    }

    public void ansibleUserRemove(final String account_name, final String ansible_user_remove_identifier) {
        final User user = getCurrentUserOrThrow();
        final String[] departmentParts = user.getDepartment().split("-");
        if (!JobUtils.isItmDepartment(user.getDepartment())) {
            throw new AccessDeniedException("Only users from ITM are allowed to perform this action.");
        }

        Map<String, Object> params = new HashMap<>();
        params.put("account_name", account_name);
        params.put("requester_username", AuthUtils.getUsername());
        params.put("requester_organization", JobUtils.removeItmPrefix(user.getDepartment()));

        createJob(ansible_user_remove_identifier, null, params, new HashMap<>());
    }


    // -----------------------------------------------------------------------------------------------------------------
    // LOADBALANCER JOBs
    // -----------------------------------------------------------------------------------------------------------------
    public void loadbalancerF5(final Map<String, Object> awxExtraVars, final String loadbalancer_f5_identifier) {

        final Map<String, Object> appserviceMap = (Map<String, Object>) awxExtraVars.get("appservice");
        final Long appserviceId = Long.valueOf(appserviceMap.get("id").toString());
        final Appservice appservice = getAppserviceOrThrow(appserviceId);

        // rename x_forwarded_for to x-forwarded-for because frontend Typescript doesn't support dashes in vars
        List<Map<String, Object>> listenerMaps = (List<Map<String, Object>>) awxExtraVars.get("listener");
        for (Map<String, Object> listenerMap : listenerMaps) {
            if (listenerMap.containsKey("x_forwarded_for")) {
                listenerMap.put("x-forwarded-for", listenerMap.get("x_forwarded_for"));
                listenerMap.remove("x_forwarded_for");
            }
        }

        // convert member ports to individual members with port, but avoid duplicates (same ip:port)
        List<Map<String, Object>> serverPools = (List<Map<String, Object>>) awxExtraVars.get("server_pools");
        List<Map<String, Object>> memberList = (List<Map<String, Object>>) serverPools.getFirst().get("member");

        // collect existing ip:port pairs from members that already have a single 'port'
        final Set<String> existingIpPort = new HashSet<>();
        for (Map<String, Object> m : memberList) {
            if (m.containsKey("port") && m.get("ip") != null && m.get("port") != null) {
                existingIpPort.add(m.get("ip").toString() + ":" + m.get("port").toString());
            }
        }

        List<Map<String, Object>> newMemberList = new ArrayList<>();
        for (Map<String, Object> member : memberList) {
            if (!member.containsKey("ports")) continue;
            String name = member.get("name").toString();
            String ip = member.get("ip").toString();
            List<?> ports = (List<?>) member.get("ports");
            if (ports == null) continue;
            for (Object portObj : ports) {
                if (portObj == null) continue;
                String portStr = portObj.toString();
                String key = ip + ":" + portStr;
                // only add if this ip:port combination is not already present
                if (existingIpPort.add(key)) {
                    Map<String, Object> newMember = new HashMap<>();
                    newMember.put("name", name);
                    newMember.put("ip", ip);
                    // try to keep numeric type if possible
                    try {
                        newMember.put("port", Integer.parseInt(portStr));
                    } catch (NumberFormatException e) {
                        newMember.put("port", portStr);
                    }
                    newMemberList.add(newMember);
                }
            }
        }

        memberList.addAll(newMemberList);
        // remove all members that still have key 'ports' instead of 'port'
        memberList.removeIf(member -> member.containsKey("ports"));

        Map<String, Object> params = new HashMap<>();
        params.put("dns", awxExtraVars.get("dns"));
        params.put("listener", listenerMaps);
        params.put("server_pools", serverPools);
        params.put("requester_username", AuthUtils.getUsername());
        params.put("organisational_unit", AuthUtils.getCurrentUserInfo().department());
        params.put("application_service", appservice.getName());
        params.put("application_service_number", appservice.getNumber());
        Map<String, String> ibs342map = new HashMap<>();
        switch (appservice.getUsedFor()) {
            case "Production" -> ibs342map.put("environment", "prod");
            case "Test", "Development" -> ibs342map.put("environment", "test");
            case "Training" -> ibs342map.put("environment", "schulung");
            default -> {}
        }
        params.put("ibs342", ibs342map);
        params.put("csw_enforced", appservice.getCswEnforced());

        final String dns = awxExtraVars.get("dns").toString();
        createJob(loadbalancer_f5_identifier, null, appservice, params, new HashMap<>(), job -> job.setHostname(dns));
    }

    public void loadbalancerF5ChangePoolMembers(final Long lbVirtualServerId, final String poolName,
                                                 final List<Map<String, Object>> added, final List<Map<String, Object>> removed,
                                                 final String identifier) {
        final LbVirtualServer lvs = lbVirtualServerRepository.findById(lbVirtualServerId)
                .orElseThrow(() -> new NoSuchElementException("Loadbalancer not found: " + lbVirtualServerId));

        final Appservice appservice = requireSingleAppservice(lvs.getAppservices(),
                "Pool members can only be changed for loadbalancers assigned to exactly one application service.");

        final LbPool pool = lvs.getPoolRefs().stream()
                .map(LbVirtualServerPoolRef::getPool)
                .filter(p -> poolName.equals(p.getName()))
                .findFirst()
                .orElseThrow(() -> new NoSuchElementException("Pool " + poolName + " not found on this loadbalancer."));

        final Set<String> removedKeys = removed.stream()
                .map(r -> r.get("ip").toString().trim() + ":" + r.get("port").toString().trim())
                .collect(Collectors.toSet());

        final List<LbPoolMember> currentMembers = pool.getMembers() != null ? pool.getMembers() : List.of();
        final List<Map<String, Object>> finalMembers = new ArrayList<>();
        final Set<String> memberKeys = new HashSet<>();
        final Set<String> matchedRemovedKeys = new HashSet<>();
        for (final LbPoolMember member : currentMembers) {
            final String key = member.getIp() + ":" + member.getPort();
            if (removedKeys.contains(key)) {
                matchedRemovedKeys.add(key);
                continue;
            }
            memberKeys.add(key);
            final Map<String, Object> memberMap = new HashMap<>();
            memberMap.put("address", member.getIp());
            memberMap.put("port", member.getPort());
            memberMap.put("name", member.getServer() != null ? member.getServer().getName() : member.getIp());
            finalMembers.add(memberMap);
        }
        if (!matchedRemovedKeys.equals(removedKeys)) {
            throw new IllegalArgumentException("One or more members to remove were not found in the pool.");
        }

        for (final Map<String, Object> addedMember : added) {
            final long addedServerId = Long.parseLong(addedMember.get("server_id").toString());
            final int port = Integer.parseInt(addedMember.get("port").toString());
            final Server server = getServerOrThrow(addedServerId);
            final String ip = server.getGuestToolsIpAddress();
            if (ip == null || ip.isBlank()) {
                throw new IllegalArgumentException("Server " + server.getName() + " has no IP address and cannot be added as a pool member.");
            }
            final String key = ip + ":" + port;
            if (!memberKeys.add(key)) {
                throw new IllegalArgumentException("Member " + key + " is already part of the pool.");
            }
            final Map<String, Object> memberMap = new HashMap<>();
            memberMap.put("address", ip);
            memberMap.put("port", port);
            memberMap.put("name", server.getName());
            finalMembers.add(memberMap);
        }

        final Map<String, Object> params = new HashMap<>();
        params.put("requester_username", AuthUtils.getUsername());
        params.put("organisational_unit", AuthUtils.getCurrentUserInfo().department());
        params.put("application_service", appservice.getName());
        params.put("application_service_number", appservice.getNumber());
        params.put("csw_enforced", appservice.getCswEnforced());
        final Map<String, String> ibs342map = new HashMap<>();
        switch (appservice.getUsedFor()) {
            case "Production" -> ibs342map.put("environment", "prod");
            case "Test", "Development" -> ibs342map.put("environment", "test");
            case "Training" -> ibs342map.put("environment", "schulung");
            default -> {}
        }
        params.put("ibs342", ibs342map);
        params.put("pool_name", poolName);
        final Map<String, Object> poolParam = new HashMap<>();
        poolParam.put("members", finalMembers);
        params.put("pool", poolParam);

        createJob(identifier, null, appservice, params, new HashMap<>(), job -> {
            job.setHostname(poolName);
            job.setLbVirtualServer(lvs);
        });
    }

    public void loadbalancerF5Delete(final Long lbVirtualServerId, final String identifier) {
        final LbVirtualServer lvs = lbVirtualServerRepository.findById(lbVirtualServerId)
                .orElseThrow(() -> new NoSuchElementException("Loadbalancer not found: " + lbVirtualServerId));

        final Appservice appservice = requireSingleAppservice(lvs.getAppservices(),
                "Loadbalancer can only be deleted for loadbalancers assigned to exactly one application service.");

        final Map<String, Object> params = new HashMap<>();
        params.put("requester_username", AuthUtils.getUsername());
        params.put("organisational_unit", AuthUtils.getCurrentUserInfo().department());
        params.put("application_service", appservice.getName());
        params.put("application_service_number", appservice.getNumber());
        params.put("csw_enforced", appservice.getCswEnforced());
        final Map<String, String> ibs342map = new HashMap<>();
        switch (appservice.getUsedFor()) {
            case "Production" -> ibs342map.put("environment", "prod");
            case "Test", "Development" -> ibs342map.put("environment", "test");
            case "Training" -> ibs342map.put("environment", "schulung");
            default -> {}
        }
        params.put("ibs342", ibs342map);
        params.put("listener", lvs.getName());

        createJob(identifier, null, appservice, params, new HashMap<>(), job -> {
            job.setHostname(lvs.getName());
            job.setLbVirtualServer(lvs);
        });
    }

    // -----------------------------------------------------------------------------------------------------------------
    // Openshift JOBs
    // -----------------------------------------------------------------------------------------------------------------
    public void openshiftNamespaceOrder(final Map<String, Object> awxExtraVars,
                                        final String openshift_namespace_order_identifier,
                                        final Appservice appservice,
                                        final KubernetesCluster cluster) {
        final String capAdmins = appservice.getChangeGroup() == null
                ? ""
                : appservice.getChangeGroup().getUsers().stream()
                .map(User::getUsername)
                .collect(Collectors.joining(","));

        final Map<String, Object> params = new HashMap<>();
        params.put("cap_admins", capAdmins);
        params.put("projects_serviceid", appservice.getNumber());
        params.put("application_service_environment", appservice.getEnvironment().name());
        params.put("cap_project", awxExtraVars.get("namespaceName"));
        params.put("cap_projectdescription", awxExtraVars.get("description"));
        params.put("cap_node_selector", awxExtraVars.get("nodeSelector"));
        params.put("cap_ingress_type", awxExtraVars.get("ingress"));
        params.put("cap_memrequest", awxExtraVars.get("memoryLimit"));
        params.put("cap_podlimit", awxExtraVars.get("podLimit"));
        params.put("cap_pvlimit", awxExtraVars.get("pvLimit"));
        params.put("cap_logging", awxExtraVars.get("logging"));
        params.put("cap_quayorga", awxExtraVars.get("quayOrga"));

        final String namespaceName = (String) params.get("cap_project");

        createJob(openshift_namespace_order_identifier, null, appservice, params, new HashMap<>(), job -> {
            job.setHostname(namespaceName);
            job.setKubernetesCluster(cluster);
        });
    }

    public KubernetesCluster findOpenshiftClusterForAppservice(final Appservice appservice) {
        final EnvironmentType clusterEnvironment = switch (appservice.getEnvironment()) {
            case C, K -> EnvironmentType.K;
            case P -> EnvironmentType.P;
            default -> null;
        };
        if (clusterEnvironment == null) {
            throw new BusinessValidationException("Der Openshift Namespace kann nicht bestellt werden, da es für die Umgebung "
                    + appservice.getEnvironment() + " des Anwendungsservices keinen Openshift Cluster gibt.");
        }

        final List<KubernetesCluster> clusters = kubernetesClusterRepository.findAll().stream()
                .filter(cluster -> cluster.getEnvironment() == clusterEnvironment)
                .toList();
        if (clusters.size() != 1) {
            log.warn("Expected exactly one Openshift cluster with environment {}, found {}", clusterEnvironment, clusters.size());
            throw new BusinessValidationException("Der Openshift Namespace kann nicht bestellt werden, da kein eindeutiger Openshift Cluster für die Umgebung "
                    + clusterEnvironment + " gefunden wurde.");
        }
        return clusters.getFirst();
    }

    public void openshiftNamespaceDelete(final Long kubernetesNamespaceId, final String identifier) {
        final KubernetesNamespace namespace = kubernetesNamespaceRepository.findByIdWithDetails(kubernetesNamespaceId)
                .orElseThrow(() -> new NoSuchElementException("Openshift Namespace not found: " + kubernetesNamespaceId));

        final Appservice appservice = requireSingleAppservice(namespace.getAppservices(),
                "Openshift Namespace can only be deleted for namespaces assigned to exactly one application service.");

        final Map<String, Object> params = new HashMap<>();
        params.put("application_service_environment", appservice.getEnvironment().name());
        params.put("cap_project", namespace.getName());

        createJob(identifier, null, appservice, params, new HashMap<>(), job -> {
            job.setHostname(namespace.getName());
            job.setKubernetesNamespace(namespace);
        });
    }

    // -----------------------------------------------------------------------------------------------------------------
    // Paketshop JOBs
    // -----------------------------------------------------------------------------------------------------------------
    private static final String PAKETSHOP_REPO_VAR = "control_paketshop_repos_repo";

    public void paketshopRepoCreate(final String identifier, final String name, final Long appserviceId,
                                    final String upstreamUrl, final Boolean upstreamAllPackages,
                                    final String upstreamUser, final String upstreamPassword,
                                    final String gpgkeyLocation, final boolean selfOnly) {
        final Appservice appservice = getAppserviceOrThrow(appserviceId);

        final Map<String, Object> repo = new HashMap<>();
        repo.put("name", name);
        repo.put("group", "lhm-cm-" + appservice.getNumber() + "-admin");
        repo.put("self_only", selfOnly);
        putIfNotNull(repo, "upstream-url", upstreamUrl);
        putIfNotNull(repo, "upstream-all-packages", upstreamAllPackages);
        putIfNotNull(repo, "upstream-user", upstreamUser);
        putIfNotNull(repo, "upstream-password", upstreamPassword);
        putIfNotNull(repo, "gpgkey-location", gpgkeyLocation);

        final Map<String, Object> params = new HashMap<>();
        params.put(PAKETSHOP_REPO_VAR, repo);

        createJob(identifier, null, appservice, params, new HashMap<>(), job -> job.setHostname(name));
    }

    public void paketshopRepoCopy(final String identifier, final String name, final Repository copyFrom) {
        final Map<String, Object> repo = new HashMap<>();
        repo.put("name", name);
        repo.put("copy-from", copyFrom.getName());

        final Map<String, Object> params = new HashMap<>();
        params.put(PAKETSHOP_REPO_VAR, repo);

        createJob(identifier, null, getSingleAppserviceOrThrow(copyFrom), params, new HashMap<>(), job -> {
            job.setHostname(name);
            job.setRepository(copyFrom);
        });
    }

    @Transactional
    public void paketshopReposDelete(final String identifier, final List<Repository> repositories) {
        repositories.forEach(repository -> paketshopRepoDelete(identifier, repository));
    }

    public void paketshopRepoDelete(final String identifier, final Repository repository) {
        final Map<String, Object> params = new HashMap<>();
        params.put(PAKETSHOP_REPO_VAR, Map.of("name", repository.getName()));

        createJob(identifier, null, getSingleAppserviceOrThrow(repository), params, new HashMap<>(), job -> {
            job.setHostname(repository.getName());
            job.setRepository(repository);
        });
    }

    @Transactional
    public void paketshopRepoAttach(final String identifier, final Repository repository, final boolean enabled,
                                    final boolean gpgcheck, final List<Server> servers) {
        final Map<String, Object> repo = new HashMap<>();
        repo.put("name", repository.getName());
        repo.put("enabled", enabled);
        repo.put("gpgcheck", gpgcheck);

        for (Server server : servers) {
            final Map<String, Object> params = new HashMap<>();
            params.put(PAKETSHOP_REPO_VAR, repo);
            params.put("control_paketshop_repos_systems", List.of(server.getFqdn()));
            createPaketshopServerJob(identifier, repository, server, params);
        }
    }

    @Transactional
    public void paketshopRepoDetach(final String identifier, final Repository repository, final List<Server> servers) {
        for (Server server : servers) {
            final Map<String, Object> params = new HashMap<>();
            params.put(PAKETSHOP_REPO_VAR, Map.of("name", repository.getName()));
            params.put("control_paketshop_repos_systems", List.of(server.getFqdn()));
            createPaketshopServerJob(identifier, repository, server, params);
        }
    }

    private void createPaketshopServerJob(final String identifier, final Repository repository, final Server server,
                                          final Map<String, Object> params) {
        createJob(identifier, server, getSingleAppserviceOrThrow(repository), params, new HashMap<>(), job -> {
            job.setHostname(repository.getName());
            job.setRepository(repository);
        });
    }

    private Appservice getSingleAppserviceOrThrow(final Repository repository) {
        if (repository.getAppservices() == null || repository.getAppservices().size() != 1) {
            throw new AccessDeniedException("Repository must be assigned to exactly one Application Service.");
        }
        return repository.getAppservices().iterator().next();
    }

    // -----------------------------------------------------------------------------------------------------------------
    // AWX ORG/TEAM JOBs
    // -----------------------------------------------------------------------------------------------------------------

    public void awxCreateOrEditOrg(final String identifier, final String orgname,
                                    final List<String> staticAdmins, final List<String> ldapAdmins, final boolean edit) {
        final Map<String, Object> params = new HashMap<>();
        params.put("org_name", orgname);
        params.put("team_name", "");
        params.put("org_admins", Map.of("static", staticAdmins, "ldap", ldapAdmins));
        params.put("requesting_user", AuthUtils.getCurrentUserName());
        params.put("OrgOrTeam", "Organisation");
        params.put("action", edit ? "Bearbeiten" : "Erstellen");

        createAwxOrgTeamJob(identifier, params, orgname, "ensure_org");
    }

    public void awxCreateOrEditTeam(final String identifier, final String teamname, final String teamorg,
                                    final List<String> staticUsers, final List<String> ldapUsers, final boolean edit) {
        final Map<String, Object> params = new HashMap<>();
        params.put("org_name", "");
        params.put("team_name", teamname);
        params.put("team_organization", teamorg);
        params.put("team_users", Map.of("static", staticUsers, "ldap", ldapUsers));
        params.put("requesting_user", AuthUtils.getCurrentUserName());
        params.put("OrgOrTeam", "Team");
        params.put("action", edit ? "Bearbeiten" : "Erstellen");

        createAwxOrgTeamJob(identifier, params, teamname, "ensure_team");
    }

    public void awxRenameOrg(final String identifier, final String orgname, final String newOrgname) {
        final Map<String, Object> params = new HashMap<>();
        params.put("org_name", orgname);
        params.put("team_name", "");
        params.put("new_org_name", newOrgname);
        params.put("requesting_user", AuthUtils.getCurrentUserName());
        params.put("OrgOrTeam", "Organisation");
        params.put("action", "Umbenennen");

        createAwxOrgTeamJob(identifier, params, newOrgname, "rename_org");
    }

    public void awxRenameTeam(final String identifier, final String teamname, final String newTeamname) {
        final Map<String, Object> params = new HashMap<>();
        params.put("org_name", "");
        params.put("team_name", teamname);
        params.put("new_team_name", newTeamname);
        params.put("requesting_user", AuthUtils.getCurrentUserName());
        params.put("OrgOrTeam", "Team");
        params.put("action", "Umbenennen");

        createAwxOrgTeamJob(identifier, params, newTeamname, "rename_team");
    }

    private void createAwxOrgTeamJob(final String identifier, final Map<String, Object> params,
                                     final String hostname, final String awxJobTag) {
        createJob(identifier, null, params, new HashMap<>(), null, null, null, null, job -> {
            job.setAwxJobTags(awxJobTag);
        });
    }

    // -----------------------------------------------------------------------------------------------------------------
    // GREEN-IT JOBs
    // -----------------------------------------------------------------------------------------------------------------
    public Long createGreenItRightsizingJob(final GreenItRightsizing greenItRightsizing) {
        if (greenItRightsizing == null) {
            throw new GreenITIllegalArgumentException("GreenItRightsizing must not be null.");
        }
        if (greenItRightsizing.getServer() == null) {
            throw new GreenITIllegalArgumentException("GreenItRightsizing must have a server.");
        }
        if (greenItRightsizing.getAppservice() == null) {
            throw new GreenITIllegalArgumentException("GreenItRightsizing must have an appservice.");
        }

        final Action action = getActionOrThrow(JobController.GREEN_IT_VMWARE_RIGHTSIZE);
        checkActionEnabled(action);
        final Server server = getServerOrThrow(greenItRightsizing.getServer().getId());

        final Instant startTimeInstant = greenItRightsizing.getStartTime()
                .atZoneSameInstant(ZoneId.of("Europe/Berlin"))
                .toInstant();

        final Map<String, Object> guiVars = new HashMap<>();
        guiVars.put("server.fqdn", server.getFqdn());
        guiVars.put("server.name", server.getName());
        guiVars.put("cpus_current", greenItRightsizing.getCpuCurrent());
        guiVars.put("memory_current", greenItRightsizing.getRamCurrent() / 1024);

        final Map<String, Object> awxExtraVars = new HashMap<>();
        awxExtraVars.put("vcenter_uuid", server.getCloud().getServerGui());
        awxExtraVars.put("memory_new", greenItRightsizing.getRamNew() / 1024);
        awxExtraVars.put("vm_name", server.getName());
        awxExtraVars.put("cpus_new", greenItRightsizing.getCpuNew());

        final Job job = new Job();
        actionToJobMapper.updateJobFromAction(action, job);
        final String actionExtraVars = replaceJobPlaceholderVars(awxExtraVars, job, action.getAwxExtraVars(), guiVars);
        job.setChangeStartDate(startTimeInstant);
        job.setChangeEndDate(startTimeInstant.plusSeconds(1));
        job.setAwxExtraVars(mergeJsonStrings(actionExtraVars, serializeParams(awxExtraVars)));
        job.setServer(server);
        job.setAppService(greenItRightsizing.getAppservice());
        job.setActionIdentifier(action.getIdentifier());
        jobRepository.saveAndFlush(job);
        greenItRightsizing.setJob(job);
        greenItRightsizingRepository.saveAndFlush(greenItRightsizing);
        return job.getId();
    }

    public Long createGreenItShutdownJob(final GreenItShutdown greenItShutdownServer) {
        if (greenItShutdownServer == null) {
            throw new GreenITIllegalArgumentException("GreenItShutdown must not be null.");
        }
        if (greenItShutdownServer.getServer() == null) {
            throw new GreenITIllegalArgumentException("GreenItShutdown must have a server.");
        }
        if (greenItShutdownServer.getAppservice() == null) {
            throw new GreenITIllegalArgumentException("GreenItShutdown must have an appservice.");
        }
        final Action action = getActionOrThrow(JobController.GREEN_IT_VMWARE_SHUTDOWN);
        checkActionEnabled(action);
        final Server server = getServerOrThrow(greenItShutdownServer.getServer().getId());



        final Instant startTimeInstant = greenItShutdownServer.getStartTime()
                .atZoneSameInstant(ZoneId.of("Europe/Berlin"))
                .toInstant();
        final String formattedStartTime = DateTimeFormatter.ofPattern("MM/dd/yy HH:mm:ss")
                .withZone(ZoneId.of("Europe/Berlin"))
                .format(startTimeInstant);


        final Map<String, Object> guiVars = new HashMap<>();
        guiVars.put("server.fqdn", server.getFqdn());
        guiVars.put("server.name", server.getName());

        final Map<String, Object> awxExtraVars = new HashMap<>();
        awxExtraVars.put("vm_name", server.getName());
        awxExtraVars.put("vcenter_uuid", server.getCloud().getServerGui());
        awxExtraVars.put("vm_instance_uuid", server.getInstanceUuid());
        awxExtraVars.put("turned_off_at", formattedStartTime);
        awxExtraVars.put("turned_off_note", "${CHANGE}");

        final Job job = new Job();
        actionToJobMapper.updateJobFromAction(action, job);
        final String actionExtraVars = replaceJobPlaceholderVars(awxExtraVars, job, action.getAwxExtraVars(), guiVars);
        job.setChangeStartDate(startTimeInstant);
        job.setChangeEndDate(startTimeInstant.plusSeconds(1));
        job.setAwxExtraVars(mergeJsonStrings(actionExtraVars, serializeParams(awxExtraVars)));
        job.setServer(server);
        job.setAppService(greenItShutdownServer.getAppservice());
        job.setActionIdentifier(action.getIdentifier());
        jobRepository.saveAndFlush(job);
        greenItShutdownServer.setJob(job);
        greenItShutdownRepository.saveAndFlush(greenItShutdownServer);
        return job.getId();
    }


    // -----------------------------------------------------------------------------------------------------------------
    // STORAGE JOBs
    // -----------------------------------------------------------------------------------------------------------------

    public void storageModifyNfs(UnifiedStorageItemDto nfsItem, int newSize, int newSnapshotPercentage) {
        storageModifyShare(nfsItem.getNfs_mount_path(), JobController.STORAGE_MODIFY_NFS, newSize, newSnapshotPercentage, resolveVolume(nfsItem));
    }

    public void storageModifyCifs(UnifiedStorageItemDto cifsItem, int newSize, int newSnapshotPercentage) {
        storageModifyShare(cifsItem.getCifs_mount_path(), JobController.STORAGE_MODIFY_CIFS, newSize, newSnapshotPercentage, resolveVolume(cifsItem));
    }

    private OntapVolume resolveVolume(UnifiedStorageItemDto item) {
        try {
            return ontapVolumeRepository.findByVolumeUuid(UUID.fromString(item.getUuid())).orElse(null);
        } catch (IllegalArgumentException e) {
            return null;
        }
    }

    private Appservice resolveStorageAppservice(OntapVolume volume) {
        if (volume == null) {
            return null;
        }
        return requireSingleAppservice(volume.getAppservices(),
                "Storage actions can only be performed for volumes assigned to exactly one application service.");
    }

//    private void storageDeleteNfs(UnifiedStorageItemDto nfsItem) {
//        Map<String, Object> params = new HashMap<>();
//        createJob(JobController.STORAGE_DELETE_NFS, null, params, new HashMap<>());
//    }
//
//    private void storageDeleteCifs(UnifiedStorageItemDto cifsItem) {
//        Map<String, Object> params = new HashMap<>();
//        createJob(JobController.STORAGE_DELETE_CIFS, null, params, new HashMap<>());
//    }

    public void storageCreateSnapshotNfs(UnifiedStorageItemDto nfsItem, String usage) {
        storageCreateSnapshotShare(nfsItem.getNfs_mount_path(), "STORAGE_CREATE_SNAPSHOT_NFS", usage, resolveVolume(nfsItem));
    }

    public void storageCreateSnapshotCifs(UnifiedStorageItemDto cifsItem, String usage) {
        storageCreateSnapshotShare(cifsItem.getCifs_mount_path(), "STORAGE_CREATE_SNAPSHOT_CIFS", usage, resolveVolume(cifsItem));
    }

    public void storageDeleteSnapshotNfs(UnifiedStorageItemDto nfsItem, String snapshotName) {
        storageDeleteSnapshotShare(nfsItem.getNfs_mount_path(), "STORAGE_DELETE_SNAPSHOT_NFS", snapshotName, resolveVolume(nfsItem));
    }

    public void storageDeleteSnapshotCifs(UnifiedStorageItemDto cifsItem, String snapshotName) {
        storageDeleteSnapshotShare(cifsItem.getCifs_mount_path(), "STORAGE_DELETE_SNAPSHOT_CIFS", snapshotName, resolveVolume(cifsItem));
    }

    private void storageModifyShare(String mountPath, String jobIdentifier, int newSize, int newSnapshotPercentage, OntapVolume volume) {
        Map<String, Object> params = new HashMap<>();
        if (Objects.equals(jobIdentifier, JobController.STORAGE_MODIFY_NFS)) {
            params.put("MCMPSTRG_MOUNTPATH", mountPath);
        } else {
            params.put("MCMPSTRG_UNCPATH", mountPath);
        }
        params.put("MCMPSTRG_NEW_SIZE_IN_GB", newSize);
        params.put("MCMPSTRG_NEW_SNAPRESERVE_PERCENT", newSnapshotPercentage);

        createJob(jobIdentifier, null, resolveStorageAppservice(volume), params, new HashMap<>(), volumeCustomizer(volume));
    }

    public void storageChangeSnapshotPolicyNfs(UnifiedStorageItemDto nfsItem, String newPolicy) {
        storageChangeSnapshotPolicyShare(nfsItem.getNfs_mount_path(), "STORAGE_CHANGE_SNAPSHOT_POLICY_NFS", newPolicy, resolveVolume(nfsItem));
    }

    public void storageChangeSnapshotPolicyCifs(UnifiedStorageItemDto cifsItem, String newPolicy) {
        storageChangeSnapshotPolicyShare(cifsItem.getCifs_mount_path(), "STORAGE_CHANGE_SNAPSHOT_POLICY_CIFS", newPolicy, resolveVolume(cifsItem));
    }

    public void storageChangeNfsExportPolicy(UnifiedStorageItemDto nfsItem, String fqdn, String permission) {
        Map<String, Object> params = new HashMap<>();
        params.put("MCMPSTRG_MOUNTPATH", nfsItem.getNfs_mount_path());
        params.put("MCMPSTRG_FQDN", fqdn);
        params.put("MCMPSTRG_PERMISSION", permission);
        final OntapVolume nfsVolume = resolveVolume(nfsItem);
        createJob(JobController.STORAGE_CHANGE_NFS_EXPORT_POLICY, null, resolveStorageAppservice(nfsVolume), params, new HashMap<>(), volumeCustomizer(nfsVolume));
    }

    public void storageChangeCifsPermissions(UnifiedStorageItemDto cifsItem, String ad, String permission) {
        Map<String, Object> params = new HashMap<>();
        params.put("MCMPSTRG_AD_OBJECT", ad);
        params.put("MCMPSTRG_PERMISSION", permission);
        params.put("MCMPSTRG_UNCPATH", cifsItem.getCifs_mount_path());

        final OntapVolume cifsVolume = resolveVolume(cifsItem);
        createJob(JobController.STORAGE_CHANGE_CIFS_PERMISSIONS, null, resolveStorageAppservice(cifsVolume), params, new HashMap<>(), volumeCustomizer(cifsVolume));
    }

    private void storageChangeSnapshotPolicyShare(String mountPath, String jobIdentifier, String newPolicy, OntapVolume volume) {
        Map<String, Object> params = new HashMap<>();
        if (Objects.equals(jobIdentifier, "STORAGE_CHANGE_SNAPSHOT_POLICY_NFS")) {
            params.put("MCMPSTRG_MOUNTPATH", mountPath);
        } else {
            params.put("MCMPSTRG_UNCPATH", mountPath);
        }
        params.put("MCMPSTRG_NEW_SNAPSHOT_POLICY", newPolicy);

        createJob(jobIdentifier, null, resolveStorageAppservice(volume), params, new HashMap<>(), volumeCustomizer(volume));
    }

    private void storageCreateSnapshotShare(String mountPath, String jobIdentifier, String usage, OntapVolume volume) {
        Map<String, Object> params = new HashMap<>();
        if (Objects.equals(jobIdentifier, "STORAGE_CREATE_SNAPSHOT_NFS")) {
            params.put("MCMPSTRG_MOUNTPATH", mountPath);
        } else {
            params.put("MCMPSTRG_UNCPATH", mountPath);
        }
        params.put("MCMPSTRG_USAGE", usage);

        createJob(jobIdentifier, null, resolveStorageAppservice(volume), params, new HashMap<>(), volumeCustomizer(volume));
    }

    private void storageDeleteSnapshotShare(String mountPath, String jobIdentifier, String snapshotName, OntapVolume volume) {
        Map<String, Object> params = new HashMap<>();
        if (Objects.equals(jobIdentifier, "STORAGE_DELETE_SNAPSHOT_NFS")) {
            params.put("MCMPSTRG_MOUNTPATH", mountPath);
        } else {
            params.put("MCMPSTRG_UNCPATH", mountPath);
        }
        params.put("MCMPSTRG_SNAPSHOTNAME", snapshotName);

        createJob(jobIdentifier, null, resolveStorageAppservice(volume), params, new HashMap<>(), volumeCustomizer(volume));
    }

    private Consumer<Job> volumeCustomizer(OntapVolume volume) {
        return volume == null ? null : job -> job.setOntapVolume(volume);
    }


    // -----------------------------------------------------------------------------------------------------------------
    // PRIVATE HELPER METHODS
    // -----------------------------------------------------------------------------------------------------------------

    private Appservice requireSingleAppservice(Collection<Appservice> appservices, String errorMessage) {
        if (appservices == null || appservices.size() != 1) {
            throw new IllegalStateException(errorMessage);
        }
        return appservices.iterator().next();
    }

    private boolean handleDBParams(Map<String, Map<?, ?>> dbParams, Map<String, Object> params) {
        if (dbParams.containsKey("mariaPostgresMysqlOracle")) {
            Map<String, List<String>> acceptedDBVersions = new HashMap<>();
            acceptedDBVersions.put("postgresql", List.of("16", "17", "18"));
            acceptedDBVersions.put("mysql", List.of("8.4"));
            acceptedDBVersions.put("mariadb", List.of("11.4"));
            acceptedDBVersions.put("oracle", List.of("19c"));
            Map<String, List<String>> acceptedCharsets = new HashMap<>();
            acceptedCharsets.put("mysql", List.of("utf8mb4", "utf8", "latin1"));
            acceptedCharsets.put("mariadb", List.of("utf8mb4", "utf8", "latin1"));
            acceptedCharsets.put("oracle", List.of("AL32UTF8", "WE8MSWIN1252", "WE8ISO8859P1", "WE8ISO8859P15", "WE8ISO8859P9"));
            Map<?, ?> dbTypeParams = dbParams.get("mariaPostgresMysqlOracle");
            if (!dbTypeParams.get("db_type").toString().matches("mariadb|postgresql|mysql|oracle")) {
                throw new IllegalArgumentException("The database type is invalid.");
            }
            if (!acceptedDBVersions.get(dbTypeParams.get("db_type").toString()).contains(dbTypeParams.get("db_version").toString())) {
                throw new IllegalArgumentException("The database version is invalid.");
            }
            if (!dbTypeParams.get("customer_db_name").toString().matches("^[a-zA-Z0-9_-]{1,20}$") ||
                    !dbTypeParams.get("customer_db_user").toString().matches("^[a-zA-Z0-9_-]{1,20}$")) {
                throw new IllegalArgumentException("The database name or username is invalid.");
            }

            params.put("db_type", dbTypeParams.get("db_type").toString());
            params.put("db_version", dbTypeParams.get("db_version").toString());
            params.put("customer_email", AuthUtils.getUsername() + "@muenchen.de");
            params.put("customer_db_name", dbTypeParams.get("customer_db_name").toString());
            params.put("customer_db_user", dbTypeParams.get("customer_db_user").toString());
            params.put("customer_db_schema", "");
            params.put("customer_db_charset", "");
            if(dbTypeParams.get("db_type").toString().equals("postgresql")) {
                if (!dbTypeParams.get("customer_db_schema").toString().matches("^[a-zA-Z0-9_-]{1,20}$")) {
                    throw new IllegalArgumentException("The database schema is invalid.");
                }
                params.put("customer_db_schema", dbTypeParams.get("customer_db_schema").toString());
                if(dbTypeParams.get("postgis") != null && !((List<?>) dbTypeParams.get("postgis")).isEmpty()) {
                    params.put("postgis", dbTypeParams.get("postgis"));
                } else {
                    params.put("postgis", new ArrayList<>());
                }
            }
            if (dbTypeParams.get("db_type").toString().equals("mysql") || dbTypeParams.get("db_type").toString().equals("mariadb") || dbTypeParams.get("db_type").toString().equals("oracle")) {
                if (!acceptedCharsets.get(dbTypeParams.get("db_type").toString()).contains(dbTypeParams.get("customer_db_charset").toString())) {
                    throw new IllegalArgumentException("The database charset is invalid.");
                }
                params.put("customer_db_charset", dbTypeParams.get("customer_db_charset").toString());
            }
            params.put("conn_dima_admin", dbTypeParams.get("conn_dima_admin"));
            params.put("conn_cap", dbTypeParams.get("conn_cap"));
            params.put("conn_app_server", dbTypeParams.get("conn_app_server"));
            if (dbTypeParams.get("customer_app_server") != null && !((List<?>) dbTypeParams.get("customer_app_server")).isEmpty()) {
                params.put("customer_app_server", dbTypeParams.get("customer_app_server"));
            } else {
                params.put("customer_app_server", new ArrayList<>());
            }
            if(dbTypeParams.get("db_type").toString().equals("oracle")) {
                if (Integer.parseInt(dbTypeParams.get("oracle_datasize").toString()) < 15 ||
                        Integer.parseInt(dbTypeParams.get("oracle_datasize").toString()) > 500) {
                    throw new IllegalArgumentException("The Oracle database size is invalid.");
                }
                params.put("oracle_datasize", Integer.parseInt(dbTypeParams.get("oracle_datasize").toString()));
            }
            final String dbType = dbTypeParams.get("db_type").toString();
            return dbType.equals("oracle") || dbType.equals("mssql");
        } else {
            throw new IllegalArgumentException("Database parameters are missing.");
        }
    }

    private Action getActionOrThrow(String identifier) {
        Action action = actionRepository.findByIdentifier(identifier);
        if (action == null) {
            throw new NoSuchElementException(
                    "Action with identifier " + identifier + " does not exist."
            );
        }
        return action;
    }

    private Server getServerOrThrow(Long serverId) {
        return serverRepository.findById(serverId)
                .orElseThrow(() -> new NoSuchElementException(
                        "Server not found with id " + serverId));
    }

    private User getCurrentUserOrThrow() {
        User user = userRepository.findByUsername(AuthUtils.getUsername());
        if (user == null) {
            throw new NoSuchElementException(
                    "User does not exist."
            );
        }
        return user;
    }

    private Appservice getAppserviceOrThrow(Long applicationServiceId){
        return appserviceRepository.findById(applicationServiceId)
                .orElseThrow(() -> new NoSuchElementException(
                        "Application Service not found with id " + applicationServiceId));
    }

    private static void putIfNotNull(final Map<String, Object> params, final String key, final Object value) {
        if (value != null) {
            params.put(key, value);
        }
    }

    private NetworkGroup getNetworkGroupOrThrow(Long networkGroupId){
        return networkGroupRepository.findById(networkGroupId)
                .orElseThrow(() -> new NoSuchElementException(
                        "Network Group not found with id " + networkGroupId));
    }


    String serializeParams(Map<String, Object> params) {
        try {
            return objectMapper.writerWithDefaultPrettyPrinter().writeValueAsString(params);
        } catch (Exception e) {
            throw new RuntimeException("Fehler beim Serialisieren der Parameter", e);
        }
    }

    String mergeJsonStrings(String... jsonStrings) {
        try {
            Map<String, Object> mergedMap = new HashMap<>();
            for (String json : jsonStrings) {
                if (json != null && !json.isBlank()) {
                    Map<String, Object> map = objectMapper.readValue(
                            json, new TypeReference<>() {
                            }
                    );
                    mergedMap.putAll(map);
                }
            }
            return serializeParams(mergedMap);
        } catch (JacksonException e) {
            throw new IllegalArgumentException("JSON String of AwxExtraVars is malformed (String Placeholders in Quotes? \"${some_var}\")", e);
        }
    }

    String getEndDateFromStartDateAndDurationInMinutes(String startDate, Integer durationInMinutes) {
        if (startDate == null || startDate.isBlank() || durationInMinutes == null || durationInMinutes <= 0) {
            return null;
        }
        try {
            // Beispiel: "17.09.2025 13:48:00"
            DateTimeFormatter formatter = DateTimeFormatter.ofPattern("dd.MM.yyyy HH:mm:ss");
            LocalDateTime startDateTime = LocalDateTime.parse(startDate, formatter);
            LocalDateTime endDateTime = startDateTime.plusMinutes(durationInMinutes);
            return endDateTime.format(formatter);
        } catch (Exception e) {
            throw new RuntimeException(e);
        }
    }

    private static Map<String, Object> flattenPlaceholderVars(final Map<String, Object> params) {
        if (params == null) {
            return null;
        }
        final Map<String, Object> flattened = new HashMap<>(params);
        params.forEach((key, value) -> addNestedPlaceholderVars(flattened, key, value));
        return flattened;
    }

    private static void addNestedPlaceholderVars(final Map<String, Object> target, final String prefix, final Object value) {
        if (value instanceof Map<?, ?> nested) {
            nested.forEach((nestedKey, nestedValue) -> {
                if (nestedValue != null) {
                    final String key = prefix + "." + nestedKey;
                    target.put(key, nestedValue);
                    addNestedPlaceholderVars(target, key, nestedValue);
                }
            });
        }
    }

    private String replaceJobPlaceholderVars(Map<String, Object> descriptionParams, Job job, String ActionExtraVars, Map<String, Object> guiParams) {
        descriptionParams = flattenPlaceholderVars(descriptionParams);
        guiParams = flattenPlaceholderVars(guiParams);
        if (descriptionParams != null) {
            for (Map.Entry<String, Object> entry : descriptionParams.entrySet()) {
                final String placeholder = Pattern.quote("${" + entry.getKey() + "}");
                final String value = entry.getValue() != null ? entry.getValue().toString().trim() : "";
                job.setTitle(job.getTitle() != null ? job.getTitle().replaceAll(placeholder, value).trim() : "");
                job.setDescription(job.getDescription() != null ? job.getDescription().replaceAll(placeholder, value).trim() : "");
                job.setActionTitle(job.getActionTitle() != null ? job.getActionTitle().replaceAll(placeholder, value).trim() : "");
                job.setActionDescription(job.getActionDescription() != null ? job.getActionDescription().replaceAll(placeholder, value).trim() : "");
                job.setActionExecutionTitle(job.getActionExecutionTitle() != null ? job.getActionExecutionTitle().replaceAll(placeholder, value).trim() : "");
                job.setActionExecutionDescription(job.getActionExecutionDescription() != null ? job.getActionExecutionDescription().replaceAll(placeholder, value).trim() : "");
                job.setActionSuccessTitle(job.getActionSuccessTitle() != null ? job.getActionSuccessTitle().replaceAll(placeholder, value).trim() : "");
                job.setActionSuccessDescription(job.getActionSuccessDescription() != null ? job.getActionSuccessDescription().replaceAll(placeholder, value).trim() : "");
                job.setActionErrorTitle(job.getActionErrorTitle() != null ? job.getActionErrorTitle().replaceAll(placeholder, value).trim() : "");
                job.setActionErrorDescription(job.getActionErrorDescription() != null ? job.getActionErrorDescription().replaceAll(placeholder, value).trim() : "");
                job.setChangeJustification(job.getChangeJustification() != null ? job.getChangeJustification().replaceAll(placeholder, value).trim() : "");
                job.setChangeImplementationPlan(job.getChangeImplementationPlan() != null ? job.getChangeImplementationPlan().replaceAll(placeholder, value).trim() : "");
                job.setChangeRiskImpactAnalysis(job.getChangeRiskImpactAnalysis() != null ? job.getChangeRiskImpactAnalysis().replaceAll(placeholder, value).trim() : "");
                job.setChangeBackoutPlan(job.getChangeBackoutPlan() != null ? job.getChangeBackoutPlan().replaceAll(placeholder, value).trim() : "");
                ActionExtraVars = ActionExtraVars != null ? ActionExtraVars.replaceAll(placeholder, entry.getValue().toString()).trim() : "";
            }
        }
        if (guiParams != null) {
            for (Map.Entry<String, Object> entry : guiParams.entrySet()) {
                final String placeholder = Pattern.quote("${" + entry.getKey() + "}");
                final String value = entry.getValue() != null ? entry.getValue().toString().trim() : "";
                job.setTitle(job.getTitle() != null ? job.getTitle().replaceAll(placeholder, value).trim() : "");
                job.setDescription(job.getDescription() != null ? job.getDescription().replaceAll(placeholder, value).trim() : "");
                job.setActionTitle(job.getActionTitle() != null ? job.getActionTitle().replaceAll(placeholder, value).trim() : "");
                job.setActionDescription(job.getActionDescription() != null ? job.getActionDescription().replaceAll(placeholder, value).trim() : "");
                job.setActionExecutionTitle(job.getActionExecutionTitle() != null ? job.getActionExecutionTitle().replaceAll(placeholder, value).trim() : "");
                job.setActionExecutionDescription(job.getActionExecutionDescription() != null ? job.getActionExecutionDescription().replaceAll(placeholder, value).trim() : "");
                job.setActionSuccessTitle(job.getActionSuccessTitle() != null ? job.getActionSuccessTitle().replaceAll(placeholder, value).trim() : "");
                job.setActionSuccessDescription(job.getActionSuccessDescription() != null ? job.getActionSuccessDescription().replaceAll(placeholder, value).trim() : "");
                job.setActionErrorTitle(job.getActionErrorTitle() != null ? job.getActionErrorTitle().replaceAll(placeholder, value).trim() : "");
                job.setActionErrorDescription(job.getActionErrorDescription() != null ? job.getActionErrorDescription().replaceAll(placeholder, value).trim() : "");
                job.setChangeJustification(job.getChangeJustification() != null ? job.getChangeJustification().replaceAll(placeholder, value).trim() : "");
                job.setChangeImplementationPlan(job.getChangeImplementationPlan() != null ? job.getChangeImplementationPlan().replaceAll(placeholder, value).trim() : "");
                job.setChangeRiskImpactAnalysis(job.getChangeRiskImpactAnalysis() != null ? job.getChangeRiskImpactAnalysis().replaceAll(placeholder, value).trim() : "");
                job.setChangeBackoutPlan(job.getChangeBackoutPlan() != null ? job.getChangeBackoutPlan().replaceAll(placeholder, value).trim() : "");
                ActionExtraVars = ActionExtraVars != null ? ActionExtraVars.replaceAll(placeholder, entry.getValue().toString()).trim() : "";
            }
        }
        return ActionExtraVars;
    }

    private String formatNonPostgresJustification(
            final String dbTypeNormalized,
            final String appserviceNameOrNull,
            final String appserviceSnowSysIdOrNull,
            final Long appserviceMcmpIdOrNull,
            final String fqdn,
            final String requestedByName,
            final String requestedByUsername,
            final String requestedByDepartment,
            final String requestedByEmail,
            final String reason
    ) {
        final boolean hasAppserviceName = appserviceNameOrNull != null && !appserviceNameOrNull.isBlank();
        final boolean hasSnowSysId = appserviceSnowSysIdOrNull != null && !appserviceSnowSysIdOrNull.isBlank();
        final boolean hasMcmpId = appserviceMcmpIdOrNull != null;

        final String serviceNowAppserviceUrl = hasSnowSysId
                ? SERVICENOW_BASE_URL + "/nav_to.do?uri=cmdb_ci_service.do?sys_id=" + urlEncode(appserviceSnowSysIdOrNull + "&sysparm_view=EAM")
                : null;

        String baseUrl;
        try {
            baseUrl = ServletUriComponentsBuilder.fromCurrentContextPath().replacePath(null).build().toUriString();
        } catch (Exception e) {
            baseUrl = MCMP_BASE_URL;
        }
        final String mcmpAppserviceUrl = hasMcmpId
                ? baseUrl + "/#/appservice/" + appserviceMcmpIdOrNull
                : null;

        final StringBuilder appserviceBlock = new StringBuilder();
        if (hasAppserviceName || serviceNowAppserviceUrl != null || mcmpAppserviceUrl != null) {
            appserviceBlock.append("<div style=\"font-size:16px;font-weight:700;margin-bottom:8px;\">Anwendungsservice</div>");
            appserviceBlock.append("<ul style=\"margin:0;padding-left:0;list-style-position:inside;font-size:14px;line-height:1.6;\">");

            if (hasAppserviceName) {
                appserviceBlock.append("<li><strong>Name:</strong> ")
                        .append(escapeHtml(appserviceNameOrNull))
                        .append("</li>");
            }

            if (serviceNowAppserviceUrl != null || mcmpAppserviceUrl != null) {
                appserviceBlock.append("<li><strong>Links:</strong> ");

                boolean linkAdded = false;
                if (serviceNowAppserviceUrl != null) {
                    appserviceBlock.append("<a href=\"")
                            .append(escapeHtml(serviceNowAppserviceUrl))
                            .append("\">ServiceNow</a>");
                    linkAdded = true;
                }
                if (mcmpAppserviceUrl != null) {
                    if (linkAdded) {
                        appserviceBlock.append(" | ");
                    }
                    appserviceBlock.append("<a href=\"")
                            .append(escapeHtml(mcmpAppserviceUrl))
                            .append("\">MCMP</a>");
                }

                appserviceBlock.append("</li>");
            }

            appserviceBlock.append("</ul>");
        }


        return String.format(
                """
                <html>
                  <head>
                    <meta charset="UTF-8">
                  </head>
                  <body style="margin:0;padding:0;background-color:#f4f6f8;">
                    <table role="presentation" width="100%%" cellspacing="0" cellpadding="0" border="0" style="background-color:#f4f6f8;">
                      <tr>
                        <td align="center" style="padding:24px 16px;">
                          <table role="presentation" width="640" cellspacing="0" cellpadding="0" border="0" style="width:640px;max-width:640px;background-color:#ffffff;border:1px solid #e5e7eb;">
                            <tr>
                              <td style="padding:24px 24px 16px 24px;font-family:'Segoe UI',Arial,sans-serif;color:#111827;">
                                <div style="font-size:18px;font-weight:700;line-height:1.3;">Neue Datenbankbestellung</div>
                                <div style="margin-top:8px;font-size:14px;line-height:1.6;">
                                  Es wurde ein neuer <strong>%s</strong>-Datenbankserver in der MCMP bestellt.
                                </div>
                              </td>
                            </tr>
                            <tr>
                              <td style="padding:0 24px 8px 24px;font-family:'Segoe UI',Arial,sans-serif;color:#111827;">
                                %s
                              </td>
                            </tr>
                            <tr>
                              <td style="padding:8px 24px 8px 24px;font-family:'Segoe UI',Arial,sans-serif;color:#111827;">
                                <div style="font-size:16px;font-weight:700;margin-bottom:8px;">Serverdetails</div>
                                <ul style="margin:0;padding-left:0;list-style-position:inside;font-size:14px;line-height:1.6;">
                                  <li><strong>FQDN:</strong> %s</li>
                                  <li><strong>Beantragt von:</strong>
                                    <ul style="margin-top:4px;padding-left:20px;list-style-type:circle;">
                                      <li><strong>Name:</strong> %s</li>
                                      <li><strong>Username:</strong> %s</li>
                                      <li><strong>Abteilung:</strong> %s</li>
                                      <li><strong>Email:</strong> <a href="mailto:%s?subject=%s">%s</a></li>
                                    </ul>
                                  </li>
                                </ul>
                              </td>
                            </tr>
                            <tr>
                              <td style="padding:8px 24px 24px 24px;font-family:'Segoe UI',Arial,sans-serif;color:#111827;">
                                <div style="font-size:16px;font-weight:700;margin-bottom:8px;">Begründung (Angabe aus der Bestellung)</div>
                                <div style="font-size:14px;line-height:1.6;color:#111827;">%s</div>
                              </td>
                            </tr>
                          </table>
                        </td>
                      </tr>
                    </table>
                  </body>
                </html>
                """,
                escapeHtml(dbTypeNormalized),
                appserviceBlock,
                escapeHtml(fqdn),
                escapeHtml(requestedByName),
                escapeHtml(requestedByUsername),
                escapeHtml(requestedByDepartment),
                escapeHtml(requestedByEmail),
                urlEncode("Bestellung " + fqdn),
                escapeHtml(requestedByEmail),
                nl2brEscaped(reason)
        );
    }

    private static String escapeHtml(final String input) {
        if (input == null) return "";
        return input
                .replace("&", "&amp;")
                .replace("<", "&lt;")
                .replace(">", "&gt;")
                .replace("\"", "&quot;")
                .replace("'", "&#39;");
    }

    private static String nl2brEscaped(final String input) {
        if (input == null) return "";
        return escapeHtml(input).replace("\r\n", "\n").replace("\n", "<br/>");
    }

    private static String urlEncode(final String input) {
        if (input == null) return "";
        return URLEncoder.encode(input, StandardCharsets.UTF_8).replace("+", "%20");
    }


}
