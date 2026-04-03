package helper

import (
	"os"
)

type Queue struct{}

func NewQueue() *Queue {
	return &Queue{}
}

type QueueInterface interface {
	GetQueue() (QueueDefInterface, error)
}

type QueueDefInterface interface {
	Subscribe(topicName string, function func(interface{}) error) error
	Publish(topic string, req interface{}) error
	Close() error
}

func isPubsub() bool {
	return os.Getenv("MESSAGE_TYPE") == "" || os.Getenv("MESSAGE_TYPE") == "pubsub"
}
func isRabbitmq() bool {
	return os.Getenv("MESSAGE_TYPE") == "rabbitmq"
}

func (c *Queue) GetQueue() (QueueDefInterface, error) {
	if isPubsub() {
		return NewPubsubRoutine()
	}
	if isRabbitmq() {
		return NewRabbitmqRoutine()
	}
	return nil, nil
}
