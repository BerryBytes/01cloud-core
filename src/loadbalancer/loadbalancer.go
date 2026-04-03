package loadbalancer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"

	"01cloud-core/src"
	"01cloud-core/src/agent"
	"01cloud-core/utils/constants"

	store "github.com/berrybytes/01cloud-store"
	yml "sigs.k8s.io/yaml"

	"01cloud-core/model"
	"01cloud-core/utils"

	helperV2 "01cloud-core/utils/helper"

	"github.com/sirupsen/logrus"
	helm3loader "helm.sh/helm/v3/pkg/chart/loader"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/serializer/yaml"
	yamlutil "k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/restmapper"
	"k8s.io/client-go/tools/clientcmd"
)

var sClient = store.NewStore()

type Interface interface {
	GetConfig() kubernetes.Interface
	UpdateLoadBalancerStatus() kubernetes.Interface
	CreateLoadBalancer() string
	DeleteLoadBalancer() string
	CreateIssuer() error
	DeleteIssuer() error
}

type Services struct {
	LoadBalancer *model.LoadBalancer
}

func New(input *model.LoadBalancer) *Services {
	return &Services{
		LoadBalancer: input,
	}
}
func (services *Services) GetConfig() kubernetes.Interface {
	clientSet, _, err := utils.GetActionConfigFromCluster(services.LoadBalancer)
	if err != nil {
		logrus.Error(err)
	}
	return clientSet
}

func (services *Services) CreateIssuer() error {
	contourNamespace := utils.GetContourNamespace(services.LoadBalancer)
	namespace := "custom-domain-ingressroutes"
	apiVersion, kind := utils.GetAPIVersion("issuers")
	issuer := map[string]interface{}{
		"apiVersion": apiVersion,
		"kind":       kind,
		"metadata": map[string]interface{}{
			"name":      fmt.Sprintf("%s-issuer", contourNamespace),
			"namespace": "custom-domain-ingressroutes",
		},
		"spec": map[string]interface{}{
			"acme": map[string]interface{}{
				"email": "admin@01cloud.com",
				"privateKeySecretRef": map[string]interface{}{
					"name": "custom-domain-letsencrypt-production",
				},
				"server": "https://acme-v02.api.letsencrypt.org/directory",
				"solvers": []map[string]interface{}{
					{
						"http01": map[string]interface{}{
							"ingress": map[string]interface{}{"class": contourNamespace},
						},
					},
				},
			},
		},
	}
	b, _ := yml.Marshal(issuer)
	logrus.Debugln(string(b))
	config, err := clientcmd.BuildConfigFromFlags("", services.LoadBalancer.Cluster.ConfigPath)
	if err != nil {
		return err
	}
	unstructuredObj := &unstructured.Unstructured{Object: issuer}
	dd, err := dynamic.NewForConfig(config)
	if err != nil {
		logrus.Error("DYNAMIC CONFIG")
		logrus.Error(err)
		return err
	}
	deploymentRes := utils.GetGroupVersionResource("issuers")

	_, err = dd.Resource(deploymentRes).Namespace(namespace).Create(context.Background(), unstructuredObj, metav1.CreateOptions{})
	if err != nil {
		return err
	}
	return nil
}

func (services *Services) DeleteIssuer() error {
	contourNamespace := utils.GetContourNamespace(services.LoadBalancer)
	namespace := "custom-domain-ingressroutes"
	name := fmt.Sprintf("%s-issuer", contourNamespace)
	config, err := clientcmd.BuildConfigFromFlags("", services.LoadBalancer.Cluster.ConfigPath)
	if err != nil {
		return err
	}
	dd, err := dynamic.NewForConfig(config)
	if err != nil {
		logrus.Error("DYNAMIC CONFIG")
		logrus.Error(err)
		return err
	}
	deploymentRes := utils.GetGroupVersionResource("issuers")
	err = dd.Resource(deploymentRes).Namespace(namespace).Delete(context.Background(), name, metav1.DeleteOptions{})
	if err != nil {
		logrus.Error("CREATE RESOURCE")
		logrus.Error(err)
		return err
	}
	return nil
}

func (services *Services) CreateLoadBalancer1() error {
	err := services.createDestroyIngressController(true)
	if err != nil {
		helperV2.SendErrorMessage(services.LoadBalancer.Cluster.ClusterRequestID, constants.ERROR_INGRESS_CONTROLLER, err)
		return errors.New(MessageCreateLoadBalancerFailed)
	}
	err = services.CreateIssuer()
	if err != nil {
		helperV2.SendErrorMessage(services.LoadBalancer.Cluster.ClusterRequestID, constants.ERROR_CREATE_ISSUER, err)
		return errors.New(MessageCreateLoadBalancerFailed)
	}
	return nil
}

