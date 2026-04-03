package src

import (
	"context"
	"fmt"
	"os"
	"strings"

	"01cloud-core/connection"
	"01cloud-core/utils"
	"01cloud-core/utils/constants"
	helperV2 "01cloud-core/utils/helper"

	"github.com/sirupsen/logrus"
	yml "sigs.k8s.io/yaml"

	"01cloud-core/model"

	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

func createRootHttpProxy(clientSet kubernetes.Interface, input *model.PluginRequest) error {
	if input.AddOn != nil {
		isExternal, err := checkIfExternalService(clientSet, input)
		if err != nil {
			return err
		}
		if !isExternal {
			return nil
		}
	}
	httpproxy := getHttpProxyManifest(input)
	name := fmt.Sprintf("%s-root-httpproxy", utils.GetNamespace(input.Env))
	clients_fqdn := input.Env.Variables["clients_fqdn"]
	if clients_fqdn != nil {
		if input.Env.LoadBalancer != nil {
			err := linkCustomLoadBalancer(clientSet, input.Env)
			if err != nil {
				logrus.Errorln(err)
				err = PatchCustomHttpRoute(clientSet, input)
				logrus.Errorln(err)
			}
		} else {
			err := PatchCustomHttpRoute(clientSet, input)
			logrus.Errorln(err)
		}
	}
	config, err := clientcmd.BuildConfigFromFlags("", input.Env.Application.Cluster.ConfigPath)
	if err != nil {
		return err
	}
	unstructuredObj := &unstructured.Unstructured{Object: httpproxy}
	dd, err := dynamic.NewForConfig(config)
	if err != nil {
		return err
	}
	deploymentRes := schema.GroupVersionResource{Group: "projectcontour.io", Version: "v1", Resource: "httpproxies"}
	_, err = dd.Resource(deploymentRes).Namespace("default").Get(context.Background(), name, v1.GetOptions{})
	logrus.Errorln(err)
	if err != nil {
		result, err := dd.Resource(deploymentRes).Namespace("default").Create(context.Background(), unstructuredObj, v1.CreateOptions{})
		if err != nil {
			return err
		}
		logrus.Debugf("Resource result :: %v", result)
	} else {
		_ = InstallHttpRoute(clientSet, input)
	}
	return nil
}

func destroyRootHttpProxy(clientSet kubernetes.Interface, input *model.PluginRequest) error {
	name := fmt.Sprintf("%s-root-httpproxy", utils.GetNamespace(input.Env))
	config, err := clientcmd.BuildConfigFromFlags("", input.Env.Application.Cluster.ConfigPath)
	if err != nil {
		return err
	}

	dd, err := dynamic.NewForConfig(config)
	if err != nil {
		return err
	}
	deploymentRes := schema.GroupVersionResource{Group: "projectcontour.io", Version: "v1", Resource: "httpproxies"}
	err = dd.Resource(deploymentRes).Namespace("default").Delete(context.Background(), name, v1.DeleteOptions{})
	if err != nil {
		return err
	}
	clients_fqdn := input.Env.Variables["clients_fqdn"]
	if clients_fqdn != "" && input.Env.LoadBalancer != nil {
		err = unlinkCustomLoadBalancer(clientSet, input.Env)
		logrus.Errorln(err)
	}
	return nil
}

func getHttpProxyManifest(input *model.PluginRequest) map[string]interface{} {
	namespace := utils.GetNamespace(input.Env)
	contourName := "zerone"
	secretName := input.Env.Application.Cluster.DNS.TLS
	if secretName == "" {
		secretName = os.Getenv("TLS")
	}
	if input.Env.LoadBalancer != nil {
		contourName = utils.GetContourNamespace(input.Env.LoadBalancer)
		//secretName = fmt.Sprintf("%s-tls-cert", utils.GetReleaseId(input.Env))
	}
	name := fmt.Sprintf("%s-root-httpproxy", namespace)
	envHttpProxyName := fmt.Sprintf("%s-%s-ingress", utils.GetReleaseId(input.Env), input.Env.PluginVersion.Plugin.Name)
	if input.Env.ServiceType > 0 {
		envHttpProxyName = fmt.Sprintf("%s-%s", utils.GetReleaseId(input.Env), input.Env.PluginVersion.Plugin.Name)
	}

	if input.AddOn != nil {
		envHttpProxyName = fmt.Sprintf("%s-%s-ingress-%s", utils.GetAddOnRelease(input), input.AddOn.PluginVersion.Plugin.Name, input.AddOn.PluginVersion.Plugin.Name)
	}

	dnszone := input.Env.Application.Cluster.DNS.BaseDomain
	baseDomain := dnszone[:len(dnszone)-1]
	//baseDomain = fmt.Sprintf("%s.%s", GetClusterNamespace(input.Env.Application.Cluster),baseDomain)
	//baseDomain = fmt.Sprintf("%s.%s", GetClusterNamespace(input.Env.Application.Cluster),baseDomain)

	fqdn := fmt.Sprintf("%s.%s", namespace, baseDomain)
	srs := getRoutes(envHttpProxyName, namespace, "/")
	if input.AddOn != nil {
		srs = getRoutes(envHttpProxyName, namespace, fmt.Sprintf("/%s", input.AddOn.PluginVersion.Plugin.Name))
	}

	return map[string]interface{}{
		"apiVersion": "projectcontour.io/v1",
		"kind":       "HTTPProxy",
		"metadata": map[string]interface{}{
			"name":      name,
			"namespace": "default",
			"annotations": map[string]string{
				"projectcontour.io/ingress.class": contourName,
			},
		},
		"spec": map[string]interface{}{
			"virtualhost": map[string]interface{}{
				"fqdn": fqdn,
				"tls": map[string]interface{}{
					"secretName": secretName,
				},
			},
			"includes": srs,
		},
	}

}

func getRoutes(name string, namespace string, prefix string) []map[string]interface{} {
	srs := []map[string]interface{}{}
	mp := map[string]interface{}{
		"name":       name,
		"namespace":  namespace,
		"conditions": []map[string]interface{}{{"prefix": prefix}},
	}
	srs = append(srs, mp)
	return srs
}

func checkIfExternalService(clientsSet kubernetes.Interface, input *model.PluginRequest) (bool, error) {
	ctx := context.Background()
	namespace := utils.GetNamespace(input.Env)
	releaseId := utils.GetAddOnRelease(input)
	servicename := input.AddOn.PluginVersion.Plugin.Name
	service, err := clientsSet.CoreV1().Services(namespace).Get(ctx, fmt.Sprintf("%s-%s", releaseId, servicename), v1.GetOptions{})
	if err != nil {
		return false, err
	}
	if v, ok := service.Labels["externalAccess"]; ok && v == "true" {
		return true, nil
	}
	return false, nil
}

func InstallHttpRoute(clientsSet kubernetes.Interface, input *model.PluginRequest) error {
	namespace := utils.GetNamespace(input.Env)
	name := fmt.Sprintf("%s-root-httpproxy", utils.GetNamespace(input.Env))
	servicename := ""
	if input.AddOn != nil {
		servicename = input.AddOn.PluginVersion.Plugin.Name
		isExternal, err := checkIfExternalService(clientsSet, input)
		if err != nil {
			return err
		}
		if !isExternal {
			return nil
		}
	}

	config, err := clientcmd.BuildConfigFromFlags("", input.Env.Application.Cluster.ConfigPath)
	if err != nil {
		return err
	}
	dd, err := dynamic.NewForConfig(config)
	if err != nil {
		return err
	}

	deploymentRes := schema.GroupVersionResource{Group: "projectcontour.io", Version: "v1", Resource: "httpproxies"}
	data, err := dd.Resource(deploymentRes).Namespace("default").Get(context.Background(), name, v1.GetOptions{})
	if err != nil {
		return err
	}
	envHttpProxyName := fmt.Sprintf("%s-%s-ingress", utils.GetReleaseId(input.Env), input.Env.PluginVersion.Plugin.Name)

	if input.Env.ServiceType > 0 {
		envHttpProxyName = fmt.Sprintf("%s-%s", utils.GetReleaseId(input.Env), input.Env.PluginVersion.Plugin.Name)
	}

	if input.AddOn != nil {
		envHttpProxyName = fmt.Sprintf("%s-%s-ingress-%s", utils.GetAddOnRelease(input), input.AddOn.PluginVersion.Plugin.Name, input.AddOn.PluginVersion.Plugin.Name)
	}
	httpproxyJson := data.UnstructuredContent()

	routes := httpproxyJson["spec"].(map[string]interface{})["includes"].([]interface{})

	for _, j := range routes {
		if value, ok := j.(map[string]interface{})["conditions"]; ok {
			conditions := value.([]interface{})
			for _, k := range conditions {
				if v, ok := k.(map[string]interface{})["prefix"]; ok {
					if v.(string) == fmt.Sprintf("/%s", servicename) {
						return nil
					}
				}
			}
		}
	}
	mp := map[string]interface{}{
		"name":       envHttpProxyName,
		"namespace":  namespace,
		"conditions": []map[string]interface{}{{"prefix": fmt.Sprintf("/%s", servicename)}},
	}

	routes = append(routes, mp)
	httpproxyJson["spec"].(map[string]interface{})["includes"] = routes
	unstructuredObj := &unstructured.Unstructured{Object: httpproxyJson}

	data, err = dd.Resource(deploymentRes).Namespace("default").Update(context.Background(), unstructuredObj, v1.UpdateOptions{})
	logrus.Debugf("HTTP proxy data :: %v", data)

	if err != nil {
		return err
	}

	return nil
}

func PatchCustomHttpRoute(clientsSet kubernetes.Interface, input *model.PluginRequest) error {
	namespace := utils.GetNamespace(input.Env)
	if input.AddOn == nil {
		return nil
	}
	name := fmt.Sprintf("%s-%s-custom-domain-root-ingress", utils.GetReleaseId(input.Env), input.Env.Application.Plugin.Name)
	servicename := ""
	if input.AddOn != nil {
		servicename = input.AddOn.PluginVersion.Plugin.Name
		isExternal, err := checkIfExternalService(clientsSet, input)
		if err != nil {
			return err
		}
		if !isExternal {
			return nil
		}
	}

	config, err := clientcmd.BuildConfigFromFlags("", input.Env.Application.Cluster.ConfigPath)
	if err != nil {
		return err
	}
	dd, err := dynamic.NewForConfig(config)
	if err != nil {
		return err
	}

	deploymentRes := schema.GroupVersionResource{Group: "projectcontour.io", Version: "v1", Resource: "httpproxies"}
	data, err := dd.Resource(deploymentRes).Namespace("custom-domain-ingressroutes").Get(context.Background(), name, v1.GetOptions{})
	if err != nil {
		return err
	}
	envHttpProxyName := fmt.Sprintf("%s-%s-ingress", utils.GetReleaseId(input.Env), input.Env.PluginVersion.Plugin.Name)

	if input.AddOn != nil {
		envHttpProxyName = fmt.Sprintf("%s-%s-ingress-%s", utils.GetAddOnRelease(input), input.AddOn.PluginVersion.Plugin.Name, input.AddOn.PluginVersion.Plugin.Name)
	}
	httpproxyJson := data.UnstructuredContent()

	routes := httpproxyJson["spec"].(map[string]interface{})["includes"].([]interface{})

	mp := map[string]interface{}{
		"name":       envHttpProxyName,
		"namespace":  namespace,
		"conditions": []map[string]interface{}{{"prefix": fmt.Sprintf("/%s", servicename)}},
	}

	routes = append(routes, mp)
	httpproxyJson["spec"].(map[string]interface{})["includes"] = routes
	unstructuredObj := &unstructured.Unstructured{Object: httpproxyJson}
	data, err = dd.Resource(deploymentRes).Namespace("custom-domain-ingressroutes").Update(context.Background(), unstructuredObj, v1.UpdateOptions{})
	logrus.Debugf("ingress route :: %v", data)

	if err != nil {
		return err
	}

	return nil
}

func UnInstallHttpRoute(clientsSet kubernetes.Interface, input *model.PluginRequest) error {
	name := fmt.Sprintf("%s-root-httpproxy", utils.GetNamespace(input.Env))
	servicename := ""
	if input.AddOn != nil {
		servicename = input.AddOn.PluginVersion.Plugin.Name
	}
	clients_fqdn := input.Env.Variables["clients_fqdn"]
	if clients_fqdn != "" {
		err := UnInstallCustomHttpRoute(clientsSet, input)
		logrus.Errorln(err)
	}
	config, err := clientcmd.BuildConfigFromFlags("", input.Env.Application.Cluster.ConfigPath)
	if err != nil {
		return err
	}
	dd, err := dynamic.NewForConfig(config)
	if err != nil {
		return err
	}

	deploymentRes := schema.GroupVersionResource{Group: "projectcontour.io", Version: "v1", Resource: "httpproxies"}
	data, err := dd.Resource(deploymentRes).Namespace("default").Get(context.Background(), name, v1.GetOptions{})
	if err != nil {
		return err
	}

	httpproxyJson := data.UnstructuredContent()
	routes := httpproxyJson["spec"].(map[string]interface{})["includes"].([]interface{})
	jsd, _ := yml.Marshal(httpproxyJson)
	logrus.Debugf("http proxy json String :: %v", string(jsd))
	newRoutes := []interface{}{}
	for _, v := range routes {
		if value, ok := v.(map[string]interface{})["conditions"]; ok {
			if prefix, ok := value.([]interface{})[0].(map[string]interface{})["prefix"]; ok && prefix.(string) != fmt.Sprintf("/%s", servicename) {
				newRoutes = append(newRoutes, v)
			}
		} else {
			newRoutes = append(newRoutes, v)
		}
	}
	httpproxyJson["spec"].(map[string]interface{})["includes"] = newRoutes
	unstructuredObj := &unstructured.Unstructured{Object: httpproxyJson}
	data, err = dd.Resource(deploymentRes).Namespace("default").Update(context.Background(), unstructuredObj, v1.UpdateOptions{})
	logrus.Debugf("data :: %v", data)
	if err != nil {
		return err
	}
	return nil
}

func UnInstallCustomHttpRoute(clientsSet kubernetes.Interface, input *model.PluginRequest) error {
	servicename := ""
	if input.AddOn == nil {
		return nil
	}
	name := fmt.Sprintf("%s-%s-custom-domain-root-ingress", utils.GetReleaseId(input.Env), input.Env.Application.Plugin.Name)

	if input.AddOn != nil {
		servicename = input.AddOn.PluginVersion.Plugin.Name
	}
	config, err := clientcmd.BuildConfigFromFlags("", input.Env.Application.Cluster.ConfigPath)
	if err != nil {
		return err
	}
	dd, err := dynamic.NewForConfig(config)
	if err != nil {
		return err
	}

	deploymentRes := schema.GroupVersionResource{Group: "projectcontour.io", Version: "v1", Resource: "httpproxies"}
	data, err := dd.Resource(deploymentRes).Namespace("custom-domain-ingressroutes").Get(context.Background(), name, v1.GetOptions{})
	if err != nil {
		return err
	}

	httpproxyJson := data.UnstructuredContent()
	routes := httpproxyJson["spec"].(map[string]interface{})["includes"].([]interface{})
	newRoutes := []interface{}{}
	for _, v := range routes {
		if value, ok := v.(map[string]interface{})["conditions"]; ok {
			if prefix, ok := value.([]interface{})[0].(map[string]interface{})["prefix"]; ok && prefix.(string) != fmt.Sprintf("/%s", servicename) {
				newRoutes = append(newRoutes, v)
			}
			logrus.Debugf("new route data :: %v", newRoutes)
		} else {
			newRoutes = append(newRoutes, v)
		}
	}
	httpproxyJson["spec"].(map[string]interface{})["includes"] = newRoutes
	unstructuredObj := &unstructured.Unstructured{Object: httpproxyJson}
	data, err = dd.Resource(deploymentRes).Namespace("custom-domain-ingressroutes").Update(context.Background(), unstructuredObj, v1.UpdateOptions{})
	logrus.Debugf("Custom http data :: %v", data)
	if err != nil {
		return err
	}
	return nil
}

func createCustomRootHttpProxy(clientSet kubernetes.Interface, input *model.Environment) error {
	contourNamespace := utils.GetContourNamespace(input.LoadBalancer)
	namespace := "custom-domain-ingressroutes"
	name := fmt.Sprintf("%s-%s-custom-domain-root-ingress", utils.GetReleaseId(input), input.Application.Plugin.Name)
	fqdn := input.Variables["clients_fqdn"]
	certName := fmt.Sprintf("%s-tls-cert", utils.GetReleaseId(input))
	envHttpProxyName := fmt.Sprintf("%s-%s-ingress", utils.GetReleaseId(input), input.PluginVersion.Plugin.Name)

	srs := getRoutes(envHttpProxyName, utils.GetNamespace(input), "/")
	config, err := clientcmd.BuildConfigFromFlags("", input.Application.Cluster.ConfigPath)
	if err != nil {
		return err
	}
	issuer := map[string]interface{}{
		"apiVersion": "projectcontour.io/v1",
		"kind":       "HTTPProxy",
		"metadata": map[string]interface{}{
			"name":      name,
			"namespace": "custom-domain-ingressroutes",
			"annotations": map[string]string{
				"projectcontour.io/ingress.class": contourNamespace,
			},
		},
		"spec": map[string]interface{}{
			"virtualhost": map[string]interface{}{
				"fqdn": fqdn,
				"tls": map[string]interface{}{
					"secretName": certName,
				},
			},
			"includes": srs,
		},
	}
	unstructuredObj := &unstructured.Unstructured{Object: issuer}
	dd, err := dynamic.NewForConfig(config)
	if err != nil {
		return err
	}
	deploymentRes := schema.GroupVersionResource{Group: "projectcontour.io", Version: "v1", Resource: "httpproxies"}

	_, err = dd.Resource(deploymentRes).Namespace(namespace).Create(context.Background(), unstructuredObj, v1.CreateOptions{})
	if err != nil {
		return err
	}
	return nil
}

func createCertificate(clientSet kubernetes.Interface, input *model.Environment) error {
	namespace := "custom-domain-ingressroutes"
	name := utils.GetReleaseId(input)
	contourNamespace := utils.GetContourNamespace(input.LoadBalancer)
	//fqdn = fmt.Sprintf("%s.%s", namespace, os.Getenv("HOST_NAME"))
	fqdn := input.Variables["clients_fqdn"]
	apiVersion, kind := utils.GetAPIVersion("certificates")
	issuer := map[string]interface{}{
		"apiVersion": apiVersion,
		"kind":       kind,
		"metadata": map[string]interface{}{
			"name":      fmt.Sprintf("%s-certificate", name),
			"namespace": "custom-domain-ingressroutes",
		},
		"spec": map[string]interface{}{
			"secretName": fmt.Sprintf("%s-tls-cert", name),
			"issuerRef": map[string]interface{}{
				"name": fmt.Sprintf("%s-issuer", contourNamespace),
			},
			"commonName": fqdn.(string),
			"dnsNames": []string{
				fqdn.(string),
			},
		},
	}
	config, err := clientcmd.BuildConfigFromFlags("", input.Application.Cluster.ConfigPath)
	if err != nil {
		return err
	}
	unstructuredObj := &unstructured.Unstructured{Object: issuer}
	dd, err := dynamic.NewForConfig(config)
	if err != nil {
		return err
	}
	deploymentRes := utils.GetGroupVersionResource("certificates")
	result, err := dd.Resource(deploymentRes).Namespace(namespace).Create(context.Background(), unstructuredObj, v1.CreateOptions{})
	if err != nil {
		return err
	}
	logrus.Println(result)
	return nil
}

func linkCustomLoadBalancer(clientSet kubernetes.Interface, input *model.Environment) error {
	var err error
	if input.Variables["clients_fqdn"] != nil && input.LoadBalancer != nil {
		err = createCertificate(clientSet, input)
		if err != nil {
			logrus.Error("CERTIFICATE CREATE ERROR")
			logrus.Error(err)
			return err
		}
		err = createCustomRootHttpProxy(clientSet, input)
		if err != nil {
			logrus.Error("HTTP PROXY CREATE ERROR")
			logrus.Error(err)
			return err
		}
	}
	return nil
}

func unlinkCustomLoadBalancer(clientSet kubernetes.Interface, input *model.Environment) error {
	name := utils.GetReleaseId(input)
	config, err := clientcmd.BuildConfigFromFlags("", input.Application.Cluster.ConfigPath)
	if err != nil {
		return err
	}
	dd, err := dynamic.NewForConfig(config)
	if err != nil {
		return err
	}

	deploymentRes := utils.GetGroupVersionResource("certificates")
	err = dd.Resource(deploymentRes).Namespace("custom-domain-ingressroutes").Delete(context.Background(), fmt.Sprintf("%s-certificate", name), v1.DeleteOptions{})
	if err != nil {
		logrus.Errorln(err)
	}

	deploymentRes = schema.GroupVersionResource{Group: "projectcontour.io", Version: "v1", Resource: "httpproxies"}
	ingressName := fmt.Sprintf("%s-%s-custom-domain-root-ingress", utils.GetReleaseId(input), input.Application.Plugin.Name)
	err = dd.Resource(deploymentRes).Namespace("custom-domain-ingressroutes").Delete(context.Background(), ingressName, v1.DeleteOptions{})
	if err != nil {
		logrus.Errorln(err)
	}
	return nil
}

func UpdateEnvironmentIpWhitelist(data interface{}) error {
	input := utils.GetEnv(data)
	if input.ServiceType == 5 {
		err := UpdateTraefikEnvironmentIpWhitelist(input)
		if err != nil {
			return err
		}
	} else {
		err := UpdateHTTPproxyEnvironmentIpWhitelist(input)
		if err != nil {
			return err
		}
	}

	return nil
}

func UpdateHTTPproxyEnvironmentIpWhitelist(input *model.Environment) error {
	name := fmt.Sprintf("%s-root-httpproxy", utils.GetNamespace(input))
	config, err := clientcmd.BuildConfigFromFlags("", input.Application.Cluster.ConfigPath)
	if err != nil {
		logrus.Error("error in config :: ", err)
		return err
	}
	dynamicClient, err := dynamic.NewForConfig(config)
	if err != nil {
		logrus.Error("error while creating dynamic client :: ", err)
		return err
	}
	var ipAllowPolicy []map[string]interface{}
	if input.WhitelistedIPs != "" {
		ipList := strings.Split(input.WhitelistedIPs, ",")
		for _, ip := range ipList {
			ipAllowPolicy = append(ipAllowPolicy, map[string]interface{}{
				"cidr":   strings.TrimSpace(ip),
				"source": "Remote",
			})
		}
	}
	httpProxyRes := schema.GroupVersionResource{Group: "projectcontour.io", Version: "v1", Resource: "httpproxies"}
	httpProxy, err := dynamicClient.Resource(httpProxyRes).Namespace("default").Get(context.Background(), name, v1.GetOptions{})
	if err == nil {
		if spec, ok := httpProxy.Object["spec"].(map[string]interface{}); ok {
			if _, ok := spec["virtualhost"].(map[string]interface{}); ok {
				httpProxy.Object["spec"].(map[string]interface{})["virtualhost"].(map[string]interface{})["ipAllowPolicy"] = ipAllowPolicy
			}
		}
		result, err := dynamicClient.Resource(httpProxyRes).Namespace("default").Update(context.Background(), httpProxy, v1.UpdateOptions{})
		if err != nil {
			logrus.Error("error while updating httpproxy :: ", err)
			return err
		}
		logrus.Debugf("Resource result :: %v", result)
	}
	return nil
}

func UpdateTraefikEnvironmentIpWhitelist(input *model.Environment) error {
	config, err := clientcmd.BuildConfigFromFlags("", input.Application.Cluster.ConfigPath)
	if err != nil {
		logrus.Error("error in config :: ", err)
		return err
	}
	dynamicClient, err := dynamic.NewForConfig(config)
	if err != nil {
		logrus.Error("error while creating dynamic client :: ", err)
		return err
	}

	var ipList []string
	if input.WhitelistedIPs != "" {
		ipList = strings.Split(input.WhitelistedIPs, ",")
	}
	if len(ipList) == 0 {
		ipList = []string{"0.0.0.0/0"}
	}
	name := fmt.Sprintf("%s-ipwhitelist", input.PluginVersion.Plugin.Name)
	traefikMiddlewareRes := schema.GroupVersionResource{Group: "traefik.io", Version: "v1alpha1", Resource: "middlewaretcps"}
	traefikMiddleware, err := dynamicClient.Resource(traefikMiddlewareRes).Namespace(utils.GetNamespace(input)).Get(context.Background(), name, v1.GetOptions{})
	if err == nil {
		if spec, ok := traefikMiddleware.Object["spec"].(map[string]interface{}); ok {
			if ipWhiteList, ok := spec["ipWhiteList"].(map[string]interface{}); ok {
				ipWhiteList["sourceRange"] = ipList
			}
		}
		result, err := dynamicClient.Resource(traefikMiddlewareRes).Namespace(utils.GetNamespace(input)).Update(context.Background(), traefikMiddleware, v1.UpdateOptions{})
		if err != nil {
			logrus.Error("error while updating traefik middleware :: ", err)
			return err
		}
		logrus.Debugf("Resource result :: %v", result)
	}

	return nil
}

func EnvironmentExternalURL(data interface{}) error {
	input := utils.GetEnv(data)
	ctx := context.Background()
	globalCtx, globalCancel := context.WithCancel(ctx)
	defer globalCancel()
	clientSet, _, err := utils.GetActionConfig(input)
	wsConn, mutex := connection.WebsocketConn(input)
	defer connection.CloseWebsocketConn(wsConn)
	var releaseId = utils.GetReleaseId(input)
	if err == nil {
		if input.ExternalURL {
			err = CreateNamespace(globalCtx, clientSet, input)
			if err != nil {
				logrus.Info("unable to create namespace :: ", err)
			}
			err = CreateTraefikIngressRoute(globalCtx, clientSet, &model.PluginRequest{Env: input}, false)
			if err != nil {
				logrus.Info("unable to create traefik ingress route :: ", err)
			}
		} else {
			logrus.Info("i am here at delete ingress route")
			err = DeleteTraefikIngressRoute(globalCtx, clientSet, &model.PluginRequest{Env: input}, false)
			if err != nil {
				logrus.Info("unable to delete traefik ingress route :: ", err)
			}
		}
	} else {
		e := fmt.Errorf("could not connect to the cluster : %s", err)
		SendMessage(wsConn, err, false, e.Error(), utils.GetNamespace(input), releaseId, mutex)
		helperV2.SendErrorMessage(input.ID, constants.ERROR_CONNECT_CLUSTER, err)
		return e
	}
	return nil
}
