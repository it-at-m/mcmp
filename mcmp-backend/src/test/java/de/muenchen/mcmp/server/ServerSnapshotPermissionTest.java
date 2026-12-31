package de.muenchen.mcmp.server;

import de.muenchen.mcmp.appservice.AppserviceService;
import de.muenchen.mcmp.config.app.AppConfigCacheService;
import de.muenchen.mcmp.job.JobRepository;
import de.muenchen.mcmp.repository.RepositoryRepository;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.core.context.SecurityContextHolder;

import java.util.List;

import static org.junit.jupiter.api.Assertions.*;
import static org.mockito.Mockito.*;

class ServerSnapshotPermissionTest {
    private final ServerRepository repository = mock(ServerRepository.class);
    private final AppConfigCacheService config = mock(AppConfigCacheService.class);
    private final ServerService service = new ServerService(repository, mock(ServerMapper.class),
            mock(AppserviceService.class), repository, mock(JobRepository.class), config, mock(RepositoryRepository.class));

    @BeforeEach
    void setUp() {
        SecurityContextHolder.getContext().setAuthentication(UsernamePasswordAuthenticationToken.authenticated(
                "storage-user", "", List.of(new SimpleGrantedAuthority("ROLE_STORAGE"), new SimpleGrantedAuthority("ROLE_OPERATOR"))));
    }

    @AfterEach
    void tearDown() {
        SecurityContextHolder.clearContext();
    }

    @Test
    void storagePermissionUsesExistingServerAndMaintenanceChecks() {
        when(repository.canUserViewServer(1L, "storage-user", false, false, false, false, false, false, false, true, false)).thenReturn(true);
        when(repository.canUserEditServer(1L, "storage-user", false, false, false, false, false, true, false)).thenReturn(true);

        assertTrue(service.canStorageManageSnapshots(1L));
        assertFalse(service.canUserEditServer(1L));
        verify(repository).canUserEditServer(1L, "storage-user", false, false, false, false, false, false, false);

        when(config.isMaintenanceMode()).thenReturn(true);
        assertFalse(service.canStorageManageSnapshots(1L));
        verify(repository).canUserEditServer(1L, "storage-user", false, false, false, false, false, true, true);
    }

    @Test
    void storagePermissionRequiresVisibilityAndRepositoryApproval() {
        assertFalse(service.canStorageManageSnapshots(1L));
        verify(repository, never()).canUserEditServer(anyLong(), anyString(), anyBoolean(), anyBoolean(), anyBoolean(), anyBoolean(), anyBoolean(), anyBoolean(), anyBoolean());

        when(repository.canUserViewServer(1L, "storage-user", false, false, false, false, false, false, false, true, false)).thenReturn(true);
        assertFalse(service.canStorageManageSnapshots(1L));
    }

    @Test
    void operatorAloneDoesNotGetStorageSnapshotPermission() {
        SecurityContextHolder.getContext().setAuthentication(UsernamePasswordAuthenticationToken.authenticated(
                "operator", "", List.of(new SimpleGrantedAuthority("ROLE_OPERATOR"))));
        assertFalse(service.canStorageManageSnapshots(1L));
        verifyNoInteractions(repository);
    }
}
