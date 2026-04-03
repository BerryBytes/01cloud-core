package agent

import (
	"errors"
	"fmt"
	"os"
	"strings"

	log "github.com/sirupsen/logrus"
	"helm.sh/helm/v3/pkg/action"
	"helm.sh/helm/v3/pkg/chart"
	"helm.sh/helm/v3/pkg/kube"
	"helm.sh/helm/v3/pkg/release"
	"helm.sh/helm/v3/pkg/storage"
	"helm.sh/helm/v3/pkg/storage/driver"
	"k8s.io/cli-runtime/pkg/genericclioptions"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/yaml"
)

type StorageForDriver func(namespace string, clientset *kubernetes.Clientset) *storage.Storage

func StorageForSecrets(namespace string, clientset *kubernetes.Clientset) *storage.Storage {
	d := driver.NewSecrets(clientset.CoreV1().Secrets(namespace))
	d.Log = log.Infof
	return storage.Init(d)
}

func StorageForConfigMaps(namespace string, clientset *kubernetes.Clientset) *storage.Storage {
	d := driver.NewConfigMaps(clientset.CoreV1().ConfigMaps(namespace))
	d.Log = log.Infof
	return storage.Init(d)
}

func StorageForMemory(_ string, _ *kubernetes.Clientset) *storage.Storage {
	d := driver.NewMemory()
	return storage.Init(d)
}

type AppOverview struct {
	ReleaseName   string         `json:"releaseName"`
	Version       string         `json:"version"`
	Namespace     string         `json:"namespace"`
	Icon          string         `json:"icon,omitempty"`
	Status        string         `json:"status"`
	Chart         string         `json:"chart"`
	ChartMetadata chart.Metadata `json:"chartMetadata"`
}

func ListReleases(actionConfig *action.Configuration, namespace string, listLimit int, status string) ([]AppOverview, error) {
	allNamespaces := namespace == ""
	cmd := action.NewList(actionConfig)
	if allNamespaces {
		cmd.AllNamespaces = true
	}
	cmd.Limit = listLimit
	if status == "all" {
		cmd.StateMask = action.ListAll
	}
	releases, err := cmd.Run()
	if err != nil {
		return nil, err
	}
	appOverviews := make([]AppOverview, 0)
	for _, r := range releases {
		if allNamespaces || r.Namespace == namespace {
			appOverviews = append(appOverviews, appOverviewFromRelease(r))
		}
	}
	return appOverviews, nil
}

func CreateRelease(actionConfig *action.Configuration, name string, namespace string, valueString string, ch *chart.Chart) (*release.Release, error) {
	_, err := GetRelease(actionConfig, name)
	if err == nil {
		return nil, fmt.Errorf("release %s already exists", name)
	}
	cmd := action.NewInstall(actionConfig)
	cmd.ReleaseName = name
	cmd.Namespace = namespace
	values, err := getValues([]byte(valueString))
	if err != nil {
		return nil, err
	}
	release, err := cmd.Run(ch, values)
	if err != nil {
		errDelete := DeleteRelease(actionConfig, name, false)
		if errDelete != nil && !strings.Contains(errDelete.Error(), "release: not found") {
			return nil, fmt.Errorf("Release %q failed: %v. Unable to delete failed release: %v", name, err, errDelete)
		}
		return nil, fmt.Errorf("Release %q failed and has been uninstalled: %v", name, err)
	}
	return release, nil
}

func UpgradeRelease(actionConfig *action.Configuration, name string, valueString string, ch *chart.Chart) (*release.Release, error) {
	_, err := GetRelease(actionConfig, name)
	if err != nil {
		return nil, err
	}
	log.Printf("Upgrading release %s", name)
	cmd := action.NewUpgrade(actionConfig)
	cmd.MaxHistory = 30
	values, err := getValues([]byte(valueString))
	if err != nil {
		return nil, fmt.Errorf("Unable to upgrade the release because values could not be parsed: %v", err)
	}
	res, err := cmd.Run(name, ch, values)
	if err != nil {
		return nil, fmt.Errorf("Unable to upgrade the release: %v", err)
	}
	return res, nil
}

