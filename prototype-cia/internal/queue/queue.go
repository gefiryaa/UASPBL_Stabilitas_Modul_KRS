// Package queue: quorum queue per fakultas, publisher confirm, dead-letter queue.
package queue

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"krs/internal/quota"
)

func Name(prefix, fak string) string { return prefix + "." + fak }

// Declare membuat queue utama dan DLQ. Setelah 5 kali gagal, pesan pindah ke DLQ.
func Declare(ch *amqp.Channel, prefix, fak string) error {
	q := Name(prefix, fak)
	if _, err := ch.QueueDeclare(q+".dlq", true, false, false, false,
		amqp.Table{"x-queue-type": "quorum"}); err != nil {
		return err
	}
	_, err := ch.QueueDeclare(q, true, false, false, false, amqp.Table{
		"x-queue-type": "quorum", "x-delivery-limit": int32(5),
		"x-dead-letter-exchange": "", "x-dead-letter-routing-key": q + ".dlq"})
	return err
}

type Publisher struct {
	mu     sync.Mutex
	ch     *amqp.Channel
	prefix string
}

func NewPublisher(conn *amqp.Connection, prefix string) (*Publisher, error) {
	ch, err := conn.Channel()
	if err != nil {
		return nil, err
	}
	return &Publisher{ch: ch, prefix: prefix}, ch.Confirm(false)
}

// Publish baru sukses setelah broker memberi ack.
func (p *Publisher) Publish(ctx context.Context, t quota.Ticket) error {
	body, _ := json.Marshal(t)
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	p.mu.Lock()
	dc, err := p.ch.PublishWithDeferredConfirmWithContext(ctx, "", Name(p.prefix, t.Fakultas), true, false,
		amqp.Publishing{DeliveryMode: amqp.Persistent, ContentType: "application/json", Body: body})
	p.mu.Unlock()
	if err != nil {
		return err
	}
	ok, err := dc.WaitContext(ctx)
	if err == nil && !ok {
		err = errors.New("broker menolak pesan")
	}
	return err
}
