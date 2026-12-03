-- Kegagalan parse SQL dilaporkan dengan nama berkas, baris, dan aturan parse-error.
SELECT id
FROM orders.orders
WHERE AND tenant_id = $1;
