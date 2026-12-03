//go:build integration

package dbtest_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"uuid"

	"github.com/mahendraizza/go-service-starter/internal/platform/db/dbtest"
)

var testDB *dbtest.Harness

func TestMain(m *testing.M) {
	os.Exit(dbtest.RunMain(m, &testDB))
}

func TestParallelCloneIsolationAndPoolBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	t.Parallel()

	if !testDB.UsesExternalInstance() {
		pool := testDB.NewPool(t)
		var serverVersion string
		if err := pool.QueryRow(t.Context(), "SHOW server_version").Scan(&serverVersion); err != nil {
			t.Fatalf("query server_version: %v", err)
		}
		if !strings.HasPrefix(serverVersion, "17.") {
			t.Fatalf("server_version = %q, want PostgreSQL 17.x", serverVersion)
		}
	}

	for i := range 12 {
		t.Run(fmt.Sprintf("worker-%02d", i), func(t *testing.T) {
			t.Parallel()

			pool := testDB.NewPool(t)
			maxConns := pool.Config().MaxConns
			if maxConns < 2 || maxConns > 4 {
				t.Fatalf("MaxConns = %d, want between 2 and 4", maxConns)
			}

			for _, schema := range []string{"platform", "orders"} {
				var applied int
				query := fmt.Sprintf("SELECT count(*) FROM %s.goose_db_version WHERE is_applied = true AND version_id > 0", schema)
				if err := pool.QueryRow(t.Context(), query).Scan(&applied); err != nil {
					t.Fatalf("check %s.goose_db_version: %v", schema, err)
				}
				if applied == 0 {
					t.Fatalf("expected applied migrations in %s", schema)
				}
			}

			_, err := pool.Exec(
				t.Context(),
				`INSERT INTO orders.orders (id, tenant_id, status, currency, total_minor, revision)
				 VALUES ($1, $2, 'draft', 'IDR', 0, 1)`,
				uuid.NewV7().String(),
				uuid.NewV7().String(),
			)
			if err != nil {
				t.Fatalf("insert isolated order: %v", err)
			}

			var count int
			if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM orders.orders").Scan(&count); err != nil {
				t.Fatalf("count orders: %v", err)
			}
			if count != 1 {
				t.Fatalf("orders count = %d, want 1 (clone leaked data)", count)
			}
		})
	}
}

func TestDropForceCleanupRemovesCloneWithOpenSession(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	t.Parallel()

	var (
		clonedDB  string
		lingering *pgx.Conn
	)
	t.Cleanup(func() {
		if lingering != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = lingering.Close(ctx)
		}
	})

	t.Run("clone-with-active-conn", func(t *testing.T) {
		dsn, dbName := testDB.NewCloneDSN(t)
		clonedDB = dbName

		conn, err := pgx.Connect(t.Context(), dsn)
		if err != nil {
			t.Fatalf("connect lingering session: %v", err)
		}
		lingering = conn

		var one int
		if err := conn.QueryRow(t.Context(), "SELECT 1").Scan(&one); err != nil {
			t.Fatalf("ping lingering session: %v", err)
		}
	})

	exists, err := testDB.DatabaseExists(t.Context(), clonedDB)
	if err != nil {
		t.Fatalf("check database existence: %v", err)
	}
	if exists {
		t.Fatalf("expected cloned database %s to be force-dropped on cleanup", clonedDB)
	}
}

func TestExternalDatabaseURLReuse(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	t.Setenv("TEST_DATABASE_URL", testDB.AdminDSN())

	secondary, err := dbtest.Start(t.Context())
	if err != nil {
		t.Fatalf("Start with TEST_DATABASE_URL: %v", err)
	}
	if !secondary.UsesExternalInstance() {
		_ = secondary.Close(t.Context())
		t.Fatal("expected secondary harness to reuse TEST_DATABASE_URL instead of starting testcontainers")
	}
	if secondary.TemplateDB() == testDB.TemplateDB() {
		_ = secondary.Close(t.Context())
		t.Fatalf("template databases collided: %s", secondary.TemplateDB())
	}

	secondaryTemplate := secondary.TemplateDB()
	t.Run("clone-from-secondary", func(t *testing.T) {
		pool := secondary.NewPool(t)
		var count int
		if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM orders.orders").Scan(&count); err != nil {
			t.Fatalf("query orders from secondary clone: %v", err)
		}
	})

	if err := secondary.Close(t.Context()); err != nil {
		t.Fatalf("close secondary harness: %v", err)
	}

	secExists, err := testDB.DatabaseExists(t.Context(), secondaryTemplate)
	if err != nil {
		t.Fatalf("check secondary template existence: %v", err)
	}
	if secExists {
		t.Fatalf("expected secondary template %s to be dropped on Close", secondaryTemplate)
	}

	primaryExists, err := testDB.DatabaseExists(t.Context(), testDB.TemplateDB())
	if err != nil {
		t.Fatalf("check primary template existence: %v", err)
	}
	if !primaryExists {
		t.Fatalf("expected primary template %s to remain intact", testDB.TemplateDB())
	}
}
