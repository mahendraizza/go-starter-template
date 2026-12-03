package main

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestGoodFixturesPassWithExitZero(t *testing.T) {
	t.Parallel()

	var stderr bytes.Buffer
	code := run([]string{filepath.Join("testdata", "good")}, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("unexpected stderr on clean fixtures: %s", stderr.String())
	}
}

func TestBadFixturesRejectedWithExactLineAndRule(t *testing.T) {
	t.Parallel()

	type wantViolation struct {
		line int
		rule string
	}

	cases := []struct {
		fixture string
		want    []wantViolation
	}{
		{
			fixture: "select_star.sql",
			want:    []wantViolation{{line: 3, rule: RuleNoSelectStar}},
		},
		{
			fixture: "select_qualified_star.sql",
			want:    []wantViolation{{line: 5, rule: RuleNoSelectStar}},
		},
		{
			fixture: "select_distinct_star.sql",
			want:    []wantViolation{{line: 2, rule: RuleNoSelectStar}},
		},
		{
			fixture: "returning_star.sql",
			want: []wantViolation{
				{line: 4, rule: RuleNoSelectStar},
				{line: 9, rule: RuleNoSelectStar},
				{line: 13, rule: RuleNoSelectStar},
			},
		},
		{
			fixture: "cte_and_func_star.sql",
			want: []wantViolation{
				{line: 4, rule: RuleNoSelectStar},
				{line: 11, rule: RuleNoSelectStar},
				{line: 15, rule: RuleNoSelectStar},
			},
		},
		{
			fixture: "update_without_where.sql",
			want: []wantViolation{
				{line: 4, rule: RuleRequireWhere},
				{line: 8, rule: RuleRequireWhere},
			},
		},
		{
			fixture: "delete_without_where.sql",
			want: []wantViolation{
				{line: 2, rule: RuleRequireWhere},
				{line: 5, rule: RuleRequireWhere},
			},
		},
		{
			fixture: "syntax_error.sql",
			want:    []wantViolation{{line: 4, rule: RuleParseError}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join("testdata", "bad", tc.fixture)

			var stderr bytes.Buffer
			code := run([]string{path}, &stderr)
			if code != 1 {
				t.Fatalf("exit code = %d, want 1; stderr:\n%s", code, stderr.String())
			}

			got, err := LintFile(path)
			if err != nil {
				t.Fatalf("LintFile(%s): %v", path, err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("violations = %+v, want %+v", got, tc.want)
			}
			out := stderr.String()
			for i, w := range tc.want {
				if got[i].File != path || got[i].Line != w.line || got[i].Rule != w.rule {
					t.Fatalf("violation[%d] = %+v, want file=%s line=%d rule=%s", i, got[i], path, w.line, w.rule)
				}
				prefix := fmt.Sprintf("%s:%d: [%s]", path, w.line, w.rule)
				if !strings.Contains(out, prefix) {
					t.Fatalf("stderr %q does not contain %q", out, prefix)
				}
			}
		})
	}
}

func TestCountExceptionBoundaries(t *testing.T) {
	t.Parallel()

	// count(*) dan count(o.*) diizinkan karena berada langsung di dalam FuncCall bernama count.
	allowed := `
SELECT count(*), COUNT(o.*)
FROM orders.orders AS o
WHERE o.tenant_id = $1;
`
	if v := LintSQL("allowed.sql", allowed); len(v) != 0 {
		t.Fatalf("unexpected violations on count exception: %+v", v)
	}

	// Subquery SELECT * di dalam FILTER maupun argumen bersarang pada count tetap ditolak.
	disallowed := `
SELECT count(*) FILTER (WHERE EXISTS (SELECT * FROM orders.line_items))
FROM orders.orders
WHERE tenant_id = $1;
`
	v := LintSQL("filter_star.sql", disallowed)
	if len(v) != 1 || v[0].Rule != RuleNoSelectStar || v[0].Line != 2 {
		t.Fatalf("violations = %+v, want 1 %s on line 2", v, RuleNoSelectStar)
	}
}

func TestRepositoryWalkSkipsTestdataAndPassesProjectQueries(t *testing.T) {
	t.Parallel()

	repoRoot := filepath.Clean(filepath.Join("..", ".."))
	var stderr bytes.Buffer
	code := run([]string{repoRoot}, &stderr)
	if code != 0 {
		t.Fatalf("repo walk exit code = %d, want 0; stderr:\n%s", code, stderr.String())
	}
}

func TestMissingPathExitsNonZero(t *testing.T) {
	t.Parallel()

	var stderr bytes.Buffer
	code := run([]string{filepath.Join("testdata", "nonexistent.sql")}, &stderr)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
}
