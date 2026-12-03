-- SELECT * di dalam CTE serta FuncCall selain count harus ditolak.
WITH recent AS (
    /* komentar blok di dalam CTE */
    SELECT *
    FROM orders.orders AS o
    WHERE o.tenant_id = $1
)
SELECT r.id
FROM recent AS r;

SELECT row_to_json(o.*) AS payload
FROM orders.orders AS o
WHERE o.tenant_id = $1;

SELECT custom_agg(*) AS agg_val
FROM orders.orders AS o
WHERE o.tenant_id = $1;
