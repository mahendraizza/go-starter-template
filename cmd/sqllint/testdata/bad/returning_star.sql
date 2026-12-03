-- RETURNING * dan RETURNING alias.* harus ditolak.
INSERT INTO orders.orders (id, tenant_id, status, currency, total_minor, revision)
VALUES ($1, $2, 'draft', 'IDR', 0, 1)
RETURNING *;

UPDATE orders.orders AS o
SET status = 'placed'
WHERE o.tenant_id = $1 AND o.id = $2
RETURNING o.*;

DELETE FROM orders.line_items
WHERE order_id = $1
RETURNING *;
