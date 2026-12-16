package de.muenchen.mcmp.job;

import tools.jackson.core.JacksonException;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;
import de.muenchen.mcmp.action.Action;
import de.muenchen.mcmp.action.ActionRepository;
import de.muenchen.mcmp.appservice.Appservice;
import de.muenchen.mcmp.appservice.AppserviceRepository;
import de.muenchen.mcmp.awxConfig.AwxConfig;
import de.muenchen.mcmp.exception.BusinessValidationException;
import de.muenchen.mcmp.kubernetes.KubernetesCluster;
import de.muenchen.mcmp.kubernetes.KubernetesClusterRepository;
import de.muenchen.mcmp.loadbalancer.LbPool;
import de.muenchen.mcmp.loadbalancer.LbVirtualServer;
import de.muenchen.mcmp.loadbalancer.LbVirtualServerPoolRef;
import de.muenchen.mcmp.loadbalancer.LbVirtualServerRepository;
import de.muenchen.mcmp.ontap.OntapVolume;
import de.muenchen.mcmp.ontap.OntapVolumeRepository;
import de.muenchen.mcmp.repository.Repository;
import de.muenchen.mcmp.server.Server;
import de.muenchen.mcmp.storage.UnifiedStorageItemDto;
import de.muenchen.mcmp.testenvironment.TestEnvProperties;
import de.muenchen.mcmp.types.EmailStatus;
import de.muenchen.mcmp.types.EnvironmentType;
import de.muenchen.mcmp.user.User;
import de.muenchen.mcmp.user.UserRepository;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.springframework.security.access.AccessDeniedException;
import org.springframework.security.authentication.TestingAuthenticationToken;
import org.springframework.security.core.context.SecurityContextHolder;

import java.time.Instant;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.HashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;

import static org.junit.jupiter.api.Assertions.*;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

public class JobServiceTest {

    @Test
    public void testGetAppserviceJobPage() {
        JobRepository jobRepository = mock(JobRepository.class);
        JobService jobService = new JobService(
                jobRepository, null, null, null, null, null, null, null, null, null, null, null, null, null, null, null
        );
        when(jobRepository.countJobsBeforeAppserviceJob(12L, 34L)).thenReturn(21L);

        assertEquals(3, jobService.getAppserviceJobPage(12L, 34L, 10));
    }

    @Test
    public void testMergeJsonStrings() throws JacksonException {
        ObjectMapper objectMapper = new ObjectMapper();
        JobService jobService = new JobService(
                null, null, null, null, null, null, null, null, null, null, null, null, null, null, null, null
        );

        // Erstes JSON-Objekt (awxExtraVars)
        Map<String, Object> dbAwxExtraVars = new HashMap<>();
        dbAwxExtraVars.put("foo", "bar");
        dbAwxExtraVars.put("number", 42);
        dbAwxExtraVars.put("items", Arrays.asList("a", "b", "c"));
        dbAwxExtraVars.put("itemSingular", Collections.singletonList("d"));
        String dbAwxExtraVarsString = jobService.serializeParams(dbAwxExtraVars);

        // Zweites JSON-Objekt (inputExtraVars)
        Map<String, Object> serviceGeneratedAwxExtraVars = new HashMap<>();
        serviceGeneratedAwxExtraVars.put("baz", "qux");
        serviceGeneratedAwxExtraVars.put("number", 99); // Überschreibt das Feld "number"
        serviceGeneratedAwxExtraVars.put("extraItems", Arrays.asList(1, 2, 3));
        String serviceGeneratedAwxExtraVarsString = jobService.serializeParams(serviceGeneratedAwxExtraVars);

        // Merge aufrufen
        String merged = jobService.mergeJsonStrings(dbAwxExtraVarsString, serviceGeneratedAwxExtraVarsString);

        // Erwartetes Ergebnis
        Map<String, Object> expected = new HashMap<>();
        expected.put("foo", "bar");
        expected.put("number", 99); // Wert aus inputExtraVars überschreibt awxExtraVars
        expected.put("baz", "qux");
        expected.put("items", Arrays.asList("a", "b", "c"));
        expected.put("extraItems", Arrays.asList(1, 2, 3));
        expected.put("itemSingular", Collections.singletonList("d"));

        String expectedJson = jobService.serializeParams(expected);

        // Vergleiche die JSON-Bäume
        assertEquals(objectMapper.readTree(expectedJson), objectMapper.readTree(merged));
    }

