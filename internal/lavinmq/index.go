package lavinmq

import (
	"context"
	"fmt"

	"github.com/AlladinDev/AlShifa/internal/shared/constants"
	"github.com/AlladinDev/AlShifa/internal/shared/interfaces"
	"github.com/rabbitmq/amqp091-go"
)

func CloseLavinMqConnection(ctx context.Context, conn *amqp091.Connection) {
	<-ctx.Done()
	if err := conn.Close(); err != nil {
		fmt.Println(err)
	}
}

func InitializeLavinMqWithAllSetup(ctx context.Context) (interfaces.EventMessanger, error) {
	//now here declare queues and their exchanges and bindings
	setupData := interfaces.QueuesExchangeMapper{
		Queues: []interfaces.Queue{
			{
				QueueName:   constants.QueueAppointmentInitiated,
				Durable:     true,
				Exclusive:   false,
				Auto_Delete: false,
				NoWait:      true,
				Args: map[string]any{
					"x-delayed-message": true,
				},
			},
			{
				QueueName:   constants.QueueAppointmentSucceded,
				Durable:     true,
				Exclusive:   false,
				Auto_Delete: false,
				NoWait:      true,
				Args:        nil,
			},
			{
				QueueName:   constants.QueueAppointmentFailed,
				Durable:     true,
				Exclusive:   false,
				Auto_Delete: false,
				NoWait:      true,
				Args:        nil,
			},
			{
				QueueName:   constants.QueueAppointmentCancelled,
				Durable:     true,
				Exclusive:   false,
				Auto_Delete: false,
				NoWait:      true,
				Args:        nil,
			},
		},
		Exchange: []interfaces.Exchange{
			{
				Name:       constants.ExchangeAppointmentEvents,
				Kind:       "topic",
				Durable:    true,
				AutoDelete: false,
				Internal:   false,
				NoWait:     false,
				Args:       nil,
			},
		},
		BindingQueueExchanges: []interfaces.BindingInfo{
			{
				QueueName:    constants.QueueAppointmentInitiated,
				ExchangeName: constants.ExchangeAppointmentEvents,
				BindingKey:   constants.RKAppointmentInitiated,
				NoWait:       false,
				Args:         nil,
			},
			{
				QueueName:    constants.QueueAppointmentFailed,
				ExchangeName: constants.ExchangeAppointmentEvents,
				BindingKey:   constants.RKAppointmentFailed,
				NoWait:       false,
				Args:         nil,
			},
			{
				QueueName:    constants.QueueAppointmentSucceded,
				ExchangeName: constants.ExchangeAppointmentEvents,
				BindingKey:   constants.RKAppointmentSucceded,
				NoWait:       false,
				Args:         nil,
			},
			{
				QueueName:    constants.QueueAppointmentCancelled,
				ExchangeName: constants.ExchangeAppointmentEvents,
				BindingKey:   constants.RKAppointmentCancelled,
				NoWait:       false,
				Args:         nil,
			},
		},
	}

	lavinMq, err := NewLavinMq()
	if err != nil {
		return nil, err
	}

	schemaErr, err := SetUpQueuesExchangesBinding(lavinMq.Conn, setupData)
	if err != nil || schemaErr != nil {
		return nil, err
	}

	//here listen to amqp to listen to any connection drops
	amqpChan := lavinMq.Conn.NotifyClose(make(chan *amqp091.Error, 1))

	//here we try to listen to conn closer events to know why the connection closed
	go func() {
		select {
		case <-ctx.Done():
			{
				fmt.Println("graceful shutdown request received in rabbitmq")
			}
		case err := <-amqpChan:
			{
				if err == nil {
					fmt.Println("lavinmq channel closing event received in lavinmq package setup fn")
				} else {
					fmt.Println("lavinmq  connection closed with unexpected error ", err.Reason)
				}
			}

		}
	}()

	//here launch a go routine that listens to context and if context.Done happens it closes connection of lavinmq
	go CloseLavinMqConnection(ctx, lavinMq.Conn)

	fmt.Println("LavinMq Setup Complete", lavinMq.Publish)
	return lavinMq, nil
}
