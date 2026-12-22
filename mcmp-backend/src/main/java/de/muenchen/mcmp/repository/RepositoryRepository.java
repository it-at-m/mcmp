package de.muenchen.mcmp.repository;

import jakarta.transaction.Transactional;
import org.springframework.data.domain.Page;
import org.springframework.data.domain.Pageable;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;

import java.time.Instant;
import java.util.List;
import java.util.Optional;

public interface RepositoryRepository extends JpaRepository<Repository, Long> {

    /**
     * Excludes repositories with production (P) or test (C/K) Application Services, see {@link PaketshopEnvironmentRule}.
     */
    String ENVIRONMENT_FILTER = """
            NOT EXISTS (
                SELECT 1
                FROM cmp.repository_has_appservices ra_env
                JOIN cmp.appservice a_env ON ra_env.appservice_id = a_env.id
                WHERE ra_env.repository_id = r.id
                  AND ((:excludeProduction AND a_env.environment = 'P')
                    OR (:excludeTest AND a_env.environment IN ('C', 'K')))
            )
            """;

    String APPSERVICE_COUNT_EXPRESSION = """
            (SELECT COUNT(*) FROM cmp.repository_has_appservices rac WHERE rac.repository_id = r.id)
            """;

    String CAN_EDIT_EXPRESSION = """
            (
            """ + APPSERVICE_COUNT_EXPRESSION + """
                 = 1
                AND (
                    :isAdmin
                    OR EXISTS (
                        SELECT 1
                        FROM cmp.repository_has_appservices rce2
                                 JOIN cmp.appservice ace ON rce2.appservice_id = ace.id
                                 JOIN cmp.group_membership gmce ON ace.change_group_id = gmce.group_id
                                 JOIN cmp."user" uce ON gmce.user_id = uce.id
                        WHERE rce2.repository_id = r.id
                          AND uce.username = :username
                    )
                )
            )
            """;

    /**
     * Repositories the current user may attach to a server: assigned to exactly one Application Service and
     * either OPEN or SELF_ONLY and editable by the user. LOCKED repositories can't be attached.
     */
    String ATTACHABLE_FILTER = """
            """ + APPSERVICE_COUNT_EXPRESSION + """
             = 1
            AND (
                r.lock_status = 'OPEN'
                OR (r.lock_status = 'SELF_ONLY' AND """ + CAN_EDIT_EXPRESSION + """
                )
            )
            """;

    Optional<Repository> findByName(String name);

    List<Repository> findAllByServersId(Long serverId);

    @Query(value = """
            SELECT
                r.id AS id,
                r.name AS name,
                r.lock_status AS "lockStatus",
                EXISTS (
                    SELECT 1 FROM cmp.user_favorite_repository ufa
                    JOIN cmp."user" u_fav ON ufa.user_id = u_fav.id
                    WHERE ufa.repositoryid = r.id AND u_fav.username = :username
                ) AS "isFavorite",
            """ + CAN_EDIT_EXPRESSION + """
            AS "canEdit",
            """ + APPSERVICE_COUNT_EXPRESSION + """
                AS "appserviceCount"
            FROM cmp.repository r
            JOIN cmp.repository_assignment ras ON ras.repository_id = r.id
            WHERE ras.server_id = :serverId
            ORDER BY LOWER(r.name)
            """, nativeQuery = true)
    List<RepositoryListProjection> findByServerId(@Param("serverId") Long serverId,
                                                  @Param("username") String username,
                                                  @Param("isAdmin") boolean isAdmin);

    @Query(value = "SELECT name, id FROM cmp.repository WHERE repository_name IS NULL", nativeQuery = true)
    List<RepositoryIdByName> findAllIdsByName();

    @Query(value = "SELECT id FROM cmp.repository WHERE name = :name AND repository_name IS NULL", nativeQuery = true)
    Optional<Long> findIdByName(@Param("name") String name);


    @Modifying
    @Transactional
    @Query(value = """
            INSERT INTO cmp.repository (name, lock_status)
            VALUES (:name, 'LOCKED')
            ON CONFLICT (name) WHERE repository_name IS NULL DO NOTHING
            """, nativeQuery = true)
    void insertIfNotExists(@Param("name") String name);

