-- +goose Up
CREATE TABLE IF NOT EXISTS orders.idempotency_keys (
    key TEXT PRIMARY KEY,
    order_id UUID NOT NULL,
    response_body TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL 
);

CREATE INDEX idx_idempotency_keys_created_at ON orders.idempotency_keys(created_at);