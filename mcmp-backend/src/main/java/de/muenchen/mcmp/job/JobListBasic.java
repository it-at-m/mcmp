package de.muenchen.mcmp.job;

import de.muenchen.mcmp.action.AwxTemplateType;
import de.muenchen.mcmp.types.TaggingAction;

import java.time.Instant;

public interface JobListBasic {

    Long getAppServiceId();

    String getAppServiceName();

    String getAwxApiDescription();

    String getAwxError();

    Boolean getAwxJobEnabled();

    Long getAwxJobId();

    String getAwxJobLink();

    String getAwxStatus();

    Instant getAwxEndDate();

    String getAwxExtraVars();

    Instant getAwxStartDate();

    Long getAwxTemplateId();

    AwxTemplateType getAwxTemplateType();

    String getAwxVariables();

    String getChangeError();

    String getChangeLink();

    String getChangeNumber();

    Boolean getChangeRequired();

    Instant getChangeStartDate();

    String getChangeStatus();

    String getChangeCloseStatus();

    Instant getCreatedAt();

    String getDescription();

    String getHostname();

    Long getId();

    String getIp();

    String getQuickdiscoveryStatus();

    Long getServerId();

    String getServerName();

    String getSnowApiDescription();

    String getStatus();

    String getTaggingStatus();

    String getTitle();

    String getUserName();

    String getUserDepartment();

    String getAwxJobErrorMessage();

    String getAwxJobArtifacts();

    String getAwxJobOrg();

    String getAwxJobReturnData();

    String getAwxJobReturnMessage();

    Boolean getAwxJobReturnCompleted();

    Boolean getAwxJobFailed();

    String getAwxJobStatus();

    Long getAwxJobDuration();

    String getAwxTemplateLink();

    Integer getAwxMcmpLabelId();

    String getAwxMcmpLabelName();

    String getAwxMcmpLabelLink();

    TaggingAction getTaggingAction();
}