    @Test
    public void testChechmkDowntimeEndtimeDateConversion() {
        JobService jobService = new JobService(
                null, null, null, null, null, null, null, null, null, null, null, null, null, null, null, null
        );

        // Testfall 1: Gültiges Datum
        String input1 = "15.09.2025 14:30:00";
        String expected1 = "15.09.2025 16:35:00";
        String result1 = jobService.getEndDateFromStartDateAndDurationInMinutes(input1, 125);
        assertEquals(expected1, result1);

        // Testfall 2: Jahrwechsel
        String input2 = "31.12.2024 23:59:00";
        String expected2 = "01.01.2025 00:59:00";
        String result2 = jobService.getEndDateFromStartDateAndDurationInMinutes(input2, 60);
        assertEquals(expected2, result2);

        // Testfall 3: Ungültiges Datum
        String input3 = "invalid-date";
        int duration3 = 30;
        assertThrows(RuntimeException.class, () -> jobService.getEndDateFromStartDateAndDurationInMinutes(input3, duration3));

        // Testfall 4: Negative Dauer
        String input4 = "15.09.2025 14:30:00";
        int duration4 = -30;
        assertNull(jobService.getEndDateFromStartDateAndDurationInMinutes(input4, duration4));

        // Testfall 5: Null-Eingabe
        assertNull(jobService.getEndDateFromStartDateAndDurationInMinutes(null, 1));
    }

    @AfterEach
    public void clearSecurityContext() {
        SecurityContextHolder.clearContext();
    }

    /**
     * Regression test: loadbalancerF5 used to forward the entire raw client-supplied
     * awxExtraVars map (minus "appservice") verbatim into the AWX job's extra vars,
     * so any unvalidated extra key the client sent reached the AWX playbook unfiltered.
     * The params map is now built from an explicit allow-list of known/validated fields.
     */
    @Test
    public void testLoadbalancerF5_stripsUnvalidatedFields() {
        JobRepository jobRepository = mock(JobRepository.class);
        ActionRepository actionRepository = mock(ActionRepository.class);
        UserRepository userRepository = mock(UserRepository.class);
        AppserviceRepository appserviceRepository = mock(AppserviceRepository.class);
        ActionToJobMapper actionToJobMapper = mock(ActionToJobMapper.class);

        JobService jobService = new JobService(
                jobRepository, actionRepository, userRepository, null, appserviceRepository,
                null, null, null, null, null, null, null, actionToJobMapper, null, null, null
        );

        Appservice appservice = new Appservice();
        appservice.setId(2002L);
        appservice.setName("AWX-TEST");
        appservice.setNumber("SNSVC0001");
        appservice.setUsedFor("Test");
        appservice.setCswEnforced(false);
        when(appserviceRepository.findById(2002L)).thenReturn(Optional.of(appservice));

        Action action = new Action();
        action.setIdentifier("LOADBALANCER_F5");
        action.setEnabled(true);
        AwxConfig awxConfig = new AwxConfig();
        awxConfig.setEnabled(true);
        action.setAwxConfig(awxConfig);
        when(actionRepository.findByIdentifier("LOADBALANCER_F5")).thenReturn(action);

        User user = new User();
        user.setUsername("tester");
        when(userRepository.findByUsername("tester")).thenReturn(user);

        SecurityContextHolder.getContext().setAuthentication(
                new TestingAuthenticationToken("tester", null, Collections.emptyList()));

        Map<String, Object> appserviceMap = new HashMap<>();
        appserviceMap.put("id", 2002L);

        Map<String, Object> listener = new HashMap<>();
        listener.put("port", 443);

        Map<String, Object> member = new HashMap<>();
        member.put("ip", "10.0.0.1");
        member.put("port", 443);

        Map<String, Object> serverPool = new HashMap<>();
        serverPool.put("member", new ArrayList<>(List.of(member)));

        Map<String, Object> awxExtraVars = new HashMap<>();
        awxExtraVars.put("appservice", appserviceMap);
        awxExtraVars.put("dns", "lb.srv.muenchen.de");
        awxExtraVars.put("listener", new ArrayList<>(List.of(listener)));
        awxExtraVars.put("server_pools", new ArrayList<>(List.of(serverPool)));
        awxExtraVars.put("malicious_override", "should_be_stripped");

        jobService.loadbalancerF5(awxExtraVars, "LOADBALANCER_F5");

        ArgumentCaptor<Job> jobCaptor = ArgumentCaptor.forClass(Job.class);
        verify(jobRepository).save(jobCaptor.capture());
        String persistedExtraVars = jobCaptor.getValue().getAwxExtraVars();

        assertFalse(persistedExtraVars.contains("malicious_override"),
                "unvalidated extra field must not reach the persisted AWX extra vars");
        assertTrue(persistedExtraVars.contains("\"dns\""));
        assertTrue(persistedExtraVars.contains("\"listener\""));
        assertTrue(persistedExtraVars.contains("\"server_pools\""));
        assertTrue(persistedExtraVars.contains("\"requester_username\""));
        assertFalse(persistedExtraVars.contains("\"appservice\" :"), "raw appservice object must not leak into extra vars");
    }

