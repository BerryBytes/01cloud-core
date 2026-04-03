package constants

const (
	CreateRelease                 = "create-release"
	RollbackRelease               = "rollback-release"
	UpgradeRelease                = "upgrade-release"
	ListRevision                  = "list-revision"
	ScheduleEnvironment           = "schedule-environment"
	PostCreateEnvironment         = "post-create-environment"
	ScheduleHelmEnvironment       = "schedule-helm-environment"
	DestroyRelease                = "destroy-release"
	CreateHelmRelease             = "create-helm-release"
	UpgradeHelmRelease            = "upgrade-helm-release"
	DeleteHelmRelease             = "delete-helm-release"
	FetchHelmLogs                 = "fetch-helm-log"
	UpdateHelmEnvironmentState    = "update-helm-environment-state"
	FetchLogs                     = "fetch-log"
	FetchStorage                  = "fetch-storage"
	CreateStorage                 = "create-storage"
	CreatedTemplateStorage        = "created-template-storage"
	UpdateStorage                 = "update-storage"
	DeleteStorage                 = "delete-storage"
	InstallAddOn                  = "install-add-on"
	UnInstallAddOn                = "uninstall-add-on"
	AddonExternalURL              = "addon-external-url"
	EnvironmentExternalURL        = "environment-external-url"
	WhitelistedIPS                = "whitelisted-ips"
	ScaleEnvironmentHpa           = "scale-environment-hpa"
	DeleteEnvironmentHpa          = "delete-environment-hpa"
	HpaStatus                     = "hpa-status"
	InstallOperator               = "install-operator"
	UnInstallOperator             = "uninstall-operator"
	ReInstallOperator             = "reinstall-operator"
	StatusOperator                = "status-operator"
	InstallOperatorApp            = "install-operator-app"
	UnInstallOperatorApp          = "uninstall-operator-app"
	UpdateOperatorApp             = "update-operator-app"
	FetchOperatorService          = "fetch-operator-service"
	UpdateEnvironmentState        = "update-environment-state"
	FetchPackageStatus            = "fetch-package-status"
	FetchLoadBalancerStatus       = "fetch-loadbalancer-status"
	CollectionPodState            = "pod-state"
	CollectionPodStatus           = "pod-status"
	CollectionReleaseInfo         = "release-info"
	CollectionRevisonInfo         = "revision-info"
	CollectionStorageInfo         = "storage-info"
	CollectionWorkflowInfo        = "workflow-info"
	CollectionWorkflowLog         = "workflow-log"
	CollectionEventLog            = "event-log"
	CollectionHelmService         = "helm-service-log"
	CollectionLoadBalancerDetail  = "loadbalancer-detail"
	BuildWorkflow                 = "build-workflow"
	BuildWorkflowSuccess          = "build-workflow-status"
	EnvironmentLog                = "environment-log"
	CollectionCertificateInfo     = "certificate-info"
	CollectionCronJob             = "cron-job-info"
	CollectionInitContainer       = "init-container-info"
	CreateCronJob                 = "create-cron-job"
	DeleteCronJob                 = "delete-cron-job"
	UpdateCronJob                 = "update-cron-job"
	FetchCronJob                  = "fetch-cron-job"
	CreateInitContainer           = "create-init-container"
	CreateLoadBalancer            = "create-load-balancer"
	DestroyLoadBalancer           = "destroy-load-balancer"
	DeleteInitContainer           = "delete-init-container"
	UpdateInitContainer           = "update-init-container"
	FetchInitContainer            = "fetch-init-container"
	RunJobNow                     = "create-job-now"
	CollectionCronJobLog          = "cron-job-log"
	ActiveDeactiveEnvironment     = "active-deactive-environment"
	ActiveDeactiveHelmEnvironment = "active-deactive-helm-environment"
	//for checking argo and velero package status
	CheckPackageStatus                 = "check-package-status"
	NamespaceSealedSecret              = "zerone-sealed-secrets"
	NamespaceCertManager               = "zerone-cert-manager"
	NamespaceTektons                   = "tekton-pipelines"
	NamespaceContour                   = "zerone-projectcontour"
	NamespacePrometheus                = "zerone-monitoring"
	NamespaceLBController              = "zerone-lb-controller"
	NamespaceDNSController             = "zerone-dns-controller"
	NamespaceTektonController          = "tekton-pipelines"
	NamespaceImageDelController        = "zerone-image-del-controller"
	NamespaceZeroneJobs                = "zerone-jobs"
	NamespaceReloader                  = "zerone-reloader"
	NamespaceVelero                    = "velero"
	NamespaceOLM                       = "olm"
	NamespaceSecretPatcher             = "zerone-secret-patcher"
	StatusRunning                      = "Running"
	StatusCompleted                    = "Completed"
	ServiceEnvoy                       = "envoy"
	GCP                                = "gcp"
	EKS                                = "aws"
	FileManager                        = "enable-disable-filemanager"
	NamespaceExternalSecretsController = "zerone-external-secret"
	NamespaceExternalLogger            = "zerone-external-logging"
)

