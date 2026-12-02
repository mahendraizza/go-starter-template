-- +goose Up
CREATE SCHEMA IF NOT EXISTS platform;

CREATE TABLE platform.idempotency_keys (
    tenant_id           uuid        NOT NULL,
    idempotency_key     text        NOT NULL,
    request_fingerprint text        NOT NULL,
    state               text        NOT NULL CHECK (state IN ('in_flight', 'completed')),
    response_status     integer,
    response_headers    jsonb,
    response_body       bytea,
    expires_at          timestamptz NOT NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, idempotency_key)
);

CREATE INDEX idempotency_keys_expires_at_idx ON platform.idempotency_keys (expires_at);

-- +goose Down
DROP TABLE IF EXISTS platform.idempotency_keys;
DROP SCHEMA IF EXISTS platform;
