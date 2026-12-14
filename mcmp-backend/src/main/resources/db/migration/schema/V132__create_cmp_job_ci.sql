CREATE TABLE cmp.job_ci
(
    id                bigserial    PRIMARY KEY,
    version           bigint       NOT NULL DEFAULT 0,
    created_at        timestamptz  NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at        timestamptz  NOT NULL DEFAULT CURRENT_TIMESTAMP,

    job_id            bigint       NOT NULL,
    tagging_action    cmp.tagging_action NOT NULL,

    snow_name         text,
    snow_sys_id       text         NOT NULL,
    snow_sys_class    text,
    snow_link         text,

    tagging_status    cmp.tagging_status NOT NULL DEFAULT 'new',
    tagging_attempts  integer      NOT NULL DEFAULT 0,
    tagging_error     text,
    tagged_at         timestamptz,
    discovered_at     timestamptz,

    appservice_number text,

    CONSTRAINT fk_job_ci_job_id
        FOREIGN KEY (job_id) REFERENCES cmp.job (id) ON DELETE CASCADE,

    CONSTRAINT uq_job_ci_job_sys_id UNIQUE (job_id, snow_sys_id),
    CONSTRAINT ck_job_ci_tagging_attempts CHECK (tagging_attempts >= 0)
);

CREATE INDEX idx_job_ci_job_id         ON cmp.job_ci (job_id);
CREATE INDEX idx_job_ci_snow_sys_id    ON cmp.job_ci (snow_sys_id);
CREATE INDEX idx_job_ci_tagging_status ON cmp.job_ci (tagging_status);
CREATE INDEX idx_job_ci_appservice_number ON cmp.job_ci (appservice_number);