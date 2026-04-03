package apprepository

import (
	"01cloud-core/connection"
	"01cloud-core/model"
	ns "01cloud-core/src"
	"01cloud-core/src/agent"
	"01cloud-core/src/helper"
	websocket2 "01cloud-core/src/websocket"
	"01cloud-core/utils"
	"01cloud-core/utils/constants"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	helperV2 "01cloud-core/utils/helper"

	store "github.com/berrybytes/01cloud-store"
	store_model "github.com/berrybytes/01cloud-store/model"
	"github.com/gosimple/slug"
	"github.com/sirupsen/logrus"
	"helm.sh/helm/v3/pkg/action"
	helm3chart "helm.sh/helm/v3/pkg/chart"
	helm3loader "helm.sh/helm/v3/pkg/chart/loader"
	"helm.sh/helm/v3/pkg/release"
	apiv1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

var sClient = store.NewStore()

const (
	Pending               = "Pending"
	Failed                = "Failed"
	Running               = "Running"
	Succeeded             = "Succeeded"
	Stopped               = "Stopped"
	defaultTimeoutSeconds = 30
)

type AppRepositoryInterface interface {
	CreateRelease(input *model.HelmEnvironment) error
	DeleteRelease(input *model.HelmEnvironment) error
	UpdateRelease(input *model.HelmEnvironment) error
	RollbackRelease(input *model.HelmEnvironment) error
	FetchHelmLogs(input *model.HelmEnvironment) error
	FetchLbDetail(input *model.HelmEnvironment) error
	ScheduleHelmEnvironment(input *model.HelmEnvironment) error
}
type httpClient interface {
	Do(req *http.Request) (*http.Response, error)
}
type AppRepoService struct {
	input     *model.HelmEnvironment
	netClient httpClient
}

func initNetClient(additionalCA string, skipTLS bool) (*http.Client, error) {
	caCertPool, _ := x509.SystemCertPool()
	if caCertPool == nil {
		caCertPool = x509.NewCertPool()
	}

	if _, err := os.Stat(additionalCA); !os.IsNotExist(err) {
		certs, err := os.ReadFile(additionalCA)
		if err != nil {
			return nil, fmt.Errorf("failed to append %s to RootCAs: %v", additionalCA, err)
		}

		if ok := caCertPool.AppendCertsFromPEM(certs); !ok {
			return nil, fmt.Errorf("failed to append %s to RootCAs", additionalCA)
		}
	}

	return &http.Client{
		Timeout: time.Second * defaultTimeoutSeconds,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: skipTLS,
				RootCAs:            caCertPool,
			},
			Proxy: http.ProxyFromEnvironment,
		},
	}, nil
}

func New(input *model.HelmEnvironment) (*AppRepoService, error) {
	netClient, err := initNetClient("", true)
	if err != nil {
		return nil, err
	}
	return &AppRepoService{
		input:     input,
		netClient: netClient,
	}, nil
}
func GetActionConfig(input *model.HelmEnvironment) (*kubernetes.Clientset, *action.Configuration, error) {
	_, client, err := utils.InitCluster(&input.Application.Cluster)
	if err != nil {
		return nil, nil, err
	}
	ac, er := agent.NewActionConfigInit(input.Application.Cluster.ConfigPath, utils.GetHelmNamespace(input))
	return client, ac, er
}

