-- Adds a waiting state for the discovery phase. It is used when a CI cannot be
-- created/updated yet because the source object has not been imported into the
-- MCMP database by the responsible EAI (e.g. cmp.repository via mcmp-eai-repo or
-- cmp.lb_virtual_server via mcmp-eai-loadbalancer).
--
-- This state is intentionally not forced through the discovery error retry
-- counter, so the job waits (and retries) until the import caught up.

ALTER TYPE cmp.job_status ADD VALUE IF NOT EXISTS 'waiting_for_data_import';
ALTER TYPE cmp.quickdiscovery_status ADD VALUE IF NOT EXISTS 'waiting_for_data_import';