package payment_test

import (
	"context"
	"encoding/json"
	"fdelivery_payment/internal/payment"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testEnv struct {
	svc    *payment.PaymentService
	repo   *fakeRepo
	gw     *fakeGateway
	outbox *fakeOutbox
	pub    *fakePublisher
	ctx    context.Context
}

func newEnv(t *testing.T) *testEnv {
	t.Helper()

	repo := NewFakeRepo()
	gw := newFakeGateway()
	txm := &fakeTx{}
	outbox := &fakeOutbox{}
	pub := &fakePublisher{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	svc := payment.NewPaymentService(repo, gw, txm, outbox, pub, logger)
	return &testEnv{
		svc:    svc,
		repo:   repo,
		gw:     gw,
		outbox: outbox,
		pub:    pub,
		ctx:    context.Background(),
	}
}

func TestServiceHappyPath(t *testing.T) {
	t.Parallel()

	env := newEnv(t)
	orderID := uuid.New()
	amount := int64(100)

	txnID, err := env.svc.Charge(env.ctx, orderID, amount)

	require.NoError(t, err)
	require.NotEmpty(t, txnID)
	require.Equal(t, "auth_1", txnID)
	assert.Equal(t, 1, env.gw.authorizeCalls)

	row, ok := env.repo.fakeCharges[orderID]
	require.True(t, ok)
	assert.Equal(t, payment.StatusSucceeded, row.status)
	assert.Equal(t, "auth_1", row.txnID)

	require.Len(t, env.outbox.events, 1)
	ev := env.outbox.events[0]
	assert.Equal(t, orderID, ev.AggregateID)
	var p map[string]any
	require.NoError(t, json.Unmarshal(ev.Payload, &p))
	assert.Equal(t, "auth_1", p["transaction_id"])

	assert.Len(t, env.pub.published, 1)
}

func TestServiceDuplicate(t *testing.T) {
	t.Parallel()

	env := newEnv(t)
	orderID := uuid.New()
	amount := int64(100)

	txnID1, err1 := env.svc.Charge(env.ctx, orderID, amount)
	require.NoError(t, err1)
	require.Equal(t, "auth_1", txnID1)

	txnID2, err2 := env.svc.Charge(env.ctx, orderID, amount)
	require.NoError(t, err2)

	assert.Equal(t, txnID1, txnID2)
	assert.Equal(t, 1, env.gw.authorizeCalls)
	assert.Len(t, env.outbox.events, 1)
	assert.Len(t, env.pub.published, 1)
}

func TestServiceTimeout(t *testing.T) {
	t.Parallel()

	env := newEnv(t)
	orderID := uuid.New()
	amount := int64(100)
	env.gw.authorizeErr = context.DeadlineExceeded

	_, err := env.svc.Charge(env.ctx, orderID, amount)

	assert.ErrorIs(t, err, payment.Retryable)
	assert.Equal(t, 1, env.gw.authorizeCalls)
	row := env.repo.fakeCharges[orderID]
	assert.Equal(t, payment.StatusPending, row.status)
	assert.Empty(t, row.txnID)
	assert.Len(t, env.outbox.events, 0)
	assert.Len(t, env.pub.published, 0)
}

// гонка горутины платежки и активити charge
func TestServiceRace(t *testing.T) {
	t.Parallel()

	env := newEnv(t)
	orderID := uuid.New()
	amount := int64(100)
	goTxn := "go_txn"
	env.gw.hook = func() {
		env.repo.Finalize(env.ctx, nil, payment.StatusSucceeded, orderID, &goTxn, time.Now())
	}

	txnID, err := env.svc.Charge(env.ctx, orderID, amount)

	require.NoError(t, err)
	assert.Equal(t, "go_txn", txnID)
	assert.Equal(t, 1, env.gw.authorizeCalls)
}
