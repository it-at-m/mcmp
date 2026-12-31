-- The enum type cmp.awx_template_type already exists and is used by action.awx_template_type.

-- Rename the self-test template id column.
ALTER TABLE cmp.config_awx
    RENAME COLUMN self_test_workflow_template_id TO self_test_template_id;

-- Add the AWX template type for the self-test template.
ALTER TABLE cmp.config_awx
    ADD COLUMN self_test_template_type cmp.awx_template_type;

-- All existing entries default to a job template (also covers rows without a configured
-- self-test), so the column can be made NOT NULL without leaving legacy rows behind.
UPDATE cmp.config_awx
SET self_test_template_type = 'template'
WHERE self_test_template_type IS NULL;

ALTER TABLE cmp.config_awx
    ALTER COLUMN self_test_template_type SET DEFAULT 'template';

ALTER TABLE cmp.config_awx
    ALTER COLUMN self_test_template_type SET NOT NULL;