    @Modifying
    @Transactional
    @Query(value = """
                INSERT INTO cmp.repository (name, repository_url, lock_status, source, repository_name, created_at, updated_at)
                VALUES (:name, :url, :lockStatus, 'EAI', :repositoryName, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
                ON CONFLICT (name, repository_name) WHERE repository_name IS NOT NULL DO UPDATE
                SET repository_url = EXCLUDED.repository_url,
                    lock_status = EXCLUDED.lock_status,
                    source = 'EAI',
                    updated_at = CURRENT_TIMESTAMP
                """, nativeQuery = true)
    void upsertRepository(@Param("name") String name,
                          @Param("url") String url,
                          @Param("lockStatus") String lockStatus,
                          @Param("repositoryName") String repositoryName);

    /**
     * Promotes an existing repository row created by the Foreman import ({@code repository_name IS NULL})
     * to a row of the given EAI repository source. The row keeps its id, so existing server
     * assignments, favorites and AppService associations remain valid.
     * <p>
     * The update only applies if no EAI row with the same name exists yet. The first EAI import
     * for a repository therefore takes over the Foreman-created row, while additional repository
     * servers with the same repository name get their own rows afterwards.
     *
     * @return the number of updated rows (0 or 1)
     */
    @Modifying
    @Transactional
    @Query(value = """
                UPDATE cmp.repository
                SET repository_url = :url,
                    lock_status = :lockStatus,
                    source = 'EAI',
                    repository_name = :repositoryName,
                    updated_at = CURRENT_TIMESTAMP
                WHERE name = :name
                  AND repository_name IS NULL
                  AND source <> 'EAI'
                  AND NOT EXISTS (
                      SELECT 1 FROM cmp.repository eai
                      WHERE eai.name = :name AND eai.repository_name IS NOT NULL
                  )
                """, nativeQuery = true)
    int promoteOrphanedRepository(@Param("name") String name,
                                  @Param("url") String url,
                                  @Param("lockStatus") String lockStatus,
                                  @Param("repositoryName") String repositoryName);

    /**
     * Same as {@link #promoteOrphanedRepository(String, String, String, String)}, but keeps the
     * current lock status of the promoted row. Used by EAI imports that do not deliver a status.
     *
     * @return the number of updated rows (0 or 1)
     */
    @Modifying
    @Transactional
    @Query(value = """
                UPDATE cmp.repository
                SET repository_url = :url,
                    source = 'EAI',
                    repository_name = :repositoryName,
                    updated_at = CURRENT_TIMESTAMP
                WHERE name = :name
                  AND repository_name IS NULL
                  AND source <> 'EAI'
                  AND NOT EXISTS (
                      SELECT 1 FROM cmp.repository eai
                      WHERE eai.name = :name AND eai.repository_name IS NOT NULL
                  )
                """, nativeQuery = true)
    int promoteOrphanedRepositoryKeepingLockStatus(@Param("name") String name,
                                                   @Param("url") String url,
                                                   @Param("repositoryName") String repositoryName);

    @Modifying
    @Transactional
    @Query(value = """
                UPDATE cmp.repository
                SET lock_status = 'LOCKED',
                    repository_url = NULL,
                    updated_at = CURRENT_TIMESTAMP
                WHERE id = :id
                """, nativeQuery = true)
    void lockRepository(@Param("id") Long id);

    @Modifying
    @Transactional
    @Query(value = "DELETE FROM cmp.repository_assignment WHERE server_id = :serverId", nativeQuery = true)
    void deleteAssignmentsByServerId(@Param("serverId") Long serverId);

    /**
     * Removes all server assignments of the given repository rows. Used when a repository name
     * cannot be resolved uniquely because it exists on multiple repository servers.
     */
    @Modifying
    @Transactional
    @Query(value = "DELETE FROM cmp.repository_assignment WHERE repository_id IN (:repositoryIds)", nativeQuery = true)
    void deleteAssignmentsByRepositoryIds(@Param("repositoryIds") List<Long> repositoryIds);

