package utils

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"01cloud-core/model"
	"01cloud-core/utils/constants"

	store "github.com/berrybytes/01cloud-store"
	"github.com/joho/godotenv"
	"github.com/sirupsen/logrus"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/yaml"
)

func GetNamespace(input *model.Environment) string {
	namespace := fmt.Sprintf("%s-%d-%d", os.Getenv("GCLOUD_NAMESPACE"), input.ApplicationID, input.ID)
	if input.ParentID > 0 {
		namespace = fmt.Sprintf("%s-%d-%d", os.Getenv("GCLOUD_NAMESPACE"), input.Parent.ApplicationID, input.ParentID)
	}
	if input.Operators != nil {
		if ns, ok := input.Operators["namespace"]; ok && ns.(string) != "operators" {
			namespace = ns.(string)
		}
	}
	return namespace
}

func GetAddonNamespace(input *model.Environment) string {
	namespace := fmt.Sprintf("%s-%d-%d-%s", os.Getenv("GCLOUD_NAMESPACE"), input.Parent.ApplicationID, input.ParentID, input.PluginVersion.Plugin.Name)
	return namespace
}

func GetHelmNamespace(input *model.HelmEnvironment) string {
	return fmt.Sprintf("%s-%d-%d", os.Getenv("GCLOUD_NAMESPACE"), input.ApplicationID, input.ID)
}

func GetContourNamespace(input *model.LoadBalancer) string {
	return fmt.Sprintf("%s-lb-%d", os.Getenv("GCLOUD_NAMESPACE"), input.ID)
}
func GetCiNamespace(environment *model.Environment) string {
	return fmt.Sprintf("%s-%d-%d-ci", os.Getenv("GCLOUD_NAMESPACE"), environment.ApplicationID, environment.ID)
}
func GetReleaseId(input *model.Environment) string {
	if input.ParentID > 0 {
		return fmt.Sprintf("%s-metadata-%d", os.Getenv("GCLOUD_NAMESPACE"), input.ParentID)
	}
	return fmt.Sprintf("%s-metadata-%d", os.Getenv("GCLOUD_NAMESPACE"), input.ID)
}
func GetHelmReleaseId(input *model.HelmEnvironment) string {
	return fmt.Sprintf("%s-helm-metadata-%d", os.Getenv("GCLOUD_NAMESPACE"), input.ID)
}

func GetDeploymentName(input *model.Environment) string {
	return fmt.Sprintf("%s-metadata-%d-%s", os.Getenv("GCLOUD_NAMESPACE"), input.ID, input.Application.Plugin.Name)
}

func GetAddOnRelease(input *model.PluginRequest) string {
	return fmt.Sprintf("%s-addon-%d-%d", os.Getenv("GCLOUD_NAMESPACE"), input.Env.ID, input.AddOn.PluginVersion.Plugin.ID)
}

func GetOperatorNs(input *model.OperatorRequest) string {
	namespace := "operators"
	if !input.GlobalOperator {
		namespace = fmt.Sprintf("%s-%d", input.PackageName, input.ID)
	}
	return namespace
}
func GetEnv(data interface{}) *model.Environment {
	env := model.Environment{}
	dataByte := data.([]byte)
	err := json.Unmarshal(dataByte, &env)
	if err != nil {
		logrus.Error(err)
	}
	return &env
}
func GetPluginRequest(data interface{}) *model.PluginRequest {
	pluginRequest := model.PluginRequest{}
	dataByte := data.([]byte)
	err := json.Unmarshal(dataByte, &pluginRequest)
	if err != nil {
		logrus.Error(err)
	}
	return &pluginRequest
}

func GetCluster(data interface{}) *model.Cluster {
	cluster := model.Cluster{}
	dataByte := data.([]byte)
	err := json.Unmarshal(dataByte, &cluster)
	if err != nil {
		logrus.Error(err)
	}
	return &cluster
}

func GetLB(data interface{}) *model.LoadBalancer {
	loadbalancer := model.LoadBalancer{}
	dataByte := data.([]byte)
	err := json.Unmarshal(dataByte, &loadbalancer)
	if err != nil {
		logrus.Error(err)
	}
	return &loadbalancer
}

func InitContainerRequest(data interface{}) *model.InitContainerRequest {
	initContainerRequest := model.InitContainerRequest{}
	dataByte := data.([]byte)

	err := json.Unmarshal(dataByte, &initContainerRequest)
	if err != nil {
		logrus.Error(err)
	}
	return &initContainerRequest
}

func GetOpreatorRequest(data interface{}) *model.OperatorRequest {
	operatorRequest := model.OperatorRequest{}
	dataByte := data.([]byte)
	err := json.Unmarshal(dataByte, &operatorRequest)
	if err != nil {
		logrus.Error(err)
	}
	return &operatorRequest
}

func GetHelmEnvironment(data interface{}) *model.HelmEnvironment {
	helmEnvironment := model.HelmEnvironment{}
	dataByte := data.([]byte)
	err := json.Unmarshal(dataByte, &helmEnvironment)
	if err != nil {
		logrus.Error(err)
	}
	return &helmEnvironment
}

func GetCronEnvironment(data interface{}) *model.CronEnvironment {
	cronEnvironment := model.CronEnvironment{}
	dataByte := data.([]byte)
	err := json.Unmarshal(dataByte, &cronEnvironment)
	if err != nil {
		logrus.Error(err)
	}
	return &cronEnvironment
}

func GetStorageEnvironment(data interface{}) *model.StorageEnvironment {
	storageEnvironment := model.StorageEnvironment{}
	dataByte := data.([]byte)
	err := json.Unmarshal(dataByte, &storageEnvironment)
	if err != nil {
		logrus.Error(err)
	}
	return &storageEnvironment
}

