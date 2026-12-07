//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"01cloud-core/utils/constants"
)

const (
	// queueErrors is where helper.SendErrorMessage reports handler failures.
	queueErrors = "error-queue"
	// queueCreatedTemplateStorage is published by CreateRelease as its last step for template
	// (ServiceType 0) environments.
	queueCreatedTemplateStorage = constants.CreatedTemplateStorage
)

// lifecycleQueues are the worker queues the suite drives; readiness waits for a consumer on each.
var lifecycleQueues = []string{
	constants.CreateRelease,
	constants.UpgradeRelease,
	constants.ListRevision,
	constants.RollbackRelease,
	constants.ActiveDeactiveEnvironment,
	constants.DestroyRelease,
}

// Received is one message the harness consumed from a reply queue.
type Received struct {
	At   time.Time
	Body []byte
}

// Bus publishes work to the worker and collects messages it publishes back.
type Bus struct {
	url  string
	conn *amqp.Connection

	mu       sync.Mutex
	pub      *amqp.Channel
	received map[string][]Received
}

func NewBus(url string) (*Bus, error) {
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, err
	}
	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &Bus{url: url, conn: conn, pub: ch, received: map[string][]Received{}}, nil
}

// declare uses the exact arguments of utils/helper/rabbitmq_client.go (non-durable, not
// auto-delete, not exclusive); anything else fails with PRECONDITION_FAILED.
func declare(ch *amqp.Channel, name string) (amqp.Queue, error) {
	return ch.QueueDeclare(name, false, false, false, false, nil)
}

// Publish sends v as JSON to queue via the default exchange, like the API does.
func (b *Bus) Publish(ctx context.Context, queue string, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.pub == nil || b.pub.IsClosed() {
		if b.pub, err = b.conn.Channel(); err != nil {
			return err
		}
	}
	if _, err := declare(b.pub, queue); err != nil {
		return fmt.Errorf("declare %s: %w", queue, err)
	}
	return b.pub.PublishWithContext(ctx, "", queue, false, false, amqp.Publishing{
		ContentType: "application/json",
		Body:        body,
	})
}

// Collect starts consuming queue in the background; see Messages.
func (b *Bus) Collect(queue string) error {
	ch, err := b.conn.Channel()
	if err != nil {
		return err
	}
	if _, err := declare(ch, queue); err != nil {
		return fmt.Errorf("declare %s: %w", queue, err)
	}
	deliveries, err := ch.Consume(queue, "e2e-"+queue, true, false, false, false, nil)
	if err != nil {
		return err
	}
	go func() {
		for d := range deliveries {
			b.mu.Lock()
			b.received[queue] = append(b.received[queue], Received{At: time.Now(), Body: d.Body})
			b.mu.Unlock()
		}
	}()
	return nil
}

// Messages returns messages consumed from queue at or after since.
func (b *Bus) Messages(queue string, since time.Time) []Received {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []Received
	for _, r := range b.received[queue] {
		if !r.At.Before(since) {
			out = append(out, r)
		}
	}
	return out
}

// Consumers returns the number of consumers attached to queue.
func (b *Bus) Consumers(queue string) (int, error) {
	ch, err := b.conn.Channel()
	if err != nil {
		return 0, err
	}
	defer ch.Close()
	q, err := declare(ch, queue)
	if err != nil {
		return 0, err
	}
	return q.Consumers, nil
}

func (b *Bus) Close() {
	if b.conn != nil {
		_ = b.conn.Close()
	}
}
