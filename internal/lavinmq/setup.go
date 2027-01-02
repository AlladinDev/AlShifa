package lavinmq

import (
	"context"
	"fmt"
	"os"

	"github.com/AlladinDev/AlShifa/internal/shared/constants"
	"github.com/AlladinDev/AlShifa/internal/shared/customerrors"
	"github.com/AlladinDev/AlShifa/internal/shared/interfaces"
	"github.com/rabbitmq/amqp091-go"
)

///this file actually has functions for setup things of lavinmq and makes it suitable for satisfying the interface eventmessanger

type LavinMq struct {
	Conn *amqp091.Connection
}

func NewLavinMq() (lavinMq *LavinMq, err error) {
	url := os.Getenv(constants.LavinMqURL)
	if url == "" {
		return nil, customerrors.ErrNoENVFound
	}

	conn, err := amqp091.Dial(url)
	if err != nil {
		return nil, err
	}

	return &LavinMq{
		Conn: conn,
	}, nil
}

// SetUpQueuesExchangesBinding declares queues, exchanges, and their bindings on the provided AMQP connection.
func SetUpQueuesExchangesBinding(conn *amqp091.Connection, setUpData interfaces.QueuesExchangeMapper) (schemaErrors map[string]string, err error) {
	if conn == nil || conn.IsClosed() {
		return map[string]string{
			"conn": "connection is nil or closed",
		}, fmt.Errorf("amqp connection is nil or closed")
	}

	queues := setUpData.Queues
	if len(queues) == 0 {
		return map[string]string{
			"queues": "At least one queue must be declared but got empty []",
		}, nil
	}

	exchanges := setUpData.Exchange
	if len(exchanges) == 0 {
		return map[string]string{
			"exchanges": "at least one exchange mapping must be supplied",
		}, nil
	}

	mapperData := setUpData.BindingQueueExchanges
	if len(mapperData) == 0 {
		return map[string]string{
			"mappingData": "mapping data cannot be empty; we need data to bind queues with exchanges",
		}, nil
	}

	// Open a temporary setup channel directly from the passed connection
	chann, err := conn.Channel()
	if err != nil {
		return map[string]string{
			"channelErr": err.Error(),
		}, err
	}
	defer chann.Close()

	// 1. Declare queues
	for _, queue := range queues {
		_, err := chann.QueueDeclare(
			queue.QueueName,
			queue.Durable,
			queue.Auto_Delete,
			queue.Exclusive,
			queue.NoWait,
			queue.Args,
		)
		if err != nil {
			return map[string]string{
				"queueDeclarationErr": err.Error(),
			}, err
		}
	}

	// 2. Declare exchanges
	for _, exchange := range exchanges {
		err := chann.ExchangeDeclare(
			exchange.Name,
			exchange.Kind,
			exchange.Durable,
			exchange.AutoDelete,
			exchange.Internal,
			exchange.NoWait,
			exchange.Args,
		)
		if err != nil {
			return map[string]string{
				"exchangeDeclaration": err.Error(),
			}, err
		}
	}

	// 3. Bind queues to exchanges
	for _, bindingData := range mapperData {
		err := chann.QueueBind(
			bindingData.QueueName,
			bindingData.BindingKey,
			bindingData.ExchangeName,
			bindingData.NoWait,
			bindingData.Args,
		)
		if err != nil {
			return map[string]string{
				"queueBindingErr": err.Error(),
			}, err
		}
	}

	return nil, nil
}

func (l *LavinMq) Publish(ctx context.Context, exchangeName string, key string, body interfaces.TaskBody) error {
	chann, err := l.Conn.Channel()
	if err != nil {
		return err
	}

	defer func() {
		if err := chann.Close(); err != nil {
			fmt.Println("failed to close channel when publishing msg to broker ,package lavinmq func Publish ")
		}
	}()

	if err := chann.PublishWithContext(ctx, exchangeName, key, false, false, amqp091.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp091.Persistent,
		Priority:     body.Priority,
		Headers:      body.Headers,
		Body:         body.Data,
		Expiration:   body.Expiration,
		Timestamp:    body.Timestamp,
		AppId:        body.AppId,
		Type:         body.Type,
	}); err != nil {
		return err
	}

	return nil
}

func (l *LavinMq) Consume(ctx context.Context, queueName string, consumeOptions interfaces.ConsumeOptions) (data <-chan interfaces.Delivery, err error) {
	return nil, nil
}