    @Query(value = "SELECT EXISTS(SELECT 1 FROM cmp.repository_assignment WHERE server_id = :serverId)", nativeQuery = true)
    boolean existsAssignmentsByServerId(@Param("serverId") Long serverId);

    @Modifying
    @Transactional
    @Query(value = "DELETE FROM cmp.repository_assignment WHERE repository_id = :repositoryId AND server_id = :serverId", nativeQuery = true)
    void deleteAssignment(@Param("repositoryId") Long repositoryId, @Param("serverId") Long serverId);

    @Modifying
    @Transactional
    @Query(value = "INSERT INTO cmp.repository_assignment (repository_id, server_id) VALUES (:repositoryId, :serverId) ON CONFLICT DO NOTHING", nativeQuery = true)
    void insertAssignment(@Param("repositoryId") Long repositoryId, @Param("serverId") Long serverId);

    @Query(value = "SELECT EXISTS(SELECT 1 FROM cmp.repository_assignment WHERE repository_id = :repositoryId AND server_id = :serverId)", nativeQuery = true)
    boolean existsAssignment(@Param("repositoryId") Long repositoryId, @Param("serverId") Long serverId);

    /**
     * Marks a repository as managed by the Foreman import. Repositories of the repository EAI are
     * never re-classified.
     */
    @Modifying
    @Transactional
    @Query(value = """
            UPDATE cmp.repository
            SET source = 'FOREMAN',
                updated_at = CURRENT_TIMESTAMP
            WHERE id = :id
              AND source <> 'EAI'
            """, nativeQuery = true)
    void markRepositoryAsForeman(@Param("id") Long id);

    /**
     * Deletes a repository row. The source guard ensures that only repositories of the expected
     * origin are removed, so an import can never delete repositories of another import.
     * <p>
     * Assignments ({@code repository_assignment}), AppService associations
     * ({@code repository_has_appservices}) and favorites ({@code user_favorite_repository})
     * are removed by the {@code ON DELETE CASCADE} foreign keys of those tables.
     */
    @Modifying
    @Transactional
    @Query(value = """
            DELETE FROM cmp.repository
            WHERE id = :repositoryId
              AND source = :source
            """, nativeQuery = true)
    void deleteRepositoryByIdAndSource(@Param("repositoryId") Long repositoryId, @Param("source") String source);

    /**
     * Deletes a repository that is owned by a concrete EAI repository source. The repository_name
     * guard ensures that one EAI source can never delete repositories of another EAI source.
     */
    @Modifying
    @Transactional
    @Query(value = """
            DELETE FROM cmp.repository
            WHERE id = :repositoryId
              AND source = 'EAI'
              AND repository_name = :repositoryName
            """, nativeQuery = true)
    void deleteRepositoryByIdAndSourceAndRepositoryName(@Param("repositoryId") Long repositoryId,
                                                        @Param("repositoryName") String repositoryName);

    @Query(value = """
            SELECT r.name FROM cmp.repository r
            WHERE r.id IN (:repositoryIds)
              AND EXISTS (SELECT 1 FROM cmp.repository_assignment ra WHERE ra.repository_id = r.id)
            ORDER BY r.name
            """, nativeQuery = true)
    List<String> findMountedRepositoryNames(@Param("repositoryIds") List<Long> repositoryIds);

    @Modifying
    @Transactional
    @Query(value = """
            UPDATE cmp.repository
            SET snow_name = :snowName,
                snow_sys_id = :snowSysId,
                snow_sys_class = :snowSysClass,
                snow_last_discovered = :snowLastDiscovered,
                updated_at = CURRENT_TIMESTAMP
            WHERE id = :id
            """, nativeQuery = true)
    void updateSnowFields(@Param("id") Long id,
                          @Param("snowName") String snowName,
                          @Param("snowSysId") String snowSysId,
                          @Param("snowSysClass") String snowSysClass,
                          @Param("snowLastDiscovered") Instant snowLastDiscovered);

