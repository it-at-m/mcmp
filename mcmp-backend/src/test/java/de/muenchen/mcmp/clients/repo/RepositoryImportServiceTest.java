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
    void importData_createsSeparateEaiRepositoryForSameNamedForemanRepository() {
        final RepositoryRepository repositoryRepository = mock(RepositoryRepository.class);
        final RepositoryImportService service = new RepositoryImportService(repositoryRepository);

        // A same-named repository that belongs to another source (FOREMAN) is no longer
        // re-classified; instead a separate EAI row is created for this import source.
        final Repository foremanRepo = repository("foreman-repo", "https://repo/foreman-repo/", RepositoryLockStatus.OPEN);
        foremanRepo.setId(1L);
        foremanRepo.setSource(RepositorySource.FOREMAN);
        when(repositoryRepository.findAll()).thenReturn(List.of(foremanRepo));

        service.importData(RepositoryDTO.builder().repositories(List.of(
                new RepositoryDTO.RepositoryEntryDTO("foreman-repo", "https://repo/foreman-repo/", "OPEN")
        )).repositoryName(REPOSITORY_NAME).build());

        verify(repositoryRepository).upsertRepository("foreman-repo", "https://repo/foreman-repo/", "OPEN", REPOSITORY_NAME);
        verify(repositoryRepository, never()).deleteRepositoryByIdAndSourceAndRepositoryName(anyLong(), anyString());
        verify(repositoryRepository, never()).lockRepository(1L);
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