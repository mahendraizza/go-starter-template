package explain_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/mahendraizza/go-service-starter/internal/platform/explain"
)

type sizerQuerier struct {
	matches int
	rows    int64
	err     error
	sql     string
	args    []any
}

func (q *sizerQuerier) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	q.sql = sql
	q.args = args
	return sizerRow{matches: q.matches, rows: q.rows, err: q.err}
}

type sizerRow struct {
	matches int
	rows    int64
	err     error
}

func (r sizerRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	*(dest[0].(*int)) = r.matches
	*(dest[1].(*int64)) = r.rows
	return nil
}

func TestPostgresSizerResolvesQualifiedRelationAndRoundsUp(t *testing.T) {
	t.Parallel()

	querier := &sizerQuerier{matches: 1, rows: 100_000}
	sizer := explain.NewPostgresSizer(querier)

	rows, err := sizer.TableRows(context.Background(), "orders", "orders")
	if err != nil {
		t.Fatalf("TableRows: %v", err)
	}
	if rows != 100_000 {
		t.Fatalf("rows = %d, want 100000", rows)
	}
	if !strings.Contains(querier.sql, "ceil(c.reltuples)") {
		t.Fatalf("query does not ceil reltuples: %s", querier.sql)
	}
	if len(querier.args) != 2 || querier.args[0] != "orders" || querier.args[1] != "orders" {
		t.Fatalf("args = %#v, want relation and schema", querier.args)
	}
}

func TestPostgresSizerFailsClosedForMissingRelation(t *testing.T) {
	t.Parallel()

	sizer := explain.NewPostgresSizer(&sizerQuerier{matches: 0})
	_, err := sizer.TableRows(context.Background(), "", "missing_table")
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("err = %v, want a not-found error", err)
	}
}

func TestPostgresSizerRejectsAmbiguousRelation(t *testing.T) {
	t.Parallel()

	sizer := explain.NewPostgresSizer(&sizerQuerier{matches: 2, rows: 100_000})
	_, err := sizer.TableRows(context.Background(), "", "orders")
	if err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("err = %v, want an ambiguous-relation error", err)
	}
}

func TestPostgresSizerFailsClosedWithoutAnalyzeStatistics(t *testing.T) {
	t.Parallel()

	sizer := explain.NewPostgresSizer(&sizerQuerier{matches: 1, rows: -1})
	_, err := sizer.TableRows(context.Background(), "orders", "orders")
	if err == nil || !strings.Contains(err.Error(), "ANALYZE") {
		t.Fatalf("err = %v, want an ANALYZE-statistics error", err)
	}
}
