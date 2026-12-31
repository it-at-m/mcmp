package de.muenchen.mcmp.job.awx;

import de.muenchen.mcmp.common.AbstractEntity;
import de.muenchen.mcmp.converter.AwxStatusConverter;
import de.muenchen.mcmp.job.Job;
import de.muenchen.mcmp.types.AwxStatus;
import jakarta.persistence.*;
import lombok.*;
import org.hibernate.annotations.ColumnTransformer;
import org.hibernate.annotations.JdbcTypeCode;
import org.hibernate.type.SqlTypes;

import java.time.Duration;
import java.time.OffsetDateTime;

@Getter
@Setter
@Entity
@AllArgsConstructor
@NoArgsConstructor
@ToString(callSuper = true)
@Table(name = "awx_job")
public class AwxJob extends AbstractEntity {

    @ManyToOne(fetch = FetchType.LAZY, optional = false)
    @JoinColumn(name = "job_id", nullable = false)
    @ToString.Exclude
    private Job job;

    @Column(name = "awx_job_id")
    private Long awxJobId;

    @Column(name = "awx_job_link", columnDefinition = "text")
    private String awxJobLink;

    @Column(name = "awx_job_name", length = Integer.MAX_VALUE)
    private String awxJobName;

    @Convert(converter = AwxStatusConverter.class)
    @Column(name = "awx_job_status", nullable = false)
    @ColumnTransformer(write = "?::awx_status")
    private AwxStatus awxJobStatus = AwxStatus.NEW;

    @Column(name = "awx_job_failed")
    private Boolean awxJobFailed;

    @Column(name = "awx_job_return_completed")
    private Boolean awxJobReturnCompleted;

    @Column(name = "awx_job_return_message", length = Integer.MAX_VALUE)
    private String awxJobReturnMessage;

    @Column(name = "awx_job_return_data", length = Integer.MAX_VALUE)
    private String awxJobReturnData;

    @Column(name = "awx_job_org", length = Integer.MAX_VALUE)
    private String awxJobOrg;

    @Column(name = "awx_job_error_message", length = Integer.MAX_VALUE)
    private String awxJobErrorMessage;

    @Column(name = "awx_job_artifacts", length = Integer.MAX_VALUE)
    private String awxJobArtifacts;

    @Column(name = "awx_artifacts", columnDefinition = "text")
    private String awxArtifacts;

    @Column(name = "awx_template_name", length = Integer.MAX_VALUE)
    private String awxTemplateName;

    @Column(name = "awx_template_link", length = Integer.MAX_VALUE)
    private String awxTemplateLink;

    @Column(name = "awx_start_date")
    private OffsetDateTime awxStartDate;

    @Column(name = "awx_end_date")
    private OffsetDateTime awxEndDate;

    @Column(name = "awx_duration", insertable = false, updatable = false)
    @JdbcTypeCode(SqlTypes.INTERVAL_SECOND)
    private Duration awxDuration;

    @Column(name = "awx_error", columnDefinition = "text")
    private String awxError;
}