package reloader

import (
	"context"
	"fmt"

	"01cloud-core/model"
	"01cloud-core/utils"

	"github.com/sirupsen/logrus"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

type Interface interface {
	AddReloaderAnnotation(clientset kubernetes.Interface) string
	DeleteReloaderAnnotation(clientset kubernetes.Interface) string
	ApplyReloader(set *kubernetes.Clientset, immediately bool) string
}

type Services struct {
	Environment *model.Environment
}

func New(environment *model.Environment) *Services {
	return &Services{
		Environment: environment,
	}
}
func (service *Services) AddReloaderAnnotation(clientset kubernetes.Interface) ReturnMessage {
	ctx := context.Background()
	deployName := fmt.Sprintf("%s-%s", utils.GetReleaseId(service.Environment), service.Environment.Application.Plugin.Name)
	deployment, err := clientset.AppsV1().Deployments(utils.GetNamespace(service.Environment)).Get(ctx, deployName, v1.GetOptions{})
	if err != nil {
		return MessageAddReloaderFailed
	}
	annotations := deployment.Annotations
	annotations["reloader.stakater.com/search"] = "true"
	deployment.Annotations = annotations

	_, err = clientset.AppsV1().Deployments(utils.GetNamespace(service.Environment)).Update(ctx, deployment, v1.UpdateOptions{})
	if err != nil {
		return MessageAddReloaderFailed
	}
	configMaps, err := clientset.CoreV1().ConfigMaps(utils.GetNamespace(service.Environment)).List(ctx, v1.ListOptions{})
	if err == nil {
		for _, item := range configMaps.Items {
			annotations = item.Annotations
			if annotations == nil {
				annotations = map[string]string{}
			}
			annotations["reloader.stakater.com/match"] = "true"
			item.Annotations = annotations
			_, err = clientset.CoreV1().ConfigMaps(utils.GetNamespace(service.Environment)).Update(ctx, &item, v1.UpdateOptions{})
			if err != nil {
				logrus.Error(err)
			}
		}
	}

	return MessageAddedReloader
}
func (service *Services) DeleteReloaderAnnotation(clientset kubernetes.Interface) ReturnMessage {
	ctx := context.Background()
	deployName := fmt.Sprintf("%s-%s", utils.GetReleaseId(service.Environment), service.Environment.Application.Plugin.Name)
	deployment, err := clientset.AppsV1().Deployments(utils.GetNamespace(service.Environment)).Get(ctx, deployName, v1.GetOptions{})
	if err != nil {
		return MessageRemoveReloaderFailed
	}
	annotations := deployment.Annotations
	delete(annotations, "reloader.stakater.com/search")
	deployment.Annotations = annotations
	_, err = clientset.AppsV1().Deployments(utils.GetNamespace(service.Environment)).Update(ctx, deployment, v1.UpdateOptions{})
	if err != nil {
		return MessageAddReloaderFailed
	}
	configMaps, err := clientset.CoreV1().ConfigMaps(utils.GetNamespace(service.Environment)).List(ctx, v1.ListOptions{})
	if err == nil {
		for _, item := range configMaps.Items {
			annotations = item.Annotations
			delete(annotations, "reloader.stakater.com/match")
			item.Annotations = annotations
			_, err = clientset.CoreV1().ConfigMaps(utils.GetNamespace(service.Environment)).Update(ctx, &item, v1.UpdateOptions{})
			if err != nil {
				logrus.Error(err)
			}
		}
	}
	return MessageRemovedReloaded
}

func (service *Services) ApplyReloader(clientset *kubernetes.Clientset, immediately bool) {
	if immediately {
		service.AddReloaderAnnotation(clientset)
	} else {
		service.DeleteReloaderAnnotation(clientset)
	}
}

type ReturnMessage string

const (
	MessageAddedReloader        ReturnMessage = "Successfully added reloader annotations"
	MessageRemovedReloaded      ReturnMessage = "Successfully deleted reloader annotations"
	MessageAddReloaderFailed    ReturnMessage = "Add reloader failed"
	MessageRemoveReloaderFailed ReturnMessage = "Remove reloader failed"
)
