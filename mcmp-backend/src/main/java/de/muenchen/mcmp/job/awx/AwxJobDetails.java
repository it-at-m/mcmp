package de.muenchen.mcmp.job.awx;

import java.time.Instant;

/**
 * Projection for a single AWX run (one row in {@code cmp.awx_job}).
 * <p>
 * Each run describes one execution of an MCMP job. The overall status of the
 * MCMP job itself is kept separately in {@code cmp.job.awx_status}.
 */
public interface AwxJobDetails {

    /** Primary key of the {@code cmp.awx_job} row (internal id). */
    Long getId();

    /** AWX-side job id. */
    Long getAwxJobId();

    String getAwxJobLink();

    String getAwxJobName();

    String getAwxJobStatus();

    Boolean getAwxJobFailed();

    Boolean getAwxJobReturnCompleted();

    String getAwxJobReturnMessage();

    String getAwxJobReturnData();

    String getAwxJobOrg();

    String getAwxJobErrorMessage();

    String getAwxJobArtifacts();

    String getAwxArtifacts();

    String getAwxTemplateName();

    String getAwxTemplateLink();

    Instant getAwxStartDate();

    Instant getAwxEndDate();

    /** Run duration in seconds. */
    Long getAwxDuration();

    String getAwxError();
}