func (a *AppRepoService) CreateRelease() error {
	input := a.input
	ctx := context.Background()
	globalCtx, globalCancel := context.WithCancel(ctx)
	defer globalCancel()
	clientSet, actionConfig, err := GetActionConfig(input)
	wsConn, mutex := connection.HelmWebsocketConn(input)
	defer connection.CloseWebsocketConn(wsConn)
	releaseId := utils.GetHelmReleaseId(input)
	logrus.Error(err)
	if err == nil {
		namespace := utils.GetHelmNamespace(input)
		err = createNamespace(globalCtx, clientSet, input)
		if err != nil {
			e := fmt.Errorf("unable to create namespace :: %s", err)
			ns.SendMessage(wsConn, err, false, e.Error(), utils.GetHelmNamespace(input), releaseId, mutex)
			helperV2.SendErrorMessage(input.ID, constants.ERROR_CREATE_NAMESPACE, e)
			return e
		}
		logrus.Debug("ns created :: ", namespace)
		chartUrl := chartTarballURL(input.Application.Chart.Repo, input.ChartVersion)
		helm3Chart, err := a.fetchChart(chartUrl)
		if err != nil {
			e := fmt.Errorf("unable to load helm chart :: %s", err)
			ns.SendMessage(wsConn, err, false, e.Error(), utils.GetHelmNamespace(input), releaseId, mutex)
			helperV2.SendErrorMessage(input.ID, constants.ERROR_LOAD_HELM_CHART, e)
			return e
		}

		go ns.FetchHelmEvents(globalCtx, clientSet, wsConn, mutex, input)
		oldRelease, err := agent.GetRelease(actionConfig, utils.GetHelmReleaseId(input))
		var res *release.Release
		if err == nil && oldRelease != nil {
			ns.SendMessage(wsConn, nil, true, "Upgrading environment please be patient...", utils.GetHelmNamespace(input), releaseId, mutex)
			res, err = agent.UpgradeRelease(actionConfig, utils.GetHelmReleaseId(input), input.Values, helm3Chart)
		} else {
			ns.SendMessage(wsConn, nil, true, "Creating environment please be patient...", utils.GetHelmNamespace(input), releaseId, mutex)
			res, err = agent.CreateRelease(actionConfig, utils.GetHelmReleaseId(input), namespace, input.Values, helm3Chart)
		}
		if err == nil {
			helmRes := helper.ConvertHelmRelease(res)
			err = sClient.ReleaseInfo().StoreRelease(utils.GetHelmReleaseId(input), &helmRes, input.Values, "")
			if err != nil {
				logrus.Debug(err)
			}
			time.Sleep(1 * time.Second)
			return nil
		} else {
			helperV2.SendErrorMessage(input.ID, constants.ERROR_GET_RELEASE, err)
			return fmt.Errorf("error %v", err)
		}
	} else {
		e := fmt.Errorf("could not connect to the cluster : %s", err)
		ns.SendMessage(wsConn, err, false, e.Error(), utils.GetHelmNamespace(input), releaseId, mutex)
		helperV2.SendErrorMessage(input.ID, constants.ERROR_CONNECT_CLUSTER, e)
		return e
	}
}

func (a *AppRepoService) UpgradeRelease() error {
	input := a.input
	ctx := context.Background()
	globalCtx, globalCancel := context.WithCancel(ctx)
	defer globalCancel()

	clientSet, actionConfig, err := GetActionConfig(input)
	wsConn, mutex := connection.HelmWebsocketConn(input)
	defer connection.CloseWebsocketConn(wsConn)
	releaseId := utils.GetHelmReleaseId(input)
	if err == nil {
		chartUrl := chartTarballURL(input.Application.Chart.Repo, input.ChartVersion)
		helm3Chart, err := a.fetchChart(chartUrl)
		if err != nil {
			e := fmt.Errorf("unable to load helm chart :: %s", err)
			ns.SendMessage(wsConn, err, false, e.Error(), utils.GetHelmNamespace(input), releaseId, mutex)
			helperV2.SendErrorMessage(input.ID, constants.ERROR_LOAD_HELM_CHART, e)
			return e
		}

		go ns.FetchHelmEvents(globalCtx, clientSet, wsConn, mutex, input)
		res, err := agent.UpgradeRelease(actionConfig, utils.GetHelmReleaseId(input), input.Values, helm3Chart)
		if err == nil {
			helmRes := helper.ConvertHelmRelease(res)
			err = sClient.ReleaseInfo().StoreRelease(utils.GetHelmReleaseId(input), &helmRes, input.Values, "")
			if err != nil {
				logrus.Error(err)
			}
			if err != nil {
				logrus.Errorf("Unable to close data store client :: %v", err)
			}
			ns.SendMessage(wsConn, nil, true, "Environment updated", utils.GetHelmNamespace(input), releaseId, mutex)

			return errors.New("environment updated successfully")
		} else {
			e := fmt.Errorf("unable to update environment :: %s", err)
			ns.SendMessage(wsConn, err, false, e.Error(), utils.GetHelmNamespace(input), releaseId, mutex)
			helperV2.SendErrorMessage(input.ID, constants.ERROR_UPDATE_ENV, e)
			return e
		}
	} else {
		e := fmt.Errorf("could not connect to the cluster : %s", err)
		ns.SendMessage(wsConn, err, false, e.Error(), utils.GetHelmNamespace(input), releaseId, mutex)
		helperV2.SendErrorMessage(input.ID, constants.ERROR_CONNECT_CLUSTER, e)
		return e
	}
}

