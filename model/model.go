package model

import (
	"encoding/json"
	"fmt"
	"time"

	smodel "github.com/berrybytes/01cloud-store/model"
	"github.com/sirupsen/logrus"
	"helm.sh/helm/v3/pkg/release"
	v12 "k8s.io/api/batch/v1"
	"k8s.io/api/batch/v1beta1"
	v1 "k8s.io/api/core/v1"
)

type K8sRelease struct {
	ReleaseId    string        `json:"id"`
	Name         string        `json:"name"`
	NameSpace    string        `json:"namespace"`
	CName        string        `json:"cname"`
	Version      int           `json:"version"`
	Manifest     string        `json:"manifest" datastore:"manifest,noindex"`
	Info         *release.Info `json:"info"`
	Config       string        `datastore:"config,noindex" json:"config"`
	ValuesString string        `datastore:"values,noindex" json:"values"`
}

type Release struct {
	Name          string    `datastore:"name" json:"name"`
	Namespace     string    `datastore:"namespace" json:"namespace"`
	Description   string    `datastore:"description" json:"description"`
	Status        string    `datastore:"status" json:"status"`
	Version       int       `datastore:"version" json:"version"`
	Tag           string    `datastore:"tag" json:"tag"`
	FirstDeployed time.Time `datstore:"first_deployed" json:"first_deployed"`
	LastDeployed  time.Time `datastore:"last_deployed" json:"last_deployed"`
}

type RevisionHistory struct {
	Releases []Release `datastore:"releases" json:"releases"`
}

type Cluster struct {
	ID               uint           `json:"id"`
	ClusterRequestID uint           `json:"cluster_request_id"`
	Name             string         `json:"name"`
	Context          string         `json:"context"`
	ConfigPath       string         `json:"configPath"`
	Token            string         `json:"token"`
	Region           string         `json:"region"`
	Provider         string         `json:"provider"`
	ProjectName      string         `json:"project_name"`
	Zone             string         `json:"zone"`
	DNS              DNS            `json:"dns"`
	DNSId            uint64         `json:"dns_id"`
	ImageRegistry    *ImageRegistry `json:"image_registry,omitempty"`
	ImageRegistryID  uint64         `json:"image_registry_id"`
	Labels           string         `json:"labels"`
	Nodes            uint64         `json:"nodes"`
	Weight           uint32         `json:"weight"`
	Attributes       string         `json:"attributes"`
	Active           bool           `json:"active"`
	OrganizationID   uint64         `json:"organization_id"`
	StorageClass     string         `json:"storage_class"`
	SnapshotClass    string         `json:"snapshot_class"`
}

type Application struct {
	ID         uint    `json:"id"`
	Name       string  `json:"name"`
	Project    Project `json:"project"`
	ProjectID  uint64  `json:"project_id"`
	Plugin     Plugin  `json:"plugin"`
	PluginID   uint64  `json:"plugin_id"`
	Chart      Chart   `json:"chart"`
	ChartID    string  `json:"chart_id"`
	Cluster    Cluster `json:"cluster"`
	ClusterID  uint64  `json:"cluster_id,omitempty"`
	GitUrl     string  `json:"git_url"`
	GitToken   string  `json:"git_token"`
	GitService string  `json:"git_service"`
	Variables  string  `json:"variables"`
	Active     bool    `json:"active"`
	CreatedAt  string  `json:"CreatedAt"`
	Attributes string  `json:"attributes"`

	ImageUrl       string `json:"image_url"`
	ImageNamespace string `json:"image_namespace"`
	ImageRepo      string `json:"image_repo"`
	ImageService   string `json:"image_service"`
	ServiceType    int    `json:"service_type"` // template/git/image
}

type ImageRegistry struct {
	ID          uint   `json:"id"`
	Name        string `json:"name"`
	Service     string `json:"service"`
	ProjectName string `json:"project_name"`
	UserName    string `json:"user_name"`
	Password    string `json:"password"`
	Active      bool   `json:"active"`
}

