package interfaces

import (
	"context"
	"time"
)

// Delivery is the payload which will be returned by task manager when consuming a task or event or message
type Delivery struct {
	Body          []byte
	RoutingKey    string
	Exchange      string
	MessageID     string
	CorrelationID string
	ReplyTo       string
	ContentType   string
	AppID         string
	UserID        string
	Type          string
	Timestamp     time.Time
	Headers       map[string]any
	Redelivered   bool

	// Ack controls (only needed if using stream/channel-style Consume)
	Ack  func(multiple bool) error
	Nack func(multiple, requeue bool) error
}

// Task Body means what gets stored as Task this is passed for producer function as data payload
type TaskBody struct {
	Data       []byte
	Timestamp  time.Time
	Type       string
	AppId      string
	Expiration string
	Priority   uint8
	Headers    map[string]any
}

// ConsumeOptions means options which can be passed to consume function of task manager
type ConsumeOptions struct {
	ConsumerTag string         // "" lets the broker assign one
	AutoAck     bool           // false = manual Ack/Nack from handler return value
	Exclusive   bool           // true = sole consumer on the queue
	Prefetch    int            // maps to ch.Qos(Prefetch, 0, false); 0 = no limit
	Args        map[string]any // maps to amqp.Table (e.g., x-priority)
}

type EventMessanger interface {
	Publish(ctx context.Context, exchangeName string, key string, body TaskBody) error
	Consume(ctx context.Context, queueName string, consumeOptions ConsumeOptions) (dataStream <-chan Delivery, err error)
}

// Queue struct means arguements used for creating a queue
type Queue struct {
	QueueName   string
	Durable     bool
	Exclusive   bool
	Auto_Delete bool
	NoWait      bool
	Args        map[string]any
}

// Exchange struct means arguements needed when creating an exchange
type Exchange struct {
	Name       string
	Kind       string
	Durable    bool
	AutoDelete bool
	Internal   bool
	NoWait     bool
	Args       map[string]any
}

type BindingInfo struct {
	QueueName    string
	BindingKey   string
	ExchangeName string
	NoWait       bool
	Args         map[string]any
}
type QueuesExchangeMapper struct {
	Queues                []Queue
	Exchange              []Exchange
	BindingQueueExchanges []BindingInfo
}
