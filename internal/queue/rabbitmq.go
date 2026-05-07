package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	amqp "github.com/rabbitmq/amqp091-go"

	"bank-rendra-capstone/internal/model"
)

type RabbitClient struct {
	conn  *amqp.Connection
	url   string
	queue string
}

func NewRabbitClient(url, queueName string) (*RabbitClient, error) {
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("connect rabbitmq: %w", err)
	}

	client := &RabbitClient{conn: conn, url: url, queue: queueName}
	if err := client.ensureQueue(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return client, nil
}

func (r *RabbitClient) ensureQueue() error {
	ch, err := r.conn.Channel()
	if err != nil {
		return fmt.Errorf("open channel: %w", err)
	}
	defer ch.Close()

	_, err = ch.QueueDeclare(
		r.queue,
		true,
		false,
		false,
		false,
		nil,
	)
	if err != nil {
		return fmt.Errorf("declare queue: %w", err)
	}

	return nil
}

func (r *RabbitClient) Close() error {
	return r.conn.Close()
}

func (r *RabbitClient) Publish(ctx context.Context, message model.QueueTransactionMessage) error {
	ch, err := r.conn.Channel()
	if err != nil {
		return fmt.Errorf("open channel: %w", err)
	}
	defer ch.Close()

	payload, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("marshal message: %w", err)
	}

	return ch.PublishWithContext(
		ctx,
		"",
		r.queue,
		false,
		false,
		amqp.Publishing{
			ContentType: "application/json",
			Body:        payload,
		},
	)
}

func (r *RabbitClient) QueueDepth() (int, error) {
	ch, err := r.conn.Channel()
	if err != nil {
		return 0, fmt.Errorf("open channel: %w", err)
	}
	defer ch.Close()

	state, err := ch.QueueInspect(r.queue)
	if err != nil {
		return 0, fmt.Errorf("inspect queue: %w", err)
	}

	return state.Messages, nil
}

func (r *RabbitClient) Consume(ctx context.Context, concurrency int, handler func(context.Context, model.QueueTransactionMessage) error) error {
	if concurrency <= 0 {
		concurrency = 1
	}

	ch, err := r.conn.Channel()
	if err != nil {
		return fmt.Errorf("open channel: %w", err)
	}

	if err := ch.Qos(concurrency*2, 0, false); err != nil {
		_ = ch.Close()
		return fmt.Errorf("set qos: %w", err)
	}

	deliveries, err := ch.Consume(
		r.queue,
		"",
		false,
		false,
		false,
		false,
		nil,
	)
	if err != nil {
		_ = ch.Close()
		return fmt.Errorf("consume queue: %w", err)
	}

	jobs := make(chan amqp.Delivery)
	var wg sync.WaitGroup

	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for d := range jobs {
				var msg model.QueueTransactionMessage
				if err := json.Unmarshal(d.Body, &msg); err != nil {
					_ = d.Nack(false, false)
					continue
				}

				err := handler(ctx, msg)
				if err != nil {
					_ = d.Nack(false, true)
					continue
				}
				_ = d.Ack(false)
			}
		}()
	}

	for {
		select {
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			_ = ch.Close()
			return nil
		case d, ok := <-deliveries:
			if !ok {
				close(jobs)
				wg.Wait()
				_ = ch.Close()
				return fmt.Errorf("rabbitmq delivery channel closed")
			}
			jobs <- d
		}
	}
}
