package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"01cloud-core/model"
	"01cloud-core/src/filemanager"
	"01cloud-core/utils"
	"01cloud-core/utils/constants"

	"cloud.google.com/go/firestore"

	helperV2 "01cloud-core/utils/helper"

	store "github.com/berrybytes/01cloud-store"
	smodel "github.com/berrybytes/01cloud-store/model"
	"github.com/gosimple/slug"
	log "github.com/sirupsen/logrus"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/client-go/kubernetes"
)

var sClient = store.NewStore()

type Interface interface {
	GetConfig() kubernetes.Interface
	CreateStorage(clientSet kubernetes.Interface, fsClient *firestore.Client, input *model.CronEnvironment) string
	DeleteStorage(input *model.CronEnvironment) string
	UpdateStorage(input *model.CronEnvironment)
	FetchStorage(clientSet kubernetes.Interface) string
}

func (services *Services) FetchStorage(clientSet kubernetes.Interface) error {
	ctx := context.Background()
	namespace := utils.GetNamespace(services.environment)
	data, err := clientSet.CoreV1().PersistentVolumeClaims(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		helperV2.SendErrorMessage(services.environment.ID, constants.ERROR_LIST_PVC, err)
		return err
	}
	log.Debugf("Fetch storage data %v", data.Items)
	err = sClient.Storage().DeleteStorageDataAll(namespace)
	if err != nil {
		log.Debug(err)
	}
	for _, d := range data.Items {
		_ = findStorageFromName(services.environment.Storage, d.Name)
		// if st.ID != 0 {
		// 	// client.Storage().StorageData(smodel.StoragePublish{
		// 	// 	ID:        int(st.ID),
		// 	// 	Success:   true,
		// 	// 	Message:   "Fetched",
		// 	// 	Namespace: namespace,
		// 	// 	Data:      &d,
		// 	// })
		// }
	}
	return errors.New(MessageFetchedStorage)
}

func findStorageFromName(arr []model.Storage, name string) model.Storage {
	for _, d := range arr {
		if d.VolumeName != nil && *d.VolumeName == name {
			return d
		}
	}
	return model.Storage{}
}
func findStorageNameFromID(arr []model.Storage, id uint) string {
	for _, d := range arr {
		if d.ID == id {
			return *d.VolumeName
		}
	}
	return ""
}

type Services struct {
	environment *model.Environment
	storage     *model.Storage
}

func New(input *model.StorageEnvironment) *Services {
	return &Services{
		environment: &input.Env,
		storage:     &input.Storage,
	}
}

func (services *Services) GetConfig() (kubernetes.Interface, error) {
	clientSet, _, err := utils.GetActionConfig(services.environment)
	if err != nil {
		return nil, err
	}
	return clientSet, nil
}

func (services *Services) CreateStorage(clientSet kubernetes.Interface) error {
	ctx, globalCancel := context.WithCancel(context.Background())
	defer globalCancel()
	services.storage.Name = slug.Make(services.storage.Name)
	namespace := utils.GetNamespace(services.environment)
	deployName := fmt.Sprintf("%s-%s", utils.GetReleaseId(services.environment), services.environment.Application.Plugin.Name)
	deploy, err := clientSet.AppsV1().Deployments(utils.GetNamespace(services.environment)).Get(ctx, deployName, metav1.GetOptions{})
	if err != nil {
		e := fmt.Errorf("storage not created:: %s", err)
		helperV2.SendErrorMessage(services.environment.ID, constants.ERROR_GET_DEPLOYMENT, e)
		return errors.New(MessageCreateStorageFailed)
	}
	containers := deploy.Spec.Template.Spec.Containers
	if len(containers) == 0 {
		log.Error(MessageErrorOnGettingPod)
		return errors.New(MessageErrorOnGettingPod)
	}
	pvc, err := clientSet.CoreV1().PersistentVolumeClaims(namespace).Create(ctx, services.getStorageManifest(), metav1.CreateOptions{})
	if err != nil {
		e := fmt.Errorf("storage not created:: %s", err)
		helperV2.SendErrorMessage(services.environment.ID, constants.ERROR_CREATE_PVC, e)
		return errors.New(MessageCreateStorageFailed)
	}
	storageName := fmt.Sprintf("storage-%s-%d-binding", services.environment.Application.Plugin.Name, services.storage.ID)
	deploy.Spec.Template.Spec.Volumes = append(deploy.Spec.Template.Spec.Volumes, v1.Volume{
		Name: storageName,
		VolumeSource: v1.VolumeSource{
			PersistentVolumeClaim: &v1.PersistentVolumeClaimVolumeSource{
				ClaimName: storageName,
			},
		},
	})
	for i, container := range deploy.Spec.Template.Spec.Containers {
		deploy.Spec.Template.Spec.Containers[i].VolumeMounts = append(container.VolumeMounts, v1.VolumeMount{
			Name:      storageName,
			MountPath: *services.storage.MountPath,
		})
	}
	js, err := json.Marshal(map[string]interface{}{
		"spec": deploy.Spec,
	})
	if err != nil {
		log.Error(err)
	}
	_, err = clientSet.AppsV1().Deployments(namespace).
		Patch(ctx, deploy.Name, types.StrategicMergePatchType, js, metav1.PatchOptions{}, "")
	if err != nil {
		log.Error(err)
		e := fmt.Errorf("storage not created:: %s", err)
		helperV2.SendErrorMessage(services.environment.ID, constants.ERROR_PATCH_DEPLOYMENT, e)
		return errors.New(MessageCreateStorageFailed)
	}
	time.Sleep(10 * time.Second)
	err = filemanager.UpdateFileManager(services.environment)
	if err != nil {
		log.Error(err)
	}
	err = sClient.Storage().StorageData(smodel.StoragePublish{
		ID:        int(services.storage.ID),
		Success:   true,
		Message:   MessageCreateStorage,
		Namespace: namespace,
		Data:      pvc,
	})
	if err != nil {
		log.Error(err)
	}
	return nil
}

