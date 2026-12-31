package de.muenchen.mcmp.server;

import de.muenchen.mcmp.TestConstants;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.data.jpa.repository.Query;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.namedparam.MapSqlParameterSource;
import org.springframework.jdbc.core.namedparam.NamedParameterJdbcTemplate;
import org.springframework.jdbc.datasource.DriverManagerDataSource;
import org.testcontainers.junit.jupiter.Container;
import org.testcontainers.junit.jupiter.Testcontainers;
import org.testcontainers.postgresql.PostgreSQLContainer;

import static org.junit.jupiter.api.Assertions.*;

@Testcontainers(disabledWithoutDocker = true)
class ServerSnapshotPermissionQueryTest {
    @Container
    private static final PostgreSQLContainer postgres = new PostgreSQLContainer(TestConstants.TESTCONTAINERS_POSTGRES_IMAGE);
    private static JdbcTemplate jdbc;
    private static NamedParameterJdbcTemplate namedJdbc;
    private static String query;

    @BeforeAll
    static void createSchema() throws Exception {
        final var dataSource = new DriverManagerDataSource(postgres.getJdbcUrl(), postgres.getUsername(), postgres.getPassword());
        jdbc = new JdbcTemplate(dataSource);
        namedJdbc = new NamedParameterJdbcTemplate(dataSource);
        jdbc.execute("CREATE SCHEMA cmp");
        jdbc.execute("CREATE TABLE cmp.server (id BIGINT PRIMARY KEY, locked BOOLEAN, role_linux BOOLEAN, role_windows BOOLEAN, role_oracle BOOLEAN, role_non_oracle BOOLEAN)");
        jdbc.execute("CREATE TABLE cmp.server_assignment (server_id BIGINT, appservice_id BIGINT)");
        jdbc.execute("CREATE TABLE cmp.appservice (id BIGINT, change_group_id BIGINT)");
        jdbc.execute("CREATE TABLE cmp.\"group\" (id BIGINT)");
        jdbc.execute("CREATE TABLE cmp.group_membership (group_id BIGINT, user_id BIGINT)");
        jdbc.execute("CREATE TABLE cmp.\"user\" (id BIGINT, username TEXT)");
        query = ServerRepository.class.getMethod("canUserEditServer", Long.class, String.class,
                boolean.class, boolean.class, boolean.class, boolean.class, boolean.class, boolean.class, boolean.class)
                .getAnnotation(Query.class).value();
    }

    @BeforeEach
    void resetData() {
        jdbc.update("DELETE FROM cmp.server_assignment");
        jdbc.update("DELETE FROM cmp.server");
        jdbc.update("INSERT INTO cmp.server VALUES (1, false, false, true, false, false)");
    }

    private boolean allowed(boolean storageSnapshot, boolean windows, boolean maintenance) {
        final var params = new MapSqlParameterSource()
                .addValue("serverId", 1L).addValue("username", "tester")
                .addValue("isAdmin", false).addValue("hasLinuxRole", false)
                .addValue("hasWindowsRole", windows).addValue("hasOracleRole", false)
                .addValue("hasNonOracleRole", false).addValue("hasStorageSnapshotRole", storageSnapshot)
                .addValue("isMaintenanceMode", maintenance);
        return Boolean.TRUE.equals(namedJdbc.queryForObject(query, params, Boolean.class));
    }

    @Test
    void storageSnapshotAndWindowsRoleAllowZeroOrMultipleAssignments() {
        assertTrue(allowed(true, false, false));
        assertFalse(allowed(false, false, false));
        assertTrue(allowed(false, true, false));

        jdbc.update("INSERT INTO cmp.server_assignment VALUES (1, 10), (1, 11)");
        assertTrue(allowed(true, false, false));
        assertFalse(allowed(false, false, false));
        assertTrue(allowed(false, true, false));
    }

    @Test
    void storageSnapshotStillRespectsLocksAndMaintenance() {
        assertFalse(allowed(true, false, true));
        jdbc.update("UPDATE cmp.server SET locked = true WHERE id = 1");
        assertFalse(allowed(true, false, false));
    }
}
