-- Fixes the AWX web UI link of workflow jobs in cmp.awx_job.awx_template_link.
--
-- Before: https://awx.example.org/#/templates/job_template/3037/
-- After:  https://awx.example.org/#/templates/workflow_job_template/3037/details
--
-- Only workflow jobs are touched: for a job template the "job_template" route is
-- correct and must not be changed. The statement is idempotent, because it only
-- matches rows which still use the job template route.

UPDATE cmp.awx_job aj
SET awx_template_link = replace(
        replace(aj.awx_template_link, '/templates/job_template/', '/templates/workflow_job_template/'),
        '/details/details', '/details'
                        )
FROM cmp.job j
WHERE j.id = aj.job_id
  AND j.awx_template_type = 'workflow'
  AND aj.awx_template_link LIKE '%/templates/job_template/%';
