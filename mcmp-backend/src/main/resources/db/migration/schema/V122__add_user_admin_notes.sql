SET client_encoding = 'UTF8';

ALTER TABLE cmp."user"
    ADD COLUMN admin_notes TEXT;
