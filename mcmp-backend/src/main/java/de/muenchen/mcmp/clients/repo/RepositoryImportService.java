package de.muenchen.mcmp.clients.repo;

import de.muenchen.mcmp.repository.Repository;
import de.muenchen.mcmp.repository.RepositoryLockStatus;
import de.muenchen.mcmp.repository.RepositoryRepository;
import de.muenchen.mcmp.types.RepositorySource;
import de.muenchen.mcmp.utils.LogUtils;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.util.Locale;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.function.Function;
import java.util.stream.Collectors;

@Slf4j
@Service
@RequiredArgsConstructor
public class RepositoryImportService {

    private final RepositoryRepository repositoryRepository;

    @Transactional
    public void importData(final RepositoryDTO dto) {
        if (dto == null || dto.repositories() == null) {
            log.warn("Import DTO or repositories list is null, skipping.");
            return;
        }

        final String repositoryName = dto.repositoryName() != null ? dto.repositoryName().trim() : null;
        if (repositoryName == null || repositoryName.isBlank()) {
            log.warn("Repository source name (repositoryName) is missing; cannot safely process the import. Skipping.");
            return;
        }

        final long startTime = System.currentTimeMillis();
        log.info("Starting native repository synchronization for source '{}' with {} entries.",
                LogUtils.sanitize(repositoryName), dto.repositories().size());

        final Map<String, Repository> reposByKey = repositoryRepository.findAll().stream()
                .collect(Collectors.toMap(RepositoryImportService::keyFor, Function.identity()));

        final Set<String> importedNames = dto.repositories().stream()
                .map(RepositoryDTO.RepositoryEntryDTO::name)
                .filter(Objects::nonNull)
                .map(String::trim)
                .collect(Collectors.toSet());

        log.info("Extracted {} valid names from import DTO.", importedNames.size());

        int updatedCount = 0;
        int createdCount = 0;

        for (final RepositoryDTO.RepositoryEntryDTO entry : dto.repositories()) {
            final String name = entry.name() != null ? entry.name().trim() : null;
            if (name == null || name.isBlank()) continue;

            // Only the row owned by this import source may be reused; a same-named repository
            // of another source is a separate row and must never be touched.
            final Repository existing = reposByKey.get(keyFor(name, repositoryName));
            final RepositoryLockStatus lockStatus = toLockStatus(name, entry.status(), existing);

            if (existing == null) {
                // The Foreman import may have created the repository row before this EAI import
                // delivered it. Take over that row instead of inserting a duplicate; the row
                // keeps its id and therefore its server assignments. Imports without a status
                // preserve the current lock status of the promoted row.
                final int promoted = (entry.status() == null || entry.status().isBlank())
                        ? repositoryRepository.promoteOrphanedRepositoryKeepingLockStatus(
                        name, entry.url(), repositoryName)
                        : repositoryRepository.promoteOrphanedRepository(
                        name, entry.url(), lockStatus.name(), repositoryName);
                if (promoted > 0) {
                    updatedCount++;
                    continue;
                }

                repositoryRepository.upsertRepository(name, entry.url(), lockStatus.name(), repositoryName);
                createdCount++;
            } else if (existing.getLockStatus() != lockStatus
                    || !Objects.equals(existing.getRepositoryUrl(), entry.url())) {
                repositoryRepository.upsertRepository(name, entry.url(), lockStatus.name(), repositoryName);
                updatedCount++;
            }
        }

        int lockedCount = 0;
        int deletedCount = 0;
        for (Repository repo : reposByKey.values()) {
            String repoName = repo.getName() != null ? repo.getName().trim() : "";
            if (importedNames.contains(repoName)) {
                continue;
            }

            final boolean ownedByThisImport = repo.getSource() == RepositorySource.EAI
                    && Objects.equals(repo.getRepositoryName(), repositoryName);

            // Repositories of this import that are no longer delivered are removed completely.
            if (ownedByThisImport) {
                deleteRepository(repo, repositoryName);
                deletedCount++;
                continue;
            }

            // Repositories delivered by another EAI source must not be modified by this import.
            if (repo.getSource() == RepositorySource.EAI) {
                continue;
            }

            // Repositories of other origins (e.g. FOREMAN) are managed by their own import and are only locked.
            if (!repo.isLocked() || repo.getRepositoryUrl() != null) {
                repositoryRepository.lockRepository(repo.getId());
                lockedCount++;
            }
        }

        log.info("Native import finished in {}ms. Created: {}, Updated: {}, Locked: {}, Deleted: {}",
                System.currentTimeMillis() - startTime, createdCount, updatedCount, lockedCount, deletedCount);
    }

    /**
     * Builds a unique key that scopes a repository to its concrete source. EAI repositories
     * are keyed by (name, repositoryName), repositories without a source (FOREMAN, UNKNOWN)
     * by (name, null). This keeps same-named repositories of different sources apart.
     */
    private static String keyFor(final Repository repository) {
        return keyFor(repository.getName(), repository.getRepositoryName());
    }

    private static String keyFor(final String name, final String repositoryName) {
        final String normalizedName = name == null ? "" : name.trim();
        final String normalizedSource = repositoryName == null ? "" : repositoryName;
        return normalizedName + '\u0000' + normalizedSource;
    }

    /**
     * Deletes a repository that is owned by a concrete EAI repository source. The delete query
     * additionally guards on {@code source = 'EAI'} and {@code repository_name}, so one EAI
     * source can never delete repositories of another source. Assignments, AppService
     * associations and favorites are removed by the {@code ON DELETE CASCADE} foreign keys.
     */
    private void deleteRepository(final Repository repository, final String repositoryName) {
        repositoryRepository.deleteRepositoryByIdAndSourceAndRepositoryName(repository.getId(), repositoryName);
        log.debug("Deleted repository {} (source={}, repositoryName={}) that is no longer part of the import",
                LogUtils.sanitize(repository.getName()), repository.getSource(), LogUtils.sanitize(repositoryName));
    }

    /**
     * Only mcmp-eai-repo sends a status (repositories not listed in .repostatus/locked.json are OPEN).
     * Imports without status (e.g. from mcmp-eai-snow-repo-discovery) keep the current status of the repository,
     * new repositories without status are OPEN, like repositories that aren't listed in the status file.
     * Unknown values are treated as LOCKED, the most restrictive state.
     */
    static RepositoryLockStatus toLockStatus(final String name, final String status, final Repository existing) {
        if (status == null || status.isBlank()) {
            return existing != null ? existing.getLockStatus() : RepositoryLockStatus.OPEN;
        }
        try {
            return RepositoryLockStatus.valueOf(status.trim().toUpperCase(Locale.ROOT));
        } catch (IllegalArgumentException e) {
            log.warn("Unknown lock status '{}' for repository {}, treating it as LOCKED.", LogUtils.sanitize(status), LogUtils.sanitize(name));
            return RepositoryLockStatus.LOCKED;
        }
    }
}
