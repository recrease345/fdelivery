-- +goose Up

CREATE TABLE payment.charges (
    order_id UUID PRIMARY KEY,
    transaction_id TEXT UNIQUE,
    amount BIGINT NOT NULL,
    status TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT ck_charge_status CHECK(status IN('pending', 'succeeded', 'failed')),
    CONSTRAINT ck_charges_succeeded_requires_transaction_id CHECK(status <> 'succeeded' OR transaction_id IS NOT NULL),
    CONSTRAINT ck_charges_amount_positive CHECK(amount > 0)
);

CREATE INDEX idx_charges_updated_at ON payment.charges(updated_at) WHERE status='pending';