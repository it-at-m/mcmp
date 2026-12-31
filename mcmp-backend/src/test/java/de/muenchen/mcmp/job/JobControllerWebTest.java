package de.muenchen.mcmp.job;

import de.muenchen.mcmp.appservice.Appservice;
import de.muenchen.mcmp.appservice.AppserviceDTO;
import de.muenchen.mcmp.appservice.AppserviceNameAndSysId;
import de.muenchen.mcmp.appservice.AppserviceService;
import de.muenchen.mcmp.clients.awx.AwxOrgTeamService;
import de.muenchen.mcmp.cloud.Cloud;
import de.muenchen.mcmp.config.app.MaintenanceModeConfiguration;
import de.muenchen.mcmp.config.app.MaintenanceModeInterceptor;
import de.muenchen.mcmp.configuration.nfcconverter.NfcRequestFilter;
import de.muenchen.mcmp.errorlog.ErrorLogService;
import de.muenchen.mcmp.kubernetes.KubernetesCluster;
import de.muenchen.mcmp.kubernetes.KubernetesNamespaceService;
import de.muenchen.mcmp.kubernetes.KubernetesNamespaceRepository;
import de.muenchen.mcmp.loadbalancer.LoadbalancerService;
import de.muenchen.mcmp.loadbalancer.UnifiedLoadbalancer;
import de.muenchen.mcmp.loadbalancer.UnifiedLoadbalancerMemberDTO;
import de.muenchen.mcmp.loadbalancer.UnifiedLoadbalancerPoolDTO;
import de.muenchen.mcmp.mountPoint.MountPointDTO;
import de.muenchen.mcmp.mountPoint.MountPointService;
import de.muenchen.mcmp.network.NetworkService;
import de.muenchen.mcmp.repository.Repository;
import de.muenchen.mcmp.repository.RepositoryLockStatus;
import de.muenchen.mcmp.repository.RepositoryService;
import de.muenchen.mcmp.security.RequestBodyCachingFilter;
import de.muenchen.mcmp.security.RequestResponseLoggingFilter;
import de.muenchen.mcmp.server.Server;
import de.muenchen.mcmp.server.ServerFullDTO;
import de.muenchen.mcmp.server.ServerService;
import de.muenchen.mcmp.snapshot.SnapshotService;
import de.muenchen.mcmp.storage.UnifiedStorageService;
import de.muenchen.mcmp.types.CloudType;
import de.muenchen.mcmp.types.EnvironmentType;
import de.muenchen.mcmp.user.UserService;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.webmvc.test.autoconfigure.WebMvcTest;
import org.springframework.boot.test.context.TestConfiguration;
import org.springframework.test.context.bean.override.mockito.MockitoBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.ComponentScan;
import org.springframework.context.annotation.FilterType;
import org.springframework.context.annotation.Import;
import org.springframework.http.MediaType;
import org.springframework.security.config.annotation.method.configuration.EnableMethodSecurity;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.annotation.web.configuration.EnableWebSecurity;
import org.springframework.security.config.annotation.web.configurers.AbstractHttpConfigurer;
import org.springframework.security.test.context.support.WithMockUser;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.ResultMatcher;

import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Optional;
import java.util.Set;

import static org.mockito.ArgumentMatchers.anyLong;
import static org.mockito.Mockito.*;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.content;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

/**
 * This class tests the {@code /job/create/*} endpoints of {@link JobController}.
 * The tests work at the HTTP level. The tests check for input-validation errors,
 * for example missing null checks or missing type checks. The tests also check
 * for authorization errors. Fuzzing found these errors. Each test name refers to
 * the error that the test prevents.
 */
@WebMvcTest(controllers = JobController.class, excludeFilters = @ComponentScan.Filter(type = FilterType.ASSIGNABLE_TYPE,
        classes = {MaintenanceModeConfiguration.class, MaintenanceModeInterceptor.class, RequestResponseLoggingFilter.class,
                RequestBodyCachingFilter.class, NfcRequestFilter.class}))
@Import(JobControllerWebTest.TestSecurityConfig.class)
@WithMockUser
class JobControllerWebTest {

    private static final long SERVER_ID = 1001L; // This ID is an example. All services are mock objects. No test uses a real database.
    private static final long APPSERVICE_ID = 2002L;
    private static final long SERVER_APPSERVICE_ID = 2102L;
    private static final long NETWORK_GROUP_ID = 3003L;

    @Autowired
    private MockMvc mockMvc;

    @MockitoBean
    private JobService jobService;
    @MockitoBean
    private ServerService serverService;
    @MockitoBean
    private AppserviceService appserviceService;
    @MockitoBean
    private NetworkService networkService;
    @MockitoBean
    private MountPointService mountPointService;
    @MockitoBean
    private SnapshotService snapshotService;
    @MockitoBean
    private UnifiedStorageService unifiedStorageService;
    @MockitoBean
    private UserService userService;
    @MockitoBean
    private LoadbalancerService loadbalancerService;
    @MockitoBean
    private RepositoryService repositoryService;
    @MockitoBean
    private KubernetesNamespaceService kubernetesNamespaceService;
    @MockitoBean
    private KubernetesNamespaceRepository kubernetesNamespaceRepository;
    @MockitoBean
    private JobRepository jobRepository;
    @MockitoBean
    private AwxOrgTeamService awxOrgTeamService;
    @MockitoBean
    private ErrorLogService errorLogService;

    @TestConfiguration
    @EnableWebSecurity
    @EnableMethodSecurity(securedEnabled = true)
    static class TestSecurityConfig {
        @Bean
        SecurityFilterChain testFilterChain(final HttpSecurity http) throws Exception {
            http.csrf(AbstractHttpConfigurer::disable)
                    .authorizeHttpRequests(requests -> requests.anyRequest().authenticated());
            return http.build();
        }

        @Bean
        org.springframework.boot.webmvc.test.autoconfigure.MockMvcBuilderCustomizer securityMockMvcBuilderCustomizer() {
            return builder -> builder.apply(org.springframework.security.test.web.servlet.setup.SecurityMockMvcConfigurers.springSecurity());
        }
    }

    private static final String VALID_RHEL10_FQDN = """
            {"prefix":"","serverType":"lx","application":"test","domain":"srv.muenchen.de","customNumber":1}""";

    @Test
    @WithMockUser(authorities = {"ROLE_STORAGE", "ROLE_OPERATOR"})
    void storageRole_canManageVmSnapshotsWithoutGeneralEditPermission() throws Exception {
        when(serverService.canStorageManageSnapshots(SERVER_ID)).thenReturn(true);
        final Cloud cloud = new Cloud();
        cloud.setCloudType(CloudType.PROXMOX);
        when(serverService.getServerById(SERVER_ID)).thenReturn(ServerFullDTO.builder().cloud(cloud).build());

        mockMvc.perform(post("/job/create/CREATE_SNAPSHOT").param("serverId", String.valueOf(SERVER_ID))
                        .contentType(MediaType.APPLICATION_JSON).content("{\"duration\":2}"))
                .andExpect(status().isOk());
        mockMvc.perform(post("/job/create/DELETE_SNAPSHOT").param("serverId", String.valueOf(SERVER_ID))
                        .contentType(MediaType.APPLICATION_JSON).content("{\"snapshotName\":\"snap1\"}"))
                .andExpect(status().isOk());
        mockMvc.perform(post("/job/create/REVERT_SNAPSHOT").param("serverId", String.valueOf(SERVER_ID))
                        .contentType(MediaType.APPLICATION_JSON).content("{\"snapshotName\":\"snap1\"}"))
                .andExpect(status().isOk());

        verify(jobService).createSnapshot(SERVER_ID, 48, "", true, "CREATE_SNAPSHOT");
        verify(jobService).deleteSnapshot(SERVER_ID, null, "snap1", "DELETE_SNAPSHOT");
        verify(jobService).revertSnapshot(SERVER_ID, null, "snap1", "REVERT_SNAPSHOT");

        mockMvc.perform(post("/job/create/START_SERVER").param("serverId", String.valueOf(SERVER_ID))
                        .contentType(MediaType.APPLICATION_JSON).content("{}"))
                .andExpect(status().isForbidden());
    }

    @Test
    @WithMockUser(authorities = {"ROLE_STORAGE", "ROLE_OPERATOR"})
    void snapshotJobs_areRejectedWhenStorageSnapshotPermissionIsDenied() throws Exception {
        for (final String job : List.of("CREATE_SNAPSHOT", "DELETE_SNAPSHOT", "REVERT_SNAPSHOT")) {
            mockMvc.perform(post("/job/create/" + job).param("serverId", String.valueOf(SERVER_ID))
                            .contentType(MediaType.APPLICATION_JSON).content("{}"))
                    .andExpect(status().isForbidden());
        }
        verifyNoInteractions(jobService);
    }

