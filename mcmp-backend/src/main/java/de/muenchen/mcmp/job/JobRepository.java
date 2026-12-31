package de.muenchen.mcmp.job;

import de.muenchen.mcmp.job.awx.AwxJobDetails;
import de.muenchen.mcmp.job.awx.AwxNodeHierarchy;
import de.muenchen.mcmp.job.incident.JobIncidentSummary;
import jakarta.transaction.Transactional;
import org.springframework.data.domain.Page;
import org.springframework.data.domain.Pageable;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;

import java.time.Instant;
import java.time.LocalDate;
import java.util.List;

public interface JobRepository extends JpaRepository<Job, Long> {

    @Query(value = """
                SELECT j.*
                FROM cmp.server s
                JOIN cmp.job j on s.id = j.server_id
                WHERE s.id = :serverId
                AND (
                    :isAdmin
                    OR :isReadonly
                    OR (:hasLinuxRole AND s.role_linux)
                    OR (:hasWindowsRole AND s.role_windows)
                    OR (:hasOracleRole AND s.role_oracle)
                    OR (:hasNonOracleRole AND s.role_non_oracle)
                    OR :hasSecurityRole
                    OR :hasOperatorRole
                    OR :hasNetworkRole
                    OR EXISTS (
                        SELECT 1
                        FROM cmp.server_assignment sa
                        JOIN cmp.appservice a ON sa.appservice_id = a.id
                        JOIN cmp."group" g ON a.change_group_id = g.id
                        JOIN cmp.group_membership gm ON g.id = gm.group_id
                        JOIN cmp.user u ON gm.user_id = u.id
                        WHERE sa.server_id = :serverId
                        AND u.username = :username
                    )
                )
            """, nativeQuery = true)
    List<Job> findByServerId(@Param("serverId") Long serverId,
                             @Param("username") String username,
                             @Param("isAdmin") boolean isAdmin,
                             @Param("isReadonly") boolean isReadonly,
                             @Param("hasLinuxRole") boolean hasLinuxRole,
                             @Param("hasWindowsRole") boolean hasWindowsRole,
                             @Param("hasOracleRole") boolean hasOracleRole,
                             @Param("hasNonOracleRole") boolean hasNonOracleRole,
                             @Param("hasSecurityRole") boolean hasSecurityRole,
                             @Param("hasOperatorRole") boolean hasOperatorRole,
                             @Param("hasNetworkRole") boolean hasNetworkRole);

    long countByUser_UsernameAndNotificationTrue(String username);

    @Modifying
    @Transactional
    @Query("UPDATE Job j SET j.notification = false WHERE j.user.username = :username AND j.notification = true")
    void resetNotificationsByUsername(@Param("username") String username);

    @Query(value = """
            SELECT j.hostname FROM cmp.job j
            WHERE (j.tagging_action = 'SERVER' OR j.action_identifier = :loadbalancerAction)
              AND j.status NOT IN ('successful', 'failed', 'error', 'canceled', 'rejected')
            """, nativeQuery = true)
    List<String> findHostnamesForActiveDnsCreations(@Param("loadbalancerAction") String loadbalancerAction);

    @Query(value = """
            SELECT EXISTS (
                SELECT 1
                FROM cmp.job j
                WHERE (j.tagging_action = 'SERVER' OR j.action_identifier = :loadbalancerAction)
                  AND LOWER(j.hostname) = LOWER(:hostname)
                  AND j.status NOT IN ('successful', 'failed', 'error', 'canceled', 'rejected')
            )
            """, nativeQuery = true)
    boolean existsActiveDnsCreation(@Param("loadbalancerAction") String loadbalancerAction,
                                    @Param("hostname") String hostname);

    @Query(value = """
            SELECT EXISTS (
                SELECT 1 FROM cmp.job j
                WHERE j.action_identifier IN (:actionIdentifiers)
                  AND j.hostname = :hostname
                  AND j.status NOT IN ('successful', 'failed', 'error', 'canceled', 'rejected')
            )
            """, nativeQuery = true)
    boolean existsActiveResourceCreation(@Param("actionIdentifiers") List<String> actionIdentifiers,
                                         @Param("hostname") String hostname);

