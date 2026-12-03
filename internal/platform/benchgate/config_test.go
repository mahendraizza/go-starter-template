package benchgate_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mahendraizza/go-service-starter/internal/platform/benchgate"
)

const validConfigYAML = `minimum_samples: 6
groups:
  - name: orders-create
    benchmarks:
      - BenchmarkOrders/Create
    max_bytes_per_op_delta: 64
waivers:
  - benchmark: BenchmarkOrders/Create
    metric: B/op
    max_value: 2048
    expires: 2027-01-31
    reason: accepted temporary increase
`

func TestLoadConfigParsesGroupsAndWaivers(t *testing.T) {
	t.Parallel()

	cfg, err := benchgate.Load(strings.NewReader(validConfigYAML))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.MinimumSamples != 6 {
		t.Fatalf("MinimumSamples = %d, want 6", cfg.MinimumSamples)
	}
	if len(cfg.Groups) != 1 || cfg.Groups[0].Name != "orders-create" {
		t.Fatalf("Groups = %+v", cfg.Groups)
	}
	if cfg.Groups[0].MaxBytesPerOpDelta == nil || *cfg.Groups[0].MaxBytesPerOpDelta != 64 {
		t.Fatalf("MaxBytesPerOpDelta = %v, want 64", cfg.Groups[0].MaxBytesPerOpDelta)
	}
	if len(cfg.Waivers) != 1 {
		t.Fatalf("Waivers = %+v", cfg.Waivers)
	}
	if got := cfg.Waivers[0].Expires; !got.Equal(time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("waiver Expires = %v, want 2027-01-31", got)
	}
}

func TestLoadConfigRejectsMissingExplicitBytesThreshold(t *testing.T) {
	t.Parallel()

	_, err := benchgate.Load(strings.NewReader(`groups:
  - name: orders-create
    benchmarks: [BenchmarkOrders/Create]
`))
	if err == nil || !strings.Contains(err.Error(), "max_bytes_per_op_delta") {
		t.Fatalf("err = %v, want a missing-threshold error", err)
	}
}

func TestLoadConfigRejectsDuplicateBenchmark(t *testing.T) {
	t.Parallel()

	_, err := benchgate.Load(strings.NewReader(`groups:
  - name: first
    benchmarks: [BenchmarkOrders/Create]
    max_bytes_per_op_delta: 64
  - name: second
    benchmarks: [BenchmarkOrders/Create]
    max_bytes_per_op_delta: 128
`))
	if err == nil || !strings.Contains(err.Error(), "appears in groups") {
		t.Fatalf("err = %v, want a duplicate-benchmark error", err)
	}
}

func TestLoadConfigRejectsUnknownFields(t *testing.T) {
	t.Parallel()

	_, err := benchgate.Load(strings.NewReader(`minimum_samples: 6
groups:
  - name: orders-create
    benchmarks: [BenchmarkOrders/Create]
    max_bytes_per_op_delta: 64
    unsupported: true
`))
	if err == nil {
		t.Fatal("Load accepted an unknown config field")
	}
}

func TestLoadConfigRejectsUnsupportedWaiverMetric(t *testing.T) {
	t.Parallel()

	_, err := benchgate.Load(strings.NewReader(`groups:
  - name: orders-create
    benchmarks: [BenchmarkOrders/Create]
    max_bytes_per_op_delta: 64
waivers:
  - benchmark: BenchmarkOrders/Create
    metric: ns/op
    max_value: 1000
    expires: 2027-01-31
    reason: not a gated metric
`))
	if err == nil || !strings.Contains(err.Error(), "unsupported metric") {
		t.Fatalf("err = %v, want an unsupported-metric error", err)
	}
}
