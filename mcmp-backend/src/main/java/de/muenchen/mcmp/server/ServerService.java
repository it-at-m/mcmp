package de.muenchen.mcmp.server;

import de.muenchen.mcmp.appservice.Appservice;
import de.muenchen.mcmp.appservice.AppserviceService;
import de.muenchen.mcmp.common.OffsetBasedPageRequest;
import de.muenchen.mcmp.config.app.AppConfigCacheService;
import de.muenchen.mcmp.job.ActiveGreenItJob;
import de.muenchen.mcmp.job.JobRepository;
import de.muenchen.mcmp.repository.PaketshopEnvironmentRule;
import de.muenchen.mcmp.repository.RepositoryRepository;
import de.muenchen.mcmp.security.AuthUtils;
import de.muenchen.mcmp.security.UserRoles;
import de.muenchen.mcmp.types.EnvironmentType;
import jakarta.persistence.EntityNotFoundException;
import lombok.AllArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.data.domain.Page;
import org.springframework.data.domain.Pageable;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Propagation;
import org.springframework.transaction.annotation.Transactional;

import java.time.OffsetDateTime;
import java.util.ArrayList;
import java.util.List;
import java.util.Optional;

@Slf4j
@Service
@AllArgsConstructor
public class ServerService {

    private final ServerRepository repository;
    private final ServerMapper serverMapper;
    private final AppserviceService appserviceService;
    private final ServerRepository serverRepository;
    private final JobRepository jobRepository;
    private final AppConfigCacheService appConfigCacheService;
    private final RepositoryRepository repositoryRepository;

    public Page<ServerListDTO> getVisibleServers(final int offset, final int limit,
                                                 final String sortBy, final String sortOrder, final String search,
                                                 final List<String> status, final String os, final boolean favorites) {
        final Pageable pageable = (limit == -1) ? Pageable.unpaged() : new OffsetBasedPageRequest(offset, limit);
        final UserRoles userRoles = AuthUtils.getCurrentUserRoles();
        final OsFilter osFilter = new OsFilter(os);
        final boolean noAppservice = "no-appservice".equals(os);
        String cleanedSearch = null;
        if (search != null) {
            cleanedSearch = search.trim()
                    .replace("\\", "\\\\")
                    .replace("%", "\\%")
                    .replace("_", "\\_");
        }
        return repository.findVisibleServers(
                userRoles.getUsername(),
                userRoles.hasAdminRole(),
                userRoles.hasReadonlyRole(),
                userRoles.hasLinuxRole(),
                userRoles.hasWindowsRole(),
                userRoles.hasOracleRole(),
                userRoles.hasNonOracleRole(),
                userRoles.hasSecurityRole(),
                userRoles.hasOperatorRole(),
                userRoles.hasNetworkRole(),
                cleanedSearch,
                status,
                osFilter.isLinux(),
                osFilter.isMngLinux(),
                osFilter.isWindows(),
                osFilter.isMngWindows(),
                osFilter.isWindowsClient(),
                osFilter.isOracle(),
                osFilter.isNonOracle(),
                osFilter.isUnmanaged(),
                noAppservice,
                osFilter.isVirtualAppliance(),
                favorites,
                sortBy,
                sortOrder,
                pageable
        ).map(this::mapProjectionToDTO);
    }

    @Transactional
    public void addServerToFavorites(final Long serverId) {
        final String username = AuthUtils.getCurrentUserRoles().getUsername();
        log.debug("Adding server {} to favorites for user {}", serverId, username);
        repository.addServerToFavorites(serverId, username);
    }

    @Transactional
    public void removeServerFromFavorites(final Long serverId) {
        final String username = AuthUtils.getCurrentUserRoles().getUsername();
        log.debug("Removing server {} from favorites for user {}", serverId, username);
        repository.removeServerFromFavorites(serverId, username);
    }

    public List<ServerListExtendedDTO> findServersByAppserviceId(final Long appserviceId) {
        checkAppserviceExists(appserviceId);

        final UserRoles userRoles = AuthUtils.getCurrentUserRoles();
        return repository.findServersByAppserviceId(
                appserviceId,
                userRoles.getUsername(),
                userRoles.hasAdminRole(),
                userRoles.hasReadonlyRole(),
                userRoles.hasLinuxRole(),
                userRoles.hasWindowsRole(),
                userRoles.hasOracleRole(),
                userRoles.hasNonOracleRole(),
                userRoles.hasSecurityRole(),
                userRoles.hasOperatorRole(),
                userRoles.hasNetworkRole()
        ).stream().map(this::mapExtendedProjectionToDTO).toList();
    }

