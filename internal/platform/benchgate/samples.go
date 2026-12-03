package benchgate

import (
	"fmt"
	"io"
	"strings"

	"golang.org/x/perf/benchfmt"
)

// Dataset memetakan nama benchmark ke unit metrik dan sampelnya.
type Dataset map[string]map[string][]float64

// Metadata adalah identitas runner dari header `go test -bench`.
type Metadata struct {
	GOOS   string
	GOARCH string
	CPU    string
	Pkg    string
}

// ParseSamples membaca keluaran `go test -bench` dan mengelompokkan sampel per
// benchmark dan unit. Akhiran `-<GOMAXPROCS>` dibuang lewat pemisahan nama
// benchfmt agar sub-benchmark sah seperti `List-2` tidak ikut terpotong.
func ParseSamples(r io.Reader, fileName string) (Dataset, Metadata, error) {
	reader := benchfmt.NewReader(r, fileName)
	dataset := make(Dataset)
	var metadata Metadata
	for reader.Scan() {
		switch record := reader.Result().(type) {
		case *benchfmt.SyntaxError:
			return nil, Metadata{}, fmt.Errorf("parse benchmark %s: %w", fileName, record)
		case *benchfmt.Result:
			captureMetadata(&metadata, record)
			name := "Benchmark" + normalizeName(record.Name)
			units := dataset[name]
			if units == nil {
				units = make(map[string][]float64)
				dataset[name] = units
			}
			for _, value := range record.Values {
				units[value.Unit] = append(units[value.Unit], value.Value)
			}
		}
	}
	if err := reader.Err(); err != nil {
		return nil, Metadata{}, fmt.Errorf("parse benchmark %s: %w", fileName, err)
	}
	return dataset, metadata, nil
}

func captureMetadata(metadata *Metadata, result *benchfmt.Result) {
	if metadata.GOOS == "" {
		metadata.GOOS = result.GetConfig("goos")
	}
	if metadata.GOARCH == "" {
		metadata.GOARCH = result.GetConfig("goarch")
	}
	if metadata.CPU == "" {
		metadata.CPU = result.GetConfig("cpu")
	}
	if metadata.Pkg == "" {
		metadata.Pkg = result.GetConfig("pkg")
	}
}

// normalizeName membuang bagian `-<GOMAXPROCS>` terakhir tanpa menyentuh
// sub-benchmark lain yang kebetulan berakhiran angka.
func normalizeName(name benchfmt.Name) string {
	base, parts := name.Parts()
	var builder strings.Builder
	builder.Write(base)
	for _, part := range parts {
		if isGomaxprocsPart(part) {
			continue
		}
		builder.Write(part)
	}
	return builder.String()
}

func isGomaxprocsPart(part []byte) bool {
	if len(part) < 2 || part[0] != '-' {
		return false
	}
	for _, c := range part[1:] {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
