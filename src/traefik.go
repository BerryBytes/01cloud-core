package src

import (
	"01cloud-core/model"
	"01cloud-core/utils"
	"context"
	"fmt"
	"strings"

	"github.com/sirupsen/logrus"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamic "k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

func CreateTraefikIngressRoute(ctx context.Context, clientSet *kubernetes.Clientset, input *model.PluginRequest, isAddon bool) error {
	config, err := clientcmd.BuildConfigFromFlags("", input.Env.Application.Cluster.ConfigPath)
	if err != nil {
		logrus.Error("error while creating config :: ", err)
		return err
	}
	dynamicClient, err := dynamic.NewForConfig(config)
	if err != nil {
		logrus.Error("error while creating dynamic client :: ", err)
		return err
	}
	traefikMiddleware := getTraefikMiddleware(input, isAddon)
	unstructuredObject := unstructured.Unstructured{Object: traefikMiddleware}
	traefikMiddlewareRes := schema.GroupVersionResource{Group: "traefik.io", Version: "v1alpha1", Resource: "middlewaretcps"}
	_, err = dynamicClient.Resource(traefikMiddlewareRes).Namespace(utils.GetNamespace(input.Env)).Create(context.Background(), &unstructuredObject, v1.CreateOptions{})
	if err != nil {
		logrus.Error("error while creating middlewaretcp :: ", err)
		return err
	}

	traefikManifest := getTraefikManifest(input, isAddon)
	unstructuredObject = unstructured.Unstructured{Object: traefikManifest}
	traefikRes := schema.GroupVersionResource{Group: "traefik.io", Version: "v1alpha1", Resource: "ingressroutetcps"}
	_, err = dynamicClient.Resource(traefikRes).Namespace(utils.GetNamespace(input.Env)).Create(context.Background(), &unstructuredObject, v1.CreateOptions{})
	if err != nil {
		logrus.Error("error while creating ingressroute :: ", err)
		return err
	}
	return nil
}

func DeleteTraefikIngressRoute(ctx context.Context, clientSet *kubernetes.Clientset, input *model.PluginRequest, isAddon bool) error {
	var pluginName string
	config, err := clientcmd.BuildConfigFromFlags("", input.Env.Application.Cluster.ConfigPath)
	if err != nil {
		logrus.Error("error while creating config :: ", err)
		return err
	}
	dynamicClient, err := dynamic.NewForConfig(config)
	if err != nil {
		logrus.Error("error while creating dynamic client :: ", err)
		return err
	}
	traefikRes := schema.GroupVersionResource{Group: "traefik.io", Version: "v1alpha1", Resource: "ingressroutetcps"}
	if isAddon {
		pluginName = input.AddOn.PluginVersion.Plugin.Name
	} else {
		pluginName = input.Env.PluginVersion.Plugin.Name
	}
	err = dynamicClient.Resource(traefikRes).Namespace(utils.GetNamespace(input.Env)).Delete(context.Background(), pluginName, v1.DeleteOptions{})
	if err != nil {
		logrus.Error("error while deleting ingressroute :: ", err)
		return err
	}

	var middlewareName string
	traefikMiddlewareRes := schema.GroupVersionResource{Group: "traefik.io", Version: "v1alpha1", Resource: "middlewaretcps"}
	if isAddon {
		middlewareName = input.AddOn.PluginVersion.Plugin.Name + "-ipwhitelist"
	} else {
		middlewareName = input.Env.PluginVersion.Plugin.Name + "-ipwhitelist"
	}
	err = dynamicClient.Resource(traefikMiddlewareRes).Namespace(utils.GetNamespace(input.Env)).Delete(context.Background(), middlewareName, v1.DeleteOptions{})
	if err != nil {
		logrus.Error("error while deleting middlewaretcp :: ", err)
		return err
	}
	return nil
}

func getTraefikMiddleware(input *model.PluginRequest, isAddon bool) map[string]interface{} {
	var middlewareName string
	namespace := utils.GetNamespace(input.Env)
	if isAddon {
		middlewareName = input.AddOn.PluginVersion.Plugin.Name + "-ipwhitelist"

	} else {
		middlewareName = input.Env.PluginVersion.Plugin.Name + "-ipwhitelist"
	}

	data := map[string]interface{}{
		"apiVersion": "traefik.io/v1alpha1",
		"kind":       "MiddlewareTCP",
		"metadata": map[string]interface{}{
			"name":      middlewareName,
			"namespace": namespace,
		},
		"spec": map[string]interface{}{
			"ipWhiteList": map[string]interface{}{
				"sourceRange": []string{
					"0.0.0.0/0",
				},
			},
		},
	}
	return data
}

func getTraefikManifest(input *model.PluginRequest, isAddon bool) map[string]interface{} {
	namespace := utils.GetNamespace(input.Env)
	dnszone := input.Env.Application.Cluster.DNS.BaseDomain
	baseDomain := dnszone[:len(dnszone)-1]
	var fqdn string
	var entryPoint string
	var port int
	var pluginName string
	var serviceName string
	var middlewareName string
	if isAddon {
		input.AddOn.Parent = input.Env
		addonNamespace := utils.GetAddonNamespace(input.AddOn)
		fqdn = fmt.Sprintf("%s.%s", addonNamespace, baseDomain)
		pluginName = input.AddOn.PluginVersion.Plugin.Name
		port, entryPoint = getTraefikPortAndEntryPoints(strings.ToLower(pluginName))
		serviceName = fmt.Sprintf("%s-%s", utils.GetAddOnRelease(input), pluginName)
		middlewareName = input.AddOn.PluginVersion.Plugin.Name + "-ipwhitelist"

	} else {
		fqdn = fmt.Sprintf("%s.%s", namespace, baseDomain)
		pluginName = input.Env.PluginVersion.Plugin.Name
		port, entryPoint = getTraefikPortAndEntryPoints(strings.ToLower(pluginName))
		serviceName = fmt.Sprintf("%s-%s", utils.GetReleaseId(input.Env), pluginName)
		middlewareName = input.Env.PluginVersion.Plugin.Name + "-ipwhitelist"
	}
	data := map[string]interface{}{
		"apiVersion": "traefik.io/v1alpha1",
		"kind":       "IngressRouteTCP",
		"metadata": map[string]interface{}{
			"name":      pluginName,
			"namespace": namespace,
		},
		"spec": map[string]interface{}{
			"entryPoints": []string{entryPoint},
			"routes": []map[string]interface{}{
				{
					"match": fmt.Sprintf("HostSNI(`%s`)", fqdn),
					"middlewares": []map[string]string{
						{"name": middlewareName},
					},
					"services": []map[string]interface{}{
						{
							"name":             serviceName,
							"port":             port,
							"terminationDelay": 400,
							"weight":           10,
						},
					},
				},
			},
			"tls": map[string]interface{}{
				"certResolver": "le-staging",
				"passthrough":  false,
			},
		},
	}
	return data
}

func getTraefikPortAndEntryPoints(pluginName string) (int, string) {
	if pluginName == "postgres" || pluginName == "postgresql" || pluginName == "postgresql-service" || pluginName == "postgres-service" {
		return 5432, "postgres"
	}
	if pluginName == "rabbitmq" || pluginName == "rabbitmq-service" {
		return 5672, "amqp"
	}
	if pluginName == "redis" || pluginName == "redis-service" {
		return 6379, "redis"
	}
	if pluginName == "mongodb" || pluginName == "mongodb-service" {
		return 27017, "mongodb"
	}
	return 80, ""
}