func (services *Services) DeleteStorage(clientSet kubernetes.Interface) error {
	ctx := context.Background()
	namespace := utils.GetNamespace(services.environment)
	storageName := fmt.Sprintf("storage-%s-%d-binding", services.environment.Application.Plugin.Name, services.storage.ID)
	deployName := fmt.Sprintf("%s-%s", utils.GetReleaseId(services.environment), services.environment.Application.Plugin.Name)
	deploy, err := clientSet.AppsV1().Deployments(utils.GetNamespace(services.environment)).Get(ctx, deployName, metav1.GetOptions{})
	if err != nil {
		log.Error(err)
		return errors.New(MessageErrorOnGettingPod)
	}
	containers := deploy.Spec.Template.Spec.Containers
	if len(containers) == 0 {
		log.Error(MessageErrorOnGettingPod)
		return errors.New(MessageErrorOnGettingPod)
	}
	for i, container := range containers {
		var volMount []v1.VolumeMount
		for _, v := range container.VolumeMounts {
			if v.Name != storageName {
				volMount = append(volMount, v)
			}
		}
		log.Debugf("Vol mounts %v", volMount)
		deploy.Spec.Template.Spec.Containers[i].VolumeMounts = volMount
	}
	var volumes []v1.Volume
	for _, v := range deploy.Spec.Template.Spec.Volumes {
		if v.Name != storageName {
			volumes = append(volumes, v)
		}
	}
	log.Debugf("Volumes %v", volumes)
	deploy.Spec.Template.Spec.Volumes = volumes
	_, err = clientSet.AppsV1().Deployments(namespace).
		Update(ctx, deploy, metav1.UpdateOptions{})
	if err != nil {
		log.Error(err)
		return errors.New(MessageUpdateStorageFailed)
	}
	err = clientSet.CoreV1().PersistentVolumeClaims(namespace).Delete(ctx, storageName, metav1.DeleteOptions{})
	if err != nil {
		log.Error(err)
		return errors.New(MessageUpdateStorageFailed)
	}
	time.Sleep(10 * time.Second)
	err = filemanager.UpdateFileManager(services.environment)
	if err != nil {
		log.Error("error occurs on updating filemanager :: ", err)
	}
	err = sClient.Storage().DeleteStorageDataById(namespace, services.storage.ID)
	if err != nil {
		log.Error(err)
	}
	return nil
}

