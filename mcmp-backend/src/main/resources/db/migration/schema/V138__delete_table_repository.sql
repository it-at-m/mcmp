DELETE FROM cmp.repository;

CREATE UNIQUE INDEX IF NOT EXISTS uq_repository_snow_sys_id
    ON cmp.repository (snow_sys_id)
    WHERE snow_sys_id IS NOT NULL;