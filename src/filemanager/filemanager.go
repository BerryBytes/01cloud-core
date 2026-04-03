package filemanager

import (
	"context"
	"fmt"
	"strings"

	"01cloud-core/connection"
	"01cloud-core/model"
	"01cloud-core/utils"

	appsv1 "k8s.io/api/apps/v1"
	coreV1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/intstr"
	dynamic "k8s.io/client-go/dynamic"
	"k8s.io/client-go/tools/clientcmd"
)

func EnableDisableFileManager(data interface{}) error {
	input := utils.GetEnv(data)
	var response string
	if input.FileManagerEnabled != nil {
		response = CreateFileManager(input)
	} else {
		response = DeleteFileManager(input)
	}
	wsConn, mutex := connection.WebsocketConn(input)
	defer connection.CloseWebsocketConn(wsConn)
	releaseId := utils.GetReleaseId(input)
	connection.SendMessage(wsConn, nil, true, response, utils.GetNamespace(input), releaseId, mutex)
	return nil
}

func CreateFileManager(input *model.Environment) string {
	ctx := context.Background()
	globalCtx, globalCancel := context.WithCancel(ctx)
	defer globalCancel()
	clientSet, _, _ := utils.GetActionConfig(input)
	namespace := utils.GetNamespace(input)
	releaseName := utils.GetReleaseId(input)
	deployName := fmt.Sprintf("%s-filemanager", namespace)
	pvcList, err := clientSet.CoreV1().PersistentVolumeClaims(namespace).List(globalCtx, v1.ListOptions{})
	if err != nil {
		return err.Error()
	}
	_, err = clientSet.AppsV1().Deployments(namespace).Get(globalCtx, deployName, v1.GetOptions{})
	if err == nil {
		_, err := clientSet.AppsV1().Deployments(namespace).Update(globalCtx, getFilemanagerDeploymentManifest(deployName, namespace, releaseName, pvcList), v1.UpdateOptions{})
		if err != nil {
			return err.Error()
		}
		return ""
	}
	_, err = clientSet.AppsV1().Deployments(namespace).Create(globalCtx, getFilemanagerDeploymentManifest(deployName, namespace, releaseName, pvcList), v1.CreateOptions{})
	if err != nil {
		return err.Error()
	}
	_, err = clientSet.CoreV1().Services(namespace).Create(globalCtx, getFilemanagerServiceManifest(deployName, namespace), v1.CreateOptions{})
	if err != nil {
		return err.Error()
	}
	config, err := clientcmd.BuildConfigFromFlags("", input.Application.Cluster.ConfigPath)
	if err != nil {
		return err.Error()
	}
	dd, err := dynamic.NewForConfig(config)
	if err != nil {
		return err.Error()
	}
	httpProxyRes := schema.GroupVersionResource{Group: "projectcontour.io", Version: "v1", Resource: "httpproxies"}
	httpProxy, _ := dd.Resource(httpProxyRes).Namespace(namespace).List(globalCtx, v1.ListOptions{})
	for _, data := range httpProxy.Items {
		getHttpProxy, _ := dd.Resource(httpProxyRes).Namespace(namespace).Get(globalCtx, data.GetName(), v1.GetOptions{})
		httpProxyService := map[string]interface{}{
			"conditions": []map[string]interface{}{{
				"prefix": "/filemanager",
			}},
			"services": []map[string]interface{}{{
				"name": deployName,
				"port": 80,
			}},
		}
		proxy := getHttpProxy.UnstructuredContent()
		routes := proxy["spec"].(map[string]interface{})["routes"].([]interface{})
		routes = append(routes, httpProxyService)
		proxy["spec"].(map[string]interface{})["routes"] = routes
		unstructuredObj := unstructured.Unstructured{Object: proxy}
		_, err := dd.Resource(httpProxyRes).Namespace(namespace).Update(context.Background(), &unstructuredObj, v1.UpdateOptions{})
		if err != nil {
			return err.Error()
		}
	}
	return "filemanager enabled"
}

