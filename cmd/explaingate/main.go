// Command explaingate adalah gate CI yang mengisi database dengan data seed
// bervolume realistis, menjalankan ANALYZE, lalu menelusuri seluruh pohon
// EXPLAIN (FORMAT JSON) untuk menolak Seq Scan pada tabel besar.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"syscall"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mahendraizza/go-service-starter/internal/modules/orders/adapter/out/postgres/query"
	"github.com/mahendraizza/go-service-starter/internal/platform/explain"
	"github.com/mahendraizza/go-service-starter/migrations"
)

const gateTimeout = 5 * time.Minute

var sqlcNameLine = regexp.MustCompile(`(?m)^-- name: ([A-Za-z0-9_]+) :(?:one|many|exec|execrows|execresult|copyfrom)[ \t]*$`)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("explaingate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	databaseURL := flags.String("database-url", os.Getenv("TEST_DATABASE_URL"), "PostgreSQL DSN database gate (default: TEST_DATABASE_URL)")
	seedRows := flags.Int("seed-rows", explain.DefaultSeedRows, "jumlah baris seed pada tabel uji utama")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if strings.TrimSpace(*databaseURL) == "" {
		fmt.Fprintln(stderr, "explaingate: -database-url or TEST_DATABASE_URL is required")
		return 2
	}
	if *seedRows < explain.DefaultSeedRows {
		fmt.Fprintf(stderr, "explaingate: -seed-rows must be at least %d\n", explain.DefaultSeedRows)
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, gateTimeout)
	defer cancel()

	if err := execute(ctx, *databaseURL, *seedRows, stderr); err != nil {
		fmt.Fprintf(stderr, "explaingate: %v\n", err)
		return 1
	}
	return 0
}

func execute(ctx context.Context, databaseURL string, seedRows int, out io.Writer) error {
	if _, err := migrations.Up(ctx, databaseURL); err != nil {
		return fmt.Errorf("migrate gate database: %w", err)
	}

	poolConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return fmt.Errorf("parse gate database dsn: %w", err)
	}
	poolConfig.MaxConns = 4
	poolConfig.MinConns = 0
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return fmt.Errorf("connect gate database: %w", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("ping gate database: %w", err)
	}

	if err := explain.Seed(ctx, pool, explain.SeedOptions{Rows: seedRows}); err != nil {
		return err
	}

	cases, err := defaultCases(seedRows)
	if err != nil {
		return err
	}

	fmt.Fprintf(out, "explaingate: seeded %d rows, seq-scan threshold %d\n", seedRows, explain.DefaultSeqScanThreshold)

	sizer := explain.NewPostgresSizer(pool)
	var okCount, allowCount, failCount int
	for _, testCase := range cases {
		result, err := explain.RunCase(ctx, pool, sizer, testCase, explain.DefaultSeqScanThreshold)
		if err != nil {
			return err
		}
		switch result.Status {
		case explain.StatusOK:
			okCount++
			fmt.Fprintf(out, "ok    %s\n", testCase.Name)
		case explain.StatusAllowed:
			allowCount++
			fmt.Fprintf(out, "allow %s: %s (allowed by %s)\n", testCase.Name, describeSeqScans(result.LargeSeqScans), explain.SeqScanAllowAnnotation)
		case explain.StatusFailed:
			failCount++
			fmt.Fprintf(out, "FAIL  %s: %s (threshold %d)\n", testCase.Name, describeSeqScans(result.LargeSeqScans), explain.DefaultSeqScanThreshold)
		}
	}
	fmt.Fprintf(out, "explaingate: %d ok, %d allow, %d fail\n", okCount, allowCount, failCount)
	if failCount > 0 {
		return fmt.Errorf("%d explain check(s) failed", failCount)
	}
	return nil
}

func defaultCases(seedRows int) ([]explain.Case, error) {
	queries := parseNamedQueries(query.OrdersSQL)
	mainOrder := explain.OrderID(seedRows)

	specs := []struct {
		name string
		args []any
	}{
		{name: "GetOrder", args: []any{explain.MainTenantID(), mainOrder}},
		{name: "ListOrdersFirstPage", args: []any{explain.MainTenantID(), int64(50)}},
		{name: "ListOrdersAfter", args: []any{explain.MainTenantID(), mainOrder, int64(50)}},
		{name: "ListLineItems", args: []any{mainOrder}},
		{name: "ListLineItemsByOrderIDs", args: []any{[]uuid.UUID{mainOrder}}},
	}

	cases := make([]explain.Case, 0, len(specs))
	for _, spec := range specs {
		sqlText, ok := queries[spec.name]
		if !ok {
			return nil, fmt.Errorf("query %q not found in embedded orders.sql", spec.name)
		}
		cases = append(cases, explain.Case{Name: spec.name, SQL: sqlText, Args: spec.args})
	}
	return cases, nil
}

func parseNamedQueries(source string) map[string]string {
	matches := sqlcNameLine.FindAllStringSubmatchIndex(source, -1)
	queries := make(map[string]string, len(matches))
	for i, match := range matches {
		name := source[match[2]:match[3]]
		start := match[1]
		end := len(source)
		if i+1 < len(matches) {
			end = matches[i+1][0]
		}
		queries[name] = strings.TrimSpace(source[start:end])
	}
	return queries
}

func describeSeqScans(scans []explain.LargeSeqScan) string {
	parts := make([]string, 0, len(scans))
	for _, scan := range scans {
		parts = append(parts, fmt.Sprintf("Seq Scan on %s (~%d rows)", explain.QualifiedName(scan.Schema, scan.Relation), scan.Rows))
	}
	return strings.Join(parts, "; ")
}