    /**
     * Regression test for the 7-arg {@code createJob(..., scheduleTime, awxJobTags,
     * awxSkipTags)} overload used to silently drop {@code scheduleTime} when delegating to the
     * 8-arg overload (passed a hardcoded {@code null} instead of forwarding it), so scheduled
     * actions that go through this overload (e.g. Linux/Windows server deletion) ran immediately
     * instead of at the planned time. Exercises the exact overload that broke, and asserts the
     * schedule actually reaches the persisted {@link Job}.
     */
    @Test
    public void testCreateJob_scheduleTimeOverload_isForwardedToPersistedJob() {
        JobRepository jobRepository = mock(JobRepository.class);
        ActionRepository actionRepository = mock(ActionRepository.class);
        UserRepository userRepository = mock(UserRepository.class);
        ActionToJobMapper actionToJobMapper = mock(ActionToJobMapper.class);

        JobService jobService = new JobService(
                jobRepository, actionRepository, userRepository, null, null,
                null, null, null, null, null, null, null, actionToJobMapper, null, null, null
        );

        Server server = new Server();
        server.setId(1001L);
        server.setFqdn("test.srv.muenchen.de");

        Action action = new Action();
        action.setIdentifier("LINUX_DELETE_SERVER");
        action.setEnabled(true);
        action.setChangeRequired(false);
        AwxConfig awxConfig = new AwxConfig();
        awxConfig.setEnabled(true);
        action.setAwxConfig(awxConfig);
        when(actionRepository.findByIdentifier("LINUX_DELETE_SERVER")).thenReturn(action);

        User user = new User();
        user.setUsername("tester");
        when(userRepository.findByUsername("tester")).thenReturn(user);

        SecurityContextHolder.getContext().setAuthentication(
                new TestingAuthenticationToken("tester", null, Collections.emptyList()));

        Instant scheduleTime = Instant.parse("2026-09-01T10:00:00Z");

        jobService.createJob("LINUX_DELETE_SERVER", server, new HashMap<>(), new HashMap<>(), scheduleTime, null, null);

        ArgumentCaptor<Job> jobCaptor = ArgumentCaptor.forClass(Job.class);
        verify(jobRepository).save(jobCaptor.capture());
        Job savedJob = jobCaptor.getValue();

        assertEquals(scheduleTime, savedJob.getChangeStartDate(),
                "scheduled execution time must be forwarded to the persisted job");
        assertEquals(scheduleTime.plusSeconds(1), savedJob.getChangeEndDate());
    }

    @Test
    public void testLoadbalancerF5Delete_linksLbVirtualServerToPersistedJob() {
        JobRepository jobRepository = mock(JobRepository.class);
        ActionRepository actionRepository = mock(ActionRepository.class);
        UserRepository userRepository = mock(UserRepository.class);
        LbVirtualServerRepository lbVirtualServerRepository = mock(LbVirtualServerRepository.class);
        ActionToJobMapper actionToJobMapper = mock(ActionToJobMapper.class);

        JobService jobService = new JobService(
                jobRepository, actionRepository, userRepository, null, null,
                null, lbVirtualServerRepository, null, null, null, null, null, actionToJobMapper, null, null, null
        );

        when(jobRepository.save(any(Job.class))).thenAnswer(invocation -> invocation.getArgument(0));

        Appservice appservice = new Appservice();
        appservice.setId(3003L);
        appservice.setName("LB-TEST");
        appservice.setNumber("SNSVC0002");
        appservice.setUsedFor("Test");
        appservice.setCswEnforced(false);

        LbVirtualServer lvs = new LbVirtualServer();
        lvs.setId(5005L);
        lvs.setName("vs-test.muenchen.de");
        lvs.getAppservices().add(appservice);
        when(lbVirtualServerRepository.findById(5005L)).thenReturn(Optional.of(lvs));

        Action action = new Action();
        action.setIdentifier("LOADBALANCER_F5_DELETE");
        action.setEnabled(true);
        AwxConfig awxConfig = new AwxConfig();
        awxConfig.setEnabled(true);
        action.setAwxConfig(awxConfig);
        when(actionRepository.findByIdentifier("LOADBALANCER_F5_DELETE")).thenReturn(action);

        User user = new User();
        user.setUsername("tester");
        when(userRepository.findByUsername("tester")).thenReturn(user);

        SecurityContextHolder.getContext().setAuthentication(
                new TestingAuthenticationToken("tester", null, Collections.emptyList()));

        jobService.loadbalancerF5Delete(5005L, "LOADBALANCER_F5_DELETE");

        ArgumentCaptor<Job> jobCaptor = ArgumentCaptor.forClass(Job.class);
        verify(jobRepository, times(1)).save(jobCaptor.capture());
        Job savedJob = jobCaptor.getValue();

        assertSame(lvs, savedJob.getLbVirtualServer(),
                "the persisted job must be linked to the deleted loadbalancer for History lookups");
        assertSame(appservice, savedJob.getAppService());
    }

