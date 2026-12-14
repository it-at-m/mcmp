-- The ServiceNow import has to distinguish freshly created associations from stale ones.
-- The import reads all data before writing it back, so a tagging that happened while the
-- import was still running is not part of the payload. Without a creation timestamp the
-- cleanup logic could not tell the two cases apart and reverted such taggings.
--
-- Only the association tables that are protected by SnowService are extended here.
-- cmp.server_assignment already has a created_at column (see V007).

ALTER TABLE cmp.repository_has_appservices
    ADD COLUMN IF NOT EXISTS created_at timestamptz NOT NULL DEFAULT now();

CREATE INDEX IF NOT EXISTS idx_repository_has_appservices_created_at
    ON cmp.repository_has_appservices (repository_id, created_at);

ALTER TABLE cmp.lb_virtual_server_has_appservices
    ADD COLUMN IF NOT EXISTS created_at timestamptz NOT NULL DEFAULT now();

CREATE INDEX IF NOT EXISTS idx_lb_virtual_server_has_appservices_created_at
    ON cmp.lb_virtual_server_has_appservices (lb_virtual_server_id, created_at);

ALTER TABLE cmp.lb_virtual_server_ci_has_appservices
    ADD COLUMN IF NOT EXISTS created_at timestamptz NOT NULL DEFAULT now();

CREATE INDEX IF NOT EXISTS idx_lb_virtual_server_ci_has_appservices_created_at
    ON cmp.lb_virtual_server_ci_has_appservices (lb_virtual_server_ci_id, created_at);

ALTER TABLE cmp.kubernetes_namespace_has_appservices
    ADD COLUMN IF NOT EXISTS created_at timestamptz NOT NULL DEFAULT now();

CREATE INDEX IF NOT EXISTS idx_kubernetes_namespace_has_appservices_created_at
    ON cmp.kubernetes_namespace_has_appservices (kubernetes_namespace_id, created_at);