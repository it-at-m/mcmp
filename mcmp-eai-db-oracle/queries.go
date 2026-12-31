package main

import (
	base "github.com/it-at-m/mcmp/mcmp-eai-db-base/pkg/processor"
)

const (
	// sqlPDBList enumerates the PDBs of the container the session is connected
	// to. con_id 1 is CDB$ROOT and con_id 2 is PDB$SEED, so both are excluded.
	// GUID is stable across the whole RAC cluster and used to deduplicate PDBs
	// that are reported by more than one discovery entry.
	sqlPDBList = `
SELECT name, open_mode, restricted, guid
FROM v$pdbs
WHERE con_id > 2
ORDER BY name
`

	// sqlDatabaseType detects whether the database is a RAC database.
	sqlDatabaseType = `
SELECT database_type
FROM v$instance
`

	// sqlClusterInstances lists the instances and their hosts of a RAC database.
	sqlClusterInstances = `
SELECT instance_number, instance_name, host_name
FROM gv$instance
ORDER BY instance_number
`

	// sqlDatabaseInfo provides the stable database identifier (name + DBID).
	sqlDatabaseInfo = `
SELECT inst_id, dbid, name
FROM gv$database
ORDER BY inst_id
`

	sqlSizeDB = `
select sum(bytes) db_size_b from (select bytes from dba_data_files union all select bytes from dba_temp_files)
`

	sqlSizeSGA = `
SELECT sum(value) sga_b FROM gv$sga
`

	sqlSizePGA = `
SELECT sum(value) pga_b FROM gv$pgastat WHERE name='maximum PGA allocated'
`

	sqlOptionsDB = `
SELECT comp_name FROM dba_registry WHERE comp_id in ('ORDIM','SDO','CONTEXT','JAVAVM','RAC') AND status!='OPTION OFF' ORDER BY 1
`

	sqlConnectionsMax = `
SELECT sum(value) max_conn FROM gv$parameter WHERE name='processes'
`
	sqlConnectionsActive = `
SELECT inst_id, -- hidden
       sid, -- hidden
       serial#, -- hidden
	   username,
	   machine, -- db client
	   status,
	   last_call_et -- in status since (sec)
FROM gv$session 
WHERE type!='BACKGROUND' AND username!='C##MCMP'
ORDER by 3,4,5,6
`

	sqlInstances = `
SELECT sys_context('USERENV', 'CON_NAME')                              AS pdb_name,
       CASE WHEN i.database_type='RAC' THEN 'RAC' ELSE i.host_name END AS host_name,
       nls.value                                                       AS characterset,
       to_char(i.startup_time, 'YYYY-MM-DD HH24:MI:SS')                AS startup_time,
       i.database_type -- hidden
FROM   v$instance i, v$nls_parameters nls
WHERE  nls.parameter='NLS_CHARACTERSET'
`

	sqlUsers = `
SELECT u.username                                          AS user_name,
       CASE
           WHEN u.profile LIKE '%LHM_APP%'  THEN 'Application'
           WHEN u.profile LIKE '%LHM_USER%' THEN 'End User'
           ELSE 'General'
           END                                                 AS profile,
       u.account_status                                    AS account_status,
       TO_CHAR(u.last_login, 'YYYY-MM-DD HH24:MI:SS')      AS last_login,
       LISTAGG(s.tablespace_name, ', ' ON OVERFLOW TRUNCATE)
               WITHIN GROUP (ORDER BY s.tablespace_name)       AS tablespaces
FROM   dba_users u
           LEFT JOIN (SELECT owner, tablespace_name
                      FROM   dba_segments
                      GROUP  BY owner, tablespace_name) s
                     ON u.username = s.owner
WHERE  u.common = 'NO'
  AND  u.profile LIKE '%LHM_APP%'
GROUP  BY u.username,
          u.profile,
          u.account_status,
          u.last_login
ORDER  BY u.username
`

	sqlTablespaces = `
SELECT r.tablespace_name,
       DECODE(r.contents, 'PERMANENT', 'Persistent Data', 'Temporary Data') AS tablespace_type,
       SUM(r.bytes)                                                         AS data_used_in_b,
       SUM(r.maxbytes)                                                      AS data_max_in_b
FROM   (SELECT t.tablespace_name,
               t.contents,
               SUM(ds.bytes) AS bytes,
               SUM(DECODE(dd.maxbytes, 0, dd.bytes, dd.maxbytes)) AS maxbytes
        FROM   dba_tablespaces t
                   LEFT JOIN dba_data_files dd
                             ON t.tablespace_name = dd.tablespace_name
                   LEFT JOIN dba_segments ds
                             ON t.tablespace_name = ds.tablespace_name
        GROUP  BY t.tablespace_name, t.contents
        UNION
        /* TEMP has no active bytes */
        SELECT t.tablespace_name,
               t.contents,
               0 AS bytes,
               SUM(DECODE(dt.maxbytes, 0, dt.bytes, dt.maxbytes)) AS maxbytes
        FROM   dba_tablespaces t
                   LEFT JOIN dba_temp_files dt
                             ON t.tablespace_name = dt.tablespace_name
        GROUP  BY t.tablespace_name, t.contents) r
GROUP  BY r.tablespace_name,
          r.contents
ORDER  BY r.tablespace_name
`

	sqlBackups = `
select start_time,
       case when backup_type like '%D%' or backup_type like '%I%' then 'FULL' else 'ARCH' end backup_type,
	   tag,
	   keep_until,
	   db_size_mb,
	   bu_size_mb,
	   duration_min
from (
  SELECT min(sd.start_time) start_time,
  	   LISTAGG(sd.backup_type, '' ON OVERFLOW TRUNCATE)
                 WITHIN GROUP (ORDER BY sd.backup_type) backup_type,
         p.tag,
         min(sd.keep_until) keep_until,
         round(sum(sd.original_input_bytes)/1024/1024) DB_SIZE_MB,
         round(sum(sd.output_bytes)/1024/1024) BU_SIZE_MB,
         ceil(sum(sd.elapsed_seconds)/60) duration_min
  FROM V$BACKUP_SET_DETAILS sd
  join v$backup_piece p
    on sd.set_stamp = p.set_stamp and sd.set_count=p.set_count
  where sd.keep_until is not null and p.tag like 'RP_%' 
  group by p.tag)
where start_time>sysdate-4
ORDER BY start_time desc
`
)

var oracleQueries = []base.NamedQuery{
	{Name: "size_db", SQL: sqlSizeDB},
	{Name: "size_sga", SQL: sqlSizeSGA},
	{Name: "size_pga", SQL: sqlSizePGA},
	{Name: "options_db", SQL: sqlOptionsDB},
	{Name: "connections_max", SQL: sqlConnectionsMax},
	{Name: "connections_active", SQL: sqlConnectionsActive},
	{Name: "instances", SQL: sqlInstances},
	{Name: "users", SQL: sqlUsers},
	{Name: "tablespaces", SQL: sqlTablespaces},
	{Name: "backups", SQL: sqlBackups},
}
