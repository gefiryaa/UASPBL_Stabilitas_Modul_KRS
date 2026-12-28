package messaging

import (
	"fmt"

	amqp "github.com/rabbitmq/amqp091-go"
)

func ConnectRabbitMQ(rabbitMQURL string) (*amqp.Connection, *amqp.Channel, error) {
	if rabbitMQURL == "" {
		return nil, nil, fmt.Errorf("RABBITMQ_URL belum dikonfigurasi")
	}

	conn, err := amqp.Dial(rabbitMQURL)
	if err != nil {
		return nil, nil, fmt.Errorf("gagal terhubung ke RabbitMQ: %w", err)
	}

	channel, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, nil, fmt.Errorf("gagal membuat RabbitMQ channel: %w", err)
	}

	return conn, channel, nil
}
