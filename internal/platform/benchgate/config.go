package benchgate

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"go.yaml.in/yaml/v3"
)

const (
	// MetricAllocsPerOp adalah metrik alokasi yang dijaga pada ambang +0.
	MetricAllocsPerOp = "allocs/op"
	// MetricBytesPerOp adalah metrik byte yang ambangnya eksplisit per grup.
	MetricBytesPerOp = "B/op"

	// MinSamples adalah jumlah sampel minimum per metrik.
	MinSamples = 6
)

// Config adalah kebijakan gate yang dibaca dari benchgate.yaml.
type Config struct {
	MinimumSamples int      `yaml:"minimum_samples"`
	Groups         []Group  `yaml:"groups"`
	Waivers        []Waiver `yaml:"waivers"`
}

var gatedMetrics = []string{MetricAllocsPerOp, MetricBytesPerOp}

type waiverKey struct {
	benchmark string
	metric    string
}

// minimumSamples mengembalikan jumlah sampel efektif, dengan default enam.
func (c Config) minimumSamples() int {
	if c.MinimumSamples == 0 {
		return MinSamples
	}
	return c.MinimumSamples
}

func (c Config) groupIndex() map[string]Group {
	groups := make(map[string]Group, len(c.Groups))
	for _, group := range c.Groups {
		for _, benchmark := range group.Benchmarks {
			groups[benchmark] = group
		}
	}
	return groups
}

func (c Config) waiverIndex() map[waiverKey]Waiver {
	waivers := make(map[waiverKey]Waiver, len(c.Waivers))
	for _, waiver := range c.Waivers {
		waivers[waiverKey{benchmark: waiver.Benchmark, metric: waiver.Metric}] = waiver
	}
	return waivers
}

func isGatedMetric(metric string) bool {
	return slices.Contains(gatedMetrics, metric)
}

// Group mengelompokkan benchmark dengan ambang B/op yang sama.
type Group struct {
	Name               string   `yaml:"name"`
	Benchmarks         []string `yaml:"benchmarks"`
	MaxBytesPerOpDelta *int64   `yaml:"max_bytes_per_op_delta"`
}

// Waiver mengizinkan regresi terbatas sampai plafon dan tanggal kedaluwarsa.
type Waiver struct {
	Benchmark string    `yaml:"benchmark"`
	Metric    string    `yaml:"metric"`
	MaxValue  float64   `yaml:"max_value"`
	Expires   time.Time `yaml:"expires"`
	Reason    string    `yaml:"reason"`
}

// Load membaca dan memvalidasi konfigurasi YAML.
func Load(r io.Reader) (Config, error) {
	var cfg Config
	decoder := yaml.NewDecoder(r)
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("decode benchgate config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate memastikan seluruh grup dan waiver lengkap serta tidak ambigu.
func (c Config) Validate() error {
	var errsList []error

	minimum := c.minimumSamples()
	if minimum < MinSamples {
		errsList = append(errsList, fmt.Errorf("minimum_samples must be at least %d", MinSamples))
	}
	if len(c.Groups) == 0 {
		errsList = append(errsList, errors.New("at least one group is required"))
	}

	covered := make(map[string]string, len(c.Groups))
	for _, group := range c.Groups {
		if group.Name == "" {
			errsList = append(errsList, errors.New("group name is required"))
		}
		if len(group.Benchmarks) == 0 {
			errsList = append(errsList, fmt.Errorf("group %q has no benchmarks", group.Name))
		}
		if group.MaxBytesPerOpDelta == nil {
			errsList = append(errsList, fmt.Errorf("group %q must set max_bytes_per_op_delta explicitly", group.Name))
		} else if *group.MaxBytesPerOpDelta < 0 {
			errsList = append(errsList, fmt.Errorf("group %q has a negative max_bytes_per_op_delta", group.Name))
		}
		for _, benchmark := range group.Benchmarks {
			if previous, ok := covered[benchmark]; ok {
				errsList = append(errsList, fmt.Errorf("benchmark %q appears in groups %q and %q", benchmark, previous, group.Name))
				continue
			}
			covered[benchmark] = group.Name
		}
	}

	waived := make(map[waiverKey]struct{}, len(c.Waivers))
	for _, waiver := range c.Waivers {
		if waiver.Benchmark == "" {
			errsList = append(errsList, errors.New("waiver benchmark is required"))
		}
		switch {
		case !isGatedMetric(waiver.Metric):
			errsList = append(errsList, fmt.Errorf("waiver for %q has unsupported metric %q", waiver.Benchmark, waiver.Metric))
		}
		if waiver.MaxValue < 0 {
			errsList = append(errsList, fmt.Errorf("waiver for %q has a negative max_value", waiver.Benchmark))
		}
		if waiver.Expires.IsZero() {
			errsList = append(errsList, fmt.Errorf("waiver for %q must set expires", waiver.Benchmark))
		}
		key := waiverKey{benchmark: waiver.Benchmark, metric: waiver.Metric}
		if _, ok := waived[key]; ok {
			errsList = append(errsList, fmt.Errorf("duplicate waiver for %q on %s", waiver.Benchmark, waiver.Metric))
		}
		waived[key] = struct{}{}
	}

	return errors.Join(errsList...)
}
