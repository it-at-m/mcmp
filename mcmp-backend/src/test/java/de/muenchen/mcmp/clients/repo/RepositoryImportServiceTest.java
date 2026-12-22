package de.muenchen.mcmp.clients.repo;

import de.muenchen.mcmp.repository.Repository;
import de.muenchen.mcmp.repository.RepositoryLockStatus;
import de.muenchen.mcmp.repository.RepositoryRepository;
import de.muenchen.mcmp.types.RepositorySource;
import org.junit.jupiter.api.Test;

import java.util.List;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.mockito.ArgumentMatchers.anyLong;
import static org.mockito.ArgumentMatchers.anyString;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

class RepositoryImportServiceTest {

    private static final String REPOSITORY_NAME = "repo-eai-main";

    @Test
    void toLockStatus_mapsEaiStatus() {
        assertEquals(RepositoryLockStatus.LOCKED, RepositoryImportService.toLockStatus("r", "LOCKED", null));
        assertEquals(RepositoryLockStatus.SELF_ONLY, RepositoryImportService.toLockStatus("r", "self_only", null));
        assertEquals(RepositoryLockStatus.OPEN, RepositoryImportService.toLockStatus("r", "OPEN", null));
        // unknown values fall back to the most restrictive state
        assertEquals(RepositoryLockStatus.LOCKED, RepositoryImportService.toLockStatus("r", "bogus", null));
    }

    @Test
    void toLockStatus_withoutStatus_keepsExistingStatus() {
        // e.g. mcmp-eai-snow-repo-discovery, which doesn't read the status file
        final Repository selfOnly = repository("r", "https://repo/r/", RepositoryLockStatus.SELF_ONLY);
        assertEquals(RepositoryLockStatus.SELF_ONLY, RepositoryImportService.toLockStatus("r", null, selfOnly));
        assertEquals(RepositoryLockStatus.SELF_ONLY, RepositoryImportService.toLockStatus("r", " ", selfOnly));
        // new repositories without status are OPEN, like repositories that aren't listed in .repostatus/locked.json
        assertEquals(RepositoryLockStatus.OPEN, RepositoryImportService.toLockStatus("r", null, null));
    }

    @Test
    void importData_upsertsChangedLockStatusAndSkipsUnchangedRepositories() {
        final RepositoryRepository repositoryRepository = mock(RepositoryRepository.class);
        final RepositoryImportService service = new RepositoryImportService(repositoryRepository);

        // Repositories already managed by the EAI import - otherwise the source reclassification
        // would trigger an upsert even though url and lock status are unchanged.
        final Repository unchanged = eaiRepository("unchanged-repo", "https://repo/unchanged-repo/", RepositoryLockStatus.OPEN);
        final Repository nowSelfOnly = eaiRepository("self-repo", "https://repo/self-repo/", RepositoryLockStatus.OPEN);
        when(repositoryRepository.findAll()).thenReturn(List.of(unchanged, nowSelfOnly));

        service.importData(RepositoryDTO.builder().repositories(List.of(
                new RepositoryDTO.RepositoryEntryDTO("unchanged-repo", "https://repo/unchanged-repo/", "OPEN"),
                new RepositoryDTO.RepositoryEntryDTO("self-repo", "https://repo/self-repo/", "SELF_ONLY"),
                new RepositoryDTO.RepositoryEntryDTO("new-repo", "https://repo/new-repo/", "LOCKED")
        )).repositoryName(REPOSITORY_NAME).build());

        verify(repositoryRepository, never()).upsertRepository("unchanged-repo", "https://repo/unchanged-repo/", "OPEN", REPOSITORY_NAME);
        verify(repositoryRepository).upsertRepository("self-repo", "https://repo/self-repo/", "SELF_ONLY", REPOSITORY_NAME);
        verify(repositoryRepository).upsertRepository("new-repo", "https://repo/new-repo/", "LOCKED", REPOSITORY_NAME);
        verify(repositoryRepository, never()).lockRepository(anyLong());
        verify(repositoryRepository, never()).deleteRepositoryByIdAndSourceAndRepositoryName(anyLong(), anyString());
    }

