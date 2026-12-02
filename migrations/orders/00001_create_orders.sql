-- +goose Up
CREATE SCHEMA IF NOT EXISTS orders;

CREATE TABLE orders.orders (
    id           uuid        PRIMARY KEY,
    tenant_id    uuid        NOT NULL,
    status       text        NOT NULL CHECK (status IN ('draft', 'placed', 'paid', 'fulfilled', 'cancelled')),
    currency     text        NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    total_minor  bigint      NOT NULL CHECK (total_minor >= 0),
    revision     bigint      NOT NULL DEFAULT 1 CHECK (revision > 0),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX orders_tenant_id_id_idx ON orders.orders (tenant_id, id DESC);

CREATE TABLE orders.line_items (
    order_id         uuid   NOT NULL REFERENCES orders.orders (id) ON DELETE CASCADE,
    product_id       uuid   NOT NULL,
    quantity         bigint NOT NULL CHECK (quantity > 0 AND quantity <= 1000000),
    unit_price_minor bigint NOT NULL CHECK (unit_price_minor >= 0 AND unit_price_minor <= 1000000000),
    PRIMARY KEY (order_id, product_id)
);

-- +goose Down
DROP TABLE IF EXISTS orders.line_items;
DROP TABLE IF EXISTS orders.orders;
DROP SCHEMA IF EXISTS orders;
