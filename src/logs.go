package src

import (
	"context"
	"fmt"
	"sync"

	log "github.com/sirupsen/logrus"

	"01cloud-core/model"
	ws "01cloud-core/src/websocket"
	"01cloud-core/utils"

	"github.com/gorilla/websocket"
	apiv1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/kubernetes"
)

func FetchEventsWithNS(globalCtx context.Context, clientSet *kubernetes.Clientset, wsCon *websocket.Conn, mutex *sync.Mutex, input string) {
	fetchEvents(globalCtx, clientSet, wsCon, mutex, input)
}

func FetchEvents(globalCtx context.Context, clientSet *kubernetes.Clientset, wsCon *websocket.Conn, mutex *sync.Mutex, input *model.Environment) {
	fetchEvents(globalCtx, clientSet, wsCon, mutex, utils.GetNamespace(input))
}

func FetchHelmEvents(globalCtx context.Context, clientSet *kubernetes.Clientset, wsCon *websocket.Conn, mutex *sync.Mutex, input *model.HelmEnvironment) {
	fetchEvents(globalCtx, clientSet, wsCon, mutex, utils.GetHelmNamespace(input))
}

func FetchOperatorEvents(globalCtx context.Context, clientSet *kubernetes.Clientset, wsCon *websocket.Conn, mutex *sync.Mutex, opr *model.OperatorRequest) {
	fetchEvents(globalCtx, clientSet, wsCon, mutex, utils.GetOperatorNs(opr), opr.OperatorDetails["operator"].(map[string]interface{})["name"].(string), fmt.Sprintf("-%d", opr.ID))

}

func fetchEvents(globalCtx context.Context, clientSet *kubernetes.Clientset, wsCon *websocket.Conn, mutex *sync.Mutex, namespace string, opName ...string) {
	log.Debugf("Watching events for :: %v %v ", namespace, opName)
	var eventsList watch.Interface
	var err error
	if len(opName) > 0 {
		eventsList, err = clientSet.CoreV1().Events(namespace).Watch(globalCtx, metav1.ListOptions{FieldSelector: "involvedObject.name=" + opName[0], TypeMeta: metav1.TypeMeta{Kind: "CustomServiceVersion"}})
	} else {
		eventsList, err = clientSet.CoreV1().Events(namespace).Watch(globalCtx, metav1.ListOptions{})
	}
	if err != nil {
		log.Error(err)
		return
	}
	defer eventsList.Stop()
	if namespace == "operators" {
		if len(opName) > 1 {
			namespace = namespace + opName[1]
		}
	}
	getEvents(eventsList, globalCtx, wsCon, mutex, namespace)
}

func getEvents(eventsList watch.Interface, globalCtx context.Context, wsCon *websocket.Conn, mutex *sync.Mutex, namespace string) {
	for {
		select {
		case <-globalCtx.Done():
			eventsList.Stop()
			return
		case data := <-eventsList.ResultChan():
			if data.Object != nil {
				if data.Type == watch.Error {
					status := data.Object.(*metav1.Status)
					go func() {
						err := sClient.Event().StoreEventError(status)
						if err != nil {
							log.Error(err)
						}
					}()
					go ws.EmitEventsError(status, wsCon, mutex, namespace)
				} else {
					event := data.Object.(*apiv1.Event)
					event.Namespace = namespace
					go func() {
						err := sClient.Event().StoreEventData(event)
						if err != nil {
							log.Error("store evenet log error :: ", err)
						}
					}()
					go ws.EmitEvents(event, wsCon, mutex)
				}
			}
		}
	}
}