    @Test
    public void testOpenshiftNamespaceOrder_linksClusterOfAppserviceEnvironmentToPersistedJob() {
        JobRepository jobRepository = mock(JobRepository.class);
        ActionRepository actionRepository = mock(ActionRepository.class);
        UserRepository userRepository = mock(UserRepository.class);
        AppserviceRepository appserviceRepository = mock(AppserviceRepository.class);
        KubernetesClusterRepository kubernetesClusterRepository = mock(KubernetesClusterRepository.class);
        ActionToJobMapper actionToJobMapper = mock(ActionToJobMapper.class);

        JobService jobService = new JobService(
                jobRepository, actionRepository, userRepository, null, appserviceRepository,
                null, null, null, null, null, null, null, actionToJobMapper, null,
                kubernetesClusterRepository, null
        );

        when(jobRepository.save(any(Job.class))).thenAnswer(invocation -> invocation.getArgument(0));

        Appservice appservice = new Appservice();
        appservice.setId(3005L);
        appservice.setName("CAP-TEST");
        appservice.setNumber("SNSVC0005");
        appservice.setEnvironment(EnvironmentType.C);
        when(appserviceRepository.findById(3005L)).thenReturn(Optional.of(appservice));

        KubernetesCluster testCluster = new KubernetesCluster();
        testCluster.setId(4007L);
        testCluster.setEnvironment(EnvironmentType.K);
        KubernetesCluster prodCluster = new KubernetesCluster();
        prodCluster.setEnvironment(EnvironmentType.P);
        when(kubernetesClusterRepository.findAll()).thenReturn(List.of(prodCluster, testCluster));

        Action action = new Action();
        action.setIdentifier("OPENSHIFT_NAMESPACE_ORDER");
        action.setEnabled(true);
        AwxConfig awxConfig = new AwxConfig();
        awxConfig.setEnabled(true);
        action.setAwxConfig(awxConfig);
        when(actionRepository.findByIdentifier("OPENSHIFT_NAMESPACE_ORDER")).thenReturn(action);

        User user = new User();
        user.setUsername("tester");
        when(userRepository.findByUsername("tester")).thenReturn(user);

        SecurityContextHolder.getContext().setAuthentication(
                new TestingAuthenticationToken("tester", null, Collections.emptyList()));

        // complete payload as validated by JobController, AWX params must not contain null values
        Map<String, Object> awxExtraVars = new HashMap<>();
        awxExtraVars.put("appserviceId", 3005L);
        awxExtraVars.put("namespaceName", "cap-test-ns");
        awxExtraVars.put("description", "");
        awxExtraVars.put("nodeSelector", "worker");
        awxExtraVars.put("ingress", "web2tier");
        awxExtraVars.put("memoryLimit", "4Gi");
        awxExtraVars.put("podLimit", 10);
        awxExtraVars.put("pvLimit", 1);
        awxExtraVars.put("logging", "no");
        awxExtraVars.put("quayOrga", "");
        jobService.openshiftNamespaceOrder(awxExtraVars, "OPENSHIFT_NAMESPACE_ORDER", appservice, testCluster);

        ArgumentCaptor<Job> jobCaptor = ArgumentCaptor.forClass(Job.class);
        verify(jobRepository, times(1)).save(jobCaptor.capture());

        assertSame(testCluster, jobCaptor.getValue().getKubernetesCluster(),
                "namespaces of C appservices are ordered on the test cluster (environment K)");
    }

    @Test
    public void testOpenshiftNamespaceOrder_noClusterForAppserviceEnvironment_throwsAndCreatesNoJob() {
        JobRepository jobRepository = mock(JobRepository.class);
        AppserviceRepository appserviceRepository = mock(AppserviceRepository.class);
        KubernetesClusterRepository kubernetesClusterRepository = mock(KubernetesClusterRepository.class);

        JobService jobService = new JobService(
                jobRepository, null, null, null, appserviceRepository,
                null, null, null, null, null, null, null, null, null, kubernetesClusterRepository, null
        );

        Appservice appservice = new Appservice();
        appservice.setId(3006L);
        appservice.setNumber("SNSVC0006");
        appservice.setEnvironment(EnvironmentType.P);
        when(appserviceRepository.findById(3006L)).thenReturn(Optional.of(appservice));

        KubernetesCluster testCluster = new KubernetesCluster();
        testCluster.setEnvironment(EnvironmentType.K);
        when(kubernetesClusterRepository.findAll()).thenReturn(List.of(testCluster));

        Map<String, Object> awxExtraVars = new HashMap<>();
        awxExtraVars.put("appserviceId", 3006L);
        awxExtraVars.put("namespaceName", "cap-prod-ns");

        assertThrows(BusinessValidationException.class,
                () -> jobService.findOpenshiftClusterForAppservice(appservice));
        verify(jobRepository, never()).save(any(Job.class));
    }