type DNS struct {
	ID         uint   `json:"id"`
	Name       string `json:"name"`
	Provider   string `json:"provider"`
	ProjectId  string `json:"project_id"`
	Credential string `json:"credentials"`
	AccessKey  string `json:"access_key"`
	SecretKey  string `json:"secret_key"`
	Region     string `json:"region"`
	ZoneID     string `json:"zone_id"`
	TLS        string `json:"tls"`
	BaseDomain string `json:"base_domain"`
	Active     bool   `json:"active"`
}
type Project struct {
	ID             uint                   `json:"id"`
	Name           string                 `json:"name"`
	Description    string                 `json:"description"`
	CreatedAt      string                 `json:"CreatedAt"`
	Variables      []map[string]string    `json:"variables"`
	Active         bool                   `json:"active"`
	User           User                   `json:"user"`
	Attributes     map[string]interface{} `json:"attributes"`
	Subscription   *Subscription          `json:"subscription"`
	SubscriptionID uint64                 `json:"subscription_id"`
}

type Subscription struct {
	Name         string            `json:"name"`
	Apps         uint32            `json:"apps"`
	DiskSpace    uint32            `json:"disk_space"`
	Memory       uint32            `json:"memory"`
	Cores        uint32            `json:"cores"`
	DataTransfer uint32            `json:"data_transfer"`
	Price        uint32            `json:"price"`
	Weight       uint32            `json:"weight"`
	Attributes   string            `json:"attributes"`
	Active       bool              `json:"active"`
	ResourceList map[string]string `json:"resource_list"`
}

// ResourceMap are resources from where changes are going to be detected
type User struct {
	ID            uint   `json:"id"`
	FirstName     string `json:"first_name,omitempty"`
	LastName      string `json:"last_name,omitempty"`
	Email         string `json:"email,omitempty"`
	Company       string `json:"company,omitempty"`
	Designation   string `json:"designation,omitempty"`
	EmailVerified bool   `json:"email_verified"`
	Active        bool   `json:"active"`
	IsAdmin       bool   `json:"is_admin,omitempty"`
}

type CloneInput struct {
	Name                 string
	DestName             string
	SourceNamespace      string
	DestinationNamespace string
	SnapshotHandle       *string
}

type Environment struct {
	ID                 uint                     `json:"id"`
	Name               string                   `json:"name"`
	Application        Application              `json:"application" `
	ApplicationID      uint64                   `json:"application_id"`
	Resource           Resource                 `json:"resource"`
	ResourceID         uint64                   `json:"resource_id"`
	PluginVersion      PluginVersion            `json:"plugin_version"`
	PluginVersionID    uint64                   `json:"plugin_version_id"`
	Replicas           uint16                   `json:"replicas"`
	GitUrl             string                   `json:"git_url"`
	GitBranch          string                   `json:"git_branch"`
	Variables          map[string]interface{}   `json:"variables"`
	Active             bool                     `json:"active"`
	Attributes         map[string]interface{}   `json:"attributes"`
	CreatedAt          string                   `json:"createdat"`
	UpdatedAt          string                   `json:"updatedat"`
	FetchTime          int64                    `json:"fetch_time"`
	NoOfLines          int64                    `json:"no_of_lines"`
	UserVariables      []map[string]string      `json:"user_variables"`
	RepositoryImage    *RepositoryImage         `json:"repository_image"`
	CiRequest          *smodel.CIRequest        `json:"ci_request"`
	AutoScaler         *AutoScaler              `json:"auto_scaler"`
	Version            map[string]interface{}   `json:"version"`
	DeploymentStrategy map[string]interface{}   `json:"deployment_strategy"`
	ApplyImmediately   bool                     `json:"apply_immediately"`
	OtherVersion       []map[string]interface{} `json:"other_version"`
	CronJob            []CronJob
	Storage            []Storage
	InitContainers     []InitContainer
	LoadBalancer       *LoadBalancer          `json:"load_balancer"`
	Parent             *Environment           `json:"parent"`
	ParentID           uint64                 `json:"parent_id"`
	Action             string                 `json:"action"`
	Secrets            map[string]interface{} `json:"secrets"`
	ImageTag           string                 `json:"image_tag"`
	ImageUrl           string                 `json:"image_url"`
	OperatorPayload    interface{}            `json:"operator_payload"`
	Operators          map[string]interface{} `json:"operators"`
	ServiceType        int                    `json:"service_type"` // template/git/image
	Schedules          map[string]interface{} `json:"schedules"`
	FileManagerEnabled *time.Time             `json:"file_manager_enabled"`
	CloneEnvironment   *CloneEnvironment      `json:"clone_environment"`
	ExternalSecret     map[string]interface{} `json:"external_secret"`
	Setting            map[string]interface{} `json:"setting"`
	ExternalURL        bool                   `json:"external_url"`
	WhitelistedIPs     string                 `json:"whitelisted_ips"`
}

