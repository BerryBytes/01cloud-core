package connection

import (
	"01cloud-core/model"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	log "github.com/sirupsen/logrus"
)

func WebsocketConn(input *model.Environment) (*websocket.Conn, *sync.Mutex) {
	url := os.Getenv("API_SERVER") + "/ws-server?room=env-" + fmt.Sprintf("%d", input.ID) + "&token=" + os.Getenv("API_SECRET")
	return getWsConn(url)
}
func HelmWebsocketConn(input *model.HelmEnvironment) (*websocket.Conn, *sync.Mutex) {
	url := os.Getenv("API_SERVER") + "/ws-server?room=helm-env-" + fmt.Sprintf("%d", input.ID) + "&token=" + os.Getenv("API_SECRET")
	return getWsConn(url)
}

func getWsConn(url string) (*websocket.Conn, *sync.Mutex) {
	log.Printf("connecting to %s", url)

	var c *websocket.Conn
	var err error
	// Output: Retry for 3 times if failed
	for i := 1; i <= 3; i++ {
		c, _, err = websocket.DefaultDialer.Dial(url, nil)
		if err != nil {
			if i == 3 {
				log.Warnf("Error in Websocket connection \n err ====> %v", err)
			}
			log.Printf("Retrying Websocket connection = %v", i)
			time.Sleep(3 * time.Second)
		} else {
			break
		}
	}
	mutex := &sync.Mutex{}
	return c, mutex
}
func WebsocketConClusterRequest(input *model.Cluster) (*websocket.Conn, *sync.Mutex) {
	url := os.Getenv("API_SERVER") + "/ws-server?room=cluster-" + fmt.Sprintf("%d", input.ClusterRequestID) + "&token=" + os.Getenv("API_SECRET")
	log.Printf("connecting to %s", url)

	var c *websocket.Conn
	var err error
	// Output: Retry for 3 times if failed
	for i := 1; i <= 3; i++ {
		c, _, err = websocket.DefaultDialer.Dial(url, nil)
		if err != nil {
			if i == 3 {
				log.Warnf("Error in Websocket connection \n err ====> %v", err)
			}
			log.Printf("Retrying Websocket connection = %v", i)
			time.Sleep(3 * time.Second)
		} else {
			break
		}
	}
	mutex := &sync.Mutex{}
	return c, mutex
}

func CloseWebsocketConn(conn *websocket.Conn) {
	err := conn.Close()
	if err != nil {
		log.Errorf("error ws close :: %v\n", err)
		return
	}
}