func (services *Services) UpdateLoadBalancerStatus(clientSet kubernetes.Interface) error {
	ctx := context.Background()
	globalCtx, globalCancel := context.WithCancel(ctx)
	defer globalCancel()
	namespace := utils.GetContourNamespace(services.LoadBalancer)
	service, err := clientSet.CoreV1().Services(namespace).List(globalCtx, metav1.ListOptions{
		LabelSelector: "app.kubernetes.io/component=envoy",
	})
	var svc corev1.Service
	if err == nil && len(service.Items) > 0 {
		svc = service.Items[0]
	}
	data, err := clientSet.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
	status := ""
	if err == nil {
		for _, pod := range data.Items {
			if status == "" || string(pod.Status.Phase) != constants.StatusRunning {
				status = string(pod.Status.Phase)
			}
		}
	}
	if status == constants.StatusCompleted {
		status = constants.StatusRunning
	}
	err = sClient.Loadbalancer().StoreLoadBalancerStatus(namespace, map[string]interface{}{
		"name":      namespace,
		"namespace": namespace,
		"status":    status,
		"service":   svc,
	})
	if err != nil {
		logrus.Error(err)
	}
	return errors.New("loadbalancer log updated")
}
func (services *Services) createDestroyIngressController(create bool) error {
	b, err := os.ReadFile("./contour-dev.yaml")
	if err != nil {
		logrus.Errorln(err)
		return err
	}
	manifest := string(b)
	namespace := utils.GetContourNamespace(services.LoadBalancer)
	manifest = strings.ReplaceAll(manifest, "ENVIRONMENT_NAME", os.Getenv("GCLOUD_NAMESPACE"))
	manifest = strings.ReplaceAll(manifest, "CLIENT_NAMESPACE", namespace)
	if services.LoadBalancer != nil && services.LoadBalancer.Cluster != nil && services.LoadBalancer.Cluster.DNS.ID != 0 {
		manifest = strings.ReplaceAll(manifest, "CLIENT_ZONE", services.LoadBalancer.Cluster.DNS.ZoneID)
		manifest = strings.ReplaceAll(manifest, "CLIENT_DNS_ZONE", services.LoadBalancer.Cluster.DNS.BaseDomain)
		manifest = strings.ReplaceAll(manifest, "CLIENT_PROJECT_NAME", services.LoadBalancer.Cluster.DNS.ProjectId)
		manifest = strings.ReplaceAll(manifest, "CLIENT_PROVIDER", services.LoadBalancer.Cluster.DNS.Provider)
	}

	manifest = strings.ReplaceAll(manifest, "HOST_PORT_SSL", fmt.Sprintf("%d", (32000)+services.LoadBalancer.ID%(32000)))
	manifest = strings.ReplaceAll(manifest, "HOST_PORT", fmt.Sprintf("%d", services.LoadBalancer.ID%(32000)))
	config, err := clientcmd.BuildConfigFromFlags("", services.LoadBalancer.Cluster.ConfigPath)
	if err != nil {
		logrus.Errorln(err)
		return err
	}

	c, err := kubernetes.NewForConfig(config)
	if err != nil {
		return err
	}
	dd, err := dynamic.NewForConfig(config)
	if err != nil {
		return err
	}

	decoder := yamlutil.NewYAMLOrJSONDecoder(bytes.NewReader([]byte(manifest)), 100)
	for {
		var rawObj runtime.RawExtension
		if err = decoder.Decode(&rawObj); err != nil {
			break
		}

		obj, gvk, err := yaml.NewDecodingSerializer(unstructured.UnstructuredJSONScheme).Decode(rawObj.Raw, nil, nil)
		if err != nil {
			logrus.Error(err)
		}
		unstructuredMap, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
		if err != nil {
			return err
		}
		unstructuredObj := &unstructured.Unstructured{Object: unstructuredMap}
		gr, err := restmapper.GetAPIGroupResources(c.Discovery())
		if err != nil {
			return err
		}

		mapper := restmapper.NewDiscoveryRESTMapper(gr)
		mapping, err := mapper.RESTMapping(gvk.GroupKind(), gvk.Version)
		if err != nil {
			return err
		}

		var dri dynamic.ResourceInterface
		if mapping.Scope.Name() == meta.RESTScopeNameNamespace {
			//if unstructuredObj.GetNamespace() == "" {
			unstructuredObj.SetNamespace(namespace)
			//}
			dri = dd.Resource(mapping.Resource).Namespace(unstructuredObj.GetNamespace())
		} else {
			dri = dd.Resource(mapping.Resource)
		}
		if create {
			if _, err := dri.Create(context.Background(), unstructuredObj, metav1.CreateOptions{}); err != nil {
				return err
			}
		} else {
			if unstructuredObj.GetKind() == "Namespace" || unstructuredObj.GetKind() == "ClusterRoleBinding" || unstructuredObj.GetKind() == "ClusterRole" {
				if err := dri.Delete(context.Background(), unstructuredObj.GetName(), metav1.DeleteOptions{}, ""); err != nil {
					logrus.Error(err)
				}
			}
		}
	}
	if err != io.EOF {
		return err
	}
	return nil
}

