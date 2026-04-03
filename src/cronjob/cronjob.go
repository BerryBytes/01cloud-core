package cronjob

import (
	"context"
	"errors"
	"fmt"
	"reflect"

	"01cloud-core/model"
	"01cloud-core/utils"

	"cloud.google.com/go/firestore"

	"01cloud-core/utils/constants"
	helperV2 "01cloud-core/utils/helper"

	store "github.com/berrybytes/01cloud-store"
	smodel "github.com/berrybytes/01cloud-store/model"
	"github.com/gosimple/slug"
	log "github.com/sirupsen/logrus"
	batchv1 "k8s.io/api/batch/v1"
	v13 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

var sClient = store.NewStore()

type Interface interface {
	GetConfig() kubernetes.Interface
	CreateCronJob(clientSet kubernetes.Interface, fsClient *firestore.Client, input *model.CronEnvironment) string
	DeleteCronJob(input *model.CronEnvironment) string
	UpdateCronJob(input *model.CronEnvironment)
	CreateJob(clientSet kubernetes.Interface, fsClient *firestore.Client, input *model.CronEnvironment) string
	FetchCronJob(clientSet kubernetes.Interface) string
}

type Services struct {
	environment *model.Environment
	cronJob     *model.CronJob
}

func New(input *model.CronEnvironment) *Services {
	return &Services{
		environment: &input.Env,
		cronJob:     &input.CronJob,
	}
}

func (services *Services) GetConfig() (kubernetes.Interface, error) {
	clientSet, _, err := utils.GetActionConfig(services.environment)
	if err != nil {
		return nil, err
	}
	return clientSet, nil
}

func (services *Services) CreateCronJob(clientSet kubernetes.Interface) error {
	ctx := context.Background()
	globalCtx, globalCancel := context.WithCancel(ctx)
	defer globalCancel()
	services.cronJob.Name = slug.Make(services.cronJob.Name)
	//
	//pod, err := clientSet.CoreV1().Pods(src.GetNamespace(services.environment)).List(ctx,v1.ListOptions{})
	//if err != nil {
	//	fmt.Printf("%v",err)
	//	return string(MessageErrorOnGettingPod)
	//}
	//for _, k := range pod.Items {
	//	if k.Status.Phase != "Succeeded" {
	//		for _, k1 := range k.Status.ContainerStatuses {
	//			if k1.Ready == false {
	//				fs.StoreCronJob(model.CronJobPublish{
	//					ID:        int(services.cronJob.ID),
	//					Success:   false,
	//					Message:   string(MessageEnvironmentNotReady),
	//					Namespace: src.GetNamespace(services.environment),
	//					Data:      nil,
	//				})
	//				return string(MessageEnvironmentNotReady)
	//			}
	//		}
	//	}
	//}

	data, err := clientSet.BatchV1().CronJobs(utils.GetNamespace(services.environment)).Create(globalCtx, services.getCronJobManifest(), v1.CreateOptions{})
	if err != nil {
		err = sClient.CronJob().StoreCronJob(smodel.CronJobPublish{
			ID:        int(services.cronJob.ID),
			Success:   false,
			Message:   err.Error(),
			Namespace: utils.GetNamespace(services.environment),
			Data:      data,
		})
		if err != nil {
			log.Error(err)
		}
		helperV2.SendErrorMessage(services.environment.ID, constants.ERROR_CREATE_CRONJOB, err)
		return errors.New(MessageCreateCronJobFailed)
	}

	err = sClient.CronJob().StoreCronJob(smodel.CronJobPublish{
		ID:        int(services.cronJob.ID),
		Success:   true,
		Message:   string(MessageCreateCronJob),
		Namespace: utils.GetNamespace(services.environment),
		Data:      data,
	})
	if err != nil {
		log.Error(err)
	}
	return nil
}

func (services *Services) DeleteCronJob(clientSet kubernetes.Interface) error {
	ctx := context.Background()
	namespace := utils.GetNamespace(services.environment)
	err := clientSet.BatchV1beta1().CronJobs(namespace).Delete(ctx, slug.Make(services.cronJob.Name), v1.DeleteOptions{})
	if err != nil {
		log.Error(err)
	}
	err = sClient.CronJob().DeleteCronJob(utils.GetNamespace(services.environment), services.cronJob.ID)
	if err != nil {
		log.Error(err)
	}
	err = sClient.CronJob().DeleteCronJobLogs(utils.GetNamespace(services.environment), slug.Make(services.cronJob.Name))
	if err != nil {
		log.Error(err)
	}
	err = clientSet.CoreV1().Pods(namespace).DeleteCollection(ctx, v1.DeleteOptions{}, v1.ListOptions{
		LabelSelector: "io.kubernetes.job/name=" + services.cronJob.Labels["io.kubernetes.job/name"],
	})
	if err != nil {
		log.Warn(err)
	}
	return nil
}

func (services *Services) UpdateCronJob(clientSet kubernetes.Interface) error {
	ctx := context.Background()
	namespace := utils.GetNamespace(services.environment)
	data, err := clientSet.BatchV1().CronJobs(namespace).Update(ctx, services.getCronJobManifest(), v1.UpdateOptions{})
	if err != nil {
		err = sClient.CronJob().StoreCronJob(smodel.CronJobPublish{
			ID:        int(services.cronJob.ID),
			Success:   false,
			Message:   err.Error(),
			Namespace: utils.GetNamespace(services.environment),
			Data:      data,
		})
		if err != nil {
			log.Error(err)
		}
		log.Debug(fmt.Sprintf("%v", err))
		return nil
	}

	err = sClient.CronJob().StoreCronJob(smodel.CronJobPublish{
		ID:        int(services.cronJob.ID),
		Success:   true,
		Message:   string(MessageUpdateCronJob),
		Namespace: utils.GetNamespace(services.environment),
		Data:      data,
	})
	if err != nil {
		log.Error(err)
	}
	return nil
}

func (services *Services) getCronJobManifest() *batchv1.CronJob {

	services.cronJob.Name = slug.Make(services.cronJob.Name)
	namespace := utils.GetNamespace(services.environment)
	container := []v13.Container{
		{
			Name:  services.cronJob.Name,
			Image: services.cronJob.Image,
			Command: []string{
				"sh",
				"-c",
				services.cronJob.Command,
			},
			Resources: v13.ResourceRequirements{
				Limits: v13.ResourceList{
					v13.ResourceCPU:    resource.MustParse(fmt.Sprintf("%d%s", services.environment.Resource.Cores, "m")),
					v13.ResourceMemory: resource.MustParse(fmt.Sprintf("%d%s", services.environment.Resource.Memory, "Mi")),
				},
				Requests: v13.ResourceList{
					v13.ResourceCPU:    resource.MustParse(fmt.Sprintf("%d%s", services.environment.Resource.Cores/5, "m")),
					v13.ResourceMemory: resource.MustParse(fmt.Sprintf("%d%s", services.environment.Resource.Memory/5, "Mi")),
				},
			},
			Env: services.getEnvVariable(),
		},
	}

	concurrentPolicy := batchv1.ForbidConcurrent
	if services.cronJob.ConcurrentPolicy != nil && *services.cronJob.ConcurrentPolicy == string(batchv1.AllowConcurrent) {
		concurrentPolicy = batchv1.AllowConcurrent
	} else if services.cronJob.ConcurrentPolicy != nil && *services.cronJob.ConcurrentPolicy == string(batchv1.ReplaceConcurrent) {
		concurrentPolicy = batchv1.ReplaceConcurrent
	}

	restartPolicy := v13.RestartPolicyNever
	if services.cronJob.RestartPolicy != nil && *services.cronJob.RestartPolicy == string(v13.RestartPolicyAlways) {
		restartPolicy = v13.RestartPolicyAlways
	} else if services.cronJob.RestartPolicy != nil && *services.cronJob.RestartPolicy == string(v13.RestartPolicyOnFailure) {
		restartPolicy = v13.RestartPolicyOnFailure
	}
	cronSpec := &batchv1.CronJob{
		TypeMeta: v1.TypeMeta{
			Kind:       "CronJob",
			APIVersion: "batch/v1",
		},
		ObjectMeta: v1.ObjectMeta{
			Name:      services.cronJob.Name,
			Namespace: namespace,
			Labels:    services.cronJob.Labels,
			Annotations: map[string]string{
				"io.kubernetes.job/type": "01cloud-jobs",
			},
		},
		Spec: batchv1.CronJobSpec{
			Schedule:                   services.cronJob.Schedule,
			StartingDeadlineSeconds:    services.cronJob.StartingDeadlineSeconds,
			ConcurrencyPolicy:          concurrentPolicy,
			FailedJobsHistoryLimit:     services.cronJob.FailedJobsHistoryLimit,
			SuccessfulJobsHistoryLimit: services.cronJob.SuccessfulJobsHistoryLimit,
			Suspend:                    services.cronJob.Suspend,
			JobTemplate: batchv1.JobTemplateSpec{
				ObjectMeta: v1.ObjectMeta{
					Name:      services.cronJob.Name,
					Namespace: namespace,
					Labels:    services.cronJob.Labels,
					Annotations: map[string]string{
						"io.kubernetes.job/type": "01cloud-jobs",
					},
				},
				Spec: batchv1.JobSpec{
					Template: v13.PodTemplateSpec{
						ObjectMeta: v1.ObjectMeta{
							Name:      services.cronJob.Name,
							Namespace: namespace,
							Labels:    services.cronJob.Labels,
							Annotations: map[string]string{
								"io.kubernetes.job/type": "01cloud-jobs",
							},
						},
						Spec: v13.PodSpec{
							Containers:    container,
							RestartPolicy: restartPolicy,
						},
					},
				},
			},
		},
	}

	return cronSpec
}

func (services *Services) getEnvVariable() []v13.EnvVar {
	envVar := []v13.EnvVar{}

	if services.environment.Variables != nil {
		for k, v := range services.environment.Variables {
			if reflect.TypeOf(v).Kind() == reflect.String {
				envVar = append(envVar, v13.EnvVar{Name: k, Value: v.(string)})
			}
		}
	}
	if services.environment.Application.Project.Variables != nil {
		for _, value := range services.environment.Application.Project.Variables {
			envVar = append(envVar, v13.EnvVar{Name: value["key"], Value: value["value"]})
		}
	}
	if services.environment.UserVariables != nil {
		for _, value := range services.environment.UserVariables {
			envVar = append(envVar, v13.EnvVar{Name: value["key"], Value: value["value"]})
		}
	}
	return envVar
}

func (services *Services) CreateJob(clientSet kubernetes.Interface) error {
	ctx := context.Background()
	globalCtx, globalCancel := context.WithCancel(ctx)
	defer globalCancel()
	services.cronJob.Name = slug.Make(services.cronJob.Name)

	//pod, err := clientSet.CoreV1().Pods(src.GetNamespace(services.environment)).List(ctx,v1.ListOptions{})
	//if err != nil {
	//	fmt.Printf("%v",err)
	//	return string(MessageErrorOnGettingPod)
	//}
	//for _, k := range pod.Items {
	//	if k.Status.Phase != "Succeeded" {
	//		for _, k1 := range k.Status.ContainerStatuses {
	//			if k1.Ready == false {
	//				fs.StoreCronJob(model.CronJobPublish{
	//					ID:        int(services.cronJob.ID),
	//					Success:   false,
	//					Message:   string(MessageEnvironmentNotReady),
	//					Namespace: src.GetNamespace(services.environment),
	//					Data:      nil,
	//				})
	//				return string(MessageEnvironmentNotReady)
	//			}
	//		}
	//	}
	//}

	data, err := clientSet.BatchV1().Jobs(utils.GetNamespace(services.environment)).Create(globalCtx, services.getJobManifest(), v1.CreateOptions{})
	if err != nil {
		_ = clientSet.BatchV1().Jobs(utils.GetNamespace(services.environment)).Delete(globalCtx, slug.Make(services.cronJob.Name), v1.DeleteOptions{})
		err = sClient.CronJob().StoreJob(smodel.JobPublish{
			ID:        int(services.cronJob.ID),
			Success:   false,
			Message:   err.Error(),
			Namespace: utils.GetNamespace(services.environment),
			Data:      data,
		})
		if err != nil {
			log.Error(err)
		}
		return errors.New(MessageCreateJobFailed)
	}

	err = sClient.CronJob().StoreJob(smodel.JobPublish{
		ID:        int(services.cronJob.ID),
		Success:   true,
		Message:   string(MessageCreateJob),
		Namespace: utils.GetNamespace(services.environment),
		Data:      data,
	})
	if err != nil {
		log.Error(err)
	}

	_ = clientSet.BatchV1().Jobs(utils.GetNamespace(services.environment)).Delete(globalCtx, slug.Make(services.cronJob.Name), v1.DeleteOptions{})
	return nil
}

func (services *Services) getJobManifest() *batchv1.Job {

	services.cronJob.Name = slug.Make(services.cronJob.Name)
	namespace := utils.GetNamespace(services.environment)
	container := []v13.Container{
		{
			Name:  services.cronJob.Name,
			Image: services.cronJob.Image,
			Command: []string{
				"sh",
				"-c",
				services.cronJob.Command,
			},
			Resources: v13.ResourceRequirements{
				Limits: v13.ResourceList{
					v13.ResourceCPU:    resource.MustParse(fmt.Sprintf("%d%s", services.environment.Resource.Cores, "m")),
					v13.ResourceMemory: resource.MustParse(fmt.Sprintf("%d%s", services.environment.Resource.Memory, "Mi")),
				},
				Requests: v13.ResourceList{
					v13.ResourceCPU:    resource.MustParse(fmt.Sprintf("%d%s", services.environment.Resource.Cores/5, "m")),
					v13.ResourceMemory: resource.MustParse(fmt.Sprintf("%d%s", services.environment.Resource.Memory/5, "Mi")),
				},
			},
			Env: services.getEnvVariable(),
		},
	}

	restartPolicy := v13.RestartPolicyNever
	if services.cronJob.RestartPolicy != nil && *services.cronJob.RestartPolicy == string(v13.RestartPolicyAlways) {
		restartPolicy = v13.RestartPolicyAlways
	} else if services.cronJob.RestartPolicy != nil && *services.cronJob.RestartPolicy == string(v13.RestartPolicyOnFailure) {
		restartPolicy = v13.RestartPolicyOnFailure
	}
	jobSpec := &batchv1.Job{
		TypeMeta: v1.TypeMeta{
			Kind:       "Job",
			APIVersion: "batch/v1beta1",
		},
		ObjectMeta: v1.ObjectMeta{
			Name:      services.cronJob.Name,
			Namespace: namespace,
			Labels:    services.cronJob.Labels,
			Annotations: map[string]string{
				"io.kubernetes.job/type": "01cloud-jobs",
			},
		},
		Spec: batchv1.JobSpec{
			Template: v13.PodTemplateSpec{
				ObjectMeta: v1.ObjectMeta{
					Name:      services.cronJob.Name,
					Namespace: namespace,
					Labels:    services.cronJob.Labels,
					Annotations: map[string]string{
						"io.kubernetes.job/type": "01cloud-jobs",
					},
				},
				Spec: v13.PodSpec{
					Containers:    container,
					RestartPolicy: restartPolicy,
				},
			},
		},
	}

	return jobSpec
}

const (
	MessageCreateCronJob        string = "successfully created CronJOb"
	MessageUpdateCronJob        string = "successfully Updated CronJOb"
	MessageDeleteCronJob        string = "successFully Deleted CronJOb"
	MessageCreateJob            string = "successfully created JOb"
	MessageEnvironmentNotReady  string = "environment is not Ready"
	MessageStatusUpdateCronJob  string = "cron Job Status Updated"
	MessageCreateCronJobFailed  string = "cronJob Not Created"
	MessageCreateJobFailed      string = "job Not Created"
	MessageErrorOnGettingPod    string = "error on Getting Pod"
	MessageUpdateCronJobFailed  string = "cronJob not updated"
	MessageFetchCronJobNotFound string = "cronJob Fetch Error"
)
