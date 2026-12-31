package de.muenchen.mcmp.appservice;

import de.muenchen.mcmp.common.OffsetBasedPageRequest;
import de.muenchen.mcmp.security.AuthUtils;
import de.muenchen.mcmp.security.UserRoles;
import de.muenchen.mcmp.server.ServerListExtendedDTO;
import de.muenchen.mcmp.server.ServerService;
import org.springframework.context.annotation.Lazy;
import org.springframework.data.domain.Page;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.ArrayList;
import java.util.List;

@Service
public class AppserviceService {
    private final AppserviceRepository repository;
    private final AppserviceMapper appserviceMapper;
    private final ServerService serverService;

    public AppserviceService(AppserviceRepository repository, AppserviceMapper appserviceMapper, @Lazy ServerService serverService) {
        this.repository = repository;
        this.appserviceMapper = appserviceMapper;
        this.serverService = serverService;
    }

    public List<AppserviceDTO> getAppservices() {
        return repository.findAll().stream().map(appserviceMapper::toDto).toList();
    }

    public List<AppserviceGreenItStatisticsDTO> getGreenItStatistics() {
        final UserRoles roles = AuthUtils.getCurrentUserRoles();
        return repository.findGreenItStatistics(roles.getUsername(), roles.hasAdminRole(), roles.hasReadonlyRole(),
                roles.hasSecurityRole(), roles.hasOperatorRole(), roles.hasNetworkRole())
                .stream().map(AppserviceGreenItStatisticsDTO::from).toList();
    }

    public Appservice getAppservice(final Long id) {
        return repository.findVisibleAppserviceById(
                AuthUtils.getUsername(),
                AuthUtils.getCurrentUserRoles().hasAdminRole(),
                AuthUtils.getCurrentUserRoles().hasReadonlyRole(),
                AuthUtils.getCurrentUserRoles().hasSecurityRole(),
                AuthUtils.getCurrentUserRoles().hasOperatorRole(),
                AuthUtils.getCurrentUserRoles().hasNetworkRole(),
                id);
    }

    public AppserviceDTO getVisibleAppservice(final Long id) {
        final Appservice appservice = getAppservice(id);
        final List<ServerListExtendedDTO> servers = serverService.findServersByAppserviceId(id);
        return appserviceMapper.toDtoWithServers(appservice, servers);
    }

    public Page<AppserviceListDTO> getVisibleAppservices(
            final int offset, int limit, final String sortOrder, final String search, final boolean favorites) {
        final int MAX_PAGE_SIZE = 10000;
        if (limit == -1 || limit > MAX_PAGE_SIZE) {
            limit = MAX_PAGE_SIZE;
        }
        final String safeSortOrder = ("desc".equalsIgnoreCase(sortOrder)) ? "desc" : "asc";

        final String searchLowerCase = search == null || search.isBlank() ? null : search.trim().toLowerCase();
        final List<String> termsList = new ArrayList<>();
        if (searchLowerCase != null && !searchLowerCase.isBlank()) {
            for (final String term : searchLowerCase.split("[^a-z0-9]+")) {
                if (!term.isBlank()) {
                    termsList.add("%" + term + "%");
                }
            }
        }
        final String[] terms = termsList.isEmpty() ? new String[]{"%%"} : termsList.toArray(new String[0]);

        final Page<AppserviceList> appserviceListDTOPage = repository.findVisibleAppservices(
                AuthUtils.getUsername(),
                AuthUtils.getCurrentUserRoles().hasAdminRole(),
                AuthUtils.getCurrentUserRoles().hasReadonlyRole(),
                AuthUtils.getCurrentUserRoles().hasLinuxRole(),
                AuthUtils.getCurrentUserRoles().hasWindowsRole(),
                AuthUtils.getCurrentUserRoles().hasOracleRole(),
                AuthUtils.getCurrentUserRoles().hasNonOracleRole(),
                AuthUtils.getCurrentUserRoles().hasSecurityRole(),
                AuthUtils.getCurrentUserRoles().hasOperatorRole(),
                AuthUtils.getCurrentUserRoles().hasNetworkRole(),
                searchLowerCase,
                terms,
                favorites,
                safeSortOrder,
                new OffsetBasedPageRequest(offset, limit)
        );
        return appserviceListDTOPage.map(this::mapProjectionToDTO);
    }

    public AppserviceListDTO mapProjectionToDTO(final AppserviceList appserviceList) {
        return AppserviceListDTO.builder()
                .id(appserviceList.getId())
                .name(appserviceList.getName())
                .hasServers(appserviceList.getHasServers())
                .environment(appserviceList.getEnvironment())
                .isFavorite(Boolean.TRUE.equals(appserviceList.getIsFavorite()))
                .build();
    }

    @Transactional
    public void addAppserviceToFavorites(final Long appserviceId) {
        repository.addAppserviceToFavorites(appserviceId, AuthUtils.getUsername());
    }

    @Transactional
    public void removeAppserviceFromFavorites(final Long appserviceId) {
        repository.removeAppserviceFromFavorites(appserviceId, AuthUtils.getUsername());
    }

    public List<AppserviceNameAndSysId> getAppservicesByServerId(final Long serverId) {
        return repository.findAppservicesByServerId(serverId);
    }

    public Appservice findByNumber(String number) {
        return repository.findByNumber(number);
    }

    public boolean canUserEditAppservice(final Long appserviceId) {
        return repository.canUserEditAppservice(
                AuthUtils.getUsername(),
                AuthUtils.getCurrentUserRoles().hasAdminRole(),
                AuthUtils.getCurrentUserRoles().hasLinuxRole(),
                AuthUtils.getCurrentUserRoles().hasWindowsRole(),
                AuthUtils.getCurrentUserRoles().hasOracleRole(),
                AuthUtils.getCurrentUserRoles().hasNonOracleRole(),
                AuthUtils.getCurrentUserRoles().hasSecurityRole(),
                AuthUtils.getCurrentUserRoles().hasOperatorRole(),
                AuthUtils.getCurrentUserRoles().hasNetworkRole(),
                appserviceId);
    }
}