    @Test
    public void testLoadbalancerF5ChangePoolMembers_linksLbVirtualServerToPersistedJob() {
        JobRepository jobRepository = mock(JobRepository.class);
        ActionRepository actionRepository = mock(ActionRepository.class);
        UserRepository userRepository = mock(UserRepository.class);
        LbVirtualServerRepository lbVirtualServerRepository = mock(LbVirtualServerRepository.class);
        ActionToJobMapper actionToJobMapper = mock(ActionToJobMapper.class);

        JobService jobService = new JobService(
                jobRepository, actionRepository, userRepository, null, null,
                null, lbVirtualServerRepository, null, null, null, null, null, actionToJobMapper, null, null, null
        );

        when(jobRepository.save(any(Job.class))).thenAnswer(invocation -> invocation.getArgument(0));

        Appservice appservice = new Appservice();
        appservice.setId(3004L);
        appservice.setName("LB-TEST-2");
        appservice.setNumber("SNSVC0003");
        appservice.setUsedFor("Test");
        appservice.setCswEnforced(false);

        LbPool pool = new LbPool();
        pool.setId(6006L);
        pool.setName("pool-1");
        pool.setMembers(new ArrayList<>());

        LbVirtualServerPoolRef poolRef = new LbVirtualServerPoolRef();
        poolRef.setPool(pool);

        LbVirtualServer lvs = new LbVirtualServer();
        lvs.setId(5006L);
        lvs.setName("vs-test-2.muenchen.de");
        lvs.getAppservices().add(appservice);
        lvs.setPoolRefs(new ArrayList<>(List.of(poolRef)));
        when(lbVirtualServerRepository.findById(5006L)).thenReturn(Optional.of(lvs));

        Action action = new Action();
        action.setIdentifier("LOADBALANCER_F5_CHANGE_POOL_MEMBERS");
        action.setEnabled(true);
        AwxConfig awxConfig = new AwxConfig();
        awxConfig.setEnabled(true);
        action.setAwxConfig(awxConfig);
        when(actionRepository.findByIdentifier("LOADBALANCER_F5_CHANGE_POOL_MEMBERS")).thenReturn(action);

        User user = new User();
        user.setUsername("tester");
        when(userRepository.findByUsername("tester")).thenReturn(user);

        SecurityContextHolder.getContext().setAuthentication(
                new TestingAuthenticationToken("tester", null, Collections.emptyList()));

        jobService.loadbalancerF5ChangePoolMembers(5006L, "pool-1", List.of(), List.of(),
                "LOADBALANCER_F5_CHANGE_POOL_MEMBERS");

        ArgumentCaptor<Job> jobCaptor = ArgumentCaptor.forClass(Job.class);
        verify(jobRepository, times(1)).save(jobCaptor.capture());

        assertSame(lvs, jobCaptor.getValue().getLbVirtualServer());
    }

    @Test
    public void testStorageModifyNfs_linksOntapVolumeToPersistedJob() {
        JobRepository jobRepository = mock(JobRepository.class);
        ActionRepository actionRepository = mock(ActionRepository.class);
        UserRepository userRepository = mock(UserRepository.class);
        OntapVolumeRepository ontapVolumeRepository = mock(OntapVolumeRepository.class);
        ActionToJobMapper actionToJobMapper = mock(ActionToJobMapper.class);

        JobService jobService = new JobService(
                jobRepository, actionRepository, userRepository, null, null,
                null, null, ontapVolumeRepository, null, null, null, null, actionToJobMapper, null, null, null
        );

        when(jobRepository.save(any(Job.class))).thenAnswer(invocation -> invocation.getArgument(0));

        UUID volumeUuid = UUID.randomUUID();
        Appservice appservice = new Appservice();
        appservice.setId(4004L);
        appservice.setName("STORAGE-TEST");

        OntapVolume volume = new OntapVolume();
        volume.setId(7007L);
        volume.setVolumeUuid(volumeUuid);
        volume.getAppservices().add(appservice);
        when(ontapVolumeRepository.findByVolumeUuid(volumeUuid)).thenReturn(Optional.of(volume));

        Action action = new Action();
        action.setIdentifier("STORAGE_MODIFY_NFS");
        action.setEnabled(true);
        action.setChangeRequired(false);
        AwxConfig awxConfig = new AwxConfig();
        awxConfig.setEnabled(true);
        action.setAwxConfig(awxConfig);
        when(actionRepository.findByIdentifier("STORAGE_MODIFY_NFS")).thenReturn(action);

        User user = new User();
        user.setUsername("tester");
        when(userRepository.findByUsername("tester")).thenReturn(user);

        SecurityContextHolder.getContext().setAuthentication(
                new TestingAuthenticationToken("tester", null, Collections.emptyList()));

        UnifiedStorageItemDto nfsItem = UnifiedStorageItemDto.builder()
                .uuid(volumeUuid.toString())
                .nfs_mount_path("/mnt/nfs/vol1")
                .build();

        jobService.storageModifyNfs(nfsItem, 100, 20);

        ArgumentCaptor<Job> jobCaptor = ArgumentCaptor.forClass(Job.class);
        verify(jobRepository, times(1)).save(jobCaptor.capture());

        assertSame(volume, jobCaptor.getValue().getOntapVolume());
        assertSame(appservice, jobCaptor.getValue().getAppService(),
                "job must be linked to the volume's single appservice, mirroring the loadbalancer/server behavior");
    }

