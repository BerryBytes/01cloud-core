package initcontainer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"time"

	"01cloud-core/model"
	"01cloud-core/utils"
	"01cloud-core/utils/constants"

	helperV2 "01cloud-core/utils/helper"

	"cloud.google.com/go/firestore"
	store "github.com/berrybytes/01cloud-store"
	log "github.com/sirupsen/logrus"
	v13 "k8s.io/api/core/v1"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
)

var sClient = store.NewStore()

type Interface interface {
	GetConfig() kubernetes.Interface
	CreateInitContainer(clientSet kubernetes.Interface, fsClient *firestore.Client, input *model.InitContainerRequest) string
	DeleteInitContainer(input *model.InitContainerRequest) string
	UpdateInitContainer(input *model.InitContainerRequest)
}

type Services struct {
	Environment   *model.Environment
	InitContainer *model.InitContainer
}

func New(input *model.InitContainerRequest) *Services {
	return &Services{
		Environment:   &input.Env,
		InitContainer: &input.InitContainer,
	}
}

func (services *Services) GetConfig() kubernetes.Interface {
	clientSet, _, err := utils.GetActionConfig(services.Environment)
	if err != nil {
		log.Error(err)
	}
	return clientSet
}

func (services *Services) CreateInitContainer(clientSet kubernetes.Interface) error {
	ctx := context.Background()
	globalCtx, globalCancel := context.WithCancel(ctx)
	defer globalCancel()
	deployName := fmt.Sprintf("%s-%s", utils.GetReleaseId(services.Environment), services.Environment.Application.Plugin.Name)
	deploy, err := clientSet.AppsV1().Deployments(utils.GetNamespace(services.Environment)).Get(globalCtx, deployName, v1.GetOptions{})
	if err != nil {
		e := fmt.Errorf("initcontainers not created:: %s", err)
		helperV2.SendErrorMessage(services.Environment.ID, constants.ERROR_GET_DEPLOYMENT, e)
		return errors.New(MessageCreateInitContainerFailed)
	}
	if deploy.Spec.Template.Spec.InitContainers == nil {
		deploy.Spec.Template.Spec.InitContainers = []v13.Container{}
	}
	if deploy.Spec.Template.Spec.Containers == nil {
		helperV2.SendErrorMessage(services.Environment.ID, constants.ERROR_NO_CONTAINER, errors.New(MessageErrorNoContainer))
		return errors.New(MessageErrorNoContainer)
	}
	if deploy.Spec.Template.Annotations == nil {
		deploy.Spec.Template.Annotations = map[string]string{}
	}
	deploy.Spec.Template.Annotations["date"] = time.Now().String()
	deploy.Spec.Template.Spec.InitContainers = append(deploy.Spec.Template.Spec.InitContainers, services.getInitContainerManifest(deploy.Spec.Template.Spec.Containers[0]))
	js, err := json.Marshal(map[string]interface{}{
		"spec": deploy.Spec,
	})
	if err != nil {
		log.Error(err)
	}
	update, err := clientSet.AppsV1().
		Deployments(utils.GetNamespace(services.Environment)).
		Patch(globalCtx, deploy.Name, types.StrategicMergePatchType, js, v1.PatchOptions{}, "")
	if err == nil && update != nil {
		event := &v13.Event{
			TypeMeta: v1.TypeMeta{},
			ObjectMeta: v1.ObjectMeta{
				Name:              utils.GetReleaseId(services.Environment),
				Namespace:         utils.GetNamespace(services.Environment),
				CreationTimestamp: v1.Time{Time: time.Now()},
			},
			InvolvedObject: v13.ObjectReference{},
			Message:        "Init container created",
			Source:         v13.EventSource{},
			FirstTimestamp: v1.Time{Time: time.Now()},
			LastTimestamp:  v1.Time{Time: time.Now()},
			Type:           "Normal",
			EventTime:      v1.MicroTime{},
		}
		err = sClient.Event().StoreEventData(event)
		if err != nil {
			log.Error(err)
		}
	}
	if err != nil {
		e := fmt.Errorf("initContainers not created:: %s", err)
		helperV2.SendErrorMessage(services.Environment.ID, constants.ERROR_PATCH_DEPLOYMENT, e)
		return errors.New(MessageCreateInitContainerFailed)
	}
	return nil
}

