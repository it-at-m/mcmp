ALTER TABLE cmp.job_incident
    ADD COLUMN IF NOT EXISTS awx_job_id bigint;

COMMENT ON COLUMN cmp.job_incident.awx_job_id IS
    'cmp.awx_job record which caused this incident (only set for source_type = ''awx''). Used to detect whether a new AWX job was started after the incident was resolved.';

ALTER TABLE cmp.job_incident
    DROP CONSTRAINT IF EXISTS fk_job_incident_awx_job_id;

ALTER TABLE cmp.job_incident
    ADD CONSTRAINT fk_job_incident_awx_job_id
        FOREIGN KEY (awx_job_id) REFERENCES cmp.awx_job (id)
            ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_job_incident_job_id_source_type
    ON cmp.job_incident (job_id, source_type);

DROP INDEX IF EXISTS cmp.idx_job_incident_job_id;

CREATE INDEX IF NOT EXISTS idx_job_incident_awx_job_id
    ON cmp.job_incident (awx_job_id);