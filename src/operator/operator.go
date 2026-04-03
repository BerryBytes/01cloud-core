package operator

import (
	"01cloud-core/connection"
	"01cloud-core/model"
	"01cloud-core/src"
	websocket2 "01cloud-core/src/websocket"
	"01cloud-core/utils"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"01cloud-core/utils/constants"
	helperV2 "01cloud-core/utils/helper"

	"github.com/sirupsen/logrus"
	apiv1 "k8s.io/api/core/v1"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

type OLMInterface interface {
	InstallOperator() error
	ReInstallOperator() error
	DestroyOperator() error
	StatusOperator() error
}

type OLMService struct {
	operatorRequest *model.OperatorRequest
}

func New(operatorRequest *model.OperatorRequest) (*OLMService, error) {
	return &OLMService{
		operatorRequest: operatorRequest,
	}, nil
}

func (os *OLMService) InstallOperator() error {
	if os.operatorRequest.Cluster == nil {
		return errors.New("cluster not found")
	}
	config, err := clientcmd.BuildConfigFromFlags("", os.operatorRequest.Cluster.ConfigPath)
	if err != nil {
		return err
	}
	client, err := dynamic.NewForConfig(config)
	if err != nil {
		logrus.Error(err)
		return err
	}
	clientK, err := kubernetes.NewForConfig(config)
	if err != nil {
		logrus.Error(err)
	}
	globalCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	wsConn, mutex := connection.WebsocketConClusterRequest(os.operatorRequest.Cluster)
	defer connection.CloseWebsocketConn(wsConn)
	namespace := utils.GetOperatorNs(os.operatorRequest)
	if !os.operatorRequest.GlobalOperator {
		clientK, err := kubernetes.NewForConfig(config)
		if err != nil {
			logrus.Error(err)
			return err
		}
		_, err = clientK.CoreV1().Namespaces().Get(context.Background(), namespace, v1.GetOptions{})
		if err != nil {
			nsSpec := &apiv1.Namespace{ObjectMeta: v1.ObjectMeta{
				Namespace: namespace,
				Name:      namespace,
			}}
			_, err = clientK.CoreV1().Namespaces().Create(context.Background(), nsSpec, v1.CreateOptions{})
			if err != nil {
				logrus.Error("unable to create namespace: ", err)
				helperV2.SendErrorMessage(os.operatorRequest.Cluster.ClusterRequestID, constants.ERROR_CREATE_NAMESPACE, err)
				return err
			}
		}
		operatorGroup := map[string]interface{}{
			"apiVersion": "operators.coreos.com/v1",
			"kind":       "OperatorGroup",
			"metadata": map[string]interface{}{
				"name":      os.operatorRequest.PackageName,
				"namespace": namespace,
			},
			"spec": map[string]interface{}{
				"targetNamespaces": []string{
					namespace,
				},
			},
		}
		unstructuredObj := &unstructured.Unstructured{Object: operatorGroup}
		deploymentRes := schema.GroupVersionResource{Group: "operators.coreos.com", Version: "v1", Resource: "operatorgroups"}
		_, err = client.Resource(deploymentRes).Namespace(namespace).Create(context.Background(), unstructuredObj, v1.CreateOptions{})
		if err != nil {
			logrus.Error("CREATE OPERATOR GROUP ERROR: ", err)
			helperV2.SendErrorMessage(os.operatorRequest.Cluster.ClusterRequestID, constants.ERROR_CREATE_OPERATOR, err)
			return err
		}
	}
	subscription := map[string]interface{}{
		"apiVersion": "operators.coreos.com/v1alpha1",
		"kind":       "Subscription",
		"metadata": map[string]interface{}{
			"name":      os.operatorRequest.PackageName,
			"namespace": namespace,
		},
		"spec": map[string]interface{}{
			"channel":             os.operatorRequest.Channel,
			"name":                os.operatorRequest.PackageName,
			"source":              "operatorhubio-catalog",
			"sourceNamespace":     "olm",
			"installPlanApproval": os.operatorRequest.InstallPlanApproval,
		},
	}
	go src.FetchOperatorEvents(globalCtx, clientK, wsConn, mutex, os.operatorRequest)
	unstructuredObjS := &unstructured.Unstructured{Object: subscription}
	deploymentResS := schema.GroupVersionResource{Group: "operators.coreos.com", Version: "v1alpha1", Resource: "subscriptions"}
	_, err = client.Resource(deploymentResS).Namespace(namespace).Create(context.Background(), unstructuredObjS, v1.CreateOptions{})
	if err != nil {
		logrus.Error("Create error: ", err)
		helperV2.SendErrorMessage(os.operatorRequest.Cluster.ClusterRequestID, constants.ERROR_CREATE_OPERATOR, err)
		return err
	}
	time.Sleep(time.Minute)
	return nil
}

func (os *OLMService) DestroyOperator() error {
	if os.operatorRequest.Cluster == nil {
		return errors.New("cluster not found")
	}
	config, err := clientcmd.BuildConfigFromFlags("", os.operatorRequest.Cluster.ConfigPath)
	if err != nil {
		return err
	}
	client, err := dynamic.NewForConfig(config)
	if err != nil {
		logrus.Error(err)
		return err
	}
	clientK, err := kubernetes.NewForConfig(config)
	if err != nil {
		logrus.Error(err)
		return err
	}
	namespace := utils.GetOperatorNs(os.operatorRequest)
	subRes := schema.GroupVersionResource{Group: "operators.coreos.com", Version: "v1alpha1", Resource: "subscriptions"}
	err = client.Resource(subRes).Namespace(namespace).Delete(context.Background(), os.operatorRequest.PackageName, v1.DeleteOptions{})
	if err != nil {
		logrus.Error("Sub Destroy error: ", err)
		return err
	}
	csvRes := schema.GroupVersionResource{Group: "operators.coreos.com", Version: "v1alpha1", Resource: "clusterserviceversions"}
	_ = client.Resource(csvRes).Namespace(namespace).Delete(context.Background(), os.operatorRequest.OperatorDetails["operator"].(map[string]interface{})["name"].(string), v1.DeleteOptions{})
	if !os.operatorRequest.GlobalOperator {
		deploymentRes := schema.GroupVersionResource{Group: "operators.coreos.com", Version: "v1", Resource: "operatorgroups"}
		_ = client.Resource(deploymentRes).Namespace(namespace).Delete(context.Background(), os.operatorRequest.PackageName, v1.DeleteOptions{})
		_ = clientK.CoreV1().Namespaces().Delete(context.Background(), namespace, v1.DeleteOptions{})
	}
	time.Sleep(time.Minute)
	return nil
}

func (os *OLMService) StatusOperator() error {
	if os.operatorRequest.Cluster == nil {
		return errors.New("cluster not found")
	}
	config, err := clientcmd.BuildConfigFromFlags("", os.operatorRequest.Cluster.ConfigPath)
	if err != nil {
		return err
	}
	dd, err := dynamic.NewForConfig(config)
	if err != nil {
		logrus.Error(err)
		return err
	}
	deploymentRes := schema.GroupVersionResource{Group: "operators.coreos.com", Version: "v1alpha1", Resource: "clusterserviceversions"}

	//var lists []map[string]interface{}
	namespaces := os.operatorRequest.OperatorDetails["data"].([]interface{})
	wsConn, mutex := connection.WebsocketConClusterRequest(os.operatorRequest.Cluster)
	defer connection.CloseWebsocketConn(wsConn)
	for i := 0; i < 3; i++ {
		for _, data := range namespaces {
			ns, ok := data.(string)
			if !ok {
				continue
			}
			uList, err := dd.Resource(deploymentRes).Namespace(ns).List(context.Background(), v1.ListOptions{})
			if err != nil {
				logrus.Error("List error: ", err)
				continue
			}
			for _, u := range uList.Items {
				if phase, ok, _ := NestedField(u.Object, "status", "phase"); ok {
					name := u.GetName()
					logrus.Debug("Name: ", name, " Phase: ", phase)
					websocket2.EmitOperatorMessage(name, phase.(string), wsConn, mutex)
				}
			}
		}
		time.Sleep(time.Second * 10)
	}
	return nil
}

func (os *OLMService) ReInstallOperator() error {
	err := os.DestroyOperator()
	if err != nil {
		logrus.Error("Reinstall error: ", err)
		return err
	}
	time.Sleep(time.Second * 15)
	return os.InstallOperator()
}

func NestedField(obj map[string]interface{}, fields ...string) (interface{}, bool, error) {
	var val interface{} = obj

	for i, field := range fields {
		if val == nil {
			return nil, false, nil
		}
		if m, ok := val.(map[string]interface{}); ok {
			val, ok = m[field]
			if !ok {
				return nil, false, nil
			}
		} else {
			return nil, false, fmt.Errorf("%v accessor error: %v is of the type %T, expected map[string]interface{}", jsonPath(fields[:i+1]), val, val)
		}
	}
	return val, true, nil
}

func jsonPath(fields []string) string {
	return "." + strings.Join(fields, ".")
}
