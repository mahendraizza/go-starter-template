//go:build integration

package main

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

func TestDefaultCasesRunEmbeddedSQLAgainstSeededData(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	t.Parallel()

	ctx := t.Context()
	pool := testDB.NewPool(t)
	if err := explain.Seed(ctx, pool, explain.SeedOptions{}); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	cases, err := defaultCases(explain.DefaultSeedRows)
	if err != nil {
		t.Fatalf("defaultCases: %v", err)
	}
	if len(cases) != 5 {
		t.Fatalf("defaultCases len = %d, want 5", len(cases))
	}

	sizer := explain.NewPostgresSizer(pool)
	for _, testCase := range cases {
		t.Run(testCase.Name, func(t *testing.T) {
			t.Parallel()

			result, err := explain.RunCase(ctx, pool, sizer, testCase, explain.DefaultSeqScanThreshold)
			if err != nil {
				t.Fatalf("RunCase: %v", err)
			}
			if result.Status != explain.StatusOK {
				t.Fatalf("status = %q, want %q (large seq scans: %+v)", result.Status, explain.StatusOK, result.LargeSeqScans)
			}
		})
	}
}
