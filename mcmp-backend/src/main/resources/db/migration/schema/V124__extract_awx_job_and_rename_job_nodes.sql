SET client_encoding = 'UTF8';

ALTER TABLE cmp.action DROP COLUMN IF EXISTS server_installation;
ALTER TABLE cmp.action DROP COLUMN IF EXISTS quickdiscovery;

UPDATE cmp.job
SET tagging_action = 'SERVER'
WHERE tagging_action IS NULL
  AND (quickdiscovery IS TRUE OR server_installation IS TRUE);
ALTER TABLE cmp.job DROP COLUMN IF EXISTS server_installation;
ALTER TABLE cmp.job DROP COLUMN IF EXISTS quickdiscovery;

ALTER TABLE cmp.job
    ADD COLUMN IF NOT EXISTS tagging_error_counter INTEGER NOT NULL DEFAULT 0;

ALTER TABLE cmp.job
    ADD COLUMN IF NOT EXISTS awx_mcmp_label_id INTEGER;

ALTER TABLE cmp.job
    ADD COLUMN IF NOT EXISTS awx_mcmp_label_name TEXT;

ALTER TABLE cmp.job
    ADD COLUMN IF NOT EXISTS awx_mcmp_label_link TEXT;

CREATE UNIQUE INDEX IF NOT EXISTS idx_job_awx_mcmp_label_name
    ON cmp.job (awx_mcmp_label_name)
    WHERE awx_mcmp_label_name IS NOT NULL;

-- ==========================================================================
-- 1. Neue Tabelle cmp.awx_job (1:n zu cmp.job)
--    Enthält alle Werte, die von einem AWX-Job zurückkommen.
--    cmp.job.awx_status bleibt als Gesamtstatus in cmp.job erhalten.
-- ==========================================================================
CREATE TABLE cmp.awx_job
(
    id                       bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    version                  bigint                   DEFAULT 0 NOT NULL,
    created_at               timestamp with time zone DEFAULT CURRENT_TIMESTAMP(3),
    updated_at               timestamp with time zone DEFAULT CURRENT_TIMESTAMP(3),
    job_id                   bigint NOT NULL,

    awx_job_id               bigint,
    awx_job_link             text,
    awx_job_name             text,
    awx_job_status           awx_status               DEFAULT 'new'::awx_status NOT NULL,
    awx_job_failed           boolean,
    awx_job_return_completed boolean,
    awx_job_return_message   text,
    awx_job_return_data      text,
    awx_job_org              text,
    awx_job_error_message    text,
    awx_job_artifacts        text,
    awx_artifacts            text,
    awx_template_name        text,
    awx_template_link        text,
    awx_start_date           timestamp with time zone,
    awx_end_date             timestamp with time zone,
    awx_duration             interval GENERATED ALWAYS AS ((awx_end_date - awx_start_date)) STORED,
    awx_error                text,

    CONSTRAINT fk_awx_job_job_id FOREIGN KEY (job_id)
        REFERENCES cmp.job (id) ON DELETE CASCADE
);

ALTER TABLE cmp.awx_job OWNER TO cmp;

CREATE INDEX idx_awx_job_job_id     ON cmp.awx_job (job_id);
CREATE INDEX idx_awx_job_awx_job_id ON cmp.awx_job (awx_job_id);

-- ==========================================================================
-- 2. Bestandsdaten aus cmp.job nach cmp.awx_job überführen.
--    Historisch war die Beziehung 1:1 => pro Job entsteht genau ein Datensatz.
-- ==========================================================================
INSERT INTO cmp.awx_job (
    job_id,
    awx_job_id,
    awx_job_link,
    awx_job_name,
    awx_job_status,
    awx_job_failed,
    awx_job_return_completed,
    awx_job_return_message,
    awx_job_return_data,
    awx_job_org,
    awx_job_error_message,
    awx_job_artifacts,
    awx_artifacts,
    awx_template_name,
    awx_template_link,
    awx_start_date,
    awx_end_date,
    awx_error
)
SELECT
    id,
    awx_job_id,
    awx_job_link,
    awx_job_name,
    COALESCE(awx_job_status::awx_status, 'new'::awx_status),
    awx_job_failed,
    awx_job_return_completed,
    awx_job_return_message,
    awx_job_return_data,
    awx_job_org,
    awx_job_error_message,
    awx_job_artifacts,
    awx_artifacts,
    awx_template_name,
    awx_template_link,
    awx_start_date,
    awx_end_date,
    awx_error
