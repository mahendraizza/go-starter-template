package explain

import (
	"context"
	"fmt"
)

// PostgresSizer membaca `pg_class.reltuples`, yang akurat setelah ANALYZE,
// untuk menentukan ukuran tabel tanpa menjalankan COUNT(*) pada setiap scan.
type PostgresSizer struct {
	querier Querier
}

// NewPostgresSizer membuat TableSizer yang membaca katalog PostgreSQL.
func NewPostgresSizer(querier Querier) PostgresSizer {
	return PostgresSizer{querier: querier}
}

// TableRows mengembalikan jumlah baris tabel setelah ANALYZE, dibulatkan ke
// atas agar tabel yang sedikit melewati ambang tidak lolos. Relasi yang tidak
// ditemukan, ambigu, atau belum pernah dianalisis menghasilkan error (fail
// closed), bukan 0 baris.
func (s PostgresSizer) TableRows(ctx context.Context, schema, relation string) (int64, error) {
	query := `SELECT count(*)::int, COALESCE(MAX(ceil(c.reltuples)::bigint), 0)
	            FROM pg_class c
	            JOIN pg_namespace n ON n.oid = c.relnamespace
	           WHERE c.relname = $1
	             AND c.relkind IN ('r', 'p')`
	args := []any{relation}
	if schema == "" {
		query += ` AND n.nspname NOT IN ('pg_catalog', 'information_schema')`
	} else {
		query += ` AND n.nspname = $2`
		args = append(args, schema)
	}

	var (
		matches int
		rows    int64
	)
	if err := s.querier.QueryRow(ctx, query, args...).Scan(&matches, &rows); err != nil {
		return 0, fmt.Errorf("read table size %s: %w", QualifiedName(schema, relation), err)
	}

	name := QualifiedName(schema, relation)
	switch {
	case matches == 0:
		return 0, fmt.Errorf("relation %s not found in pg_class", name)
	case matches > 1:
		return 0, fmt.Errorf("relation %q is ambiguous without a schema", relation)
	case rows < 0:
		return 0, fmt.Errorf("relation %s has no ANALYZE statistics; run ANALYZE first", name)
	default:
		return rows, nil
	}
}
