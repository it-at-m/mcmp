alter table cmp.config_awx
    add column max_jobs_per_minute       integer default 20 not null,
    add column capacity_greediness_pct   integer default 80 not null,
    add column synthetic_per_job_capacity integer default 10 not null;

alter table cmp.config_awx
    add constraint chk_config_awx_max_jobs_per_minute
        check (max_jobs_per_minute between 1 and 1000),
    add constraint chk_config_awx_capacity_greediness_pct
        check (capacity_greediness_pct between 1 and 100),
    add constraint chk_config_awx_synthetic_per_job_capacity
        check (synthetic_per_job_capacity between 1 and 100);

alter table cmp.config_snow
    add column max_jobs_per_minute integer default 20 not null;

alter table cmp.config_snow
    add constraint chk_config_snow_max_jobs_per_minute
        check (max_jobs_per_minute between 1 and 1000);