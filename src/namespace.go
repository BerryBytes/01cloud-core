package src

import (
	"context"
	"fmt"
	"os"

	"01cloud-core/model"
	"01cloud-core/utils"

	"github.com/gosimple/slug"
	"github.com/sirupsen/logrus"
	apiv1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func CreateNamespace(ctx context.Context, clientSet *kubernetes.Clientset, input *model.Environment) error {
	namespace := utils.GetNamespace(input)
	_, err := clientSet.CoreV1().Namespaces().Get(ctx, namespace, metav1.GetOptions{})
	nsSpec := SetUpNamespaceSpec(namespace, input)
	if err != nil {
		_, err := clientSet.CoreV1().Namespaces().Create(ctx, nsSpec, metav1.CreateOptions{})
		if err != nil {
			logrus.Errorf("unable to create namespace%v", err)
			return err
		}
	} else {
		_, err := clientSet.CoreV1().Namespaces().Update(ctx, nsSpec, metav1.UpdateOptions{})
		if err != nil {
			logrus.Errorf("unable to update namespace%v", err)
			return err
		}
	}
	return nil
}

func CreateAddonNamespace(ctx context.Context, clientSet *kubernetes.Clientset, pluginRequest *model.PluginRequest) error {
	pluginRequest.AddOn.Parent = pluginRequest.Env
	namespace := utils.GetAddonNamespace(pluginRequest.AddOn)
	_, err := clientSet.CoreV1().Namespaces().Get(ctx, namespace, metav1.GetOptions{})
	nsSpec := SetUpAddonNamespaceSpec(namespace, pluginRequest.Env)
	if err != nil {
		_, err := clientSet.CoreV1().Namespaces().Create(ctx, nsSpec, metav1.CreateOptions{})
		if err != nil {
			logrus.Errorf("unable to create namespace%v", err)
			return err
		}
	} else {
		_, err := clientSet.CoreV1().Namespaces().Update(ctx, nsSpec, metav1.UpdateOptions{})
		if err != nil {
			logrus.Errorf("unable to update namespace%v", err)
			return err
		}
	}
	return nil
}

func DeleteNamespace(ctx context.Context, clientSet *kubernetes.Clientset, namespace string) error {
	_, err := clientSet.CoreV1().Namespaces().Get(ctx, namespace, metav1.GetOptions{})
	if err == nil {
		err := clientSet.CoreV1().Namespaces().Delete(ctx, namespace, metav1.DeleteOptions{})
		if err != nil {
			logrus.Errorf("unable to delete namespace%v", err)
			return err
		}
	}
	return nil
}

func SetUpNamespaceSpec(namespace string, input *model.Environment) *apiv1.Namespace {
	environmentType := "template"
	if input.ServiceType == 1 {
		environmentType = "non-template"
	} else if input.ServiceType == 2 {
		environmentType = "image"
	} else if input.ServiceType == 3 {
		environmentType = "helm-chart"
	} else if input.ServiceType == 4 {
		environmentType = "operator"
	} else if input.ServiceType == 5 {
		environmentType = "managed-db"
	}
	baseDomain := input.Application.Cluster.DNS.BaseDomain
	ingressClass := "zerone"
	var target string
	if input.ServiceType == 5 {
		target = fmt.Sprintf("%s-traefik.%s", GetClusterNamespace(input.Application.Cluster), baseDomain)
	} else {
		target = fmt.Sprintf("%s.%s", GetClusterNamespace(input.Application.Cluster), baseDomain)
	}
	if input.LoadBalancer != nil {
		ingressClass = utils.GetContourNamespace(input.LoadBalancer)
		target = ingressClass + "." + baseDomain
	}

	nsSpec := &apiv1.Namespace{ObjectMeta: metav1.ObjectMeta{
		Namespace: namespace,
		Name:      namespace,
		Annotations: map[string]string{
			"app.01cloud.io/dns_base":     baseDomain,
			"app.01cloud.io/dns_target":   target,
			"app.01cloud.io/dns_provider": input.Application.Cluster.DNS.Provider,
		},
		Labels: map[string]string{
			"app.01cloud.io/environment":  slug.Make(input.Name),
			"app.01cloud.io/env_id":       slug.Make(fmt.Sprintf("%d", input.ID)),
			"app.01cloud.io/helm-chart":   slug.Make(input.Application.Plugin.Name),
			"app.01cloud.io/helm-version": input.PluginVersion.Version,
			"app.01cloud.io/app_name":     slug.Make(input.Application.Name),
			"app.01cloud.io/app_id":       slug.Make(fmt.Sprintf("%d", input.Application.ID)),
			"app.01cloud.io/project_name": slug.Make(input.Application.Project.Name),
			"app.01cloud.io/project_id":   slug.Make(fmt.Sprintf("%d", input.Application.ProjectID)),
			"app.01cloud.io/provider":     slug.Make(input.Application.Cluster.DNS.Provider),
			"app.01cloud.io/managed-by":   "helm",
			"env":                         os.Getenv("GCLOUD_NAMESPACE"),
			"environment_type":            environmentType,
			"ingress_class":               ingressClass,
			"app.01cloud.io/client_name":  slug.Make(input.Application.Project.User.FirstName + "_" + input.Application.Project.User.LastName),
			"app.01cloud.io/status":       "active",
		},
	}}
	return nsSpec
}

func SetUpAddonNamespaceSpec(namespace string, input *model.Environment) *apiv1.Namespace {
	baseDomain := input.Application.Cluster.DNS.BaseDomain
	target := fmt.Sprintf("%s-traefik.%s", GetClusterNamespace(input.Application.Cluster), baseDomain)
	if input.LoadBalancer != nil {
		ingressClass := utils.GetContourNamespace(input.LoadBalancer)
		target = ingressClass + "." + baseDomain
	}
	nsSpec := &apiv1.Namespace{ObjectMeta: metav1.ObjectMeta{
		Namespace: namespace,
		Name:      namespace,
		Annotations: map[string]string{
			"app.01cloud.io/dns_base":     baseDomain,
			"app.01cloud.io/dns_target":   target,
			"app.01cloud.io/dns_provider": input.Application.Cluster.DNS.Provider,
		},
		Labels: map[string]string{
			"app.01cloud.io/environment":  slug.Make(input.Name),
			"app.01cloud.io/env_id":       slug.Make(fmt.Sprintf("%d", input.ID)),
			"app.01cloud.io/app_name":     slug.Make(input.Application.Name),
			"app.01cloud.io/app_id":       slug.Make(fmt.Sprintf("%d", input.Application.ID)),
			"app.01cloud.io/project_name": slug.Make(input.Application.Project.Name),
			"app.01cloud.io/project_id":   slug.Make(fmt.Sprintf("%d", input.Application.ProjectID)),
			"app.01cloud.io/provider":     slug.Make(input.Application.Cluster.DNS.Provider),
			"env":                         os.Getenv("GCLOUD_NAMESPACE"),
			"app.01cloud.io/client_name":  slug.Make(input.Application.Project.User.FirstName + "_" + input.Application.Project.User.LastName),
			"app.01cloud.io/status":       "active",
		},
	}}
	return nsSpec
}