type Repo struct {
	ID             string `gorm:"type:uuid;primaryKey"`
	Name           string `gorm:"column:name;type:text"`
	URL            string `gorm:"column:url;type:text"`
	RepoType       string `gorm:"column:repo_type;type:text"`
	OrganizationId int64  `gorm:"column:organization_id"`
}

type CloneEnvironment struct {
	Name                  string `json:"name"`
	EnvId                 int64  `json:"id"`
	OldEnvId              int64  `json:"old_env_id"`
	IsResource            bool   `json:"is_resource"`
	IsUserPermission      bool   `json:"is_user_permission"`
	IsCronJob             bool   `json:"is_cron_job"`
	IsCIConfig            bool   `json:"is_ci_config"`
	IsCDConfig            bool   `json:"is_cd_config"`
	IsBackupSetting       bool   `json:"is_backup_setting"`
	IsAddon               bool   `json:"is_addon"`
	IsPVC                 bool   `json:"is_pvc"`
	IsBuildAndRunScript   bool   `json:"is_build_and_run_scrpt"`
	IsHPASetting          bool   `json:"is_hpa_setting"`
	IsEnvironmentVariable bool   `json:"is_environment_variable"`
}

type Chart struct {
	ID             string
	Name           string `json:"name"`
	Repo           *Repo  `json:"repo"`
	RepoID         string `json:"repo_id"`
	OrganizationID int64  `json:"organization_id"`
	Description    string `json:"description"`
	Home           string `json:"home"`
	Icon           string `json:"icon"`
	Category       string `json:"category"`
	ChartVersions  []*ChartVersion
}

type ChartVersion struct {
	ID         string
	ChartID    string   `json:"chart_id"`
	Version    string   `json:"version"`
	AppVersion string   `json:"app_version"`
	Digest     string   `json:"digest"`
	URLs       []string `json:"urls"`
	Readme     string   `json:"readme"`
	Values     string   `json:"values"`
	Schema     string   `json:"schema"`
}

type HelmEnvironment struct {
	ID               uint                   `json:"id"`
	Name             string                 `gorm:"size:255;not null;" json:"name"`
	Application      *Application           `gorm:"foreignkey:ApplicationID" json:"application" `
	ApplicationID    uint64                 `gorm:"default:0" json:"application_id"`
	ChartVersion     *ChartVersion          `gorm:"foreignkey:ChartVersionID" json:"chartVersion"`
	ChartVersionID   string                 `gorm:"not null;" json:"chart_version_id"`
	Values           string                 `sql:"json" json:"values"`
	Version          interface{}            `sql:"json" json:"version"`
	Active           bool                   `gorm:"not null;" json:"active"`
	ApplyImmediately bool                   `gorm:"default:false;" json:"apply_immediately"`
	Attributes       interface{}            `sql:"json" json:"attributes"`
	CiRequest        *smodel.CIRequest      `sql:"-" json:"ci_request"`
	Action           string                 `sql:"-" json:"action"`
	Scripts          interface{}            `json:"scripts"`
	ImageTag         string                 `json:"image_tag"`
	ImageUrl         string                 `json:"image_url"`
	FetchTime        int64                  `json:"fetch_time"`
	NoOfLines        int64                  `json:"no_of_lines"`
	ServiceType      int                    `json:"service_type"` // template/git/image
	Schedules        map[string]interface{} `json:"schedules"`
}

