SET client_encoding = 'UTF8';

ALTER TABLE cmp.action
    ADD COLUMN IF NOT EXISTS action_deactivation_reason text;
