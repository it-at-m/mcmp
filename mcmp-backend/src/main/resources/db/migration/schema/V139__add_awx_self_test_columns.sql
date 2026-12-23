ALTER TABLE cmp.config_awx
    ADD COLUMN mcmp_awx_organization_id integer,
    ADD COLUMN self_test_workflow_template_id integer,
    ADD COLUMN self_test_enabled boolean DEFAULT false NOT NULL;