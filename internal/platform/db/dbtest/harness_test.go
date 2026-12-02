package dbtest_test

import (
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mahendraizza/go-service-starter/internal/platform/db/dbtest"
)

func TestReplaceDatabaseURLAndKeywordDSN(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		input  string
		wantDB string
	}{
		{
			name:   "ipv4 url",
			input:  "postgres://app:secret@127.0.0.1:5432/postgres?sslmode=disable&connect_timeout=5",
			wantDB: "test_abc123",
		},
		{
			name:   "ipv6 url with tls",
			input:  "postgresql://app:secret@[::1]:5432/postgres?sslmode=require",
			wantDB: "test_ipv6",
		},
		{
			name:   "keyword value dsn with tls and socket",
			input:  "host=/var/run/postgresql user=app dbname=postgres sslmode=require application_name=ci",
			wantDB: "test_kw",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rewritten, err := dbtest.ReplaceDatabase(tc.input, tc.wantDB)
			if err != nil {
				t.Fatalf("ReplaceDatabase: %v", err)
			}
			parsed, err := pgconn.ParseConfig(rewritten)
			if err != nil {
				t.Fatalf("pgconn.ParseConfig(%q): %v", rewritten, err)
			}
			if parsed.Database != tc.wantDB {
				t.Fatalf("Database = %q, want %q", parsed.Database, tc.wantDB)
			}
		})
	}
}
