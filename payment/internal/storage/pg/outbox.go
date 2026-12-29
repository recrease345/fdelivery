package pg

import (
	"context"
	"fdelivery_payment/internal/payment"
	"fmt"
)

var _ payment.OutboxRepo = (*OutboxRepo)(nil)

type OutboxRepo struct{}

func NewOutboxRepo() *OutboxRepo {
	return &OutboxRepo{}
}

func (r *OutboxRepo) PaymentSucceeded(ctx context.Context, q payment.Querier, ev *payment.Event) error {
	query := `
	INSERT INTO payment.outbox (event_id, event_type, aggregate_id, payload, created_at)
	VALUES ($1, $2, $3, $4, $5)
	`

	_, err := q.Exec(ctx, query,
		ev.ID,
		ev.Type,
		ev.AggregateID,
		ev.Payload,
		ev.CreatedAt)
	if err != nil {
		return fmt.Errorf("failed to save outbox: %w", err)
	}

	return nil
}
