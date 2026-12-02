-- name: CreateOrder :one
INSERT INTO orders.orders (
    id, tenant_id, status, currency, total_minor, revision, created_at, updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING id, tenant_id, status, currency, total_minor, revision, created_at, updated_at;

-- name: GetOrder :one
SELECT id, tenant_id, status, currency, total_minor, revision, created_at, updated_at
FROM orders.orders
WHERE tenant_id = $1 AND id = $2;

-- name: ListOrdersFirstPage :many
SELECT id, tenant_id, status, currency, total_minor, revision, created_at, updated_at
FROM orders.orders
WHERE tenant_id = $1
ORDER BY id DESC
LIMIT $2;

-- name: ListOrdersAfter :many
SELECT id, tenant_id, status, currency, total_minor, revision, created_at, updated_at
FROM orders.orders
WHERE tenant_id = $1 AND id < $2
ORDER BY id DESC
LIMIT $3;

-- name: UpdateOrderState :one
UPDATE orders.orders
SET status = $3,
    total_minor = $4,
    revision = revision + 1,
    updated_at = now()
WHERE tenant_id = $1 AND id = $2 AND revision = $5
RETURNING id, tenant_id, status, currency, total_minor, revision, created_at, updated_at;

-- name: DeleteLineItems :exec
DELETE FROM orders.line_items
WHERE order_id = $1;

-- name: InsertLineItem :exec
INSERT INTO orders.line_items (order_id, product_id, quantity, unit_price_minor)
VALUES ($1, $2, $3, $4);

-- name: ListLineItems :many
SELECT order_id, product_id, quantity, unit_price_minor
FROM orders.line_items
WHERE order_id = $1
ORDER BY product_id;

-- name: ListLineItemsByOrderIDs :many
SELECT order_id, product_id, quantity, unit_price_minor
FROM orders.line_items
WHERE order_id = ANY($1::uuid[])
ORDER BY order_id, product_id;
