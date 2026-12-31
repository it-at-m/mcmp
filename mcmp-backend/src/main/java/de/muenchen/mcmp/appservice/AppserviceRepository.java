package de.muenchen.mcmp.appservice;

import org.springframework.data.domain.Page;
import org.springframework.data.domain.Pageable;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;

import java.util.List;

public interface AppserviceRepository extends JpaRepository<Appservice, Long> {

    // Gemeinsame Sichtbarkeitsregel für die Detailansicht und Links im Green-IT-Vergleich.
    // Die Abfrage erwartet den Alias "a" für den Anwendungsservice.
    String DETAIL_VISIBILITY = """
        (
            :isAdmin OR :isReadonly OR :hasSecurityRole OR :hasOperatorRole OR :hasNetworkRole
            OR EXISTS (
                SELECT 1 FROM cmp."group" g
                JOIN cmp.group_membership gm ON g.id = gm.group_id
                JOIN cmp."user" u ON gm.user_id = u.id
                WHERE g.id = a.change_group_id AND u.username = :username
            )
        )
        """;

    // Entspricht der maximal möglichen Einsparung in AppServiceDetailsGreenIT.vue.
    // Ausgeschaltete Server werden vollständig und sonst nur kleinere Empfehlungen gezählt.
    @Query(value = """
        SELECT CASE WHEN """ + DETAIL_VISIBILITY + """
               THEN a.id ELSE NULL END AS id,
               a.name AS name,
               EXISTS (
                   SELECT 1 FROM cmp.user_favorite_appservice ufa
                   JOIN cmp."user" u ON u.id = ufa.user_id
                   WHERE ufa.appservice_id = a.id AND u.username = :username
               ) AS "favorite",
               BOOL_AND(COALESCE(s.power_state = 'poweredOff', FALSE)) AS "onlyPoweredOff",
               SUM(COALESCE(s.num_cpu, 0)) AS "totalCpu",
               SUM(COALESCE(s.memory_mb, 0)) AS "totalRamMb",
               SUM(CASE
                   WHEN s.power_state = 'poweredOff' THEN COALESCE(s.num_cpu, 0)
                   WHEN s.num_cpu_recommended > 0 AND s.num_cpu_recommended < s.num_cpu
                       THEN s.num_cpu - s.num_cpu_recommended
                   ELSE 0
               END) AS "savedCpu",
               SUM(CASE
                   WHEN s.power_state = 'poweredOff' THEN COALESCE(s.memory_mb, 0)
                   WHEN s.memory_mb_recommended > 0 AND s.memory_mb_recommended < s.memory_mb
                       THEN s.memory_mb - s.memory_mb_recommended
                   ELSE 0
               END) AS "savedRamMb"
        FROM cmp.appservice a
        JOIN cmp.server_assignment sa ON sa.appservice_id = a.id
        JOIN cmp.server s ON s.id = sa.server_id
        GROUP BY a.id, a.name
        """, nativeQuery = true)
    List<AppserviceGreenItStatistics> findGreenItStatistics(@Param("username") String username,
                                                            @Param("isAdmin") boolean isAdmin,
                                                            @Param("isReadonly") boolean isReadonly,
                                                            @Param("hasSecurityRole") boolean hasSecurityRole,
                                                            @Param("hasOperatorRole") boolean hasOperatorRole,
                                                            @Param("hasNetworkRole") boolean hasNetworkRole);

