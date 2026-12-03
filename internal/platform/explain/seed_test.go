package explain_test

import (
	"context"
	"strings"
	"testing"

	"github.com/mahendraizza/go-service-starter/internal/platform/explain"
)

func TestSeedRejectsFewerThanMinimumRows(t *testing.T) {
	t.Parallel()

	err := explain.Seed(context.Background(), nil, explain.SeedOptions{Rows: explain.DefaultSeedRows - 1})
	if err == nil {
		t.Fatal("Seed accepted a seed smaller than the minimum")
	}
	if !strings.Contains(err.Error(), "100000") {
		t.Fatalf("error = %q, want it to state the 100000-row minimum", err)
	}
}

func TestDeterministicIDsAreValidUUIDsWithExpectedPrefixes(t *testing.T) {
	t.Parallel()

	if got := explain.OrderID(100_000).String(); got != "01900000-0000-7000-8000-000000100000" {
		t.Fatalf("OrderID(100000) = %s", got)
	}
	if got := explain.TenantID(7).String(); got != "01900001-0000-7000-8000-000000000007" {
		t.Fatalf("TenantID(7) = %s", got)
	}
	if got := explain.MainTenantID().String(); got != "01900000-0000-7000-8000-000000000001" {
		t.Fatalf("MainTenantID() = %s", got)
	}
}