    @Query(value = """
            SELECT EXISTS (
                SELECT 1 FROM cmp.job j
                WHERE j.action_identifier = :actionIdentifier
                  AND j.hostname = :hostname
                  AND (j.kubernetes_cluster_id = :clusterId OR j.kubernetes_cluster_id IS NULL)
                  AND j.status NOT IN ('successful', 'failed', 'error', 'canceled', 'rejected')
            )
            """, nativeQuery = true)
    boolean existsActiveNamespaceCreation(@Param("actionIdentifier") String actionIdentifier,
                                          @Param("hostname") String hostname,
                                          @Param("clusterId") Long clusterId);

    @Query(value = """
            WITH job_durations AS (
                SELECT
                    j.action_identifier AS action,
                    j.change_required,
                    j.change_status,
                    j.awx_status,
                    EXTRACT(EPOCH FROM latest.awx_duration) AS awx_secs
                FROM cmp.job j
                LEFT JOIN LATERAL (
                    SELECT aj.awx_duration
                    FROM cmp.awx_job aj
                    WHERE aj.job_id = j.id
                      AND aj.awx_duration IS NOT NULL
                    ORDER BY aj.id DESC
                    LIMIT 1
                ) latest ON true
                WHERE j.created_at >= :startDate AND j.created_at < :endDate
            ),
                 percentiles AS (
                     SELECT
                         action,
                         change_required,
                         PERCENTILE_CONT(0.10) WITHIN GROUP (ORDER BY awx_secs) AS p10,
                         PERCENTILE_CONT(0.90) WITHIN GROUP (ORDER BY awx_secs) AS p90
                     FROM job_durations
                     GROUP BY action, change_required
                 ),
                 base AS (
                     SELECT
                         d.action,
                         d.change_required,
                         d.change_status,
                         d.awx_status,
                         d.awx_secs,
                         p.p10,
                         p.p90
                     FROM job_durations d
                              JOIN percentiles p ON p.action = d.action AND p.change_required = d.change_required
                 ),
                 grouped AS (
                     SELECT
                         action,
                         change_required,
                         COUNT(CASE WHEN change_status = 'rejected' THEN 1 END) AS change_status_rejected,
                         COUNT(CASE WHEN change_status = 'canceled' THEN 1 END) AS change_status_canceled,
                         COUNT(CASE WHEN change_status = 'skipped'  THEN 1 END) AS change_status_skipped,
                         COUNT(CASE WHEN change_status = 'approved' THEN 1 END) AS change_status_approved,
                         COUNT(CASE WHEN change_status = 'failed'   THEN 1 END) AS change_status_failed,
                         COUNT(*)                                                AS total_jobs,
                         COUNT(CASE WHEN awx_status = 'failed'      THEN 1 END) AS awx_status_failed,
                         COUNT(CASE WHEN awx_status = 'successful'  THEN 1 END) AS awx_status_successful,
                         ROUND(MIN(awx_secs))                                    AS awx_duration_min,
                         ROUND(MAX(awx_secs))                                    AS awx_duration_max,
                         ROUND(AVG(awx_secs))                                    AS awx_duration_mittelwert,
                         ROUND(AVG(awx_secs) FILTER (WHERE awx_secs BETWEEN p10 AND p90)) AS awx_duration_trimmed_avg
                     FROM base
                     GROUP BY action, change_required
                 )
            SELECT *, 0 AS sort_order FROM grouped
            UNION ALL
            SELECT
                'SUMME',
                NULL,
                SUM(change_status_rejected),
                SUM(change_status_canceled),
                SUM(change_status_skipped),
                SUM(change_status_approved),
                SUM(change_status_failed),
                SUM(total_jobs),
                SUM(awx_status_failed),
                SUM(awx_status_successful),
                null,
                null,
                null,
                null,
                1
            FROM grouped
            ORDER BY sort_order, action, change_required;
            """, nativeQuery = true)
    List<JobStatistics> findJobStatistics(@Param("startDate") LocalDate startDate, @Param("endDate") LocalDate endDate);

