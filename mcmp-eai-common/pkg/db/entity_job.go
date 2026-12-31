package db

import (
	"time"
)

type Job struct {
	ID                         int64                `gorm:"column:id;primaryKey;autoIncrement" json:"id"`
	Version                    int64                `gorm:"column:version;default:0" json:"version"`
	CreatedAt                  time.Time            `gorm:"column:created_at;default:CURRENT_TIMESTAMP" json:"created_at"`
	UpdatedAt                  time.Time            `gorm:"column:updated_at;default:CURRENT_TIMESTAMP" json:"updated_at"`
	Status                     JobStatus            `gorm:"column:status;not null;default:'new'" json:"status"`
	Title                      *string              `gorm:"column:title" json:"title"`
	Description                *string              `gorm:"column:description;type:text" json:"description"`
	ActionIdentifier           string               `gorm:"column:action_identifier;type:text;not null" json:"action_identifier"`
	ActionTitle                *string              `gorm:"column:action_title;type:text" json:"action_title"`
	ActionDescription          *string              `gorm:"column:action_description;type:text" json:"action_description"`
	ActionErrorTitle           *string              `gorm:"column:action_error_title;type:text" json:"action_error_title"`
	ActionErrorDescription     *string              `gorm:"column:action_error_description;type:text" json:"action_error_description"`
	ActionExecutionTitle       *string              `gorm:"column:action_execution_title;type:text" json:"action_execution_title"`
	ActionExecutionDescription *string              `gorm:"column:action_execution_description;type:text" json:"action_execution_description"`
	ActionSuccessTitle         *string              `gorm:"column:action_success_title;type:text" json:"action_success_title"`
	ActionSuccessDescription   *string              `gorm:"column:action_success_description;type:text" json:"action_success_description"`
	ChangeRequired             bool                 `gorm:"column:change_required;not null;default:true" json:"change_required"`
	ChangeType                 *string              `gorm:"column:change_type" json:"change_type"`
	ChangeTemplate             *string              `gorm:"column:change_template" json:"change_template"`
	ChangeStartDate            *time.Time           `gorm:"column:change_start_date" json:"change_start_date"`
	ChangeEndDate              *time.Time           `gorm:"column:change_end_date" json:"change_end_date"`
	ChangeStatus               ChangeStatus         `gorm:"column:change_status;not null;default:'new'" json:"change_status"`
	ChangeCloseStatus          ChangeCloseStatus    `gorm:"column:change_close_status;not null;default:'not_closed'" json:"change_close_status"`
	ChangeAction               *string              `gorm:"column:change_action;type:text" json:"change_action"`
	ChangeNumber               *string              `gorm:"column:change_number;type:text" json:"change_number"`
	ChangeSysId                *string              `gorm:"column:change_sys_id;type:text" json:"change_sys_id"`
	ChangeLink                 *string              `gorm:"column:change_link;type:text" json:"change_link"`
	ChangeError                *string              `gorm:"column:change_error;type:text" json:"change_error"`
	ChangeErrorCounter         int                  `gorm:"column:change_error_counter;not null;default:0" json:"change_error_counter"`
	ChangeJustification        *string              `gorm:"column:change_justification;type:text" json:"change_justification"`
	ChangeImplementationPlan   *string              `gorm:"column:change_implementation_plan;type:text" json:"change_implementation_plan"`
	ChangeRiskImpactAnalysis   *string              `gorm:"column:change_risk_impact_analysis;type:text" json:"change_risk_impact_analysis"`
	ChangeBackoutPlan          *string              `gorm:"column:change_backout_plan;type:text" json:"change_backout_plan"`
	AwxJobEnabled              bool                 `gorm:"column:awx_job_enabled;not null;default:true" json:"awx_job_enabled"`
	AwxTemplateType            AwxTemplateType      `gorm:"column:awx_template_type;not null" json:"awx_template_type"`
	AwxTemplateID              *int64               `gorm:"column:awx_template_id" json:"awx_template_id"`
	AwxInventoryID             *int32               `gorm:"column:awx_inventory_id" json:"awx_inventory_id"`
	AwxCredentials             *string              `gorm:"column:awx_credentials" json:"awx_credentials"`
	AwxJobType                 *string              `gorm:"column:awx_job_type" json:"awx_job_type"`
	AwxLimit                   *string              `gorm:"column:awx_limit" json:"awx_limit"`
	AwxJobTags                 *string              `gorm:"column:awx_job_tags" json:"awx_job_tags"`
	AwxSkipTags                *string              `gorm:"column:awx_skip_tags" json:"awx_skip_tags"`
	AwxExtraVars               *string              `gorm:"column:awx_extra_vars;type:text" json:"awx_extra_vars"`
	AwxSCMBranch               *string              `gorm:"column:awx_scm_branch" json:"awx_scm_branch"`
	AwxVerbosity               *int                 `gorm:"column:awx_verbosity" json:"awx_verbosity"`
	AwxTimeout                 *int                 `gorm:"column:awx_timeout" json:"awx_timeout"`
	AwxForks                   *int                 `gorm:"column:awx_forks" json:"awx_forks"`
	AwxJobSliceCount           *int                 `gorm:"column:awx_job_slice_count" json:"awx_job_slice_count"`
	AwxExecutionEnvironment    *int                 `gorm:"column:awx_execution_environment" json:"awx_execution_environment"`
	AwxInstanceGroups          *string              `gorm:"column:awx_instance_groups" json:"awx_instance_groups"`
	AwxLabels                  *string              `gorm:"column:awx_labels" json:"awx_labels"`
	AwxEstimatedRuntime        *int                 `gorm:"column:awx_estimated_runtime" json:"awx_estimated_runtime"`
	AwxVariables               *string              `gorm:"column:awx_variables;type:text" json:"awx_variables"`
	AwxStatus                  AwxStatus            `gorm:"column:awx_status;not null;default:'new'" json:"awx_status"`
	AwxNextStatusCheck         *time.Time           `gorm:"column:awx_next_status_check" json:"awx_next_status_check"`
	AwxMcmpLabelId             *int32               `gorm:"column:awx_mcmp_label_id" json:"awx_mcmp_label_id"`
	AwxMcmpLabelName           *string              `gorm:"column:awx_mcmp_label_name;type:text" json:"awx_mcmp_label_name"`
	AwxMcmpLabelLink           *string              `gorm:"column:awx_mcmp_label_link;type:text" json:"awx_mcmp_label_link"`
	QuickDiscoveryStatus       QuickdiscoveryStatus `gorm:"column:quickdiscovery_status;not null;default:'new'" json:"quickdiscovery_status"`
	TaggingStatus              TaggingStatus        `gorm:"column:tagging_status;not null;default:'new'" json:"tagging_status"`
	TaggingAction              *TaggingAction       `gorm:"column:tagging_action" json:"tagging_action"`
	Hostname                   *string              `gorm:"column:hostname;type:text" json:"hostname"`
	IP                         *string              `gorm:"column:ip;type:text" json:"ip"`
	Notification               bool                 `gorm:"column:notification;not null;default:false" json:"notification"`
	AwxJobs                    []AwxJob             `gorm:"foreignKey:JobID" json:"awx_jobs,omitempty"`
	JobEndDate                 *time.Time           `gorm:"column:job_end_date" json:"job_end_date"`
	NonPostgres                bool                 `gorm:"column:non_postgres;not null;default:false" json:"non_postgres"`
	NonPostgresJustification   *string              `gorm:"column:non_postgres_justification;type:text" json:"non_postgres_justification"`
	NonPostgresEmailStatus     EmailStatus          `gorm:"column:non_postgres_email_status;not null;default:'new'" json:"non_postgres_email_status"`
	NonOSS                     bool                 `gorm:"column:non_oss;not null;default:false" json:"non_oss"`
	TargetDatabaseType         *string              `gorm:"column:target_database_type" json:"target_database_type"`
	IsLowPriority              bool                 `gorm:"column:is_low_priority;not null;default:false" json:"is_low_priority"`
	JobDuration                *string              `gorm:"column:job_duration;->;type:interval" json:"job_duration"`
	CreateIncidents            bool                 `gorm:"column:create_incidents;default:true" json:"create_incidents"`

	SnowID *int64     `gorm:"column:snow_id;constraint:fk_snow_id,OnDelete:SET NULL" json:"snow_id"`
	Snow   ConfigSnow `gorm:"foreignKey:SnowID" json:"snow"`

	AwxID *int64    `gorm:"column:awx_id;constraint:fk_awx_id,OnDelete:SET NULL" json:"awx_id"`
	Awx   ConfigAwx `gorm:"foreignKey:AwxID" json:"awx"`

	UserID *int64 `gorm:"column:user_id;constraint:fk_user_id,OnDelete:SET NULL" json:"user_id"`
	User   *User  `gorm:"foreignKey:UserID" json:"user,omitempty"`

	ServerID *int64  `gorm:"column:server_id;constraint:fk_server_id,OnDelete:SET NULL" json:"server_id"`
	Server   *Server `gorm:"foreignKey:ServerID" json:"server,omitempty"`

	AppserviceID *int64      `gorm:"column:appservice_id;constraint:fk_appservice_id,OnDelete:SET NULL" json:"appservice_id"`
	Appservice   *Appservice `gorm:"foreignKey:AppserviceID" json:"appservice,omitempty"`

	LbVirtualServerID *int64           `gorm:"column:lb_virtual_server_id;constraint:fk_lb_virtual_server_id,OnDelete:SET NULL" json:"lb_virtual_server_id"`
	LbVirtualServer   *LbVirtualServer `gorm:"foreignKey:LbVirtualServerID" json:"lb_virtual_server,omitempty"`

	OntapVolumeID *int64       `gorm:"column:ontap_volume_id;constraint:fk_ontap_volume_id,OnDelete:SET NULL" json:"ontap_volume_id"`
	OntapVolume   *OntapVolume `gorm:"foreignKey:OntapVolumeID" json:"ontap_volume,omitempty"`

	OntapQtreeID *int64      `gorm:"column:ontap_qtree_id;constraint:fk_ontap_qtree_id,OnDelete:SET NULL" json:"ontap_qtree_id"`
	OntapQtree   *OntapQtree `gorm:"foreignKey:OntapQtreeID" json:"ontap_qtree,omitempty"`

	StoragegridBucketID *int64             `gorm:"column:storagegrid_bucket_id;constraint:fk_storagegrid_bucket_id,OnDelete:SET NULL" json:"storagegrid_bucket_id"`
	StoragegridBucket   *StoragegridBucket `gorm:"foreignKey:StoragegridBucketID" json:"storagegrid_bucket,omitempty"`

	KubernetesNamespaceID *int64               `gorm:"column:kubernetes_namespace_id;constraint:fk_kubernetes_namespace_id,OnDelete:SET NULL" json:"kubernetes_namespace_id"`
	KubernetesNamespace   *KubernetesNamespace `gorm:"foreignKey:KubernetesNamespaceID" json:"kubernetes_namespace,omitempty"`

	RepositoryID *int64      `gorm:"column:repository_id;constraint:fk_job_repository_id,OnDelete:SET NULL" json:"repository_id"`
	Repository   *Repository `gorm:"foreignKey:RepositoryID" json:"repository,omitempty"`

	KubernetesClusterID *int64             `gorm:"column:kubernetes_cluster_id;constraint:fk_kubernetes_cluster_id,OnDelete:SET NULL" json:"kubernetes_cluster_id"`
	KubernetesCluster   *KubernetesCluster `gorm:"foreignKey:KubernetesClusterID" json:"kubernetes_cluster,omitempty"`

	JobCis []JobCi `gorm:"foreignKey:JobID" json:"job_cis,omitempty"`
}

func (Job) TableName() string {
	return "cmp.job"
}

// HasTaggingAction reports whether a tagging action is configured for the job.
// Jobs without a tagging action skip both the discovery and the tagging phase.
func (j *Job) HasTaggingAction() bool {
	return j != nil && j.TaggingAction != nil && *j.TaggingAction != ""
}

// HasTaggingActionOfType reports whether the job is configured with the given tagging action.
func (j *Job) HasTaggingActionOfType(action TaggingAction) bool {
	return j != nil && j.TaggingAction != nil && *j.TaggingAction == action
}

// RequiresDiscovery reports whether the discovery phase has to be executed for the job.
// The concrete discovery implementation is selected by the job's tagging action.
func (j *Job) RequiresDiscovery() bool {
	return j.HasTaggingAction()
}

// RequiresTagging reports whether the tagging phase has to be executed for the job.
// The concrete tagging implementation is selected by the job's tagging action.
func (j *Job) RequiresTagging() bool {
	return j.HasTaggingAction()
}
