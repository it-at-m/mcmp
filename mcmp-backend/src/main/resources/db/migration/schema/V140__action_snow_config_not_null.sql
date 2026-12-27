UPDATE cmp.action
SET snow_id = (SELECT id
               FROM cmp.config_snow
               WHERE is_default = true
                 AND enabled = true
               LIMIT 1)
WHERE snow_id IS NULL;

UPDATE cmp.action
SET snow_id = (SELECT id
               FROM cmp.config_snow
               WHERE enabled = true
               ORDER BY id
               LIMIT 1)
WHERE snow_id IS NULL
  AND (SELECT count(*) FROM cmp.config_snow WHERE enabled = true) = 1;

DO
$$
    BEGIN
        IF EXISTS (SELECT 1 FROM cmp.action WHERE snow_id IS NULL) THEN
            RAISE EXCEPTION 'Migration V140 aborted: % action(s) have no snow_id. Create/activate a ServiceNow configuration and assign it manually before migrating.',
                    (SELECT count(*) FROM cmp.action WHERE snow_id IS NULL);
        END IF;
    END
$$;

ALTER TABLE cmp.action
    ALTER COLUMN snow_id SET NOT NULL;
