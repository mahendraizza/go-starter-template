package benchgate_test

import (
	"testing"
	"time"

	"github.com/mahendraizza/go-service-starter/internal/platform/benchgate"
)

const orderBench = "BenchmarkOrders/Create"

func datasetWith(bench string, allocs, bytes []float64) benchgate.Dataset {
	return benchgate.Dataset{
		bench: {
			benchgate.MetricAllocsPerOp: allocs,
			benchgate.MetricBytesPerOp:  bytes,
		},
	}
}

func repeated(value float64, count int) []float64 {
	values := make([]float64, count)
	for i := range values {
		values[i] = value
	}
	return values
}

func configWith(delta int64) benchgate.Config {
	return benchgate.Config{
		MinimumSamples: 6,
		Groups: []benchgate.Group{{
			Name:               "orders-create",
			Benchmarks:         []string{orderBench},
			MaxBytesPerOpDelta: &delta,
		}},
	}
}

func TestEvaluatePassesWhenMetricsDoNotRegress(t *testing.T) {
	t.Parallel()

	base := datasetWith(orderBench, repeated(7, 6), repeated(512, 6))
	head := datasetWith(orderBench, repeated(7, 6), repeated(512, 6))

	report, err := benchgate.Evaluate(configWith(64), base, head, time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), benchgate.Options{})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if !report.OK() {
		t.Fatalf("report failed: %+v", report.Findings)
	}
	if len(report.Findings) != 2 {
		t.Fatalf("findings = %d, want one per gated metric", len(report.Findings))
	}
}

func TestEvaluateFailsAllocationRegressionAtZeroTolerance(t *testing.T) {
	t.Parallel()

	base := datasetWith(orderBench, repeated(7, 6), repeated(512, 6))
	head := datasetWith(orderBench, repeated(8, 6), repeated(512, 6))

	report, err := benchgate.Evaluate(configWith(64), base, head, time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), benchgate.Options{})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if report.OK() {
		t.Fatal("allocation regression was not rejected")
	}
	finding := findMetric(t, report, benchgate.MetricAllocsPerOp)
	if finding.Status != benchgate.StatusFail || finding.Base != 7 || finding.Head != 8 {
		t.Fatalf("finding = %+v", finding)
	}
}

func TestEvaluateUsesPerGroupBytesThreshold(t *testing.T) {
	t.Parallel()

	base := datasetWith(orderBench, repeated(7, 6), repeated(512, 6))
	within := datasetWith(orderBench, repeated(7, 6), repeated(576, 6))
	over := datasetWith(orderBench, repeated(7, 6), repeated(577, 6))

	report, err := benchgate.Evaluate(configWith(64), base, within, time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), benchgate.Options{})
	if err != nil {
		t.Fatalf("Evaluate within: %v", err)
	}
	if !report.OK() {
		t.Fatalf("delta exactly at threshold should pass: %+v", report.Findings)
	}

	report, err = benchgate.Evaluate(configWith(64), base, over, time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), benchgate.Options{})
	if err != nil {
		t.Fatalf("Evaluate over: %v", err)
	}
	if report.OK() {
		t.Fatal("bytes regression above the group threshold was not rejected")
	}
}

func TestEvaluateRequiresMinimumSamples(t *testing.T) {
	t.Parallel()

	base := datasetWith(orderBench, repeated(7, 5), repeated(512, 5))
	head := datasetWith(orderBench, repeated(7, 5), repeated(512, 5))

	report, err := benchgate.Evaluate(configWith(64), base, head, time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), benchgate.Options{})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if report.OK() {
		t.Fatal("fewer than six samples was not rejected")
	}
}

func TestEvaluateRequiresBenchmarkToBelongToAGroup(t *testing.T) {
	t.Parallel()

	base := datasetWith("BenchmarkOrders/Unlisted", repeated(7, 6), repeated(512, 6))
	head := datasetWith("BenchmarkOrders/Unlisted", repeated(7, 6), repeated(512, 6))

	report, err := benchgate.Evaluate(configWith(64), base, head, time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), benchgate.Options{})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if report.OK() {
		t.Fatal("benchmark outside every group was not rejected")
	}
}

func TestEvaluateFailsBenchmarkMissingFromBaseByDefault(t *testing.T) {
	t.Parallel()

	head := datasetWith(orderBench, repeated(7, 6), repeated(512, 6))

	report, err := benchgate.Evaluate(configWith(64), benchgate.Dataset{}, head, time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), benchgate.Options{})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if report.OK() {
		t.Fatalf("empty base must fail closed, got %+v", report.Findings)
	}
}

