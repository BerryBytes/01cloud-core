package connection

import (
	"sync"
	"time"

	ws "01cloud-core/src/websocket"

	store "github.com/berrybytes/01cloud-store"
	"github.com/gorilla/websocket"
	"github.com/sirupsen/logrus"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var sClient = store.NewStore()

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
			logrus.Error(err)
		}
	}()
	go ws.EmitEvents(event, wsConn, mutex)
	//helper.StoreEnvironmentLogs(fsClient, environmentLog)
	//ws.EmitCDStatus(&environmentLog, wsConn)
}
