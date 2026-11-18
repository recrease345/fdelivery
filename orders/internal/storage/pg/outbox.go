package pg

import (
	"context"
	"errors"
	"fdelivery_orders/internal/order"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type OutboxRepo struct {
	pool *pgxpool.Pool
}

func NewOutboxRepo(pool *pgxpool.Pool) *OutboxRepo {
	return &OutboxRepo{pool: pool}
}

func (r *OutboxRepo) Save(ctx context.Context, q order.Querier, ev order.Event) error {
	query := `INSERT INTO orders.outbox
	(event_id, event_type, aggregate_id, payload, created_at)
	VALUES ($1, $2, $3, $4, $5)`

	_, err := q.Exec(ctx, query, ev.ID, ev.Type, ev.AggregateID, ev.Payload, ev.CreatedAt)
	if err != nil {
		return fmt.Errorf("failed to save outbox: %w", err)
	}

	return nil
}

func (r *OutboxRepo) GetByID(ctx context.Context, aggregateID uuid.UUID, eventType order.EventType) (*order.Event, error) {
	query := `
	SELECT event_id, event_type, aggregate_id, payload, created_at
	FROM orders.outbox
	WHERE aggregate_id = $1 AND event_type = $2
	`

	var event order.Event

	err := r.pool.QueryRow(ctx, query, aggregateID, eventType).Scan(
		&event.ID,
		&event.Type,
		&event.AggregateID,
		&event.Payload,
		&event.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, order.ErrEventNotFound
		}

		return nil, err
	}

	return &event, nil
}
