package order

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

var ErrEmptyKey = errors.New("empty idempotency key")

type Service struct {
	orders   OrderRepository
	keys     IdempotencyRepository
	outbox   OutboxRepository
	txRunner TxRunner
	pub      EventPublisher
	log      *slog.Logger
}

func NewService(orders OrderRepository,
	keys IdempotencyRepository,
	outbox OutboxRepository,
	txRunner TxRunner,
	pub EventPublisher,
	log *slog.Logger,
) *Service {
	return &Service{
		orders:   orders,
		keys:     keys,
		outbox:   outbox,
		txRunner: txRunner,
		pub:      pub,
		log:      log,
	}
}

type CreateCommand struct {
	UserID, RestaurantID uuid.UUID
	Items                []Item
	DeliveryAddress      string
	IdempotencyKey       string
}

type CreateResult struct {
	OrderID      uuid.UUID
	ResponseBody json.RawMessage
	Replay       bool
}

func (s *Service) Create(ctx context.Context, cmd CreateCommand) (*CreateResult, error) {
	if cmd.IdempotencyKey == "" {
		return nil, ErrEmptyKey
	}

	now := time.Now()

	o, err := NewOrder(cmd.UserID, cmd.RestaurantID, cmd.Items, cmd.DeliveryAddress, now)
	if err != nil {
		return nil, fmt.Errorf("failed to create order: %w", err)
	}

	responseBody, err := json.Marshal(map[string]any{
		"order_id": o.id,
		"status":   o.status,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to marshal response body: %w", err)
	}

	payload, err := json.Marshal(map[string]any{
		"order_id":      o.id,
		"user_id":       o.userID,
		"restaurant_id": o.restaurantID,
		"total_price":   o.totalPrice,
		"status":        o.status,
		"created_at":    o.createdAt,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to marshal event payload: %w", err)
	}

	event, err := NewEvent(uuid.New(), EventOrderCreated, o.id, payload, now)
	if err != nil {
		return nil, fmt.Errorf("failed to create event: %w", err)
	}

	err = s.txRunner.WithinTx(ctx, func(ctx context.Context, q Querier) error {
		if err := s.keys.Save(ctx, q, cmd.IdempotencyKey, o.id, responseBody, now); err != nil {
			return fmt.Errorf("failed to save idempotency key: %w", err)
		}

		if err := s.orders.Save(ctx, q, o); err != nil {
			return fmt.Errorf("failed to save order: %w", err)
		}

		if err := s.outbox.Save(ctx, q, *event); err != nil {
			return fmt.Errorf("failed to save outbox: %w", err)
		}

		return nil
	})
	if err != nil {
		if errors.Is(err, ErrDuplicateIdempotencyKey) {
			orderId, replayResponseBody, err := s.keys.GetResponse(ctx, cmd.IdempotencyKey)
			if err != nil {
				return nil, fmt.Errorf("failed to get idempotency key: %w", err)
			}

			replayEvent, err := s.outbox.GetByID(ctx, orderId, event.Type)
			if err != nil {
				if errors.Is(err, ErrEventNotFound) {
					s.log.Error("CRITICAL: failed to get replay event", "error", err, "event_id", event.ID, "aggregate_id", orderId)

					return &CreateResult{
						OrderID:      orderId,
						ResponseBody: replayResponseBody,
						Replay:       true,
					}, nil
				}

				return nil, fmt.Errorf("failed to get replay event: %w", err)
			}

			pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second*3)
			defer cancel()
			if err := s.pub.Publish(pubCtx, *replayEvent); err != nil {
				s.log.Error("failed to publish replay event", "error", err, "event_id", event.ID, "aggregate_id", orderId)
			}

			cancel()

			return &CreateResult{
				OrderID:      orderId,
				ResponseBody: replayResponseBody,
				Replay:       true,
			}, nil
		}

		return nil, fmt.Errorf("failed to create order tx: %w", err)
	}

	pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second*3)
	defer cancel()
	if err := s.pub.Publish(pubCtx, *event); err != nil {
		s.log.Error("failed to publish event", "eventType", event.Type, "event", event, "error", err)
		return &CreateResult{
			OrderID:      o.id,
			ResponseBody: responseBody,
			Replay:       false,
		}, nil
	}

	return &CreateResult{
		OrderID:      o.id,
		ResponseBody: responseBody,
		Replay:       false,
	}, nil
}

func (s *Service) Transit(ctx context.Context, id uuid.UUID, from, to Status) error {
	if !CanTransitionTo(from, to) {
		return &InvalidTransitionError{From: from, To: to}
	}

	et, ok := eventsByStatus[to]

	if !ok {
		return fmt.Errorf("%w: %s", ErrEventNotMapped, to)
	}

	now := time.Now()

	payload, err := json.Marshal(map[string]any{
		"order_id":    id,
		"from":        from,
		"to":          to,
		"occurred_at": now,
	})
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	event, err := NewEvent(uuid.New(), et, id, payload, now)
	if err != nil {
		return fmt.Errorf("failed to create event: %w", err)
	}

	return s.txRunner.WithinTx(ctx, func(ctx context.Context, q Querier) error {
		if err := s.orders.UpdateStatus(ctx, q, id, from, to); err != nil {
			return fmt.Errorf("failed to update status: %w", err)
		}

		if err := s.outbox.Save(ctx, q, *event); err != nil {
			return fmt.Errorf("failed to save  outbox: %w", err)
		}

		return nil
	})
}

func (s *Service) Cancel(ctx context.Context, id, userID uuid.UUID) (Compensation, error) {
	o, err := s.Get(ctx, id, userID)
	if err != nil {
		return CompUnset, fmt.Errorf("failed to get order: %w", err)
	}

	from := o.Status()

	comp, err := o.cancel()
	if err != nil {
		return CompUnset, err
	}

	if err := s.Transit(ctx, id, from, o.Status()); err != nil {
		return CompUnset, fmt.Errorf("failed to transit order status: %w", err)
	}

	return comp, nil
}

func (s *Service) Get(ctx context.Context, id uuid.UUID, userID uuid.UUID) (*Order, error) {
	o, err := s.orders.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, ErrOrderNotFound) {
			return nil, ErrOrderNotFound
		}

		return nil, err
	}

	if o.UserID() != userID {
		return nil, ErrOrderNotFound
	}

	return o, nil
}
