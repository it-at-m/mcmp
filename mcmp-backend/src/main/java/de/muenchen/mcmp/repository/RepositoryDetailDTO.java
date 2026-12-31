package de.muenchen.mcmp.repository;

import lombok.Builder;

import java.time.Instant;
import java.util.List;

@Builder
public record RepositoryDetailDTO(
        Long id,
        String name,
        String snowName,
        String snowSysId,
        String snowSysClass,
        Instant snowLastDiscovered,
        String repositoryUrl,
        RepositoryLockStatus lockStatus,
        boolean isFavorite,
        List<RepositoryAppserviceRefDTO> appservices,
        boolean canEdit
) {}
