package payment_test

import (
	"errors"
	"fdelivery_payment/internal/payment"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewCharge(t *testing.T) {
	t.Parallel()
	{
		_, err := payment.NewCharge(uuid.Nil, 1, time.Now())
		if !errors.Is(err, payment.ErrInvalidOrderID) {
			t.Fatalf("want ErrInvalidOrderID got %v", err)
		}
	}

	{
		_, err := payment.NewCharge(uuid.New(), 0, time.Now())
		if !errors.Is(err, payment.ErrInvalidAmount) {
			t.Fatalf("want ErrInvalidAmount got %v", err)
		}
	}

	{
		_, err := payment.NewCharge(uuid.New(), -1, time.Now())
		if !errors.Is(err, payment.ErrInvalidAmount) {
			t.Fatalf("want ErrInvalidAMount got %v", err)
		}
	}

	{
		_, err := payment.NewCharge(uuid.New(), 1, time.Time{})
		if !errors.Is(err, payment.ErrInvalidTime) {
			t.Fatalf("want ErrInvalidTime got %v", err)
		}
	}
}

func TestRestore(t *testing.T) {
	t.Parallel()

	{
		_, err := payment.Restore(uuid.New(), 1, "auth", "UnknownStatus", time.Now(), time.Now())
		if !errors.Is(err, payment.ErrInvalidStatus) {
			t.Fatalf("want ErrInvalidStatus got %v", err)
		}
	}

	{
		_, err := payment.Restore(uuid.New(), 1, "", payment.StatusSucceeded, time.Now(), time.Now())
		if !errors.Is(err, payment.ErrEmptyTxnID) {
			t.Fatalf("want ErrEmptyTxnID got %v", err)
		}
	}

	{
		id := uuid.New()
		amount := 1
		now1 := time.Date(1, time.April, 1, 1, 1, 1, 1, time.UTC)
		now2 := time.Date(2, time.August, 2, 2, 2, 2, 2, time.UTC)

		c, err := payment.NewCharge(id, int64(amount), now1)
		require.NoError(t, err)

		err = c.Succeed(now2, "auth_A")
		require.NoError(t, err)

		restore, err := payment.Restore(c.OrderID(), c.Amount(), c.TransactionID(), c.Status(), c.CreatedAt(), c.UpdatedAt())
		require.NoError(t, err)

		assert.Equal(t, c.OrderID(), restore.OrderID())
		assert.Equal(t, c.Amount(), restore.Amount())
		assert.Equal(t, c.Status(), restore.Status())
		assert.Equal(t, c.TransactionID(), restore.TransactionID())
		assert.Equal(t, c.CreatedAt(), restore.CreatedAt())
		assert.Equal(t, c.UpdatedAt(), restore.UpdatedAt())

	}
}

func TestPendingSucceed(t *testing.T) {
	t.Parallel()

	now1 := time.Date(1, time.April, 1, 1, 1, 1, 1, time.UTC)
	now2 := time.Date(2, time.August, 2, 2, 2, 2, 2, time.UTC)

	c, err := payment.NewCharge(uuid.New(), 1, now1)
	require.NoError(t, err)

	err = c.Succeed(now2, "auth_A")
	require.NoError(t, err)

	assert.Equal(t, "auth_A", c.TransactionID())
	assert.Equal(t, payment.StatusSucceeded, c.Status())
	assert.Equal(t, now2, c.UpdatedAt())
	assert.Equal(t, now1, c.CreatedAt())
}

func TestPendingFailed(t *testing.T) {
	t.Parallel()

	now1 := time.Date(1, time.April, 1, 1, 1, 1, 1, time.UTC)
	now2 := time.Date(2, time.August, 2, 2, 2, 2, 2, time.UTC)

	c, err := payment.NewCharge(uuid.New(), 1, now1)
	require.NoError(t, err)

	err = c.Failed(now2)
	require.NoError(t, err)

	assert.Equal(t, "", c.TransactionID())
	assert.Equal(t, payment.StatusFailed, c.Status())
	assert.Equal(t, now2, c.UpdatedAt())
	assert.Equal(t, now1, c.CreatedAt())
}

func TestNewChargeRejectsZeroAmount(t *testing.T) {
	t.Parallel()
	_, err := payment.NewCharge(uuid.New(), 0, time.Now())

	if !errors.Is(err, payment.ErrInvalidAmount) {
		t.Fatalf("want ErrInvalidAmount got %v", err)
	}
}

func TestFailedChargeCannotBeSucceeded(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	now1 := time.Date(1, time.April, 1, 1, 1, 1, 1, time.UTC)

	c, err := payment.NewCharge(id, 100, now1)
	require.NoError(t, err)

	err = c.Failed(now1)
	require.NoError(t, err)

	now2 := time.Date(2, time.August, 2, 2, 2, 2, 2, time.UTC)
	err = c.Succeed(now2, "auth_txn_2")

	var it *payment.InvalidTransition

	require.ErrorAs(t, err, &it)

	assert.Equal(t, payment.StatusFailed, it.From)
	assert.Equal(t, payment.StatusSucceeded, it.To)
	assert.Equal(t, "", c.TransactionID())
	assert.Equal(t, payment.StatusFailed, c.Status())
	assert.Equal(t, now1, c.UpdatedAt())
}

func TestSucceededChargeCannotBeFailed(t *testing.T) {
	t.Parallel()

	now1 := time.Date(1, time.April, 1, 1, 1, 1, 1, time.UTC)
	now2 := time.Date(2, time.August, 2, 2, 2, 2, 2, time.UTC)
	now3 := time.Date(3, time.December, 3, 3, 3, 3, 3, time.UTC)

	c, err := payment.NewCharge(uuid.New(), 1, now1)
	require.NoError(t, err)

	err = c.Succeed(now2, "auth_A")
	require.NoError(t, err)

	err = c.Failed(now3)

	var it *payment.InvalidTransition
	require.ErrorAs(t, err, &it)

	assert.Equal(t, payment.StatusSucceeded, it.From)
	assert.Equal(t, payment.StatusFailed, it.To)
	assert.Equal(t, payment.StatusSucceeded, c.Status())
	assert.Equal(t, now2, c.UpdatedAt())
	assert.Equal(t, now1, c.CreatedAt())
	assert.Equal(t, "auth_A", c.TransactionID())
}

func TestDuplicateSucceedKeepsOriginalTxnID(t *testing.T) {
	t.Parallel()

	now1 := time.Date(1, time.April, 1, 1, 1, 1, 1, time.UTC)
	now2 := time.Date(2, time.August, 2, 2, 2, 2, 2, time.UTC)
	now3 := time.Date(3, time.December, 3, 3, 3, 3, 3, time.UTC)

	c, err := payment.NewCharge(uuid.New(), 100, now1)
	require.NoError(t, err)

	err = c.Succeed(now2, "auth_A")
	require.NoError(t, err)

	err = c.Succeed(now3, "auth_B")

	var it *payment.InvalidTransition

	require.ErrorAs(t, err, &it)
	assert.Equal(t, "auth_A", c.TransactionID())
	assert.Equal(t, payment.StatusSucceeded, c.Status())
	assert.Equal(t, now2, c.UpdatedAt())
	assert.Equal(t, now1, c.CreatedAt())
}
