package de.muenchen.mcmp.awxConfig;

import com.fasterxml.jackson.annotation.JsonIgnoreProperties;
import de.muenchen.mcmp.action.AwxTemplateType;
import de.muenchen.mcmp.common.AbstractEntity;
import jakarta.persistence.Column;
import jakarta.persistence.Entity;
import jakarta.persistence.EnumType;
import jakarta.persistence.Enumerated;
import jakarta.persistence.Table;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotNull;
import jakarta.validation.constraints.Size;
import lombok.Getter;
import lombok.Setter;
import org.hibernate.annotations.ColumnDefault;
import org.hibernate.annotations.ColumnTransformer;

@Getter
@Setter
@Entity
@Table(name = "config_awx")
@JsonIgnoreProperties({"hibernateLazyInitializer", "handler"})
public class AwxConfig extends AbstractEntity {
    @Size(max = 100)
    @Column(name = "api_description", length = 100)
    private String apiDescription;

    @NotNull
    @Size(max = 100)
    @Column(name = "api_username", length = 100, nullable = false)
    private String apiUsername;

    @NotNull
    @Column(name = "api_password_encrypted", nullable = false)
    private byte[] apiPasswordEncrypted;

    @NotNull
    @Size(max = 500)
    @Column(name = "api_endpoint", length = 500, nullable = false)
    private String apiEndpoint;

    @NotNull
    @ColumnDefault("false")
    @Column(name = "enabled", nullable = false)
    private boolean enabled;

    @NotNull
    @Min(1)
    @Max(1000)
    @ColumnDefault("20")
    @Column(name = "max_jobs_per_minute", nullable = false)
    private Integer maxJobsPerMinute = 20;

    @NotNull
    @Min(1)
    @Max(100)
    @ColumnDefault("80")
    @Column(name = "capacity_greediness_pct", nullable = false)
    private Integer capacityGreedinessPct = 80;

    @NotNull
    @Min(1)
    @Max(100)
    @ColumnDefault("10")
    @Column(name = "synthetic_per_job_capacity", nullable = false)
    private Integer syntheticPerJobCapacity = 10;

    @Min(1)
    @Column(name = "self_test_template_id")
    private Integer selfTestTemplateId;

    @NotNull
    @Enumerated(EnumType.STRING)
    @ColumnDefault("'template'")
    @Column(name = "self_test_template_type", nullable = false)
    @ColumnTransformer(write = "?::awx_template_type")
    private AwxTemplateType selfTestTemplateType = AwxTemplateType.template;

    @NotNull
    @ColumnDefault("false")
    @Column(name = "self_test_enabled", nullable = false)
    private boolean selfTestEnabled;
}
