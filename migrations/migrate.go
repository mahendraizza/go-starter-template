package migrations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

// AppliedSchema mencatat jumlah migrasi yang diterapkan pada satu skema.
type AppliedSchema struct {
	Schema string
	Count  int
}

// Up menjalankan migrasi Goose per skema pada dsn yang diberikan dan menutup
// koneksi *sql.DB sepenuhnya sebelum kembali.
func Up(ctx context.Context, dsn string) (applied []AppliedSchema, retErr error) {
	schemas := []string{"platform", "orders"}

	sqlDB, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open migration database: %w", err)
	}
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(0)
	defer func() {
		if closeErr := sqlDB.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("close migration database: %w", closeErr))
		}
	}()

	for _, schema := range schemas {
		if _, err := sqlDB.ExecContext(ctx, "CREATE SCHEMA IF NOT EXISTS "+schema); err != nil {
			return nil, fmt.Errorf("create schema %s: %w", schema, err)
		}
	}

	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return nil, fmt.Errorf("create postgres session locker: %w", err)
	}

	applied = make([]AppliedSchema, 0, len(schemas))
	for _, schema := range schemas {
		sub, err := fs.Sub(FS, schema)
		if err != nil {
			return nil, fmt.Errorf("open embedded migrations for %s: %w", schema, err)
		}
		provider, err := goose.NewProvider(
			goose.DialectPostgres,
			sqlDB,
			sub,
			goose.WithTableName(schema+".goose_db_version"),
			goose.WithSessionLocker(locker),
		)
		if err != nil {
			return nil, fmt.Errorf("create migration provider for %s: %w", schema, err)
		}
		results, err := provider.Up(ctx)
		if err != nil {
			return nil, fmt.Errorf("apply migrations for %s: %w", schema, err)
		}
		applied = append(applied, AppliedSchema{Schema: schema, Count: len(results)})
	}
	return applied, nil
}
