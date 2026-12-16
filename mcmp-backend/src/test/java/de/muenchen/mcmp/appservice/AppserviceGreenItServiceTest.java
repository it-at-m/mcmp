package de.muenchen.mcmp.appservice;

import de.muenchen.mcmp.server.ServerService;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.Test;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.core.context.SecurityContextHolder;

import java.util.List;

import static org.junit.jupiter.api.Assertions.*;
import static org.mockito.Mockito.*;

class AppserviceGreenItServiceTest {
    private final AppserviceRepository repository = mock(AppserviceRepository.class);
    private final AppserviceService service = new AppserviceService(repository, mock(AppserviceMapper.class), mock(ServerService.class));

    @AfterEach
    void clearSecurityContext() {
        SecurityContextHolder.clearContext();
    }

    @Test
    void usesAuthenticatedUserForPersonalFavorites() {
        AppserviceGreenItStatistics aliceStatistics = mock(AppserviceGreenItStatistics.class);
        AppserviceGreenItStatistics bobStatistics = mock(AppserviceGreenItStatistics.class);
        when(aliceStatistics.getName()).thenReturn("Service");
        when(bobStatistics.getName()).thenReturn("Service");
        when(aliceStatistics.getFavorite()).thenReturn(true);
        when(bobStatistics.getFavorite()).thenReturn(false);
        when(repository.findGreenItStatistics("alice", false, false, false, false, false)).thenReturn(List.of(aliceStatistics));
        when(repository.findGreenItStatistics("bob", false, false, false, false, false)).thenReturn(List.of(bobStatistics));

        authenticate("alice");
        assertEquals(Boolean.TRUE, service.getGreenItStatistics().getFirst().favorite());
        authenticate("bob");
        assertEquals(Boolean.FALSE, service.getGreenItStatistics().getFirst().favorite());

        verify(repository).findGreenItStatistics("alice", false, false, false, false, false);
        verify(repository).findGreenItStatistics("bob", false, false, false, false, false);
        verifyNoMoreInteractions(repository);
    }

    @Test
    void passesExistingDetailRolesToStatistics() {
        authenticate("admin", "ROLE_ADMIN");
        service.getGreenItStatistics();
        verify(repository).findGreenItStatistics("admin", true, false, false, false, false);

        authenticate("readonly", "ROLE_READONLY");
        service.getGreenItStatistics();
        verify(repository).findGreenItStatistics("readonly", false, true, false, false, false);

        authenticate("security", "ROLE_SECURITY");
        service.getGreenItStatistics();
        verify(repository).findGreenItStatistics("security", false, false, true, false, false);

        authenticate("operator", "ROLE_OPERATOR");
        service.getGreenItStatistics();
        verify(repository).findGreenItStatistics("operator", false, false, false, true, false);

        authenticate("network", "ROLE_NETWORK");
        service.getGreenItStatistics();
        verify(repository).findGreenItStatistics("network", false, false, false, false, true);

        authenticate("linux", "ROLE_LINUX");
        service.getGreenItStatistics();
        verify(repository).findGreenItStatistics("linux", false, false, false, false, false);
        verifyNoMoreInteractions(repository);
    }

    private void authenticate(String username) {
        authenticate(username, "ROLE_USER");
    }

    private void authenticate(String username, String role) {
        SecurityContextHolder.getContext().setAuthentication(
                new UsernamePasswordAuthenticationToken(username, null, List.of(new SimpleGrantedAuthority(role))));
    }
}
