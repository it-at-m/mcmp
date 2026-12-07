package de.muenchen.mcmp.appservice;

import de.muenchen.mcmp.config.app.MaintenanceModeConfiguration;
import de.muenchen.mcmp.config.app.MaintenanceModeInterceptor;
import de.muenchen.mcmp.configuration.nfcconverter.NfcRequestFilter;
import de.muenchen.mcmp.errorlog.ErrorLogService;
import de.muenchen.mcmp.security.RequestBodyCachingFilter;
import de.muenchen.mcmp.security.RequestResponseLoggingFilter;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.TestConfiguration;
import org.springframework.boot.webmvc.test.autoconfigure.WebMvcTest;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.ComponentScan;
import org.springframework.context.annotation.FilterType;
import org.springframework.context.annotation.Import;
import org.springframework.security.access.AccessDeniedException;
import org.springframework.security.config.annotation.method.configuration.EnableMethodSecurity;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.annotation.web.configuration.EnableWebSecurity;
import org.springframework.security.config.annotation.web.configurers.AbstractHttpConfigurer;
import org.springframework.security.test.context.support.WithMockUser;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.test.context.bean.override.mockito.MockitoBean;
import org.springframework.test.web.servlet.MockMvc;

import java.util.List;

import static org.mockito.Mockito.*;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.*;

@WebMvcTest(controllers = AppserviceController.class, excludeFilters = @ComponentScan.Filter(type = FilterType.ASSIGNABLE_TYPE,
        classes = {MaintenanceModeConfiguration.class, MaintenanceModeInterceptor.class, RequestResponseLoggingFilter.class,
                RequestBodyCachingFilter.class, NfcRequestFilter.class}))
@Import(AppserviceGreenItControllerTest.TestSecurityConfig.class)
class AppserviceGreenItControllerTest {
    @Autowired
    private MockMvc mockMvc;

    @MockitoBean
    private AppserviceService appserviceService;

    @MockitoBean
    private ErrorLogService errorLogService;

    @TestConfiguration
    @EnableMethodSecurity
    @EnableWebSecurity
    static class TestSecurityConfig {
        @Bean
        SecurityFilterChain filterChain(HttpSecurity http) throws Exception {
            return http.csrf(AbstractHttpConfigurer::disable)
                    .authorizeHttpRequests(auth -> auth.anyRequest().authenticated())
                    .build();
        }

        @Bean
        org.springframework.boot.webmvc.test.autoconfigure.MockMvcBuilderCustomizer securityMockMvcBuilderCustomizer() {
            return builder -> builder.apply(org.springframework.security.test.web.servlet.setup.SecurityMockMvcConfigurers.springSecurity());
        }
    }

    @Test
    void anonymousUserIsRejected() throws Exception {
        mockMvc.perform(get("/appservice/green-it-statistics"))
                .andExpect(status().isForbidden());
        verifyNoInteractions(appserviceService);
    }

    @Test
    @WithMockUser(authorities = "ROLE_READONLY")
    void readonlyUserCanSeeOnlyAggregatedValues() throws Exception {
        AppserviceGreenItStatisticsDTO statistics = new AppserviceGreenItStatisticsDTO(42L, "Testservice", true, false, 10L, 4096L, 2L, 1024L);
        AppserviceGreenItStatisticsDTO poweredOff = new AppserviceGreenItStatisticsDTO(43L, "Ausgeschaltet", false, true, 4L, 2048L, 4L, 2048L);
        when(appserviceService.getGreenItStatistics()).thenReturn(List.of(statistics, poweredOff));

        mockMvc.perform(get("/appservice/green-it-statistics"))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$[0].name").value("Testservice"))
                .andExpect(jsonPath("$[0].id").value(42))
                .andExpect(jsonPath("$[0].favorite").value(true))
                .andExpect(jsonPath("$[0].onlyPoweredOff").value(false))
                .andExpect(jsonPath("$[0].savedCpu").value(2))
                .andExpect(jsonPath("$[0].savedRamMb").value(1024))
                .andExpect(jsonPath("$[0].servers").doesNotExist())
                .andExpect(jsonPath("$[1].onlyPoweredOff").value(true))
                .andExpect(jsonPath("$[1].favorite").value(false))
                .andExpect(jsonPath("$[1].id").value(43));
        verify(appserviceService).getGreenItStatistics();
        verifyNoMoreInteractions(appserviceService);
    }

    @Test
    @WithMockUser(authorities = "ROLE_USER")
    void normalUserCanSeeStatistics() throws Exception {
        AppserviceGreenItStatisticsDTO visible = new AppserviceGreenItStatisticsDTO(42L, "Eigener Service", false, false, 10L, 4096L, 2L, 1024L);
        AppserviceGreenItStatisticsDTO hidden = new AppserviceGreenItStatisticsDTO(null, "Anderer Service", false, false, 5L, 2048L, 1L, 512L);
        when(appserviceService.getGreenItStatistics()).thenReturn(List.of(visible, hidden));
        mockMvc.perform(get("/appservice/green-it-statistics"))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$[0].id").value(42))
                .andExpect(jsonPath("$[1].id").doesNotHaveJsonPath())
                .andExpect(jsonPath("$[1].servers").doesNotExist());
    }

    @Test
    @WithMockUser(authorities = "ROLE_USER")
    void statisticsDoNotGrantAccessToServiceDetails() throws Exception {
        when(appserviceService.getVisibleAppservice(42L)).thenThrow(new AccessDeniedException("Forbidden"));
        mockMvc.perform(get("/appservice/42")).andExpect(status().isForbidden());
        verify(appserviceService).getVisibleAppservice(42L);
    }
}
