package payment

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrChargeConstraintPKEY   = errors.New("charge constraint pkey")
	ErrChargeConstraintTxnKey = errors.New("charge constraint txn key")
	ErrChargeNotFound         = errors.New("charge not found")
	ErrChargeNotPending       = errors.New("charge not pending")
)

type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type ChargeRepo interface {
	InsertPending(ctx context.Context, orderID uuid.UUID, amount int64, now time.Time) error
	GetByOrderID(ctx context.Context, orderID uuid.UUID) (*Charge, error)
	Finalize(ctx context.Context, q Querier, status Status, orderID uuid.UUID, txnID *string, now time.Time) error
}

type PaymentGateway interface {
	Authorize(ctx context.Context, key string, amount int64) (string, error)
	GetTransaction(ctx context.Context, key string) (TxnStatus, string, error)
}

type TxManager interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context, q Querier) error) error
}

type OutboxRepo interface {
	PaymentSucceeded(ctx context.Context, q Querier, ev *Event) error
}

type EventPublisher interface {
	Publish(ctx context.Context, ev Event) error
}
