package src

import (
	"01cloud-core/connection"
	websocket2 "01cloud-core/src/websocket"
	"01cloud-core/utils"
	"encoding/json"
	"errors"
	"strings"

	"context"
	"fmt"
	"time"

	log "github.com/sirupsen/logrus"

	"01cloud-core/model"

	store_model "github.com/berrybytes/01cloud-store/model"
	"github.com/gosimple/slug"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamic "k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

var statusMap map[uint]string = map[uint]string{}

func UpdateEnvironmentState(data interface{}) error {
	input := utils.GetEnv(data)
	if _, ok := statusMap[input.ID]; ok {
		if input.Action != "" {
			statusMap[input.ID] = input.Action
		}
		log.Info("Env status exists :: ", input.ID)
		return nil
	}
	statusMap[input.ID] = input.Action
	defer delete(statusMap, input.ID)
	ctx, globalCancel := context.WithCancel(context.Background())
	defer globalCancel()
	config, clientset, err := utils.InitCluster(&input.Application.Cluster)
	if err != nil {
		log.Error(err)
		return errors.New("unable to connect to cluster, config file not found")
	}
	namespace := utils.GetNamespace(input)
	if input.ServiceType == 4 {
		if ns, ok := input.Operators["namespace"]; ok {
			namespace = ns.(string)
		}
	}
	_, err = clientset.CoreV1().Namespaces().Get(ctx, namespace, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("namespace error :: %v", err)
	}
	wsConn, mutex := connection.WebsocketConn(input)
	defer connection.CloseWebsocketConn(wsConn)
	if !input.Active {
		websocket2.EmitMessage(Stopped, namespace, "env", wsConn, mutex)
		saving := &store_model.EnvironmentState{
			Namespace: namespace,
			PodName:   "env",
			Label:     "env",
			Status:    Stopped,
			LabelKey:  "env",
		}
		_ = sClient.PodState().StorePodState(0, saving)
		return fmt.Errorf("stopped")
	}
	ticker := time.NewTicker(time.Second * 5)
	exit := time.NewTicker(time.Minute * 8)
	defer ticker.Stop()
	defer exit.Stop()
	exitCount := 0
	stoppedCount := 0
	log.Info("Fetching status :: ", namespace)
	stableStatus := map[string]bool{Running: true, Succeeded: true, Failed: false, Stopped: false}
	CheckClusterDNSRecord(&input.Application.Cluster, clientset)
	for {
		select {
		case <-exit.C:
			return nil
		case <-ticker.C:
			st := sClient.PodState().DeletePodState(namespace)
			res, err := clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
			if err != nil {
				log.Error(err)
				return fmt.Errorf("pod list error :: %v", err)
			}
			lastStatus := statusMap[input.ID]
			if lastStatus == "" {
				lastStatus = getStatusFromStore(st, "env")
			}
			if lastStatus == "" {
				lastStatus = Pending
			}
			log.Debug("Last Status :: ", lastStatus, st)
			if len(res.Items) != 0 {
				envStatus := map[string]string{}
				isPending := false
				for _, pod := range res.Items {
					if val, ok := pod.Annotations["io.kubernetes.job/type"]; ok && (val == "01cloud-jobs" || val == "01cloud-schedule" || val == "01cloud-backup") {
						continue
					}
					isAddon := false
					if val, ok := pod.Annotations["io.kubernetes.type"]; ok && val == "01cloud-addons" {
						isAddon = true
					}
					var label string
					var originalLabel string
					if lab, ok := pod.Labels["app"]; ok {
						originalLabel = lab
					} else if lab1, ok := pod.Labels["app.kubernetes.io/name"]; ok {
						originalLabel = lab1
					} else {
						originalLabel = pod.Name
					}
					if isAddon {
						label = originalLabel
					} else {
						label = "env"
					}
					// if d, ok := envStatus[label]; ok && (d == Failed || d == Pending) {
					// 	continue
					// }
					phase := string(pod.Status.Phase)
					if input.ServiceType == 4 {
						websocket2.EmitMessage(phase, namespace, "env", wsConn, mutex)
						envStatus["env"] = phase
						lastStatus = phase
						continue
					}
					if phase != Running {
						if label == "env" {
							isPending = true
						} else {
							envStatus[label] = Pending
						}
						continue
					} else {
						for _, s := range pod.Status.ContainerStatuses {
							if !s.Ready {
								if label == "env" {
									isPending = true
								} else {
									envStatus[label] = Pending
								}
								break
							}
						}
					}
					if label == "env" && lastStatus == "Stopping" && phase == Running {
						input.Active = false
						isPending = true
						continue
					}
					envStatus[label] = phase
				}
				envSt := lastStatus
				if !isPending {
					envSt = Running
				}
				envStatus["env"] = envSt
				saving := &store_model.EnvironmentState{
					Namespace: namespace,
					PodName:   input.Name,
					Label:     input.Name,
					Status:    envSt,
					LabelKey:  "env",
				}
				err = sClient.PodState().StorePodState(0, saving)
				if err != nil {
					log.Error(err)
				}

				if envStatus["env"] == Running {
					dynamicClient, err := dynamic.NewForConfig(config)
					if err == nil {
						runtimeClassGVR := schema.GroupVersionResource{
							Group:    "cert-manager.io",
							Version:  "v1",
							Resource: "certificates",
						}
						resource := dynamicClient.Resource(runtimeClassGVR)
						err = sClient.Certificate().DeleteCertificateDetail(namespace)
						if err != nil {
							log.Error(err)
						}
						certificate, err := resource.Namespace("custom-domain-ingressroutes").
							Get(ctx, fmt.Sprintf("%s-%s", namespace, "certificate"), metav1.GetOptions{})
						if err == nil && certificate != nil {
							certificateData := certificate.Object
							certificateData["namespace"] = namespace
							delete(certificateData, "apiVersion")
							err = sClient.Certificate().StoreCertificateDetail(certificateData)
							if err != nil {
								log.Error(err)
							}
						}
					}
				}
				// input.Action = envStatus["env"]
				stableStatusCount := 0
				stoppedCount = 0
				log.Debug("Final Status :: ", envStatus["env"])
				for key, element := range envStatus {
					websocket2.EmitMessage(element, namespace, key, wsConn, mutex)
					if _, ok := stableStatus[element]; ok {
						stableStatusCount++
					}
				}
				if stableStatusCount == len(envStatus) {
					exitCount++
				} else {
					exitCount = 0
				}
				if exitCount >= 3 {
					return nil
				}
			} else {
				stoppedCount++
				final := lastStatus
				updated, _ := time.Parse(time.RFC3339, input.UpdatedAt)
				if updated.Add(time.Minute * 15).Before(time.Now()) {
					final = Failed
				}
				if !input.Active {
					final = Stopped
				}
				log.Debug("Stopped  Status :: ", final)
				websocket2.EmitMessage(final, namespace, "env", wsConn, mutex)
				if final != Pending {
					saving := &store_model.EnvironmentState{
						Namespace: namespace,
						PodName:   "env",
						Label:     "env",
						Status:    final,
						LabelKey:  "env",
					}
					err = sClient.PodState().StorePodState(0, saving)
					if err != nil {
						log.Error(err)
					}
				}
				if !input.Active && stoppedCount > 3 {
					return nil
				}
			}
		}
	}
}

func getStatusFromStore(st []map[string]interface{}, label string) string {
	for _, e := range st {
		if l, ok := e["label_key"]; ok && l.(string) == label {
			return e["status"].(string)
		}
	}
	return ""
}

func ActiveDeactiveEnvironment(data interface{}) error {
	input := utils.GetEnv(data)
	ctx := context.Background()
	_, clientset, err := utils.InitCluster(&input.Application.Cluster)
	if err != nil {
		log.Error(err)
		return errors.New("unable to connect to cluster, config file not found")
	}
	res, err := clientset.AppsV1().Deployments(utils.GetNamespace(input)).List(ctx, metav1.ListOptions{})
	if err != nil {
		log.Error(err)
		return fmt.Errorf("%v", err)
	}
	var replicaCount int32
	replicaCount = int32(0)
	if input.Active {
		replicaCount = int32(input.Replicas)
	}
	for _, deployment := range res.Items {
		if strings.Contains(deployment.Name, "filemanager") && replicaCount > 0 {
			replicaCount = 1
		}
		deployment.Spec.Replicas = &replicaCount
		_, err := clientset.AppsV1().Deployments(utils.GetNamespace(input)).Update(ctx, &deployment, metav1.UpdateOptions{})
		if err != nil {
			log.Errorf("Error occurs on update deployment :: %v", err)
		}
	}

	statefulSets, err := clientset.AppsV1().StatefulSets(utils.GetNamespace(input)).List(ctx, metav1.ListOptions{})
	if err == nil && len(statefulSets.Items) > 0 {
		for _, stateful := range statefulSets.Items {
			var rc int32
			rc = int32(0)
			if input.Active {
				rc = int32(1)
			}
			stateful.Spec.Replicas = &rc
			_, err := clientset.AppsV1().StatefulSets(utils.GetNamespace(input)).Update(ctx, &stateful, metav1.UpdateOptions{})
			if err != nil {
				log.Errorf("update statefulset err :: %v", err)
			}
		}
	}

	for _, cronJob := range input.CronJob {
		cronJobName := slug.Make(cronJob.Name)
		cron, err := clientset.BatchV1beta1().CronJobs(utils.GetNamespace(input)).Get(ctx, cronJobName, metav1.GetOptions{})
		if err == nil {
			suspend := true
			cron.Spec.Suspend = &suspend
			if input.Active {
				cron.Spec.Suspend = cronJob.Suspend
			}
			_, err := clientset.BatchV1beta1().CronJobs(utils.GetNamespace(input)).Update(ctx, cron, metav1.UpdateOptions{})
			log.Error(err)
		}
	}
	wsConn, mutex := connection.WebsocketConn(input)
	defer connection.CloseWebsocketConn(wsConn)
	releaseId := utils.GetReleaseId(input)
	returnText := "Environment stopped"
	if input.Active {
		returnText = "Environment started"
	}
	SendMessage(wsConn, nil, true, returnText, utils.GetNamespace(input), releaseId, mutex)
	inputData, _ := json.Marshal(input)
	go func() {
		err = UpdateEnvironmentState(inputData)
		if err != nil {
			log.Error(err)
		}
	}()
	return nil
}

const (
	Pending   = "Pending"
	Failed    = "Failed"
	Running   = "Running"
	Succeeded = "Succeeded"
	Stopped   = "Stopped"
)

func DeleteCertificate(config *rest.Config, input *model.Environment) error {
	dd, err := dynamic.NewForConfig(config)
	if err != nil {
		return err
	}
	namespace := utils.GetNamespace(input)
	deploymentRes := utils.GetGroupVersionResource("certificates")
	certificate, _ := dd.Resource(deploymentRes).Namespace("custom-domain-ingressroutes").
		Get(context.Background(), fmt.Sprintf("%s-%s", namespace, "certificate"), metav1.GetOptions{})
	if certificate != nil {
		err = dd.Resource(deploymentRes).Namespace("custom-domain-ingressroutes").Delete(context.Background(), fmt.Sprintf("%s-certificate", namespace), metav1.DeleteOptions{})
		if err != nil {
			return err
		}
		err = dd.Resource(deploymentRes).Namespace("custom-domain-ingressroutes").Delete(context.Background(), fmt.Sprintf("%s-certificate-sec", namespace), metav1.DeleteOptions{})
		if err != nil {
			log.Error(err)
		}
	}
	return nil
}

func CheckClusterDNSRecord(input *model.Cluster, clientSet *kubernetes.Clientset) {
	namespace := GetClusterNamespace(*input)
	ns, err := clientSet.CoreV1().Namespaces().Get(context.Background(), namespace, metav1.GetOptions{})
	if err != nil {
		log.Info("namespace not found creating :: ", namespace)
		ns, err = clientSet.CoreV1().Namespaces().Create(context.Background(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{
			Name: namespace}}, metav1.CreateOptions{})
		if err != nil {
			log.Error("couldn't create ns :: ", err)
			return
		}
	}
	if _, ok := ns.Annotations["app.01cloud.io/dns_provider"]; ok {
		if base, OK := ns.Annotations["app.01cloud.io/dns_base"]; OK {
			if base == input.DNS.BaseDomain {
				return
			}
		}
	}
	lbService, err := clientSet.CoreV1().Services("zerone-projectcontour").List(context.Background(), metav1.ListOptions{})
	if err != nil {
		log.Error("lb not found :: ", err)
		return
	}
	dnsType := "CNAME"
	target := ""
	for _, service := range lbService.Items {
		if len(service.Status.LoadBalancer.Ingress) == 0 {
			continue
		}
		for _, ing := range service.Status.LoadBalancer.Ingress {
			target = ing.Hostname
			if ing.IP != "" {
				dnsType = "A"
				target = ing.IP
			}
		}
	}
	ns.Annotations = map[string]string{
		"app.01cloud.io/dns_base":     input.DNS.BaseDomain,
		"app.01cloud.io/dns_target":   target,
		"app.01cloud.io/dns_provider": input.DNS.Provider,
		"app.01cloud.io/dns_type":     dnsType,
	}
	_, err = clientSet.CoreV1().Namespaces().Update(context.Background(), ns, metav1.UpdateOptions{})
	if err != nil {
		log.Error("update ns error :: ", err)
		return
	}
	log.Debugf("added annotations in %s :: %v", namespace, ns.Annotations)
}
