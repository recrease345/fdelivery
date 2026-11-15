package kafka

import (
	"context"
	"encoding/json"
	"fdelivery_orders/internal/order"
	"fmt"
	"log/slog"

	"github.com/segmentio/kafka-go"
)

type KafkaProducer struct {
	writer *kafka.Writer
	log    *slog.Logger
}

func NewKafkaProducer(brokers []string, log *slog.Logger) *KafkaProducer {
	w := &kafka.Writer{
		Addr:     kafka.TCP(brokers...),
		Topic:    TopicOrdersEvents,
		Balancer: &kafka.Hash{},
	}

	return &KafkaProducer{
		writer: w,
		log:    log,
	}
}

func (p *KafkaProducer) Publish(ctx context.Context, event order.Event) error {
	jsonMsg, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal event: %w", err)
	}

	msg := kafka.Message{
		Key:   []byte(event.AggregateID.String()),
		Value: jsonMsg,
	}

	if err := p.writer.WriteMessages(ctx, msg); err != nil {
		p.log.Error("failed to write message to kafka", "error", err)
		return fmt.Errorf("failed to write message to kafka: %w", err)
	}

	p.log.Info("Message sent to kafka", "topic", p.writer.Topic, "order_id", event.AggregateID)
	return nil
}
