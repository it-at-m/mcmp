package main

import (
	base "github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/processor"
)

const (
	sqlVersion = `
SELECT 
    current_setting('server_version')
`

	sqlCharacter = `
SELECT 
    datname, 
    datctype 
FROM pg_database 
WHERE 
    datname NOT IN ('postgres', 'template0', 'template1', 'repmgr') 
ORDER BY datname
`

	sqlStartTime = `
SELECT 
    pg_postmaster_start_time()::timestamp(0)
`

	sqlActiveLogins = `
SELECT 
    rolname 
from pg_roles 
WHERE 
    rolcanlogin = true AND 
    rolname NOT IN ('postgres', 'mon', 'mcmp', 'repmgr', 'pgbouncer', 'replicator', 'networker') AND 
    rolname not in (
    	SELECT 
    	    r1.rolname 
    	FROM pg_auth_members am 
    	JOIN pg_roles r1 ON am.member = r1.oid 
    	JOIN pg_roles r2 ON am.roleid = r2.oid 
    	WHERE 
    	    r2.rolname = 'admin'
    ) 
ORDER BY rolname
`

	sqlLoginPrivileges = `
SELECT type, database, user_name, address, auth_method
FROM pg_hba_file_rules
WHERE auth_method NOT IN ('peer', 'pam', 'trust')
  AND NOT (user_name @> ARRAY['postgres', 'mon', 'mcmp', 'repmgr', 'pgbouncer', 'replicator', 'networker']::text[])
  AND type != 'local'
`

	sqlExtensions = `
SELECT 
    extname, 
    extversion 
FROM pg_catalog.pg_extension 
ORDER BY extname 
`
)

var postgresQueries = []base.NamedQuery{
	{Name: "version", SQL: sqlVersion},
	{Name: "charset", SQL: sqlCharacter},
	{Name: "start_time", SQL: sqlStartTime},
	{Name: "active_logins", SQL: sqlActiveLogins},
	{Name: "login_privileges", SQL: sqlLoginPrivileges},
	{Name: "extensions", SQL: sqlExtensions},
}
