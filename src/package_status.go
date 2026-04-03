package src

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"01cloud-core/connection"
	"01cloud-core/model"
	websocket2 "01cloud-core/src/websocket"
	"01cloud-core/utils"
	"01cloud-core/utils/constants"

	store "github.com/berrybytes/01cloud-store"
	log "github.com/sirupsen/logrus"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func UpdatePackageStatus(data interface{}) error {
	input := utils.GetCluster(data)
	ctx, globalCancel := context.WithCancel(context.Background())
	defer globalCancel()
	_, clientset, err := utils.InitCluster(input)
	if err != nil {
		log.Error(err)
		return errors.New("unable to connect to cluster, config file not found")
	}
	packageNamespaces := GetPackageNamespace()
	if packageNamespaces == nil {
		packageNamespaces = constants.PackagesNamespaces
	}
	wsConn, mutex := connection.WebsocketConClusterRequest(input)
	defer connection.CloseWebsocketConn(wsConn)
	ticker := time.NewTicker(time.Second * 10)
	exit := time.NewTicker(time.Minute * 5)
	defer ticker.Stop()
	defer exit.Stop()
	similarCount := 0
	lastInstalledCount := 0

	for {
		select {
		case <-exit.C:
			return nil
		case <-ticker.C:
			installedCount := 0
			packageStatus := map[string]interface{}{}
			for _, v := range packageNamespaces {
				datamap := model.PackageStatus{}
				datamap.Namespace = v
				res, err := clientset.CoreV1().Pods(v).List(ctx, metav1.ListOptions{})
				if err != nil {
					log.Error(err)
					datamap.Status = "not-installed"
					websocket2.EmitPackageStatus(datamap, input.ClusterRequestID, wsConn, mutex)
					continue
				}
				if len(res.Items) > 0 {
					datamap.Status = "installed"
					packageStatus[v] = true
					installedCount++
				} else {
					packageStatus[v] = false
					datamap.Status = "not-installed"
				}
				websocket2.EmitPackageStatus(datamap, input.ClusterRequestID, wsConn, mutex)
			}
			packageCollection := fmt.Sprintf("%d-cluster-package-status", input.ID)
			packageStatus["name"] = packageCollection
			err := store.NewStore().Loadbalancer().StoreLoadBalancerStatus(packageCollection, packageStatus)
			if err != nil {
				log.Error("storing package status error :: ", err)
			}
			if lastInstalledCount == installedCount {
				similarCount++
			} else {
				lastInstalledCount = installedCount
			}
			if similarCount > 4 {
				return nil
			}
		}
	}
}

func UpdatePackageStatusByEnvironment(data interface{}) error {
	input := utils.GetEnv(data)
	ctx, globalCancel := context.WithCancel(context.Background())
	defer globalCancel()
	_, clientset, err := utils.InitCluster(&input.Application.Cluster)
	if err != nil {
		log.Error(err)
		return errors.New("unable to connect to cluster, config file not found")
	}

	wsConn, mutex := connection.WebsocketConn(input)
	defer connection.CloseWebsocketConn(wsConn)
	ticker := time.NewTicker(time.Second * 10)
	exit := time.NewTicker(time.Minute * 2)
	defer ticker.Stop()
	defer exit.Stop()
	//log.Printf("connected to ws")
	for {
		select {
		case <-exit.C:
			return nil
		case <-ticker.C:

			for _, v := range constants.EnvPackageNamespace {
				datamap := model.PackageStatus{}
				datamap.Namespace = v
				//log.Printf("NS to "+v)
				res, err := clientset.CoreV1().Pods(v).List(ctx, metav1.ListOptions{})
				if err != nil {
					log.Error(err)
					datamap.Status = "not-installed"
					websocket2.EmitEnvPackageStatus(datamap, input.ID, wsConn, mutex)
					continue
				}
				//log.Println(res)
				if len(res.Items) > 0 {
					datamap.Status = "installed"
				} else {
					datamap.Status = "not-installed"
				}
				//log.Println(datamap)
				websocket2.EmitEnvPackageStatus(datamap, input.ID, wsConn, mutex)
			}
		}

	}
}

func GetPackageNamespace() []string {
	repoUrl := os.Getenv("HELM_CHART_URL")
	if repoUrl == "" {
		repoUrl = "https://berrybytes.github.io/helm-chart-org"
	}
	response, err := http.Get(repoUrl + "/packages/namespaces/namespace.json")
	if err != nil {
		log.Error("getting namespace error :: ", err)
		return nil
	}
	defer response.Body.Close()
	var packages map[string]string
	err = json.NewDecoder(response.Body).Decode(&packages)
	if err != nil {
		log.Error("Error while unmarshalling the body :: ", err)
		return nil
	}
	var packageNamespaces []string
	for _, ns := range packages {
		packageNamespaces = append(packageNamespaces, ns)
	}
	return packageNamespaces
}
