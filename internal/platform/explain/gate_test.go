package explain_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/mahendraizza/go-service-starter/internal/platform/explain"
)

const (
	largeSeqScanPlan = `[{"Plan":{"Node Type":"Seq Scan","Schema":"orders","Relation Name":"orders","Alias":"o"}}]`
	smallSeqScanPlan = `[{"Plan":{"Node Type":"Seq Scan","Schema":"platform","Relation Name":"idempotency_keys","Alias":"ik"}}]`
	indexScanPlan    = `[{"Plan":{"Node Type":"Index Scan","Schema":"orders","Relation Name":"orders","Alias":"o"}}]`
)

type fakeQuerier struct {
	raw      string
	executed string
}

func (q *fakeQuerier) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	q.executed = sql
	return fakeRow{raw: q.raw}
}

type fakeRow struct {
	raw string
}

func (r fakeRow) Scan(dest ...any) error {
	*(dest[0].(*[]byte)) = []byte(r.raw)
	return nil
}

type fakeSizer map[string]int64

func (s fakeSizer) TableRows(_ context.Context, schema, relation string) (int64, error) {
	return s[schema+"."+relation], nil
}

func TestRunCaseFailsLargeSeqScanWithoutAnnotation(t *testing.T) {
	t.Parallel()

	querier := &fakeQuerier{raw: largeSeqScanPlan}
	result, err := explain.RunCase(
		context.Background(),
		querier,
		fakeSizer{"orders.orders": 100_000},
		explain.Case{Name: "unindexed", SQL: "SELECT id FROM orders.orders WHERE total_minor = $1"},
		10_000,
	)
	if err != nil {
		t.Fatalf("RunCase: %v", err)
	}
	if result.Status != explain.StatusFailed {
		t.Fatalf("status = %q, want %q", result.Status, explain.StatusFailed)
	}
	if len(result.LargeSeqScans) != 1 {
		t.Fatalf("large seq scans = %+v, want 1", result.LargeSeqScans)
	}
	if got := result.LargeSeqScans[0]; got.Rows != 100_000 || got.Relation != "orders" || got.Threshold != 10_000 {
		t.Fatalf("large seq scan = %+v, want orders.orders rows=100000 threshold=10000", got)
	}
	if !strings.HasPrefix(querier.executed, "EXPLAIN (FORMAT JSON) SELECT") {
		t.Fatalf("executed SQL = %q, want EXPLAIN (FORMAT JSON) prefix", querier.executed)
	}
}

func TestRunCaseAllowsAnnotatedSeqScan(t *testing.T) {
	t.Parallel()

	querier := &fakeQuerier{raw: largeSeqScanPlan}
	result, err := explain.RunCase(
		context.Background(),
		querier,
		fakeSizer{"orders.orders": 100_000},
		explain.Case{
			Name: "count-drafts",
			SQL:  "/* @sqllint-allow-seq-scan */ SELECT count(*) FROM orders.orders WHERE status = 'draft'",
		},
		10_000,
	)
	if err != nil {
		t.Fatalf("RunCase: %v", err)
	}
	if result.Status != explain.StatusAllowed {
		t.Fatalf("status = %q, want %q", result.Status, explain.StatusAllowed)
	}
	if len(result.LargeSeqScans) != 1 {
		t.Fatalf("large seq scans = %+v, want the allowed scan recorded", result.LargeSeqScans)
	}
}

func TestRunCaseIgnoresSmallTableSeqScan(t *testing.T) {
	t.Parallel()

	querier := &fakeQuerier{raw: smallSeqScanPlan}
	result, err := explain.RunCase(
		context.Background(),
		querier,
		fakeSizer{"platform.idempotency_keys": 10},
		explain.Case{Name: "small-table", SQL: "SELECT idempotency_key FROM platform.idempotency_keys WHERE request_fingerprint = $1"},
		10_000,
	)
	if err != nil {
		t.Fatalf("RunCase: %v", err)
	}
	if result.Status != explain.StatusOK {
		t.Fatalf("status = %q, want %q", result.Status, explain.StatusOK)
	}
	if len(result.LargeSeqScans) != 0 {
		t.Fatalf("large seq scans = %+v, want none for a small table", result.LargeSeqScans)
	}
}