    @Test
    void importData_deletesEaiRepositoriesMissingFromImportAndOnlyLocksOtherSources() {
        final RepositoryRepository repositoryRepository = mock(RepositoryRepository.class);
        final RepositoryImportService service = new RepositoryImportService(repositoryRepository);

        final Repository goneEai = eaiRepository("gone-eai-repo", "https://repo/gone-eai-repo/", RepositoryLockStatus.OPEN);
        goneEai.setId(7L);
        final Repository foremanRepo = repository("foreman-repo", "https://repo/foreman-repo/", RepositoryLockStatus.OPEN);
        foremanRepo.setId(8L);
        foremanRepo.setSource(RepositorySource.FOREMAN);
        when(repositoryRepository.findAll()).thenReturn(List.of(goneEai, foremanRepo));

        service.importData(RepositoryDTO.builder().repositories(List.of(
                new RepositoryDTO.RepositoryEntryDTO("still-there-repo", "https://repo/still-there-repo/", "OPEN")
        )).repositoryName(REPOSITORY_NAME).build());

        // EAI repositories are removed completely, foreign sources are only locked
        verify(repositoryRepository).deleteRepositoryByIdAndSourceAndRepositoryName(7L, REPOSITORY_NAME);
        verify(repositoryRepository, never()).deleteRepositoryByIdAndSourceAndRepositoryName(eq(8L), anyString());
        verify(repositoryRepository).lockRepository(8L);
        verify(repositoryRepository, never()).lockRepository(7L);
    }

    @Test
    void importData_promotesOrphanedForemanRepositoryInsteadOfInsertingDuplicate() {
        final RepositoryRepository repositoryRepository = mock(RepositoryRepository.class);
        final RepositoryImportService service = new RepositoryImportService(repositoryRepository);

        // The Foreman import created the row first (source FOREMAN, repository_name IS NULL).
        final Repository foremanRepo = repository("repo-test", "https://foreman/repo-test/", RepositoryLockStatus.OPEN);
        foremanRepo.setId(1L);
        foremanRepo.setSource(RepositorySource.FOREMAN);
        when(repositoryRepository.findAll()).thenReturn(List.of(foremanRepo));
        when(repositoryRepository.promoteOrphanedRepository(
                "repo-test", "https://repo/repo-test/", "LOCKED", REPOSITORY_NAME)).thenReturn(1);

        service.importData(RepositoryDTO.builder().repositories(List.of(
                new RepositoryDTO.RepositoryEntryDTO("repo-test", "https://repo/repo-test/", "LOCKED")
        )).repositoryName(REPOSITORY_NAME).build());

        // The existing row is taken over (keeping its id and server assignments); no duplicate
        // EAI row is inserted.
        verify(repositoryRepository).promoteOrphanedRepository(
                "repo-test", "https://repo/repo-test/", "LOCKED", REPOSITORY_NAME);
        verify(repositoryRepository, never()).upsertRepository(anyString(), anyString(), anyString(), anyString());
        verify(repositoryRepository, never()).lockRepository(anyLong());
        verify(repositoryRepository, never()).deleteRepositoryByIdAndSourceAndRepositoryName(anyLong(), anyString());
    }

    @Test
    void importData_promotesOrphanedForemanRepositoryAndKeepsLockStatusWithoutStatus() {
        final RepositoryRepository repositoryRepository = mock(RepositoryRepository.class);
        final RepositoryImportService service = new RepositoryImportService(repositoryRepository);

        final Repository foremanRepo = repository("repo-test", null, RepositoryLockStatus.SELF_ONLY);
        foremanRepo.setId(2L);
        foremanRepo.setSource(RepositorySource.FOREMAN);
        when(repositoryRepository.findAll()).thenReturn(List.of(foremanRepo));
        when(repositoryRepository.promoteOrphanedRepositoryKeepingLockStatus(
                "repo-test", "https://repo/repo-test/", REPOSITORY_NAME)).thenReturn(1);

        service.importData(RepositoryDTO.builder().repositories(List.of(
                // e.g. mcmp-eai-snow-repo-discovery, which does not deliver a lock status
                new RepositoryDTO.RepositoryEntryDTO("repo-test", "https://repo/repo-test/", null)
        )).repositoryName(REPOSITORY_NAME).build());

        verify(repositoryRepository).promoteOrphanedRepositoryKeepingLockStatus(
                "repo-test", "https://repo/repo-test/", REPOSITORY_NAME);
        verify(repositoryRepository, never()).promoteOrphanedRepository(
                anyString(), anyString(), anyString(), anyString());
        verify(repositoryRepository, never()).upsertRepository(anyString(), anyString(), anyString(), anyString());
    }