    @Test
    public void testStorageModifyNfs_volumeWithoutExactlyOneAppservice_throws() {
        JobRepository jobRepository = mock(JobRepository.class);
        ActionRepository actionRepository = mock(ActionRepository.class);
        UserRepository userRepository = mock(UserRepository.class);
        OntapVolumeRepository ontapVolumeRepository = mock(OntapVolumeRepository.class);
        ActionToJobMapper actionToJobMapper = mock(ActionToJobMapper.class);

        JobService jobService = new JobService(
                jobRepository, actionRepository, userRepository, null, null,
                null, null, ontapVolumeRepository, null, null, null, null, actionToJobMapper, null, null, null
        );

        UUID volumeUuid = UUID.randomUUID();
        OntapVolume volume = new OntapVolume();
        volume.setId(7008L);
        volume.setVolumeUuid(volumeUuid);
        // no appservices linked
        when(ontapVolumeRepository.findByVolumeUuid(volumeUuid)).thenReturn(Optional.of(volume));

        Action action = new Action();
        action.setIdentifier("STORAGE_MODIFY_NFS");
        action.setEnabled(true);
        action.setChangeRequired(false);
        AwxConfig awxConfig = new AwxConfig();
        awxConfig.setEnabled(true);
        action.setAwxConfig(awxConfig);
        when(actionRepository.findByIdentifier("STORAGE_MODIFY_NFS")).thenReturn(action);

        User user = new User();
        user.setUsername("tester");
        when(userRepository.findByUsername("tester")).thenReturn(user);

        SecurityContextHolder.getContext().setAuthentication(
                new TestingAuthenticationToken("tester", null, Collections.emptyList()));

        UnifiedStorageItemDto nfsItem = UnifiedStorageItemDto.builder()
                .uuid(volumeUuid.toString())
                .nfs_mount_path("/mnt/nfs/vol1")
                .build();

        assertThrows(IllegalStateException.class, () -> jobService.storageModifyNfs(nfsItem, 100, 20));
        verify(jobRepository, never()).save(any(Job.class));
    }

    @Test
    public void testStorageModifyCifs_volumeNotResolvable_stillCreatesJobWithoutSecondSave() {
        JobRepository jobRepository = mock(JobRepository.class);
        ActionRepository actionRepository = mock(ActionRepository.class);
        UserRepository userRepository = mock(UserRepository.class);
        OntapVolumeRepository ontapVolumeRepository = mock(OntapVolumeRepository.class);
        ActionToJobMapper actionToJobMapper = mock(ActionToJobMapper.class);

        JobService jobService = new JobService(
                jobRepository, actionRepository, userRepository, null, null,
                null, null, ontapVolumeRepository, null, null, null, null, actionToJobMapper, null, null, null
        );

        when(jobRepository.save(any(Job.class))).thenAnswer(invocation -> invocation.getArgument(0));

        UUID volumeUuid = UUID.randomUUID();
        when(ontapVolumeRepository.findByVolumeUuid(volumeUuid)).thenReturn(Optional.empty());

        Action action = new Action();
        action.setIdentifier("STORAGE_MODIFY_CIFS");
        action.setEnabled(true);
        action.setChangeRequired(false);
        AwxConfig awxConfig = new AwxConfig();
        awxConfig.setEnabled(true);
        action.setAwxConfig(awxConfig);
        when(actionRepository.findByIdentifier("STORAGE_MODIFY_CIFS")).thenReturn(action);

        User user = new User();
        user.setUsername("tester");
        when(userRepository.findByUsername("tester")).thenReturn(user);

        SecurityContextHolder.getContext().setAuthentication(
                new TestingAuthenticationToken("tester", null, Collections.emptyList()));

        UnifiedStorageItemDto cifsItem = UnifiedStorageItemDto.builder()
                .uuid(volumeUuid.toString())
                .cifs_mount_path("\\\\srv\\share1")
                .build();

        jobService.storageModifyCifs(cifsItem, 100, 20);

        verify(jobRepository, times(1)).save(any(Job.class));
    }

    @Test
    public void testCreateJobForNewServer_nonPostgresInTestEnv_skipsEmail() {
        Job job = createNonPostgresJobForNewServer(true);

        assertTrue(job.getNonPostgres());
        assertEquals("justification", job.getNonPostgresJustification(), "the justification is still stored in the test environment");
        assertEquals(EmailStatus.SKIPPED, job.getNonPostgresEmailStatus(),
                "the scheduler only sends the non-postgres mail for NEW, so test environment orders must not be NEW");
    }

    @Test
    public void testCreateJobForNewServer_nonPostgresOutsideTestEnv_sendsEmail() {
        Job job = createNonPostgresJobForNewServer(false);

        assertTrue(job.getNonPostgres());
        assertEquals(EmailStatus.NEW, job.getNonPostgresEmailStatus());
    }

