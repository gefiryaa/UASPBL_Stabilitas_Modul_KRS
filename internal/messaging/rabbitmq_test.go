package messaging

import (
	"os"
	"testing"
)

func TestConnectRabbitMQ(t *testing.T) {
	rabbitMQURL := os.Getenv("RABBITMQ_URL")
	if rabbitMQURL == "" {
		t.Skip("RABBITMQ_URL belum tersedia")
	}

	conn, channel, err := ConnectRabbitMQ(rabbitMQURL)
	if err != nil {
		t.Fatalf("gagal koneksi RabbitMQ: %v", err)
	}

	defer conn.Close()
	defer channel.Close()

	t.Log("Berhasil terhubung ke RabbitMQ")
}
