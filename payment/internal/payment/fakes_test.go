package payment_test

import (
	"context"
	"fdelivery_payment/internal/payment"
	"strconv"
	"time"

	"github.com/google/uuid"
)

// фейк репозиторий
var _ payment.ChargeRepo = (*fakeRepo)(nil)

type fakeRepo struct {
	fakeCharges map[uuid.UUID]chargeRow
	insertErr   error
	finalizeErr error
	getErr      error
}

func NewFakeRepo() *fakeRepo {
	return &fakeRepo{
		fakeCharges: make(map[uuid.UUID]chargeRow),
	}
}

type chargeRow struct {
	amount               int64
	status               payment.Status
	txnID                string
	createdAt, updatedAt time.Time
}

func (r *fakeRepo) InsertPending(ctx context.Context, orderID uuid.UUID, amount int64, now time.Time) error {
	if r.insertErr != nil {
		return r.insertErr
	}

	if _, ok := r.fakeCharges[orderID]; ok {
		return payment.ErrChargeConstraintPKEY
	}

	r.fakeCharges[orderID] = chargeRow{
		amount:    amount,
		status:    payment.StatusPending,
		txnID:     "",
		createdAt: now,
		updatedAt: now,
	}

	return nil
}

func (r *fakeRepo) Finalize(ctx context.Context, q payment.Querier, status payment.Status, orderID uuid.UUID, txnID *string, now time.Time) error {
	if r.finalizeErr != nil {
		return r.finalizeErr
	}

	c, ok := r.fakeCharges[orderID]
	if !ok {
		return payment.ErrChargeNotFound
	}

	if c.status != payment.StatusPending {
		return payment.ErrChargeNotPending
	}

	c.status = status
	if txnID != nil {
		c.txnID = *txnID
	} else {
		c.txnID = ""
	}

	c.updatedAt = now
	r.fakeCharges[orderID] = c

	return nil
}

func (r *fakeRepo) GetByOrderID(ctx context.Context, orderID uuid.UUID) (*payment.Charge, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}

	c, ok := r.fakeCharges[orderID]
	if !ok {
		return nil, payment.ErrChargeNotFound
	}

	charge, err := payment.Restore(orderID, c.amount, c.txnID, c.status, c.createdAt, c.updatedAt)
	if err != nil {
		return nil, err
	}

	return charge, nil
}

// фейк гейтвей
var _ payment.PaymentGateway = (*fakeGateway)(nil)

type fakeGateway struct {
	txns           map[string]Transaction
	authorizeCalls int
	authorizeErr   error
	hook           func()
}

func newFakeGateway() *fakeGateway {
	return &fakeGateway{
		txns:           make(map[string]Transaction),
		authorizeCalls: 0,
	}
}

type Transaction struct {
	txnID  string
	status payment.TxnStatus
}

func (g *fakeGateway) Authorize(ctx context.Context, key string, amount int64) (string, error) {
	g.authorizeCalls++

	if g.authorizeErr != nil {
		return "", g.authorizeErr
	}

	txnID := "auth_" + strconv.Itoa(g.authorizeCalls)
	g.txns[key] = Transaction{
		txnID:  txnID,
		status: payment.TxnStatusAuthorized,
	}

	if g.hook != nil {
		g.hook()
	}

	return txnID, nil
}

func (g *fakeGateway) GetTransaction(ctx context.Context, key string) (payment.TxnStatus, string, error) {
	txn, ok := g.txns[key]
	if !ok {
		return payment.TxnStatusNotFound, "", nil
	}

	return txn.status, txn.txnID, nil
}

// фейк тхменеджер
var _ payment.TxManager = (*fakeTx)(nil)

type fakeTx struct{}

func (tx *fakeTx) WithinTx(ctx context.Context, fn func(ctx context.Context, q payment.Querier) error) error {
	return fn(ctx, nil)
}

// фейк оутбокс
var _ payment.OutboxRepo = (*fakeOutbox)(nil)

type fakeOutbox struct {
	events    []payment.Event
	insertErr error
}

func (r *fakeOutbox) PaymentSucceeded(ctx context.Context, q payment.Querier, ev *payment.Event) error {
	if r.insertErr != nil {
		return r.insertErr
	}

	r.events = append(r.events, *ev)
	return nil
}

// паблишер фейк

var _ payment.EventPublisher = (*fakePublisher)(nil)

type fakePublisher struct {
	published  []payment.Event
	publishErr error
}

func (p *fakePublisher) Publish(ctx context.Context, ev payment.Event) error {
	if p.publishErr != nil {
		return p.publishErr
	}

	p.published = append(p.published, ev)
	return nil
}
