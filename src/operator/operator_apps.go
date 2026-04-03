package operator

import (
	"01cloud-core/connection"
	"01cloud-core/model"
	"01cloud-core/src"
	"01cloud-core/utils"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	websocket2 "01cloud-core/src/websocket"

	store "github.com/berrybytes/01cloud-store"
	"github.com/sirupsen/logrus"
	corev1 "k8s.io/api/core/v1"
	k8serr "k8s.io/apimachinery/pkg/api/errors"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/yaml"
)

var sClient = store.NewStore()

type OeratorEnvironmentInterface interface {
	CreateRelease() error
	DestroyRelease() error
	UpdateRelease() error
}

type OperatorAppService struct {
	environment *model.Environment
}

func NewOperatorAppService(environment *model.Environment) (*OperatorAppService, error) {
	return &OperatorAppService{
		environment: environment,
	}, nil
}

func (os *OperatorAppService) CreateRelease() error {
	globalCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client, _, err := utils.GetActionConfig(os.environment)
	if err != nil {
		return err
	}
	if os.environment.Operators == nil {
		return errors.New("operators field must not be nil")
	}
	namespace, err := os.createNamespace(globalCtx, client)
	if err != nil {
		return err
	}
	wsConn, mutex := connection.WebsocketConn(os.environment)
	defer connection.CloseWebsocketConn(wsConn)
	go src.FetchEventsWithNS(globalCtx, client, wsConn, mutex, namespace)
	manifests := utils.ConvertInterfaceToMapArray(os.environment.OperatorPayload)
	for _, mp := range manifests {
		manifest, err := yaml.Marshal(mp)
		if err != nil {
			logrus.Info("err yaml marshal err ", err)
		}
		logrus.Debug("---operator manifest---")
		logrus.Debug(string(manifest))
		// Decode the resource
		obj := &unstructured.Unstructured{}
		err = yaml.Unmarshal(manifest, obj)
		if err != nil {
			return err
		}
		switch obj.GetKind() {
		case "Secret":
			err = createOrUpdateSecret(globalCtx, client, namespace, manifest)
			if err != nil {
				logrus.Error("create operator secret error :: ", err)
			}
		case "ConfigMap":
			err = createOrUpdateConfigMap(globalCtx, client, namespace, manifest)
			if err != nil {
				logrus.Error("create operator configmap error :: ", err)
			}
		case "PersistentVolumeClaim":
			err = createOrUpdatePersistVolumeClaim(globalCtx, client, namespace, manifest)
			if err != nil {
				logrus.Error("create operator pvc error :: ", err)
			}
		default:
			dd, deploymentRes, err := os.getClientAndResource(mp)
			if err != nil {
				return err
			}
			unstructuredObj := &unstructured.Unstructured{Object: utils.ConvertByteToMapStringInterface(manifest)}
			_, err = dd.Resource(*deploymentRes).Namespace(namespace).Create(globalCtx, unstructuredObj, v1.CreateOptions{})
			if err != nil {
				logrus.Error("create operator env error occurs :: ", err)
				return err
			}
		}
	}
	inputData, _ := json.Marshal(os.environment)
	go func(inputdata []byte) {
		err = src.UpdateEnvironmentState(inputdata)
		if err != nil {
			logrus.Error("operator status issue :: ", err)
		}
	}(inputData)
	time.Sleep(time.Minute)
	return nil
}

func (os *OperatorAppService) DestroyRelease() error {
	if os.environment.Operators == nil {
		return errors.New("operator manifest nil")
	}
	namespace := os.environment.Operators["package_name"].(string)
	client, _, err := utils.GetActionConfig(os.environment)
	if err != nil {
		logrus.Error("action config fetch event error", err)
		return err
	}
	globalCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	wsConn, mutex := connection.WebsocketConn(os.environment)
	defer connection.CloseWebsocketConn(wsConn)
	go src.FetchEventsWithNS(globalCtx, client, wsConn, mutex, namespace)
	manifests := utils.ConvertInterfaceToMapArray(os.environment.OperatorPayload)
	for _, mp := range manifests {
		if mp["kind"].(string) == "Secret" || mp["kind"].(string) == "ConfigMap" || mp["kind"].(string) == "PersistentVolumeClaim" {
			continue
		}
		dd, deploymentRes, err := os.getClientAndResource(mp)
		if err != nil {
			return err
		}
		opName, ok, err := NestedField(mp, "metadata", "name")
		if !ok {
			return err
		}
		err = dd.Resource(*deploymentRes).Namespace(namespace).Delete(globalCtx, opName.(string), v1.DeleteOptions{})
		if err != nil {
			logrus.Error("DESTROY MANIFEST: ", err)
			return err
		}
	}
	DeleteAllByNS(namespace)
	err = sClient.ReleaseInfo().DeleteReleaseMeta(namespace)
	if err != nil {
		logrus.Error(err)
	}
	time.Sleep(time.Minute)
	return nil
}

