package pg

import (
	"context"
	"errors"
	"fdelivery_payment/internal/payment"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var _ payment.ChargeRepo = (*ChargeRepo)(nil)

type ChargeRepo struct {
	pool   *pgxpool.Pool
	logger *slog.Logger
}

func NewChargeRepo(pool *pgxpool.Pool, logger *slog.Logger) *ChargeRepo {
	return &ChargeRepo{pool: pool, logger: logger}
}

func (r *ChargeRepo) InsertPending(ctx context.Context, orderID uuid.UUID, amount int64, now time.Time) error {
	query := `
	INSERT INTO payment.charges (order_id, amount, status, created_at, updated_at)
	VALUES ($1, $2, 'pending', $3, $3)`

	_, err := r.pool.Exec(ctx, query, orderID, amount, now)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			if pgErr.Code == "23505" {
				switch pgErr.ConstraintName {
				case "charges_pkey":
					return payment.ErrChargeConstraintPKEY

				case "charges_transaction_id_key":
					return payment.ErrChargeConstraintTxnKey

				default:
					r.logger.Error("CRITICAL: unknown unique constraint violated", "error", err, "constraint", pgErr.ConstraintName)
					return fmt.Errorf("failed to insert pending: %w", err)
				}
			}

			if pgErr.Code == "23514" {
				switch pgErr.ConstraintName {
				case "ck_charges_amount_positive":
					r.logger.Error("CRITICAL: ck_charges_amount_positive constraint violated", "error", err)
					return fmt.Errorf("failed to insert pending: %w", err)

				case "ck_charge_status":
					r.logger.Error("CRITICAL: ck_charge_status constraint violated", "error", err)
					return fmt.Errorf("failed to insert pending: %w", err)

				case "charges_txn_consistency":
					r.logger.Error("CRITICAL: charges_txn_consistency violated", "error", err)
					return fmt.Errorf("failed to insert pending: %w", err)

				default:
					r.logger.Error("CRITICAL: unknown constraint violated", "error", err, "constraint", pgErr.ConstraintName)
					return fmt.Errorf("failed to insert pending: %w", err)
				}
			}
		}

		return fmt.Errorf("failed to insert pending: %w", err)
	}

	return nil
}

func (r *ChargeRepo) GetByOrderID(ctx context.Context, orderID uuid.UUID) (*payment.Charge, error) {
	query := `SELECT order_id, transaction_id, amount, status, created_at, updated_at
	FROM payment.charges
	WHERE order_id=$1`

	var charge struct {
		orderID       uuid.UUID
		transactionID *string
		amount        int64
		status        payment.Status
		createdAt     time.Time
		updatedAt     time.Time
	}

	err := r.pool.QueryRow(ctx, query, orderID).Scan(
		&charge.orderID,
		&charge.transactionID,
		&charge.amount,
		&charge.status,
		&charge.createdAt,
		&charge.updatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, payment.ErrChargeNotFound
		}

		return nil, fmt.Errorf("failed to get charge by id: %w", err)
	}

	txn := ""
	if charge.transactionID != nil {
		txn = *charge.transactionID
	}

	restore, err := payment.Restore(charge.orderID, charge.amount, txn, charge.status, charge.createdAt, charge.updatedAt)
	if err != nil {
		return nil, fmt.Errorf("failed to restore charge: %w", err)
	}

	return restore, nil
}

func (r *ChargeRepo) Finalize(ctx context.Context, q payment.Querier, status payment.Status, orderID uuid.UUID, txnID *string, now time.Time) error {
	query := `
	UPDATE payment.charges
	SET status=$2, transaction_id=$3,updated_at=$4
	WHERE order_id=$1 AND status='pending'`

	pgTag, err := q.Exec(ctx, query, orderID, status, txnID, now)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			if pgErr.Code == "23505" {
				switch pgErr.ConstraintName {
				case "charges_transaction_id_key":
					return payment.ErrChargeConstraintTxnKey

				default:
					r.logger.Error("CRITICAL: unknown constraint violated", "error", err, "constraint", pgErr.ConstraintName)
					return fmt.Errorf("failed to finalize charge: %w", err)
				}
			}

			if pgErr.Code == "23514" {
				switch pgErr.ConstraintName {
				case "charges_time_order":
					r.logger.Error("CRITICAL: charges_time_order constraint violated", "error", err)
					return fmt.Errorf("failed to finalize charge: %w", err)

				case "charges_txn_consistency":
					r.logger.Error("CRITICAL: charges_txn_consistency violated", "error", err)
					return fmt.Errorf("failed to finalize charge: %w", err)

				default:
					r.logger.Error("CRITICAL: unknown constraint violated", "error", err, "constraint", pgErr.ConstraintName)
					return fmt.Errorf("failed to finalize charge: %w", err)
				}
			}
		}

		return fmt.Errorf("failed to finalize charge: %w", err)
	}

	if pgTag.RowsAffected() == 0 {
		return payment.ErrChargeNotPending
	}

	return nil
}
