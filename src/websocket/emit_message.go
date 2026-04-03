package websocket

import (
	"encoding/json"
	"errors"
	"sync"

	"01cloud-core/model"

	"github.com/gorilla/websocket"
	log "github.com/sirupsen/logrus"
	apiv1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

/**
 * Websocket from here on
 */
func EmitLogs(mutex *sync.Mutex, resp string, step model.LogSteps, name string, wsConn *websocket.Conn) {
	mutex.Lock()
	defer mutex.Unlock()
	mp := &map[string]interface{}{
		"type":          "ci-logs",
		"step":          step,
		"data":          resp,
		"workflow_name": name,
	}
	data, err := json.Marshal(mp)
	if err != nil {
		log.Errorf("error %v\n", err)
		return
	}
	err = wsConn.WriteMessage(websocket.BinaryMessage, data)
	if err != nil {
		log.Errorf("error %v\n", err)
		return
	}

}

func EmitEvents(event *apiv1.Event, wsConn *websocket.Conn, mutex *sync.Mutex) {
	if mutex != nil {
		mutex.Lock()
		defer mutex.Unlock()
	}
	eventData, err := ConvertDataToMap(event)
	if err != nil {
		log.Errorf("error %v", err)
		return
	}
	mp := &map[string]interface{}{
		"type":      "activity-logs",
		"data":      eventData,
		"namespace": event.Namespace,
	}
	data, err := json.Marshal(mp)
	if err != nil {
		log.Errorf("error %v", err)
		return
	}
	err = wsConn.WriteMessage(websocket.BinaryMessage, data)
	if err != nil {
		log.Errorf("error %v\n", err)
		return
	}
}

func EmitServiceDetail(service *apiv1.ServiceList, namespace string, wsConn *websocket.Conn, mutex *sync.Mutex) {
	if mutex != nil {
		mutex.Lock()
		defer mutex.Unlock()
	}
	serviceList, err := ConvertDataToMap(service)
	if err != nil {
		log.Errorf("error %v", err)
		return
	}
	mp := &map[string]interface{}{
		"type":      "service-detail",
		"data":      serviceList,
		"namespace": namespace,
	}
	data, err := json.Marshal(mp)
	if err != nil {
		log.Errorf("error %v", err)
		return
	}
	err = wsConn.WriteMessage(websocket.BinaryMessage, data)
	if err != nil {
		log.Errorf("error %v\n", err)
		return
	}
}
func EmitMessage(event string, namespace string, name string, wsConn *websocket.Conn, mutex *sync.Mutex) {
	if mutex != nil {
		mutex.Lock()
		defer mutex.Unlock()
	}
	mp := &map[string]interface{}{
		"type":      "fetch-status",
		"name":      name,
		"data":      event,
		"namespace": namespace,
	}
	data, err := json.Marshal(mp)
	if err != nil {
		log.Errorf("error %v", err)
		return
	}
	err = wsConn.WriteMessage(websocket.BinaryMessage, data)
	if err != nil {
		log.Errorf("error %v\n", err)
		return
	}
}
func EmitOperatorMessage(name, status string, wsConn *websocket.Conn, mutex *sync.Mutex) {
	if mutex != nil {
		mutex.Lock()
		defer mutex.Unlock()
	}
	mp := &map[string]interface{}{
		"type": "operator-status",
		"name": name,
		"data": status,
	}
	data, err := json.Marshal(mp)
	if err != nil {
		log.Errorf("error %v", err)
		return
	}
	err = wsConn.WriteMessage(websocket.BinaryMessage, data)
	if err != nil {
		log.Errorf("error %v\n", err)
		return
	}
}

func EmitPackageStatus(status model.PackageStatus, id uint, wsConn *websocket.Conn, mutex *sync.Mutex) {
	if mutex != nil {
		mutex.Lock()
		defer mutex.Unlock()
	}
	mp := &map[string]interface{}{
		"type":       "package-status",
		"cluster_id": id,
		"data":       status,
	}
	data, err := json.Marshal(mp)
	if err != nil {
		log.Printf("error %v", err)
		return
	}
	//log.Printf("Emit %v", mp)
	err = wsConn.WriteMessage(websocket.BinaryMessage, data)

	if err != nil {
		log.Printf("error %v\n", err)
		return
	}
}

func EmitEnvPackageStatus(status model.PackageStatus, id uint, wsConn *websocket.Conn, mutex *sync.Mutex) {
	if mutex != nil {
		mutex.Lock()
		defer mutex.Unlock()
	}
	mp := &map[string]interface{}{
		"type":           "package-status",
		"environment_id": id,
		"data":           status,
	}
	data, err := json.Marshal(mp)
	if err != nil {
		log.Printf("error %v", err)
		return
	}
	//log.Printf("Emit %v", mp)
	err = wsConn.WriteMessage(websocket.BinaryMessage, data)

	if err != nil {
		log.Printf("error %v\n", err)
		return
	}
}

func EmitCDStatus(event *model.EnvironmentLog, wsConn *websocket.Conn) {
	//mutex.Lock()
	//defer mutex.Unlock()
	mp := &map[string]interface{}{
		"type":       "environment-status",
		"release_id": event.ReleaseId,
		"data":       event,
		"namespace":  event.Namespace,
	}
	data, err := json.Marshal(mp)
	if err != nil {
		log.Errorf("error %v", err)
		return
	}
	err = wsConn.WriteMessage(websocket.BinaryMessage, data)
	if err != nil {
		log.Errorf("error %v\n", err)
		return
	}
}

func EmitEventsError(status *metav1.Status, wsConn *websocket.Conn, mutex *sync.Mutex, namespace string) {
	mutex.Lock()
	defer mutex.Unlock()
	statusData, err := ConvertDataToMap(status)
	if err != nil {
		log.Errorf("error %v", err)
		return
	}
	mp := &map[string]interface{}{
		"type":      "activity-logs",
		"data":      statusData,
		"namespace": namespace,
	}
	data, err := json.Marshal(mp)
	if err != nil {
		log.Errorf("error %v", err)
		return
	}
	err = wsConn.WriteMessage(websocket.BinaryMessage, data)
	if err != nil {
		log.Errorf("error %v\n", err)
		return
	}
}

func ConvertDataToMap(data interface{}) (map[string]interface{}, error) {
	var res map[string]interface{}
	dataByte, _ := json.Marshal(data)
	if err := json.Unmarshal(dataByte, &res); err != nil {
		return nil, errors.New("can't convert interface{} to map")
	}
	return res, nil
}