func TestEvaluateSkipsNewBenchmarkWhenExplicitlyAllowed(t *testing.T) {
	t.Parallel()

	head := datasetWith(orderBench, repeated(7, 6), repeated(512, 6))

	report, err := benchgate.Evaluate(configWith(64), benchgate.Dataset{}, head, time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), benchgate.Options{AllowNewBenchmarks: true})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if !report.OK() {
		t.Fatalf("new benchmark should be skipped when allowed, got %+v", report.Findings)
	}
	if len(report.Skipped) != 1 || report.Skipped[0] != orderBench {
		t.Fatalf("Skipped = %v, want [%s]", report.Skipped, orderBench)
	}
}

func TestEvaluateFailsWhenAnyHeadSampleRegresses(t *testing.T) {
	t.Parallel()

	base := datasetWith(orderBench, repeated(7, 6), repeated(512, 6))
	head := datasetWith(orderBench, []float64{7, 7, 7, 7, 7, 8}, repeated(512, 6))

	report, err := benchgate.Evaluate(configWith(64), base, head, time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), benchgate.Options{})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if report.OK() {
		t.Fatal("a single regressed sample was masked by the modal value")
	}
	finding := findMetric(t, report, benchgate.MetricAllocsPerOp)
	if finding.Status != benchgate.StatusFail || finding.Base != 7 || finding.Head != 8 {
		t.Fatalf("finding = %+v, want fail 7 -> 8", finding)
	}
}

func TestEvaluateWaivesRegressionWithinCeiling(t *testing.T) {
	t.Parallel()

	cfg := configWith(64)
	cfg.Waivers = []benchgate.Waiver{{
		Benchmark: orderBench,
		Metric:    benchgate.MetricBytesPerOp,
		MaxValue:  2048,
		Expires:   time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC),
		Reason:    "accepted temporary increase",
	}}
	base := datasetWith(orderBench, repeated(7, 6), repeated(512, 6))
	head := datasetWith(orderBench, repeated(7, 6), repeated(1400, 6))

	report, err := benchgate.Evaluate(cfg, base, head, time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), benchgate.Options{})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if !report.OK() {
		t.Fatalf("waived regression failed: %+v", report.Findings)
	}
	finding := findMetric(t, report, benchgate.MetricBytesPerOp)
	if finding.Status != benchgate.StatusWaived {
		t.Fatalf("finding = %+v, want waived", finding)
	}
	if report.Waived != 1 {
		t.Fatalf("Waived = %d, want 1", report.Waived)
	}
}

func TestEvaluateFailsWhenWaiverCeilingExceeded(t *testing.T) {
	t.Parallel()

	cfg := configWith(64)
	cfg.Waivers = []benchgate.Waiver{{
		Benchmark: orderBench,
		Metric:    benchgate.MetricBytesPerOp,
		MaxValue:  1024,
		Expires:   time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC),
		Reason:    "accepted temporary increase",
	}}
	base := datasetWith(orderBench, repeated(7, 6), repeated(512, 6))
	head := datasetWith(orderBench, repeated(7, 6), repeated(1400, 6))

	report, err := benchgate.Evaluate(cfg, base, head, time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), benchgate.Options{})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if report.OK() {
		t.Fatal("regression above the waiver ceiling was not rejected")
	}
}

func TestEvaluateFailsExpiredWaiverEvenWithoutRegression(t *testing.T) {
	t.Parallel()

	cfg := configWith(64)
	cfg.Waivers = []benchgate.Waiver{{
		Benchmark: orderBench,
		Metric:    benchgate.MetricBytesPerOp,
		MaxValue:  2048,
		Expires:   time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Reason:    "expired waiver",
	}}
	base := datasetWith(orderBench, repeated(7, 6), repeated(512, 6))
	head := datasetWith(orderBench, repeated(7, 6), repeated(512, 6))

	report, err := benchgate.Evaluate(cfg, base, head, time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), benchgate.Options{})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if report.OK() {
		t.Fatal("expired waiver did not hard-fail the gate")
	}
}

func findMetric(t *testing.T, report benchgate.Report, metric string) benchgate.Finding {
	t.Helper()
	for _, finding := range report.Findings {
		if finding.Metric == metric {
			return finding
		}
	}
	t.Fatalf("no finding for metric %s in %+v", metric, report.Findings)
	return benchgate.Finding{}
}
