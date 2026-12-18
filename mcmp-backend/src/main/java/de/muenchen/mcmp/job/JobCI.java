package de.muenchen.mcmp.job;

import de.muenchen.mcmp.common.AbstractEntity;
import de.muenchen.mcmp.converter.DiscoveryStatusConverter;
import de.muenchen.mcmp.converter.TaggingActionConverter;
import de.muenchen.mcmp.converter.TaggingStatusConverter;
import de.muenchen.mcmp.types.DiscoveryStatus;
import de.muenchen.mcmp.types.TaggingAction;
import de.muenchen.mcmp.types.TaggingStatus;
import jakarta.persistence.*;
import jakarta.validation.constraints.NotNull;
import lombok.*;
import org.hibernate.annotations.ColumnDefault;
import org.hibernate.annotations.ColumnTransformer;

import java.time.OffsetDateTime;

@Getter
@Setter
@Entity
@AllArgsConstructor
@NoArgsConstructor
@ToString(callSuper = true)
@Table(name = "job_ci")
public class JobCI extends AbstractEntity {

    @NotNull
    @Column(name = "job_id", nullable = false)
    private Long jobId;

    @NotNull
    @Convert(converter = TaggingActionConverter.class)
    @Column(name = "tagging_action", nullable = false)
    @ColumnTransformer(write = "?::tagging_action")
    private TaggingAction taggingAction;

    @Column(name = "snow_name", columnDefinition = "text")
    private String snowName;

    @NotNull
    @Column(name = "snow_sys_id", nullable = false, columnDefinition = "text")
    private String snowSysId;

    @Column(name = "snow_sys_class", columnDefinition = "text")
    private String snowSysClass;

    @Column(name = "snow_link", columnDefinition = "text")
    private String snowLink;

    @ColumnDefault("'new'")
    @Convert(converter = TaggingStatusConverter.class)
    @Column(name = "tagging_status", nullable = false)
    @ColumnTransformer(write = "?::tagging_status")
    private TaggingStatus taggingStatus = TaggingStatus.NEW;

    @NotNull
    @ColumnDefault("0")
    @Column(name = "tagging_attempts", nullable = false)
    private Integer taggingAttempts = 0;

    @Column(name = "tagging_error", columnDefinition = "text")
    private String taggingError;

    @Column(name = "tagged_at")
    private OffsetDateTime taggedAt;

    @Column(name = "discovered_at")
    private OffsetDateTime discoveredAt;

    @ColumnDefault("'new'")
    @Convert(converter = DiscoveryStatusConverter.class)
    @Column(name = "discovery_status", nullable = false)
    @ColumnTransformer(write = "?::discovery_status")
    private DiscoveryStatus discoveryStatus = DiscoveryStatus.NEW;

    @NotNull
    @ColumnDefault("0")
    @Column(name = "discovery_attempts", nullable = false)
    private Integer discoveryAttempts = 0;

    @Column(name = "discovery_error", columnDefinition = "text")
    private String discoveryError;

    @Column(name = "appservice_number", columnDefinition = "text")
    private String appserviceNumber;
}