    private void stubRhel10AppserviceAndNetworkChecksPass() {
        when(appserviceService.getVisibleAppservice(APPSERVICE_ID)).thenReturn(
                new AppserviceDTO(APPSERVICE_ID, "AWX-TEST", "SNSVC0001", null, "Standard", null,
                        null, null, null, null, null, null, null, false, List.of()));
        when(appserviceService.canUserEditAppservice(APPSERVICE_ID)).thenReturn(true);
        when(networkService.isAllowedNetworkGroupForAppservice(eq(NETWORK_GROUP_ID), eq(APPSERVICE_ID), anyBoolean())).thenReturn(true);
    }

    // -----------------------------------------------------------------------------------------------------------------
    // Tests for validation and null-safety, not for security
    // -----------------------------------------------------------------------------------------------------------------

    @Test
    void rhel10Server_validPayload_succeeds() throws Exception {
        stubRhel10AppserviceAndNetworkChecksPass();

        mockMvc.perform(post("/job/create/LINUX_RHEL10_SERVER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"fqdn":%s,"categoryType":"Standard","serverType":null,"ram":2,"cpu":1,
                                 "network_group_id":3003,"application_service_id":2002,"db_params":null,
                                 "non_postgres_reason":"","middleware_user":false}""".formatted(VALID_RHEL10_FQDN)))
                .andExpect(status().isOk());

        verify(jobService).linuxServer(eq("LINUX_RHEL10_SERVER"), any(), eq("Standard"), any(),
                                       eq(Set.of()), eq(2), eq(1), eq(NETWORK_GROUP_ID),
                                       eq(APPSERVICE_ID), any(), any(), eq(false));
    }

    @Test
    void rhel10Server_appWithMultipleApplications_succeeds() throws Exception {
        stubRhel10AppserviceAndNetworkChecksPass();

        mockMvc.perform(post("/job/create/LINUX_RHEL10_SERVER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"fqdn":%s,"categoryType":"App","serverType":null,"applications":["Apache","Java","Tomcat"],
                                 "ram":2,"cpu":1,"network_group_id":3003,"application_service_id":2002,"db_params":null,
                                 "non_postgres_reason":"","middleware_user":false}""".formatted(VALID_RHEL10_FQDN)))
                .andExpect(status().isOk());

