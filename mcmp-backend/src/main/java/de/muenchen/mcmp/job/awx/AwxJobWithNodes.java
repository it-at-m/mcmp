package de.muenchen.mcmp.job.awx;

import java.time.Instant;
import java.util.List;

public record AwxJobWithNodes(
        Long id,
        Long awxJobId,
        String awxJobLink,
        String awxJobName,
        String awxJobStatus,
        Boolean awxJobFailed,
        Boolean awxJobReturnCompleted,
        String awxJobReturnMessage,
        String awxJobReturnData,
        String awxJobOrg,
        String awxJobErrorMessage,
        String awxJobArtifacts,
        String awxArtifacts,
        String awxTemplateName,
        String awxTemplateLink,
        Instant awxStartDate,
        Instant awxEndDate,
        Long awxDuration,
        String awxError,
        List<AwxNodeHierarchy> awxNodes
) {

    public static AwxJobWithNodes of(final AwxJobDetails awxJob, final List<AwxNodeHierarchy> awxNodes) {
        return new AwxJobWithNodes(
                awxJob.getId(),
                awxJob.getAwxJobId(),
                awxJob.getAwxJobLink(),
                awxJob.getAwxJobName(),
                awxJob.getAwxJobStatus(),
                awxJob.getAwxJobFailed(),
                awxJob.getAwxJobReturnCompleted(),
                awxJob.getAwxJobReturnMessage(),
                awxJob.getAwxJobReturnData(),
                awxJob.getAwxJobOrg(),
                awxJob.getAwxJobErrorMessage(),
                awxJob.getAwxJobArtifacts(),
                awxJob.getAwxArtifacts(),
                awxJob.getAwxTemplateName(),
                awxJob.getAwxTemplateLink(),
                awxJob.getAwxStartDate(),
                awxJob.getAwxEndDate(),
                awxJob.getAwxDuration(),
                awxJob.getAwxError(),
                awxNodes == null ? List.of() : List.copyOf(awxNodes)
        );
    }
}