// Command benchgate membandingkan keluaran benchmark base dan head dari runner
// yang sama. Regresi allocs/op dan B/op menggagalkan gate; ns/op tidak digate.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/mahendraizza/go-service-starter/internal/platform/benchgate"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("benchgate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	basePath := flags.String("base", "", "file keluaran benchmark base")
	headPath := flags.String("head", "", "file keluaran benchmark head")
	configPath := flags.String("config", "benchgate.yaml", "berkas kebijakan gate")
	allowNew := flags.Bool("allow-new-benchmarks", false, "lewati benchmark yang belum ada di base (hanya saat memperkenalkan benchmark)")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *basePath == "" || *headPath == "" {
		fmt.Fprintln(stderr, "benchgate: -base and -head are required")
		return 2
	}

	cfg, err := loadConfig(*configPath)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	base, baseMeta, err := loadSamples(*basePath)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	head, headMeta, err := loadSamples(*headPath)
	if err != nil {
		return failf(stderr, "%v", err)
	}
	if err := ensureSameRunner(baseMeta, headMeta); err != nil {
		return failf(stderr, "%v", err)
	}

	report, err := benchgate.Evaluate(cfg, base, head, time.Now(), benchgate.Options{AllowNewBenchmarks: *allowNew})
	if err != nil {
		return failf(stderr, "%v", err)
	}

	for _, finding := range report.Findings {
		fmt.Fprintf(stdout, "%-6s %s %s %.0f -> %.0f (limit +%.0f)", finding.Status, finding.Benchmark, finding.Metric, finding.Base, finding.Head, finding.Limit)
		if finding.Group != "" {
			fmt.Fprintf(stdout, " [%s]", finding.Group)
		}
		if finding.Message != "" {
			fmt.Fprintf(stdout, ": %s", finding.Message)
		}
		fmt.Fprintln(stdout)
	}
	for _, benchmark := range report.Skipped {
		fmt.Fprintf(stdout, "skip   %s (no base samples)\n", benchmark)
	}
	fmt.Fprintf(stdout, "benchgate: %d pass, %d waived, %d fail, %d skipped\n", report.Passed, report.Waived, report.Failed, len(report.Skipped))
	if !report.OK() {
		return 1
	}
	return 0
}

func failf(stderr io.Writer, format string, args ...any) int {
	fmt.Fprintf(stderr, "benchgate: "+format+"\n", args...)
	return 1
}

func loadConfig(path string) (benchgate.Config, error) {
	file, err := os.Open(path)
	if err != nil {
		return benchgate.Config{}, fmt.Errorf("open config %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()
	return benchgate.Load(file)
}

func loadSamples(path string) (benchgate.Dataset, benchgate.Metadata, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, benchgate.Metadata{}, fmt.Errorf("open benchmark file %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()
	return benchgate.ParseSamples(file, path)
}

// ensureSameRunner menolak perbandingan lintas mesin memakai metadata header.
func ensureSameRunner(base, head benchgate.Metadata) error {
	fields := []struct {
		name      string
		baseValue string
		headValue string
	}{
		{"goos", base.GOOS, head.GOOS},
		{"goarch", base.GOARCH, head.GOARCH},
		{"cpu", base.CPU, head.CPU},
	}
	var mismatches []string
	for _, field := range fields {
		if field.baseValue != "" && field.headValue != "" && field.baseValue != field.headValue {
			mismatches = append(mismatches, fmt.Sprintf("%s base=%q head=%q", field.name, field.baseValue, field.headValue))
		}
	}
	if len(mismatches) > 0 {
		return fmt.Errorf("base and head were not produced on the same runner (%s)", strings.Join(mismatches, ", "))
	}
	return nil
}