    @Modifying
    @Transactional
    @Query(value = """
            DELETE FROM cmp.repository_has_appservices ra
            WHERE ra.repository_id = :repositoryId
              AND ra.created_at < CURRENT_TIMESTAMP - make_interval(hours => CAST(:protectionHours AS integer))
            """, nativeQuery = true)
    void deleteAppServiceAssociationsOlderThan(@Param("repositoryId") Long repositoryId,
                                               @Param("protectionHours") int protectionHours);

    @Modifying
    @Transactional
    @Query(value = """
            DELETE FROM cmp.repository_has_appservices ra
            WHERE ra.repository_id = :repositoryId
              AND ra.appservice_id NOT IN (SELECT id FROM cmp.appservice WHERE number IN :numbers)
              AND ra.created_at < CURRENT_TIMESTAMP - make_interval(hours => CAST(:protectionHours AS integer))
            """, nativeQuery = true)
    void deleteObsoleteAppServiceAssociations(@Param("repositoryId") Long repositoryId,
                                              @Param("numbers") List<String> numbers,
                                              @Param("protectionHours") int protectionHours);

    @Query(value = """
            SELECT id FROM cmp.repository
            WHERE id IN (:repositoryIds)
              AND snow_last_discovered > CURRENT_TIMESTAMP - make_interval(hours => CAST(:protectionHours AS integer))
            """, nativeQuery = true)
    List<Long> findRecentlyDiscoveredIds(@Param("repositoryIds") List<Long> repositoryIds,
                                         @Param("protectionHours") int protectionHours);

    @Modifying
    @Transactional
    @Query(value = """
            INSERT INTO cmp.repository_has_appservices (repository_id, appservice_id)
            SELECT :repositoryId, id FROM cmp.appservice WHERE number IN :numbers
            ON CONFLICT DO NOTHING
            """, nativeQuery = true)
    void addAppServiceAssociations(@Param("repositoryId") Long repositoryId, @Param("numbers") List<String> numbers);

    @Query("SELECT DISTINCT r FROM Repository r LEFT JOIN FETCH r.appservices")
    List<Repository> findAllWithAppservices();

    @Query("SELECT DISTINCT r FROM Repository r LEFT JOIN FETCH r.appservices WHERE r.id = :id")
    Optional<Repository> findByIdWithAppservices(@Param("id") Long id);

    @Query("SELECT DISTINCT r FROM Repository r LEFT JOIN FETCH r.appservices WHERE r.name = :name")
    Optional<Repository> findByNameWithAppservices(@Param("name") String name);

    @Query("SELECT CASE WHEN EXISTS (" +
            "SELECT 1 FROM Repository r WHERE r.id = :id AND SIZE(r.appservices) = 1" +
            ") AND (:isAdmin = TRUE OR EXISTS (" +
            "SELECT 1 FROM Repository r " +
            "JOIN r.appservices a " +
            "JOIN a.changeGroup g " +
            "JOIN g.users u " +
            "WHERE r.id = :id AND u.username = :username" +
            ")) THEN TRUE ELSE FALSE END")
    Boolean canUserEditRepository(@Param("id") Long id, @Param("username") String username,
                                  @Param("isAdmin") boolean isAdmin);

