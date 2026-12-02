package main

import (
	"context"
	"database/sql"
	"io/fs"
	"log/slog"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/mahendraizza/go-service-starter/internal/config"
	"github.com/mahendraizza/go-service-starter/migrations"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.LoadMigration()
	if err != nil {
		log.Error("load config", "error", err)
		os.Exit(1)
	}
	dsn := cfg.MigrationDatabaseURL.Reveal()
	if dsn == "" {
		dsn = cfg.DatabaseURL.Reveal()
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Error("open database", "error", err)
		os.Exit(1)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	for _, schema := range []string{"platform", "orders"} {
		if _, err := db.ExecContext(ctx, "CREATE SCHEMA IF NOT EXISTS "+schema); err != nil {
			log.Error("create schema", "schema", schema, "error", err)
			os.Exit(1)
		}
	}

	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		log.Error("create session locker", "error", err)
		os.Exit(1)
	}

	for _, schema := range []string{"platform", "orders"} {
		sub, err := fs.Sub(migrations.FS, schema)
		if err != nil {
			log.Error("open migrations", "schema", schema, "error", err)
			os.Exit(1)
		}
		provider, err := goose.NewProvider(
			goose.DialectPostgres,
			db,
			sub,
			goose.WithTableName(schema+".goose_db_version"),
			goose.WithSessionLocker(locker),
		)
		if err != nil {
			log.Error("create migration provider", "schema", schema, "error", err)
			os.Exit(1)
		}
		results, err := provider.Up(ctx)
		if err != nil {
			log.Error("apply migrations", "schema", schema, "error", err)
			os.Exit(1)
		}
		log.Info("migrations applied", "schema", schema, "count", len(results))
	}
}