        verify(jobService).linuxServer(eq("LINUX_RHEL10_SERVER"), any(), eq("App"), any(),
                                       eq(Set.of(LinuxServerApplication.APACHE, LinuxServerApplication.JAVA, LinuxServerApplication.TOMCAT)),
                                       eq(2), eq(1), eq(NETWORK_GROUP_ID), eq(APPSERVICE_ID), any(),
                                       any(), eq(false));
    }

    @ParameterizedTest
    @ValueSource(strings = {"[]", "[\"PHP\"]", "[\"Apache\",\"Tomcat\"]", "[\"Bogus\"]", "\"Apache\""})
    void rhel10Server_appWithInvalidApplications_isRejected(final String applications) throws Exception {
        stubRhel10AppserviceAndNetworkChecksPass();

        mockMvc.perform(post("/job/create/LINUX_RHEL10_SERVER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"fqdn":%s,"categoryType":"App","serverType":null,"applications":%s,
                                 "ram":2,"cpu":1,"network_group_id":3003,"application_service_id":2002,"db_params":null,
                                 "non_postgres_reason":"","middleware_user":false}""".formatted(VALID_RHEL10_FQDN, applications)))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void rhel10Server_middlewareUserNonBoolean_isRejected() throws Exception {
        stubRhel10AppserviceAndNetworkChecksPass();

        mockMvc.perform(post("/job/create/LINUX_RHEL10_SERVER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"fqdn":%s,"categoryType":"Standard","serverType":null,"ram":2,"cpu":1,
                                 "network_group_id":3003,"application_service_id":2002,"db_params":null,
                                 "non_postgres_reason":"","middleware_user":"yes"}""".formatted(VALID_RHEL10_FQDN)))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void rhel10Server_customNumberWrongType_isRejected() throws Exception {
        mockMvc.perform(post("/job/create/LINUX_RHEL10_SERVER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"fqdn":{"prefix":"","application":"test","domain":"srv.muenchen.de","customNumber":"1"},
                                 "categoryType":"Standard","serverType":null,"ram":2,"cpu":1,
                                 "network_group_id":3003,"application_service_id":2002,"middleware_user":false}"""))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void rhel10Server_nonStandardCategoryWithNullServerType_isRejected() throws Exception {
        stubRhel10AppserviceAndNetworkChecksPass();

        mockMvc.perform(post("/job/create/LINUX_RHEL10_SERVER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"fqdn":%s,"categoryType":"BogusCategory","serverType":null,"ram":2,"cpu":1,
                                 "network_group_id":3003,"application_service_id":2002,"middleware_user":false}""".formatted(VALID_RHEL10_FQDN)))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void startServer_malformedScheduleTime_isRejected() throws Exception {
        when(serverService.canUserEditServer(SERVER_ID)).thenReturn(true);

        mockMvc.perform(post("/job/create/START_SERVER").param("serverId", String.valueOf(SERVER_ID))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"scheduleTime\":\"not-a-date\"}"))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void changeCpuRam_missingSchedulePatchnight_doesNotThrow() throws Exception {
        when(serverService.canUserEditServer(SERVER_ID)).thenReturn(true);
        when(serverService.getServerById(SERVER_ID)).thenReturn(ServerFullDTO.builder().build());

        mockMvc.perform(post("/job/create/CHANGE_CPU_RAM").param("serverId", String.valueOf(SERVER_ID))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"cpu\":2,\"ram\":4}"))
                .andExpect(status().isOk());

        verify(jobService).changeCpuRam(eq(SERVER_ID), eq("CHANGE_CPU_RAM"), eq(2), eq(4), isNull(), eq(false));
    }

    @Test
    void windowsPartitionChange_nonexistentPartition_isRejected() throws Exception {
        when(serverService.canUserEditServer(SERVER_ID)).thenReturn(true);
        when(mountPointService.getMountPointByServerIdAndPath(SERVER_ID, "Z:")).thenReturn(null);

        mockMvc.perform(post("/job/create/WINDOWS_PARTITION_CHANGE").param("serverId", String.valueOf(SERVER_ID))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"partition\":\"Z:\",\"newSize\":10}"))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void linuxPatchnightTimeChange_prodTimeOnTestServer_isRejected() throws Exception {
        when(serverService.canUserEditServer(SERVER_ID)).thenReturn(true);
        when(serverService.findById(SERVER_ID)).thenReturn(Optional.of(serverWithEnvironment(EnvironmentType.T)));

        mockMvc.perform(post("/job/create/LINUX_PATCHNIGHT_TIME_CHANGE").param("serverId", String.valueOf(SERVER_ID))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"time\":\"2000\"}"))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void linuxPatchnightTimeChange_testTimeOnProdServer_isRejected() throws Exception {
        when(serverService.canUserEditServer(SERVER_ID)).thenReturn(true);
        when(serverService.findById(SERVER_ID)).thenReturn(Optional.of(serverWithEnvironment(EnvironmentType.P)));

        mockMvc.perform(post("/job/create/LINUX_PATCHNIGHT_TIME_CHANGE").param("serverId", String.valueOf(SERVER_ID))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"time\":\"1500\"}"))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void linuxPatchnightTimeChange_unknownServer_isRejected() throws Exception {
        when(serverService.canUserEditServer(SERVER_ID)).thenReturn(true);
        when(serverService.findById(SERVER_ID)).thenReturn(Optional.empty());

        mockMvc.perform(post("/job/create/LINUX_PATCHNIGHT_TIME_CHANGE").param("serverId", String.valueOf(SERVER_ID))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"time\":\"1500\"}"))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    // -----------------------------------------------------------------------------------------------------------------
    // Tests for OPENSHIFT_NAMESPACE_ORDER
    // -----------------------------------------------------------------------------------------------------------------

    private static final String VALID_OPENSHIFT_NAMESPACE_ORDER = """
            {"appserviceId":2002,"namespaceName":"my-namespace","description":"desc",
             "nodeSelector":"worker","ingress":"web2tier","memoryLimit":"4Gi",
             "pvLimit":2,"podLimit":8,"logging":"no","quayOrga":"my-org"}""";

    private KubernetesCluster stubOpenshiftNamespaceOrderAppserviceChecksPass() {
        final Appservice appservice = new Appservice();
        appservice.setId(APPSERVICE_ID);
        appservice.setEnvironment(EnvironmentType.C);
        when(appserviceService.getAppservice(APPSERVICE_ID)).thenReturn(appservice);
        when(appserviceService.canUserEditAppservice(APPSERVICE_ID)).thenReturn(true);
        final KubernetesCluster cluster = new KubernetesCluster();
        cluster.setId(4007L);
        cluster.setEnvironment(EnvironmentType.K);
        when(jobService.findOpenshiftClusterForAppservice(appservice)).thenReturn(cluster);
        return cluster;
    }

    @Test
    void namespaceNameAvailability_existingOrPendingNamespaceIsUnavailable() throws Exception {
        stubOpenshiftNamespaceOrderAppserviceChecksPass();
        when(kubernetesNamespaceRepository.existsByCluster_IdAndNameIgnoreCase(4007L, "my-namespace"))
                .thenReturn(true);

        mockMvc.perform(get("/job/namespace-name-available")
                        .param("name", "my-namespace")
                        .param("appserviceId", String.valueOf(APPSERVICE_ID)))
                .andExpect(status().isOk())
                .andExpect(content().json("""
                        {"available":false,"message":"Ein Namespace mit diesem Namen existiert im Zielcluster bereits oder ist bereits vorgemerkt."}
                        """));
    }

    @Test
    void openshiftNamespaceOrder_validPayload_succeeds() throws Exception {
        stubOpenshiftNamespaceOrderAppserviceChecksPass();

        mockMvc.perform(post("/job/create/OPENSHIFT_NAMESPACE_ORDER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content(VALID_OPENSHIFT_NAMESPACE_ORDER))
                .andExpect(status().isOk());

        verify(jobService).openshiftNamespaceOrder(any(), eq("OPENSHIFT_NAMESPACE_ORDER"),
                any(Appservice.class), any(KubernetesCluster.class));
    }

    @Test
    void openshiftNamespaceOrder_emptyDescriptionAndQuayOrga_isAllowed() throws Exception {
        stubOpenshiftNamespaceOrderAppserviceChecksPass();

        mockMvc.perform(post("/job/create/OPENSHIFT_NAMESPACE_ORDER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"appserviceId":2002,"namespaceName":"my-namespace","description":"",
                                 "nodeSelector":"worker","ingress":"web2tier","memoryLimit":"4Gi",
                                 "pvLimit":2,"podLimit":8,"logging":"no","quayOrga":""}"""))
                .andExpect(status().isOk());

        verify(jobService).openshiftNamespaceOrder(any(), eq("OPENSHIFT_NAMESPACE_ORDER"),
                any(Appservice.class), any(KubernetesCluster.class));
    }

    @Test
    void openshiftNamespaceOrder_missingAppserviceId_isRejected() throws Exception {
        mockMvc.perform(post("/job/create/OPENSHIFT_NAMESPACE_ORDER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"namespaceName":"my-namespace","description":"desc",
                                 "nodeSelector":"worker","ingress":"web2tier","memoryLimit":"4Gi",
                                 "pvLimit":2,"podLimit":8,"logging":"no"}"""))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void openshiftNamespaceOrder_unknownAppservice_isBlocked() throws Exception {
        when(appserviceService.getAppservice(APPSERVICE_ID)).thenReturn(null);

        mockMvc.perform(post("/job/create/OPENSHIFT_NAMESPACE_ORDER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content(VALID_OPENSHIFT_NAMESPACE_ORDER))
                .andExpect(status().isForbidden());

        verifyNoInteractions(jobService);
    }

    @Test
    void openshiftNamespaceOrder_userCannotEditAppservice_isBlocked() throws Exception {
        final Appservice appservice = new Appservice();
        appservice.setId(APPSERVICE_ID);
        when(appserviceService.getAppservice(APPSERVICE_ID)).thenReturn(appservice);
        when(appserviceService.canUserEditAppservice(APPSERVICE_ID)).thenReturn(false);

        mockMvc.perform(post("/job/create/OPENSHIFT_NAMESPACE_ORDER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content(VALID_OPENSHIFT_NAMESPACE_ORDER))
                .andExpect(status().isForbidden());

        verifyNoInteractions(jobService);
    }

    @Test
    void openshiftNamespaceOrder_activeName_isRejectedBeforeQueueing() throws Exception {
        stubOpenshiftNamespaceOrderAppserviceChecksPass();
        when(jobRepository.existsActiveNamespaceCreation("OPENSHIFT_NAMESPACE_ORDER", "my-namespace", 4007L))
                .thenReturn(true);

        mockMvc.perform(post("/job/create/OPENSHIFT_NAMESPACE_ORDER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content(VALID_OPENSHIFT_NAMESPACE_ORDER))
                .andExpect(status().isBadRequest());

        verify(jobService, never()).openshiftNamespaceOrder(any(), anyString(), any(Appservice.class),
                any(KubernetesCluster.class));
    }

    @Test
    void openshiftNamespaceOrder_existingOrPendingName_isRejectedBeforeQueueing() throws Exception {
        stubOpenshiftNamespaceOrderAppserviceChecksPass();
        when(kubernetesNamespaceRepository.existsByCluster_IdAndNameIgnoreCase(4007L, "my-namespace"))
                .thenReturn(true);

        mockMvc.perform(post("/job/create/OPENSHIFT_NAMESPACE_ORDER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content(VALID_OPENSHIFT_NAMESPACE_ORDER))
                .andExpect(status().isBadRequest());

        verify(jobService, never()).openshiftNamespaceOrder(any(), anyString(), any(Appservice.class),
                any(KubernetesCluster.class));
    }

    @Test
    void openshiftNamespaceOrder_uppercaseNamespaceName_isRejected() throws Exception {
        stubOpenshiftNamespaceOrderAppserviceChecksPass();

        mockMvc.perform(post("/job/create/OPENSHIFT_NAMESPACE_ORDER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"appserviceId":2002,"namespaceName":"My-Namespace","description":"desc",
                                 "nodeSelector":"worker","ingress":"web2tier","memoryLimit":"4Gi",
                                 "pvLimit":2,"podLimit":8,"logging":"no"}"""))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void openshiftNamespaceOrder_namespaceNameTooLong_isRejected() throws Exception {
        stubOpenshiftNamespaceOrderAppserviceChecksPass();
        final String longName = "a".repeat(65);

        mockMvc.perform(post("/job/create/OPENSHIFT_NAMESPACE_ORDER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"appserviceId":2002,"namespaceName":"%s","description":"desc",
                                 "nodeSelector":"worker","ingress":"web2tier","memoryLimit":"4Gi",
                                 "pvLimit":2,"podLimit":8,"logging":"no"}""".formatted(longName)))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void openshiftNamespaceOrder_invalidNodeSelector_isRejected() throws Exception {
        stubOpenshiftNamespaceOrderAppserviceChecksPass();

        mockMvc.perform(post("/job/create/OPENSHIFT_NAMESPACE_ORDER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"appserviceId":2002,"namespaceName":"my-namespace","description":"desc",
                                 "nodeSelector":"bogus","ingress":"web2tier","memoryLimit":"4Gi",
                                 "pvLimit":2,"podLimit":8,"logging":"no"}"""))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void openshiftNamespaceOrder_invalidIngress_isRejected() throws Exception {
        stubOpenshiftNamespaceOrderAppserviceChecksPass();

        mockMvc.perform(post("/job/create/OPENSHIFT_NAMESPACE_ORDER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"appserviceId":2002,"namespaceName":"my-namespace","description":"desc",
                                 "nodeSelector":"worker","ingress":"bogus","memoryLimit":"4Gi",
                                 "pvLimit":2,"podLimit":8,"logging":"no"}"""))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void openshiftNamespaceOrder_memoryLimitInMebibytes_isRejected() throws Exception {
        stubOpenshiftNamespaceOrderAppserviceChecksPass();

        mockMvc.perform(post("/job/create/OPENSHIFT_NAMESPACE_ORDER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"appserviceId":2002,"namespaceName":"my-namespace","description":"desc",
                                 "nodeSelector":"worker","ingress":"web2tier","memoryLimit":"512Mi",
                                 "pvLimit":2,"podLimit":8,"logging":"no"}"""))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void openshiftNamespaceOrder_memoryLimitAboveMax_isRejected() throws Exception {
        stubOpenshiftNamespaceOrderAppserviceChecksPass();

        mockMvc.perform(post("/job/create/OPENSHIFT_NAMESPACE_ORDER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"appserviceId":2002,"namespaceName":"my-namespace","description":"desc",
                                 "nodeSelector":"worker","ingress":"web2tier","memoryLimit":"33Gi",
                                 "pvLimit":2,"podLimit":8,"logging":"no"}"""))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void openshiftNamespaceOrder_missingPvLimit_isRejected() throws Exception {
        stubOpenshiftNamespaceOrderAppserviceChecksPass();

        mockMvc.perform(post("/job/create/OPENSHIFT_NAMESPACE_ORDER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"appserviceId":2002,"namespaceName":"my-namespace","description":"desc",
                                 "nodeSelector":"worker","ingress":"web2tier","memoryLimit":"4Gi",
                                 "podLimit":8,"logging":"no"}"""))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void openshiftNamespaceOrder_pvLimitAboveMax_isRejected() throws Exception {
        stubOpenshiftNamespaceOrderAppserviceChecksPass();

        mockMvc.perform(post("/job/create/OPENSHIFT_NAMESPACE_ORDER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"appserviceId":2002,"namespaceName":"my-namespace","description":"desc",
                                 "nodeSelector":"worker","ingress":"web2tier","memoryLimit":"4Gi",
                                 "pvLimit":10,"podLimit":8,"logging":"no"}"""))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void openshiftNamespaceOrder_missingPodLimit_isRejected() throws Exception {
        stubOpenshiftNamespaceOrderAppserviceChecksPass();

        mockMvc.perform(post("/job/create/OPENSHIFT_NAMESPACE_ORDER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"appserviceId":2002,"namespaceName":"my-namespace","description":"desc",
                                 "nodeSelector":"worker","ingress":"web2tier","memoryLimit":"4Gi",
                                 "pvLimit":2,"logging":"no"}"""))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void openshiftNamespaceOrder_podLimitBelowMin_isRejected() throws Exception {
        stubOpenshiftNamespaceOrderAppserviceChecksPass();

        mockMvc.perform(post("/job/create/OPENSHIFT_NAMESPACE_ORDER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"appserviceId":2002,"namespaceName":"my-namespace","description":"desc",
                                 "nodeSelector":"worker","ingress":"web2tier","memoryLimit":"4Gi",
                                 "pvLimit":2,"podLimit":1,"logging":"no"}"""))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void openshiftNamespaceOrder_podLimitAboveMax_isRejected() throws Exception {
        stubOpenshiftNamespaceOrderAppserviceChecksPass();

        mockMvc.perform(post("/job/create/OPENSHIFT_NAMESPACE_ORDER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"appserviceId":2002,"namespaceName":"my-namespace","description":"desc",
                                 "nodeSelector":"worker","ingress":"web2tier","memoryLimit":"4Gi",
                                 "pvLimit":2,"podLimit":129,"logging":"no"}"""))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void openshiftNamespaceOrder_invalidLogging_isRejected() throws Exception {
        stubOpenshiftNamespaceOrderAppserviceChecksPass();

        mockMvc.perform(post("/job/create/OPENSHIFT_NAMESPACE_ORDER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"appserviceId":2002,"namespaceName":"my-namespace","description":"desc",
                                 "nodeSelector":"worker","ingress":"web2tier","memoryLimit":"4Gi",
                                 "pvLimit":2,"podLimit":8,"logging":"bogus"}"""))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void openshiftNamespaceOrder_quayOrgaInvalidCharacters_isRejected() throws Exception {
        stubOpenshiftNamespaceOrderAppserviceChecksPass();

        mockMvc.perform(post("/job/create/OPENSHIFT_NAMESPACE_ORDER").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"appserviceId":2002,"namespaceName":"my-namespace","description":"desc",
                                 "nodeSelector":"worker","ingress":"web2tier","memoryLimit":"4Gi",
                                 "pvLimit":2,"podLimit":8,"logging":"no","quayOrga":"My_Org"}"""))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    // -----------------------------------------------------------------------------------------------------------------
    // Tests for PAKETSHOP_REPO_*
    // -----------------------------------------------------------------------------------------------------------------

    private static final long REPO_ID = 4004L;
    private static final String PAKETSHOP_ATTACH_PAYLOAD = """
            {"name":"my-repo-test","enabled":true,"gpgcheck":false,
             "control_paketshop_repos_systems":["test.srv.muenchen.de"]}""";

    private void performPaketshop(final String job, final String body, final ResultMatcher expectedStatus) throws Exception {
        mockMvc.perform(post("/job/create/" + job)
                        .contentType(MediaType.APPLICATION_JSON)
                        .content(body))
                .andExpect(expectedStatus);
    }

    private void stubPaketshopAppservice(final boolean canEdit) {
        final Appservice appservice = new Appservice();
        appservice.setId(APPSERVICE_ID);
        appservice.setEnvironment(EnvironmentType.C);
        when(appserviceService.getAppservice(APPSERVICE_ID)).thenReturn(appservice);
        when(appserviceService.canUserEditAppservice(APPSERVICE_ID)).thenReturn(canEdit);
    }

    @Test
    void repositoryNameAvailability_existingOrPendingRepositoryIsUnavailable() throws Exception {
        stubPaketshopAppservice(true);
        when(repositoryService.existsByName("my-repo-test")).thenReturn(false);
        when(jobRepository.existsActiveResourceCreation(
                List.of("PAKETSHOP_REPO_CREATE", "PAKETSHOP_REPO_COPY"), "my-repo-test")).thenReturn(true);

        mockMvc.perform(get("/job/repository-name-available")
                        .param("name", "my-repo-test")
                        .param("appserviceId", String.valueOf(APPSERVICE_ID)))
                .andExpect(status().isOk())
                .andExpect(content().json("""
                        {"available":false,"message":"Ein Repository mit diesem Namen existiert bereits oder ist bereits vorgemerkt."}
                        """));
    }

    @Test
    void repositoryNameAvailability_testSuffixOnProductionServiceIsUnavailable() throws Exception {
        final Appservice appservice = new Appservice();
        appservice.setId(APPSERVICE_ID);
        appservice.setEnvironment(EnvironmentType.P);
        when(appserviceService.getAppservice(APPSERVICE_ID)).thenReturn(appservice);
        when(appserviceService.canUserEditAppservice(APPSERVICE_ID)).thenReturn(true);

        mockMvc.perform(get("/job/repository-name-available")
                        .param("name", "my-repo-test")
                        .param("appserviceId", String.valueOf(APPSERVICE_ID)))
                .andExpect(status().isOk())
                .andExpect(content().json("""
                        {"available":false,"message":"Repository-Namen mit '-test' sind nur für Anwendungsservices der Umgebung C oder K erlaubt."}
                        """));
        verifyNoInteractions(jobService);
    }

    private void stubPaketshopRepository(final boolean locked, final int appserviceCount, final boolean canEdit) {
        stubPaketshopRepository(locked ? RepositoryLockStatus.LOCKED : RepositoryLockStatus.OPEN, appserviceCount, canEdit);
    }

    private void stubPaketshopRepository(final RepositoryLockStatus lockStatus, final int appserviceCount, final boolean canEdit) {
        stubPaketshopRepository(lockStatus, appserviceCount, canEdit, EnvironmentType.K);
    }

    private void stubPaketshopRepository(final RepositoryLockStatus lockStatus, final int appserviceCount, final boolean canEdit,
                                         final EnvironmentType environment) {
        final Repository repository = new Repository();
        repository.setId(REPO_ID);
        repository.setName("my-repo-test");
        repository.setLockStatus(lockStatus);
        final Set<Appservice> appservices = new LinkedHashSet<>();
        for (int i = 0; i < appserviceCount; i++) {
            final Appservice appservice = new Appservice();
            appservice.setId(APPSERVICE_ID + i);
            appservice.setEnvironment(environment);
            appservices.add(appservice);
        }
        repository.setAppservices(appservices);
        when(repositoryService.findByNameWithAppservices("my-repo-test")).thenReturn(Optional.of(repository));
        when(repositoryService.canUserEditRepository(REPO_ID)).thenReturn(canEdit);
    }

    private Server stubPaketshopServer(final boolean canEdit, final int appserviceCount) {
        return stubPaketshopServer(canEdit, appserviceCount, EnvironmentType.K);
    }

    private Server stubPaketshopServer(final boolean canEdit, final int appserviceCount, final EnvironmentType environment) {
        final Server server = new Server();
        server.setId(SERVER_ID);
        server.setFqdn("test.srv.muenchen.de");
        server.setPowerState("poweredOn");
        final Cloud cloud = new Cloud();
        cloud.setCloudType(CloudType.VMWARE);
        server.setCloud(cloud);
        when(serverService.findByFqdnIn(anyList())).thenReturn(List.of(server));
        when(serverService.canUserEditServer(SERVER_ID)).thenReturn(canEdit);
        final List<AppserviceNameAndSysId> appservices = new ArrayList<>();
        for (int i = 0; i < appserviceCount; i++) {
            final AppserviceNameAndSysId projection = mock(AppserviceNameAndSysId.class);
            when(projection.getId()).thenReturn(SERVER_APPSERVICE_ID);
            appservices.add(projection);
        }
        when(appserviceService.getAppservicesByServerId(SERVER_ID)).thenReturn(appservices);
        final Appservice serverAppservice = new Appservice();
        serverAppservice.setId(SERVER_APPSERVICE_ID);
        serverAppservice.setEnvironment(environment);
        when(appserviceService.getAppservice(SERVER_APPSERVICE_ID)).thenReturn(serverAppservice);
        return server;
    }

    @Test
    void paketshopRepoCreate_userCannotEditAppservice_isBlocked() throws Exception {
        stubPaketshopAppservice(false);

        performPaketshop("PAKETSHOP_REPO_CREATE", "{\"appserviceId\":2002,\"name\":\"my-repo-test\"}", status().isForbidden());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoCreate_nameWithoutTestOrProdSuffix_isRejected() throws Exception {
        stubPaketshopAppservice(true);

        performPaketshop("PAKETSHOP_REPO_CREATE", "{\"appserviceId\":2002,\"name\":\"my-repo\"}", status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoCreate_nameWithInvalidCharacters_isRejected() throws Exception {
        stubPaketshopAppservice(true);

        performPaketshop("PAKETSHOP_REPO_CREATE", "{\"appserviceId\":2002,\"name\":\"my repo;rm-test\"}", status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoCreate_nameWithSlashAndExclamationMark_isAllowed() throws Exception {
        stubPaketshopAppservice(true);

        performPaketshop("PAKETSHOP_REPO_CREATE", "{\"appserviceId\":2002,\"name\":\"team/my!repo-test\"}", status().isOk());

        verify(jobService).paketshopRepoCreate(eq("PAKETSHOP_REPO_CREATE"), eq("team/my!repo-test"), eq(APPSERVICE_ID),
                isNull(), isNull(), isNull(), isNull(), isNull(), eq(false));
    }

    @Test
    void paketshopRepoCreate_selfOnly_isPassedToJobService() throws Exception {
        stubPaketshopAppservice(true);

        performPaketshop("PAKETSHOP_REPO_CREATE", "{\"appserviceId\":2002,\"name\":\"my-repo-test\",\"self_only\":true}", status().isOk());

        verify(jobService).paketshopRepoCreate(eq("PAKETSHOP_REPO_CREATE"), eq("my-repo-test"), eq(APPSERVICE_ID),
                isNull(), isNull(), isNull(), isNull(), isNull(), eq(true));
    }

    @Test
    void paketshopRepoCreate_nonBooleanSelfOnly_isRejected() throws Exception {
        stubPaketshopAppservice(true);

        performPaketshop("PAKETSHOP_REPO_CREATE", "{\"appserviceId\":2002,\"name\":\"my-repo-test\",\"self_only\":\"yes\"}", status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoCreate_existingName_isRejected() throws Exception {
        stubPaketshopAppservice(true);
        when(repositoryService.existsByName("my-repo-test")).thenReturn(true);

        performPaketshop("PAKETSHOP_REPO_CREATE", "{\"appserviceId\":2002,\"name\":\"my-repo-test\"}", status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoCreate_activeName_isRejectedBeforeQueueing() throws Exception {
        stubPaketshopAppservice(true);
        when(jobRepository.existsActiveResourceCreation(
                List.of("PAKETSHOP_REPO_CREATE", "PAKETSHOP_REPO_COPY"), "my-repo-test")).thenReturn(true);

        performPaketshop("PAKETSHOP_REPO_CREATE", "{\"appserviceId\":2002,\"name\":\"my-repo-test\"}",
                status().isBadRequest());

        verify(jobService, never()).paketshopRepoCreate(anyString(), anyString(), anyLong(),
                any(), any(), any(), any(), any(), anyBoolean());
    }

    @Test
    void paketshopRepoCreate_nonHttpUpstreamUrl_isRejected() throws Exception {
        stubPaketshopAppservice(true);

        performPaketshop("PAKETSHOP_REPO_CREATE",
                "{\"appserviceId\":2002,\"name\":\"my-repo-test\",\"upstream-url\":\"ftp://mirror.example.org/repo\"}",
                status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoCreate_nonBooleanUpstreamAllPackages_isRejected() throws Exception {
        stubPaketshopAppservice(true);

        performPaketshop("PAKETSHOP_REPO_CREATE",
                "{\"appserviceId\":2002,\"name\":\"my-repo-test\",\"upstream-all-packages\":\"yes\"}",
                status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoCopy_newNameWithoutTestOrProdSuffix_isRejected() throws Exception {
        stubPaketshopRepository(false, 1, true);

        performPaketshop("PAKETSHOP_REPO_COPY", "{\"name\":\"my-copy\",\"copy-from\":\"my-repo-test\"}", status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoCopy_sourceLocked_isRejected() throws Exception {
        stubPaketshopRepository(true, 1, true);

        performPaketshop("PAKETSHOP_REPO_COPY", "{\"name\":\"my-copy-prod\",\"copy-from\":\"my-repo-test\"}", status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoCopy_userCannotEditSource_isBlocked() throws Exception {
        stubPaketshopRepository(false, 1, false);

        performPaketshop("PAKETSHOP_REPO_COPY", "{\"name\":\"my-copy-prod\",\"copy-from\":\"my-repo-test\"}", status().isForbidden());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoCopy_activeTargetName_isRejectedBeforeQueueing() throws Exception {
        stubPaketshopRepository(RepositoryLockStatus.OPEN, 1, true, EnvironmentType.P);
        when(jobRepository.existsActiveResourceCreation(
                List.of("PAKETSHOP_REPO_CREATE", "PAKETSHOP_REPO_COPY"), "my-copy-prod")).thenReturn(true);

        performPaketshop("PAKETSHOP_REPO_COPY",
                "{\"name\":\"my-copy-prod\",\"copy-from\":\"my-repo-test\"}", status().isBadRequest());

        verify(jobService, never()).paketshopRepoCopy(anyString(), anyString(), any(Repository.class));
    }

    @Test
    void paketshopRepoDelete_unknownRepository_isRejected() throws Exception {
        when(repositoryService.findByNameWithAppservices("my-repo-test")).thenReturn(Optional.empty());

        performPaketshop("PAKETSHOP_REPO_DELETE", "{\"name\":\"my-repo-test\"}", status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoDelete_repositoryWithMultipleAppservices_isBlocked() throws Exception {
        stubPaketshopRepository(false, 2, true);

        performPaketshop("PAKETSHOP_REPO_DELETE", "{\"name\":\"my-repo-test\"}", status().isForbidden());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoDelete_mountedRepository_isBlocked() throws Exception {
        stubPaketshopRepository(false, 1, true);
        when(repositoryService.findMountedRepositoryNames(List.of(REPO_ID))).thenReturn(List.of("my-repo-test"));

        mockMvc.perform(post("/job/create/PAKETSHOP_REPO_DELETE")
                        .contentType(MediaType.APPLICATION_JSON).content("{\"name\":\"my-repo-test\"}"))
                .andExpect(status().isBadRequest())
                .andExpect(content().string(org.hamcrest.Matchers.containsString("my-repo-test")));
        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoDelete_batchWithMountedRepository_doesNotCreateAnyJob() throws Exception {
        stubPaketshopRepository(false, 1, true);
        Repository other = new Repository();
        other.setId(REPO_ID + 1);
        other.setName("other-test");
        other.setLockStatus(RepositoryLockStatus.OPEN);
        other.setAppservices(new LinkedHashSet<>(Set.of(new Appservice())));
        when(repositoryService.findByNameWithAppservices("other-test")).thenReturn(Optional.of(other));
        when(repositoryService.canUserEditRepository(REPO_ID + 1)).thenReturn(true);
        when(repositoryService.findMountedRepositoryNames(List.of(REPO_ID, REPO_ID + 1))).thenReturn(List.of("other-test"));

        mockMvc.perform(post("/job/create/PAKETSHOP_REPO_DELETE")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"names\":[\"my-repo-test\",\"other-test\"]}"))
                .andExpect(status().isBadRequest())
                .andExpect(content().string(org.hamcrest.Matchers.containsString("other-test")));
        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoDelete_batchWithoutMounts_createsJobsTogether() throws Exception {
        stubPaketshopRepository(false, 1, true);
        Repository other = new Repository();
        other.setId(REPO_ID + 1);
        other.setName("other-test");
        other.setLockStatus(RepositoryLockStatus.OPEN);
        other.setAppservices(new LinkedHashSet<>(Set.of(new Appservice())));
        when(repositoryService.findByNameWithAppservices("other-test")).thenReturn(Optional.of(other));
        when(repositoryService.canUserEditRepository(REPO_ID + 1)).thenReturn(true);

        performPaketshop("PAKETSHOP_REPO_DELETE", "{\"names\":[\"my-repo-test\",\"other-test\"]}", status().isOk());
        verify(repositoryService).findMountedRepositoryNames(List.of(REPO_ID, REPO_ID + 1));
        verify(jobService).paketshopReposDelete(eq("PAKETSHOP_REPO_DELETE"), argThat(repos -> repos.size() == 2));
    }

    @Test
    void paketshopRepoDelete_emptyBatch_isRejected() throws Exception {
        performPaketshop("PAKETSHOP_REPO_DELETE", "{\"names\":[]}", status().isBadRequest());
        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoAttachOwnedRepo_userCannotEditRepository_isBlocked() throws Exception {
        stubPaketshopRepository(false, 1, false);
        stubPaketshopServer(true, 1);

        performPaketshop("PAKETSHOP_REPO_ATTACH_OWNED_REPO", PAKETSHOP_ATTACH_PAYLOAD, status().isForbidden());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoAttachNotOwnedRepo_userCanEditRepository_isRejected() throws Exception {
        stubPaketshopRepository(false, 1, true);
        stubPaketshopServer(true, 1);

        performPaketshop("PAKETSHOP_REPO_ATTACH_NOT_OWNED_REPO", PAKETSHOP_ATTACH_PAYLOAD, status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoAttachNotOwnedRepo_selfOnlyRepository_isBlocked() throws Exception {
        stubPaketshopRepository(RepositoryLockStatus.SELF_ONLY, 1, false);
        stubPaketshopServer(true, 1);

        performPaketshop("PAKETSHOP_REPO_ATTACH_NOT_OWNED_REPO", PAKETSHOP_ATTACH_PAYLOAD, status().isForbidden());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoAttachOwnedRepo_selfOnlyRepository_isAllowed() throws Exception {
        stubPaketshopRepository(RepositoryLockStatus.SELF_ONLY, 1, true);
        stubPaketshopServer(true, 1);

        performPaketshop("PAKETSHOP_REPO_ATTACH_OWNED_REPO", PAKETSHOP_ATTACH_PAYLOAD, status().isOk());

        verify(jobService).paketshopRepoAttach(eq("PAKETSHOP_REPO_ATTACH_OWNED_REPO"), any(), eq(true), eq(false),
                argThat(servers -> servers.size() == 1 && servers.getFirst().getId() == SERVER_ID));
    }

    @Test
    void paketshopRepoAttachNotOwnedRepo_repositoryWithMultipleAppservices_isBlocked() throws Exception {
        stubPaketshopRepository(false, 2, false);
        stubPaketshopServer(true, 1);

        performPaketshop("PAKETSHOP_REPO_ATTACH_NOT_OWNED_REPO", PAKETSHOP_ATTACH_PAYLOAD, status().isForbidden());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoAttach_userCannotEditServer_isBlocked() throws Exception {
        stubPaketshopRepository(false, 1, true);
        stubPaketshopServer(false, 1);

        performPaketshop("PAKETSHOP_REPO_ATTACH_OWNED_REPO", PAKETSHOP_ATTACH_PAYLOAD, status().isForbidden());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoAttach_poweredOffServer_isRejected() throws Exception {
        stubPaketshopRepository(false, 1, true);
        stubPaketshopServer(true, 1).setPowerState("poweredOff");

        performPaketshop("PAKETSHOP_REPO_ATTACH_OWNED_REPO", PAKETSHOP_ATTACH_PAYLOAD, status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoDetach_poweredOffServer_isRejected() throws Exception {
        stubPaketshopRepository(false, 1, true);
        stubPaketshopServer(true, 1).setPowerState("poweredOff");

        performPaketshop("PAKETSHOP_REPO_DETACH",
                "{\"name\":\"my-repo-test\",\"control_paketshop_repos_systems\":[\"test.srv.muenchen.de\"]}",
                status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoAttach_serverWithMultipleAppservices_isBlocked() throws Exception {
        stubPaketshopRepository(false, 1, true);
        stubPaketshopServer(true, 2);

        performPaketshop("PAKETSHOP_REPO_ATTACH_OWNED_REPO", PAKETSHOP_ATTACH_PAYLOAD, status().isForbidden());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoAttach_productionServerOnTestRepository_isRejected() throws Exception {
        stubPaketshopRepository(RepositoryLockStatus.OPEN, 1, true, EnvironmentType.K);
        stubPaketshopServer(true, 1, EnvironmentType.P);

        performPaketshop("PAKETSHOP_REPO_ATTACH_OWNED_REPO", PAKETSHOP_ATTACH_PAYLOAD, status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoAttach_testServerOnProductionRepository_isRejected() throws Exception {
        stubPaketshopRepository(RepositoryLockStatus.OPEN, 1, true, EnvironmentType.P);
        stubPaketshopServer(true, 1, EnvironmentType.C);

        performPaketshop("PAKETSHOP_REPO_ATTACH_OWNED_REPO", PAKETSHOP_ATTACH_PAYLOAD, status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoAttach_productionServerOnProductionRepository_isAllowed() throws Exception {
        stubPaketshopRepository(RepositoryLockStatus.OPEN, 1, true, EnvironmentType.P);
        stubPaketshopServer(true, 1, EnvironmentType.P);

        performPaketshop("PAKETSHOP_REPO_ATTACH_OWNED_REPO", PAKETSHOP_ATTACH_PAYLOAD, status().isOk());
    }

    @Test
    void paketshopRepoAttach_kServerOnCRepository_isAllowed() throws Exception {
        stubPaketshopRepository(RepositoryLockStatus.OPEN, 1, true, EnvironmentType.C);
        stubPaketshopServer(true, 1, EnvironmentType.K);

        performPaketshop("PAKETSHOP_REPO_ATTACH_OWNED_REPO", PAKETSHOP_ATTACH_PAYLOAD, status().isOk());
    }

    @Test
    void paketshopRepoAttach_unknownServerFqdn_isRejected() throws Exception {
        stubPaketshopRepository(false, 1, true);
        when(serverService.findByFqdnIn(anyList())).thenReturn(List.of());

        performPaketshop("PAKETSHOP_REPO_ATTACH_OWNED_REPO", PAKETSHOP_ATTACH_PAYLOAD, status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoAttach_systemsNotAList_isRejected() throws Exception {
        stubPaketshopRepository(false, 1, true);

        performPaketshop("PAKETSHOP_REPO_ATTACH_OWNED_REPO", """
                {"name":"my-repo-test","enabled":true,"gpgcheck":false,
                 "control_paketshop_repos_systems":"test.srv.muenchen.de"}""", status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoDetach_userCannotEditRepositoryButServer_isAllowed() throws Exception {
        stubPaketshopRepository(false, 1, false);
        stubPaketshopServer(true, 1);

        performPaketshop("PAKETSHOP_REPO_DETACH",
                "{\"name\":\"my-repo-test\",\"control_paketshop_repos_systems\":[\"test.srv.muenchen.de\"]}",
                status().isOk());
    }

    @Test
    void paketshopRepoDetach_userCannotEditServer_isBlocked() throws Exception {
        stubPaketshopRepository(false, 1, true);
        stubPaketshopServer(false, 1);

        performPaketshop("PAKETSHOP_REPO_DETACH",
                "{\"name\":\"my-repo-test\",\"control_paketshop_repos_systems\":[\"test.srv.muenchen.de\"]}",
                status().isForbidden());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoDetach_repositoryWithMultipleAppservices_isBlocked() throws Exception {
        stubPaketshopRepository(false, 2, false);
        stubPaketshopServer(true, 1);

        performPaketshop("PAKETSHOP_REPO_DETACH",
                "{\"name\":\"my-repo-test\",\"control_paketshop_repos_systems\":[\"test.srv.muenchen.de\"]}",
                status().isForbidden());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoAttach_hardwareServer_isRejected() throws Exception {
        stubPaketshopRepository(false, 1, true);
        stubPaketshopServer(true, 1).getCloud().setCloudType(CloudType.OLVM);

        performPaketshop("PAKETSHOP_REPO_ATTACH_OWNED_REPO", PAKETSHOP_ATTACH_PAYLOAD, status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoDetach_hardwareServer_isRejected() throws Exception {
        stubPaketshopRepository(false, 1, true);
        stubPaketshopServer(true, 1).getCloud().setCloudType(CloudType.UCS_MANAGER);

        performPaketshop("PAKETSHOP_REPO_DETACH",
                "{\"name\":\"my-repo-test\",\"control_paketshop_repos_systems\":[\"test.srv.muenchen.de\"]}",
                status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void paketshopRepoDetach_lockedRepository_isRejected() throws Exception {
        stubPaketshopRepository(true, 1, true);
        stubPaketshopServer(true, 1);

        performPaketshop("PAKETSHOP_REPO_DETACH",
                "{\"name\":\"my-repo-test\",\"control_paketshop_repos_systems\":[\"test.srv.muenchen.de\"]}",
                status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    // -----------------------------------------------------------------------------------------------------------------
    // Tests for security
    // -----------------------------------------------------------------------------------------------------------------

    @Test
    void mountpointChange_reservedPathViaVolumeGroup_isBlockedByEditableFlag() throws Exception {
        when(serverService.canUserEditServer(SERVER_ID)).thenReturn(true);
        when(snapshotService.getSnapshotsByServerId(SERVER_ID)).thenReturn(Collections.emptyList());
        when(mountPointService.getMountPointByServerIdAndPath(SERVER_ID, "/boot"))
                .thenReturn(MountPointDTO.builder().diskPath("/boot").editable(false).capacityInBytes(1024L * 1024 * 1024).build());

        mockMvc.perform(post("/job/create/LINUX_MOUNTPOINT_CHANGE").param("serverId", String.valueOf(SERVER_ID))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"mountPoint\":\"/boot\",\"newSize\":2000,\"volumeGroup\":\"vg00\"}"))
                .andExpect(status().isForbidden());

        verifyNoInteractions(jobService);
    }

    @Test
    void mountpointChange_newMountpointViaVolumeGroup_stillWorks() throws Exception {
        when(serverService.canUserEditServer(SERVER_ID)).thenReturn(true);
        when(snapshotService.getSnapshotsByServerId(SERVER_ID)).thenReturn(Collections.emptyList());
        when(mountPointService.getMountPointByServerIdAndPath(SERVER_ID, "/data/newvol")).thenReturn(null);

        mockMvc.perform(post("/job/create/LINUX_MOUNTPOINT_CHANGE").param("serverId", String.valueOf(SERVER_ID))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"mountPoint\":\"/data/newvol\",\"newSize\":50,\"volumeGroup\":\"vg00\"}"))
                .andExpect(status().isOk());

        verify(jobService).linuxMountpointChange(eq(SERVER_ID), eq("LINUX_MOUNTPOINT_CHANGE"), eq("/data/newvol"), eq(50), eq("newvol"), eq("vg00"));
    }

    @Test
    void windowsPartitionChange_nonEditablePartition_isBlocked() throws Exception {
        when(serverService.canUserEditServer(SERVER_ID)).thenReturn(true);
        when(mountPointService.getMountPointByServerIdAndPath(SERVER_ID, "C:"))
                .thenReturn(MountPointDTO.builder().diskPath("C:").editable(false).capacityInBytes(1024L * 1024 * 1024).build());

        mockMvc.perform(post("/job/create/WINDOWS_PARTITION_CHANGE").param("serverId", String.valueOf(SERVER_ID))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"partition\":\"C:\",\"newSize\":100}"))
                .andExpect(status().isForbidden());

        verifyNoInteractions(jobService);
    }

    @Test
    void loadbalancerPoolMembers_addedMemberRequiresEditNotJustView_isBlocked() throws Exception {
        when(loadbalancerService.canUserEditLoadbalancer(anyLong())).thenReturn(true);
        when(loadbalancerService.getLoadbalancerById(anyLong())).thenReturn(
                UnifiedLoadbalancer.builder()
                        .wafEnabled(false)
                        .pools(List.of(UnifiedLoadbalancerPoolDTO.builder()
                                .name("pool1")
                                .members(List.of())
                                .build()))
                        .build());
        when(serverService.canUserEditServer(SERVER_ID)).thenReturn(false);
        when(serverService.canUserViewServer(SERVER_ID)).thenReturn(true); // The user can only view the server.

        mockMvc.perform(post("/job/create/LOADBALANCER_F5_CHANGE_POOL_MEMBERS").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"lb_virtual_server_id":123,"pool_name":"pool1",
                                 "added":[{"server_id":1001,"port":443}]}"""))
                .andExpect(status().isForbidden());

        verify(serverService).canUserEditServer(SERVER_ID);
        verifyNoInteractions(jobService);
    }

    @Test
    void loadbalancerPoolMembers_wafEnabled_isBlocked() throws Exception {
        when(loadbalancerService.canUserEditLoadbalancer(anyLong())).thenReturn(true);
        when(loadbalancerService.getLoadbalancerById(anyLong())).thenReturn(
                UnifiedLoadbalancer.builder()
                        .wafEnabled(true)
                        .pools(List.of(UnifiedLoadbalancerPoolDTO.builder()
                                .name("pool1")
                                .members(List.of())
                                .build()))
                        .build());

        mockMvc.perform(post("/job/create/LOADBALANCER_F5_CHANGE_POOL_MEMBERS").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"lb_virtual_server_id":123,"pool_name":"pool1",
                                 "removed":[{"ip":"10.0.0.1","port":443}]}"""))
                .andExpect(status().isForbidden());

        verifyNoInteractions(jobService);
    }

    @Test
    void loadbalancerPoolMembers_capPool_isBlocked() throws Exception {
        when(loadbalancerService.canUserEditLoadbalancer(anyLong())).thenReturn(true);
        when(loadbalancerService.getLoadbalancerById(anyLong())).thenReturn(
                UnifiedLoadbalancer.builder()
                        .wafEnabled(false)
                        .pools(List.of(UnifiedLoadbalancerPoolDTO.builder()
                                .name("pool1")
                                .members(List.of(UnifiedLoadbalancerMemberDTO.builder()
                                        .ip("10.0.0.1")
                                        .port(32201)
                                        .serverId(null)
                                        .build()))
                                .build()))
                        .build());

        mockMvc.perform(post("/job/create/LOADBALANCER_F5_CHANGE_POOL_MEMBERS").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"lb_virtual_server_id":123,"pool_name":"pool1",
                                 "removed":[{"ip":"10.0.0.1","port":32201}]}"""))
                .andExpect(status().isForbidden());

        verifyNoInteractions(jobService);
    }

    @Test
    void loadbalancerPoolMembers_unresolvedMember_isBlocked() throws Exception {
        when(loadbalancerService.canUserEditLoadbalancer(anyLong())).thenReturn(true);
        when(loadbalancerService.getLoadbalancerById(anyLong())).thenReturn(
                UnifiedLoadbalancer.builder()
                        .wafEnabled(false)
                        .pools(List.of(UnifiedLoadbalancerPoolDTO.builder()
                                .name("pool1")
                                .members(List.of(UnifiedLoadbalancerMemberDTO.builder()
                                        .ip("10.0.0.1")
                                        .port(443)
                                        .serverId(2002L)
                                        .serverName(null)
                                        .build()))
                                .build()))
                        .build());

        mockMvc.perform(post("/job/create/LOADBALANCER_F5_CHANGE_POOL_MEMBERS").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"lb_virtual_server_id":123,"pool_name":"pool1",
                                 "removed":[{"ip":"10.0.0.1","port":443}]}"""))
                .andExpect(status().isForbidden());

        verifyNoInteractions(jobService);
    }

    @Test
    void loadbalancerPoolMembers_memberNameDoesNotMatchDbServer_isBlocked() throws Exception {
        final Server dbServer = new Server();
        dbServer.setId(2002L);
        dbServer.setName("actual-server-name");

        when(loadbalancerService.canUserEditLoadbalancer(anyLong())).thenReturn(true);
        when(loadbalancerService.getLoadbalancerById(anyLong())).thenReturn(
                UnifiedLoadbalancer.builder()
                        .wafEnabled(false)
                        .pools(List.of(UnifiedLoadbalancerPoolDTO.builder()
                                .name("pool1")
                                .members(List.of(UnifiedLoadbalancerMemberDTO.builder()
                                        .ip("10.0.0.1")
                                        .port(443)
                                        .serverId(2002L)
                                        .serverName("stale-server-name")
                                        .build()))
                                .build()))
                        .build());
        when(serverService.findById(2002L)).thenReturn(Optional.of(dbServer));

        mockMvc.perform(post("/job/create/LOADBALANCER_F5_CHANGE_POOL_MEMBERS").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"lb_virtual_server_id":123,"pool_name":"pool1",
                                 "removed":[{"ip":"10.0.0.1","port":443}]}"""))
                .andExpect(status().isForbidden());

        verifyNoInteractions(jobService);
    }

    @Test
    void loadbalancerPoolMembers_memberIpDoesNotMatchDbServer_isBlocked() throws Exception {
        final Server dbServer = new Server();
        dbServer.setId(2002L);
        dbServer.setName("app-server-1");

        when(loadbalancerService.canUserEditLoadbalancer(anyLong())).thenReturn(true);
        when(loadbalancerService.getLoadbalancerById(anyLong())).thenReturn(
                UnifiedLoadbalancer.builder()
                        .wafEnabled(false)
                        .pools(List.of(UnifiedLoadbalancerPoolDTO.builder()
                                .name("pool1")
                                .members(List.of(UnifiedLoadbalancerMemberDTO.builder()
                                        .ip("10.0.0.1")
                                        .port(443)
                                        .serverId(2002L)
                                        .serverName("app-server-1")
                                        .build()))
                                .build()))
                        .build());
        when(serverService.findById(2002L)).thenReturn(Optional.of(dbServer));
        when(serverService.findServersByIpAddress("10.0.0.1")).thenReturn(List.of());

        mockMvc.perform(post("/job/create/LOADBALANCER_F5_CHANGE_POOL_MEMBERS").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"lb_virtual_server_id":123,"pool_name":"pool1",
                                 "removed":[{"ip":"10.0.0.1","port":443}]}"""))
                .andExpect(status().isForbidden());

        verifyNoInteractions(jobService);
    }

    /**
     * Builds a pool member and registers the {@link ServerService} stubs so that
     * {@code memberMatchesServerInDb} accepts it as fully resolved (serverId/serverName/ip
     * all match a known server).
     */
    private UnifiedLoadbalancerMemberDTO resolvedMember(final long serverId, final String name, final String ip, final int port) {
        final Server dbServer = new Server();
        dbServer.setId(serverId);
        dbServer.setName(name);
        when(serverService.findById(serverId)).thenReturn(Optional.of(dbServer));
        when(serverService.findServersByIpAddress(ip)).thenReturn(List.of(dbServer));
        return UnifiedLoadbalancerMemberDTO.builder()
                .ip(ip)
                .port(port)
                .serverId(serverId)
                .serverName(name)
                .build();
    }

    private void stubPoolWithMembers(final UnifiedLoadbalancerMemberDTO... members) {
        when(loadbalancerService.canUserEditLoadbalancer(anyLong())).thenReturn(true);
        when(loadbalancerService.getLoadbalancerById(anyLong())).thenReturn(
                UnifiedLoadbalancer.builder()
                        .wafEnabled(false)
                        .pools(List.of(UnifiedLoadbalancerPoolDTO.builder()
                                .name("pool1")
                                .members(List.of(members))
                                .build()))
                        .build());
    }

    @Test
    void loadbalancerPoolMembers_removingLastMember_isBlocked() throws Exception {
        final UnifiedLoadbalancerMemberDTO member = resolvedMember(2002L, "app-server-1", "10.0.0.1", 443);
        stubPoolWithMembers(member);

        mockMvc.perform(post("/job/create/LOADBALANCER_F5_CHANGE_POOL_MEMBERS").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"lb_virtual_server_id":123,"pool_name":"pool1",
                                 "removed":[{"ip":"10.0.0.1","port":443}]}"""))
                .andExpect(status().isBadRequest());

        verifyNoInteractions(jobService);
    }

    @Test
    void loadbalancerPoolMembers_removingOneOfTwoMembers_isAllowed() throws Exception {
        final UnifiedLoadbalancerMemberDTO member1 = resolvedMember(2002L, "app-server-1", "10.0.0.1", 443);
        final UnifiedLoadbalancerMemberDTO member2 = resolvedMember(2003L, "app-server-2", "10.0.0.2", 443);
        stubPoolWithMembers(member1, member2);

        mockMvc.perform(post("/job/create/LOADBALANCER_F5_CHANGE_POOL_MEMBERS").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"lb_virtual_server_id":123,"pool_name":"pool1",
                                 "removed":[{"ip":"10.0.0.1","port":443}]}"""))
                .andExpect(status().isOk());

        verify(jobService).loadbalancerF5ChangePoolMembers(eq(123L), eq("pool1"), anyList(), anyList(),
                eq("LOADBALANCER_F5_CHANGE_POOL_MEMBERS"));
    }

    @Test
    void loadbalancerPoolMembers_removingLastMemberButAddingAnother_isAllowed() throws Exception {
        final UnifiedLoadbalancerMemberDTO member = resolvedMember(2002L, "app-server-1", "10.0.0.1", 443);
        stubPoolWithMembers(member);
        when(serverService.canUserEditServer(SERVER_ID)).thenReturn(true);

        mockMvc.perform(post("/job/create/LOADBALANCER_F5_CHANGE_POOL_MEMBERS").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"lb_virtual_server_id":123,"pool_name":"pool1",
                                 "removed":[{"ip":"10.0.0.1","port":443}],
                                 "added":[{"server_id":1001,"port":443}]}"""))
                .andExpect(status().isOk());

        verify(jobService).loadbalancerF5ChangePoolMembers(eq(123L), eq("pool1"), anyList(), anyList(),
                eq("LOADBALANCER_F5_CHANGE_POOL_MEMBERS"));
    }

    @Test
    void loadbalancerF5Delete_userCannotEditLoadbalancer_isBlocked() throws Exception {
        when(loadbalancerService.canUserEditLoadbalancer(anyLong())).thenReturn(false);

        mockMvc.perform(post("/job/create/LOADBALANCER_F5_DELETE").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"lb_virtual_server_id\":123}"))
                .andExpect(status().isForbidden());

        verifyNoInteractions(jobService);
    }

    @Test
    void openshiftNamespaceDelete_userCannotEditNamespace_isForbidden() throws Exception {
        when(kubernetesNamespaceService.canUserEditNamespace(anyLong())).thenReturn(false);

        mockMvc.perform(post("/job/create/OPENSHIFT_NAMESPACE_DELETE").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"kubernetes_namespace_id\":123}"))
                .andExpect(status().isForbidden());

        verifyNoInteractions(jobService);
    }

    @Test
    void loadbalancerF5Delete_wafEnabled_isBlocked() throws Exception {
        when(loadbalancerService.canUserEditLoadbalancer(anyLong())).thenReturn(true);
        when(loadbalancerService.getLoadbalancerById(anyLong())).thenReturn(
                UnifiedLoadbalancer.builder().wafEnabled(true).build());

        mockMvc.perform(post("/job/create/LOADBALANCER_F5_DELETE").param("serverId", "-1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"lb_virtual_server_id\":123}"))
                .andExpect(status().isForbidden());

        verifyNoInteractions(jobService);
    }

    @Test
    void loadbalancerF5_create_appserviceOwnershipIsVisibilityBased_byDesign() throws Exception {
        Appservice appservice = new Appservice();
        appservice.setId(APPSERVICE_ID);
        when(appserviceService.getAppservice(APPSERVICE_ID)).thenReturn(appservice);
        when(serverService.findServersByIpAddress("10.165.27.42")).thenReturn(List.of(server()));
        when(serverService.canUserEditServer(SERVER_ID)).thenReturn(true);

        mockMvc.perform(post("/job/create/LOADBALANCER_F5").param("serverId", String.valueOf(SERVER_ID))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"appservice":{"id":2002},"dns":"lb-test.srv.muenchen.de",
                                 "listener":[{"port":443,"listener_type":"tcp","serverside_tls":true}],
                                 "server_pools":[{"loadbalancing_mode":"round-robin",
                                   "monitors":[{"type":"https","path":"/health","method":"GET"}],
                                   "member":[{"ip":"10.165.27.42","name":"member1","ports":[443]}]}]}"""))
                .andExpect(status().isOk());

        verify(jobService).loadbalancerF5(any(), eq("LOADBALANCER_F5"));
        verify(appserviceService, never()).canUserEditAppservice(APPSERVICE_ID);
        verify(jobRepository).existsActiveDnsCreation(JobController.LOADBALANCER_F5, "lb-test.srv.muenchen.de");
    }

    @Test
    void loadbalancerF5_activeDnsName_isRejectedBeforeQueueing() throws Exception {
        Appservice appservice = new Appservice();
        appservice.setId(APPSERVICE_ID);
        when(appserviceService.getAppservice(APPSERVICE_ID)).thenReturn(appservice);
        when(serverService.findServersByIpAddress("10.165.27.42")).thenReturn(List.of(server()));
        when(serverService.canUserEditServer(SERVER_ID)).thenReturn(true);
        when(jobRepository.existsActiveDnsCreation(JobController.LOADBALANCER_F5, "lb-test.srv.muenchen.de"))
                .thenReturn(true);

        mockMvc.perform(post("/job/create/LOADBALANCER_F5").param("serverId", String.valueOf(SERVER_ID))
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("""
                                {"appservice":{"id":2002},"dns":"lb-test.srv.muenchen.de",
                                 "listener":[{"port":443,"listener_type":"tcp","serverside_tls":true}],
                                 "server_pools":[{"loadbalancing_mode":"round-robin",
                                   "monitors":[{"type":"https","path":"/health","method":"GET"}],
                                   "member":[{"ip":"10.165.27.42","name":"member1","ports":[443]}]}]}"""))
                .andExpect(status().isBadRequest());

        verify(jobService, never()).loadbalancerF5(any(), eq(JobController.LOADBALANCER_F5));
    }

    private static Server server() {
        final Server server = new Server();
        server.setId(JobControllerWebTest.SERVER_ID);
        return server;
    }

    private static Server serverWithEnvironment(final EnvironmentType environmentType) {
        final Appservice appservice = new Appservice();
        appservice.setEnvironment(environmentType);
        final Server server = new Server();
        server.setAppservices(Set.of(appservice));
        return server;
    }
}
