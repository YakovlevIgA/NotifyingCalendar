package rabbit

import (
	"context"
	"encoding/json"
	"third/internal/dto"
	"third/internal/logger"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type Client struct {
	conn     *amqp.Connection
	channel  *amqp.Channel
	exchange string
	queue    string
	logger   logger.Logger
}
type ClientInterface interface {
	Close()
	PublishReminder(ctx context.Context, msg dto.ReminderMessage, delay time.Duration) error
	ConsumeReminders(handler func(dto.ReminderMessage) error) error
}

func New(url, exchange, queue string, logger logger.Logger) (*Client, error) {
	conn, err := amqp.Dial(url)
	if err != nil {
		logger.Errorw("failed to connect to RabbitMQ: %v", err)
		return nil, err
	}

	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		logger.Errorw("failed to open RabbitMQ channel: %v", err)
		return nil, err
	}

	args := amqp.Table{"x-delayed-type": "direct"}
	if err := ch.ExchangeDeclare(
		exchange,
		"x-delayed-message",
		true,
		false,
		false,
		false,
		args,
	); err != nil {
		logger.Errorw("failed to declare exchange: %v", err)
		return nil, err
	}

	if _, err := ch.QueueDeclare(
		queue,
		true,
		false,
		false,
		false,
		nil,
	); err != nil {
		logger.Errorw("failed to declare queue: %v", err)
		return nil, err
	}

	if err := ch.QueueBind(queue, "", exchange, false, nil); err != nil {
		logger.Errorw("failed to bind queue: %v", err)
		return nil, err
	}

	logger.Infow("RabbitMQ ready (exchange=%s, queue=%s)", exchange, queue)

	return &Client{
		conn:     conn,
		channel:  ch,
		exchange: exchange,
		queue:    queue,
		logger:   logger,
	}, nil
}

func (c *Client) Close() {
	if c.channel != nil {
		_ = c.channel.Close()
	}
	if c.conn != nil {
		_ = c.conn.Close()
	}
	c.logger.Infow("RabbitMQ connection closed")
}

func (c *Client) PublishReminder(ctx context.Context, msg dto.ReminderMessage, delay time.Duration) error {
	body, err := json.Marshal(msg)
	if err != nil {
		c.logger.Errorw("failed to marshal reminder: %v", err)
		return err
	}

	headers := amqp.Table{}
	if delay > 0 {
		headers["x-delay"] = int32(delay.Milliseconds())
	}

	pub := amqp.Publishing{
		ContentType: "application/json",
		Body:        body,
		Timestamp:   time.Now(),
		Headers:     headers,
	}

	err = c.channel.PublishWithContext(ctx, c.exchange, "", false, false, pub)
	if err != nil {
		c.logger.Errorw("failed to publish reminder: %v", err)
		return err
	}

	c.logger.Infow(
		"Published reminder",
		"event_id", msg.EventID,
		"delay", delay,
	)
	return nil
}

func (c *Client) ConsumeReminders(handler func(dto.ReminderMessage) error) error {
	msgs, err := c.channel.Consume(c.queue, "", false, false, false, false, nil)
	if err != nil {
		c.logger.Errorw("failed to start consuming reminders: %v", err)
		return err
	}

	go func() {
		for d := range msgs {
			var msg dto.ReminderMessage
			if err := json.Unmarshal(d.Body, &msg); err != nil {
				c.logger.Errorw("failed to unmarshal reminder message: %v", err)
				_ = d.Nack(false, false)
				continue
			}

			if err := handler(msg); err != nil {
				c.logger.Errorw("failed to process reminder (event_id=%s): %v", msg.EventID, err)
				_ = d.Nack(false, true)
				continue
			}

			_ = d.Ack(false)

		}
	}()

	return nil
}