func RollbackRelease(actionConfig *action.Configuration, releaseName string, revision int) (*release.Release, error) {
	log.Printf("Rolling back %s to revision %d.", releaseName, revision)
	rollback := action.NewRollback(actionConfig)
	rollback.Version = revision
	err := rollback.Run(releaseName)
	if err != nil {
		return nil, err
	}
	return GetRelease(actionConfig, releaseName)
}

func GetRelease(actionConfig *action.Configuration, name string) (*release.Release, error) {
	cmd := action.NewGet(actionConfig)
	release, err := cmd.Run(name)
	if err != nil {
		return nil, err
	}
	return release, nil
}

func DeleteRelease(actionConfig *action.Configuration, name string, keepHistory bool) error {
	cmd := action.NewUninstall(actionConfig)
	cmd.KeepHistory = keepHistory
	_, err := cmd.Run(name)
	return err
}

func ListHelmHistory(actionConfig *action.Configuration, name string) ([]*release.Release, error) {
	cmd := action.NewHistory(actionConfig)
	revision, err := cmd.Run(name)
	if err != nil {
		log.WithError(err).Error("error occured in getting helm history")
		return nil, err
	}
	log.Debugf("Release Info %v", revision)
	return revision, err
}

func NewActionConfigInit(kubeConfigPath string, namespace string) (*action.Configuration, error) {
	actionConfig := new(action.Configuration)
	if err := actionConfig.Init(kube.GetConfig(kubeConfigPath, "", namespace), namespace, os.Getenv("HELM_DRIVER"), func(format string, v ...interface{}) {

	}); err != nil {
		return nil, err
	}
	return actionConfig, nil
}

func NewActionConfig(storageForDriver StorageForDriver, config *rest.Config, clientset *kubernetes.Clientset, namespace string) (*action.Configuration, error) {
	actionConfig := new(action.Configuration)
	store := storageForDriver(namespace, clientset)
	restClientGetter := NewConfigFlagsFromCluster(namespace, config)
	actionConfig.RESTClientGetter = restClientGetter
	actionConfig.KubeClient = kube.New(restClientGetter)
	actionConfig.Releases = store
	actionConfig.Log = log.Infof
	return actionConfig, nil
}

func NewConfigFlagsFromCluster(namespace string, clusterConfig *rest.Config) *genericclioptions.ConfigFlags {
	impersonateGroup := []string{}
	insecure := false
	return &genericclioptions.ConfigFlags{
		Insecure:         &insecure,
		Timeout:          stringptr("0"),
		Namespace:        stringptr(namespace),
		APIServer:        stringptr(clusterConfig.Host),
		CAFile:           stringptr(clusterConfig.CAFile),
		BearerToken:      stringptr(clusterConfig.BearerToken),
		ImpersonateGroup: &impersonateGroup,
	}
}

type Values map[string]interface{}

func getValues(raw []byte) (Values, error) {
	values := make(Values)
	err := yaml.Unmarshal(raw, &values)
	if err != nil {
		return nil, err
	}
	return values, nil
}

func stringptr(val string) *string {
	return &val
}

func ParseDriverType(raw string) (StorageForDriver, error) {
	switch raw {
	case "secret", "secrets":
		return StorageForSecrets, nil
	case "configmap", "configmaps":
		return StorageForConfigMaps, nil
	case "memory":
		return StorageForMemory, nil
	default:
		return nil, errors.New("Invalid Helm driver type: " + raw)
	}
}

func appOverviewFromRelease(r *release.Release) AppOverview {
	return AppOverview{
		ReleaseName:   r.Name,
		Version:       r.Chart.Metadata.Version,
		Icon:          r.Chart.Metadata.Icon,
		Namespace:     r.Namespace,
		Status:        r.Info.Status.String(),
		Chart:         r.Chart.Name(),
		ChartMetadata: *r.Chart.Metadata,
	}
}