func (a *AppRepoService) DestroyRelease() error {
	input := a.input
	ctx := context.Background()
	globalCtx, globalCancel := context.WithCancel(ctx)
	defer globalCancel()
	releaseId := utils.GetHelmReleaseId(input)
	wsConn, mutex := connection.HelmWebsocketConn(input)
	defer connection.CloseWebsocketConn(wsConn)
	clientSet, actionConfig, err := GetActionConfig(input)
	if err == nil {
		err = agent.DeleteRelease(actionConfig, utils.GetHelmReleaseId(input), false)
		if err != nil {
			logrus.Error(err)
		}
		namespace := utils.GetHelmNamespace(input)
		// Getting pod list
		err = ns.DeleteNamespace(globalCtx, clientSet, namespace)

		if err == nil {
			err = sClient.ReleaseInfo().DeleteReleaseMeta(utils.GetHelmReleaseId(input))
			if err != nil {
				logrus.Error(err)
			}
			err = sClient.PodState().DeletePodData(namespace)
			if err != nil {
				logrus.Error(err)
			}
			sClient.PodState().DeletePodState(namespace)
			err = sClient.Event().DeleteEventData(namespace)
			if err != nil {
				logrus.Error(err)
			}
			err = sClient.EnvironmentLog().DeleteEnvironmentLogs(namespace)
			if err != nil {
				logrus.Error(err)
			}
			return nil
		}
		return err
	} else {
		ns.SendMessage(wsConn, err, false, "Could not connect to the cluster", utils.GetHelmNamespace(input), releaseId, mutex)
		return fmt.Errorf("could not connect to the cluster\n err ====> %v", err)
	}
}

