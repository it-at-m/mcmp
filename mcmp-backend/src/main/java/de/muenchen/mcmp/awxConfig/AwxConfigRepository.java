package de.muenchen.mcmp.awxConfig;

import jakarta.transaction.Transactional;
import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Modifying;
import org.springframework.data.jpa.repository.Query;
import org.springframework.data.repository.query.Param;

public interface AwxConfigRepository extends JpaRepository<AwxConfig, Long> {
    @Modifying
    @Transactional
    @Query(value = """
             INSERT INTO config_awx (
               api_description,
               api_username,
               api_password_encrypted,
               api_endpoint,
               enabled,
               max_jobs_per_minute,
               capacity_greediness_pct,
               synthetic_per_job_capacity,
               mcmp_awx_organization_id,
               self_test_template_id,
               self_test_template_type,
               self_test_enabled,
               created_at,
               updated_at
            ) VALUES (
               :description,
               :username,
               pgp_sym_encrypt(:password, :key),
               :endpoint,
               :enabled,
               :maxJobsPerMinute,
               :capacityGreedinessPct,
               :syntheticPerJobCapacity,
               CAST(:mcmpAwxOrganizationId AS integer),
               CAST(:selfTestTemplateId AS integer),
               CAST(:selfTestTemplateType AS cmp.awx_template_type),
               :selfTestEnabled,
               CURRENT_TIMESTAMP,
               CURRENT_TIMESTAMP
             )
            """, nativeQuery = true)
    void insertConfig(
            @Param("description") String description,
            @Param("username") String username,
            @Param("password") String password,
            @Param("key") String key,
            @Param("endpoint") String endpoint,
            @Param("enabled") boolean enabled,
            @Param("maxJobsPerMinute") int maxJobsPerMinute,
            @Param("capacityGreedinessPct") int capacityGreedinessPct,
            @Param("syntheticPerJobCapacity") int syntheticPerJobCapacity,
            @Param("mcmpAwxOrganizationId") Integer mcmpAwxOrganizationId,
            @Param("selfTestTemplateId") Integer selfTestTemplateId,
            @Param("selfTestTemplateType") String selfTestTemplateType,
            @Param("selfTestEnabled") boolean selfTestEnabled
    );

    @Modifying(clearAutomatically = true)
    @Transactional
    @Query(value = """
            UPDATE config_awx
                SET api_password_encrypted = pgp_sym_encrypt(:password, :key),
                    updated_at = CURRENT_TIMESTAMP,
                    version = version + 1
                WHERE id = :id
            """, nativeQuery = true)
    void updatePassword(
            @Param("id") Long id,
            @Param("password") String password,
            @Param("key") String key
    );

    @Query(value = """
            SELECT id, api_description, api_username,
            pgp_sym_decrypt(api_password_encrypted, :key) AS api_password,
            api_endpoint,
            enabled,
            max_jobs_per_minute,
            capacity_greediness_pct,
            synthetic_per_job_capacity,
            mcmp_awx_organization_id,
            self_test_template_id,
            self_test_template_type::text AS self_test_template_type,
            self_test_enabled
            FROM cmp.config_awx
            WHERE id = :id
            """, nativeQuery = true)
    AwxConfigWithDecryptedPassword findByIdDecrypted(@Param("id") Long id, @Param("key") String key);
}


