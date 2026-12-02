package de.muenchen.mcmp.infoblox;

import de.muenchen.mcmp.appservice.Appservice;
import de.muenchen.mcmp.appservice.AppserviceService;
import de.muenchen.mcmp.job.JobRepository;
import de.muenchen.mcmp.types.EnvironmentType;
import org.junit.jupiter.api.Test;

import java.util.List;

import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

class InfobloxServiceActiveJobsTest {

    @Test
    void skipSearchStillChecksActiveDnsCreationsCaseInsensitively() {
        AppserviceService appserviceService = mock(AppserviceService.class);
        JobRepository jobRepository = mock(JobRepository.class);
        InfobloxProperties properties = new InfobloxProperties();
        properties.setSkipSearch(true);
        InfobloxService service = new InfobloxService(null, null, appserviceService, jobRepository, null, null, properties);

        Appservice appservice = new Appservice();
        appservice.setEnvironment(EnvironmentType.K);
        when(appserviceService.getAppservice(1L)).thenReturn(appservice);
        when(jobRepository.findHostnamesForActiveDnsCreations("LOADBALANCER_F5"))
                .thenReturn(List.of("sample.muenchen.de.skip.Infoblox"));

        assertThrows(InvalidInputException.class, () -> service.calculateDnsEntry("sample", 1L));
        verify(jobRepository).findHostnamesForActiveDnsCreations("LOADBALANCER_F5");
    }
}