func (services *Services) UpdateStorage(clientSet kubernetes.Interface) error {
	ctx, globalCancel := context.WithCancel(context.Background())
	defer globalCancel()
	namespace := utils.GetNamespace(services.environment)
	storageName := fmt.Sprintf("storage-%s-%d-binding", services.environment.Application.Plugin.Name, services.storage.ID)
	if services.environment.GitBranch == "" {
		storageName = findStorageNameFromID(services.environment.Storage, services.storage.ID)
	}
	deployName := fmt.Sprintf("%s-%s", utils.GetReleaseId(services.environment), services.environment.Application.Plugin.Name)
	deploy, err := clientSet.AppsV1().Deployments(utils.GetNamespace(services.environment)).Get(ctx, deployName, metav1.GetOptions{})
	if err != nil {
		e := fmt.Errorf("storage not created:: %s", err)
		helperV2.SendErrorMessage(services.environment.ID, constants.ERROR_GET_DEPLOYMENT, e)
		return errors.New(MessageCreateStorageFailed)
	}
	containers := deploy.Spec.Template.Spec.Containers
	if len(containers) == 0 {
		log.Error(MessageErrorOnGettingPod)
		return errors.New(MessageErrorOnGettingPod)
	}
	if services.storage.MountPath != nil {
		var vms []v1.VolumeMount
		for _, d := range containers[0].VolumeMounts {
			if d.Name == storageName {
				d.MountPath = *services.storage.MountPath
			}
			vms = append(vms, d)
		}
		deploy.Spec.Template.Spec.Containers[0].VolumeMounts = vms
	}
	data, err := clientSet.CoreV1().PersistentVolumeClaims(namespace).Get(ctx, storageName, metav1.GetOptions{})
	if err != nil {
		log.Error(err)
		return errors.New(MessageUpdateStorageFailed)
	}
	data.Spec.Resources.Requests = v1.ResourceList{
		v1.ResourceStorage: resource.MustParse(fmt.Sprintf("%d%s", services.storage.Capacity, "Mi")),
	}
	pvc, err := clientSet.CoreV1().PersistentVolumeClaims(namespace).Update(ctx, data, metav1.UpdateOptions{})
	if err != nil {
		e := fmt.Errorf("storage not updated :: %s", err)
		helperV2.SendErrorMessage(services.environment.ID, constants.ERROR_UPDATE_PVC, e)
		return errors.New(MessageUpdateStorageFailed)
	}
	_, err = clientSet.AppsV1().Deployments(namespace).Update(ctx, deploy, metav1.UpdateOptions{})
	if err != nil {
		e := fmt.Errorf("storage not updated :: %s", err)
		helperV2.SendErrorMessage(services.environment.ID, constants.ERROR_UPDATE_DEPLOYMENT, e)
		return errors.New(MessageUpdateStorageFailed)
	}
	err = sClient.Storage().DeleteStorageDataById(namespace, services.storage.ID)
	if err != nil {
		log.Error(err)
	}
	time.Sleep(10 * time.Second)
	err = filemanager.UpdateFileManager(services.environment)
	if err != nil {
		log.Error("err while updating fileManager :: ", err)
	}
	err = sClient.Storage().StorageData(smodel.StoragePublish{
		ID:        int(services.storage.ID),
		Success:   true,
		Message:   MessageUpdateStorage,
		Namespace: namespace,
		Data:      pvc,
	})
	if err != nil {
		log.Error(err)
	}
	return nil
}

func (services *Services) getStorageManifest() *v1.PersistentVolumeClaim {
	namespace := utils.GetNamespace(services.environment)
	storageSpec := &v1.PersistentVolumeClaim{
		TypeMeta: metav1.TypeMeta{
			Kind:       "PersistentVolumeClaim",
			APIVersion: "v1",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      fmt.Sprintf("storage-%s-%d-binding", services.environment.Application.Plugin.Name, services.storage.ID),
			Namespace: namespace,
			Labels: map[string]string{
				"app":                        "node",
				"app.kubernetes.io/provider": "zerone",
			},
			Annotations: map[string]string{
				"io.kubernetes.job/type":     "01cloud-storage",
				"app.01cloud.io/storageName": services.storage.Name,
			},
		},
		Spec: v1.PersistentVolumeClaimSpec{
			AccessModes: []v1.PersistentVolumeAccessMode{
				v1.ReadWriteOnce,
			},
			Resources: v1.VolumeResourceRequirements{
				Requests: v1.ResourceList{
					v1.ResourceStorage: resource.MustParse(fmt.Sprintf("%d%s", services.storage.Capacity, "Mi")),
				},
			},
		},
	}
	if services.storage.StorageType != nil && *services.storage.StorageType == "RWX" && services.environment.Application.Cluster.StorageClass != "" {
		storageSpec.Spec.AccessModes = []v1.PersistentVolumeAccessMode{
			v1.ReadWriteMany,
		}
		storageSpec.Spec.StorageClassName = &services.environment.Application.Cluster.StorageClass
	}
	return storageSpec
}

// func (services *Services) getStorageUpdateManifest() *v1.PersistentVolumeClaim {
// 	services.storage.Name = slug.Make(services.storage.Name)
// 	storageSpec := &v1.PersistentVolumeClaim{
// 		Spec: v1.PersistentVolumeClaimSpec{
// 			Resources: v1.ResourceRequirements{
// 				Requests: v1.ResourceList{
// 					v1.ResourceStorage: resource.MustParse(fmt.Sprintf("%d%s", services.storage.Capacity, "Mi")),
// 				},
// 			},
// 		},
// 	}
// 	return storageSpec
// }

const (
	MessageCreateStorage        = "successfully created storage"
	MessageUpdateStorage        = "successfully updated storage"
	MessageDeleteStorage        = "successfully deleted storage"
	MessageFetchedStorage       = "successfully fetched storage"
	MessageEnvironmentNotReady  = "environment is not ready"
	MessageStatusUpdateStorage  = "storage status updated"
	MessageCreateStorageFailed  = "storage not created"
	MessageErrorOnGettingPod    = "error on getting pod"
	MessageUpdateStorageFailed  = "storage not updated"
	MessageFetchStorageNotFound = "storage fetch error"
)
