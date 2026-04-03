package src

import (
	"01cloud-core/model"
	"01cloud-core/utils"
	"context"
	"fmt"
	"strings"

	log "github.com/sirupsen/logrus"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func FetchStorage(input *model.Environment) string {
	ctx, globalCancel := context.WithCancel(context.Background())
	defer globalCancel()
	_, clientset, err := utils.InitCluster(&input.Application.Cluster)
	if err != nil {
		log.Error(err)
		return "Unable to connect to cluster, config file not found."
	}
	res, err := clientset.CoreV1().PersistentVolumeClaims(utils.GetNamespace(input)).List(ctx, metav1.ListOptions{})
	if err != nil {
		log.Error(err)
		return fmt.Sprintf("%v", err)
	}
	sClient.Storage().SetStorageData(utils.GetNamespace(input), res)
	return ""

}

func DeletetStorage(pluginRequest *model.PluginRequest, clientset kubernetes.Interface) string {
	ctx, globalCancel := context.WithCancel(context.Background())
	defer globalCancel()
	var releaseId = utils.GetAddOnRelease(pluginRequest)
	res, err := clientset.CoreV1().PersistentVolumeClaims(utils.GetNamespace(pluginRequest.Env)).List(ctx, metav1.ListOptions{})
	if err != nil {
		log.Error(err)
		return fmt.Sprintf("%v", err)
	}
	for _, pvc := range res.Items {
		if strings.Contains(pvc.Name, releaseId) {
			err = clientset.CoreV1().PersistentVolumeClaims(utils.GetNamespace(pluginRequest.Env)).Delete(ctx, pvc.Name, metav1.DeleteOptions{})
			if err != nil {
				log.Error(err)
				return fmt.Sprintf("%v", err)
			}
		}
	}
	return ""

}