    @Test
    void importData_createsEaiRepositoryOnlyWhenNoRowCanBePromoted() {
        final RepositoryRepository repositoryRepository = mock(RepositoryRepository.class);
        final RepositoryImportService service = new RepositoryImportService(repositoryRepository);

        // No existing row at all: promotion is attempted, finds nothing, and the row is
        // created by the upsert fallback.
        when(repositoryRepository.findAll()).thenReturn(List.of());
        when(repositoryRepository.promoteOrphanedRepository(
                "new-repo", "https://repo/new-repo/", "OPEN", REPOSITORY_NAME)).thenReturn(0);

        service.importData(RepositoryDTO.builder().repositories(List.of(
                new RepositoryDTO.RepositoryEntryDTO("new-repo", "https://repo/new-repo/", "OPEN")
        )).repositoryName(REPOSITORY_NAME).build());

        verify(repositoryRepository).promoteOrphanedRepository(
                "new-repo", "https://repo/new-repo/", "OPEN", REPOSITORY_NAME);
        verify(repositoryRepository).upsertRepository(
                "new-repo", "https://repo/new-repo/", "OPEN", REPOSITORY_NAME);
    }

    @Test
    void importData_allowsSameNamedRepositoryOnAnotherRepositoryServer() {
        final RepositoryRepository repositoryRepository = mock(RepositoryRepository.class);
        final RepositoryImportService service = new RepositoryImportService(repositoryRepository);

        // Another repository server already delivered "repo-test". The import for this
        // repository server must not touch that row, but must create its own row. The
        // promotion is refused by the DB guard because an EAI row with that name exists.
        final Repository otherServerRepo = repository("repo-test", "https://repo1/repo-test/", RepositoryLockStatus.OPEN);
        otherServerRepo.setId(3L);
        otherServerRepo.setSource(RepositorySource.EAI);
        otherServerRepo.setRepositoryName("repo-eai-other");
        when(repositoryRepository.findAll()).thenReturn(List.of(otherServerRepo));
        when(repositoryRepository.promoteOrphanedRepository(
                "repo-test", "https://repo2/repo-test/", "OPEN", REPOSITORY_NAME)).thenReturn(0);

        service.importData(RepositoryDTO.builder().repositories(List.of(
                new RepositoryDTO.RepositoryEntryDTO("repo-test", "https://repo2/repo-test/", "OPEN")
        )).repositoryName(REPOSITORY_NAME).build());

        verify(repositoryRepository).promoteOrphanedRepository(
                "repo-test", "https://repo2/repo-test/", "OPEN", REPOSITORY_NAME);
        verify(repositoryRepository).upsertRepository(
                "repo-test", "https://repo2/repo-test/", "OPEN", REPOSITORY_NAME);
        verify(repositoryRepository, never()).lockRepository(anyLong());
        verify(repositoryRepository, never()).deleteRepositoryByIdAndSourceAndRepositoryName(anyLong(), anyString());
    }

    /**
     * Creates a repository as it would exist in the database after a previous EAI import.
     */
    private static Repository eaiRepository(final String name, final String url, final RepositoryLockStatus lockStatus) {
        final Repository repository = repository(name, url, lockStatus);
        repository.setSource(RepositorySource.EAI);
        repository.setRepositoryName(REPOSITORY_NAME);
        return repository;
    }

    private static Repository repository(final String name, final String url, final RepositoryLockStatus lockStatus) {
        final Repository repository = new Repository();
        repository.setName(name);
        repository.setRepositoryUrl(url);
        repository.setLockStatus(lockStatus);
        return repository;
    }
}