    public List<ServerFullDTO> findFullServersByAppserviceId(final Long appserviceId) {
        checkAppserviceExists(appserviceId);

        final UserRoles userRoles = AuthUtils.getCurrentUserRoles();
        return repository.findFullServersByAppserviceId(
                        appserviceId,
                        userRoles.getUsername(),
                        userRoles.hasAdminRole(),
                        userRoles.hasReadonlyRole(),
                        userRoles.hasLinuxRole(),
                        userRoles.hasWindowsRole(),
                        userRoles.hasOracleRole(),
                        userRoles.hasNonOracleRole(),
                        userRoles.hasSecurityRole(),
                        userRoles.hasOperatorRole(),
                        userRoles.hasNetworkRole()
                ).stream()
                .map(serverMapper::toFullDTOWithoutAppservices)
                .toList();
    }

    private void checkAppserviceExists(final Long appserviceId) {
        if (appserviceService.getAppservice(appserviceId) == null) {
            log.warn("Appservice not found or not accessible: id={}", appserviceId);
            throw new EntityNotFoundException("Anwendungsservice mit ID " + appserviceId + " nicht gefunden.");
        }
    }

    private ServerListDTO mapProjectionToDTO(final ServerList serverList) {
        return ServerListDTO.builder()
                .id(serverList.getId())
                .name(serverList.getName())
                .powerState(serverList.getPowerState())
                .os(serverList.getOS())
                .serverKind(serverList.getServerKind())
                .serverType(serverList.getServerType())
                .hasWarnings(Boolean.TRUE.equals(serverList.getHasWarnings()))
                .isFavorite(Boolean.TRUE.equals(serverList.getIsFavorite()))
                .build();
    }

    private ServerListExtendedDTO mapExtendedProjectionToDTO(final ServerListExtended serverListExtended) {
        return ServerListExtendedDTO.builder()
                .id(serverListExtended.getId())
                .name(serverListExtended.getName())
                .powerState(serverListExtended.getPowerState())
                .os(serverListExtended.getOS())
                .appserviceNames(serverListExtended.getAppserviceNames())
                .numCpu(serverListExtended.getNumCpu())
                .memoryMb(serverListExtended.getMemoryMb())
                .vdisksCapacityInBytes(serverListExtended.getVdisksCapacityInBytes())
                .serverKind(serverListExtended.getServerKind())
                .serverType(serverListExtended.getServerType())
                .managed(serverListExtended.getManaged())
                .canEdit(serverListExtended.getCanEdit())
                .numCpuRecommended(serverListExtended.getNumCpuRecommended())
                .memoryMbRecommended(serverListExtended.getMemoryMbRecommended())
                .hasWarnings(Boolean.TRUE.equals(serverListExtended.getHasWarnings()))
                .build();
    }

    public ServerFullDTO getServerById(final Long serverId) {
        final UserRoles userRoles = AuthUtils.getCurrentUserRoles();
        final OffsetDateTime metricsTo = OffsetDateTime.now().withSecond(0).withNano(0);
        final OffsetDateTime metricsFrom = metricsTo.minusMinutes(1);
        final var serverWithPermissions = repository.findServerWithPermissions(
                serverId,
                userRoles.getUsername(),
                userRoles.hasAdminRole(),
                userRoles.hasReadonlyRole(),
                userRoles.hasLinuxRole(),
                userRoles.hasWindowsRole(),
                userRoles.hasOracleRole(),
                userRoles.hasNonOracleRole(),
                userRoles.hasSecurityRole(),
                userRoles.hasOperatorRole(),
                userRoles.hasNetworkRole(),
                appConfigCacheService.isMaintenanceMode(),
                metricsFrom,
                metricsTo);
        var server = serverWithPermissions.orElseThrow(() -> {
            log.warn("Server not found or not accessible. serverId={}, username={}", serverId, userRoles.getUsername());
            return new EntityNotFoundException("Server nicht gefunden.");
        });
        var appservices = appserviceService.getAppservicesByServerId(serverId);
        List<ActiveGreenItJob> activeGreenItJobs;
        if (server.getRunningGreenItCount() == null || server.getRunningGreenItCount() < 1) {
            activeGreenItJobs = new ArrayList<>();
        } else {
            activeGreenItJobs = jobRepository.findActiveGreenItJobsByServerId(serverId);
        }
        return serverMapper.toFullDTOWithAppservices(server, appservices, activeGreenItJobs)
                .toBuilder()
                .canManageSnapshots(Boolean.TRUE.equals(server.getCanEdit()) || canStorageManageSnapshots(serverId))
                .build();
    }