func (services *Services) DeleteInitContainer(clientSet kubernetes.Interface) error {
	ctx := context.Background()
	globalCtx, globalCancel := context.WithCancel(ctx)
	defer globalCancel()
	deployName := fmt.Sprintf("%s-%s", utils.GetReleaseId(services.Environment), services.Environment.Application.Plugin.Name)
	deploy, err := clientSet.AppsV1().Deployments(utils.GetNamespace(services.Environment)).Get(globalCtx, deployName, v1.GetOptions{})
	if err != nil {
		return errors.New(MessageCreateInitContainerFailed)
	}
	if deploy.Spec.Template.Spec.InitContainers == nil {
		return errors.New("no init container available in this environment")
	}

	var containers []v13.Container
	for _, v := range deploy.Spec.Template.Spec.InitContainers {
		if v.Name != fmt.Sprintf("%s-%d", "init-container", services.InitContainer.ID) {
			containers = append(containers, v)
			break
		}
	}
	deploy.Spec.Template.Spec.InitContainers = containers
	if deploy.Spec.Template.Annotations == nil {
		deploy.Spec.Template.Annotations = map[string]string{}
	}
	deploy.Spec.Template.Annotations["date"] = time.Now().String()
	update, err := clientSet.AppsV1().Deployments(utils.GetNamespace(services.Environment)).Update(globalCtx, deploy, v1.UpdateOptions{})
	if err == nil && update != nil {
		event := &v13.Event{
			TypeMeta: v1.TypeMeta{},
			ObjectMeta: v1.ObjectMeta{
				Name:              utils.GetReleaseId(services.Environment),
				Namespace:         utils.GetNamespace(services.Environment),
				CreationTimestamp: v1.Time{Time: time.Now()},
			},
			InvolvedObject: v13.ObjectReference{},
			Message:        fmt.Sprintf("%s-%s-%d", "Deleted", "init-container", services.InitContainer.ID),
			Source:         v13.EventSource{},
			FirstTimestamp: v1.Time{Time: time.Now()},
			LastTimestamp:  v1.Time{Time: time.Now()},
			Type:           "Normal",
			EventTime:      v1.MicroTime{},
		}
		err = sClient.Event().StoreEventData(event)
		if err != nil {
			log.Error(err)
		}
	}
	if err != nil {
		return errors.New(MessageDeleteInitContainerFailed)
	}
	return nil
}

