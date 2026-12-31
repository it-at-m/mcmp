SET client_encoding = 'UTF8';

ALTER TABLE cmp.repository
    ADD COLUMN source varchar(32) NOT NULL DEFAULT 'UNKNOWN';

UPDATE cmp.repository
SET source = 'EAI'
WHERE snow_sys_id IS NOT NULL
   OR snow_name IS NOT NULL
   OR snow_sys_class IS NOT NULL;

ALTER TABLE cmp.repository
    ADD CONSTRAINT chk_repository_source
        CHECK (source IN ('UNKNOWN', 'FOREMAN', 'EAI'));

COMMENT ON COLUMN cmp.repository.source IS
    'Origin of the repository: FOREMAN = managed by Foreman import, EAI = imported from ServiceNow package repositories, UNKNOWN = not yet classified';