    @Query(value = """
                SELECT j.action_title as actionTitle, j.change_start_date as changeStartDate, j.change_number as changeNumber, j.change_link as changeLink
                FROM cmp.job j
                WHERE j.server_id = :serverId
                AND j.status NOT IN ('successful', 'failed', 'error', 'canceled', 'rejected')
                AND j.action_identifier LIKE '%GREEN_IT%'
            """, nativeQuery = true)
    List<ActiveGreenItJob> findActiveGreenItJobsByServerId(@Param("serverId") Long serverId);

    @Query(value = """
                SELECT
                   a.id as appServiceId,
                   a.name as appServiceName,
                   ca.api_description as awxApiDescription,
                   aj.awx_end_date as awxEndDate,
                   aj.awx_error as awxError,
                   j.awx_extra_vars as awxExtraVars,
                   j.awx_job_enabled as awxJobEnabled,
                   aj.awx_job_id as awxJobId,
                   aj.awx_job_link as awxJobLink,
                   aj.awx_start_date as awxStartDate,
                   j.awx_status as awxStatus,
                   j.awx_template_id as awxTemplateId,
                   j.awx_template_type::text as awxTemplateType,
                   j.awx_variables as awxVariables,
                   j.change_error as changeError,
                   j.change_link as changeLink,
                   j.change_number as changeNumber,
                   j.change_required as changeRequired,
                   j.change_start_date as changeStartDate,
                   j.change_status as changeStatus,
                                                                              j.change_close_status as changeCloseStatus,
                                                                              j.created_at as createdAt,
                                                                              j.description as description,
                                                                              j.hostname as hostname,
                                                                              j.id as id,
                                                                              j.ip as ip,
                                                                              j.quickdiscovery_status as quickdiscoveryStatus,
                                                                              s.id as serverId,
                                                                              s.name as serverName,
                                                                              cs.api_description as snowApiDescription,
                                                                              j.status as status,
                                                                              j.tagging_status as taggingStatus,
                                                                              j.title as title,
                                                                              u.name as userName,
                                                                              u.department as userDepartment,
                                                                              aj.awx_job_error_message as awxJobErrorMessage,
                                                                              aj.awx_job_artifacts as awxJobArtifacts,
                   aj.awx_job_org as awxJobOrg,
                   aj.awx_job_return_data as awxJobReturnData,
                   aj.awx_job_return_message as awxJobReturnMessage,
                   aj.awx_job_return_completed as awxJobReturnCompleted,
                   aj.awx_job_failed as awxJobFailed,
                   aj.awx_job_status as awxJobStatus,
                   EXTRACT(EPOCH FROM aj.awx_duration)::bigint as awxJobDuration,
                   aj.awx_template_link as awxTemplateLink,
                  j.awx_mcmp_label_id as awxMcmpLabelId,
                                                                                          j.awx_mcmp_label_name as awxMcmpLabelName,
                                                                                          j.awx_mcmp_label_link as awxMcmpLabelLink,
                                                                                          j.tagging_action as taggingAction
                                                                                   FROM cmp.job j
                                                                                   LEFT JOIN cmp.user u ON j.user_id = u.id
                                                                                   LEFT JOIN cmp.server s ON j.server_id = s.id
                                                                                   LEFT JOIN cmp.config_snow cs on j.snow_id = cs.id
                                                                                   LEFT JOIN cmp.config_awx ca on j.awx_id = ca.id
                                                                                   LEFT JOIN cmp.appservice a on j.appservice_id = a.id
                                                                                   LEFT JOIN LATERAL (
                                                                                       SELECT aj2.*
                                                                                       FROM cmp.awx_job aj2
                                                                                       WHERE aj2.job_id = j.id
                                                                                       ORDER BY aj2.id DESC
                                                                                       LIMIT 1
                                                                                   ) aj ON true
                                                                                   WHERE (CAST(:jobId AS bigint) IS NULL OR j.id = :jobId)
                AND (CAST(:awxJobId AS bigint) IS NULL OR EXISTS (
                    SELECT 1 FROM cmp.awx_job aj_filter WHERE aj_filter.job_id = j.id AND aj_filter.awx_job_id = :awxJobId
            ) OR EXISTS (
                SELECT 1 FROM cmp.awx_nodes an
                JOIN cmp.awx_job aj_node ON aj_node.id = an.awx_job_id
                WHERE aj_node.job_id = j.id AND an.job_awx_id = :awxJobId
            ))
            AND (CAST(:createdFrom AS timestamp with time zone) IS NULL OR j.created_at >= :createdFrom)
            AND (CAST(:createdTo AS timestamp with time zone) IS NULL OR j.created_at < :createdTo)
            AND (CAST(:changeStartFrom AS timestamp with time zone) IS NULL OR j.change_start_date >= :changeStartFrom)
            AND (CAST(:changeStartTo AS timestamp with time zone) IS NULL OR j.change_start_date < :changeStartTo)
            AND (CAST(:userId AS bigint) IS NULL OR j.user_id = :userId)
            AND (CAST(:serverId AS bigint) IS NULL OR j.server_id = :serverId)
            AND (CAST(:appserviceId AS bigint) IS NULL OR j.appservice_id = :appserviceId)
            AND (CAST(:lbVirtualServerId AS bigint) IS NULL OR j.lb_virtual_server_id = :lbVirtualServerId)
            AND (CAST(:ontapVolumeId AS bigint) IS NULL OR j.ontap_volume_id = :ontapVolumeId)
            AND (CAST(:ontapQtreeId AS bigint) IS NULL OR j.ontap_qtree_id = :ontapQtreeId)
            AND (CAST(:storagegridBucketId AS bigint) IS NULL OR j.storagegrid_bucket_id = :storagegridBucketId)
            AND (CAST(:kubernetesNamespaceId AS bigint) IS NULL OR j.kubernetes_namespace_id = :kubernetesNamespaceId)
            AND (CAST(:repositoryId AS bigint) IS NULL OR j.repository_id = :repositoryId)
            AND (CAST(:hasActionIdentifier AS boolean) = false OR j.action_identifier IN (:actionIdentifier))
            AND (CAST(:statusIdentifier AS text) IS NULL OR CAST(j.status AS text) = :statusIdentifier)
            AND (CAST(:awxVariables AS text) IS NULL OR j.awx_variables ILIKE CONCAT('%', :awxVariables, '%'))
            AND (CAST(:searchText AS text) IS NULL OR j.title ILIKE CONCAT('%', :searchText, '%')
                OR j.description ILIKE CONCAT('%', :searchText, '%') OR j.hostname ILIKE CONCAT('%', :searchText, '%'))
            """,
            countQuery = """
                    SELECT COUNT(*)
                    FROM cmp.job j
                    WHERE (CAST(:jobId AS bigint) IS NULL OR j.id = :jobId)
                    AND (CAST(:awxJobId AS bigint) IS NULL OR EXISTS (
                        SELECT 1 FROM cmp.awx_job aj_filter WHERE aj_filter.job_id = j.id AND aj_filter.awx_job_id = :awxJobId
                    ) OR EXISTS (
                        SELECT 1 FROM cmp.awx_nodes an
                        JOIN cmp.awx_job aj_node ON aj_node.id = an.awx_job_id
                        WHERE aj_node.job_id = j.id AND an.job_awx_id = :awxJobId
                    ))
                    AND (CAST(:createdFrom AS timestamp with time zone) IS NULL OR j.created_at >= :createdFrom)
                    AND (CAST(:createdTo AS timestamp with time zone) IS NULL OR j.created_at < :createdTo)
                    AND (CAST(:changeStartFrom AS timestamp with time zone) IS NULL OR j.change_start_date >= :changeStartFrom)
                    AND (CAST(:changeStartTo AS timestamp with time zone) IS NULL OR j.change_start_date < :changeStartTo)
                    AND (CAST(:userId AS bigint) IS NULL OR j.user_id = :userId)
                    AND (CAST(:serverId AS bigint) IS NULL OR j.server_id = :serverId)
                    AND (CAST(:appserviceId AS bigint) IS NULL OR j.appservice_id = :appserviceId)
                    AND (CAST(:lbVirtualServerId AS bigint) IS NULL OR j.lb_virtual_server_id = :lbVirtualServerId)
                    AND (CAST(:ontapVolumeId AS bigint) IS NULL OR j.ontap_volume_id = :ontapVolumeId)
                    AND (CAST(:ontapQtreeId AS bigint) IS NULL OR j.ontap_qtree_id = :ontapQtreeId)
                    AND (CAST(:storagegridBucketId AS bigint) IS NULL OR j.storagegrid_bucket_id = :storagegridBucketId)
                    AND (CAST(:kubernetesNamespaceId AS bigint) IS NULL OR j.kubernetes_namespace_id = :kubernetesNamespaceId)
                    AND (CAST(:repositoryId AS bigint) IS NULL OR j.repository_id = :repositoryId)
                    AND (CAST(:hasActionIdentifier AS boolean) = false OR j.action_identifier IN (:actionIdentifier))
                    AND (CAST(:statusIdentifier AS text) IS NULL OR CAST(j.status AS text) = :statusIdentifier)
                    AND (CAST(:awxVariables AS text) IS NULL OR j.awx_variables ILIKE CONCAT('%', :awxVariables, '%'))
                    AND (CAST(:searchText AS text) IS NULL OR j.title ILIKE CONCAT('%', :searchText, '%')
                        OR j.description ILIKE CONCAT('%', :searchText, '%') OR j.hostname ILIKE CONCAT('%', :searchText, '%'))
                    """, nativeQuery = true)
    Page<JobListComplete> findAllJobsComplete(Pageable pageable,
                                              @Param("jobId") Long jobId,
                                              @Param("awxJobId") Long awxJobId,
                                              @Param("createdFrom") Instant createdFrom,
                                              @Param("createdTo") Instant createdTo,
                                              @Param("changeStartFrom") Instant changeStartFrom,
                                              @Param("changeStartTo") Instant changeStartTo,
                                              @Param("userId") Long userId,
                                              @Param("serverId") Long serverId,
                                              @Param("appserviceId") Long appserviceId,
                                              @Param("lbVirtualServerId") Long lbVirtualServerId,
                                              @Param("ontapVolumeId") Long ontapVolumeId,
                                              @Param("ontapQtreeId") Long ontapQtreeId,
                                              @Param("storagegridBucketId") Long storagegridBucketId,
                                              @Param("kubernetesNamespaceId") Long kubernetesNamespaceId,
                                              @Param("repositoryId") Long repositoryId,
                                              @Param("hasActionIdentifier") boolean hasActionIdentifier,
                                              @Param("actionIdentifier") List<String> actionIdentifier,
                                              @Param("statusIdentifier") String statusIdentifier,
                                              @Param("awxVariables") String awxVariables,
                                              @Param("searchText") String searchText);