    public boolean canUserEditServer(final Long serverId) {
        final UserRoles userRoles = AuthUtils.getCurrentUserRoles();
        return repository.canUserEditServer( serverId,
                userRoles.getUsername(),
                userRoles.hasAdminRole(),
                userRoles.hasLinuxRole(),
                userRoles.hasWindowsRole(),
                userRoles.hasOracleRole(),
                userRoles.hasNonOracleRole(),
                false,
                appConfigCacheService.isMaintenanceMode());
    }

    /** Additional permission for VM snapshots only; all existing server locks still apply. */
    public boolean canStorageManageSnapshots(final Long serverId) {
        final UserRoles userRoles = AuthUtils.getCurrentUserRoles();
        return userRoles.hasStorageRole()
                && canUserViewServer(serverId)
                && repository.canUserEditServer(serverId,
                userRoles.getUsername(),
                userRoles.hasAdminRole(),
                userRoles.hasLinuxRole(),
                userRoles.hasWindowsRole(),
                userRoles.hasOracleRole(),
                userRoles.hasNonOracleRole(),
                true,
                appConfigCacheService.isMaintenanceMode());
    }

    public boolean canUserViewServer(final Long serverId) {
        final UserRoles userRoles = AuthUtils.getCurrentUserRoles();
        return repository.canUserViewServer(serverId,
                userRoles.getUsername(),
                userRoles.hasAdminRole(),
                userRoles.hasReadonlyRole(),
                userRoles.hasLinuxRole(),
                userRoles.hasWindowsRole(),
                userRoles.hasOracleRole(),
                userRoles.hasNonOracleRole(),
                userRoles.hasSecurityRole(),
                userRoles.hasOperatorRole(),
                userRoles.hasNetworkRole());
    }

    public List<Server> findServersByMacAddress(final String macAddress) {
        if (macAddress == null || macAddress.isBlank()) {
            return List.of();
        }
        return repository.findServersByMacAddress(macAddress.toLowerCase());
    }

    public List<Server> findServersByIpAddress(final String ipAddress) {
        if (ipAddress == null || ipAddress.isBlank()) {
            return List.of();
        }
        return repository.findServersByIpAddress(ipAddress);
    }

    public List<Server> findServersByUuid(final String uuid) {
        if (uuid == null || uuid.isBlank()) {
            return List.of();
        }
        return repository.findServersByUuid(uuid);
    }

    public List<Server> findServersByInstanceUuid(final String instanceUuid) {
        if (instanceUuid == null || instanceUuid.isBlank()) {
            return List.of();
        }
        return repository.findServersByInstanceUuid(instanceUuid);
    }

    public List<Server> findServersByForemanId(final String foremanId) {
        if (foremanId == null || foremanId.isBlank()) {
            return List.of();
        }
        return repository.findServersByForemanId(foremanId);
    }

    public List<Server> findServersByServerSysId(final String serverSysId) {
        if (serverSysId == null || serverSysId.isBlank()) {
            return List.of();
        }
        return repository.findServersByServerSysId(serverSysId);
    }

    public List<Server> findServersByInstanceSysId(final String instanceSysId) {
        if (instanceSysId == null || instanceSysId.isBlank()) {
            return List.of();
        }
        return repository.findServersByInstanceSysId(instanceSysId);
    }

    public List<Server> findAll() {
        return repository.findAll();
    }

    public List<Server> findByFqdnIn(final List<String> fqdns) {
        if (fqdns == null || fqdns.isEmpty()) {
            return List.of();
        }
        final List<String> upperCaseFqdns = fqdns.stream()
                .filter(fqdn -> fqdn != null && !fqdn.isBlank())
                .map(String::toUpperCase)
                .toList();
        if (upperCaseFqdns.isEmpty()) {
            return List.of();
        }
        return repository.findByFqdnInIgnoreCase(upperCaseFqdns);
    }

    public List<Server> findByMaintenanceModeTrue() {
        return repository.findByMaintenanceModeTrue();
    }

    @Transactional
    public void updateMaintenanceMode(final Long serverId, final boolean maintenanceMode, final OffsetDateTime expiresAt) {
        repository.updateMaintenanceMode(serverId, maintenanceMode, expiresAt);
    }

    @Transactional
    public void updateRessourceRecommendations(final Long serverId, final int numCpu, final int memoryMb) {
        repository.updateRessourceRecommendations(serverId, numCpu, memoryMb);
    }