    private Job createNonPostgresJobForNewServer(final boolean testEnvEnabled) {
        JobRepository jobRepository = mock(JobRepository.class);
        ActionRepository actionRepository = mock(ActionRepository.class);
        UserRepository userRepository = mock(UserRepository.class);
        ActionToJobMapper actionToJobMapper = mock(ActionToJobMapper.class);
        TestEnvProperties testEnvProperties = new TestEnvProperties();
        testEnvProperties.setEnabled(testEnvEnabled);

        JobService jobService = new JobService(
                jobRepository, actionRepository, userRepository, null, null,
                null, null, null, null, null, null, null, actionToJobMapper, null, null, testEnvProperties
        );
        when(jobRepository.save(any(Job.class))).thenAnswer(invocation -> invocation.getArgument(0));

        Action action = new Action();
        action.setIdentifier("LINUX_RHEL10_SERVER");
        action.setEnabled(true);
        AwxConfig awxConfig = new AwxConfig();
        awxConfig.setEnabled(true);
        action.setAwxConfig(awxConfig);
        when(actionRepository.findByIdentifier("LINUX_RHEL10_SERVER")).thenReturn(action);

        User user = new User();
        user.setUsername("tester");
        when(userRepository.findByUsername("tester")).thenReturn(user);
        SecurityContextHolder.getContext().setAuthentication(
                new TestingAuthenticationToken("tester", null, Collections.emptyList()));

        Appservice appservice = new Appservice();
        appservice.setId(2002L);

        return jobService.createJobForNewServer("LINUX_RHEL10_SERVER", "da-test01.srv.muenchen.de", appservice,
                new HashMap<>(), "justification", false, null);
    }

    private JobService paketshopJobService(final JobRepository jobRepository, final String actionIdentifier,
                                           final AppserviceRepository appserviceRepository) {
        ActionRepository actionRepository = mock(ActionRepository.class);
        UserRepository userRepository = mock(UserRepository.class);
        ActionToJobMapper actionToJobMapper = mock(ActionToJobMapper.class);

        Action action = new Action();
        action.setIdentifier(actionIdentifier);
        action.setEnabled(true);
        AwxConfig awxConfig = new AwxConfig();
        awxConfig.setEnabled(true);
        action.setAwxConfig(awxConfig);
        when(actionRepository.findByIdentifier(actionIdentifier)).thenReturn(action);

        User user = new User();
        user.setUsername("tester");
        when(userRepository.findByUsername("tester")).thenReturn(user);

        SecurityContextHolder.getContext().setAuthentication(
                new TestingAuthenticationToken("tester", null, Collections.emptyList()));

        return new JobService(
                jobRepository, actionRepository, userRepository, null, appserviceRepository,
                null, null, null, null, null, null, null, actionToJobMapper, null, null, null
        );
    }

    private Repository paketshopRepository(final Appservice... appservices) {
        Repository repository = new Repository();
        repository.setId(4004L);
        repository.setName("my-repo-test");
        repository.setAppservices(new LinkedHashSet<>(Arrays.asList(appservices)));
        return repository;
    }

    @Test
    public void testPaketshopRepoCreate_buildsGroupFromAppserviceNumberAndOmitsUnsetUpstreamParams() {
        JobRepository jobRepository = mock(JobRepository.class);
        AppserviceRepository appserviceRepository = mock(AppserviceRepository.class);
        JobService jobService = paketshopJobService(jobRepository, "PAKETSHOP_REPO_CREATE", appserviceRepository);

        Appservice appservice = new Appservice();
        appservice.setId(2002L);
        appservice.setNumber("SNSVC0001");
        appservice.setEnvironment(EnvironmentType.C);
        when(appserviceRepository.findById(2002L)).thenReturn(Optional.of(appservice));

        jobService.paketshopRepoCreate("PAKETSHOP_REPO_CREATE", "my-repo-test", 2002L,
                null, null, null, null, "https://mirror.example.org/key.gpg", true);

        ArgumentCaptor<Job> jobCaptor = ArgumentCaptor.forClass(Job.class);
        verify(jobRepository).save(jobCaptor.capture());
        JsonNode vars = new ObjectMapper().readTree(jobCaptor.getValue().getAwxExtraVars());
        JsonNode repo = vars.get("control_paketshop_repos_repo");

        assertEquals("my-repo-test", repo.get("name").asString());
        assertEquals("lhm-cm-SNSVC0001-admin", repo.get("group").asString());
        assertTrue(repo.get("self_only").asBoolean());
        assertEquals("https://mirror.example.org/key.gpg", repo.get("gpgkey-location").asString());
        assertFalse(repo.has("upstream-url"), "unset optional params must not be sent to AWX");
        assertFalse(repo.has("upstream-password"), "unset optional params must not be sent to AWX");
        assertSame(appservice, jobCaptor.getValue().getAppService());
        assertNull(jobCaptor.getValue().getRepository(), "the repository does not exist yet, so the job cannot be linked to it");
    }

