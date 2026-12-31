package main

import (
	base "github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/processor"
)

const (
	sqlVersion = `
select 
	@@version
`

	sqlCharacter = `
SELECT 
	@@character_set_server
`

	sqlStartTime = `
SELECT 
    NOW() - INTERVAL VARIABLE_VALUE SECOND AS server_start_time 
FROM performance_schema.global_status
WHERE 
  VARIABLE_NAME = 'Uptime'
`

	sqlLoginPrivileges = `
SELECT 
    user,
    host 
FROM mysql.user 
WHERE 
    user NOT IN ('PUBLIC', 'mon', 'dbm', 'mydba', 'mysql', 'root', 'logrotate') AND 
    user NOT LIKE 'mcmp%' AND 
    user NOT LIKE '%.sys' AND 
    user NOT LIKE 'mysql.%'
`

	sqlDatabases = `
SELECT 
    db 
FROM mysql.db 
WHERE 
    db NOT IN ('mysql', 'sys', 'performance_schema') 
GROUP BY 1;
`
)

var mariadbQueries = []base.NamedQuery{
	{Name: "version", SQL: sqlVersion},
	{Name: "charset", SQL: sqlCharacter},
	{Name: "start_time", SQL: sqlStartTime},
	{Name: "login_privileges", SQL: sqlLoginPrivileges},
	{Name: "databases", SQL: sqlDatabases},
}
