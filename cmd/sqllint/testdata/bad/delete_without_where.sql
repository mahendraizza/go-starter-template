-- DELETE tanpa WHERE baik di level atas maupun di dalam WithClause harus ditolak.
DELETE FROM orders.line_items AS li;

WITH Purged AS (
    DELETE FROM platform.idempotency_keys AS ik
    RETURNING ik.idempotency_key
)
SELECT p.idempotency_key
FROM Purged AS p;