    @Test
    public void testPaketshopRepoAttach_createsOneJobPerServerLinkedToServerRepositoryAndAppservice() {
        JobRepository jobRepository = mock(JobRepository.class);
        JobService jobService = paketshopJobService(jobRepository, "PAKETSHOP_REPO_ATTACH_NOT_OWNED_REPO", null);

        Appservice appservice = new Appservice();
        appservice.setId(2002L);
        Repository repository = paketshopRepository(appservice);
        Server serverA = paketshopServer(1001L, "a.srv.muenchen.de");
        Server serverB = paketshopServer(1002L, "b.srv.muenchen.de");

        jobService.paketshopRepoAttach("PAKETSHOP_REPO_ATTACH_NOT_OWNED_REPO", repository, true, false,
                List.of(serverA, serverB));

        ArgumentCaptor<Job> jobCaptor = ArgumentCaptor.forClass(Job.class);
        verify(jobRepository, times(2)).save(jobCaptor.capture());
        List<Job> jobs = jobCaptor.getAllValues();

        assertSame(serverA, jobs.get(0).getServer());
        assertSame(serverB, jobs.get(1).getServer());
        for (Job job : jobs) {
            JsonNode vars = new ObjectMapper().readTree(job.getAwxExtraVars());
            JsonNode repo = vars.get("control_paketshop_repos_repo");

            assertEquals("my-repo-test", repo.get("name").asString());
            assertTrue(repo.get("enabled").asBoolean());
            assertFalse(repo.get("gpgcheck").asBoolean());
            assertEquals(1, vars.get("control_paketshop_repos_systems").size());
            assertEquals(job.getServer().getFqdn(), vars.get("control_paketshop_repos_systems").get(0).asString());
            assertEquals("PAKETSHOP_REPO_ATTACH_NOT_OWNED_REPO", job.getActionIdentifier());
            assertSame(repository, job.getRepository());
            assertSame(appservice, job.getAppService());
        }
    }

    @Test
    public void testPaketshopRepoDetach_createsOneJobPerServerLinkedToServer() {
        JobRepository jobRepository = mock(JobRepository.class);
        JobService jobService = paketshopJobService(jobRepository, "PAKETSHOP_REPO_DETACH", null);

        Appservice appservice = new Appservice();
        appservice.setId(2002L);
        Repository repository = paketshopRepository(appservice);
        Server serverA = paketshopServer(1001L, "a.srv.muenchen.de");
        Server serverB = paketshopServer(1002L, "b.srv.muenchen.de");

        jobService.paketshopRepoDetach("PAKETSHOP_REPO_DETACH", repository, List.of(serverA, serverB));

        ArgumentCaptor<Job> jobCaptor = ArgumentCaptor.forClass(Job.class);
        verify(jobRepository, times(2)).save(jobCaptor.capture());
        List<Job> jobs = jobCaptor.getAllValues();

        assertSame(serverA, jobs.get(0).getServer());
        assertSame(serverB, jobs.get(1).getServer());
        for (Job job : jobs) {
            JsonNode systems = new ObjectMapper().readTree(job.getAwxExtraVars()).get("control_paketshop_repos_systems");
            assertEquals(1, systems.size());
            assertEquals(job.getServer().getFqdn(), systems.get(0).asString());
            assertSame(repository, job.getRepository());
        }
    }

    private Server paketshopServer(final long id, final String fqdn) {
        Server server = new Server();
        server.setId(id);
        server.setFqdn(fqdn);
        return server;
    }

    @Test
    public void testPaketshopReposDelete_createsSeparateJobsForEachRepository() {
        JobRepository jobRepository = mock(JobRepository.class);
        JobService jobService = paketshopJobService(jobRepository, "PAKETSHOP_REPO_DELETE", null);
        Appservice appservice = new Appservice();
        appservice.setId(2002L);
        Repository first = paketshopRepository(appservice);
        Repository second = paketshopRepository(appservice);
        second.setId(4005L);
        second.setName("other-test");

        jobService.paketshopReposDelete("PAKETSHOP_REPO_DELETE", List.of(first, second));

        ArgumentCaptor<Job> jobCaptor = ArgumentCaptor.forClass(Job.class);
        verify(jobRepository, times(2)).save(jobCaptor.capture());
        List<Job> jobs = jobCaptor.getAllValues();
        assertSame(first, jobs.get(0).getRepository());
        assertSame(second, jobs.get(1).getRepository());
        for (Job job : jobs) {
            assertEquals("PAKETSHOP_REPO_DELETE", job.getActionIdentifier());
            JsonNode vars = new ObjectMapper().readTree(job.getAwxExtraVars());
            assertEquals(job.getRepository().getName(), vars.get("control_paketshop_repos_repo").get("name").asString());
        }
    }

    @Test
    public void testPaketshopRepoDelete_repositoryWithoutExactlyOneAppservice_throws() {
        JobRepository jobRepository = mock(JobRepository.class);
        JobService jobService = paketshopJobService(jobRepository, "PAKETSHOP_REPO_DELETE", null);

        Appservice first = new Appservice();
        first.setId(2002L);
        Appservice second = new Appservice();
        second.setId(2003L);
        Repository repository = paketshopRepository(first, second);

        assertThrows(AccessDeniedException.class,
                () -> jobService.paketshopRepoDelete("PAKETSHOP_REPO_DELETE", repository));
        verify(jobRepository, never()).save(any(Job.class));
    }
}
