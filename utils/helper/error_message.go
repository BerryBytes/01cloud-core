package helper

import (
	"time"

	"github.com/sirupsen/logrus"
)

type ErrorMessage struct {
	EnvironmentId uint      `json:"environment_id"`
	Code          int       `json:"code"`
	Message       string    `json:"message"`
	Source        string    `json:"source"`
	Time          time.Time `json:"time"`
}

func SendErrorMessage(eid uint, errorCode int, actualErr error) {
	queue, err := NewQueue().GetQueue()
	if err != nil {
		logrus.Error(err)
		return
	}
	err = queue.Publish("error-queue", ErrorMessage{
		EnvironmentId: eid,
		Code:          errorCode,
		Message:       actualErr.Error(),
		Source:        "core",
		Time:          time.Now(),
	})
	if err != nil {
		logrus.Error(err)
	}
}

func SendSuccessMessage(eid uint) {
	queue, err := NewQueue().GetQueue()
	if err != nil {
		logrus.Error(err)
		return
	}
	err = queue.Publish("error-queue", ErrorMessage{
		EnvironmentId: eid,
		Source:        "core",
		Time:          time.Now(),
	})
	if err != nil {
		logrus.Error(err)
	}
}