func (a *AppRepoService) RollbackRelease() error {
	//input := a.input
	//ctx := context.Background()
	//globalCtx, globalCancel := context.WithCancel(ctx)
	//defer globalCancel()
	//
	//releaseId := utils.GetHelmReleaseId(input)
	//clientSet, actionConfig, err := utils.GetActionConfig(input)
	//wsConn, mutex := connection.HelmWebsocketConn(input)
	//defer connection.CloseWebsocketConn(wsConn)
	//if err == nil {
	//	go FetchEvents(globalCtx, clientSet, wsConn, mutex, input)
	//	_, err := agent.RollbackRelease(actionConfig, utils.GetHelmReleaseId(input), int(input.PluginVersionID))
	//	if err == nil {
	//		SendMessage(wsConn, nil, true, "Successfully rollback", utils.GetHelmNamespace(input), releaseId, mutex)
	//		go UpdateEnvironmentState(input)
	//		return "success"
	//	} else {
	//		SendMessage(wsConn, err, false, "Could not roll back", utils.GetHelmNamespace(input), releaseId, mutex)
	//		return fmt.Sprintf("Could not Roll back \n err ====> %v", err)
	//	}
	//} else {
	//	SendMessage(wsConn, err, false, "Could not connect to the cluster", utils.GetHelmNamespace(input), releaseId, mutex)
	//	return fmt.Sprintf("Could not connect to the cluster\n err ====> %v", err)
	//}
	return nil

}
func (a *AppRepoService) FetchLbDetail() error {
	input := a.input
	wsConn, mutex := connection.HelmWebsocketConn(input)
	defer connection.CloseWebsocketConn(wsConn)
	_, clientset, err := utils.InitCluster(&input.Application.Cluster)
	if err != nil {
		logrus.Error("unable to connect to cluster, config file not found :: ", err)
		return errors.New("unable to connect to cluster, config file not found")
	}
	service, err := clientset.CoreV1().Services(utils.GetHelmNamespace(input)).List(context.Background(), metav1.ListOptions{})
	if err != nil {
		logrus.Error("unable to connect to cluster, config file not found :: ", err)
		return errors.New("service not found")
	}
	websocket2.EmitServiceDetail(service, utils.GetHelmNamespace(input), wsConn, mutex)
	err = sClient.Service().StoreServiceData(service, utils.GetHelmNamespace(input))
	if err != nil {
		logrus.Debug(err)
	}
	return nil
}
func (a *AppRepoService) FetchHelmLogs() error {
	input := a.input
	ctx, globalCancel := context.WithCancel(context.Background())
	defer globalCancel()
	err := sClient.PodState().DeletePodData(utils.GetHelmNamespace(input))
	if err != nil {
		logrus.Error(err)
	}
	_, clientset, err := utils.InitCluster(&input.Application.Cluster)
	if err != nil {
		logrus.Error("unable to connect to cluster, config file not found :: ", err)
		return errors.New("unable to connect to cluster, config file not found")
	}
	res, err := clientset.CoreV1().Pods(utils.GetHelmNamespace(input)).List(ctx, metav1.ListOptions{})
	if err != nil {
		return err
	}
	since := input.FetchTime
	//since := int64(7 * 24 * 3600)
	var logOption apiv1.PodLogOptions
	if input.NoOfLines > 0 {
		logOption = apiv1.PodLogOptions{
			TailLines: &input.NoOfLines,
		}
	} else {
		logOption = apiv1.PodLogOptions{
			SinceSeconds: &since,
		}
	}

	for i, pod := range res.Items {
		allLog := ""
		var initContainers = pod.Spec.InitContainers
		if len(initContainers) != 0 {
			for _, ic := range initContainers {
				logOption.Container = ic.Name
				req := clientset.CoreV1().Pods(pod.Namespace).GetLogs(pod.Name, &logOption)
				icLogs, err := req.Stream(ctx)
				if err == nil {
					buf := new(bytes.Buffer)
					_, err = io.Copy(buf, icLogs)
					if err == nil {
						allLog += buf.String() + "\n"
					}
				}
			}
		}
		logOption.Container = ""
		req := clientset.CoreV1().Pods(pod.Namespace).GetLogs(pod.Name, &logOption)
		podLogs, err := req.Stream(ctx)
		if err == nil {
			buf := new(bytes.Buffer)
			_, err = io.Copy(buf, podLogs)
			if err == nil {
				allLog += buf.String() + "\n"
			}
		}
		var label string
		if lab, ok := pod.Labels["app"]; ok {
			label = lab
		} else if lab1, ok := pod.Labels["app.kubernetes.io/name"]; ok {
			label = lab1
		} else {
			label = pod.Name
		}
		if val, ok := pod.Annotations["io.kubernetes.job/type"]; ok && val == "01cloud-jobs" {
			continue
		}
		err = sClient.PodState().StorePodEventData(i, &store_model.PodEvent{
			Namespace: pod.Namespace,
			PodName:   fmt.Sprintf("%v-%d", label, i),
			StartedAt: pod.CreationTimestamp.Time,
			Status:    string(pod.Status.Phase),
			Log:       allLog,
			PodStatus: pod.Status,
		})
		if err != nil {
			logrus.Error(err)
		}
		if podLogs != nil {
			_ = podLogs.Close()
		}
	}

	return nil

}

