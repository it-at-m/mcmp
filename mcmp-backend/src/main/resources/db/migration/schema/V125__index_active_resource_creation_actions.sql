SET client_encoding = 'UTF8';

CREATE INDEX idx_job_active_creation_action_name
    ON cmp.job (action_identifier, hostname, kubernetes_cluster_id)
    WHERE status NOT IN ('successful', 'failed', 'error', 'canceled', 'rejected');