type InitContainer struct {
	ID            uint `json:"id"`
	EnvironmentID uint
	Image         string ` json:"image"`
	Name          string ` json:"name"`
	Command       string ` json:"command"`
}
type RepositoryImage struct {
	Name       string
	Tag        string
	Repository string
}

type Plugin struct {
	ID          uint   `json:"id"`
	Name        string `json:"name"`
	SupportCi   bool   `json:"support_ci"`
	Description string `json:"description"`
	SourceUrl   string `json:"source_url"`
	Image       string `json:"image"`
	Active      bool   `json:"active"`
	IsAddOn     bool   `json:"is_add_on"`
	AddOns      []*Plugin
	Attributes  string `json:"attributes"`
}

type PluginRequest struct {
	Env   *Environment `json:"environment"`
	AddOn *Environment `json:"add_on"`
}

type PluginVersion struct {
	ID          uint      `json:"id"`
	Plugin      Plugin    `json:"plugin,omitempty"`
	PluginID    uint64    `json:"plugin_id"`
	Version     string    `json:"version"`
	Url         string    `json:"url"`
	ChangeLogs  string    `json:"change_logs"`
	Attributes  string    `json:"attributes"`
	ReleaseDate time.Time `json:"released"`
	Active      bool      `json:"active"`
}

type Resource struct {
	ID         uint   `json:"id"`
	Name       string `json:"name"`
	Cores      uint64 `json:"cores"`
	Memory     uint64 `json:"memory"`
	Active     bool   `json:"active"`
	Attributes string `json:"attributes"`
}

type EnvironmentState struct {
	Namespace string
	PodName   string
	Status    string
	ReleaseId string
	Label     string
	LabelKey  string
	Condition []v1.ContainerStatus
}

type PodEvent struct {
	Namespace string
	PodName   string
	StartedAt time.Time
	Status    string
	Log       string       `datastore:"Log,noindex"`
	PodStatus v1.PodStatus `datastore:"PodStatus,noindex"`
}

type LogSteps struct {
	Type string `json:"type"`
	Step int    `json:"step"`
}

type EnvironmentLog struct {
	Type      string    `json:"type"`
	Success   bool      `json:"success"`
	Message   string    `json:"message"`
	ReleaseId string    `json:"release_id"`
	Error     string    `json:"error"`
	Time      time.Time `json:"time"`
	Namespace string    `json:"namespace"`
}

// type VerticalPodAutoScaler struct {
// 	TargetRef          TargetRef          `json:"target_ref"`
// 	UpdatePolicy       UpdatePolicy       `json:"update_policy"`
// 	ResourcePolicy     ResourcePolicy     `json:"resource_policy"`
// 	AdvancedScheduling AdvancedScheduling `json:"advanced_scheduling"`
// }

// type TargetRef struct {
// 	Kind       string `json:"kind"`
// 	Name       string `json:"name"`
// 	ApiVersion string `json:"api_version"`
// }

// type UpdatePolicy struct {
// 	UpdateMode  string `json:"update_mode"`
// 	MinReplicas int32  `json:"min_replicas"`
// }

