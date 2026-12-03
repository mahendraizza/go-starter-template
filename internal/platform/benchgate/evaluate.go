package benchgate

import (
	"fmt"
	"slices"
	"sort"
	"time"

	"golang.org/x/perf/benchmath"
)

// Status adalah hasil satu metrik benchmark.
type Status string

const (
	StatusPass   Status = "pass"
	StatusWaived Status = "waived"
	StatusFail   Status = "fail"
)

// Finding adalah hasil pemeriksaan satu metrik pada satu benchmark.
type Finding struct {
	Benchmark string
	Group     string
	Metric    string
	Base      float64
	Head      float64
	Limit     float64
	Status    Status
	Message   string
}

// Report merangkum seluruh temuan gate.
type Report struct {
	Findings []Finding
	Skipped  []string
	Passed   int
	Waived   int
	Failed   int
}

// OK melaporkan apakah gate lolos.
func (r Report) OK() bool { return r.Failed == 0 }

// Options mengatur perilaku evaluasi yang bukan bagian dari kebijakan tetap.
type Options struct {
	// AllowNewBenchmarks melewati benchmark yang belum ada di base. Hanya
	// dipakai saat PR yang memperkenalkan benchmark pertama kali.
	AllowNewBenchmarks bool
}

// Evaluate membandingkan sampel base dan head terhadap kebijakan. Metrik
// allocs/op wajib tidak naik sama sekali; B/op dibatasi delta per grup.
// Perbandingan memakai nilai maksimum sampel agar satu run yang naik tidak
// tertutup oleh nilai modus. Waiver hanya berlaku sampai plafon dan tanggal
// kedaluwarsanya; waiver kedaluwarsa selalu gagal.
func Evaluate(cfg Config, base, head Dataset, now time.Time, opts Options) (Report, error) {
	if err := cfg.Validate(); err != nil {
		return Report{}, err
	}

	minimum := cfg.minimumSamples()
	groups := cfg.groupIndex()
	waivers := cfg.waiverIndex()
	reportedWaivers := make(map[waiverKey]struct{})

	report := Report{}
	benchmarks := make([]string, 0, len(head))
	for benchmark := range head {
		benchmarks = append(benchmarks, benchmark)
	}
	sort.Strings(benchmarks)

	for _, benchmark := range benchmarks {
		group, ok := groups[benchmark]
		if !ok {
			report.add(Finding{
				Benchmark: benchmark,
				Status:    StatusFail,
				Message:   "benchmark is not covered by any group",
			})
			continue
		}
		baseMetrics, ok := base[benchmark]
		if !ok {
			if opts.AllowNewBenchmarks {
				report.Skipped = append(report.Skipped, benchmark)
				continue
			}
			report.add(Finding{
				Benchmark: benchmark,
				Group:     group.Name,
				Status:    StatusFail,
				Message:   "no base samples for benchmark; pass -allow-new-benchmarks only when introducing it",
			})
			continue
		}

		for _, metric := range gatedMetrics {
			headValues := head[benchmark][metric]
			if len(headValues) == 0 {
				report.add(Finding{
					Benchmark: benchmark,
					Group:     group.Name,
					Metric:    metric,
					Status:    StatusFail,
					Message:   "metric missing; benchmarks must call b.ReportAllocs()",
				})
				continue
			}
			baseValues := baseMetrics[metric]
			if len(baseValues) < minimum || len(headValues) < minimum {
				report.add(Finding{
					Benchmark: benchmark,
					Group:     group.Name,
					Metric:    metric,
					Status:    StatusFail,
					Message:   fmt.Sprintf("insufficient samples: base=%d head=%d, minimum=%d", len(baseValues), len(headValues), minimum),
				})
				continue
			}

			baseSummary := summarize(baseValues)
			headSummary := summarize(headValues)
			baseValue := slices.Max(baseValues)
			headValue := slices.Max(headValues)
			limit := 0.0
			if metric == MetricBytesPerOp {
				limit = float64(*group.MaxBytesPerOpDelta)
			}
			finding := Finding{
				Benchmark: benchmark,
				Group:     group.Name,
				Metric:    metric,
				Base:      baseValue,
				Head:      headValue,
				Limit:     limit,
				Status:    StatusPass,
			}
			if len(baseSummary.Warnings) > 0 || len(headSummary.Warnings) > 0 {
				finding.Message = "samples vary; comparing maxima"
			}
			if headValue-baseValue <= limit {
				report.add(finding)
				continue
			}

			key := waiverKey{benchmark: benchmark, metric: metric}
			waiver, hasWaiver := waivers[key]
			if hasWaiver {
				reportedWaivers[key] = struct{}{}
			}
			switch {
			case hasWaiver && waiverExpired(waiver, now):
				finding.Status = StatusFail
				finding.Message = appendMessage(finding.Message, fmt.Sprintf("regression still covered by an expired waiver (%s)", waiver.Expires.Format(time.DateOnly)))
			case hasWaiver && headValue > waiver.MaxValue:
				finding.Status = StatusFail
				finding.Message = appendMessage(finding.Message, fmt.Sprintf("regression exceeds waiver ceiling %.0f", waiver.MaxValue))
			case hasWaiver:
				finding.Status = StatusWaived
				finding.Message = appendMessage(finding.Message, fmt.Sprintf("waived until %s (ceiling %.0f): %s", waiver.Expires.Format(time.DateOnly), waiver.MaxValue, waiver.Reason))
			default:
				finding.Status = StatusFail
				finding.Message = appendMessage(finding.Message, fmt.Sprintf("regression above allowed delta %.0f", limit))
			}
			report.add(finding)
		}
	}

	for _, waiver := range cfg.Waivers {
		key := waiverKey{benchmark: waiver.Benchmark, metric: waiver.Metric}
		if _, reported := reportedWaivers[key]; reported {
			continue
		}
		if waiverExpired(waiver, now) {
			report.add(Finding{
				Benchmark: waiver.Benchmark,
				Metric:    waiver.Metric,
				Status:    StatusFail,
				Message:   fmt.Sprintf("waiver expired on %s: %s", waiver.Expires.Format(time.DateOnly), waiver.Reason),
			})
		}
	}

	return report, nil
}

func summarize(values []float64) benchmath.Summary {
	sample := benchmath.NewSample(append([]float64(nil), values...), &benchmath.DefaultThresholds)
	return benchmath.AssumeExact.Summary(sample, 0.95)
}

func appendMessage(existing, extra string) string {
	if existing == "" {
		return extra
	}
	return existing + "; " + extra
}

func waiverExpired(waiver Waiver, now time.Time) bool {
	return dateOnly(now).After(dateOnly(waiver.Expires))
}

func dateOnly(t time.Time) time.Time {
	year, month, day := t.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func (r *Report) add(finding Finding) {
	r.Findings = append(r.Findings, finding)
	switch finding.Status {
	case StatusPass:
		r.Passed++
	case StatusWaived:
		r.Waived++
	case StatusFail:
		r.Failed++
	}
}
