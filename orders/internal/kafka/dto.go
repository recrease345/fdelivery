package kafka

import (
	"encoding/json"
	"fdelivery_orders/internal/order"
	"time"

	"github.com/google/uuid"
)

type eventEnvelope struct {
	ID          uuid.UUID       `json:"event_id"`
	AggregateID uuid.UUID       `json:"aggregate_id"`
	EventType   order.EventType `json:"event_type"`
	Payload     json.RawMessage `json:"payload"`
	OccurredAt  time.Time       `json:"occurred_at"`
}
