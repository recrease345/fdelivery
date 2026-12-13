package payment

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrInvalidOrderID = errors.New("invalid order id")
	ErrInvalidAmount  = errors.New("invalid amount")
	ErrInvalidStatus  = errors.New("invalid status")
	ErrEmptyTxnID     = errors.New("empty transaction id")
	ErrNonEmptyTxnID  = errors.New("non empty transaction id")
	ErrInvalidTime    = errors.New("invalid time")
)

type Charge struct {
	orderID       uuid.UUID
	amount        int64
	status        Status
	transactionID string
	createdAt     time.Time
	updatedAt     time.Time
}

func NewCharge(orderID uuid.UUID, amount int64, now time.Time) (*Charge, error) {
	if orderID == uuid.Nil {
		return nil, ErrInvalidOrderID
	}

	if amount <= 0 {
		return nil, ErrInvalidAmount
	}

	if now.IsZero() {
		return nil, ErrInvalidTime
	}

	return &Charge{
		orderID:       orderID,
		amount:        amount,
		status:        StatusPending,
		transactionID: "",
		createdAt:     now,
		updatedAt:     now,
	}, nil
}

func Restore(orderID uuid.UUID, amount int64, transactionID string, status Status, createdAt time.Time, updatedAt time.Time) (*Charge, error) {
	switch status {
	case StatusFailed, StatusPending, StatusSucceeded:
	default:
		return nil, ErrInvalidStatus
	}

	if status == StatusSucceeded {
		if transactionID == "" {
			return nil, ErrEmptyTxnID
		}
	}

	if status == StatusPending || status == StatusFailed {
		if transactionID != "" {
			return nil, ErrNonEmptyTxnID
		}
	}

	return &Charge{
		orderID:       orderID,
		amount:        amount,
		status:        status,
		transactionID: transactionID,
		createdAt:     createdAt,
		updatedAt:     updatedAt,
	}, nil
}

func (c *Charge) Failed(now time.Time) error {
	return c.transitTo(StatusFailed, now)
}

func (c *Charge) Succeed(now time.Time, txnID string) error {
	if txnID == "" {
		return ErrEmptyTxnID
	}

	if err := c.transitTo(StatusSucceeded, now); err != nil {
		return err
	}

	c.transactionID = txnID
	return nil
}

// getters
func (c *Charge) OrderID() uuid.UUID {
	return c.orderID
}

func (c *Charge) Amount() int64 {
	return c.amount
}

func (c *Charge) Status() Status {
	return c.status
}

func (c *Charge) TransactionID() string {
	return c.transactionID
}

func (c *Charge) CreatedAt() time.Time {
	return c.createdAt
}

func (c *Charge) UpdatedAt() time.Time {
	return c.updatedAt
}