    @Query(value = """
            SELECT
                r.id AS id,
                r.name AS name,
                r.lock_status AS "lockStatus",
                EXISTS (
                    SELECT 1 FROM cmp.user_favorite_repository ufa
                    JOIN cmp."user" u_fav ON ufa.user_id = u_fav.id
                    WHERE ufa.repositoryid = r.id AND u_fav.username = :username
                ) AS "isFavorite",
            """ + CAN_EDIT_EXPRESSION + """
            AS "canEdit",
            """ + APPSERVICE_COUNT_EXPRESSION + """
                AS "appserviceCount"
            FROM cmp.repository r
            WHERE (
                :isAdmin
                OR :isReadonly
                OR :hasLinuxRole
                OR :hasSecurityRole
                OR :hasOperatorRole
                OR EXISTS (
                    SELECT 1
                    FROM cmp.repository_has_appservices ra2
                             JOIN cmp.appservice a2 ON ra2.appservice_id = a2.id
                             JOIN cmp."group" g ON a2.change_group_id = g.id
                             JOIN cmp.group_membership gm ON g.id = gm.group_id
                             JOIN cmp.user u on gm.user_id = u.id
                    WHERE ra2.repository_id = r.id
                      AND u.username = :username
                )
            )
            AND (:search IS NULL OR :search = '' OR r.name ILIKE CONCAT('%', :search, '%'))
            AND (:favorites = FALSE OR EXISTS (
                SELECT 1 FROM cmp.user_favorite_repository ufa
                JOIN cmp."user" u_fav ON ufa.user_id = u_fav.id
                WHERE ufa.repositoryid = r.id AND u_fav.username = :username
            ))
            AND (:editableOnly = FALSE OR (""" + CAN_EDIT_EXPRESSION + """
            )
            )
            AND (""" + ENVIRONMENT_FILTER + """
            )
            AND (:attachableOnly = FALSE OR (""" + ATTACHABLE_FILTER + """
            ))
            ORDER BY
                CASE WHEN EXISTS (
                    SELECT 1 FROM cmp.user_favorite_repository ufa
                    JOIN cmp."user" u_fav ON ufa.user_id = u_fav.id
                    WHERE ufa.repositoryid = r.id AND u_fav.username = :username
                ) THEN 0 ELSE 1 END ASC,
                CASE WHEN :sortOrder = 'asc' THEN r.name END ASC,
                CASE WHEN :sortOrder = 'desc' THEN r.name END DESC
            """, countQuery = """
            SELECT COUNT(r.id)
            FROM cmp.repository r
            WHERE (
                :isAdmin
                OR :isReadonly
                OR :hasLinuxRole
                OR :hasSecurityRole
                OR :hasOperatorRole
                OR EXISTS (
                    SELECT 1
                    FROM cmp.repository_has_appservices ra2
                             JOIN cmp.appservice a2 ON ra2.appservice_id = a2.id
                             JOIN cmp."group" g ON a2.change_group_id = g.id
                             JOIN cmp.group_membership gm ON g.id = gm.group_id
                             JOIN cmp.user u on gm.user_id = u.id
                    WHERE ra2.repository_id = r.id
                      AND u.username = :username
                )
            )
            AND (:search IS NULL OR :search = '' OR r.name ILIKE CONCAT('%', :search, '%'))
            AND (:favorites = FALSE OR EXISTS (
                SELECT 1 FROM cmp.user_favorite_repository ufa
                JOIN cmp."user" u_fav ON ufa.user_id = u_fav.id
                WHERE ufa.repositoryid = r.id AND u_fav.username = :username
            ))
            AND (:editableOnly = FALSE OR (""" + CAN_EDIT_EXPRESSION + """
            )
            )
            AND (""" + ENVIRONMENT_FILTER + """
            )
            AND (:attachableOnly = FALSE OR (""" + ATTACHABLE_FILTER + """
                ))
            """, nativeQuery = true)
    Page<RepositoryListProjection> findVisibleRepositories(@Param("username") String username,
                                                           @Param("isAdmin") boolean isAdmin,
                                                           @Param("isReadonly") boolean isReadonly,
                                                           @Param("hasLinuxRole") boolean hasLinuxRole,
                                                           @Param("hasSecurityRole") boolean hasSecurityRole,
                                                           @Param("hasOperatorRole") boolean hasOperatorRole,
                                                           @Param("search") String search,
                                                           @Param("favorites") boolean favorites,
                                                           @Param("editableOnly") boolean editableOnly,
                                                           @Param("excludeProduction") boolean excludeProduction,
                                                           @Param("excludeTest") boolean excludeTest,
                                                           @Param("attachableOnly") boolean attachableOnly,
                                                           @Param("sortOrder") String sortOrder,
                                                           Pageable pageable);