func (os *OperatorAppService) UpdateRelease() error {
	globalCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client, _, err := utils.GetActionConfig(os.environment)
	if err != nil {
		return err
	}
	if os.environment.Operators == nil {
		return errors.New("operators field must not be nil")
	}
	namespace, err := os.createNamespace(globalCtx, client)
	if err != nil {
		return err
	}
	wsConn, mutex := connection.WebsocketConn(os.environment)
	defer connection.CloseWebsocketConn(wsConn)
	go src.FetchEventsWithNS(globalCtx, client, wsConn, mutex, namespace)
	manifests := utils.ConvertInterfaceToMapArray(os.environment.OperatorPayload)
	for _, mp := range manifests {
		manifest, err := yaml.Marshal(mp)
		if err != nil {
			logrus.Info("err yaml marshal err ", err)
		}
		logrus.Debug("---operator manifest---")
		logrus.Debug(string(manifest))
		// Decode the resource
		obj := &unstructured.Unstructured{}
		err = yaml.Unmarshal(manifest, obj)
		if err != nil {
			return err
		}
		switch obj.GetKind() {
		case "Secret":
			err = createOrUpdateSecret(globalCtx, client, namespace, manifest)
			if err != nil {
				logrus.Error("create operator secret error :: ", err)
			}
		case "ConfigMap":
			err = createOrUpdateConfigMap(globalCtx, client, namespace, manifest)
			if err != nil {
				logrus.Error("create operator configmap error :: ", err)
			}
		case "PersistentVolumeClaim":
			err = createOrUpdatePersistVolumeClaim(globalCtx, client, namespace, manifest)
			if err != nil {
				logrus.Error("create operator pvc error :: ", err)
			}
		default:
			dd, deploymentRes, err := os.getClientAndResource(mp)
			if err != nil {
				return err
			}
			unstructuredObj := &unstructured.Unstructured{Object: utils.ConvertByteToMapStringInterface(manifest)}
			_, err = dd.Resource(*deploymentRes).Namespace(namespace).Create(globalCtx, unstructuredObj, v1.CreateOptions{})
			if err != nil {
				logrus.Error("create operator env error occurs :: ", err)
				return err
			}
		}
	}
	time.Sleep(time.Minute)
	return nil
}

func (os *OperatorAppService) FetchOperatorServiceDetail() error {
	input := os.environment
	wsConn, mutex := connection.WebsocketConn(input)
	defer connection.CloseWebsocketConn(wsConn)
	_, clientset, err := utils.InitCluster(&input.Application.Cluster)
	if err != nil {
		return errors.New("unable to connect to cluster, config file not found")
	}
	if input.Operators == nil {
		err = errors.New("operators field must not be nil")
		logrus.Error(err)
		return err
	}
	namespace := input.Operators["namespace"].(string)
	service, err := clientset.CoreV1().Services(namespace).List(context.Background(), v1.ListOptions{})
	if err != nil {
		return fmt.Errorf("service not found error :: %v", err)
	}
	websocket2.EmitServiceDetail(service, namespace, wsConn, mutex)
	err = sClient.Service().StoreServiceData(service, namespace)
	if err != nil {
		logrus.Error("store operator service error :: ", err)
	}
	return nil
}

func (os *OperatorAppService) getClientAndResource(operatorGroup map[string]interface{}) (dynamic.Interface, *schema.GroupVersionResource, error) {
	config, err := clientcmd.BuildConfigFromFlags("", os.environment.Application.Cluster.ConfigPath)
	if err != nil {
		logrus.Error(err)
		return nil, nil, err
	}
	dd, err := dynamic.NewForConfig(config)
	if err != nil {
		logrus.Error(err)
		return nil, nil, err
	}
	deploymentRes := schema.GroupVersionResource{Group: operatorGroup["apiVersion"].(string), Resource: strings.ToLower(operatorGroup["kind"].(string) + "s")}
	return dd, &deploymentRes, nil
}