func TestRunCasePassesIndexedPlan(t *testing.T) {
	t.Parallel()

	querier := &fakeQuerier{raw: indexScanPlan}
	result, err := explain.RunCase(
		context.Background(),
		querier,
		fakeSizer{"orders.orders": 100_000},
		explain.Case{Name: "indexed", SQL: "SELECT id FROM orders.orders WHERE tenant_id = $1"},
		10_000,
	)
	if err != nil {
		t.Fatalf("RunCase: %v", err)
	}
	if result.Status != explain.StatusOK {
		t.Fatalf("status = %q, want %q", result.Status, explain.StatusOK)
	}
}

func TestRunCaseTreatsThresholdAsExclusive(t *testing.T) {
	t.Parallel()

	querier := &fakeQuerier{raw: largeSeqScanPlan}
	result, err := explain.RunCase(
		context.Background(),
		querier,
		fakeSizer{"orders.orders": 10_000},
		explain.Case{Name: "boundary", SQL: "SELECT id FROM orders.orders"},
		10_000,
	)
	if err != nil {
		t.Fatalf("RunCase: %v", err)
	}
	if result.Status != explain.StatusOK {
		t.Fatalf("status = %q at the threshold boundary, want %q", result.Status, explain.StatusOK)
	}
}

func TestRunCaseDoesNotTreatStringLiteralAsAnnotation(t *testing.T) {
	t.Parallel()

	querier := &fakeQuerier{raw: largeSeqScanPlan}
	result, err := explain.RunCase(
		context.Background(),
		querier,
		fakeSizer{"orders.orders": 100_000},
		explain.Case{Name: "literal", SQL: "SELECT '@sqllint-allow-seq-scan' FROM orders.orders"},
		10_000,
	)
	if err != nil {
		t.Fatalf("RunCase: %v", err)
	}
	if result.Annotated {
		t.Fatal("annotation inside a string literal was treated as a comment")
	}
	if result.Status != explain.StatusFailed {
		t.Fatalf("status = %q, want %q; annotation must be inside a SQL comment", result.Status, explain.StatusFailed)
	}
}

func TestRunCaseDoesNotTreatDollarQuotedStringAsAnnotation(t *testing.T) {
	t.Parallel()

	querier := &fakeQuerier{raw: largeSeqScanPlan}
	result, err := explain.RunCase(
		context.Background(),
		querier,
		fakeSizer{"orders.orders": 100_000},
		explain.Case{Name: "dollar-quoted", SQL: "SELECT $tag$ /* @sqllint-allow-seq-scan */ $tag$ FROM orders.orders"},
		10_000,
	)
	if err != nil {
		t.Fatalf("RunCase: %v", err)
	}
	if result.Annotated {
		t.Fatal("annotation inside a dollar-quoted string was treated as a comment")
	}
	if result.Status != explain.StatusFailed {
		t.Fatalf("status = %q, want %q", result.Status, explain.StatusFailed)
	}
}

func TestRunCaseAcceptsAnnotationInsideLineComment(t *testing.T) {
	t.Parallel()

	querier := &fakeQuerier{raw: largeSeqScanPlan}
	result, err := explain.RunCase(
		context.Background(),
		querier,
		fakeSizer{"orders.orders": 100_000},
		explain.Case{Name: "line-comment", SQL: "-- @sqllint-allow-seq-scan\nSELECT id FROM orders.orders WHERE total_minor = $1"},
		10_000,
	)
	if err != nil {
		t.Fatalf("RunCase: %v", err)
	}
	if result.Status != explain.StatusAllowed {
		t.Fatalf("status = %q, want %q", result.Status, explain.StatusAllowed)
	}
}

func TestRunCaseAcceptsAnnotationInsideNestedBlockComment(t *testing.T) {
	t.Parallel()

	querier := &fakeQuerier{raw: largeSeqScanPlan}
	result, err := explain.RunCase(
		context.Background(),
		querier,
		fakeSizer{"orders.orders": 100_000},
		explain.Case{Name: "nested-comment", SQL: "/* outer /* inner */ @sqllint-allow-seq-scan */ SELECT id FROM orders.orders"},
		10_000,
	)
	if err != nil {
		t.Fatalf("RunCase: %v", err)
	}
	if result.Status != explain.StatusAllowed {
		t.Fatalf("status = %q, want %q", result.Status, explain.StatusAllowed)
	}
}