    @Query(value = """
                SELECT
                   a.id as appServiceId,
                   a.name as appServiceName,
                   ca.api_description as awxApiDescription,
                   aj.awx_end_date as awxEndDate,
                   aj.awx_error as awxError,
                   j.awx_extra_vars as awxExtraVars,
                   j.awx_job_enabled as awxJobEnabled,
                   aj.awx_job_id as awxJobId,
                   aj.awx_job_link as awxJobLink,
                   aj.awx_start_date as awxStartDate,
                   j.awx_status as awxStatus,
                   j.awx_template_id as awxTemplateId,
                   j.awx_template_type::text as awxTemplateType,
                   j.awx_variables as awxVariables,
                   j.change_error as changeError,
                   j.change_link as changeLink,
                   j.change_number as changeNumber,
                   j.change_required as changeRequired,
                   j.change_start_date as changeStartDate,
                   j.change_status as changeStatus,
                                                                              j.change_close_status as changeCloseStatus,
                                                                              j.created_at as createdAt,
                                                                              j.description as description,
                                                                              j.hostname as hostname,
                                                                              j.id as id,
                                                                              j.ip as ip,
                                                                              j.quickdiscovery_status as quickdiscoveryStatus,
                                                                              s.id as serverId,
                                                                              s.name as serverName,
                                                                              cs.api_description as snowApiDescription,
                                                                              j.status as status,
                                                                              j.tagging_status as taggingStatus,
                                                                              j.title as title,
                                                                              u.name as userName,
                                                                              u.department as userDepartment,
                                                                              aj.awx_job_error_message as awxJobErrorMessage,
                                                                              aj.awx_job_artifacts as awxJobArtifacts,
                   aj.awx_job_org as awxJobOrg,
                   aj.awx_job_return_data as awxJobReturnData,
                   aj.awx_job_return_message as awxJobReturnMessage,
                   aj.awx_job_return_completed as awxJobReturnCompleted,
                   aj.awx_job_failed as awxJobFailed,
                   aj.awx_job_status as awxJobStatus,
                   EXTRACT(EPOCH FROM aj.awx_duration)::bigint as awxJobDuration,
                   aj.awx_template_link as awxTemplateLink,
                   j.awx_mcmp_label_id as awxMcmpLabelId,
                                                                                                j.awx_mcmp_label_name as awxMcmpLabelName,
                                                                                                j.awx_mcmp_label_link as awxMcmpLabelLink,
                                                                                                j.tagging_action as taggingAction
                                                                                         FROM cmp.job j
                                                                                         LEFT JOIN cmp.user u ON j.user_id = u.id
                                                                                         LEFT JOIN cmp.server s ON j.server_id = s.id
                                                                                         LEFT JOIN cmp.config_snow cs on j.snow_id = cs.id
                                                                                         LEFT JOIN cmp.config_awx ca on j.awx_id = ca.id
                                                                                         LEFT JOIN cmp.appservice a on j.appservice_id = a.id
                                                                                         LEFT JOIN LATERAL (
                                                                                             SELECT aj2.*
                                                                                             FROM cmp.awx_job aj2
                                                                                             WHERE aj2.job_id = j.id
                                                                                             ORDER BY aj2.id DESC
                                                                                             LIMIT 1
                                                                                         ) aj ON true
                                                                                         WHERE (CAST(:userId AS bigint) IS NULL OR j.user_id = :userId)
            AND (CAST(:serverId AS bigint) IS NULL OR j.server_id = :serverId)
            AND (CAST(:appserviceId AS bigint) IS NULL OR j.appservice_id = :appserviceId)
            AND (CAST(:lbVirtualServerId AS bigint) IS NULL OR j.lb_virtual_server_id = :lbVirtualServerId)
            AND (CAST(:ontapVolumeId AS bigint) IS NULL OR j.ontap_volume_id = :ontapVolumeId)
            AND (CAST(:ontapQtreeId AS bigint) IS NULL OR j.ontap_qtree_id = :ontapQtreeId)
            AND (CAST(:storagegridBucketId AS bigint) IS NULL OR j.storagegrid_bucket_id = :storagegridBucketId)
            AND (CAST(:kubernetesNamespaceId AS bigint) IS NULL OR j.kubernetes_namespace_id = :kubernetesNamespaceId)
            AND (CAST(:repositoryId AS bigint) IS NULL OR j.repository_id = :repositoryId)
            AND (CAST(:searchText AS text) IS NULL OR j.title ILIKE CONCAT('%', :searchText, '%')
                OR j.description ILIKE CONCAT('%', :searchText, '%') OR j.hostname ILIKE CONCAT('%', :searchText, '%'))
            """,
            countQuery = """
                    SELECT COUNT(*)
                    FROM cmp.job j
                    WHERE (CAST(:userId AS bigint) IS NULL OR j.user_id = :userId)
                    AND (CAST(:serverId AS bigint) IS NULL OR j.server_id = :serverId)
                    AND (CAST(:appserviceId AS bigint) IS NULL OR j.appservice_id = :appserviceId)
                    AND (CAST(:lbVirtualServerId AS bigint) IS NULL OR j.lb_virtual_server_id = :lbVirtualServerId)
                    AND (CAST(:ontapVolumeId AS bigint) IS NULL OR j.ontap_volume_id = :ontapVolumeId)
                    AND (CAST(:ontapQtreeId AS bigint) IS NULL OR j.ontap_qtree_id = :ontapQtreeId)
                    AND (CAST(:storagegridBucketId AS bigint) IS NULL OR j.storagegrid_bucket_id = :storagegridBucketId)
                    AND (CAST(:kubernetesNamespaceId AS bigint) IS NULL OR j.kubernetes_namespace_id = :kubernetesNamespaceId)
                    AND (CAST(:repositoryId AS bigint) IS NULL OR j.repository_id = :repositoryId)
                    AND (CAST(:searchText AS text) IS NULL OR j.title ILIKE CONCAT('%', :searchText, '%')
                        OR j.description ILIKE CONCAT('%', :searchText, '%') OR j.hostname ILIKE CONCAT('%', :searchText, '%'))
                    """, nativeQuery = true)
    Page<JobListBasic> findAllJobsBasic(Pageable pageable,
                                        @Param("userId") Long userId,
                                        @Param("serverId") Long serverId,
                                        @Param("appserviceId") Long appserviceId,
                                        @Param("lbVirtualServerId") Long lbVirtualServerId,
                                        @Param("ontapVolumeId") Long ontapVolumeId,
                                        @Param("ontapQtreeId") Long ontapQtreeId,
                                        @Param("storagegridBucketId") Long storagegridBucketId,
                                        @Param("kubernetesNamespaceId") Long kubernetesNamespaceId,
                                        @Param("repositoryId") Long repositoryId,
                                        @Param("searchText") String searchText);