func DeleteAllByNS(namespace string) {
	sClient := store.NewStore()
	err := sClient.PodState().DeletePodData(namespace)
	if err != nil {
		logrus.Error(err)
	}
	sClient.PodState().DeletePodState(namespace)
	err = sClient.Certificate().DeleteCertificateDetail(namespace)
	if err != nil {
		logrus.Error(err)
	}
	err = sClient.Storage().DeleteStorageData(namespace)
	if err != nil {
		logrus.Error(err)
	}
	err = sClient.Event().DeleteEventData(namespace)
	if err != nil {
		logrus.Error(err)
	}
	err = sClient.Service().DeleteServiceData(namespace)
	if err != nil {
		logrus.Error(err)
	}
	err = sClient.EnvironmentLog().DeleteEnvironmentLogs(namespace)
	if err != nil {
		logrus.Error(err)
	}
}

func (os *OperatorAppService) createNamespace(ctx context.Context, client *kubernetes.Clientset) (string, error) {
	namespace := os.environment.Operators["package_name"].(string)
	_, err := client.CoreV1().Namespaces().Get(ctx, namespace, v1.GetOptions{})
	if err != nil {
		if os.environment.Operators["global_operator"].(bool) {
			err = src.CreateNamespace(ctx, client, os.environment)
		} else {
			nsSpec := src.SetUpNamespaceSpec(namespace, os.environment)
			_, err = client.CoreV1().Namespaces().Update(ctx, nsSpec, v1.UpdateOptions{})
		}
		if err != nil {
			return "", err
		}
	}
	return namespace, nil
}

func createOrUpdateSecret(ctx context.Context, client *kubernetes.Clientset, namespace string, manifest []byte) error {
	secret := &corev1.Secret{}
	err := yaml.Unmarshal(manifest, secret)
	if err != nil {
		return err
	}
	existingSecret, err := client.CoreV1().Secrets(namespace).Get(ctx, secret.Name, v1.GetOptions{})
	if err != nil {
		if k8serr.IsNotFound(err) {
			_, err = client.CoreV1().Secrets(namespace).Create(ctx, secret, v1.CreateOptions{})
			if err != nil {
				return err
			}
			logrus.Infof("Secret %s created in namespace %s\n", secret.Name, namespace)
			return nil
		}
		return err
	}
	existingSecret.Data = secret.Data
	_, err = client.CoreV1().Secrets(namespace).Update(ctx, existingSecret, v1.UpdateOptions{})
	if err != nil {
		return err
	}
	logrus.Infof("Secret %s updated in namespace %s\n", secret.Name, namespace)
	return nil
}

func createOrUpdateConfigMap(ctx context.Context, client *kubernetes.Clientset, namespace string, manifest []byte) error {
	configMap := &corev1.ConfigMap{}
	err := yaml.Unmarshal(manifest, configMap)
	if err != nil {
		return err
	}
	existingConfigMap, err := client.CoreV1().ConfigMaps(namespace).Get(ctx, configMap.Name, v1.GetOptions{})
	if err != nil {
		if k8serr.IsNotFound(err) {
			_, err = client.CoreV1().ConfigMaps(namespace).Create(ctx, configMap, v1.CreateOptions{})
			if err != nil {
				return err
			}
			logrus.Infof("ConfigMap %s created in namespace %s\n", configMap.Name, namespace)
			return nil
		}
		return err
	}
	existingConfigMap.Data = configMap.Data
	_, err = client.CoreV1().ConfigMaps(namespace).Update(ctx, existingConfigMap, v1.UpdateOptions{})
	if err != nil {
		return err
	}
	logrus.Infof("ConfigMap %s updated in namespace %s\n", configMap.Name, namespace)
	return nil
}

func createOrUpdatePersistVolumeClaim(ctx context.Context, client *kubernetes.Clientset, namespace string, manifest []byte) error {
	pvc := &corev1.PersistentVolumeClaim{}
	err := yaml.Unmarshal(manifest, pvc)
	if err != nil {
		return err
	}
	existingPVC, err := client.CoreV1().PersistentVolumeClaims(namespace).Get(ctx, pvc.Name, v1.GetOptions{})
	if err != nil {
		if k8serr.IsNotFound(err) {
			_, err = client.CoreV1().PersistentVolumeClaims(namespace).Create(ctx, pvc, v1.CreateOptions{})
			if err != nil {
				return err
			}
			logrus.Infof("PersistentVolumeClaim %s created in namespace %s\n", pvc.Name, namespace)
		}
		return err
	}
	pvc.ResourceVersion = existingPVC.ResourceVersion
	_, err = client.CoreV1().PersistentVolumeClaims(namespace).Update(ctx, pvc, v1.UpdateOptions{})
	if err != nil {
		return err
	}
	logrus.Infof("PersistentVolumeClaim %s updated in namespace %s\n", pvc.Name, namespace)
	return nil
}
