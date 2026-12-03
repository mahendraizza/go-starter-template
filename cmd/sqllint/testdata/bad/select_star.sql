-- SELECT * dengan komentar inline dan alias tabel harus ditolak pada baris 3.
-- Komentar pembuka
SELECT /* inline */ * FROM orders.orders AS o WHERE o.tenant_id = $1;