    @Query(value = "SELECT COUNT(*) FROM cmp.job j WHERE j.appservice_id = :appserviceId AND j.id > :jobId", nativeQuery = true)
    long countJobsBeforeAppserviceJob(@Param("appserviceId") Long appserviceId, @Param("jobId") Long jobId);

    @Query(value = "SELECT DISTINCT j.action_identifier FROM cmp.job j ORDER BY j.action_identifier ASC", nativeQuery = true)
    List<String> findAllActionIdentifiers();

    @Query(value = "SELECT enumlabel FROM pg_enum WHERE enumtypid = (SELECT oid FROM pg_type WHERE typname = 'job_status' AND typnamespace = (SELECT oid FROM pg_namespace WHERE nspname = 'cmp')) ORDER BY enumlabel ASC", nativeQuery = true)
    List<String> findAllStatusIdentifiers();

    @Query(value = """
            SELECT
                aj.id                       AS id,
                aj.awx_job_id               AS awxJobId,
                aj.awx_job_link             AS awxJobLink,
                aj.awx_job_name             AS awxJobName,
                aj.awx_job_status::text     AS awxJobStatus,
                aj.awx_job_failed           AS awxJobFailed,
                aj.awx_job_return_completed AS awxJobReturnCompleted,
                aj.awx_job_return_message   AS awxJobReturnMessage,
                aj.awx_job_return_data      AS awxJobReturnData,
                aj.awx_job_org              AS awxJobOrg,
                aj.awx_job_error_message    AS awxJobErrorMessage,
                aj.awx_job_artifacts        AS awxJobArtifacts,
                aj.awx_artifacts            AS awxArtifacts,
                aj.awx_template_name        AS awxTemplateName,
                aj.awx_template_link        AS awxTemplateLink,
                aj.awx_start_date           AS awxStartDate,
                aj.awx_end_date             AS awxEndDate,
                EXTRACT(EPOCH FROM aj.awx_duration)::bigint AS awxDuration,
                aj.awx_error                AS awxError
            FROM cmp.awx_job aj
            WHERE aj.job_id = :jobId
            ORDER BY aj.id ASC
            """, nativeQuery = true)
    List<AwxJobDetails> findAwxJobsByJobId(@Param("jobId") Long jobId);