    @Query(value = """
    SELECT
        a.id AS id,
        a.name AS name,
        a.environment AS environment,
        EXISTS (
            SELECT 1
            FROM cmp.server_assignment sa
            JOIN cmp.server s ON sa.server_id = s.id
            WHERE sa.appservice_id = a.id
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
                    SELECT 1 FROM cmp.group_membership gm
                    JOIN cmp."user" u ON gm.user_id = u.id
                    WHERE gm.group_id = a.change_group_id AND u.username = :username
                )
            )
        ) AS has_servers,
        EXISTS (
            SELECT 1 FROM cmp.user_favorite_appservice ufa
            JOIN cmp."user" u_fav ON ufa.user_id = u_fav.id
            WHERE ufa.appservice_id = a.id AND u_fav.username = :username
        ) AS "isFavorite"
    FROM cmp.appservice a
    WHERE (
        :isAdmin
        OR :isReadonly
        OR :hasLinuxRole
        OR :hasWindowsRole
        OR :hasOracleRole
        OR :hasNonOracleRole
        OR :hasSecurityRole
        OR :hasOperatorRole
        OR :hasNetworkRole
        OR EXISTS (
            SELECT 1
            FROM cmp.appservice a2
            JOIN cmp."group" g2 ON a2.change_group_id = g2.id
            JOIN cmp.group_membership gm2 ON g2.id = gm2.group_id
            JOIN cmp."user" u2 ON gm2.user_id = u2.id
            WHERE a2.id = a.id AND u2.username = :username
        )
    )
    AND (
        :search IS NULL
        OR :search = ''
        OR lower(a.name) LIKE ALL (CAST(:terms AS text[]))
        OR lower(a.number) LIKE ALL (CAST(:terms AS text[]))
    )
    AND (:favorites = FALSE OR EXISTS (
        SELECT 1 FROM cmp.user_favorite_appservice ufa
        JOIN cmp."user" u_fav ON ufa.user_id = u_fav.id
        WHERE ufa.appservice_id = a.id AND u_fav.username = :username
    ))
    ORDER BY
        CASE WHEN EXISTS (
            SELECT 1 FROM cmp.user_favorite_appservice ufa
            JOIN cmp."user" u_fav ON ufa.user_id = u_fav.id
            WHERE ufa.appservice_id = a.id AND u_fav.username = :username
        ) THEN 0 ELSE 1 END ASC,
        CASE WHEN :sortOrder = 'asc' THEN a.name END ASC,
        CASE WHEN :sortOrder = 'desc' THEN a.name END DESC;
    """, countQuery = """
        SELECT COUNT(a.id)
        FROM cmp.appservice a
        WHERE (
            :isAdmin
            OR :isReadonly
            OR :hasLinuxRole
            OR :hasWindowsRole
            OR :hasOracleRole
            OR :hasNonOracleRole
            OR :hasSecurityRole
            OR :hasOperatorRole
            OR :hasNetworkRole
            OR EXISTS (
                SELECT 1
                FROM cmp.appservice a2
                JOIN cmp."group" g2 ON a2.change_group_id = g2.id
                JOIN cmp.group_membership gm2 ON g2.id = gm2.group_id
                JOIN cmp."user" u2 ON gm2.user_id = u2.id
                WHERE a2.id = a.id AND u2.username = :username
            )
        )
        AND (
            :search IS NULL
            OR :search = ''
            OR lower(a.name) LIKE ALL (CAST(:terms AS text[]))
            OR lower(a.number) LIKE ALL (CAST(:terms AS text[]))
        )
        AND (:favorites = FALSE OR EXISTS (
            SELECT 1 FROM cmp.user_favorite_appservice ufa
            JOIN cmp."user" u_fav ON ufa.user_id = u_fav.id
            WHERE ufa.appservice_id = a.id AND u_fav.username = :username
        ))
    """, nativeQuery = true)
    Page<AppserviceList> findVisibleAppservices(@Param("username") String username,
                                                @Param("isAdmin") boolean isAdmin,
                                                @Param("isReadonly") boolean isReadonly,
                                                @Param("hasLinuxRole") boolean hasLinuxRole,
                                                @Param("hasWindowsRole") boolean hasWindowsRole,
                                                @Param("hasOracleRole") boolean hasOracleRole,
                                                @Param("hasNonOracleRole") boolean hasNonOracleRole,
                                                @Param("hasSecurityRole") boolean hasSecurityRole,
                                                @Param("hasOperatorRole") boolean hasOperatorRole,
                                                @Param("hasNetworkRole") boolean hasNetworkRole,
                                                @Param("search") String search,
                                                @Param("terms") String[] terms,
                                                @Param("favorites") boolean favorites,
                                                @Param("sortOrder") String sortOrder,
                                                Pageable pageable);

    @Modifying
    @Query(value = """
        INSERT INTO cmp.user_favorite_appservice (user_id, appservice_id)
        SELECT u.id, :appserviceId FROM cmp."user" u WHERE u.username = :username
        ON CONFLICT DO NOTHING
    """, nativeQuery = true)
    void addAppserviceToFavorites(@Param("appserviceId") Long appserviceId, @Param("username") String username);

    @Modifying
    @Query(value = """
        DELETE FROM cmp.user_favorite_appservice ufa
        WHERE ufa.appservice_id = :appserviceId
          AND ufa.user_id = (SELECT u.id FROM cmp."user" u WHERE u.username = :username)
    """, nativeQuery = true)
    void removeAppserviceFromFavorites(@Param("appserviceId") Long appserviceId, @Param("username") String username);

    @Query(value = """
             SELECT a.*
             FROM cmp.appservice a
             WHERE a.id = :id
               AND """ + DETAIL_VISIBILITY + """
             LIMIT 1
            """, nativeQuery = true)
    Appservice findVisibleAppserviceById(@Param("username") String username,
                                         @Param("isAdmin") boolean isAdmin,
                                         @Param("isReadonly") boolean isReadonly,
                                         @Param("hasSecurityRole") boolean hasSecurityRole,
                                         @Param("hasOperatorRole") boolean hasOperatorRole,
                                         @Param("hasNetworkRole") boolean hasNetworkRole,
                                         @Param("id") Long id);

    @Query(value = """
        SELECT DISTINCT a.id AS id, a.name AS name, a.sys_id AS sys_id
        FROM cmp.appservice a
        INNER JOIN cmp.server_assignment sa ON a.id = sa.appservice_id
        WHERE sa.server_id = :serverId
        ORDER BY a.name
        """, nativeQuery = true)
    List<AppserviceNameAndSysId> findAppservicesByServerId(@Param("serverId") Long serverId);

    Appservice findBySysId(String sysId);

    Appservice findByNumber(String number);

    @Query(value = """
        SELECT EXISTS (
            SELECT 1
            FROM cmp.appservice a
            LEFT JOIN cmp."group" g ON a.change_group_id = g.id
            LEFT JOIN cmp.group_membership gm ON g.id = gm.group_id
            LEFT JOIN cmp."user" u ON gm.user_id = u.id
            WHERE a.id = :appserviceId
              AND (
                :isAdmin
                OR :hasLinuxRole
                OR :hasWindowsRole
                OR :hasOracleRole
                OR :hasNonOracleRole
                OR :hasSecurityRole
                OR :hasOperatorRole
                OR :hasNetworkRole
                OR u.username = :username
              )
        )
        """, nativeQuery = true)
    Boolean canUserEditAppservice(@Param("username") String username,
                                  @Param("isAdmin") boolean isAdmin,
                                  @Param("hasLinuxRole") boolean hasLinuxRole,
                                  @Param("hasWindowsRole") boolean hasWindowsRole,
                                  @Param("hasOracleRole") boolean hasOracleRole,
                                  @Param("hasNonOracleRole") boolean hasNonOracleRole,
                                  @Param("hasSecurityRole") boolean hasSecurityRole,
                                  @Param("hasOperatorRole") boolean hasOperatorRole,
                                  @Param("hasNetworkRole") boolean hasNetworkRole,
                                  @Param("appserviceId") Long appserviceId);
}
