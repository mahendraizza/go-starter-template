package ci_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const (
	workflowPath     = "../../../.github/workflows/ci.yml"
	pinnedGoVersion  = "1.27.4"
	goVersionFromEnv = "${{ env.GO_VERSION }}"
)

type workflow struct {
	On   map[string]any    `yaml:"on"`
	Env  map[string]string `yaml:"env"`
	Jobs map[string]job    `yaml:"jobs"`
}

type job struct {
	Services map[string]service `yaml:"services"`
	Steps    []step             `yaml:"steps"`
}

type service struct {
	Image string   `yaml:"image"`
	Ports []string `yaml:"ports"`
}

type step struct {
	Uses            string         `yaml:"uses"`
	Run             string         `yaml:"run"`
	With            map[string]any `yaml:"with"`
	ContinueOnError bool           `yaml:"continue-on-error"`
}

var (
	pinnedAction = regexp.MustCompile(`^[A-Za-z0-9_.\-/]+@[0-9a-f]{40}$`)

	requiredGates = map[string][]string{
		"lint":     {"golangci-lint-action", "actionlint"},
		"sql":      {"sqlc generate", "sqlc vet", "sqllint"},
		"test":     {"go build ./...", "go test -race", "test-integration"},
		"explain":  {"explaingate"},
		"bench":    {"make bench"},
		"security": {"govulncheck", "osv-scanner"},
		"license":  {"go-licenses", "sbom-action"},
	}
)

func loadWorkflow(t *testing.T) workflow {
	t.Helper()

	path := filepath.Clean(workflowPath)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read workflow: %v", err)
	}
	var parsed workflow
	if err := yaml.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("parse workflow: %v", err)
	}
	return parsed
}

func TestWorkflowTriggersOnPushAndPullRequest(t *testing.T) {
	t.Parallel()

	parsed := loadWorkflow(t)
	if _, ok := parsed.On["push"]; !ok {
		t.Fatalf("workflow triggers = %v, want push", parsed.On)
	}
	if _, ok := parsed.On["pull_request"]; !ok {
		t.Fatalf("workflow triggers = %v, want pull_request", parsed.On)
	}
}

func TestWorkflowPinsEveryActionToAFullSHA(t *testing.T) {
	t.Parallel()

	parsed := loadWorkflow(t)
	for name, item := range parsed.Jobs {
		for _, current := range item.Steps {
			if current.Uses == "" {
				continue
			}
			if !pinnedAction.MatchString(current.Uses) {
				t.Errorf("job %s uses %q, want a full 40-hex commit SHA", name, current.Uses)
			}
		}
	}
}

func TestWorkflowPinsGoToExactVersion(t *testing.T) {
	t.Parallel()

	parsed := loadWorkflow(t)
	if got := parsed.Env["GO_VERSION"]; got != pinnedGoVersion {
		t.Fatalf("env GO_VERSION = %q, want %q", got, pinnedGoVersion)
	}

	var setupGo, govulncheck, viaEnv int
	for name, item := range parsed.Jobs {
		for _, current := range item.Steps {
			for _, key := range []string{"go-version", "go-version-input"} {
				value, ok := current.With[key]
				if !ok {
					continue
				}
				got := fmt.Sprint(value)
				switch got {
				case pinnedGoVersion:
				case goVersionFromEnv:
					viaEnv++
				default:
					t.Errorf("job %s sets %s=%v, want %q or %q", name, key, value, pinnedGoVersion, goVersionFromEnv)
				}
				if key == "go-version" {
					setupGo++
				} else {
					govulncheck++
				}
			}
		}
	}
	if setupGo == 0 {
		t.Error("no setup-go step pins go-version")
	}
	if govulncheck == 0 {
		t.Error("govulncheck does not pin go-version-input")
	}
	if viaEnv == 0 {
		t.Error("Go pins must reference env.GO_VERSION instead of duplicating the literal")
	}
}

func TestWorkflowHasRequiredJobs(t *testing.T) {
	t.Parallel()

	parsed := loadWorkflow(t)
	for name := range requiredGates {
		if _, ok := parsed.Jobs[name]; !ok {
			t.Errorf("missing job %q", name)
		}
	}
}

func TestWorkflowRunsRequiredGates(t *testing.T) {
	t.Parallel()

	parsed := loadWorkflow(t)
	for name, needles := range requiredGates {
		item, ok := parsed.Jobs[name]
		if !ok {
			t.Errorf("missing job %q", name)
			continue
		}
		text := item.text()
		for _, needle := range needles {
			if !strings.Contains(text, needle) {
				t.Errorf("job %s does not run %q", name, needle)
			}
		}
	}
}

func TestWorkflowUsesPostgres17ServiceWhereNeeded(t *testing.T) {
	t.Parallel()

	parsed := loadWorkflow(t)
	for _, name := range []string{"sql", "test", "explain"} {
		item, ok := parsed.Jobs[name]
		if !ok {
			continue
		}
		postgres, ok := item.Services["postgres"]
		if !ok {
			t.Errorf("job %s has no postgres service", name)
			continue
		}
		if postgres.Image != "postgres:17-alpine" {
			t.Errorf("job %s postgres image = %q, want postgres:17-alpine", name, postgres.Image)
		}
		if len(postgres.Ports) == 0 {
			t.Errorf("job %s postgres service publishes no port", name)
		}
	}
}

func TestWorkflowDoesNotSwallowFailures(t *testing.T) {
	t.Parallel()

	parsed := loadWorkflow(t)
	for name, item := range parsed.Jobs {
		for _, current := range item.Steps {
			if current.ContinueOnError {
				t.Errorf("job %s has a step with continue-on-error: true (%q)", name, current.Uses+current.Run)
			}
		}
	}
}

func (j job) text() string {
	var builder strings.Builder
	for _, current := range j.Steps {
		builder.WriteString(current.Uses)
		builder.WriteString("\n")
		builder.WriteString(current.Run)
		builder.WriteString("\n")
	}
	return builder.String()
}