    @Query(value = """
                SELECT EXISTS (
                    SELECT 1
                    FROM cmp.repository r
                    WHERE r.id = :id
                      AND (
                        :isAdmin
                        OR :isReadonly
                        OR :hasLinuxRole
                        OR :hasSecurityRole
                        OR :hasOperatorRole
                        OR EXISTS (
                            SELECT 1
                            FROM cmp.repository_has_appservices ra2
                                     JOIN cmp.appservice a2 ON ra2.appservice_id = a2.id
                                     JOIN cmp.group_membership gm ON a2.change_group_id = gm.group_id
                                     JOIN cmp."user" u ON gm.user_id = u.id
                            WHERE ra2.repository_id = r.id
                              AND u.username = :username
                        )
                      )
                )
            """, nativeQuery = true)
    boolean canUserViewRepository(@Param("id") Long id,
                                  @Param("username") String username,
                                  @Param("isAdmin") boolean isAdmin,
                                  @Param("isReadonly") boolean isReadonly,
                                  @Param("hasLinuxRole") boolean hasLinuxRole,
                                  @Param("hasSecurityRole") boolean hasSecurityRole,
                                  @Param("hasOperatorRole") boolean hasOperatorRole);

    @Query(value = """
                SELECT EXISTS (
                    SELECT 1 FROM cmp.user_favorite_repository ufr
                    JOIN cmp."user" u ON ufr.user_id = u.id
                    WHERE ufr.repositoryid = :repositoryId AND u.username = :username
                )
            """, nativeQuery = true)
    boolean isFavorite(@Param("repositoryId") Long repositoryId, @Param("username") String username);

    @Query(value = """
            SELECT
                r.id AS id,
                r.name AS name,
                r.lock_status AS "lockStatus",
                EXISTS (
                    SELECT 1 FROM cmp.user_favorite_repository ufa
                    JOIN cmp."user" u_fav ON ufa.user_id = u_fav.id
                    WHERE ufa.repositoryid = r.id AND u_fav.username = :username
                ) AS "isFavorite",
            """ + CAN_EDIT_EXPRESSION + """
            AS "canEdit",
            """ + APPSERVICE_COUNT_EXPRESSION + """
                AS "appserviceCount"
            FROM cmp.repository r
            JOIN cmp.repository_has_appservices rha ON rha.repository_id = r.id
            WHERE rha.appservice_id = :appserviceId
            AND (
                :isAdmin
                OR :isReadonly
                OR :hasLinuxRole
                OR :hasSecurityRole
                OR :hasOperatorRole
                OR EXISTS (
                    SELECT 1
                    FROM cmp.repository_has_appservices ra2
                             JOIN cmp.appservice a2 ON ra2.appservice_id = a2.id
                             JOIN cmp."group" g ON a2.change_group_id = g.id
                             JOIN cmp.group_membership gm ON g.id = gm.group_id
                             JOIN cmp.user u on gm.user_id = u.id
                    WHERE ra2.repository_id = r.id
                      AND u.username = :username
                )
            )
            ORDER BY LOWER(r.name)
            """, nativeQuery = true)
    List<RepositoryListProjection> findVisibleByAppserviceId(@Param("appserviceId") Long appserviceId,
                                                             @Param("username") String username,
                                                             @Param("isAdmin") boolean isAdmin,
                                                             @Param("isReadonly") boolean isReadonly,
                                                             @Param("hasLinuxRole") boolean hasLinuxRole,
                                                             @Param("hasSecurityRole") boolean hasSecurityRole,
                                                             @Param("hasOperatorRole") boolean hasOperatorRole);

    @Modifying
    @Query(value = """
                INSERT INTO cmp.user_favorite_repository (user_id, repositoryid)
                SELECT u.id, :repositoryId FROM cmp.user u WHERE u.username = :username
                ON CONFLICT DO NOTHING
            """, nativeQuery = true)
    void addRepositoryToFavorites(@Param("repositoryId") Long repositoryId, @Param("username") String username);

    @Modifying
    @Query(value = """
                DELETE FROM cmp.user_favorite_repository ufr
                WHERE ufr.repositoryid = :repositoryId
                  AND ufr.user_id = (SELECT u.id FROM cmp.user u WHERE u.username = :username)
            """, nativeQuery = true)
    void removeRepositoryFromFavorites(@Param("repositoryId") Long repositoryId, @Param("username") String username);
}
