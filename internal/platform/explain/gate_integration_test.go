//go:build integration

package explain_test

import (
	"os"
	"testing"

	"github.com/mahendraizza/go-service-starter/internal/platform/db/dbtest"
	"github.com/mahendraizza/go-service-starter/internal/platform/explain"
)

var testDB *dbtest.Harness

func TestMain(m *testing.M) {
	os.Exit(dbtest.RunMain(m, &testDB))
}

func TestSeededGateClassifiesPlansAgainstRealRowCounts(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	t.Parallel()

	ctx := t.Context()
	pool := testDB.NewPool(t)
	if err := explain.Seed(ctx, pool, explain.SeedOptions{Rows: explain.DefaultSeedRows}); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	wantCounts := []struct {
		table string
		want  int
	}{
		{"orders.orders", explain.DefaultSeedRows},
		{"orders.line_items", explain.DefaultSeedRows},
		{"platform.idempotency_keys", explain.IdempotencySeedRows},
	}
	for _, tc := range wantCounts {
		var got int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+tc.table).Scan(&got); err != nil {
			t.Fatalf("count %s: %v", tc.table, err)
		}
		if got != tc.want {
			t.Fatalf("%s rows = %d, want %d", tc.table, got, tc.want)
		}
	}

	sizer := explain.NewPostgresSizer(pool)
	estimatedRows, err := sizer.TableRows(ctx, "orders", "orders")
	if err != nil {
		t.Fatalf("TableRows: %v", err)
	}
	if estimatedRows <= explain.DefaultSeqScanThreshold {
		t.Fatalf("orders.orders reltuples = %d, want > %d after ANALYZE", estimatedRows, explain.DefaultSeqScanThreshold)
	}

	cases := []struct {
		name string
		sql  string
		args []any
		want explain.Status
	}{
		{
			name: "unindexed-root-seq-scan",
			sql:  "SELECT id FROM orders.orders WHERE total_minor = $1 LIMIT 10",
			args: []any{int64(42)},
			want: explain.StatusFailed,
		},
		{
			// MATERIALIZED mencegah CTE di-inline, sehingga Seq Scan hanya
			// terlihat bila walker menelusuri Plans di bawah node anak.
			name: "nested-cte-seq-scan",
			sql:  "WITH scanned AS MATERIALIZED (SELECT id FROM orders.orders WHERE total_minor = $1) SELECT count(*) FROM scanned",
			args: []any{int64(42)},
			want: explain.StatusFailed,
		},
		{
			name: "small-table-seq-scan",
			sql:  "SELECT idempotency_key FROM platform.idempotency_keys WHERE request_fingerprint = $1",
			args: []any{"seed-fp-1"},
			want: explain.StatusOK,
		},
		{
			name: "annotated-unindexed-seq-scan",
			sql:  "/* @sqllint-allow-seq-scan */ SELECT id FROM orders.orders WHERE total_minor = $1 LIMIT 10",
			args: []any{int64(42)},
			want: explain.StatusAllowed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result, err := explain.RunCase(ctx, pool, sizer, explain.Case{Name: tc.name, SQL: tc.sql, Args: tc.args}, explain.DefaultSeqScanThreshold)
			if err != nil {
				t.Fatalf("RunCase: %v", err)
			}
			if result.Status != tc.want {
				t.Fatalf("status = %q, want %q (large seq scans: %+v)", result.Status, tc.want, result.LargeSeqScans)
			}
			if tc.want == explain.StatusOK {
				return
			}
			if len(result.LargeSeqScans) == 0 {
				t.Fatalf("expected at least one large Seq Scan to be recorded")
			}
			if got := result.LargeSeqScans[0]; got.Relation != "orders" || got.Rows <= explain.DefaultSeqScanThreshold {
				t.Fatalf("large seq scan = %+v, want orders.orders above threshold", got)
			}
			if got := result.Annotated; got != (tc.want == explain.StatusAllowed) {
				t.Fatalf("Annotated = %t, want %t", got, tc.want == explain.StatusAllowed)
			}
		})
	}
}
