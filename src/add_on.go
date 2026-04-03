package src

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"01cloud-core/connection"
	"01cloud-core/model"
	"01cloud-core/src/agent"
	"01cloud-core/src/helper"
	"01cloud-core/utils"
	"01cloud-core/utils/constants"
	helperV2 "01cloud-core/utils/helper"

	log "github.com/sirupsen/logrus"
	helm3loader "helm.sh/helm/v3/pkg/chart/loader"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func InstallAddOn(data interface{}) error {
	pluginRequest := utils.GetPluginRequest(data)
	ctx := context.Background()
	globalCtx, globalCancel := context.WithCancel(ctx)
	defer globalCancel()
	var input = pluginRequest.Env
	var addon = pluginRequest.AddOn
	addon.Parent = input
	clientSet, actionConfig, err := utils.GetActionConfig(input)

	wsConn, mutex := connection.WebsocketConn(input)
	defer connection.CloseWebsocketConn(wsConn)
	var releaseId = utils.GetAddOnRelease(pluginRequest)
	var namespace = utils.GetNamespace(input)
	log.Debug("Addon Installing on :: ", namespace)
	if err == nil {
		if _, err := os.Stat(fmt.Sprintf("%s/%s-%s.tgz", pluginRequest.AddOn.PluginVersion.Url, pluginRequest.AddOn.PluginVersion.Plugin.Name, pluginRequest.AddOn.PluginVersion.Version)); err == nil {
			SendMessage(wsConn, nil, true, "Add on  initialized", namespace, releaseId, mutex)
		} else {
			e := fmt.Errorf("unable to initialize plugin :: %s", err)
			SendMessage(wsConn, err, false, e.Error(), utils.GetNamespace(input), releaseId, mutex)
			helperV2.SendErrorMessage(input.ID, constants.ERROR_NO_PLUGIN, e)
			return e
		}
		err = CreateNamespace(globalCtx, clientSet, input)
		CreateUpdateLimitRange(clientSet, input)
		if err != nil {
			//SendMessage( wsConn,err,false,"Unable to Create Namespace", GetNamespace(input), releaseId, mutex)
			return fmt.Errorf("unable to Create Namespace \n err ====> %v", err)
		} else {
			SendMessage(wsConn, nil, true, fmt.Sprintf("Namespace %v created successfully", namespace), namespace, releaseId, mutex)
		}
		go FetchEvents(globalCtx, clientSet, wsConn, mutex, input)
		dat, err := os.ReadFile(fmt.Sprintf("%s/%s-%s.tgz", pluginRequest.AddOn.PluginVersion.Url, pluginRequest.AddOn.PluginVersion.Plugin.Name, pluginRequest.AddOn.PluginVersion.Version))
		if err != nil {
			e := fmt.Errorf("unable to initialize plugin :: %s", err)
			SendMessage(wsConn, err, false, e.Error(), utils.GetNamespace(input), releaseId, mutex)
			helperV2.SendErrorMessage(input.ID, constants.ERROR_NO_PLUGIN, e)
			return e
		}
		//SendMessage( wsConn,err,true,"Add on initialized", GetNamespace(input), releaseId, mutex)

		helm3Chart, err := helm3loader.LoadArchive(bytes.NewReader(dat))
		if err != nil {
			e := fmt.Errorf("unable to load helm chart :: %s", err)
			SendMessage(wsConn, err, false, e.Error(), utils.GetNamespace(input), releaseId, mutex)
			helperV2.SendErrorMessage(input.ID, constants.ERROR_LOAD_HELM_CHART, e)
			return e
		}
		pluginRequest.AddOn.Parent = pluginRequest.Env
		valueString, fqdn, err := GetManifest(pluginRequest.AddOn)
		if err != nil {
			e := fmt.Errorf("unable  to get values yaml:: %s", err)
			SendMessage(wsConn, err, false, e.Error(), utils.GetNamespace(input), releaseId, mutex)
			helperV2.SendErrorMessage(input.ID, constants.ERROR_VALUES_YAML, e)
		} else {
			SendMessage(wsConn, nil, true, "Getting environment variables", namespace, releaseId, mutex)
		}
		res, err := agent.GetRelease(actionConfig, releaseId)
		if err == nil && res != nil {
			SendMessage(wsConn, nil, true, "Upgrading please be patient...", namespace, releaseId, mutex)
			res, err = agent.UpgradeRelease(actionConfig, releaseId, valueString, helm3Chart)
		} else {
			SendMessage(wsConn, nil, true, "Creating please be patient...", namespace, releaseId, mutex)
			res, err = agent.CreateRelease(actionConfig, releaseId, namespace, valueString, helm3Chart)
		}
		if err == nil {
			helmRes := helper.ConvertHelmRelease(res)
			err = sClient.ReleaseInfo().StoreRelease(releaseId, &helmRes, valueString, fqdn)
			if err != nil {
				log.Error(err)
			}
			if err != nil {
				log.Errorln("unable to close datastore client :: ", err)
			}
			err = createRootHttpProxy(clientSet, pluginRequest)
			if err != nil {
				log.Error(err)
			}
			time.Sleep(1 * time.Second)
			AddLabel(clientSet, input)
			time.Sleep(20 * time.Second)
			data, err := clientSet.CoreV1().PersistentVolumeClaims(namespace).List(globalCtx, metav1.ListOptions{})
			if err != nil {
				helperV2.SendErrorMessage(input.ID, constants.ERROR_LIST_PVC, err)
				return err
			}
			statefulSets, err := clientSet.AppsV1().StatefulSets(utils.GetNamespace(input)).List(ctx, metav1.ListOptions{})
			if err != nil {
				log.Error(err)
			}
			err = utils.UpdateDeployAndStsServiceAccount(clientSet, ctx, pluginRequest, true)
			if err != nil {
				log.Error(err)
			}
			storage := []*model.Storage{}
			addonNamespace := "data-" + releaseId
			for _, pvc := range data.Items {
				if strings.HasPrefix(pvc.Name, addonNamespace) {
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
			}
			err = GetQueueInstance().Publish(constants.CreatedTemplateStorage, map[string]interface{}{
				"environment_id": input.ID,
				"storage":        storage,
			})
			if err != nil {
				helperV2.SendErrorMessage(input.ID, constants.ERROR_CREATE_TEMP_STORAGE, err)
				return err
			}
			if res != nil {
				SendMessage(wsConn, nil, true, "Add on installed", namespace, releaseId, mutex)
				return errors.New("add on installed successfully")
			} else {
				SendMessage(wsConn, nil, true, "Add on installed", namespace, releaseId, mutex)
				return errors.New("add on updated successfully")
			}
		} else {
			var e error
			if res != nil {
				e = fmt.Errorf("failed install addon :: %s", err)
				SendMessage(wsConn, err, false, e.Error(), namespace, releaseId, mutex)
				helperV2.SendErrorMessage(input.ID, constants.ERROR_INSTALL_ADDON, err)
			} else {
				e = fmt.Errorf("failed upgrade addon:: %s", err)
				SendMessage(wsConn, err, false, e.Error(), namespace, releaseId, mutex)
				helperV2.SendErrorMessage(input.ID, constants.ERROR_UPGRADE_ADDON, err)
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

func AddonExternalURL(data interface{}) error {
	pluginRequest := utils.GetPluginRequest(data)
	ctx := context.Background()
	globalCtx, globalCancel := context.WithCancel(ctx)
	defer globalCancel()
	var input = pluginRequest.Env
	var addon = pluginRequest.AddOn
	addon.Parent = input
	clientSet, _, err := utils.GetActionConfig(input)
	wsConn, mutex := connection.WebsocketConn(input)
	defer connection.CloseWebsocketConn(wsConn)
	var releaseId = utils.GetAddOnRelease(pluginRequest)
	if err == nil {
		if addon.ExternalURL {
			err = CreateAddonNamespace(globalCtx, clientSet, pluginRequest)
			if err != nil {
				log.Info("unable to create addon namespace :: ", err)
			}
			err = CreateTraefikIngressRoute(globalCtx, clientSet, pluginRequest, true)
			if err != nil {
				log.Info("unable to create traefik ingress route :: ", err)
			}
		} else {
			log.Info("i am here at delete ingress route")
			err = DeleteTraefikIngressRoute(globalCtx, clientSet, pluginRequest, true)
			if err != nil {
				log.Info("unable to delete traefik ingress route :: ", err)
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

func UninstallAddOn(data interface{}) error {
	pluginRequest := utils.GetPluginRequest(data)
	var input = pluginRequest.Env
	var addon = pluginRequest.AddOn
	addon.Parent = input
	client, actionConfig, err := utils.GetActionConfig(input)
	wsConn, mutex := connection.WebsocketConn(input)

	defer connection.CloseWebsocketConn(wsConn)
	var releaseId = utils.GetAddOnRelease(pluginRequest)
	if err == nil {
		err := agent.DeleteRelease(actionConfig, releaseId, false)
		if err == nil {
			err = sClient.ReleaseInfo().DeleteReleaseMeta(releaseId)
			if err != nil {
				log.Error(err)
			}
			err := UnInstallHttpRoute(client, pluginRequest)
			if err != nil {
				log.Error("error while deleting http route :: ", err)
			}
			DeletetStorage(pluginRequest, client)
			addonNamespace := utils.GetAddonNamespace(addon)
			err = DeleteNamespace(context.Background(), client, addonNamespace)
			if err != nil {
				log.Error("error while deleting addon namespace :: ", err)
			}
			err = DeleteTraefikIngressRoute(context.Background(), client, pluginRequest, true)
			if err != nil {
				log.Error("error while deleting traefik ingress route :: ", err)
			}
			SendMessage(wsConn, err, true, "Add on uninstalled", utils.GetNamespace(input), releaseId, mutex)
			time.Sleep(time.Second * 3)
			return nil
		} else {
			return fmt.Errorf("error %v", err)
		}
	} else {
		SendMessage(wsConn, err, false, "Could not connect to the cluster", utils.GetNamespace(input), releaseId, mutex)
		return fmt.Errorf("could not connect to the cluster\n err ====> %v", err)
	}
}
