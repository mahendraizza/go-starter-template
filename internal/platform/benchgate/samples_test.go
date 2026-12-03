package benchgate_test

import (
	"strings"
	"testing"

	"github.com/mahendraizza/go-service-starter/internal/platform/benchgate"
)

const sampleOutput = `goos: linux
goarch: amd64
pkg: github.com/mahendraizza/go-service-starter/internal/modules/orders/usecase
cpu: AMD Ryzen
BenchmarkOrders/Create-8         1000   250.0 ns/op   512 B/op   7 allocs/op
BenchmarkOrders/Create-8         1000   260.0 ns/op   512 B/op   7 allocs/op
BenchmarkOrders/List-8           2000   120.0 ns/op  1024 B/op  11 allocs/op
`

func TestParseSamplesNormalizesNamesAndUnits(t *testing.T) {
	t.Parallel()

	dataset, metadata, err := benchgate.ParseSamples(strings.NewReader(sampleOutput), "head.txt")
	if err != nil {
		t.Fatalf("ParseSamples: %v", err)
	}
	if metadata.GOOS != "linux" || metadata.GOARCH != "amd64" || metadata.CPU != "AMD Ryzen" {
		t.Fatalf("metadata = %+v, want linux/amd64/AMD Ryzen", metadata)
	}
	if metadata.Pkg != "github.com/mahendraizza/go-service-starter/internal/modules/orders/usecase" {
		t.Fatalf("metadata.Pkg = %q", metadata.Pkg)
	}

	create, ok := dataset["BenchmarkOrders/Create"]
	if !ok {
		t.Fatalf("dataset keys = %v, want benchmark name without -8 suffix", keys(dataset))
	}
	if got := create["allocs/op"]; len(got) != 2 || got[0] != 7 || got[1] != 7 {
		t.Fatalf("Create allocs/op = %v, want [7 7]", got)
	}
	if got := create["B/op"]; len(got) != 2 || got[0] != 512 || got[1] != 512 {
		t.Fatalf("Create B/op = %v, want [512 512]", got)
	}
	if got := create["sec/op"]; len(got) != 2 || got[0] <= 0 {
		t.Fatalf("Create sec/op = %v, want two positive samples", got)
	}
	if _, ok := dataset["BenchmarkOrders/List"]; !ok {
		t.Fatal("List benchmark was not parsed")
	}
}

func TestParseSamplesRejectsMalformedInput(t *testing.T) {
	t.Parallel()

	_, _, err := benchgate.ParseSamples(strings.NewReader("BenchmarkBroken-8 not-a-number ns/op\n"), "broken.txt")
	if err == nil {
		t.Fatal("ParseSamples accepted malformed benchmark output")
	}
}

func TestParseSamplesKeepsNumericSubBenchmarkSuffix(t *testing.T) {
	t.Parallel()

	const output = "BenchmarkOrders/List-2-8   100   50 ns/op   24 B/op   1 allocs/op\n"
	dataset, _, err := benchgate.ParseSamples(strings.NewReader(output), "sub.txt")
	if err != nil {
		t.Fatalf("ParseSamples: %v", err)
	}
	if _, ok := dataset["BenchmarkOrders/List-2"]; !ok {
		t.Fatalf("dataset keys = %v, want BenchmarkOrders/List-2", keys(dataset))
	}
}

func keys(dataset benchgate.Dataset) []string {
	out := make([]string, 0, len(dataset))
	for name := range dataset {
		out = append(out, name)
	}
	return out
}
