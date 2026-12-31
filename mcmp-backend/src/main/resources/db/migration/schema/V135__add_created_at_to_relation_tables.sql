ALTER TABLE cmp.kubernetes_namespace_has_appservices
    ALTER COLUMN created_at SET DEFAULT CURRENT_TIMESTAMP(3);

ALTER TABLE cmp.lb_virtual_server_ci_has_appservices
    ALTER COLUMN created_at SET DEFAULT CURRENT_TIMESTAMP(3);

ALTER TABLE cmp.lb_virtual_server_has_appservices
    ALTER COLUMN created_at SET DEFAULT CURRENT_TIMESTAMP(3);

ALTER TABLE cmp.repository_has_appservices
    ALTER COLUMN created_at SET DEFAULT CURRENT_TIMESTAMP(3);

ALTER TABLE cmp.ontap_cifs_share_has_appservices
    ADD COLUMN IF NOT EXISTS created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP(3);

ALTER TABLE cmp.ontap_qtree_has_appservices
    ADD COLUMN IF NOT EXISTS created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP(3);

ALTER TABLE cmp.ontap_volume_has_appservices
    ADD COLUMN IF NOT EXISTS created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP(3);

ALTER TABLE cmp.storagegrid_accounts_has_appservices
    ADD COLUMN IF NOT EXISTS created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP(3);

ALTER TABLE cmp.storagegrid_buckets_has_appservices
    ADD COLUMN IF NOT EXISTS created_at timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP(3);

ALTER TABLE cmp.server_assignment
    ALTER COLUMN created_at TYPE timestamp with time zone
        USING created_at::timestamp with time zone,
    ALTER COLUMN created_at SET DEFAULT CURRENT_TIMESTAMP(3),
    ALTER COLUMN created_at SET NOT NULL;