    @Query(value = """
            SELECT
                an.job_depth                                AS jobDepth,
                COALESCE(NULLIF(an.node_alias, ''), an.job_awx_id::text) AS nodeAlias,
                an.job_awx_link                             AS jobAwxLink,
                an.template_type                            AS templateType,
                an.job_org                                  AS jobOrg,
                an.job_status::text                         AS jobStatus,
                an.job_failed                               AS jobFailed,
                an.job_return_completed                     AS jobReturnCompleted,
                an.job_return_message                       AS jobReturnMessage,
                an.job_return_data                          AS jobReturnData,
                an.job_started                              AS jobStarted,
                an.job_finished                             AS jobFinished,
                EXTRACT(EPOCH FROM an.job_duration)::bigint AS jobDuration,
                an.job_extra_vars                           AS jobExtraVars,
                an.job_artifacts                            AS jobArtifacts,
                an.job_is_root_cause                        AS jobIsRootCause,
                an.job_error_message                        AS jobErrorMessage,
                CAST(NULL AS text)                          AS awxDescription,
                an.job_awx_id                               AS jobId,
                an.template_id                              AS templateId,
                an.template_link                            AS templateLink,
                CAST(NULL AS text)                          AS awxStatus,
                CAST(NULL AS text)                          AS awxLaunchRequest
            FROM cmp.awx_nodes an
            WHERE an.awx_job_id = :awxJobId
            ORDER BY an.id ASC
            """, nativeQuery = true)
    List<AwxNodeHierarchy> findAwxNodesByAwxJobId(@Param("awxJobId") Long awxJobId);

