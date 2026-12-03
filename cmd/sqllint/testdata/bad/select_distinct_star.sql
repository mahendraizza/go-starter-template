-- SELECT DISTINCT * harus ditolak.
SELECT DISTINCT *
FROM orders.orders AS o
WHERE o.tenant_id = $1;
