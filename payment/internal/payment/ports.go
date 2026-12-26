package payment

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type ChargeRepo interface {
	InsertPending(ctx context.Context, orderID uuid.UUID, amount int64, now time.Time) error
	GetByOrderID(ctx context.Context, orderID uuid.UUID) (Charge, error)
	Finalize(ctx context.Context, q Querier, orderID uuid.UUID, txnID *string, now time.Time) error
}

type PaymentGateway interface {
	Authorize(ctx context.Context, key string, amount int64) (string, error)
	GetTransaction(ctx context.Context, key string) (TxnStatus, string, error)
}