    public Optional<Server> findById(Long id) {
        return repository.findById(id);
    }

    public Server save(Server server) {
        return repository.save(server);
    }

    public void delete(final Server server) {
        repository.delete(server);
    }

    public List<ServerFullDTO> findAllPatchnightErrorServers() {
        return repository.findByPatchnightExitcodeNot((short) 0).stream().map(serverMapper::toFullDTOWithoutAppservices).toList();
    }

    /**
     * Saves server data in a NEW transaction, independent of any existing transaction.
     * This ensures that even if the calling transaction rolls back, this save is committed.
     */
    @Transactional(propagation = Propagation.REQUIRES_NEW)
    public Server saveForemanDataInNewTransaction(Server server) {
        log.debug("Saving server {} in new transaction", server.getName());

        try {
            Server saved = serverRepository.save(server);
            serverRepository.flush(); // Force immediate flush
            log.debug("Server {} saved successfully", saved.getName());
            return saved;
        } catch (Exception e) {
            log.error("Error saving server {}: {}", server.getName(), e.getMessage(), e);
            throw e;
        }
    }

    public List<Server> findServersByForemanSourceAndId(final String source, final Long foremanId) {
        return serverRepository.findByForemanSourceAndForemanId(source, foremanId);
    }

    // TODO must be removed after shutdown has also moved
    public Optional<Server> findServerByVcenterShortCodeAndUuidOptional(String vcenterShortCode, String uuid) {
        return serverRepository.findServerByVcenterShortCodeAndUuidOptional(vcenterShortCode, uuid);
    }

    /**
     * Servers the current user can attach a repository to (see {@link ServerRepository#REPO_TARGET_SERVER_CONDITION}).
     */
    @Transactional(readOnly = true)
    public List<ServerFqdnDTO> findRepoTargetServers(final String search, final List<Long> repositoryIds) {
        final UserRoles userRoles = AuthUtils.getCurrentUserRoles();
        // only servers that may be attached to all given repositories, see PaketshopEnvironmentRule
        final List<EnvironmentType> repositoryEnvironments = repositoryIds == null || repositoryIds.isEmpty()
                ? List.of()
                : repositoryRepository.findAllById(repositoryIds).stream()
                        .flatMap(r -> r.getAppservices().stream())
                        .map(Appservice::getEnvironment)
                        .toList();
        return repository.findRepoTargetServers(
                search == null ? null : search.trim(),
                PaketshopEnvironmentRule.excludesProduction(repositoryEnvironments),
                PaketshopEnvironmentRule.excludesTest(repositoryEnvironments),
                userRoles.getUsername(),
                userRoles.hasAdminRole(),
                userRoles.hasLinuxRole(),
                userRoles.hasWindowsRole(),
                userRoles.hasOracleRole(),
                userRoles.hasNonOracleRole(),
                appConfigCacheService.isMaintenanceMode()
        ).stream().map(ServerService::toServerFqdnDTO).toList();
    }

    /**
     * Servers that have at least one of the given repositories attached and that the current user can
     * detach repositories from (see {@link ServerRepository#REPO_TARGET_SERVER_CONDITION}).
     */
    public List<ServerFqdnDTO> findRepoTargetServersByRepositoryIds(final List<Long> repositoryIds) {
        if (repositoryIds == null || repositoryIds.isEmpty()) {
            return List.of();
        }
        final UserRoles userRoles = AuthUtils.getCurrentUserRoles();
        return repository.findRepoTargetServersByRepositoryIds(
                repositoryIds,
                userRoles.getUsername(),
                userRoles.hasAdminRole(),
                userRoles.hasLinuxRole(),
                userRoles.hasWindowsRole(),
                userRoles.hasOracleRole(),
                userRoles.hasNonOracleRole(),
                appConfigCacheService.isMaintenanceMode()
        ).stream().map(ServerService::toServerFqdnDTO).toList();
    }

    private static ServerFqdnDTO toServerFqdnDTO(final ServerFqdnProjection projection) {
        return new ServerFqdnDTO(projection.getId(), projection.getName(), projection.getFqdn(), projection.getPowerState());
    }

    public List<ServerAutocompleteDTO> searchServersForAutocomplete(final String query) {
        if (query == null || query.trim().isEmpty()) {
            return List.of();
        }
        return serverRepository.findForAutocomplete(query);
    }

    public List<Server> findAllByCloudId(final Long cloudId) {
        return repository.findAllByCloudId(cloudId);
    }
}
