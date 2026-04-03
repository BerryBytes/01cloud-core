package utils

import (
	"fmt"
	"log"
	"os"

	"01cloud-core/model"
	"01cloud-core/src/agent"

	"helm.sh/helm/v3/pkg/action"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

func InitCluster(clusterConfig *model.Cluster) (*rest.Config, *kubernetes.Clientset, error) {
	path := clusterConfig.ConfigPath
	if path != "" {
		if _, err := os.Stat(path); err != nil {
			return nil, nil, fmt.Errorf("cluster config not exits. %s", path)
		}
	}
	config, err := clientcmd.BuildConfigFromFlags("", path)
	if err != nil {
		return nil, nil, err
	}
	client, err := kubernetes.NewForConfig(config)
	return config, client, err
}

func GetActionConfig(input *model.Environment) (*kubernetes.Clientset, *action.Configuration, error) {
	_, client, err := InitCluster(&input.Application.Cluster)
	if err != nil {
		return nil, nil, err
	}
	//storageForDriver := agent.StorageForSecrets
	//if helmDriverArg != "" {
	//	var err error
	//	storageForDriver, err = agent.ParseDriverType(helmDriverArg)
	//	if err != nil {
	//		panic(err)
	//	}
	//}
	ac, er := agent.NewActionConfigInit(input.Application.Cluster.ConfigPath, GetNamespace(input))
	return client, ac, er
}

func GetActionConfigFromCluster(input *model.LoadBalancer) (*kubernetes.Clientset, *action.Configuration, error) {
	log.Println("GET CONFIG....")
	log.Println(input)
	log.Println(input.Cluster)
	_, client, err := InitCluster(input.Cluster)
	if err != nil {
		return nil, nil, err
	}
	ac, er := agent.NewActionConfigInit(input.Cluster.ConfigPath, GetContourNamespace(input))
	return client, ac, er
}
