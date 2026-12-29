package payment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

var (
	NonRetryable  = errors.New("non retryable")
	Retryable     = errors.New("retryable")
	DeclinedError = errors.New("declined error")
)

type PaymentService struct {
	chargeRepo     ChargeRepo
	gateway        PaymentGateway
	txManager      TxManager
	outboxRepo     OutboxRepo
	eventPublisher EventPublisher
	logger         *slog.Logger
}

func NewPaymentService(chargeRepo ChargeRepo,
	gateway PaymentGateway,
	txManager TxManager,
	outboxRepo OutboxRepo,
	eventPublisher EventPublisher,
	slog *slog.Logger,
) *PaymentService {
	return &PaymentService{
		chargeRepo:     chargeRepo,
		gateway:        gateway,
		txManager:      txManager,
		outboxRepo:     outboxRepo,
		eventPublisher: eventPublisher,
		logger:         slog,
	}
}

func (s *PaymentService) Charge(ctx context.Context, orderID uuid.UUID, amount int64) (string, error) {
	now := time.Now()

	charge, err := NewCharge(orderID, amount, now)
	if err != nil {
		return "", fmt.Errorf("%w: %w", NonRetryable, err)
	}

	key := "charge:" + charge.OrderID().String()
	if err := s.chargeRepo.InsertPending(ctx, charge.OrderID(), charge.Amount(), now); err != nil {
		if errors.Is(err, ErrChargeConstraintPKEY) {
			actualCharge, err := s.chargeRepo.GetByOrderID(ctx, charge.OrderID())
			if err != nil {
				if errors.Is(err, ErrChargeNotFound) {
					s.logger.Error("CRITICAL: charge not found but pending", "error", err, "charge", charge)
					return "", fmt.Errorf("%w: failed to insert pending: %w", Retryable, err)
				}

				return "", fmt.Errorf("%w: failed to get actual charge: %w", Retryable, err)
			}

			switch actualCharge.Status() {
			case StatusSucceeded:
				return actualCharge.TransactionID(), nil
			case StatusPending:
				return "", fmt.Errorf("%w: charge already pending", Retryable)
			case StatusFailed:
				return "", fmt.Errorf("%w: charge already failed", NonRetryable)
			default:
				s.logger.Error("unexpected charge status", "charge", actualCharge)
				return "", fmt.Errorf("%w: unexpected status", NonRetryable)
			}
		} else if errors.Is(err, ErrChargeConstraintTxnKey) {
			s.logger.Error("CRITICAL: txn key constraint violated - adapter bug", "charge", charge, "error", err)
			return "", fmt.Errorf("%w: failed to insert pending: %w", NonRetryable, err)
		}

		return "", fmt.Errorf("%w: failed to insert pending: %w", Retryable, err)
	}

	authorizeCtx, authorizeCancel := context.WithTimeout(ctx, time.Second*5)
	defer authorizeCancel()
	txnID, err := s.gateway.Authorize(authorizeCtx, key, charge.Amount())
	if err != nil {

		if errors.Is(err, DeclinedError) {
			now = time.Now()
			if err := s.txManager.WithinTx(ctx, func(ctx context.Context, q Querier) error {
				return s.chargeRepo.Finalize(ctx, q, StatusFailed, charge.OrderID(), nil, now)
			}); err != nil {
				return "", fmt.Errorf("%w: failed to finalize: %w", Retryable, err)
			}
			return "", fmt.Errorf("%w: charge declined: %w", NonRetryable, err)
		}

		return "", fmt.Errorf("%w: authorize: %v", Retryable, err)

	}

	payload, err := json.Marshal(map[string]any{
		"order_id":       charge.OrderID(),
		"transaction_id": txnID,
		"amount":         charge.Amount(),
	})
	if err != nil {
		return "", fmt.Errorf("%w: failed to marshal event payload: %w", NonRetryable, err)
	}

	now = time.Now()
	event, err := NewEvent(uuid.New(), PaymentSucceeded, charge.OrderID(), payload, now)
	if err != nil {
		return "", fmt.Errorf("%w: failed to create new event: %w", NonRetryable, err)
	}

	now = time.Now()
	err = s.txManager.WithinTx(ctx, func(ctx context.Context, q Querier) error {
		if err := s.chargeRepo.Finalize(ctx, q, StatusSucceeded, charge.OrderID(), &txnID, now); err != nil {
			return fmt.Errorf("failed to finalize charge: %w", err)
		}

		if err := s.outboxRepo.PaymentSucceeded(ctx, q, event); err != nil {
			return fmt.Errorf("failed to save outbox %s: %w", event.Type, err)
		}

		return nil
	})
	if err != nil {
		if errors.Is(err, ErrChargeNotPending) {
			actualCharge, err := s.chargeRepo.GetByOrderID(ctx, charge.OrderID())
			if err != nil {
				if errors.Is(err, ErrChargeNotFound) {
					s.logger.Error("charge already exists but not found", "charge", charge, "error", err)
					return "", fmt.Errorf("%w: charge not found: %w", Retryable, err)
				}

				return "", fmt.Errorf("%w: failed to get order: %w", Retryable, err)
			}

			switch actualCharge.Status() {
			case StatusSucceeded:
				return actualCharge.TransactionID(), nil
			case StatusFailed:
				return "", fmt.Errorf("%w: charge already failed", NonRetryable)
			case StatusPending:
				return "", fmt.Errorf("%w: concurrent charge in progress", Retryable)
			default:
				s.logger.Error("unexpected charge status", "charge", actualCharge)
				return "", fmt.Errorf("%w: unexpected status", NonRetryable)
			}

		}
		return "", fmt.Errorf("%w: failed to finalize and outbox %s: %w", Retryable, event.Type, err)
	}

	if err := s.eventPublisher.Publish(ctx, *event); err != nil {
		s.logger.Error("failed to publish event", "event", event, "error", err)
		return txnID, nil
	}

	return txnID, nil
}
