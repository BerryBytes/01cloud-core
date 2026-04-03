package src

import (
	"01cloud-core/src/secret"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	store "github.com/berrybytes/01cloud-store"
	"github.com/gosimple/slug"

	log "github.com/sirupsen/logrus"

	"01cloud-core/src/reloader"
	"01cloud-core/utils/constants"

	"01cloud-core/connection"
	ws "01cloud-core/src/websocket"
	"01cloud-core/utils"

	"github.com/gorilla/websocket"
	"helm.sh/helm/v3/pkg/release"
	v1 "k8s.io/api/core/v1"

	"01cloud-core/model"
	"01cloud-core/src/agent"
	"01cloud-core/src/helper"
	podWatcher "01cloud-core/src/watcher"
	helperV2 "01cloud-core/utils/helper"
	store_helper "01cloud-core/utils/store"

	pg "github.com/go-pg/pg/v9"
	helm3loader "helm.sh/helm/v3/pkg/chart/loader"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

var sClient = store.NewStore()
var queue helperV2.QueueDefInterface

func GetQueueInstance() helperV2.QueueDefInterface {
	if queue == nil {
		queue, err := helperV2.NewQueue().GetQueue()
		if err != nil {
			log.Error(err)
		}
		return queue
	}
	return queue
}

func BuildConfigFromFlags(clusterConfig *model.Cluster) (*rest.Config, error) {
	path := clusterConfig.ConfigPath
	if path != "" {
		if _, err := os.Stat(path); err != nil {
			return nil, fmt.Errorf("cluster config not exits. %s", path)
		}
	}
	return clientcmd.BuildConfigFromFlags("", path)

}

func WatchPods(context context.Context) {
	db := pg.Connect(&pg.Options{
		User:     os.Getenv("DB_USER"),
		Password: os.Getenv("DB_PASSWORD"),
		Addr:     fmt.Sprintf("%s:%s", os.Getenv("DB_HOST"), os.Getenv("DB_PORT")),
		Database: os.Getenv("DB_NAME"),
	})
	defer db.Close()

	var clusters []model.Cluster

	err := db.Model(&clusters).Select()
	if err != nil {
		log.Errorln("unable to search :: ", err)
	}
	for _, cluster := range clusters {
		_, client, _ := utils.InitCluster(&cluster)

		namespaces, err := client.CoreV1().Namespaces().List(context, metav1.ListOptions{})
		if err != nil {
			log.Errorln("namespaces not found :: ", cluster.Name)
			continue
		}
		for _, namespace := range namespaces.Items {
			if strings.HasPrefix(namespace.Name, "01cloud") {
				if err := podWatcher.WatchPodEvents(context, client, namespace.Namespace, ""); err != nil {
					log.Errorf("error %v", err)
				}
			}
		}
	}
}

func CreateRelease(data interface{}) error {
	input := utils.GetEnv(data)
	ctx := context.Background()
	globalCtx, globalCancel := context.WithCancel(ctx)
	defer globalCancel()
	clientSet, actionConfig, err := utils.GetActionConfig(input)

	wsConn, mutex := connection.WebsocketConn(input)
	defer connection.CloseWebsocketConn(wsConn)
	releaseId := utils.GetReleaseId(input)
	if err == nil {
		if _, err := os.Stat(fmt.Sprintf("%s/%s-%s.tgz", input.PluginVersion.Url, input.Application.Plugin.Name, input.PluginVersion.Version)); err == nil {
			SendMessage(wsConn, nil, true, "Plugin initialized", utils.GetNamespace(input), releaseId, mutex)
		} else {
			e := fmt.Errorf("unable to load plugin :: %s", err)
			SendMessage(wsConn, err, false, e.Error(), utils.GetNamespace(input), releaseId, mutex)
			helperV2.SendErrorMessage(input.ID, constants.ERROR_NO_PLUGIN, e)
			return e
		}
		namespace := utils.GetNamespace(input)
		err = CreateNamespace(globalCtx, clientSet, input)
		if err != nil {
			e := fmt.Errorf("unable to create namespace :: %s", err)
			SendMessage(wsConn, err, false, e.Error(), utils.GetNamespace(input), releaseId, mutex)
			helperV2.SendErrorMessage(input.ID, constants.ERROR_CREATE_NAMESPACE, e)
			return e
		}

		if input.Application.ServiceType == 1 && input.CiRequest.ImageRepoProvider == constants.EKS {
			time.Sleep(3 * time.Second)
			registry, err := secret.GetSecret(globalCtx, clientSet, namespace)
			if err != nil {
				e := fmt.Errorf("unable to read registry detail :: %s", err)
				SendMessage(wsConn, err, false, e.Error(), utils.GetNamespace(input), releaseId, mutex)
				helperV2.SendErrorMessage(input.ID, constants.ERROR_REGISTRY_DETAIL, e)
				return e
			}
			input.CiRequest.ImageRepoService = registry.ImageRepoService
		}
		dat, err := os.ReadFile(fmt.Sprintf("%s/%s-%s.tgz", input.PluginVersion.Url, input.Application.Plugin.Name, input.PluginVersion.Version))
		if err != nil {
			e := fmt.Errorf("unable to load plugin :: %s", err)
			SendMessage(wsConn, err, false, e.Error(), utils.GetNamespace(input), releaseId, mutex)
			helperV2.SendErrorMessage(input.ID, constants.ERROR_NO_PLUGIN, e)
			return e
		}
		helm3Chart, err := helm3loader.LoadArchive(bytes.NewReader(dat))
		if err != nil {
			e := fmt.Errorf("unable to install plugin :: %s", err)
			SendMessage(wsConn, err, false, e.Error(), utils.GetNamespace(input), releaseId, mutex)
			helperV2.SendErrorMessage(input.ID, constants.ERROR_INSTALL_PLUGIN, e)
			return e
		}
		valueString, fqdn, err := GetManifest(input)
		if err != nil {
			e := fmt.Errorf("unable  to get values yaml:: %s", err)
			SendMessage(wsConn, err, false, e.Error(), utils.GetNamespace(input), releaseId, mutex)
			helperV2.SendErrorMessage(input.ID, constants.ERROR_VALUES_YAML, e)
			return e
		}
		go FetchEvents(globalCtx, clientSet, wsConn, mutex, input)
		oldRelease, err := agent.GetRelease(actionConfig, utils.GetReleaseId(input))
		var res *release.Release
		if err == nil && oldRelease != nil {
			SendMessage(wsConn, nil, true, "Upgrading environment please be patient...", utils.GetNamespace(input), releaseId, mutex)
			res, err = agent.UpgradeRelease(actionConfig, utils.GetReleaseId(input), valueString, helm3Chart)
		} else {
			SendMessage(wsConn, nil, true, "Creating environment please be patient...", utils.GetNamespace(input), releaseId, mutex)
			res, err = agent.CreateRelease(actionConfig, utils.GetReleaseId(input), namespace, valueString, helm3Chart)
		}
		if err == nil {
			helmRes := helper.ConvertHelmRelease(res)
			err = sClient.ReleaseInfo().StoreRelease(utils.GetReleaseId(input), &helmRes, valueString, fqdn)
			if err != nil {
				log.Error(err)
			}
			if input.ServiceType == 1 || input.ServiceType == 2 {
				tag := input.ImageTag
				if input.ServiceType == 1 {
					tag = input.GitBranch
				}
				err = sClient.ReleaseInfo().StoreRevison(tag, &helmRes)
				if err != nil {
					log.Error(err)
				}
			}
			time.Sleep(1 * time.Second)
			reloaderClient := reloader.New(input)
			reloaderClient.ApplyReloader(clientSet, input.ApplyImmediately)

			if oldRelease == nil && input.ServiceType != 5 {
				err := createRootHttpProxy(clientSet, &model.PluginRequest{Env: input, AddOn: nil})
				if err != nil {
					SendMessage(wsConn, nil, false, "Unable to create http proxy created", utils.GetNamespace(input), releaseId, mutex)
				} else {
					SendMessage(wsConn, nil, true, "Environment created", utils.GetNamespace(input), releaseId, mutex)
				}
			} else {
				SendMessage(wsConn, nil, true, "Environment Updated", utils.GetNamespace(input), releaseId, mutex)
			}
			ScaleEnvironment(clientSet, input)
			CreateUpdateLimitRange(clientSet, input)
			envInput := model.PluginRequest{Env: input, AddOn: nil}
			err = utils.UpdateDeployAndStsServiceAccount(clientSet, ctx, &envInput, false)
			if err != nil {
				log.Error(err)
			}
			inputData, _ := json.Marshal(input)
			go func(inputdata []byte) {
				err = UpdateEnvironmentState(inputdata)
				if err != nil {
					log.Error(err)
				}
			}(inputData)

			AddLabel(clientSet, input)
			if input.CloneEnvironment != nil {
				log.Debug("clone environment :: ", input.CloneEnvironment)
				SendMessage(wsConn, nil, true, "Cloning environment please be patient...", utils.GetNamespace(input), releaseId, mutex)
				time.Sleep(20 * time.Second)
				err = GetQueueInstance().Publish(constants.PostCreateEnvironment, input.CloneEnvironment)
				if err != nil {
					e := fmt.Errorf("error in post clone environment :: %s", err)
					helperV2.SendErrorMessage(input.ID, constants.ERROR_POST_CLONE_ENV, e)
					return e
				}
				if input.CloneEnvironment.IsPVC {
					err = ClonePVC(ctx, input)
					if err != nil {
						log.Error("clone pvc error occured :: ", err)
						helperV2.SendErrorMessage(input.ID, constants.ERROR_CLONE_ENV, err)
						return err
					}
				}
				SendMessage(wsConn, nil, true, "Environment Cloned", utils.GetNamespace(input), releaseId, mutex)
			}
			if input.ServiceType == 0 || input.ServiceType == 5 { // in case of template environment
				time.Sleep(20 * time.Second)
				data, err := clientSet.CoreV1().PersistentVolumeClaims(namespace).List(globalCtx, metav1.ListOptions{})
				if err != nil {
					return err
				}
				deployName := fmt.Sprintf("%s-%s", utils.GetReleaseId(input), input.Application.Plugin.Name)
				deploy, err := clientSet.AppsV1().Deployments(utils.GetNamespace(input)).Get(ctx, deployName, metav1.GetOptions{})
				if err != nil {
					log.Error(err)
				}
				envInput := model.PluginRequest{Env: input, AddOn: nil}
				err = utils.UpdateDeployAndStsServiceAccount(clientSet, ctx, &envInput, false)
				if err != nil {
					log.Error(err)
				}
				statefulSets, err := clientSet.AppsV1().StatefulSets(utils.GetNamespace(input)).List(ctx, metav1.ListOptions{})
				if err != nil {
					log.Error(err)
				}
				storage := []*model.Storage{}
				for _, pvc := range data.Items {
					st := model.Storage{
						EnvironmentID: input.ID,
						Name:          pvc.Name,
						VolumeName:    stringPointer(pvc.Name),
					}
					capacity, ok := pvc.Spec.Resources.Requests.Storage().AsInt64()
					if ok {
						st.Capacity = uint64(capacity / 1024 / 1024)
					}
					modes := pvc.Spec.AccessModes
					if len(modes) > 0 {
						st.AccessModes = stringPointer(string(modes[0]))
					}
					for _, cnt := range deploy.Spec.Template.Spec.Containers {
						for _, vm := range cnt.VolumeMounts {
							if vm.Name == pvc.Name {
								st.MountPath = stringPointer(vm.MountPath)
								st.AttachedTo = stringPointer(vm.Name)
							}
						}
					}
					if statefulSets != nil && len(statefulSets.Items) > 0 {
						for _, stateful := range statefulSets.Items {
							for _, cnt := range stateful.Spec.Template.Spec.Containers {
								for _, vm := range cnt.VolumeMounts {
									if strings.HasPrefix(pvc.Name, vm.Name) {
										st.MountPath = stringPointer(vm.MountPath)
										st.AttachedTo = stringPointer(vm.Name)
									}
								}
							}
						}
					}
					storage = append(storage, &st)
				}
				err = GetQueueInstance().Publish(constants.CreatedTemplateStorage, map[string]interface{}{
					"environment_id": input.ID,
					"storage":        storage,
				})
				if err != nil {
					helperV2.SendErrorMessage(input.ID, constants.ERROR_CREATE_TEMP_STORAGE, err)
					return err
				}
				checkAndpatchNfsDeployment(clientSet, input, valueString, namespace)
			}
			return nil
		} else {
			var e error
			if oldRelease == nil {
				e = fmt.Errorf("failed to create new release : %s", err)
				SendMessage(wsConn, err, false, e.Error(), utils.GetNamespace(input), releaseId, mutex)
				helperV2.SendErrorMessage(input.ID, constants.ERROR_CREATE_NEW_RELEASE, err)
			} else {
				e = fmt.Errorf("failed to upgrade new release : %s", err)
				SendMessage(wsConn, err, false, e.Error(), utils.GetNamespace(input), releaseId, mutex)
				helperV2.SendErrorMessage(input.ID, constants.ERROR_UPGRADE_NEW_RELEASE, err)
			}
			return e
		}
	} else {
		e := fmt.Errorf("could not connect to the cluster : %s", err)
		SendMessage(wsConn, err, false, e.Error(), utils.GetNamespace(input), releaseId, mutex)
		helperV2.SendErrorMessage(input.ID, constants.ERROR_CONNECT_CLUSTER, err)
		return e
	}
}

func checkAndpatchNfsDeployment(clientset *kubernetes.Clientset, input *model.Environment, valuesString, namespace string) {
	if !strings.Contains(valuesString, "rwxEnable: true") || input.Application.Cluster.StorageClass == "" {
		return
	}
	// list all the deployments in the default namespace
	deploy, err := clientset.AppsV1().Deployments(namespace).List(context.Background(), metav1.ListOptions{})
	if err != nil {
		return
	}
	if len(deploy.Items) != 1 {
		return
	}
	fsGroup := deploy.Items[0].Spec.Template.Spec.SecurityContext.FSGroup
	if fsGroup == nil {
		return
	}
	ebsNamespace := "openebs"
	// Set up the list options with the label selector
	listOptions := metav1.ListOptions{
		LabelSelector: metav1.FormatLabelSelector(&metav1.LabelSelector{
			MatchLabels: map[string]string{
				"nfs.openebs.io/nfs-pvc-namespace": namespace,
			},
		}),
	}
	deployments, err := clientset.AppsV1().Deployments(ebsNamespace).List(context.Background(), listOptions)
	if err != nil {
		return
	}
	// define the deployment name and namespace
	deploymentName := deployments.Items[0].Name
	// define the patch object as a JSON string
	patch := []byte(`[
							{
							"op": "replace",
							"path": "/spec/template/spec/securityContext/fsGroup",
							"value": ` + fmt.Sprint(*fsGroup) + `
							},
							{
							"op": "replace",
							"path": "/spec/template/spec/securityContext/fsGroupChangePolicy",
							"value": "OnRootMismatch"
							}
							]`)
	_, _ = clientset.AppsV1().Deployments(ebsNamespace).Patch(context.Background(), deploymentName, types.JSONPatchType, patch, metav1.PatchOptions{})
}

func stringPointer(value string) *string {
	return &value
}

func UpgradeRelease(data interface{}) error {
	input := utils.GetEnv(data)
	ctx := context.Background()
	globalCtx, globalCancel := context.WithCancel(ctx)
	defer globalCancel()

	clientSet, actionConfig, err := utils.GetActionConfig(input)
	wsConn, mutex := connection.WebsocketConn(input)
	defer connection.CloseWebsocketConn(wsConn)
	releaseId := utils.GetReleaseId(input)
	if err == nil {
		dat, err := os.ReadFile(fmt.Sprintf("%s/%s-%s.tgz", input.PluginVersion.Url, input.Application.Plugin.Name, input.PluginVersion.Version))
		if err != nil {
			e := fmt.Errorf("unable to initialize plugin :: %s", err)
			SendMessage(wsConn, err, false, e.Error(), utils.GetNamespace(input), releaseId, mutex)
			helperV2.SendErrorMessage(input.ID, constants.ERROR_NO_PLUGIN, e)
			return e
		}
		SendMessage(wsConn, err, true, "Plugin initialized", utils.GetNamespace(input), releaseId, mutex)
		helm3Chart, err := helm3loader.LoadArchive(bytes.NewReader(dat))
		if err != nil {
			e := fmt.Errorf("unable to load helm chart :: %s", err)
			SendMessage(wsConn, err, false, e.Error(), utils.GetNamespace(input), releaseId, mutex)
			helperV2.SendErrorMessage(input.ID, constants.ERROR_LOAD_HELM_CHART, e)
			return e
		}
		valueString, fqdn, err := GetManifest(input)

		if err != nil {
			e := fmt.Errorf("unable to get values yaml :: %s", err)
			SendMessage(wsConn, err, false, e.Error(), utils.GetNamespace(input), releaseId, mutex)
			helperV2.SendErrorMessage(input.ID, constants.ERROR_VALUES_YAML, e)
		} else {
			SendMessage(wsConn, nil, true, "Getting environment variables", utils.GetNamespace(input), releaseId, mutex)
		}
		go FetchEvents(globalCtx, clientSet, wsConn, mutex, input)
		res, err := agent.UpgradeRelease(actionConfig, utils.GetReleaseId(input), valueString, helm3Chart)
		if err == nil {
			helmRes := helper.ConvertHelmRelease(res)
			err = sClient.ReleaseInfo().StoreRelease(utils.GetReleaseId(input), &helmRes, valueString, fqdn)
			if err != nil {
				log.Error(err)
			}
			if input.ServiceType == 1 || input.ServiceType == 2 {
				tag := input.ImageTag
				if input.ServiceType == 1 {
					tag = input.GitBranch
				}
				err = sClient.ReleaseInfo().StoreRevison(tag, &helmRes)
				if err != nil {
					log.Error(err)
				}
			}
			if err != nil {
				log.Errorln("Unable to close data store client :: ", err)
			}
			SendMessage(wsConn, nil, true, "Environment updated", utils.GetNamespace(input), releaseId, mutex)
			envInput := model.PluginRequest{Env: input, AddOn: nil}
			err = utils.UpdateDeployAndStsServiceAccount(clientSet, ctx, &envInput, false)
			if err != nil {
				log.Error(err)
			}
			ScaleEnvironment(clientSet, input)
			CreateUpdateLimitRange(clientSet, input)
			inputData, _ := json.Marshal(input)
			time.Sleep(5 * time.Second)
			go func(inputdata []byte) {
				err = UpdateEnvironmentState(inputdata)
				if err != nil {
					log.Error(err)
				}
			}(inputData)
			return nil
		} else {
			e := fmt.Errorf("unable to update environment : %s", err)
			SendMessage(wsConn, err, false, e.Error(), utils.GetNamespace(input), releaseId, mutex)
			helperV2.SendErrorMessage(input.ID, constants.ERROR_UPDATE_ENV, err)
			return e
		}
	} else {
		e := fmt.Errorf("could not connect to the cluster : %s", err)
		SendMessage(wsConn, err, false, e.Error(), utils.GetNamespace(input), releaseId, mutex)
		helperV2.SendErrorMessage(input.ID, constants.ERROR_CONNECT_CLUSTER, e)
		return e
	}
}

func DestroyRelease(data interface{}) error {
	input := utils.GetEnv(data)
	ctx := context.Background()
	globalCtx, globalCancel := context.WithCancel(ctx)
	defer globalCancel()
	releaseId := utils.GetReleaseId(input)
	wsConn, mutex := connection.WebsocketConn(input)
	defer connection.CloseWebsocketConn(wsConn)
	clientSet, actionConfig, err := utils.GetActionConfig(input)
	if err == nil {
		_ = agent.DeleteRelease(actionConfig, utils.GetReleaseId(input), false)
		namespace := utils.GetNamespace(input)
		ciNamespace := utils.GetCiNamespace(input)
		// Getting pod list
		err = DeleteNamespace(globalCtx, clientSet, namespace)
		if input.Application.ServiceType == 1 {
			_ = DeleteNamespace(globalCtx, clientSet, ciNamespace)
			err = utils.DeleteCILogDirecrory(ciNamespace)
			if err != nil {
				log.Errorf("error delete ci pipleine log %s namespace directory", err)
			}
		}

		if err == nil {
			err := destroyRootHttpProxy(clientSet, &model.PluginRequest{Env: input, AddOn: nil})
			if err != nil {
				SendMessage(wsConn, nil, false, "Unable to delete http proxy created", utils.GetNamespace(input), releaseId, mutex)
			}
			err = store_helper.DeleteStoreData(sClient, input)
			if err != nil {
				log.Error(err)
			}
			return nil
		} else {
			return fmt.Errorf("error %v", err)
		}
	} else {
		SendMessage(wsConn, err, false, "Could not connect to the cluster", utils.GetNamespace(input), releaseId, mutex)
		return fmt.Errorf("could not connect to the cluster\n err ====> %v", err)
	}
}

func ListRevisions(data interface{}) error {
	input := utils.GetEnv(data)
	releaseId := utils.GetReleaseId(input)
	wsConn, mutex := connection.WebsocketConn(input)
	defer connection.CloseWebsocketConn(wsConn)
	_, actionConfig, err := utils.GetActionConfig(input)
	if err == nil {
		listRevision, err := agent.ListHelmHistory(actionConfig, releaseId)
		log.Debugf("Revision Lists :: %v", listRevision)
		if err != nil {
			log.Error(err)
			SendMessage(wsConn, nil, true, "Unable to get CD history", utils.GetNamespace(input), releaseId, mutex)
		}
		if err == nil {
			return nil
		} else {
			return fmt.Errorf("error %v", err)
		}
	} else {
		SendMessage(wsConn, err, false, "Could not get the revison history", utils.GetNamespace(input), releaseId, mutex)
		return fmt.Errorf("could not get the revison history\n err ====> %v", err)
	}
}

func RollbackRelease(data interface{}) error {
	input := utils.GetEnv(data)
	ctx := context.Background()
	globalCtx, globalCancel := context.WithCancel(ctx)
	defer globalCancel()

	releaseId := utils.GetReleaseId(input)
	clientSet, actionConfig, err := utils.GetActionConfig(input)
	wsConn, mutex := connection.WebsocketConn(input)
	defer connection.CloseWebsocketConn(wsConn)
	if err == nil {
		go FetchEvents(globalCtx, clientSet, wsConn, mutex, input)
		_, err := agent.RollbackRelease(actionConfig, utils.GetReleaseId(input), int(input.PluginVersionID))
		if err == nil {
			SendMessage(wsConn, nil, true, "Successfully rollback", utils.GetNamespace(input), releaseId, mutex)
			inputData, _ := json.Marshal(input)
			go func(inputdata []byte) {
				err = UpdateEnvironmentState(inputdata)
				if err != nil {
					log.Error(err)
				}
			}(inputData)
			return nil
		} else {
			SendMessage(wsConn, err, false, "Could not roll back", utils.GetNamespace(input), releaseId, mutex)
			return fmt.Errorf("could not Roll back \n err ====> %v", err)
		}
	} else {
		SendMessage(wsConn, err, false, "Could not connect to the cluster", utils.GetNamespace(input), releaseId, mutex)
		return fmt.Errorf("could not connect to the cluster\n err ====> %v", err)
	}
}

func SendMessage(wsConn *websocket.Conn, err error, success bool, message, namespace string, releaseId string, mutex *sync.Mutex) {
	var tp string
	if success {
		tp = "Normal"
	} else {
		tp = "Error"
	}

	event := &v1.Event{
		TypeMeta: metav1.TypeMeta{},
		ObjectMeta: metav1.ObjectMeta{
			Name:              releaseId,
			Namespace:         namespace,
			CreationTimestamp: metav1.Time{Time: time.Now()},
		},
		InvolvedObject: v1.ObjectReference{},
		Message:        message,
		Source:         v1.EventSource{},
		FirstTimestamp: metav1.Time{Time: time.Now()},
		LastTimestamp:  metav1.Time{Time: time.Now()},
		Type:           tp,
		EventTime:      metav1.MicroTime{},
	}
	go func() {
		err = sClient.Event().StoreEventData(event)
		if err != nil {
			log.Error(err)
		}
	}()
	go ws.EmitEvents(event, wsConn, mutex)
	//helper.StoreEnvironmentLogs(fsClient, environmentLog)
	//ws.EmitCDStatus(&environmentLog, wsConn)
}

func AddLabel(clientset *kubernetes.Clientset, input *model.Environment) {
	podsClient := clientset.CoreV1().Pods(utils.GetNamespace(input))
	podlist, err := podsClient.List(context.TODO(), metav1.ListOptions{})
	if err != nil {
		log.Error(err)
		return
	}
	for _, n := range podlist.Items {
		if _, ok := n.ObjectMeta.Labels["app.01cloud.io/project_id"]; !ok {
			n.ObjectMeta.Labels["app.01cloud.io/project_id"] = fmt.Sprint(input.Application.ProjectID)
			n.ObjectMeta.Labels["app.01cloud.io/client_name"] = slug.Make(input.Application.Project.User.FirstName + "_" + input.Application.Project.User.LastName)
			_, err = podsClient.Update(context.TODO(), &n, metav1.UpdateOptions{})
			if err != nil {
				log.Error(err)
			}
		}
	}
}

func SchedulEnvironment(data interface{}) error {
	input := utils.GetEnv(data)
	if _, ok := input.Schedules["enabled"]; !ok {
		return errors.New("***Invaild schedule***")
	}
	log.Debugf("Schedule Message :: %v", input.Schedules)
	ctx := context.Background()
	globalCtx, globalCancel := context.WithCancel(ctx)
	defer globalCancel()
	namespace := utils.GetNamespace(input)
	schedules := &[]model.Schedulenvironment{
		{
			Name:      fmt.Sprintf("%s-start-schedule", namespace),
			Schedule:  input.Schedules["start"].(string),
			Namespace: namespace,
			Enabled:   input.Schedules["enabled"].(bool),
			Command:   fmt.Sprintf("curl -X POST -s '%s/environment/%d/start-stop?token=%s&type=start'", os.Getenv("API_LOCAL_URL"), input.ID, os.Getenv("API_SECRET")),
		},
		{
			Name:      fmt.Sprintf("%s-stop-schedule", namespace),
			Schedule:  input.Schedules["stop"].(string),
			Namespace: namespace,
			Enabled:   input.Schedules["enabled"].(bool),
			Command:   fmt.Sprintf("curl -X POST -s '%s/environment/%d/start-stop?token=%s&type=stop'", os.Getenv("API_LOCAL_URL"), input.ID, os.Getenv("API_SECRET")),
		},
	}
	clientSet, _, err := utils.GetActionConfig(input)
	if err == nil {
		for _, schedule := range *schedules {
			_, err := clientSet.BatchV1().CronJobs(schedule.Namespace).Get(globalCtx, schedule.Name, metav1.GetOptions{})
			if err == nil {
				_, err = clientSet.BatchV1().CronJobs(schedule.Namespace).Update(globalCtx, GetScheduleManifest(schedule), metav1.UpdateOptions{})
				if err != nil {
					continue
				}
			} else {
				_, err = clientSet.BatchV1().CronJobs(schedule.Namespace).Create(globalCtx, GetScheduleManifest(schedule), metav1.CreateOptions{})
				if err != nil {
					continue
				}
			}
		}
		return errors.New("***Successfully created schedule environment***")
	}
	e := fmt.Errorf("could not connect to the cluster : %s", err)
	helperV2.SendErrorMessage(input.ID, constants.ERROR_CONNECT_CLUSTER, e)
	return e
}