FROM cmp.job;

-- ==========================================================================
-- 3. Alte AWX-Ergebnis-Spalten aus cmp.job entfernen.
--    awx_status bleibt als Gesamtstatus erhalten.
--    awx_duration (generiert) muss vor awx_start_date/awx_end_date weg.
-- ==========================================================================
ALTER TABLE cmp.job DROP COLUMN awx_duration;

DROP INDEX IF EXISTS idx_job_awx_job_id;

ALTER TABLE cmp.job DROP COLUMN IF EXISTS awx_job_id;
ALTER TABLE cmp.job DROP COLUMN IF EXISTS awx_job_link;
ALTER TABLE cmp.job DROP COLUMN IF EXISTS awx_job_name;
ALTER TABLE cmp.job DROP COLUMN IF EXISTS awx_job_status;
ALTER TABLE cmp.job DROP COLUMN IF EXISTS awx_job_failed;
ALTER TABLE cmp.job DROP COLUMN IF EXISTS awx_job_return_completed;
ALTER TABLE cmp.job DROP COLUMN IF EXISTS awx_job_return_message;
ALTER TABLE cmp.job DROP COLUMN IF EXISTS awx_job_return_data;
ALTER TABLE cmp.job DROP COLUMN IF EXISTS awx_job_org;
ALTER TABLE cmp.job DROP COLUMN IF EXISTS awx_job_error_message;
ALTER TABLE cmp.job DROP COLUMN IF EXISTS awx_job_artifacts;
ALTER TABLE cmp.job DROP COLUMN IF EXISTS awx_artifacts;
ALTER TABLE cmp.job DROP COLUMN IF EXISTS awx_template_name;
ALTER TABLE cmp.job DROP COLUMN IF EXISTS awx_template_link;
ALTER TABLE cmp.job DROP COLUMN IF EXISTS awx_start_date;
ALTER TABLE cmp.job DROP COLUMN IF EXISTS awx_end_date;
ALTER TABLE cmp.job DROP COLUMN IF EXISTS awx_error;

-- ==========================================================================
-- 4. job_nodes -> awx_nodes umbenennen und an awx_job (1:n) anhängen.
-- ==========================================================================
ALTER TABLE cmp.job_nodes RENAME TO awx_nodes;

ALTER TABLE cmp.awx_nodes ADD COLUMN IF NOT EXISTS awx_job_id bigint;

UPDATE cmp.awx_nodes n
SET awx_job_id = aj.id
FROM cmp.awx_job aj
WHERE aj.job_id = n.job_id;

-- Verwaiste Nodes (Job ohne übernommenen AWX-Job) sicherheitshalber entfernen
DELETE FROM cmp.awx_nodes WHERE awx_job_id IS NULL;

ALTER TABLE cmp.awx_nodes DROP COLUMN IF EXISTS job_id;
ALTER TABLE cmp.awx_nodes ALTER COLUMN awx_job_id SET NOT NULL;

ALTER TABLE cmp.awx_nodes
    ADD CONSTRAINT fk_awx_nodes_awx_job_id FOREIGN KEY (awx_job_id)
        REFERENCES cmp.awx_job (id) ON DELETE CASCADE;

ALTER INDEX cmp.idx_job_nodes_job_awx_id RENAME TO idx_awx_nodes_job_awx_id;

CREATE INDEX idx_awx_nodes_awx_job_id_id ON cmp.awx_nodes (awx_job_id, id);