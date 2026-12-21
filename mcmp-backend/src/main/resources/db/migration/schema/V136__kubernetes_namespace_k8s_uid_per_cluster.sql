ALTER TABLE cmp.kubernetes_namespace
    DROP CONSTRAINT IF EXISTS kubernetes_namespace_k8s_uid_key;

ALTER TABLE cmp.kubernetes_namespace
    ADD CONSTRAINT kubernetes_namespace_cluster_k8s_uid_key
        UNIQUE (cluster_id, k8s_uid);

ALTER TABLE cmp.kubernetes_namespace
    ALTER COLUMN created_at      TYPE timestamp with time zone USING created_at      AT TIME ZONE 'UTC',
    ALTER COLUMN created_at      SET DEFAULT CURRENT_TIMESTAMP(3),
    ALTER COLUMN updated_at      TYPE timestamp with time zone USING updated_at      AT TIME ZONE 'UTC',
    ALTER COLUMN updated_at      SET DEFAULT CURRENT_TIMESTAMP(3),
    ALTER COLUMN last_discovered TYPE timestamp with time zone USING last_discovered AT TIME ZONE 'Europe/Berlin',
    ALTER COLUMN last_discovered SET DEFAULT CURRENT_TIMESTAMP(3);

ALTER TABLE cmp.kubernetes_cluster
    ALTER COLUMN created_at      TYPE timestamp with time zone USING created_at      AT TIME ZONE 'UTC',
    ALTER COLUMN created_at      SET DEFAULT CURRENT_TIMESTAMP(3),
    ALTER COLUMN updated_at      TYPE timestamp with time zone USING updated_at      AT TIME ZONE 'UTC',
    ALTER COLUMN updated_at      SET DEFAULT CURRENT_TIMESTAMP(3),
    ALTER COLUMN last_discovered TYPE timestamp with time zone USING last_discovered AT TIME ZONE 'Europe/Berlin',
    ALTER COLUMN last_discovered SET DEFAULT CURRENT_TIMESTAMP(3);

ALTER TABLE cmp.database_instance
    ALTER COLUMN created_at           TYPE timestamp with time zone USING created_at           AT TIME ZONE 'UTC',
    ALTER COLUMN created_at           SET DEFAULT CURRENT_TIMESTAMP(3),
    ALTER COLUMN updated_at           TYPE timestamp with time zone USING updated_at           AT TIME ZONE 'UTC',
    ALTER COLUMN updated_at           SET DEFAULT CURRENT_TIMESTAMP(3),
    ALTER COLUMN snow_last_discovered TYPE timestamp with time zone USING snow_last_discovered AT TIME ZONE 'Europe/Berlin';

ALTER TABLE cmp.database_pdb_instance
    ALTER COLUMN created_at           TYPE timestamp with time zone USING created_at           AT TIME ZONE 'UTC',
    ALTER COLUMN created_at           SET DEFAULT CURRENT_TIMESTAMP(3),
    ALTER COLUMN updated_at           TYPE timestamp with time zone USING updated_at           AT TIME ZONE 'UTC',
    ALTER COLUMN updated_at           SET DEFAULT CURRENT_TIMESTAMP(3),
    ALTER COLUMN snow_last_discovered TYPE timestamp with time zone USING snow_last_discovered AT TIME ZONE 'Europe/Berlin';