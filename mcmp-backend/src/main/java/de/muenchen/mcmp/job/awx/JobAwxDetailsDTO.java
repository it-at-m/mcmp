package de.muenchen.mcmp.job.awx;

import java.util.List;

public record JobAwxDetailsDTO(
        String awxStatus,
        List<AwxJobWithNodes> awxJobs
) {}