func UpdateFileManager(input *model.Environment) error {
	ctx := context.Background()
	globalCtx, globalCancel := context.WithCancel(ctx)
	defer globalCancel()
	clientSet, _, _ := utils.GetActionConfig(input)
	namespace := utils.GetNamespace(input)
	releaseName := utils.GetReleaseId(input)
	deployName := fmt.Sprintf("%s-filemanager", namespace)
	orginalPVCList, err := clientSet.CoreV1().PersistentVolumeClaims(namespace).List(globalCtx, v1.ListOptions{})
	if err != nil {
		return err
	}
	var pvcList = &coreV1.PersistentVolumeClaimList{}
	for _, pvc := range orginalPVCList.Items {
		if pvc.ObjectMeta.DeletionTimestamp == nil {
			pvcList.Items = append(pvcList.Items, pvc)
		}
	}
	_, err = clientSet.AppsV1().Deployments(namespace).Get(globalCtx, deployName, v1.GetOptions{})
	if err != nil {
		return err
	}
	_, err = clientSet.AppsV1().Deployments(namespace).Update(globalCtx, getFilemanagerDeploymentManifest(deployName, namespace, releaseName, pvcList), v1.UpdateOptions{})
	if err != nil {
		return err
	}
	return nil
}

func DeleteFileManager(input *model.Environment) string {
	ctx := context.Background()
	globalCtx, globalCancel := context.WithCancel(ctx)
	defer globalCancel()
	clientSet, _, _ := utils.GetActionConfig(input)
	namespace := utils.GetNamespace(input)
	deployName := fmt.Sprintf("%s-filemanager", namespace)
	_, err := clientSet.AppsV1().Deployments(namespace).Get(globalCtx, deployName, v1.GetOptions{})
	if err != nil {
		return err.Error()
	}
	err = clientSet.AppsV1().Deployments(namespace).Delete(globalCtx, deployName, v1.DeleteOptions{})
	if err != nil {
		return err.Error()
	}
	err = clientSet.CoreV1().Services(namespace).Delete(globalCtx, deployName, v1.DeleteOptions{})
	if err != nil {
		return err.Error()
	}
	config, err := clientcmd.BuildConfigFromFlags("", input.Application.Cluster.ConfigPath)
	if err != nil {
		return err.Error()
	}
	dd, err := dynamic.NewForConfig(config)
	if err != nil {
		return err.Error()
	}
	httpProxyRes := schema.GroupVersionResource{Group: "projectcontour.io", Version: "v1", Resource: "httpproxies"}
	httpProxy, _ := dd.Resource(httpProxyRes).Namespace(namespace).List(globalCtx, v1.ListOptions{})
	for _, data := range httpProxy.Items {
		getHttpProxy, _ := dd.Resource(httpProxyRes).Namespace(namespace).Get(globalCtx, data.GetName(), v1.GetOptions{})
		proxy := getHttpProxy.UnstructuredContent()
		routes := proxy["spec"].(map[string]interface{})["routes"].([]interface{})
		newRoutes := []interface{}{}
		for _, v := range routes {
			if value, ok := v.(map[string]interface{})["conditions"]; ok {
				if prefix, ok := value.([]interface{})[0].(map[string]interface{})["prefix"]; ok && prefix.(string) != fmt.Sprintf("/%s", "filemanager") {
					newRoutes = append(newRoutes, v)
				}
			} else {
				newRoutes = append(newRoutes, v)
			}
		}
		proxy["spec"].(map[string]interface{})["routes"] = newRoutes
		unstructuredObj := unstructured.Unstructured{Object: proxy}
		_, err := dd.Resource(httpProxyRes).Namespace(namespace).Update(context.Background(), &unstructuredObj, v1.UpdateOptions{})
		if err != nil {
			return err.Error()
		}
	}
	return "filemanager disabled"
}