// type ResourcePolicy struct {
// 	ContainerName       string       `json:"container_name"`
// 	Mode                string       `json:"mode"`
// 	MinAllowed          ResourceList `json:"min_allowed"`
// 	MaxAllowed          ResourceList `json:"max_allowed"`
// 	ControlledResources string       `json:"controlled_resources"`
// 	ControlledValues    string       `json:"controlled_values"`
// }

type ResourceList struct {
	CPU    string `json:"cpu"`
	Memory string `json:"memory"`
}

// type HorizontalPodAutoScaler struct {
// 	Enabled            bool               `json:"enabled"`
// 	MinReplicas        int32              `json:"min_replicas"`
// 	MaxReplicas        int32              `json:"max_replicas"`
// 	Metrics            []ScaleMetric      `json:"metrics"`
// 	ScaleUpRule        ScalingRules       `json:"scale_up_rule"`
// 	ScaleDownRule      ScalingRules       `json:"scale_down_rule"`
// 	AdvancedScheduling AdvancedScheduling `json:"advanced_scheduling"`
// }

type ScalingRules struct {
	AverageTraffic int32  `json:"average_traffic"`
	Type           string `json:"type"`
	Value          int32  `json:"value"`
	TimeInterval   int32  `json:"time_interval"`
}

type ScaleMetric struct {
	Name               string `json:"name"`
	AverageUtilization int32  `json:"average_utilization"`
}

type AdvancedScheduling struct {
	MaxSkew            int32    `json:"max_skew"`
	MinDomains         int32    `json:"min_domains"`
	TopologyKey        string   `json:"topology_key"`
	WhenUnsatisfiable  string   `json:"when_unsatisfiable"`
	LabelSelector      Label    `json:"label_selector"`
	MatchLabelKeys     []string `json:"match_label_keys"`
	NodeAffinityPolicy string   `json:"node_affinity_policy"`
	NodeTaintPolicy    string   `json:"node_taint_policy"`
}

type Label struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}
type AutoScaler struct {
	Enabled                 bool                    `json:"enabled"`
	HorizontalPodAutoScaler HorizontalPodAutoScaler `json:"horizontal_pod_autoscaler"`
	VerticalPodAutoScaler   VerticalPodAutoScaler   `json:"vertical_pod_autoscaler"`
	AdvancedScheduling      AdvancedScheduling      `json:"advanced_scheduling"`
}
type HorizontalPodAutoScaler struct {
	MinReplicas   int32         `json:"min_replicas"`
	MaxReplicas   int32         `json:"max_replicas"`
	Metrics       []ScaleMetric `json:"metrics"`
	ScaleUpRule   ScalingRules  `json:"scale_up_rule"`
	ScaleDownRule ScalingRules  `json:"scale_down_rule"`
}
type VerticalPodAutoScaler struct {
	UpdateMode          string   `json:"update_mode"`
	Mode                string   `json:"mode"`
	MinAllowedCpu       int32    `json:"min_allowed_cpu"`
	MinAllowedMemory    int32    `json:"min_allowed_memory"`
	MaxAllowedCpu       int32    `json:"max_allowed_cpu"`
	MaxAllowedMemory    int32    `json:"max_allowed_memory"`
	ControlledResources []string `json:"controlled_resources"`
	ControlledValues    string   `json:"controlled_values"`
}
type CronJob struct {
	ID                         uint
	EnvironmentID              uint
	Image                      string            `json:"image"`
	Name                       string            `json:"name"`
	RestartPolicy              *string           `json:"restart_policy"`
	ConcurrentPolicy           *string           `json:"concurrent_policy"`
	Command                    string            `json:"command"`
	Labels                     map[string]string `json:"labels"`
	Schedule                   string            `json:"schedule"`
	StartingDeadlineSeconds    *int64            `json:"starting_deadline_seconds"`
	FailedJobsHistoryLimit     *int32            `json:"failed_jobs_history_limit"`
	SuccessfulJobsHistoryLimit *int32            `json:"successful_job_history_limit"`
	Suspend                    *bool             `json:"suspend"`
}
type LoadBalancer struct {
	ID           uint
	Name         string   `json:"name"`
	CustomDomain string   `json:"custom_domain"`
	Cluster      *Cluster `json:"cluster"`
	ClusterID    uint64   `json:"cluster_id"`
	Project      *Project `json:"project"`
	ProjectID    uint64   `json:"project_id"`
}

