-- SELECT a, b.* dengan alias dan komentar inline harus ditolak pada baris b.*.
SELECT
    a.id AS order_id,
    /* ambil seluruh kolom line_items secara terlarang */
    b.*
FROM orders.orders AS a
JOIN orders.line_items AS b ON a.id = b.order_id
WHERE a.tenant_id = $1;