var (
	CronReceiver = []string{
		CreateCronJob,
		DeleteCronJob,
		UpdateCronJob,
		FetchCronJob,
		RunJobNow,
	}
)

const VolumeSnapshotClassName = "csi-cinder-snapclass-in-use-v1"
const VolumeSnapshotDriver = "cinder.csi.openstack.org"

var (
	StorageReceiver = []string{
		FetchStorage,
		CreateStorage,
		UpdateStorage,
		DeleteStorage,
	}
)

var (
	PackagesNamespaces = []string{
		NamespaceSealedSecret,
		NamespaceCertManager,
		NamespaceTektons,
		NamespaceContour,
		NamespacePrometheus,
		NamespaceZeroneJobs,
		NamespaceReloader,
		NamespaceLBController,
		NamespaceVelero,
		NamespaceSecretPatcher,
		NamespaceOLM,
		NamespaceImageDelController,
		NamespaceTektonController,
		NamespaceLBController,
		NamespaceDNSController,
		NamespaceExternalSecretsController,
		NamespaceExternalLogger,
	}
)

var (
	EnvPackageNamespace = []string{
		NamespaceTektons,
		NamespaceVelero,
		NamespaceSecretPatcher,
	}
)

var (
	InitContainerReceiver = []string{
		CreateInitContainer,
		DeleteInitContainer,
		UpdateInitContainer,
		FetchInitContainer,
	}
)

var (
	LoadBalancerReceiver = []string{
		CreateLoadBalancer,
		DestroyLoadBalancer,
		FetchLoadBalancerStatus,
	}
)

var (
	HelmReleaseReceiver = []string{
		CreateHelmRelease,
		DeleteHelmRelease,
		UpgradeRelease,
		FetchHelmLogs,
		UpdateHelmEnvironmentState,
		ActiveDeactiveHelmEnvironment,
		ScheduleHelmEnvironment,
	}
)
var (
	OperatorReceiver = []string{
		InstallOperator,
		UnInstallOperator,
		ReInstallOperator,
		StatusOperator,
	}
)

var (
	OperatorAppReceiver = []string{
		InstallOperatorApp,
		UnInstallOperatorApp,
		UpdateOperatorApp,
		FetchOperatorService,
	}
)

var (
	ERROR_CREATE_NAMESPACE    = 1501
	ERROR_NO_PLUGIN           = 1502
	ERROR_REGISTRY_DETAIL     = 1503
	ERROR_INSTALL_PLUGIN      = 1504
	ERROR_POST_CLONE_ENV      = 1505
	ERROR_CREATE_TEMP_STORAGE = 1506
	ERROR_CREATE_NEW_RELEASE  = 1507
	ERROR_UPGRADE_NEW_RELEASE = 1508
	ERROR_CONNECT_CLUSTER     = 1509
	ERROR_UPDATE_ENV          = 1510
	ERROR_VALUES_YAML         = 1511
	ERROR_LOAD_HELM_CHART     = 1512
	ERROR_LIST_PVC            = 1513
	ERROR_INSTALL_ADDON       = 1514
	ERROR_UPGRADE_ADDON       = 1515
	ERROR_GET_DEPLOYMENT      = 1516
	ERROR_CREATE_PVC          = 1517
	ERROR_PATCH_DEPLOYMENT    = 1518
	ERROR_UPDATE_PVC          = 1519
	ERROR_UPDATE_DEPLOYMENT   = 1520
	ERROR_CREATE_CRONJOB      = 1521
	ERROR_CREATE_OPERATOR     = 1522
	ERROR_INGRESS_CONTROLLER  = 1523
	ERROR_CREATE_ISSUER       = 1524
	ERROR_GET_RELEASE         = 1525
	ERROR_NO_CONTAINER        = 1526
	ERROR_CLONE_ENV           = 1527
)

var API_RESOURCES = map[string][]string{
	"certificates": {"cert-manager.io", "v1", "Certificate"},
	"issuers":      {"cert-manager.io", "v1", "Issuer"},
}
