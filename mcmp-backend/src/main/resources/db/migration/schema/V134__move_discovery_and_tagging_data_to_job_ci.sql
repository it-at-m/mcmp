DO $$ BEGIN
    CREATE TYPE cmp.discovery_status AS ENUM (
        'new',
        'successful',
        'failed',
        'skipped',
        'waiting_for_incident_resolution'
        );
EXCEPTION
    WHEN duplicate_object THEN NULL;
END $$;

ALTER TABLE cmp.job_ci
    ADD COLUMN discovery_status   cmp.discovery_status DEFAULT 'new'::cmp.discovery_status NOT NULL,
    ADD COLUMN discovery_attempts integer DEFAULT 0 NOT NULL,
    ADD COLUMN discovery_error    text;

ALTER TABLE cmp.job_ci
    ADD CONSTRAINT ck_job_ci_discovery_attempts CHECK (discovery_attempts >= 0);

INSERT INTO cmp.job_ci
(job_id, tagging_action, snow_name, snow_sys_id, snow_sys_class,
 tagging_status, tagging_attempts, discovered_at, discovery_status)
SELECT j.id,
       COALESCE(j.tagging_action, 'SERVER'::cmp.tagging_action),
       j.quickdiscovery_ci_name,
       j.quickdiscovery_ci_sysid,
       'cmdb_ci_server',
       CASE j.tagging_status
           WHEN 'successful'::cmp.tagging_status THEN 'successful'::cmp.tagging_status
           WHEN 'failed'::cmp.tagging_status THEN 'failed'::cmp.tagging_status
           WHEN 'waiting'::cmp.tagging_status THEN 'waiting'::cmp.tagging_status
           WHEN 'waiting_for_incident_resolution'::cmp.tagging_status THEN 'waiting_for_incident_resolution'::cmp.tagging_status
           WHEN 'incident_failed'::cmp.tagging_status THEN 'incident_failed'::cmp.tagging_status
           WHEN 'skipped'::cmp.tagging_status THEN 'skipped'::cmp.tagging_status
           WHEN 'error'::cmp.tagging_status THEN 'error'::cmp.tagging_status
           WHEN 'canceled'::cmp.tagging_status THEN 'canceled'::cmp.tagging_status
           ELSE 'new'::cmp.tagging_status
           END,
       0,
       j.updated_at,
       CASE
           WHEN j.quickdiscovery_status = 'successful'::cmp.quickdiscovery_status
               THEN 'successful'::cmp.discovery_status
           WHEN j.quickdiscovery_status IN
                ('failed'::cmp.quickdiscovery_status,
                 'error'::cmp.quickdiscovery_status,
                 'canceled'::cmp.quickdiscovery_status)
               THEN 'failed'::cmp.discovery_status
           ELSE 'new'::cmp.discovery_status
           END
FROM cmp.job j
WHERE j.quickdiscovery_ci_sysid IS NOT NULL
  AND btrim(j.quickdiscovery_ci_sysid) <> ''
  AND NOT EXISTS (
    SELECT 1
    FROM cmp.job_ci jc
    WHERE jc.job_id = j.id
      AND jc.snow_sys_id = j.quickdiscovery_ci_sysid
);

UPDATE cmp.job_ci jc
SET tagging_attempts = j.tagging_error_counter
FROM cmp.job j
WHERE jc.job_id = j.id
  AND j.tagging_error_counter > 0
  AND jc.tagging_status IN
      ('new'::cmp.tagging_status, 'failed'::cmp.tagging_status,
       'waiting'::cmp.tagging_status,
       'waiting_for_incident_resolution'::cmp.tagging_status);

-- Fehlertext nur übernehmen, wenn die CI-Zeile selbst noch keinen hat
UPDATE cmp.job_ci jc
SET tagging_error = j.tagging_error
FROM cmp.job j
WHERE jc.job_id = j.id
  AND j.tagging_error IS NOT NULL
  AND btrim(j.tagging_error) <> ''
  AND (jc.tagging_error IS NULL OR btrim(jc.tagging_error) = '')
  AND jc.tagging_status IN
      ('new'::cmp.tagging_status, 'failed'::cmp.tagging_status,
       'waiting'::cmp.tagging_status,
       'waiting_for_incident_resolution'::cmp.tagging_status);

UPDATE cmp.job_ci jc
SET discovery_attempts = j.quickdiscovery_error_counter
FROM cmp.job j
WHERE jc.job_id = j.id
  AND j.quickdiscovery_error_counter > 0
  AND jc.discovery_status IN
      ('new'::cmp.discovery_status, 'failed'::cmp.discovery_status,
       'waiting_for_incident_resolution'::cmp.discovery_status);

UPDATE cmp.job_ci jc
SET discovery_error  = j.quickdiscovery_error,
    discovery_status = 'failed'::cmp.discovery_status
FROM cmp.job j
WHERE jc.job_id = j.id
  AND j.quickdiscovery_error IS NOT NULL
  AND btrim(j.quickdiscovery_error) <> ''
  AND (jc.discovery_error IS NULL OR btrim(jc.discovery_error) = '')
  AND jc.discovery_status IN
      ('new'::cmp.discovery_status, 'failed'::cmp.discovery_status,
       'waiting_for_incident_resolution'::cmp.discovery_status);

ALTER TABLE cmp.job
    DROP COLUMN quickdiscovery_error,
    DROP COLUMN quickdiscovery_ci_sysid,
    DROP COLUMN quickdiscovery_ci_name,
    DROP COLUMN quickdiscovery_error_counter,
    DROP COLUMN tagging_error,
    DROP COLUMN tagging_error_counter;