func (services *Services) UpdateInitContainer(clientSet kubernetes.Interface) error {
	ctx := context.Background()
	globalCtx, globalCancel := context.WithCancel(ctx)
	defer globalCancel()
	deployName := fmt.Sprintf("%s-%s", utils.GetReleaseId(services.Environment), services.Environment.Application.Plugin.Name)
	deploy, err := clientSet.AppsV1().Deployments(utils.GetNamespace(services.Environment)).Get(globalCtx, deployName, v1.GetOptions{})
	if err != nil {
		return errors.New(MessageUpdateInitContainerFailed)
	}
	if deploy.Spec.Template.Spec.InitContainers == nil {
		helperV2.SendErrorMessage(services.Environment.ID, constants.ERROR_NO_CONTAINER, errors.New(MessageErrorNoContainer))
		return errors.New(MessageErrorNoContainer)
	}
	if deploy.Spec.Template.Spec.Containers == nil {
		helperV2.SendErrorMessage(services.Environment.ID, constants.ERROR_NO_CONTAINER, errors.New(MessageErrorNoContainer))
		return errors.New(MessageErrorNoContainer)
	}
	for i, v := range deploy.Spec.Template.Spec.InitContainers {
		if v.Name == fmt.Sprintf("%s-%d", "init-container", services.InitContainer.ID) {
			v.Name = services.InitContainer.Name
			v.Image = services.InitContainer.Image
			v.Command = []string{
				"sh",
				"-c",
				services.InitContainer.Command,
			}
			v.Env = services.getEnvVariable()
			v.Resources = deploy.Spec.Template.Spec.Containers[0].Resources
			v.VolumeMounts = deploy.Spec.Template.Spec.Containers[0].VolumeMounts
			deploy.Spec.Template.Spec.InitContainers[i] = v
			break
		}
	}
	if deploy.Spec.Template.Annotations == nil {
		deploy.Spec.Template.Annotations = map[string]string{}
	}
	deploy.Spec.Template.Annotations["date"] = time.Now().String()
	//update, err := clientSet.AppsV1().Deployments(src.GetNamespace(services.Environment)).Update(globalCtx, deploy, v1.UpdateOptions{})
	js, err := json.Marshal(map[string]interface{}{
		"spec": deploy.Spec,
	})
	if err != nil {
		log.Error(err)
	}
	update, err := clientSet.AppsV1().
		Deployments(utils.GetNamespace(services.Environment)).
		Patch(globalCtx, deploy.Name, types.StrategicMergePatchType, js, v1.PatchOptions{}, "")
	if err == nil && update != nil {
		event := &v13.Event{
			TypeMeta: v1.TypeMeta{},
			ObjectMeta: v1.ObjectMeta{
				Name:              utils.GetReleaseId(services.Environment),
				Namespace:         utils.GetNamespace(services.Environment),
				CreationTimestamp: v1.Time{Time: time.Now()},
			},
			InvolvedObject: v13.ObjectReference{},
			Message:        fmt.Sprintf("%s %s-%d", "Updated", "init-container", services.InitContainer.ID),
			Source:         v13.EventSource{},
			FirstTimestamp: v1.Time{Time: time.Now()},
			LastTimestamp:  v1.Time{Time: time.Now()},
			Type:           "Normal",
			EventTime:      v1.MicroTime{},
		}
		err = sClient.Event().StoreEventData(event)
		if err != nil {
			log.Error(err)
		}
	}
	if err != nil {
		e := fmt.Errorf("initcontainers not updated:: %s", err)
		helperV2.SendErrorMessage(services.Environment.ID, constants.ERROR_PATCH_DEPLOYMENT, e)
		return errors.New(MessageUpdateInitContainerFailed)
	}
	return nil
}

func (services *Services) getInitContainerManifest(con v13.Container) v13.Container {
	container := v13.Container{
		Name:  fmt.Sprintf("%s-%d", "init-container", services.InitContainer.ID),
		Image: services.InitContainer.Image,
		Command: []string{
			"sh",
			"-c",
			services.InitContainer.Command,
		},
		Resources:    con.Resources,
		VolumeMounts: con.VolumeMounts,
		Env:          services.getEnvVariable(),
	}
	return container
}

func (services *Services) getEnvVariable() []v13.EnvVar {
	envVar := []v13.EnvVar{}

	var variables map[string]interface{}
	if services.Environment.Variables != nil {
		variables = services.Environment.Variables
		for k, v := range variables {
			if reflect.TypeOf(v).Kind() == reflect.String {
				envVar = append(envVar, v13.EnvVar{Name: k, Value: v.(string)})
			}
		}
	}
	if services.Environment.Application.Project.Variables != nil {
		for _, value := range services.Environment.Application.Project.Variables {
			envVar = append(envVar, v13.EnvVar{Name: value["key"], Value: value["value"]})
		}
	}
	if services.Environment.UserVariables != nil {
		for _, value := range services.Environment.UserVariables {
			envVar = append(envVar, v13.EnvVar{Name: value["key"], Value: value["value"]})
		}
	}
	return envVar
}

const (
	MessageCreateInitContainer        string = "Successfully created InitContainers"
	MessageUpdateInitContainer        string = "Successfully Updated InitContainers"
	MessageDeleteInitContainer        string = "SuccessFully Deleted InitContainers"
	MessageEnvironmentNotReady        string = "Environment is not Ready"
	MessageCreateInitContainerFailed  string = "initContainers not created"
	MessageErrorNoContainer           string = "no containers available in this environment"
	MessageUpdateInitContainerFailed  string = "initContainers not updated"
	MessageDeleteInitContainerFailed  string = "delete init container failed"
	MessageFetchInitContainerNotFound string = "initContainers Fetch Error"
)
