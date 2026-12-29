-- +goose Up

ALTER TABLE payment.charges
    ADD CONSTRAINT charges_txn_consistency CHECK (
        (status = 'succeeded' AND transaction_id IS NOT NULL) OR
        (status IN ('pending', 'failed') AND transaction_id IS NULL)
    ),
    ADD CONSTRAINT charges_time_order CHECK (updated_at >= created_at);
    