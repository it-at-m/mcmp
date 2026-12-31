package main

import (
	base "github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/processor"
)

const (
	sqlVersion = `
SELECT 
    @@VERSION
`

	sqlCharacter = `
SELECT 
    DATABASEPROPERTYEX(DB_NAME(), 'Collation')
`

	sqlStartTime = `
SELECT 
    sqlserver_start_time 
FROM sys.dm_os_sys_info
`

	sqlActiveLogins = `
SELECT 
    name
FROM sys.server_principals 
WHERE 
  type_desc IN ('WINDOWS_LOGIN', 'WINDOWS_GROUP', 'SQL_LOGIN') AND 
  name NOT IN ('sa', 'checkmk', 'MONNAGIOS', 'MCMP', 'MUENCHEN\srv-l-mg-sql-admins-1', 'MUENCHEN\srv-l-mg-server-admins') AND 
  name NOT LIKE '##MS%' AND 
  name NOT LIKE 'NT-AUTORI%' AND 
  name NOT LIKE 'NT SERVICE%'
`

	sqlExtensions = `
SELECT 
    servicename
FROM sys.dm_server_services
`

	sqlbackups = `
SELECT 
    CASE bs.type 
        WHEN 'D' THEN 'Vollsicherung (Full)' 
        WHEN 'I' THEN 'Differenziell (Differential)' 
        WHEN 'L' THEN 'Transaktionsprotokoll (Log)' 
    END AS [Sicherungstyp], 
	MAX(bs.backup_finish_date) AS [Letzte_Sicherung], 
	bmf.physical_device_name AS [Pfad_zum_Backup] 
FROM msdb.dbo.backupset bs 
JOIN msdb.dbo.backupmediafamily bmf ON bs.media_set_id = bmf.media_set_id 
WHERE bs.database_name = 'model' 
GROUP BY 
    bs.database_name, 
    bs.type, 
    bmf.physical_device_name 
ORDER BY Letzte_Sicherung DESC
`
)

var mssqlQueries = []base.NamedQuery{
	{Name: "version", SQL: sqlVersion},
	{Name: "charset", SQL: sqlCharacter},
	{Name: "start_time", SQL: sqlStartTime},
	{Name: "active_logins", SQL: sqlActiveLogins},
	{Name: "extensions", SQL: sqlExtensions},
	{Name: "backups", SQL: sqlbackups},
}