type CronEnvironment struct {
	Env     Environment `json:"environment"`
	CronJob CronJob     `json:"cron_job"`
}

type StorageEnvironment struct {
	Env     Environment `json:"environment"`
	Storage Storage     `json:"storage"`
}

type InitContainerRequest struct {
	Env           Environment   `json:"environment"`
	InitContainer InitContainer `json:"init_container"`
}

type CronJobPublish struct {
	ID        int
	Success   bool
	Message   string
	Namespace string
	Data      *v1beta1.CronJob
}

type JobPublish struct {
	ID        int
	Success   bool
	Message   string
	Namespace string
	Data      *v12.Job
}

type StoragePublish struct {
	ID        int
	Success   bool
	Message   string
	Namespace string
	Data      *v1.PersistentVolumeClaim
}

type Storage struct {
	ID            uint `json:"id"`
	EnvironmentID uint
	Name          string  `json:"name"`
	VolumeName    *string `json:"volume_name"`
	AccessModes   *string `json:"access_modes"`
	MountPath     *string `json:"mount_path"`
	AttachedTo    *string `json:"attached_to"`
	Capacity      uint64  `json:"capacity"`
	UsedStorage   *uint64 `json:"used_storage"`
	Active        *bool   `json:"active"`
	User          *User   `json:"user"`
	UserID        uint    `json:"user_id"`
	StorageType   *string `json:"storage_type"`
}

type PackageStatus struct {
	Status    string                   `json:"status"`
	Namespace string                   `json:"namespace"`
	PodLog    []map[string]interface{} `json:"pod_log"`
}

type OperatorRequest struct {
	ID                  uint64                 `json:"ID"`
	PackageName         string                 `json:"package_name"`
	CsvValue            string                 `json:"csv_value"`
	GlobalOperator      bool                   `json:"global_operator"`
	Namespace           string                 `json:"namespace"`
	Cluster             *Cluster               `json:"cluster"`
	InstallPlanApproval string                 `json:"install_plan_approval"`
	Channel             string                 `json:"channel"`
	InstallationMode    string                 `json:"installation_mode"`
	OperatorDetails     map[string]interface{} `json:"operator_details"`
}

type Schedulenvironment struct {
	Name      string
	Schedule  string
	Namespace string
	Command   string
	Enabled   bool
}

func FromJson(input []byte) map[string]interface{} {
	mp := map[string]interface{}{}
	err := json.Unmarshal(input, &mp)
	if err != nil {
		logrus.Errorln("json unmarshell error :: ", err)
		return nil
	}
	return mp
}

func GetValuesJson(inputMap map[string]interface{}, outputMap map[string]interface{}, key string, releaseId string, pluginName string) interface{} {
	if inputMap["type"].(string) == "string" {
		if inputMap["value"].(string) == "" {
			outputMap[key] = fmt.Sprintf("%s-%s", releaseId, pluginName)

		} else {
			outputMap[key] = fmt.Sprintf("%s-%s", releaseId, inputMap["value"])
		}
	} else if inputMap["type"].(string) == "object" {
		js, _ := json.Marshal(outputMap)
		logrus.Debug("value json :: ", string(js))
		newMap := outputMap[key].(map[string]interface{})
		for k, v := range inputMap["properties"].(map[string]interface{}) {
			GetValuesJson(v.(map[string]interface{}), newMap, k, releaseId, pluginName)
		}
		if key != "" {
			outputMap[key] = newMap
		}
	}
	return outputMap
}
