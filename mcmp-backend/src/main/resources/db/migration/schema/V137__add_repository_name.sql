ALTER TABLE cmp.repository
    ADD COLUMN repository_name varchar;

COMMENT ON COLUMN cmp.repository.repository_name IS
    'Identifier of the repository source (EAI RepoExport.repositoryName) that owns this repository';

-- 'name' is no longer globally unique: the repository EAI distinguishes multiple sources.
-- EAI repositories are unique per (name, repository_name), while repositories without
-- repository_name (FOREMAN, UNKNOWN) keep 'name' as their unique key.
DO $$
    DECLARE
        con_name      text;
        idx_name      text;
        name_attnum   smallint;
    BEGIN
        SELECT attnum INTO name_attnum
        FROM pg_attribute
        WHERE attrelid = 'cmp.repository'::regclass
          AND attname = 'name';

        -- Drop a UNIQUE constraint on name (created via DDL/JPA unique=true).
        SELECT c.conname INTO con_name
        FROM pg_constraint c
        WHERE c.conrelid = 'cmp.repository'::regclass
          AND c.contype = 'u'
          AND c.conkey = ARRAY[name_attnum]
        LIMIT 1;
        IF con_name IS NOT NULL THEN
            EXECUTE format('ALTER TABLE cmp.repository DROP CONSTRAINT %I', con_name);
        END IF;

        -- Drop a plain unique index on name only, in case there is no constraint.
        SELECT i.relname INTO idx_name
        FROM pg_index pi
                 JOIN pg_class t ON t.oid = pi.indrelid
                 JOIN pg_namespace n ON n.oid = t.relnamespace
                 JOIN pg_class i ON i.oid = pi.indexrelid
        WHERE n.nspname = 'cmp'
          AND t.relname = 'repository'
          AND pi.indisunique
          AND pi.indpred IS NULL
          AND pi.indexprs IS NULL
          AND array_length(pi.indkey, 1) = 1
          AND pi.indkey[0] = name_attnum
        LIMIT 1;
        IF idx_name IS NOT NULL THEN
            EXECUTE format('DROP INDEX cmp.%I', idx_name);
        END IF;
    END $$;

-- FOREMAN/UNKNOWN repositories (repository_name IS NULL) stay unique by name.
CREATE UNIQUE INDEX uq_repository_name_null
    ON cmp.repository (name)
    WHERE repository_name IS NULL;

-- EAI repositories are unique per (name, repository_name).
CREATE UNIQUE INDEX uq_repository_name_source
    ON cmp.repository (name, repository_name)
    WHERE repository_name IS NOT NULL;