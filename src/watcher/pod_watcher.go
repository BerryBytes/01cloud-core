package watcher

import (
	"bytes"
	"context"
	"io"

	store "github.com/berrybytes/01cloud-store"
	store_model "github.com/berrybytes/01cloud-store/model"
	"github.com/pkg/errors"
	"github.com/sirupsen/logrus"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/kubernetes"
)

var sClient = store.NewStore()

func WatchPodEvents(ctx context.Context, clientset *kubernetes.Clientset, namespace string, labels string) error {
	watcher, err := clientset.CoreV1().Pods(namespace).Watch(ctx, metav1.ListOptions{
		LabelSelector: labels,
	})
	if err != nil {
		return errors.Wrap(err, "cannot create Pod event watcher")
	}

	go func() {
		for {
			select {
			case e := <-watcher.ResultChan():
				if e.Object == nil {
					return
				}

				pod, ok := e.Object.(*v1.Pod)
				if !ok {
					continue
				}
				logrus.WithFields(logrus.Fields{
					"action":     e.Type,
					"namespace":  pod.Namespace,
					"name":       pod.Name,
					"phase":      pod.Status.Phase,
					"reason":     pod.Status.Reason,
					"container#": len(pod.Status.ContainerStatuses),
				}).Debug("event notified")
				switch e.Type {
				case watch.Modified:
					if pod.DeletionTimestamp != nil {
						continue
					}

					startedAt := pod.CreationTimestamp.Time
					switch pod.Status.Phase {
					default:
						req := clientset.CoreV1().Pods(pod.Namespace).GetLogs(pod.Name, &v1.PodLogOptions{})
						log := ""
						podLogs, err := req.Stream(ctx)
						if err != nil {
							log = "error in opening stream"
						} else {
							buf := new(bytes.Buffer)
							_, err = io.Copy(buf, podLogs)
							if err != nil {
								log = "error in copy information from podLogs to buf"
							} else {
								log = buf.String()
							}
						}

						err = sClient.PodState().StorePodEventData(0, &store_model.PodEvent{
							Namespace: pod.Namespace,
							PodName:   pod.Name,
							StartedAt: startedAt,
							Status:    string(pod.Status.Phase),
							Log:       log,
							PodStatus: pod.Status,
						})
						if err != nil {
							logrus.Error(err)
						}
						if podLogs != nil {
							_ = podLogs.Close()
						}
					}
				}
			case <-ctx.Done():
				watcher.Stop()
				return
			}
		}
	}()

	return nil
}