func containRWX(pvcList *coreV1.PersistentVolumeClaimList, releaseName string) ([]coreV1.VolumeMount, []coreV1.Volume, *coreV1.Affinity) {
	var rwxVolumeMounts []coreV1.VolumeMount
	var rwxVolumes []coreV1.Volume
	var rwoVolumeMounts []coreV1.VolumeMount
	var rwoVolumes []coreV1.Volume
	var affinity *coreV1.Affinity
	for _, pvc := range pvcList.Items {
		storageName := pvc.Annotations["app.01cloud.io/storageName"]
		for _, accessmodes := range pvc.Spec.AccessModes {
			if strings.ToLower(string(accessmodes)) == "readwritemany" {
				rwxVolumes = append(rwxVolumes, coreV1.Volume{
					Name: pvc.Name,
					VolumeSource: coreV1.VolumeSource{
						PersistentVolumeClaim: &coreV1.PersistentVolumeClaimVolumeSource{
							ClaimName: pvc.Name,
						},
					},
				})
				if storageName == "" {
					storageName = pvc.Name
				}
				rwxVolumeMounts = append(rwxVolumeMounts, coreV1.VolumeMount{
					Name:      pvc.Name,
					MountPath: "/srv/" + storageName,
				})
				continue
			}
			affinity = &coreV1.Affinity{
				PodAffinity: &coreV1.PodAffinity{
					PreferredDuringSchedulingIgnoredDuringExecution: []coreV1.WeightedPodAffinityTerm{
						{
							Weight: 100,
							PodAffinityTerm: coreV1.PodAffinityTerm{
								LabelSelector: &v1.LabelSelector{
									MatchExpressions: []v1.LabelSelectorRequirement{
										{
											Key:      "app.kubernetes.io/instance",
											Operator: "In",
											Values:   []string{releaseName},
										},
									},
								},
								TopologyKey: "kubernetes.io/hostname",
							},
						},
					},
				},
			}
			rwoVolumes = append(rwoVolumes, coreV1.Volume{
				Name: pvc.Name,
				VolumeSource: coreV1.VolumeSource{
					PersistentVolumeClaim: &coreV1.PersistentVolumeClaimVolumeSource{
						ClaimName: pvc.Name,
					},
				},
			})
			if storageName == "" {
				storageName = pvc.Name
			}
			rwoVolumeMounts = append(rwoVolumeMounts, coreV1.VolumeMount{
				Name:      pvc.Name,
				MountPath: "/srv/" + storageName,
			})
			continue
		}
	}
	if len(rwxVolumes) != 0 {
		return rwxVolumeMounts, rwxVolumes, affinity
	}
	return rwoVolumeMounts, rwoVolumes, affinity
}

func getFilemanagerDeploymentManifest(name, namespace, releaseName string, pvcList *coreV1.PersistentVolumeClaimList) *appsv1.Deployment {
	volumeMounts, volumes, affinity := containRWX(pvcList, releaseName)
	return &appsv1.Deployment{
		ObjectMeta: v1.ObjectMeta{
			Labels: map[string]string{
				"app.kubernetes.io/provider": "zerone",
				"app.01cloud.io/filemanager": "zerone-filemanager",
			},
			Name:      name,
			Namespace: namespace,
		},
		Spec: appsv1.DeploymentSpec{
			Selector: &v1.LabelSelector{
				MatchLabels: map[string]string{
					"app": "filemanager",
				},
			},
			Template: coreV1.PodTemplateSpec{
				ObjectMeta: v1.ObjectMeta{
					Labels: map[string]string{
						"app": "filemanager",
					},
				},
				Spec: coreV1.PodSpec{
					Affinity: affinity,
					Containers: []coreV1.Container{
						{
							Image: "zeronecloud/filebrowser:v2.15.0",
							Name:  name,
							Env: []coreV1.EnvVar{
								{
									Name:  "FB_BASEURL",
									Value: "/filemanager",
								},
							},
							Ports: []coreV1.ContainerPort{
								{
									ContainerPort: 80,
								},
							},
							Resources: coreV1.ResourceRequirements{
								Limits: coreV1.ResourceList{
									coreV1.ResourceCPU:    resource.MustParse(fmt.Sprintf("%d%s", 100, "m")),
									coreV1.ResourceMemory: resource.MustParse(fmt.Sprintf("%d%s", 128, "Mi")),
								},
								Requests: coreV1.ResourceList{
									coreV1.ResourceCPU:    resource.MustParse(fmt.Sprintf("%d%s", 10, "m")),
									coreV1.ResourceMemory: resource.MustParse(fmt.Sprintf("%d%s", 12, "Mi")),
								},
							},
							VolumeMounts: volumeMounts,
						},
					},
					Volumes: volumes,
				},
			},
		},
	}
}

func getFilemanagerServiceManifest(name, namespace string) *coreV1.Service {
	return &coreV1.Service{
		ObjectMeta: v1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		},
		Spec: coreV1.ServiceSpec{
			Ports: []coreV1.ServicePort{
				{
					Name:       "http",
					Port:       80,
					TargetPort: intstr.FromInt(80),
				},
			},
			Selector: map[string]string{
				"app": "filemanager",
			},
		},
	}
}