    @Query(value = """
            SELECT
                UPPER(ji.status::text)      AS status,
                UPPER(ji.source_type::text) AS sourceType,
                ji.incident_number          AS incidentNumber,
                ji.incident_link            AS incidentLink,
                ji.success                  AS success,
                ji.close_notes              AS closeNotes,
                aj.awx_job_id               AS awxJobId,
                aj.awx_job_link             AS awxJobLink
            FROM cmp.job_incident ji
            LEFT JOIN cmp.awx_job aj ON aj.id = ji.awx_job_id
            WHERE ji.job_id = :jobId
            ORDER BY ji.id ASC
            """, nativeQuery = true)
    List<JobIncidentSummary> findIncidentSummariesByJobId(@Param("jobId") Long jobId);

    @Query(value = """
            SELECT
                jc.id                      AS id,
                jc.snow_name               AS snowName,
                jc.snow_sys_id             AS snowSysId,
                jc.snow_sys_class          AS snowSysClass,
                jc.snow_link               AS snowLink,
                UPPER(jc.tagging_status::text) AS taggingStatus,
                UPPER(jc.tagging_action::text) AS taggingAction,
                jc.tagging_attempts        AS taggingAttempts,
                jc.tagging_error           AS taggingError,
                jc.tagged_at               AS taggedAt,
                jc.discovered_at           AS discoveredAt,
                UPPER(jc.discovery_status::text) AS discoveryStatus,
                jc.discovery_attempts      AS discoveryAttempts,
                jc.discovery_error         AS discoveryError,
                jc.appservice_number       AS appserviceNumber
            FROM cmp.job_ci jc
            WHERE jc.job_id = :jobId
            ORDER BY jc.id ASC
            """, nativeQuery = true)
    List<JobCiDetails> findJobCisByJobId(@Param("jobId") Long jobId);
}
