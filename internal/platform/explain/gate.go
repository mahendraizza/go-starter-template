package explain

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

const (
	// SeqScanAllowAnnotation menandai query yang memang diizinkan memakai
	// Seq Scan. Anotasi harus berada di dalam komentar SQL, bukan string.
	SeqScanAllowAnnotation = "@sqllint-allow-seq-scan"

	// DefaultSeqScanThreshold adalah ambang jumlah baris tabel. Seq Scan pada
	// tabel dengan baris lebih besar dari ambang dianggap pelanggaran.
	DefaultSeqScanThreshold int64 = 10_000
)

// Case adalah satu query yang akan diperiksa melalui EXPLAIN.
type Case struct {
	Name string
	SQL  string
	Args []any
}

// Status adalah hasil akhir satu case.
type Status string

const (
	StatusOK      Status = "ok"
	StatusAllowed Status = "allow"
	StatusFailed  Status = "fail"
)

// LargeSeqScan mencatat Seq Scan yang melewati ambang baris tabel.
type LargeSeqScan struct {
	Schema    string
	Relation  string
	Alias     string
	Rows      int64
	Threshold int64
}

// Result adalah hasil pemeriksaan satu case.
type Result struct {
	Case          Case
	Status        Status
	Annotated     bool
	LargeSeqScans []LargeSeqScan
}

// Querier adalah bagian kecil pgx yang dibutuhkan gate.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// TableSizer mengembalikan jumlah baris tabel setelah ANALYZE.
type TableSizer interface {
	TableRows(ctx context.Context, schema, relation string) (int64, error)
}

// RunCase menjalankan `EXPLAIN (FORMAT JSON)` untuk satu case, menelusuri
// seluruh pohon rencana, dan menilai Seq Scan terhadap ambang baris.
func RunCase(ctx context.Context, querier Querier, sizer TableSizer, testCase Case, threshold int64) (Result, error) {
	if querier == nil {
		return Result{}, errors.New("explain: querier is required")
	}
	if sizer == nil {
		return Result{}, errors.New("explain: table sizer is required")
	}
	if threshold < 0 {
		return Result{}, fmt.Errorf("explain: threshold must be >= 0, got %d", threshold)
	}

	statement := strings.TrimSuffix(strings.TrimSpace(testCase.SQL), ";")
	if statement == "" {
		return Result{}, fmt.Errorf("explain: case %q has empty SQL", testCase.Name)
	}

	var raw []byte
	if err := querier.QueryRow(ctx, "EXPLAIN (FORMAT JSON) "+statement, testCase.Args...).Scan(&raw); err != nil {
		return Result{}, fmt.Errorf("explain case %q: %w", testCase.Name, err)
	}

	scans, err := WalkSeqScans(raw)
	if err != nil {
		return Result{}, fmt.Errorf("explain case %q: %w", testCase.Name, err)
	}

	result := Result{
		Case:      testCase,
		Annotated: hasSeqScanAllowAnnotation(testCase.SQL),
	}
	sizes := make(map[string]int64, len(scans))
	for _, scan := range scans {
		key := QualifiedName(scan.Schema, scan.Relation)
		rows, ok := sizes[key]
		if !ok {
			rows, err = sizer.TableRows(ctx, scan.Schema, scan.Relation)
			if err != nil {
				return Result{}, fmt.Errorf("explain case %q: size of %s: %w", testCase.Name, key, err)
			}
			sizes[key] = rows
		}
		if rows <= threshold {
			continue
		}
		result.LargeSeqScans = append(result.LargeSeqScans, LargeSeqScan{
			Schema:    scan.Schema,
			Relation:  scan.Relation,
			Alias:     scan.Alias,
			Rows:      rows,
			Threshold: threshold,
		})
	}

	switch {
	case len(result.LargeSeqScans) == 0:
		result.Status = StatusOK
	case result.Annotated:
		result.Status = StatusAllowed
	default:
		result.Status = StatusFailed
	}
	return result, nil
}
