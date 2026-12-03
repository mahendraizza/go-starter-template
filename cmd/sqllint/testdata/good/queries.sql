-- Fixture kueri valid: kolom eksplisit, komentar inline, alias, count(*), CTE, dan WHERE wajib.

SELECT
    o.id AS order_id,
    /* komentar inline di antara kolom */
    o.tenant_id,
    o.total_minor * 1 AS amount_minor
FROM orders.orders AS o
WHERE o.tenant_id = $1;

SELECT
    count(*) AS total_rows,
    COUNT(*) AS upper_count,
    pg_catalog.count(*) AS qualified_count,
    COALESCE(count(*), 0) AS safe_count
FROM orders.orders AS o
WHERE o.tenant_id = $1;

WITH
    updated AS (
        UPDATE orders.orders AS o
        SET status = 'cancelled',
            updated_at = now()
        WHERE o.tenant_id = $1 AND o.id = $2
        RETURNING o.id, o.status
    ),
    purged AS (
        DELETE FROM platform.idempotency_keys AS ik
        WHERE ik.expires_at < now()
        RETURNING ik.idempotency_key
    )
SELECT u.id, p.idempotency_key
FROM updated AS u
LEFT JOIN purged AS p ON true;

INSERT INTO orders.line_items (order_id, product_id, quantity, unit_price_minor)
VALUES ($1, $2, $3, $4)
ON CONFLICT (order_id, product_id) DO UPDATE
SET quantity = EXCLUDED.quantity
RETURNING order_id, product_id, quantity, unit_price_minor;