func getStatusItem(st []map[string]interface{}, label string) map[string]interface{} {
	for _, e := range st {
		if l, ok := e["LabelKey"]; ok && l.(string) == label {
			return e
		}
	}
	return map[string]interface{}{}
}
func (a *AppRepoService) UpdateEnvironmentState() error {
	input := a.input
	ctx, globalCancel := context.WithCancel(context.Background())
	defer globalCancel()
	_, clientset, err := utils.InitCluster(&input.Application.Cluster)
	if err != nil {
		logrus.Error(err)
		return err
	}
	wsConn, mutex := connection.HelmWebsocketConn(input)
	defer connection.CloseWebsocketConn(wsConn)

	ticker := time.NewTicker(time.Second * 5)
	exit := time.NewTicker(time.Minute * 5)
	defer ticker.Stop()
	defer exit.Stop()
	exitCount := 0
	stoppedCount := 0
	for {
		select {
		case <-exit.C:
			logrus.Error("EXIT")
			return nil
		case <-ticker.C:
			st := sClient.PodState().DeletePodState(utils.GetHelmNamespace(input))
			res, err := clientset.CoreV1().Pods(utils.GetHelmNamespace(input)).List(ctx, metav1.ListOptions{})
			if err != nil {
				logrus.Error(err)
				return err
			}
			stableStatus := map[string]bool{Running: true, Succeeded: true, Failed: false}
			lastStatus := input.Action

			if lastStatus == "" {
				if lastSt, ok := getStatusItem(st, "env")["Status"]; ok {
					if _, ok := stableStatus[lastSt.(string)]; !ok && lastSt.(string) != "" {
						lastStatus = lastSt.(string)
					}
				}
			}
			if lastStatus == "" {
				lastStatus = Pending
			}
			if len(res.Items) != 0 {

				envStatus := map[string]string{}
				for i, pod := range res.Items {
					logrus.Debugf("last status :: %v", lastStatus)
					if val, ok := pod.Annotations["io.kubernetes.job/type"]; ok && (val == "01cloud-jobs" || val == "01cloud-schedule") {
						continue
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
					label = "env"
					if d, ok := envStatus[label]; ok && (d == Failed || d == Pending) {
						continue
					}
					envStatus[label] = string(pod.Status.Phase)
					if envStatus[label] == Running {
						for _, s := range pod.Status.ContainerStatuses {
							if !s.Ready {
								envStatus[label] = Pending
								break
							}
						}
						if !input.Active {
							envStatus[label] = "Stopping"
						}
					}
					if envStatus[label] == Pending && label == "env" {
						envStatus[label] = lastStatus
					}
					if envStatus[label] != Pending {
						saving := &store_model.EnvironmentState{
							Namespace: pod.Namespace,
							PodName:   fmt.Sprintf("%v", pod.Name),
							Label:     fmt.Sprintf("%v-%d", originalLabel, i),
							Status:    envStatus[label],
							LabelKey:  label,
						}
						if envStatus[label] == Running {
							saving.Condition = pod.Status.ContainerStatuses
						}
						err = sClient.PodState().StorePodState(i, saving)
						if err != nil {
							logrus.Error(err)
						}
					}
				}
				tempRunningCount := 0
				tempFailedCount := 0
				stoppedCount = 0
				for key, element := range envStatus {
					websocket2.EmitMessage(element, utils.GetHelmNamespace(input), key, wsConn, mutex)
					if element == Running {
						tempRunningCount++
					} else if element == Failed {
						tempFailedCount++
					}
				}
				if (tempFailedCount + tempRunningCount) == len(envStatus) {
					exitCount++
				} else {
					exitCount = 0
				}
				if exitCount >= 3 {
					return nil
				}
			} else if stoppedCount < 3 {
				stoppedCount++
				final := lastStatus
				if !input.Active {
					final = Stopped
				}
				websocket2.EmitMessage(final, utils.GetHelmNamespace(input), "env", wsConn, mutex)
				if final != Pending {
					saving := &store_model.EnvironmentState{
						Namespace: utils.GetHelmNamespace(input),
						PodName:   "env",
						Label:     "env",
						Status:    final,
						LabelKey:  "env",
					}
					err = sClient.PodState().StorePodState(0, saving)
					if err != nil {
						logrus.Error(err)
					}
				}
			} else {
				final := lastStatus
				if !input.Active {
					final = Stopped
				}
				websocket2.EmitMessage(final, utils.GetHelmNamespace(input), "env", wsConn, mutex)
				if final != Pending {
					saving := &store_model.EnvironmentState{
						Namespace: utils.GetHelmNamespace(input),
						PodName:   "env",
						Label:     "env",
						Status:    final,
						LabelKey:  "env",
					}
					err = sClient.PodState().StorePodState(0, saving)
					if err != nil {
						logrus.Error(err)
					}
				}
				return nil
			}
		}
	}
}

func (a *AppRepoService) fetchChart(chartURL string) (*helm3chart.Chart, error) {
	req, err := getReq(chartURL)
	if err != nil {
		return nil, err
	}

	res, err := (a.netClient).Do(req)
	if err != nil {
		return nil, err
	}
	data, err := readResponseBody(res)
	if err != nil {
		return nil, err
	}
	return helm3loader.LoadArchive(bytes.NewReader(data))
}

func createNamespace(ctx context.Context, clientSet *kubernetes.Clientset, input *model.HelmEnvironment) error {
	namespace := utils.GetHelmNamespace(input)
	_, err := clientSet.CoreV1().Namespaces().Get(ctx, namespace, metav1.GetOptions{})

	if err != nil {
		environmentType := "helm-chart"
		domain := input.Application.Cluster.DNS.BaseDomain
		nsSpec := &apiv1.Namespace{ObjectMeta: metav1.ObjectMeta{
			Namespace: namespace,
			Name:      namespace,
			Annotations: map[string]string{
				"app.01cloud.io/zone":         input.Application.Cluster.DNS.ZoneID,
				"app.01cloud.io/dns-zone":     domain,
				"app.01cloud.io/project_name": input.Application.Cluster.DNS.ProjectId,
			},
			Labels: map[string]string{
				"app.01cloud.io/environment":  slug.Make(input.Name),
				"app.01cloud.io/helm-chart":   slug.Make(input.Application.Plugin.Name),
				"app.01cloud.io/helm-version": input.ChartVersion.Version,
				"app.01cloud.io/app_name":     slug.Make(input.Application.Name),
				"app.01cloud.io/project_name": slug.Make(input.Application.Project.Name),
				"app.01cloud.io/provider":     slug.Make(input.Application.Cluster.DNS.Provider),
				"app.01cloud.io/managed-by":   "helm",
				"env":                         os.Getenv("GCLOUD_NAMESPACE"),
				"environment":                 environmentType,
				"app.01cloud.io/client_name":  slug.Make(input.Application.Project.User.FirstName + "_" + input.Application.Project.User.LastName),
				"app.01cloud.io/status":       "active",
			},
		}}
		_, err := clientSet.CoreV1().Namespaces().Create(ctx, nsSpec, metav1.CreateOptions{})
		if err != nil {
			logrus.Errorf("unable to create namespace%v", err)
			return err
		}
	}
	return nil
}

func chartTarballURL(r *model.Repo, cv *model.ChartVersion) string {
	source := cv.URLs[0]
	_, err := parseRepoURL(source)
	if err != nil {
		u, _ := url.Parse(r.URL)
		u.Path = path.Join(u.Path, source)
		return u.String()
	}
	return source
}
func parseRepoURL(repoURL string) (*url.URL, error) {
	repoURL = strings.TrimSpace(repoURL)
	return url.ParseRequestURI(repoURL)
}
func getReq(rawURL string) (*http.Request, error) {
	parsedURL, err := url.ParseRequestURI(rawURL)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequest("GET", parsedURL.String(), nil)
	if err != nil {
		return nil, err
	}

	return req, nil
}
func readResponseBody(res *http.Response) ([]byte, error) {
	if res != nil {
		defer res.Body.Close()
	}

	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("chart download request failed")
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	return body, nil
}

func (a *AppRepoService) SchedulHelmEnvironment() error {
	if _, ok := a.input.Schedules["enabled"]; !ok {
		return errors.New("***Invaild schedule***")
	}
	logrus.Debugf("Message :: %v", a.input.Schedules)
	ctx := context.Background()
	globalCtx, globalCancel := context.WithCancel(ctx)
	defer globalCancel()
	namespace := utils.GetHelmNamespace(a.input)
	schedules := &[]model.Schedulenvironment{
		{
			Name:      fmt.Sprintf("%s-start-schedule", namespace),
			Schedule:  a.input.Schedules["start"].(string),
			Namespace: namespace,
			Enabled:   a.input.Schedules["enabled"].(bool),
			Command:   fmt.Sprintf("curl -X POST -s '%s/helm-environment/%d/start-stop?token=%s&type=start'", os.Getenv("API_LOCAL_URL"), a.input.ID, os.Getenv("API_SECRET")),
		},
		{
			Name:      fmt.Sprintf("%s-stop-schedule", namespace),
			Schedule:  a.input.Schedules["stop"].(string),
			Namespace: namespace,
			Enabled:   a.input.Schedules["enabled"].(bool),
			Command:   fmt.Sprintf("curl -X POST -s '%s/helm-environment/%d/start-stop?token=%s&type=stop'", os.Getenv("API_LOCAL_URL"), a.input.ID, os.Getenv("API_SECRET")),
		},
	}
	clientSet, _, err := GetActionConfig(a.input)
	if err == nil {
		for _, schedule := range *schedules {
			_, err := clientSet.BatchV1().CronJobs(schedule.Namespace).Get(globalCtx, schedule.Name, metav1.GetOptions{})
			if err == nil {
				_, err = clientSet.BatchV1().CronJobs(schedule.Namespace).Update(globalCtx, ns.GetScheduleManifest(schedule), metav1.UpdateOptions{})
				if err != nil {
					continue
				}
			} else {
				_, err = clientSet.BatchV1().CronJobs(schedule.Namespace).Create(globalCtx, ns.GetScheduleManifest(schedule), metav1.CreateOptions{})
				if err != nil {
					continue
				}
			}
		}
		return nil
	}
	return fmt.Errorf("could not connect to the cluster\n err ====> %v", err)
}

func (a *AppRepoService) ActiveDeactiveHelmEnvironment() error {
	ctx := context.Background()

	_, clientset, err := utils.InitCluster(&a.input.Application.Cluster)
	if err != nil {
		logrus.Error(err)
		return errors.New("unable to connect to cluster, config file not found")
	}
	res, err := clientset.AppsV1().Deployments(utils.GetHelmNamespace(a.input)).List(ctx, metav1.ListOptions{})
	if err != nil {
		logrus.Error(err)
		return err
	}
	var replicaCount int32
	replicaCount = int32(0)
	if a.input.Active {
		replicaCount = int32(1)
	}
	logrus.Debugf("replica :: %v", replicaCount)
	for _, deployment := range res.Items {
		deployment.Spec.Replicas = &replicaCount
		rep, err := clientset.AppsV1().Deployments(utils.GetHelmNamespace(a.input)).Update(ctx, &deployment, metav1.UpdateOptions{})
		if err != nil {
			logrus.Error("updatedeploy-error:", err)
		}
		logrus.Debugf("updated-deploy :: %v", rep)
	}

	statefulSets, err := clientset.AppsV1().StatefulSets(utils.GetHelmNamespace(a.input)).List(ctx, metav1.ListOptions{})
	if err == nil && len(statefulSets.Items) > 0 {
		for _, stateful := range statefulSets.Items {
			var rc int32
			rc = int32(0)
			if a.input.Active {
				rc = int32(1)
			}

			stateful.Spec.Replicas = &rc
			_, err := clientset.AppsV1().StatefulSets(utils.GetHelmNamespace(a.input)).Update(ctx, &stateful, metav1.UpdateOptions{})
			logrus.Error(err)
		}
	}
	wsConn, mutex := connection.HelmWebsocketConn(a.input)
	defer connection.CloseWebsocketConn(wsConn)
	releaseId := utils.GetHelmReleaseId(a.input)
	returnText := "Environment stopped"
	if a.input.Active {
		returnText = "Environment started"
	}
	ns.SendMessage(wsConn, nil, true, returnText, utils.GetHelmNamespace(a.input), releaseId, mutex)
	go func() {
		err = a.UpdateEnvironmentState()
		if err != nil {
			logrus.Error(err)
		}
	}()
	return nil
}