func NewStore() store.StoreInterface {
	err := godotenv.Load()
	if err != nil {
		logrus.Warnf("Error getting env, not coming through %v", err)
		return nil

	} else {
		logrus.Debug("We are getting the env values")
	}
	return store.NewStore()
}

func SplitToMap(data map[string][]byte) map[string]interface{} {
	required := map[string]interface{}{}
	for k, v := range data {
		keys := strings.Split(k, ".")
		recursiveSplit(required, keys, string(v))
	}
	return required
}

func recursiveSplit(required map[string]interface{}, keys []string, val string) {
	if len(keys) == 1 {
		required[keys[0]] = val
		return
	}
	if _, ok := required[keys[0]]; !ok {
		required[keys[0]] = map[string]interface{}{}
	}
	recursiveSplit(required[keys[0]].(map[string]interface{}), keys[1:], val)
}

func GetGroupVersionResource(resource string) schema.GroupVersionResource {
	if res, ok := constants.API_RESOURCES[resource]; ok {
		return schema.GroupVersionResource{Group: res[0], Version: res[1], Resource: resource}
	}
	return schema.GroupVersionResource{}
}

func GetAPIVersion(resource string) (string, string) {
	if res, ok := constants.API_RESOURCES[resource]; ok {
		return res[0] + "/" + res[1], res[2]
	}
	return "", ""
}

func ConvertByteToMapStringInterface(b []byte) map[string]interface{} {
	mp := map[string]interface{}{}
	err := yaml.Unmarshal(b, &mp)
	if err != nil {
		return mp
	}
	return mp
}

func ConvertInterfaceToMapArray(data interface{}) []map[string]interface{} {
	arrMap := []map[string]interface{}{}
	switch v := data.(type) {
	case map[string]interface{}:
		arrMap = append(arrMap, v)
	case []interface{}:
		for _, j := range v {
			if mp, ok := j.(map[string]interface{}); ok {
				arrMap = append(arrMap, mp)
			}
		}
	default:
		return arrMap
	}
	return arrMap
}

func DeleteCILogDirecrory(namespace string) error {
	pipelineCILogPath := os.Getenv("PIPELINE_LOG_PATH")
	if pipelineCILogPath == "" {
		pipelineCILogPath = "/data/logs/pipeline"
	}
	namespaceDir := fmt.Sprintf("%s/%s", pipelineCILogPath, namespace)
	err := os.RemoveAll(namespaceDir)
	if err != nil {
		return err
	}
	return nil
}

// UpdateDeployAndStsServiceAccount
//
// This function is used to update the service account token to false for
// deployment and statefulset,
// This is used to avoid the service account token to be mounted in the pod
//
// this function should be called after applying the helm chart in case of
// creation and the upgrading
func UpdateDeployAndStsServiceAccount(clientSet *kubernetes.Clientset, ctx context.Context, input *model.PluginRequest, addon bool) error {
	var deployName string
	if !addon && input.Env.ServiceType == 2 {
		return nil
	}
	deployName = fmt.Sprintf("%s-%s", GetReleaseId(input.Env), input.Env.Application.Plugin.Name)
	if addon {
		deployName = fmt.Sprintf("%s-%s", GetAddOnRelease(input), input.AddOn.PluginVersion.Plugin.Name)
	}
	logrus.Info(deployName, "deployName to update the service account token to false")
	falseVal := false
	deploy, err := clientSet.AppsV1().Deployments(GetNamespace(input.Env)).Get(ctx, deployName, metav1.GetOptions{})
	if err != nil {
		if !strings.Contains(err.Error(), "not found") {
			logrus.Errorf("error in getting deployment for setting the service account token to false :: %s", err)
		}
		logrus.Errorf("deployment not found for setting the service account token to false :: %s", err)
	} else {
		bind := false
		if ann := deploy.Annotations; ann != nil {
			if val, ok := deploy.Annotations["01cloud.io/sa-binding"]; ok && val == "true" {
				bind = true
			}
		}
		if !bind {
			deploy.Spec.Template.Spec.AutomountServiceAccountToken = &falseVal
			_, err = clientSet.AppsV1().Deployments(GetNamespace(input.Env)).Update(ctx, deploy, metav1.UpdateOptions{})
			if err != nil {
				logrus.Errorf("error in updating deployment for setting the service account token to false :: %s", err)
			}
			logrus.Infof("deployment updated successfully for setting the service account token to false")
		}
	}
	statefulSets, err := clientSet.AppsV1().StatefulSets(GetNamespace(input.Env)).List(ctx, metav1.ListOptions{})
	if err != nil {
		if !strings.Contains(err.Error(), "not found") {
			logrus.Errorf("error in getting statefulsets :: %s", err)
		}
		logrus.Errorf("statefulsets not found for setting the service account token to false :: %s", err)
	} else {
		// loop through the statefulsets and update the service account token to false
		for _, stateful := range statefulSets.Items {
			bind := false
			if ann := stateful.Annotations; ann != nil {
				if val, ok := stateful.Annotations["01cloud.io/sa-binding"]; ok && val == "true" {
					bind = true
				}
			}
			if !bind {
				stateful.Spec.Template.Spec.AutomountServiceAccountToken = &falseVal
				_, err = clientSet.AppsV1().StatefulSets(GetNamespace(input.Env)).Update(ctx, &stateful, metav1.UpdateOptions{})
				if err != nil {
					logrus.Errorf("error in updating statefulset for setting the service account token to false :: %s", err)
				}
				logrus.Infof("statefulset updated successfully for setting the service account token to false")
			}
		}
	}
	return err
}