func (services *Services) CreateLoadBalancer() error {
	clientSet, actionConfig, err := utils.GetActionConfigFromCluster(services.LoadBalancer)
	if err != nil {
		return err
	}
	namespace := utils.GetContourNamespace(services.LoadBalancer)
	nsSpec := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: namespace,
		}}
	_, err = clientSet.CoreV1().Namespaces().Create(context.Background(), nsSpec, metav1.CreateOptions{})
	if err != nil {
		logrus.Errorf("unable to create namespace%v", err)
		return err
	}
	lbUrl := os.Getenv("LB_CONTOUR_URL")
	if lbUrl == "" {
		lbUrl = "https://berrybytes.github.io/helm-chart-org/packages/contour/v10.2.2/contour-10.2.2.tgz"
	}
	dat, err := http.Get(lbUrl)
	if err != nil {
		logrus.Error("read error :: ", err)
		return err
	}
	chart, err := helm3loader.LoadArchive(dat.Body)
	if err != nil {
		logrus.Error("load error :: ", err)
		return err
	}
	value := chart.Values
	src.SetValues(value, namespace, "contour", "ingressClass", "name")
	src.SetValues(value, false, "contour", "ingressClass", "default")
	src.SetValues(value, false, "envoy", "useHostPort")
	res, _ := yml.Marshal(value)
	_, err = agent.CreateRelease(actionConfig, namespace, namespace, string(res), chart)
	if err != nil {
		return err
	}
	err = services.CreateIssuer()
	if err != nil {
		helperV2.SendErrorMessage(services.LoadBalancer.Cluster.ClusterRequestID, constants.ERROR_CREATE_ISSUER, err)
		return errors.New(MessageCreateLoadBalancerFailed)
	}
	dnsBase := services.LoadBalancer.Cluster.DNS.BaseDomain
	watcher, _ := clientSet.CoreV1().Services(namespace).Watch(context.Background(), metav1.ListOptions{
		LabelSelector: "app.kubernetes.io/component=envoy",
	})
	for event := range watcher.ResultChan() {
		service, ok := event.Object.(*corev1.Service)
		if !ok {
			log.Println("Failed to cast object to Service")
			continue
		}
		switch event.Type {
		case watch.Added, watch.Modified:
			if len(service.Status.LoadBalancer.Ingress) == 0 {
				continue
			}
			target := ""
			for _, ing := range service.Status.LoadBalancer.Ingress {
				target = ing.IP
			}
			nsSpec := &corev1.Namespace{
				ObjectMeta: metav1.ObjectMeta{
					Name: namespace,
					Annotations: map[string]string{
						"app.01cloud.io/dns_base":     dnsBase,
						"app.01cloud.io/dns_target":   target,
						"app.01cloud.io/dns_provider": services.LoadBalancer.Cluster.DNS.Provider,
						"app.01cloud.io/dns_type":     "A",
					},
				}}
			_, err = clientSet.CoreV1().Namespaces().Update(context.Background(), nsSpec, metav1.UpdateOptions{})
			if err != nil {
				logrus.Error("unable to upate namespace :: ", err)
				return err
			}
		}
	}
	return nil
}

func (services *Services) DeleteLoadBalancer1() error {
	if services.LoadBalancer.Cluster == nil {
		logrus.Errorln("cluster object nil")
		return errors.New("cluster object nil")
	}
	err := services.createDestroyIngressController(false)
	_ = services.DeleteIssuer()
	if err != nil {
		logrus.Errorln(err)
	}
	if err != nil {
		return errors.New("LoadBalancers Not Created")
	}
	return nil
}

func (services *Services) DeleteLoadBalancer() error {
	_, actionConfig, err := utils.GetActionConfigFromCluster(services.LoadBalancer)
	if err != nil {
		return err
	}
	namespace := utils.GetContourNamespace(services.LoadBalancer)
	err = agent.DeleteRelease(actionConfig, namespace, false)
	if err != nil {
		logrus.Error("error while deleting release :: ", err)
		return err
	}
	_ = services.DeleteIssuer()
	return nil
}

const (
	MessageCreateLoadBalancer       string = "Successfully created LoadBalancers"
	MessageDeleteLoadBalancer       string = "SuccessFully Deleted LoadBalancers"
	MessageCreateLoadBalancerFailed string = "LoadBalancers Not Created"
	MessageDeleteLoadBalancerFailed string = "Delete init container failed"
)
