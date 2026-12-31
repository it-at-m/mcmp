package de.muenchen.mcmp.job;

import java.time.Instant;

public interface JobCiDetails {

    Long getId();

    String getSnowName();

    String getSnowSysId();

    String getSnowSysClass();

    String getSnowLink();

    String getTaggingStatus();

    String getTaggingAction();

    Integer getTaggingAttempts();

    String getTaggingError();

    Instant getTaggedAt();

    Instant getDiscoveredAt();

    String getDiscoveryStatus();

    Integer getDiscoveryAttempts();

    String getDiscoveryError();

    String getAppserviceNumber();
}