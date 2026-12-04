CREATE TYPE cmp.change_close_status AS ENUM (
    'not_closed',
    'successful',
    'failed',
    'canceled',
    'rejected',
    'skipped',
    'unknown'
    );

ALTER TABLE cmp.job
    ADD COLUMN IF NOT EXISTS change_close_status cmp.change_close_status
        NOT NULL DEFAULT 'not_closed';

UPDATE cmp.job
SET change_close_status =
    CASE
        WHEN job.change_required = false THEN 'skipped'::cmp.change_close_status
        WHEN change_status = 'approved' AND status = 'successful' THEN 'successful'::cmp.change_close_status
        WHEN change_status = 'approved' AND status IN ('failed',
                                                       'error',
                                                       'rejected',
                                                       'incident_failed',
                                                       'quickdiscovery_failed',
                                                       'tagging_failed') THEN 'failed'::cmp.change_close_status
        WHEN change_status = 'approved' AND status = 'waiting_for_incident_resolution' THEN 'not_closed'::cmp.change_close_status
        WHEN change_status = 'canceled' THEN 'canceled'::cmp.change_close_status
        WHEN change_status = 'failed' THEN 'failed'::cmp.change_close_status
        WHEN change_status = 'rejected' THEN 'rejected'::cmp.change_close_status
        WHEN change_status = 'skipped' THEN 'skipped'::cmp.change_close_status
        WHEN change_status = 'new' and job.change_required = true THEN 'failed'::cmp.change_close_status
        WHEN status = 'canceled' THEN 'canceled'::cmp.change_close_status
        ELSE 'not_closed'::cmp.change_close_status
    END;
