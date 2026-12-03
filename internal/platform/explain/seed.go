package explain

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// DefaultSeedRows adalah jumlah baris minimum pada tabel uji utama.
	DefaultSeedRows = 100_000
	// IdempotencySeedRows menjaga tabel kecil tetap di bawah ambang Seq Scan.
	IdempotencySeedRows = 10
)

var (
	mainTenantID      = uuid.MustParse("01900000-0000-7000-8000-000000000001")
	lineItemProductID = uuid.MustParse("01900002-0000-7000-8000-000000000001")
)

// MainTenantID adalah Tenant dengan porsi baris terbesar pada seed.
func MainTenantID() uuid.UUID { return mainTenantID }

// OrderID mengembalikan UUID deterministik untuk baris order ke-i (1-based).
func OrderID(i int) uuid.UUID {
	return uuid.MustParse(fmt.Sprintf("01900000-0000-7000-8000-%012d", i))
}

// TenantID mengembalikan UUID deterministik untuk Tenant ke-i.
func TenantID(i int) uuid.UUID {
	return uuid.MustParse(fmt.Sprintf("01900001-0000-7000-8000-%012d", i))
}

// SeedOptions mengatur volume data gate. Nilai Rows dapat dinaikkan, tetapi
// tidak boleh di bawah DefaultSeedRows agar planner menghadapi volume nyata.
type SeedOptions struct {
	Rows int
}

// Seed mengosongkan tabel uji, mengisi data deterministik, lalu menjalankan
// ANALYZE. Seed bersifat destruktif dan hanya untuk database gate sekali pakai.
func Seed(ctx context.Context, pool *pgxpool.Pool, opts SeedOptions) error {
	rows := opts.Rows
	if rows == 0 {
		rows = DefaultSeedRows
	}
	if rows < DefaultSeedRows {
		return fmt.Errorf("explain: seed rows must be at least %d, got %d", DefaultSeedRows, rows)
	}
	if pool == nil {
		return errors.New("explain: pool is required")
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("explain seed: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()

	statements := []struct {
		sql  string
		args []any
	}{
		{`TRUNCATE orders.line_items, orders.orders, platform.idempotency_keys`, nil},
		{seedOrdersSQL, []any{rows, mainTenantID}},
		{seedLineItemsSQL, []any{lineItemProductID}},
		{seedIdempotencySQL, []any{mainTenantID, IdempotencySeedRows}},
	}
	for _, statement := range statements {
		if _, err := tx.Exec(ctx, statement.sql, statement.args...); err != nil {
			return fmt.Errorf("explain seed: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("explain seed: commit: %w", err)
	}

	// ANALYZE dijalankan setelah commit agar statistik terlihat oleh EXPLAIN.
	for _, table := range []string{"orders.orders", "orders.line_items", "platform.idempotency_keys"} {
		if _, err := pool.Exec(ctx, "ANALYZE "+table); err != nil {
			return fmt.Errorf("explain seed: analyze %s: %w", table, err)
		}
	}
	return nil
}

const seedOrdersSQL = `
INSERT INTO orders.orders (id, tenant_id, status, currency, total_minor, revision, created_at, updated_at)
SELECT
    ('01900000-0000-7000-8000-' || lpad(i::text, 12, '0'))::uuid,
    CASE
        WHEN i % 20 = 0 THEN $2::uuid
        ELSE ('01900001-0000-7000-8000-' || lpad((i % 200)::text, 12, '0'))::uuid
    END,
    'draft',
    'IDR',
    i::bigint,
    1,
    now(),
    now()
FROM generate_series(1, $1::int) AS i`

const seedLineItemsSQL = `
INSERT INTO orders.line_items (order_id, product_id, quantity, unit_price_minor)
SELECT id, $1::uuid, 1, 1000
FROM orders.orders`

const seedIdempotencySQL = `
INSERT INTO platform.idempotency_keys (tenant_id, idempotency_key, request_fingerprint, state, expires_at)
SELECT $1::uuid, 'seed-key-' || i, 'seed-fp-' || i, 'completed', now() + interval '1 hour'
FROM generate_series(1, $2::int) AS i`
